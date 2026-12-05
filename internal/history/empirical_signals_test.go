package history

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"scout/internal/domain"
)

func t1Scope(anchor, prefix string) Scope {
	p := strings.TrimSuffix(prefix, "/")
	return Scope{Kind: domain.SignalScopeDirectory, Anchor: anchor, Contains: func(path string) bool {
		return p == "" || path == p || strings.HasPrefix(path, p+"/")
	}}
}

func findSignal(t *testing.T, sigs []domain.Signal, metric, anchor, window string) domain.Signal {
	t.Helper()
	for _, s := range sigs {
		if s.ID() == metric && s.ScopeAnchor == anchor && s.Window == window {
			return s
		}
	}
	t.Fatalf("missing signal %s anchor=%q window=%q", metric, anchor, window)
	return domain.Signal{}
}

func assertValidDescriptive(t *testing.T, sigs []domain.Signal) {
	t.Helper()
	for _, s := range sigs {
		if err := s.Validate(); err != nil {
			t.Fatalf("invalid signal %s (%s %s): %v", s.ID(), s.ScopeAnchor, s.Window, err)
		}
		if s.Claim != domain.ClaimDescriptive {
			t.Fatalf("signal %s claim = %q, want descriptive", s.ID(), s.Claim)
		}
	}
}

func assertFloatNear(t *testing.T, label string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-9 {
		t.Fatalf("%s = %v, want %v", label, got, want)
	}
}

func assertMissing(t *testing.T, label string, sig domain.Signal, want domain.SignalMissing) {
	t.Helper()
	if sig.Missing != want {
		t.Fatalf("%s missing = %q, want %q", label, sig.Missing, want)
	}
}

func buildAgentRiskFixture() ([]Commit, Options) {
	base := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	commits := []Commit{
		{Hash: "c01", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base, Parents: 1, Files: []FileChange{
			{Path: "pkg/small.go", Added: 20, Removed: 10},
			{Path: "pkg/medium.go", Added: 150, Removed: 50},
			{Path: "pkg/huge.go", Added: 240, Removed: 60},
		}},
		{Hash: "c02", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base.Add(24 * time.Hour), Parents: 1, Files: []FileChange{
			{Path: "pkg/huge.go", Added: 100, Removed: 200},
		}},
		{Hash: "c03", AuthorName: "dependabot[bot]", AuthorEmail: "bot@e.com", Time: base.Add(48 * time.Hour), Parents: 1, Files: []FileChange{
			{Path: "pkg/huge.go", Added: 500, Removed: 500},
		}},
	}
	opts := Options{
		Scopes:   []Scope{t1Scope("pkg", "pkg"), t1Scope("empty", "empty")},
		End:      time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		Snapshot: "snap1",
		Files: map[string]FileMetric{
			"pkg/small.go":  {CC: 5, NLOC: 100},
			"pkg/medium.go": {CC: 12, NLOC: 400},
			"pkg/huge.go":   {CC: 30, NLOC: 600},
		},
	}
	return commits, opts
}

func TestAgentHostileRiskSignalAndRecentChurnIntensity(t *testing.T) {
	commits, opts := buildAgentRiskFixture()
	sigs := Compute(commits, opts)
	assertValidDescriptive(t, sigs)

	risk := findSignal(t, sigs, "scout.agent_hostile_risk@1", "pkg", "2026-Q1")
	assertFloatNear(t, "agent_hostile_risk", risk.Value, 2.5/3.0)
	if risk.Detail["files_ge_300"] != 2 || risk.Detail["files_ge_600"] != 1 || risk.Detail["touched_ge_600"] != 1 {
		t.Fatalf("unexpected detail: %+v", risk.Detail)
	}
	maxCI := risk.Detail["max_churn_intensity"].(float64)
	assertFloatNear(t, "max_churn_intensity", &maxCI, 1.0)

	assertMissing(t, "empty scope", findSignal(t, sigs, "scout.agent_hostile_risk@1", "empty", "2026-Q1"), domain.SignalUnmeasured)
	assertMissing(t, "zero-change window", findSignal(t, sigs, "scout.agent_hostile_risk@1", "pkg", "2026-Q2"), domain.SignalInsufficient)

	noFiles := opts
	noFiles.Files = nil
	assertMissing(t, "nil files", findSignal(t, Compute(commits, noFiles), "scout.agent_hostile_risk@1", "pkg", "2026-Q1"), domain.SignalUnmeasured)

	ci := RecentFileChurnIntensity(commits, opts, 90*24*time.Hour)
	if math.Abs(ci["pkg/huge.go"]-1.0) > 1e-9 || math.Abs(ci["pkg/medium.go"]-0.5) > 1e-9 {
		t.Fatalf("RecentFileChurnIntensity = %+v", ci)
	}
}

