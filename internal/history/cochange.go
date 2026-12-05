package history

import (
	"fmt"
	"sort"
	"time"

	"scout/internal/domain"
)

// Empirical co-change coupling defaults (R-112: 24h delayed sibling catch-up).
const (
	CoChangeHorizon       = 24 * time.Hour
	CoChangeMinSupport    = 3
	CoChangeMinConfidence = 0.50
	CoChangeMaxHints      = 10
	coChangeTopPairsLimit = 5
)

// CoChangePair summarizes observed co-change coupling between two distinct
// files (A < B lexicographically) across eligible non-bot, non-bulk commits.
type CoChangePair struct {
	A           string  `json:"a"`
	B           string  `json:"b"`
	SameCommit  int     `json:"sameCommit"`
	Delayed24h  int     `json:"delayed24h"`
	Total       int     `json:"total"`
	SupportA    int     `json:"supportA"`
	SupportB    int     `json:"supportB"`
	Confidence  float64 `json:"confidence"`
	DelayedRate float64 `json:"delayedRate"`
}

// SiblingHint recommends a frequently co-changed sibling file absent from a
// change set.
type SiblingHint struct {
	EditedPath  string  `json:"editedPath"`
	SiblingPath string  `json:"siblingPath"`
	SameCommit  int     `json:"sameCommit"`
	Delayed24h  int     `json:"delayed24h"`
	Support     int     `json:"support"`
	Confidence  float64 `json:"confidence"`
}

// SiblingHintOptions tunes MissingSiblingHints filtering; zero values take defaults.
type SiblingHintOptions struct {
	MinSupport    int
	MinConfidence float64
	MaxHints      int
	Exists        func(path string) bool // nil: every sibling path is considered live
}

func (o SiblingHintOptions) exists(path string) bool {
	return o.Exists == nil || o.Exists(path)
}

func (o SiblingHintOptions) normalized() SiblingHintOptions {
	if o.MinSupport <= 0 {
		o.MinSupport = CoChangeMinSupport
	}
	if o.MinConfidence <= 0 {
		o.MinConfidence = CoChangeMinConfidence
	}
	if o.MaxHints <= 0 {
		o.MaxHints = CoChangeMaxHints
	}
	return o
}

type pairKey struct{ a, b string }

func orderedPair(a, b string) pairKey {
	if b < a {
		return pairKey{b, a}
	}
	return pairKey{a, b}
}

type coChangeCounts struct {
	fileCommits map[string]int
	same        map[pairKey]int
	dirSame     map[string]map[string]int
	dirDelayed  map[string]map[string]int
}

func newCoChangeCounts() *coChangeCounts {
	return &coChangeCounts{
		fileCommits: map[string]int{},
		same:        map[pairKey]int{},
		dirSame:     map[string]map[string]int{},
		dirDelayed:  map[string]map[string]int{},
	}
}

func incNested(m map[string]map[string]int, a, b string) {
	sub := m[a]
	if sub == nil {
		sub = map[string]int{}
		m[a] = sub
	}
	sub[b]++
}

func uniqueChangePaths(c change) []string {
	seen := make(map[string]bool, len(c.files))
	paths := make([]string, 0, len(c.files))
	for _, f := range c.files {
		if !seen[f.Path] {
			seen[f.Path] = true
			paths = append(paths, f.Path)
		}
	}
	sort.Strings(paths)
	return paths
}

func collectCoChangeCounts(changes []change) *coChangeCounts {
	counts := newCoChangeCounts()
	changePaths := make([][]string, len(changes))
	for i, c := range changes {
		changePaths[i] = uniqueChangePaths(c)
	}
	for i := range changes {
		counts.recordChange(i, changes, changePaths)
	}
	return counts
}

func (cc *coChangeCounts) recordChange(i int, changes []change, changePaths [][]string) {
	paths := changePaths[i]
	inCommit := make(map[string]bool, len(paths))
	for _, p := range paths {
		cc.fileCommits[p]++
		inCommit[p] = true
	}
	cc.recordSameCommit(paths)
	cc.recordDelayed(i, changes, changePaths, inCommit)
}

