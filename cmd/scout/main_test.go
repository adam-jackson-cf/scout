package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"scout/internal/domain"
	"scout/internal/engine"
	"scout/internal/issues"
	"scout/internal/state"
	"scout/internal/state/statetest"
)

func TestHasMatchingObservationIntersectsFamilyAndRun(t *testing.T) {
	root := t.TempDir()
	seedObservedIssue(t, root, "run-1", domain.FamilySecurity, "a.go")
	seedObservedIssue(t, root, "run-2", domain.FamilyArchitecture, "b.go")
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"--family", "architecture"}, []string{"b.go"}},
		{[]string{"--family", "architecture", "--run", "run-2"}, []string{"b.go"}},
		{[]string{"--family", "architecture", "--run", "run-1"}, nil},
	} {
		if got := listedIssueFiles(t, root, tc.args); !slices.Equal(got, tc.want) {
			t.Errorf("issues %v listed files %v, want %v", tc.args, got, tc.want)
		}
	}
}

func seedObservedIssue(t *testing.T, root, runID string, family domain.Family, path string) {
	t.Helper()
	ctx := context.Background()
	store, err := state.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, store)
	at := time.Date(2026, time.June, 30, 12, 0, 0, 0, time.UTC)
	snapshot := domain.Snapshot{RepositoryID: "repository", WorktreeDigest: "worktree-" + runID, IgnoreRulesDigest: "ignore", ExclusionsDigest: "exclude"}
	scope := domain.Scope{Kind: domain.ScopeRepository, SelectedFamilies: []domain.Family{family}}
	category := string(family) + ":test"
	location := domain.SourceRange{Path: path, StartLine: 1, EndLine: 1}
	observation := domain.Observation{
		ObservationID: "observation-" + runID, RunID: runID, Source: "scanner", Family: family, OriginalCategory: category,
		RuleID: "rule", RuleVersion: "1", SourceSeverity: domain.SeverityHigh, EffectiveSeverity: domain.SeverityHigh,
		Confidence: domain.ConfidenceHigh, Mechanism: "unsafe path", Evidence: []domain.Evidence{{Location: location, RedactedQuote: "x"}},
		Validated: true, ObservedAt: at,
	}
	coverage := domain.Coverage{
		Key: domain.CoverageKey{FilePath: path, Family: family, Category: category}, Status: domain.CoverageFlagged,
		ObservationIDs: []string{observation.ObservationID}, Reason: "test", InspectedRanges: []domain.SourceRange{location},
	}
	plan := domain.Plan{PlanID: "plan-" + runID, RunID: runID, Snapshot: snapshot, Scope: scope, CreatedAt: at}
	run := domain.Run{RunID: runID, PlanID: plan.PlanID, Snapshot: snapshot, Scope: scope, State: domain.RunPartial, StartedAt: at, FinishedAt: &at, Coverage: []domain.Coverage{coverage}}
	statetest.SeedRun(t, ctx, store, statetest.Seed{Plan: plan, Run: run, Observations: []domain.Observation{observation}})
	if _, err := issues.Correlate(ctx, store, run, []domain.Observation{observation}); err != nil {
		t.Fatal(err)
	}
}

func listedIssueFiles(t *testing.T, root string, filter []string) []string {
	t.Helper()
	out, code := captureStdout(t, func() int {
		return run(t.Context(), append([]string{"issues", "--root", root, "--json"}, filter...))
	})
	if code != exitComplete {
		t.Fatalf("scout issues %v exit %d: %s", filter, code, out)
	}
	var reply struct {
		Result []domain.Issue `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		t.Fatalf("decode issues JSON: %v\n%s", err, out)
	}
	var files []string
	for _, issue := range reply.Result {
		files = append(files, issue.Files...)
	}
	return files
}

func TestTriageRejectsUnauditedMutation(t *testing.T) {
	root := t.TempDir()
	args := []string{"triage", "--root", root, "--id", "test-issue", "--state", "investigating", "--actor", "reviewer", "--reason", "triage"}
	if code := run(t.Context(), args); code != exitUnavailable {
		t.Fatalf("unauthorized triage returned exit %d, want %d", code, exitUnavailable)
	}
	if _, err := os.Stat(filepath.Join(root, ".scout")); !os.IsNotExist(err) {
		t.Fatalf("unauthorized triage opened the state store: stat returned %v", err)
	}
}

func TestArtifactInRunRequiresARecordedArtifact(t *testing.T) {
	run := domain.Run{ArtifactRefs: []domain.SafeArtifactRef{{ArtifactID: "artifact-1"}}}
	if _, err := artifactInRun(run, "artifact-1"); err != nil {
		t.Fatalf("recorded artifact was rejected: %v", err)
	}
	if _, err := artifactInRun(run, "artifact-2"); err == nil {
		t.Fatal("unrecorded artifact was accepted")
	}
}

func TestUnknownCommandIsUnavailable(t *testing.T) {
	if code := run(context.Background(), []string{"no-such-command"}); code != exitUnavailable {
		t.Fatalf("unknown command exit = %d, want %d", code, exitUnavailable)
	}
}

func TestJSONOutcomeExitAgreement(t *testing.T) {
	var out bytes.Buffer
	code := emit(&commonFlags{json: true, stdout: &out}, "gated", engine.ExitGated, nil, nil)
	var report outcome
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("decode JSON outcome: %v", err)
	}
	if code != 1 || report.ExitCode != code || report.Status != "gated" {
		t.Fatalf("gated outcome = %#v with code %d, want gated JSON and exit 1", report, code)
	}
}
