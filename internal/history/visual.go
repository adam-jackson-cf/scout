package history

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"scout/internal/domain"
)

// Visual surface churn constants (R-112: .html/.tsx 24h follow-up churn).
const (
	VisualFollowUpHorizon = 24 * time.Hour
	MinVisualChanges      = 5
)

// IsVisualSurface reports whether p is a UI/visual surface file
// (.html, .htm, .tsx, .jsx, .css) outside vendored, generated, fixture and
// test paths. Kept separate from measures.sourceExtensions so
// measures.ConfigDigest() is unchanged.
func IsVisualSurface(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".html", ".htm", ".tsx", ".jsx", ".css":
	default:
		return false
	}
	lower := strings.ToLower(p)
	if hasExcludedVisualDir(lower) {
		return false
	}
	base := path.Base(lower)
	return !strings.Contains(base, ".test.") && !strings.Contains(base, ".spec.")
}

func hasExcludedVisualDir(lower string) bool {
	for _, seg := range strings.Split(path.Dir(lower), "/") {
		switch seg {
		case "vendor", "node_modules", "third_party", "generated", "testdata", "fixtures", "test", "tests", "__tests__":
			return true
		}
	}
	return false
}

// buildVisualChanges applies the same merge/bot/bulk exclusions as buildChanges
// but filters files with IsVisualSurface rather than Options.Eligible.
func buildVisualChanges(commits []Commit, o Options) []change {
	var out []change
	for _, c := range commits {
		if c.Parents > 1 || BotReason(c, o.Bots) != "" || len(c.Files) > MaxChangeFiles {
			continue
		}
		var vis []FileChange
		for _, f := range c.Files {
			if IsVisualSurface(f.Path) {
				vis = append(vis, f)
			}
		}
		if len(vis) > 0 {
			out = append(out, change{hash: c.Hash, t: c.Time, author: pseudonym(o.salt(), c), files: vis})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].t.Equal(out[j].t) {
			return out[i].t.Before(out[j].t)
		}
		return out[i].hash < out[j].hash
	})
	return out
}

// visualChurnSignal computes scout.visual_churn@1 for one scope and window:
// the 24h follow-up churn rate over visual-surface changes, plus churn line
// totals and per-extension counts in Detail.
func visualChurnSignal(sc Scope, w Window, visual []change, o Options, end time.Time) domain.Signal {
	items := scopeVisualItems(sc, w, visual)
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.c.hash
	}
	sig := mkSignal(sc, w, o, "scout.visual_churn@1", ids)
	if len(items) == 0 {
		return markMissing(sig, "unmeasured", "no visual-surface changes in scope in window")
	}
	perFile := changeTimesByFile(visual)
	followed, observed := countVisualFollowUps(items, perFile, end)
	detail := visualChurnDetail(items, followed, observed)
	if observed < MinVisualChanges {
		reason := fmt.Sprintf("%d visual-surface changes with complete 24h observation < %d", observed, MinVisualChanges)
		return markMissing(withDetail(sig, detail), "insufficient", reason)
	}
	sig = setValue(sig, float64(followed)/float64(observed), float64(followed), float64(observed))
	return withDetail(sig, detail)
}

func scopeVisualItems(sc Scope, w Window, visual []change) []swItem {
	var items []swItem
	for _, c := range visual {
		if !w.has(c.t) {
			continue
		}
		var in []FileChange
		for _, f := range c.files {
			if sc.Contains(f.Path) {
				in = append(in, f)
			}
		}
		if len(in) > 0 {
			items = append(items, swItem{c: c, inScope: in})
		}
	}
	return items
}

func countVisualFollowUps(items []swItem, perFile map[string][]time.Time, end time.Time) (followed, observed int) {
	for _, it := range items {
		if it.c.t.Add(VisualFollowUpHorizon).After(end) {
			continue
		}
		observed++
		if followedWithin(it, perFile, VisualFollowUpHorizon) {
			followed++
		}
	}
	return followed, observed
}

func visualChurnDetail(items []swItem, followed, observed int) map[string]any {
	totalLines := 0
	files := map[string]bool{}
	extChanges := map[string]int{}
	extLines := map[string]int{}
	for _, it := range items {
		seenExt := map[string]bool{}
		for _, f := range it.inScope {
			files[f.Path] = true
			lines := f.Added + f.Removed
			totalLines += lines
			ext := strings.ToLower(path.Ext(f.Path))
			extLines[ext] += lines
			seenExt[ext] = true
		}
		for ext := range seenExt {
			extChanges[ext]++
		}
	}
	byExt := map[string]any{}
	for _, ext := range sortedStringKeys(extChanges) {
		byExt[ext] = map[string]any{
			"changes":     extChanges[ext],
			"churn_lines": extLines[ext],
		}
	}
	return map[string]any{
		"visual_changes":       len(items),
		"visual_churn_lines":   totalLines,
		"visual_files_touched": len(files),
		"followed_24h":         followed,
		"observed_24h":         observed,
		"by_extension":         byExt,
	}
}