func TestRecentFileChurnIntensityDefaultEndUsesLatestCommit(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	docsLatest := Commit{
		Hash: "docs-latest", AuthorName: "dev", AuthorEmail: "d@e.com",
		Time: base.Add(120 * 24 * time.Hour), Parents: 1,
		Files: []FileChange{{Path: "README.md", Added: 10}},
	}
	oldProd := Commit{
		Hash: "old-prod", AuthorName: "dev", AuthorEmail: "d@e.com",
		Time: base, Parents: 1,
		Files: []FileChange{{Path: "pkg/old.go", Added: 200, Removed: 100}},
	}
	recentProd := Commit{
		Hash: "recent-prod", AuthorName: "dev", AuthorEmail: "d@e.com",
		Time: base.Add(60 * 24 * time.Hour), Parents: 1,
		Files: []FileChange{{Path: "pkg/recent.go", Added: 100, Removed: 50}},
	}
	opts := Options{
		Eligible: func(p string) bool { return strings.HasSuffix(p, ".go") },
		Files: map[string]FileMetric{
			"pkg/old.go":    {NLOC: 300},
			"pkg/recent.go": {NLOC: 300},
		},
	}

	staleOnly := RecentFileChurnIntensity([]Commit{oldProd, docsLatest}, opts, 90*24*time.Hour)
	if len(staleOnly) != 0 {
		t.Fatalf("stale production churn counted as recent despite newer docs commit: %+v", staleOnly)
	}

	// Unsorted input still anchors the default window end at the latest commit overall.
	mixed := RecentFileChurnIntensity([]Commit{docsLatest, oldProd, recentProd}, opts, 90*24*time.Hour)
	if _, ok := mixed["pkg/old.go"]; ok {
		t.Fatalf("stale production file leaked into recent churn: %+v", mixed)
	}
	got := mixed["pkg/recent.go"]
	assertFloatNear(t, "recent production churn intensity", &got, 0.5)
}

func buildCoChangeCommits(base time.Time) []Commit {
	var commits []Commit
	for i := 0; i < 4; i++ {
		t0 := base.Add(time.Duration(i*72) * time.Hour)
		commits = append(commits,
			Commit{Hash: fmt.Sprintf("ab%02d", i), AuthorName: "dev", AuthorEmail: "d@e.com", Time: t0, Parents: 1, Files: []FileChange{
				{Path: "pkg/a.go", Added: 5}, {Path: "pkg/b.go", Added: 5},
			}},
			Commit{Hash: fmt.Sprintf("c%02d", i), AuthorName: "dev", AuthorEmail: "d@e.com", Time: t0.Add(4 * time.Hour), Parents: 1, Files: []FileChange{
				{Path: "pkg/c.go", Added: 3},
			}},
			Commit{Hash: fmt.Sprintf("d%02d", i), AuthorName: "dev", AuthorEmail: "d@e.com", Time: t0.Add(30 * time.Hour), Parents: 1, Files: []FileChange{
				{Path: "pkg/d.go", Added: 2},
			}},
		)
	}
	bulk := make([]FileChange, 0, MaxChangeFiles+2)
	bulk = append(bulk, FileChange{Path: "pkg/a.go", Added: 1}, FileChange{Path: "pkg/bulk_noise.go", Added: 1})
	for i := 0; i < MaxChangeFiles; i++ {
		bulk = append(bulk, FileChange{Path: fmt.Sprintf("pkg/gen%d.go", i), Added: 1})
	}
	commits = append(commits,
		Commit{Hash: "bulk1", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base.Add(400 * time.Hour), Parents: 1, Files: bulk},
		Commit{Hash: "bot1", AuthorName: "renovate[bot]", AuthorEmail: "b@e.com", Time: base.Add(401 * time.Hour), Parents: 1, Files: []FileChange{
			{Path: "pkg/a.go", Added: 1}, {Path: "pkg/bot_noise.go", Added: 1},
		}},
		Commit{Hash: "merge1", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base.Add(402 * time.Hour), Parents: 2, Files: []FileChange{
			{Path: "pkg/a.go", Added: 1}, {Path: "pkg/merge_noise.go", Added: 1},
		}},
	)
	return commits
}