func (cc *coChangeCounts) recordSameCommit(paths []string) {
	for idx := 0; idx < len(paths); idx++ {
		for j := idx + 1; j < len(paths); j++ {
			a, b := paths[idx], paths[j]
			cc.same[pairKey{a, b}]++
			incNested(cc.dirSame, a, b)
			incNested(cc.dirSame, b, a)
		}
	}
}

func (cc *coChangeCounts) recordDelayed(i int, changes []change, changePaths [][]string, inCommit map[string]bool) {
	t0 := changes[i].t
	future := map[string]bool{}
	for j := i + 1; j < len(changes); j++ {
		dt := changes[j].t.Sub(t0)
		if dt > CoChangeHorizon {
			break
		}
		if dt <= 0 {
			continue
		}
		for _, p := range changePaths[j] {
			if !inCommit[p] {
				future[p] = true
			}
		}
	}
	for _, src := range changePaths[i] {
		for dst := range future {
			incNested(cc.dirDelayed, src, dst)
		}
	}
}

func (cc *coChangeCounts) pairs() []CoChangePair {
	allKeys := map[pairKey]bool{}
	for k := range cc.same {
		allKeys[k] = true
	}
	for src, dsts := range cc.dirDelayed {
		for dst := range dsts {
			allKeys[orderedPair(src, dst)] = true
		}
	}
	out := make([]CoChangePair, 0, len(allKeys))
	for k := range allKeys {
		out = append(out, cc.buildPair(k))
	}
	sortCoChangePairs(out)
	return out
}

func (cc *coChangeCounts) buildPair(k pairKey) CoChangePair {
	same := cc.same[k]
	delAB := cc.dirDelayed[k.a][k.b]
	delBA := cc.dirDelayed[k.b][k.a]
	delayed := delAB + delBA
	total := same + delayed
	supA, supB := cc.fileCommits[k.a], cc.fileCommits[k.b]
	conf := maxDirectionConfidence(same, delAB, delBA, supA, supB)
	delayedRate := 0.0
	if total > 0 {
		delayedRate = float64(delayed) / float64(total)
	}
	return CoChangePair{
		A: k.a, B: k.b, SameCommit: same, Delayed24h: delayed, Total: total,
		SupportA: supA, SupportB: supB, Confidence: conf, DelayedRate: delayedRate,
	}
}

func maxDirectionConfidence(same, delAB, delBA, supA, supB int) float64 {
	conf := 0.0
	if supA > 0 {
		conf = float64(same+delAB) / float64(supA)
	}
	if supB > 0 {
		if c := float64(same+delBA) / float64(supB); c > conf {
			conf = c
		}
	}
	return conf
}

func sortCoChangePairs(pairs []CoChangePair) {
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].Total != pairs[j].Total {
			return pairs[i].Total > pairs[j].Total
		}
		if pairs[i].Confidence != pairs[j].Confidence {
			return pairs[i].Confidence > pairs[j].Confidence
		}
		if pairs[i].A != pairs[j].A {
			return pairs[i].A < pairs[j].A
		}
		return pairs[i].B < pairs[j].B
	})
}

// ComputeCoChanges returns all same-commit and delayed (0 < Δt <= 24h)
// sibling file pairs observed across eligible non-bot, non-bulk commits.
func ComputeCoChanges(commits []Commit, o Options) []CoChangePair {
	changes, _ := buildChanges(commits, o)
	if len(changes) == 0 {
		return nil
	}
	return collectCoChangeCounts(changes).pairs()
}

