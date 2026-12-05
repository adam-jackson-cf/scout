package engine

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"scout/internal/domain"
	"scout/internal/history"
	"scout/internal/measures"
	"scout/internal/policy"
)

func indexDeltaByPath(t *testing.T, issues []DeltaIssue, wantRule, wantCategory string) map[string]DeltaIssue {
	t.Helper()
	byPath := make(map[string]DeltaIssue, len(issues))
	for _, iss := range issues {
		byPath[iss.Path] = iss
		if iss.Rule != wantRule || iss.Claim != domain.ClaimDescriptive || iss.Mode != deltaMode {
			t.Fatalf("unexpected identity: %+v", iss)
		}
		obs := iss.observation("run-1", time.Unix(0, 0).UTC())
		if err := obs.Validate(); err != nil || obs.OriginalCategory != wantCategory {
			t.Fatalf("observation invalid or wrong category: err=%v obs=%+v", err, obs)
		}
	}
	return byPath
}

func TestPairedTestGapDeltasAcrossLanguages(t *testing.T) {
	headTests := []string{
		"internal/auth/login_test.go",
		"tests/test_billing.py",
		"pkg/test_auth.py",
		"src/ui/Button.test.tsx",
		"tests/client.spec.js",
	}
	changedProd := map[string]bool{
		"internal/auth/login.go":  true,
		"internal/auth/tokens.go": true,
		"pkg/billing.py":          true,
		"pkg/test_auth.py":        true,
		"src/ui/Button.tsx":       true,
		"src/api/client.js":       true,
		"src/lib.rs":              true,
	}
	changed := []string{
		"internal/auth/login.go", "internal/auth/tokens.go",
		"pkg/billing.py", "tests/test_billing.py", "pkg/test_auth.py",
		"src/ui/Button.tsx", "src/api/client.js", "tests/client.spec.js", "src/lib.rs",
	}
	issues := pairedTestGapDeltas(changedProd, changed, headTests, "base123")
	if len(issues) != 3 {
		t.Fatalf("want 3 paired-test gaps, got %d: %+v", len(issues), issues)
	}
	byPath := indexDeltaByPath(t, issues, "delta.paired-test-gap@1", "paired-test-gap")
	if byPath["internal/auth/login.go"].Partner != "internal/auth/login_test.go" ||
		byPath["internal/auth/tokens.go"].Partner != "" ||
		byPath["src/ui/Button.tsx"].Partner != "src/ui/Button.test.tsx" {
		t.Fatalf("unexpected partners: %+v", byPath)
	}
	if none := pairedTestGapDeltas(changedProd, changed, nil, "base123"); len(none) != 0 {
		t.Fatalf("repo without tests should emit 0 gaps, got %+v", none)
	}
}

func TestMonolithGrowthDeltas(t *testing.T) {
	in := monolithDeltaInput{
		paths: []string{
			"pkg/small.go", "pkg/growing300.go", "pkg/shrinking350.go",
			"pkg/churning350.go", "pkg/new320.go", "pkg/monolith620.go",
		},
		base: map[string]measures.FileMeasure{
			"pkg/small.go": {NLOC: 120}, "pkg/growing300.go": {NLOC: 290},
			"pkg/shrinking350.go": {NLOC: 400}, "pkg/churning350.go": {NLOC: 360},
			"pkg/monolith620.go": {NLOC: 630},
		},
		head: map[string]measures.FileMeasure{
			"pkg/small.go": {NLOC: 200}, "pkg/growing300.go": {NLOC: 320},
			"pkg/shrinking350.go": {NLOC: 350}, "pkg/churning350.go": {NLOC: 350},
			"pkg/new320.go": {NLOC: 320}, "pkg/monolith620.go": {NLOC: 620},
		},
		churnIntensity: map[string]float64{
			"pkg/shrinking350.go": 0.10, "pkg/churning350.go": 0.80, "pkg/monolith620.go": 0.60,
		},
		mergeBase: "base456",
	}
	issues := monolithGrowthDeltas(in)
	if len(issues) != 4 {
		t.Fatalf("want 4 monolith issues, got %d: %+v", len(issues), issues)
	}
	byPath := indexDeltaByPath(t, issues, "delta.monolith-growth@1", "monolith-growth")
	if byPath["pkg/growing300.go"].Threshold != history.AgentHostileNLOCWarn ||
		byPath["pkg/monolith620.go"].Threshold != history.AgentHostileNLOCHigh ||
		!strings.Contains(byPath["pkg/monolith620.go"].Title, "churn intensity") ||
		!strings.Contains(byPath["pkg/new320.go"].Title, "large file added") {
		t.Fatalf("unexpected monolith issues: %+v", byPath)
	}
	if _, flagged := byPath["pkg/shrinking350.go"]; flagged {
		t.Fatal("shrinking low-churn <600 file should not be flagged")
	}
}