func assertCoChangePairs(t *testing.T, pairs []CoChangePair) {
	t.Helper()
	pairByKey := indexCoChangePairs(t, pairs)
	if ab := pairByKey["pkg/a.go|pkg/b.go"]; ab.SameCommit != 4 || ab.Delayed24h != 0 || ab.Total != 4 {
		t.Fatalf("a|b pair = %+v", ab)
	}
	if ac := pairByKey["pkg/a.go|pkg/c.go"]; ac.SameCommit != 0 || ac.Delayed24h != 4 || ac.DelayedRate != 1.0 {
		t.Fatalf("a|c delayed pair = %+v", ac)
	}
	assertPairsExcluded(t, pairByKey, []string{"pkg/a.go|pkg/bulk_noise.go", "pkg/a.go|pkg/bot_noise.go", "pkg/a.go|pkg/merge_noise.go", "pkg/a.go|pkg/d.go"})
}

func indexCoChangePairs(t *testing.T, pairs []CoChangePair) map[string]CoChangePair {
	t.Helper()
	out := make(map[string]CoChangePair, len(pairs))
	for _, p := range pairs {
		out[p.A+"|"+p.B] = p
		if p.Confidence < 0 || p.Confidence > 1.0+1e-9 {
			t.Fatalf("confidence out of [0,1]: %+v", p)
		}
	}
	return out
}

func assertPairsExcluded(t *testing.T, pairByKey map[string]CoChangePair, excluded []string) {
	t.Helper()
	for _, key := range excluded {
		if _, exists := pairByKey[key]; exists {
			t.Fatalf("excluded pair %q leaked into results", key)
		}
	}
}

func TestCoChangeCouplingAndMissingSiblingHints(t *testing.T) {
	base := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	commits := buildCoChangeCommits(base)
	opts := Options{Scopes: []Scope{t1Scope("pkg", "pkg")}, End: base.Add(500 * time.Hour), Snapshot: "snap"}

	assertCoChangePairs(t, ComputeCoChanges(commits, opts))

	hints := MissingSiblingHints(commits, opts, []string{"pkg/a.go"}, SiblingHintOptions{})
	if len(hints) != 2 || hints[0].SiblingPath != "pkg/b.go" || hints[1].SiblingPath != "pkg/c.go" {
		t.Fatalf("hints for a.go = %+v", hints)
	}
	hints2 := MissingSiblingHints(commits, opts, []string{"pkg/a.go", "pkg/b.go"}, SiblingHintOptions{})
	if len(hints2) != 1 || hints2[0].SiblingPath != "pkg/c.go" || hints2[0].Delayed24h != 4 {
		t.Fatalf("hints for a+b = %+v", hints2)
	}

	sigs := Compute(commits, opts)
	assertValidDescriptive(t, sigs)
	assertMissing(t, "few co-change commits", findSignal(t, sigs, "scout.cochange_coupling@1", "pkg", "2026-Q1"), domain.SignalInsufficient)
	assertMeasuredCoChangeSignal(t, base, commits[:12], opts)
}

func assertMeasuredCoChangeSignal(t *testing.T, base time.Time, seed []Commit, opts Options) {
	t.Helper()
	more := append([]Commit(nil), seed...)
	for i := 0; i < 10; i++ {
		t0 := base.Add(time.Duration(300+i*48) * time.Hour)
		more = append(more, Commit{
			Hash: fmt.Sprintf("solo%02d", i), AuthorName: "dev", AuthorEmail: "d@e.com", Time: t0, Parents: 1,
			Files: []FileChange{{Path: "pkg/solo.go", Added: 2}},
		})
	}
	opts.End = base.Add(900 * time.Hour)
	sigs := Compute(more, opts)
	assertValidDescriptive(t, sigs)
	cc := findSignal(t, sigs, "scout.cochange_coupling@1", "pkg", "2026-Q1")
	if cc.Value == nil || *cc.Value <= 0 || *cc.Value > 1 {
		t.Fatalf("measured cochange_coupling = %+v", cc)
	}
	if cc.Detail["strong_pairs"].(int) < 2 {
		t.Fatalf("expected >=2 strong pairs, detail = %+v", cc.Detail)
	}
}