// MissingSiblingHints returns high-confidence co-change siblings absent from
// changed, ordered by confidence descending then support descending.
func MissingSiblingHints(commits []Commit, o Options, changed []string, opts SiblingHintOptions) []SiblingHint {
	if len(commits) == 0 || len(changed) == 0 {
		return nil
	}
	cfg := opts.normalized()
	changes, _ := buildChanges(commits, o)
	if len(changes) == 0 {
		return nil
	}
	counts := collectCoChangeCounts(changes)
	changedSet := make(map[string]bool, len(changed))
	for _, p := range changed {
		changedSet[p] = true
	}
	hints := counts.collectHints(changedSet, o, cfg)
	sortSiblingHints(hints)
	hints = dedupSiblingHints(hints)
	if len(hints) > cfg.MaxHints {
		hints = hints[:cfg.MaxHints]
	}
	return hints
}

func dedupSiblingHints(hints []SiblingHint) []SiblingHint {
	seen := make(map[string]bool, len(hints))
	out := make([]SiblingHint, 0, len(hints))
	for _, h := range hints {
		if seen[h.SiblingPath] {
			continue
		}
		seen[h.SiblingPath] = true
		out = append(out, h)
	}
	return out
}

func (cc *coChangeCounts) collectHints(changedSet map[string]bool, o Options, cfg SiblingHintOptions) []SiblingHint {
	var hints []SiblingHint
	edited := make([]string, 0, len(changedSet))
	for p := range changedSet {
		if o.eligible(p) {
			edited = append(edited, p)
		}
	}
	sort.Strings(edited)
	for _, src := range edited {
		hints = append(hints, cc.hintsForFile(src, changedSet, cfg)...)
	}
	return hints
}

func (cc *coChangeCounts) candidateSiblings(src string) map[string]bool {
	candidates := map[string]bool{}
	for dst := range cc.dirSame[src] {
		candidates[dst] = true
	}
	for dst := range cc.dirDelayed[src] {
		candidates[dst] = true
	}
	return candidates
}

func (cc *coChangeCounts) hintsForFile(src string, changedSet map[string]bool, cfg SiblingHintOptions) []SiblingHint {
	totalCommits := cc.fileCommits[src]
	if totalCommits < cfg.MinSupport {
		return nil
	}
	var out []SiblingHint
	for dst := range cc.candidateSiblings(src) {
		if changedSet[dst] || !cfg.exists(dst) {
			continue
		}
		same := cc.dirSame[src][dst]
		delayed := cc.dirDelayed[src][dst]
		support := same + delayed
		conf := float64(support) / float64(totalCommits)
		if support >= cfg.MinSupport && conf >= cfg.MinConfidence {
			out = append(out, SiblingHint{
				EditedPath: src, SiblingPath: dst,
				SameCommit: same, Delayed24h: delayed, Support: support, Confidence: conf,
			})
		}
	}
	return out
}

func sortSiblingHints(hints []SiblingHint) {
	sort.Slice(hints, func(i, j int) bool {
		if hints[i].Confidence != hints[j].Confidence {
			return hints[i].Confidence > hints[j].Confidence
		}
		if hints[i].Support != hints[j].Support {
			return hints[i].Support > hints[j].Support
		}
		if hints[i].EditedPath != hints[j].EditedPath {
			return hints[i].EditedPath < hints[j].EditedPath
		}
		return hints[i].SiblingPath < hints[j].SiblingPath
	})
}

// coChangeCoupling computes scout.cochange_coupling@1 for a scope window:
// fraction of scope changes with a complete 24h observation horizon that
// participate in a same-commit or 24h-delayed sibling pair, with pair
// breakdowns in Detail.
func (s *scopeWindow) coChangeCoupling(all []change) domain.Signal {
	sig := s.base("scout.cochange_coupling@1")
	coupled, observed := s.countCoupledChanges(all)
	if observed < MinChanges {
		reason := fmt.Sprintf("%d changes with complete 24h observation < %d", observed, MinChanges)
		return markMissing(withDetail(sig, map[string]any{"coupled": coupled, "observed": observed}), "insufficient", reason)
	}
	winChanges := windowChangesWithLookahead(all, s.w)
	counts := collectCoChangeCounts(winChanges)
	pairs := filterScopePairs(counts.pairs(), s.sc)
	den := float64(observed)
	sig = setValue(sig, float64(coupled)/den, float64(coupled), den)
	return withDetail(sig, coChangeDetail(pairs, coupled, observed))
}