func buildCoChangeAdvisoryCommits(base time.Time, siblings []string) []history.Commit {
	var commits []history.Commit
	for i := 0; i < 4; i++ {
		t0 := base.Add(time.Duration(i*72) * time.Hour)
		sibFiles := make([]history.FileChange, 0, len(siblings))
		for _, s := range siblings {
			sibFiles = append(sibFiles, history.FileChange{Path: s, Added: 2})
		}
		commits = append(commits,
			history.Commit{Hash: fmt.Sprintf("core%d", i), AuthorName: "dev", AuthorEmail: "d@e.com", Time: t0, Parents: 1, Files: []history.FileChange{{Path: "pkg/core.go", Added: 4}}},
			history.Commit{Hash: fmt.Sprintf("sib%d", i), AuthorName: "dev", AuthorEmail: "d@e.com", Time: t0.Add(2 * time.Hour), Parents: 1, Files: sibFiles},
		)
	}
	return commits
}

func TestCoChangeSiblingDeltasAndSummaryLimit(t *testing.T) {
	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	siblings := []string{"pkg/s1.go", "pkg/s2.go", "pkg/s3.go", "pkg/s4.go", "pkg/s5.go", "web/view.html", "pkg/deleted.go"}
	commits := buildCoChangeAdvisoryCommits(base, siblings)
	headExists := map[string]bool{
		"pkg/core.go": true, "pkg/s1.go": true, "pkg/s2.go": true,
		"pkg/s3.go": true, "pkg/s4.go": true, "pkg/s5.go": true, "web/view.html": true,
	}
	issues := coChangeSiblingDeltas(commits, []string{"pkg/core.go"}, headExists, "base789")
	if len(issues) != deltaCoChangeMaxHints {
		t.Fatalf("want capped %d sibling hints, got %d: %+v", deltaCoChangeMaxHints, len(issues), issues)
	}
	indexDeltaByPath(t, issues, "delta.cochange-sibling-hint@1", "cochange-sibling-hint")
	for _, iss := range issues {
		if iss.Partner == "pkg/deleted.go" {
			t.Fatal("deleted sibling must not be hinted")
		}
	}
	assertSummaryRespectsLimitForDescriptiveDeltas(t)
}

func TestCoChangeSiblingDeltasSkipDeletedBeforeCap(t *testing.T) {
	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	siblings := make([]string, 0, 18)
	for i := 1; i <= 12; i++ {
		siblings = append(siblings, fmt.Sprintf("pkg/a_del%02d.go", i))
	}
	headExists := map[string]bool{"pkg/core.go": true}
	for i := 1; i <= 6; i++ {
		p := fmt.Sprintf("pkg/z_live%d.go", i)
		siblings = append(siblings, p)
		headExists[p] = true
	}
	commits := buildCoChangeAdvisoryCommits(base, siblings)

	issues := coChangeSiblingDeltas(commits, []string{"pkg/core.go"}, headExists, "base789")
	if len(issues) != deltaCoChangeMaxHints {
		t.Fatalf("want %d live sibling hints after skipping 12 deleted siblings, got %d: %+v", deltaCoChangeMaxHints, len(issues), issues)
	}
	for i, iss := range issues {
		want := fmt.Sprintf("pkg/z_live%d.go", i+1)
		if iss.Partner != want {
			t.Fatalf("issue[%d].Partner = %q, want %q", i, iss.Partner, want)
		}
	}
}