func TestIsVisualSurfacePredicate(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"web/index.html", true},
		{"web/page.HTM", true},
		{"src/ui/App.tsx", true},
		{"src/ui/Card.jsx", true},
		{"styles/main.css", true},
		{"pkg/server.go", false},
		{"pkg/main.py", false},
		{"src/util.ts", false},
		{"node_modules/pkg/style.css", false},
		{"vendor/theme/index.html", false},
		{"src/ui/App.test.tsx", false},
		{"src/ui/__tests__/Card.jsx", false},
	}
	for _, tc := range cases {
		if got := IsVisualSurface(tc.path); got != tc.want {
			t.Errorf("IsVisualSurface(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestVisualChurnSignal(t *testing.T) {
	base := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	commits := []Commit{
		{Hash: "v1", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base, Parents: 1, Files: []FileChange{{Path: "web/index.html", Added: 20, Removed: 5}}},
		{Hash: "v2", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base.Add(6 * time.Hour), Parents: 1, Files: []FileChange{{Path: "web/index.html", Added: 10, Removed: 10}}},
		{Hash: "v3", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base.Add(12 * time.Hour), Parents: 1, Files: []FileChange{{Path: "web/index.html", Added: 8, Removed: 2}}},
		{Hash: "v4", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base.Add(18 * time.Hour), Parents: 1, Files: []FileChange{{Path: "web/index.html", Added: 5, Removed: 5}, {Path: "web/app.css", Added: 15}}},
		{Hash: "v5", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base.Add(48 * time.Hour), Parents: 1, Files: []FileChange{{Path: "web/app.css", Added: 12}}},
		{Hash: "v6", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base.Add(96 * time.Hour), Parents: 1, Files: []FileChange{{Path: "web/panel.tsx", Added: 30}}},
		{Hash: "g1", AuthorName: "dev", AuthorEmail: "d@e.com", Time: base.Add(10 * time.Hour), Parents: 1, Files: []FileChange{{Path: "api/handler.go", Added: 15}}},
	}
	opts := Options{
		Scopes:   []Scope{t1Scope("web", "web"), t1Scope("api", "api")},
		Eligible: func(p string) bool { return strings.HasSuffix(p, ".go") },
		End:      base.Add(100 * time.Hour),
		Snapshot: "snap-vis",
	}
	sigs := Compute(commits, opts)
	assertValidDescriptive(t, sigs)

	vis := findSignal(t, sigs, "scout.visual_churn@1", "web", "2026-Q1")
	assertFloatNear(t, "visual_churn", vis.Value, 0.6)
	if vis.Detail["visual_churn_lines"] != 122 || vis.Detail["visual_files_touched"] != 3 {
		t.Fatalf("visual_churn detail = %+v", vis.Detail)
	}
	byExt := vis.Detail["by_extension"].(map[string]any)
	if byExt[".html"] == nil || byExt[".css"] == nil || byExt[".tsx"] == nil {
		t.Fatalf("by_extension = %+v", byExt)
	}
	assertMissing(t, "api visual_churn", findSignal(t, sigs, "scout.visual_churn@1", "api", "2026-Q1"), domain.SignalUnmeasured)
	assertMissing(t, "few visual changes", findSignal(t, Compute(commits[:3], opts), "scout.visual_churn@1", "web", "2026-Q1"), domain.SignalInsufficient)
}

func TestHasCoChangeSiblingWindowBounds(t *testing.T) {
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	mk := func(dt time.Duration, paths ...string) change {
		files := make([]FileChange, 0, len(paths))
		for _, p := range paths {
			files = append(files, FileChange{Path: p, Added: 1})
		}
		return change{t: base.Add(dt), files: files}
	}
	target := mk(0, "pkg/a.go")
	all := []change{
		mk(-time.Hour, "pkg/earlier.go"),
		mk(0, "pkg/same_ts.go"),
		mk(time.Hour, "pkg/a.go"),
		mk(CoChangeHorizon, "pkg/at_edge.go"),
		mk(CoChangeHorizon+time.Second, "pkg/too_late.go"),
	}
	if !hasCoChangeSibling(target, all) {
		t.Fatal("expected sibling at exact 24h boundary to match")
	}
	withoutEdge := []change{all[0], all[1], all[2], all[4]}
	if hasCoChangeSibling(target, withoutEdge) {
		t.Fatal("expected commits <=t, same-file, or >24h not to match")
	}
	if !hasCoChangeSibling(mk(0, "pkg/a.go", "pkg/b.go"), nil) {
		t.Fatal("same-commit multi-file change should match immediately")
	}
	if hasCoChangeSibling(mk(0), all) {
		t.Fatal("empty change should not match")
	}
}

func TestCoChangeCouplingExcludesIncompleteHorizon(t *testing.T) {
	base := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	opts := Options{Scopes: []Scope{t1Scope("pkg", "pkg")}, Snapshot: "snap-horizon"}

	// (a) All 25 changes fall inside the final 24h before the latest commit -> insufficient.
	recentOnly := make([]Commit, 0, 25)
	for i := 0; i < 25; i++ {
		recentOnly = append(recentOnly, Commit{
			Hash: fmt.Sprintf("rec%02d", i), AuthorName: "dev", AuthorEmail: "d@e.com",
			Time: base.Add(time.Duration(i) * 30 * time.Minute), Parents: 1,
			Files: []FileChange{{Path: "pkg/solo.go", Added: 1}},
		})
	}
	recentSigs := Compute(recentOnly, opts)
	assertValidDescriptive(t, recentSigs)
	recCC := findSignal(t, recentSigs, "scout.cochange_coupling@1", "pkg", "2026-Q1")
	assertMissing(t, "all-recent history", recCC, domain.SignalInsufficient)
	if recCC.Detail["observed"] != 0 || recCC.Detail["coupled"] != 0 {
		t.Fatalf("all-recent detail = %+v, want observed=0 coupled=0", recCC.Detail)
	}

	// (b) Mix of 20 complete-horizon changes (10 coupled, 10 uncoupled) and 6 final-24h changes.
	mixed := buildMixedHorizonCommits(base)
	mixedSigs := Compute(mixed, opts)
	assertValidDescriptive(t, mixedSigs)
	mixCC := findSignal(t, mixedSigs, "scout.cochange_coupling@1", "pkg", "2026-Q1")
	assertFloatNear(t, "mixed cochange_coupling", mixCC.Value, 0.5)
	assertFloatNear(t, "mixed numerator", mixCC.Numerator, 10)
	assertFloatNear(t, "mixed denominator", mixCC.Denominator, 20)
	if mixCC.Detail["coupled"] != 10 || mixCC.Detail["observed"] != 20 {
		t.Fatalf("mixed detail = %+v, want coupled=10 observed=20", mixCC.Detail)
	}

	// Dropping one complete-horizon commit leaves 25 total changes but only 19 observed (<20).
	borderSigs := Compute(mixed[1:], opts)
	assertValidDescriptive(t, borderSigs)
	borderCC := findSignal(t, borderSigs, "scout.cochange_coupling@1", "pkg", "2026-Q1")
	assertMissing(t, "19 observed + 6 incomplete", borderCC, domain.SignalInsufficient)
	if borderCC.Detail["observed"] != 19 || borderCC.Detail["coupled"] != 9 {
		t.Fatalf("border detail = %+v, want coupled=9 observed=19", borderCC.Detail)
	}
}

func buildMixedHorizonCommits(base time.Time) []Commit {
	commits := make([]Commit, 0, 26)
	for i := 0; i < 10; i++ {
		t0 := base.Add(time.Duration(i*48) * time.Hour)
		commits = append(commits,
			Commit{Hash: fmt.Sprintf("ca%02d", i), AuthorName: "dev", AuthorEmail: "d@e.com", Time: t0, Parents: 1,
				Files: []FileChange{{Path: "pkg/a.go", Added: 2}}},
			Commit{Hash: fmt.Sprintf("cb%02d", i), AuthorName: "dev", AuthorEmail: "d@e.com", Time: t0.Add(4 * time.Hour), Parents: 1,
				Files: []FileChange{{Path: "pkg/b.go", Added: 2}}},
		)
	}
	for j := 0; j < 5; j++ {
		commits = append(commits, Commit{
			Hash: fmt.Sprintf("tail%02d", j), AuthorName: "dev", AuthorEmail: "d@e.com",
			Time: base.Add(time.Duration(500+j*2) * time.Hour), Parents: 1,
			Files: []FileChange{{Path: "pkg/solo.go", Added: 1}},
		})
	}
	commits = append(commits, Commit{
		Hash: "tail05", AuthorName: "dev", AuthorEmail: "d@e.com",
		Time: base.Add(510 * time.Hour), Parents: 1,
		Files: []FileChange{{Path: "pkg/x.go", Added: 1}, {Path: "pkg/y.go", Added: 1}},
	})
	return commits
}
