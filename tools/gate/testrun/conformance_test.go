//go:build boundary

package testrun

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"scout/tools/gate/check"
)

func fixtureRun(t *testing.T, fixture string) *check.Run {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	deadline, _ := t.Deadline()
	if raw := os.Getenv(check.DeadlineEnv); raw != "" {
		outer, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t.Fatal(err)
		}
		// Cancel the nested process groups before the outer command kills this test.
		outer = outer.Add(-2 * time.Second)
		if deadline.IsZero() || outer.Before(deadline) {
			deadline = outer
		}
	}
	ctx := t.Context()
	if !deadline.IsZero() {
		bounded, cancel := context.WithDeadline(ctx, deadline)
		t.Cleanup(cancel)
		ctx = bounded
	}
	return &check.Run{Deadline: ctx, Root: root, Mode: check.CI, Paths: []string{filepath.Join("tools", "gate", "testdata", "conformance", fixture)}, Explicit: true, TempDir: t.TempDir()}
}

func TestFixtureRunInheritsCommandDeadline(t *testing.T) {
	deadline := time.Now().Add(-time.Second)
	ctx, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()
	cmd := check.Command(ctx, "", []string{check.DeadlineEnv + "=stale"}, "go", "version")
	for _, entry := range cmd.Environ() {
		if value, ok := strings.CutPrefix(entry, check.DeadlineEnv+"="); ok {
			t.Setenv(check.DeadlineEnv, value)
		}
	}
	fixture := fixtureRun(t, "t1-clean").Context()
	if got, ok := fixture.Deadline(); !ok || !got.Before(deadline) || fixture.Err() != context.DeadlineExceeded {
		t.Fatalf("fixture context has deadline %v and error %v, want a deadline before %v and immediate cancellation", got, fixture.Err(), deadline)
	}
}

func TestRunReportConformanceCasesProduceTheirVerdicts(t *testing.T) {
	for id, want := range isolationCases(t) {
		t.Run(id, func(t *testing.T) {
			findings, err := runTests(fixtureRun(t, id))
			if err != nil {
				t.Fatal(err)
			}
			got := rules(findings)
			if want == "" && len(findings) > 0 || want != "" && !got[want] {
				t.Fatalf("%s: findings %v, want rule %q", id, findings, want)
			}
		})
	}
}

func isolationCases(t *testing.T) map[string]string {
	t.Helper()
	cases := map[string]string{"t1-clean": "", "user-data-temporary-home": ""}
	if runtime.GOOS == "linux" {
		ns, err := os.Readlink("/proc/self/ns/net")
		if err != nil {
			t.Fatal(err)
		}
		home, err := accountHome()
		if err != nil {
			t.Fatal(err)
		}
		home, err = realPath(home)
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("SCOUT_CONFORMANCE_HOST_NETNS", ns)
		t.Setenv("SCOUT_CONFORMANCE_REAL_HOME", home)
		cases["t1-network"], cases["user-data-write"] = "", ""
		return cases
	}
	cases["t1-network"] = "TEST.t1-isolation"
	cases["t1-process"] = "TEST.t1-isolation"
	cases["t1-teardown-process"] = "TEST.t1-isolation"
	cases["t1-swallowed-violation"] = "TEST.t1-isolation"
	cases["user-data-write"] = "TEST.user-data-guard"
	return cases
}

func TestRuntimeSkipKeepsItsOutcomeAndReasonInTheReport(t *testing.T) {
	r := fixtureRun(t, "runtime-skip-recorded")
	findings, err := runTests(r)
	if err != nil {
		t.Fatal(err)
	}
	if !rules(findings)["TEST.no-evasion"] {
		t.Fatalf("skip must be a finding: %v", findings)
	}
	rep, err := ReadReport(filepath.Join(r.TempDir, "report-t1.xml"))
	if err != nil {
		t.Fatal(err)
	}
	c := rep.Suites[0].Cases[0]
	if c.Outcome() != "skip" || c.Reason() != "waiting on vendor fix" {
		t.Fatalf("record = %s %q", c.Outcome(), c.Reason())
	}
}

func TestEmptyTierCollectionIsAFinding(t *testing.T) {
	findings, err := runTiers(fixtureRun(t, "empty-collection"))
	if err != nil {
		t.Fatal(err)
	}
	if !rules(findings)["TEST.failure-propagation"] {
		t.Fatalf("empty collection must fail: %v", findings)
	}
}

func TestTierListingSelectsExactlyItsTests(t *testing.T) {
	r := fixtureRun(t, "tier-selection")
	findings, err := runTiers(r)
	if err != nil || len(findings) > 0 {
		t.Fatalf("tiers: %v %v", findings, err)
	}
	s := sessionFor(r)
	got := map[string][]string{}
	for tier, keys := range s.list.byTier {
		for key := range keys {
			got[tier] = append(got[tier], s.list.byKey[key].ID())
		}
		sort.Strings(got[tier])
	}
	base := "tools/gate/testdata/conformance/tier-selection/engine/"
	if len(got[TierT1]) != 1 || got[TierT1][0] != base+"engine_test.go::TestFastTotal" {
		t.Fatalf("t1 = %v", got[TierT1])
	}
	if len(got[TierT2]) != 1 || got[TierT2][0] != base+"large_input_test.go::TestTotalOfLargeInputStaysExact" {
		t.Fatalf("t2 = %v", got[TierT2])
	}
}