func assertSummaryRespectsLimitForDescriptiveDeltas(t *testing.T) {
	t.Helper()
	var attributed []domain.AttributedIssue
	for i := 0; i < 25; i++ {
		attributed = append(attributed, domain.AttributedIssue{
			IssueID: fmt.Sprintf("id-%d", i), CheckID: "delta.cochange-sibling-hint@1",
			Claim: domain.ClaimDescriptive, Path: fmt.Sprintf("pkg/f%d.go", i),
			Title: "co-change sibling not edited", Severity: domain.SeverityInformational,
			Attribution: domain.AttributionIntroduced, ChangedInPR: true,
		})
	}
	md := Summary(SummaryInput{
		Gate:    domain.Gate{Status: "clean", ExitCode: 0, Profile: "guardian", Comparison: domain.ComparisonBaseline},
		Ranking: DeterministicRanking(nil, "baseline"),
		Issues:  attributed,
	})
	lines := strings.Split(strings.TrimSuffix(md, "\n"), "\n")
	if len(lines) > summaryLimit {
		t.Fatalf("Summary exceeded summaryLimit (%d > %d):\n%s", len(lines), summaryLimit, md)
	}
	if !strings.Contains(md, "(descriptive, report-only)") {
		t.Fatalf("Summary missing descriptive report-only label:\n%s", md)
	}
}

func TestEmpiricalDeltaRulesAreNeverBlockingEligible(t *testing.T) {
	rules := []string{
		DeltaPairedTestGapRule, DeltaPairedTestGapRule + "@1",
		DeltaMonolithGrowthRule, DeltaMonolithGrowthRule + "@1",
		DeltaCoChangeSiblingRule, DeltaCoChangeSiblingRule + "@1",
	}
	for _, id := range rules {
		if err := policy.ValidateEligibleID(id); err == nil {
			t.Fatalf("ValidateEligibleID(%q) unexpectedly allowed a descriptive delta rule", id)
		}
	}
	pol := policy.Default()
	raw := []domain.Issue{
		{IssueID: "i1", Rule: "delta.paired-test-gap@1", Claim: domain.ClaimDescriptive, Title: "gap", Anchor: domain.IssueAnchor{Path: "a.go"}, EffectiveSeverity: domain.SeverityInformational, State: domain.IssueOpen},
		{IssueID: "i2", Rule: "delta.monolith-growth@1", Claim: domain.ClaimDescriptive, Title: "big", Anchor: domain.IssueAnchor{Path: "b.go"}, EffectiveSeverity: domain.SeverityInformational, State: domain.IssueOpen},
		{IssueID: "i3", Rule: "delta.cochange-sibling-hint@1", Claim: domain.ClaimDescriptive, Title: "sib", Anchor: domain.IssueAnchor{Path: "c.go"}, EffectiveSeverity: domain.SeverityInformational, State: domain.IssueOpen},
	}
	head, deltas := partitionDeltaIssues(raw)
	if len(head) != 0 || len(deltas) != 3 {
		t.Fatalf("partitionDeltaIssues = head:%d deltas:%d", len(head), len(deltas))
	}
	for _, item := range deltaAttributed(pol, deltas) {
		if item.Blocking || item.WouldBlock || item.CheckStatus != string(policy.NotEligible) {
			t.Fatalf("delta issue must never block: %+v", item)
		}
	}
}

func TestBuildHistoryScopesIncludesVisualWithoutAlteringMeasuresEligibility(t *testing.T) {
	if measures.IsProductionSource("web/index.html") || measures.IsProductionSource("web/styles.css") {
		t.Fatal("measures.IsProductionSource must remain unchanged for .html/.css")
	}
	files := []domain.File{
		{Path: "pkg/core/app.go", Eligible: true},
		{Path: "web/index.html", Eligible: true},
		{Path: "web/styles.css", Eligible: true},
		{Path: "web/ignored.html", Eligible: true, Excluded: true},
	}
	scopes := buildHistoryScopes(files)
	if len(scopes) != 2 {
		t.Fatalf("want 2 scopes (pkg/core, web), got %d", len(scopes))
	}
	if !scopes[1].Contains("web/index.html") || !scopes[1].Contains("web/styles.css") || scopes[1].Contains("web/ignored.html") {
		t.Fatalf("web scope membership unexpected for anchor %q", scopes[1].Anchor)
	}
}
