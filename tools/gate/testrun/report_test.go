package testrun

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"scout/tools/gate/check"
	"scout/tools/gate/testsource"
)

func writeReport(t *testing.T, rep Report) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "report.xml")
	if err := WriteReport(path, rep); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadReportRejectsMissingInvalidAndNegativeReports(t *testing.T) {
	if _, err := ReadReport(filepath.Join(t.TempDir(), "absent.xml")); err == nil {
		t.Fatal("missing report must fail")
	}
	bad := filepath.Join(t.TempDir(), "bad.xml")
	if err := os.WriteFile(bad, []byte("<testsuites"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReport(bad); err == nil {
		t.Fatal("unparsable report must fail")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	neg := writeReport(t, Report{Timestamp: now, Suites: []Suite{{Name: "p", Cases: []Case{{Name: "TestX", Class: "p", Time: -1}}}}})
	if _, err := ReadReport(neg); err == nil {
		t.Fatal("negative duration must fail")
	}
	if _, err := ReadReport(writeReport(t, Report{Timestamp: "yesterday"})); err == nil {
		t.Fatal("invalid timestamp must fail")
	}
}

func TestNormaliseFailsTheTestAKilledBinaryWasRunning(t *testing.T) {
	events := []event{
		{Action: "run", Package: "p", Test: "TestDone"},
		{Action: "pass", Package: "p", Test: "TestDone", Elapsed: 0.1},
		{Action: "run", Package: "p", Test: "TestStarts"},
		{Action: "output", Package: "p", Output: "signal: killed\n"},
		{Action: "fail", Package: "p", Elapsed: 0.2},
	}
	rep := Normalise(TierT1, "guard", result{started: time.Now()}, events)
	cases := rep.Suites[0].Cases
	if len(cases) != 2 || cases[0].Outcome() != "pass" || cases[1].Outcome() != "fail" || !killed(cases[1]) {
		t.Fatalf("cases = %+v", cases)
	}
}

func TestASkipKeepsOnlyItsOwnReason(t *testing.T) {
	events := []event{
		{Action: "run", Package: "p", Test: "TestLive"},
		{Action: "output", Package: "p", Test: "TestLive", Output: "=== RUN   TestLive\n"},
		{Action: "output", Package: "p", Test: "TestLive", Output: "    live_test.go:8: setup complete\n"},
		{Action: "output", Package: "p", Test: "TestLive", Output: "    live_test.go:9: waiting on vendor fix\n"},
		{Action: "output", Package: "p", Test: "TestLive", Output: "        tracked upstream\n"},
		{Action: "output", Package: "p", Test: "TestLive", Output: "--- SKIP: TestLive (0.00s)\n"},
		{Action: "skip", Package: "p", Test: "TestLive"},
		{Action: "run", Package: "p", Test: "TestBare"},
		{Action: "output", Package: "p", Test: "TestBare", Output: "=== RUN   TestBare\n"},
		{Action: "output", Package: "p", Test: "TestBare", Output: "    bare_test.go:6: \n"},
		{Action: "output", Package: "p", Test: "TestBare", Output: "--- SKIP: TestBare (0.00s)\n"},
		{Action: "skip", Package: "p", Test: "TestBare"},
		{Action: "pass", Package: "p", Elapsed: 0.1},
	}
	cases := Normalise(TierT1, "guard", result{started: time.Now()}, events).Suites[0].Cases
	if len(cases) != 2 || cases[0].Reason() != "waiting on vendor fix\ntracked upstream" || cases[1].Reason() != "skipped" {
		t.Fatalf("cases = %+v", cases)
	}
}

func syntheticSession() *session {
	st := testsource.StaticTest{ImportPath: "p", Name: "TestSlowPath", Display: "p/slow_test.go"}
	other := testsource.StaticTest{ImportPath: "p", Name: "TestSkipped", Display: "p/skip_test.go"}
	return &session{list: &listing{byKey: map[string]testsource.StaticTest{"p.TestSlowPath": st, "p.TestSkipped": other}}, realHome: "/home/u"}
}

func TestJudgeReportFailsSkippedMissingAndFailedTests(t *testing.T) {
	rep := Report{Exit: 1, Suites: []Suite{{Name: "p", Cases: []Case{{Name: "TestSkipped", Class: "p", Skipped: &Message{Message: "tool missing"}}}}}}
	want := map[string]bool{"p.TestSkipped": true, "p.TestSlowPath": true}
	got := rules(judgeReport(syntheticSession(), TierT1, rep, want))
	if !got["TEST.no-evasion"] || !got["TEST.failure-propagation"] {
		t.Fatalf("rules = %v", got)
	}
	exitOnly := judgeReport(syntheticSession(), TierT1, Report{Exit: 2}, map[string]bool{})
	if len(exitOnly) != 1 || exitOnly[0].Rule != "TEST.failure-propagation" {
		t.Fatalf("an exit without a recorded failure must fail: %v", exitOnly)
	}
}

func rules(fs []check.Finding) map[string]bool {
	out := map[string]bool{}
	for _, f := range fs {
		out[f.Rule] = true
	}
	return out
}