func windowChangesWithLookahead(all []change, w Window) []change {
	limit := w.End.Add(CoChangeHorizon)
	var out []change
	for _, c := range all {
		if !c.t.Before(w.Start) && c.t.Before(limit) {
			out = append(out, c)
		}
	}
	return out
}

func (s *scopeWindow) countCoupledChanges(all []change) (coupled, observed int) {
	for _, it := range s.items {
		if it.c.t.Add(CoChangeHorizon).After(s.end) {
			continue // incomplete 24h observation
		}
		observed++
		if hasCoChangeSibling(it.c, all) {
			coupled++
		}
	}
	return coupled, observed
}

// hasCoChangeSibling reports whether c has a same-commit or 24h-delayed
// sibling in all. Callers must pass all sorted in ascending timestamp order
// (as produced by buildChanges).
func hasCoChangeSibling(c change, all []change) bool {
	paths := uniqueChangePaths(c)
	if len(paths) > 1 {
		return true
	}
	if len(paths) == 0 {
		return false
	}
	only := paths[0]
	start := sort.Search(len(all), func(i int) bool {
		return all[i].t.After(c.t)
	})
	for _, other := range all[start:] {
		if other.t.Sub(c.t) > CoChangeHorizon {
			break
		}
		if hasOtherPath(other.files, only) {
			return true
		}
	}
	return false
}

func hasOtherPath(files []FileChange, only string) bool {
	for _, f := range files {
		if f.Path != only {
			return true
		}
	}
	return false
}

func filterScopePairs(pairs []CoChangePair, sc Scope) []CoChangePair {
	var out []CoChangePair
	for _, p := range pairs {
		if sc.Contains(p.A) || sc.Contains(p.B) {
			out = append(out, p)
		}
	}
	return out
}

func coChangeDetail(pairs []CoChangePair, coupled, observed int) map[string]any {
	samePairs, delayedPairs, strongPairs := 0, 0, 0
	sameEvents, delayedEvents := 0, 0
	for _, p := range pairs {
		if p.SameCommit > 0 {
			samePairs++
			sameEvents += p.SameCommit
		}
		if p.Delayed24h > 0 {
			delayedPairs++
			delayedEvents += p.Delayed24h
		}
		if p.Total >= CoChangeMinSupport && p.Confidence >= CoChangeMinConfidence {
			strongPairs++
		}
	}
	delayedShare := 0.0
	if total := sameEvents + delayedEvents; total > 0 {
		delayedShare = float64(delayedEvents) / float64(total)
	}
	return map[string]any{
		"coupled":               coupled,
		"observed":              observed,
		"same_commit_pairs":     samePairs,
		"delayed_24h_pairs":     delayedPairs,
		"strong_pairs":          strongPairs,
		"same_commit_events":    sameEvents,
		"delayed_24h_events":    delayedEvents,
		"delayed_catchup_share": delayedShare,
		"top_pairs":             topCoChangeDetail(pairs),
	}
}

func topCoChangeDetail(pairs []CoChangePair) []map[string]any {
	limit := len(pairs)
	if limit > coChangeTopPairsLimit {
		limit = coChangeTopPairsLimit
	}
	out := make([]map[string]any, 0, limit)
	for _, p := range pairs[:limit] {
		out = append(out, map[string]any{
			"a":            p.A,
			"b":            p.B,
			"same_commit":  p.SameCommit,
			"delayed_24h":  p.Delayed24h,
			"total":        p.Total,
			"confidence":   p.Confidence,
			"delayed_rate": p.DelayedRate,
		})
	}
	return out
}
