package history

import (
	"sort"
	"time"

	"scout/internal/domain"
)

// Empirical agent-friction file-size and churn-intensity thresholds (R-112).
const (
	AgentHostileNLOCWarn = 300  // LOC >= 300 (OR=1.85 repeat-edit state drift)
	AgentHostileNLOCHigh = 600  // LOC >= 600 (OR=2.06 repeat-edit state drift)
	HighChurnIntensity   = 0.50 // window churn_lines / NLOC high-churn threshold
	agentRiskTopLimit    = 5
)

type fileRiskRow struct {
	path           string
	nloc           int
	churnLines     int
	touches        int
	churnIntensity float64
	risk           float64
}

func sizeRiskWeight(nloc int) float64 {
	switch {
	case nloc >= AgentHostileNLOCHigh:
		return 2.0
	case nloc >= AgentHostileNLOCWarn:
		return 1.0
	default:
		return 0.0
	}
}

// agentHostileRisk computes scout.agent_hostile_risk@1: mean risk-weighted
// churn intensity across measured files in the scope during the window,
// combining NLOC thresholds (>=300, >=600) with churn_intensity (churn_lines / NLOC).
func (s *scopeWindow) agentHostileRisk() domain.Signal {
	sig := s.base("scout.agent_hostile_risk@1")
	if s.o.Files == nil {
		return markMissing(sig, "unmeasured", "no per-file NLOC supplied")
	}
	measured, ge300, ge600 := s.scopeSizeCounts()
	if measured == 0 {
		return markMissing(sig, "unmeasured", "scope has no measured NLOC")
	}
	if len(s.items) == 0 {
		return markMissing(sig, "insufficient", "0 changes in scope in window")
	}
	agg := s.aggregateFileRisk()
	sig = setValue(sig, agg.totalRisk/float64(measured), agg.totalRisk, float64(measured))
	return withDetail(sig, map[string]any{
		"measured_files":             measured,
		"files_ge_300":               ge300,
		"files_ge_600":               ge600,
		"touched_files":              agg.touched,
		"touched_files_without_nloc": agg.missing,
		"touched_ge_300":             agg.touchedGE300,
		"touched_ge_600":             agg.touchedGE600,
		"max_churn_intensity":        agg.maxIntensity,
		"top_files":                  topRiskDetail(agg.rows),
	})
}

func (s *scopeWindow) scopeSizeCounts() (measured, ge300, ge600 int) {
	for p, m := range s.o.Files {
		if !s.sc.Contains(p) || !s.o.eligible(p) || m.NLOC <= 0 {
			continue
		}
		measured++
		if m.NLOC >= AgentHostileNLOCWarn {
			ge300++
		}
		if m.NLOC >= AgentHostileNLOCHigh {
			ge600++
		}
	}
	return measured, ge300, ge600
}

type fileRiskAggregate struct {
	totalRisk    float64
	maxIntensity float64
	touched      int
	missing      int
	touchedGE300 int
	touchedGE600 int
	rows         []fileRiskRow
}

func (s *scopeWindow) aggregateFileRisk() fileRiskAggregate {
	churn := map[string]int{}
	touches := map[string]int{}
	for _, it := range s.items {
		for _, f := range it.inScope {
			churn[f.Path] += f.Added + f.Removed
			touches[f.Path]++
		}
	}
	paths := sortedStringKeys(touches)
	agg := fileRiskAggregate{touched: len(paths)}
	for _, p := range paths {
		m, ok := s.o.Files[p]
		if !ok || m.NLOC <= 0 {
			agg.missing++
			continue
		}
		agg.addRow(p, m.NLOC, churn[p], touches[p])
	}
	return agg
}

func (a *fileRiskAggregate) addRow(path string, nloc, churnLines, touches int) {
	ci := float64(churnLines) / float64(nloc)
	if ci > a.maxIntensity {
		a.maxIntensity = ci
	}
	if nloc >= AgentHostileNLOCWarn {
		a.touchedGE300++
	}
	if nloc >= AgentHostileNLOCHigh {
		a.touchedGE600++
	}
	risk := sizeRiskWeight(nloc) * ci
	a.totalRisk += risk
	if risk > 0 {
		a.rows = append(a.rows, fileRiskRow{
			path: path, nloc: nloc, churnLines: churnLines,
			touches: touches, churnIntensity: ci, risk: risk,
		})
	}
}

func topRiskDetail(rows []fileRiskRow) []map[string]any {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].risk != rows[j].risk {
			return rows[i].risk > rows[j].risk
		}
		return rows[i].path < rows[j].path
	})
	if len(rows) > agentRiskTopLimit {
		rows = rows[:agentRiskTopLimit]
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		out = append(out, map[string]any{
			"path":            r.path,
			"nloc":            r.nloc,
			"churn_lines":     r.churnLines,
			"touches":         r.touches,
			"churn_intensity": r.churnIntensity,
			"risk":            r.risk,
		})
	}
	return out
}

func sortedStringKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// RecentFileChurnIntensity computes churn_lines / NLOC per eligible file over
// the trailing duration ending at o.End (or the latest commit time when o.End
// is zero). Files without positive NLOC in o.Files are omitted.
func RecentFileChurnIntensity(commits []Commit, o Options, span time.Duration) map[string]float64 {
	if len(commits) == 0 || len(o.Files) == 0 || span <= 0 {
		return nil
	}
	changes, _ := buildChanges(commits, o)
	if len(changes) == 0 {
		return nil
	}
	end := o.End
	if end.IsZero() {
		end = latestCommitTime(commits)
	}
	churn := churnInRange(changes, end.Add(-span), end)
	return normalizeChurnByNLOC(churn, o.Files)
}

func latestCommitTime(commits []Commit) time.Time {
	if len(commits) == 0 {
		return time.Time{}
	}
	latest := commits[0].Time
	for _, c := range commits[1:] {
		if c.Time.After(latest) {
			latest = c.Time
		}
	}
	return latest
}

func churnInRange(changes []change, start, end time.Time) map[string]int {
	churn := map[string]int{}
	for _, c := range changes {
		if c.t.Before(start) || c.t.After(end) {
			continue
		}
		for _, f := range c.files {
			churn[f.Path] += f.Added + f.Removed
		}
	}
	return churn
}

func normalizeChurnByNLOC(churn map[string]int, files map[string]FileMetric) map[string]float64 {
	out := make(map[string]float64, len(churn))
	for p, lines := range churn {
		if m, ok := files[p]; ok && m.NLOC > 0 {
			out[p] = float64(lines) / float64(m.NLOC)
		}
	}
	return out
}
