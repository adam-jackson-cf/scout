package testrun

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"scout/tools/gate/check"
	"scout/tools/gate/proof"
	"scout/tools/gate/testsource"
)

func deferralRun(t *testing.T, exceptions string) *check.Run {
	t.Helper()
	file := filepath.Join(t.TempDir(), "proofs.toml")
	if err := os.WriteFile(file, []byte(exceptions), 0o600); err != nil {
		t.Fatal(err)
	}
	pf, err := proof.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	return &check.Run{Root: "/repo", Mode: check.CI, Proofs: pf}
}

const budgetReason = "runs in the nightly later job; breaks the 30 s T1 budget"

func approval(path, expires string) string {
	return approvalWith(path, expires, "test.deferral", budgetReason)
}

func approvalWith(path, expires, check, reason string) string {
	checkLine := ""
	if check != "" {
		checkLine = "check = \"" + check + "\"\n"
	}
	return "[[exception]]\nrule = \"TEST.tier-selectors\"\n" + checkLine + "path = \"" + path + "\"\nreason = \"" + reason + "\"\napproved_by = \"owner\"\nexpires = \"" + expires + "\"\n"
}

func deferredCollection(constraint string) *testsource.Collection {
	tiers := testsource.Tiers{Boundary: "boundary", Deferred: "deferred"}
	return &testsource.Collection{Root: "/repo", Tiers: tiers, Tests: []testsource.StaticTest{{Display: "a/slow_test.go", File: "a/slow_test.go", Name: "TestSlow", Constraint: constraint}}}
}

func problems(fs []check.Finding) string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Problem)
	}
	return strings.Join(out, "; ")
}

func TestDeferredTestNeedsAnUnexpiredTestIDApproval(t *testing.T) {
	col := deferredCollection("boundary && deferred")
	if fs := deferralFindings(deferralRun(t, ""), col); !strings.Contains(problems(fs), "TestSlow is deferred (t2-deferred) without") {
		t.Fatalf("unapproved deferral passed: %v", fs)
	}
	if fs := deferralFindings(deferralRun(t, approval("a/slow_test.go::TestSlow", "2999-12-31")), col); len(fs) != 0 {
		t.Fatalf("approved deferral rejected: %v", fs)
	}
	if fs := deferralFindings(deferralRun(t, approval("a/slow_test.go::TestSlow", "2000-01-01")), col); !strings.Contains(problems(fs), "without an unexpired") {
		t.Fatalf("expired approval still applied: %v", fs)
	}
}

func TestDeferralApprovalByPathGlobIsRejected(t *testing.T) {
	fs := deferralFindings(deferralRun(t, approval("a/**", "2999-12-31")), deferredCollection("deferred"))
	if got := problems(fs); !strings.Contains(got, "approves deferrals by a path glob") || !strings.Contains(got, "TestSlow is deferred (t1-deferred)") {
		t.Fatalf("got %v", fs)
	}
}

func TestDeferralApprovedByFileCoversItsTests(t *testing.T) {
	if fs := deferralFindings(deferralRun(t, approval("a/slow_test.go", "2999-12-31")), deferredCollection("boundary && deferred")); len(fs) != 0 {
		t.Fatalf("file approval rejected: %v", fs)
	}
	if fs := deferralFindings(deferralRun(t, approval("a/other_test.go", "2999-12-31")), deferredCollection("boundary && deferred")); !strings.Contains(problems(fs), "TestSlow is deferred (t2-deferred) without") {
		t.Fatalf("approval of another file covered the test: %v", fs)
	}
}

func TestApprovalNamingNoDeferredTestIsStale(t *testing.T) {
	fs := deferralFindings(deferralRun(t, approval("a/slow_test.go::TestSlow", "2999-12-31")), deferredCollection("boundary"))
	if !strings.Contains(problems(fs), "no deferred test has that ID") {
		t.Fatalf("stale approval passed: %v", fs)
	}
}

func TestFileApprovalWithNoDeferredTestInItIsStale(t *testing.T) {
	fs := deferralFindings(deferralRun(t, approval("a/slow_test.go", "2999-12-31")), deferredCollection("boundary"))
	if !strings.Contains(problems(fs), "a/slow_test.go approves the deferrals in a file, but no deferred test is in that file") {
		t.Fatalf("stale file approval passed: %v", fs)
	}
}

func TestDeferralApprovalWithoutACheckApproves(t *testing.T) {
	noCheck := approvalWith("a/slow_test.go::TestSlow", "2999-12-31", "", budgetReason)
	if fs := deferralFindings(deferralRun(t, noCheck), deferredCollection("boundary && deferred")); len(fs) != 0 {
		t.Fatalf("an exception without a check did not approve the deferral: %v", fs)
	}
}

func TestDeferralApprovalForAnotherCheckDoesNotApprove(t *testing.T) {
	other := approvalWith("a/slow_test.go::TestSlow", "2999-12-31", "test.evasion", budgetReason)
	if fs := deferralFindings(deferralRun(t, other), deferredCollection("boundary && deferred")); !strings.Contains(problems(fs), "TestSlow is deferred (t2-deferred) without") {
		t.Fatalf("an exception for another check approved the deferral: %v", fs)
	}
}

func TestDeferralReasonNamesAJobAndABudgetOrMissingEnvironment(t *testing.T) {
	for _, tc := range []struct {
		reason string
		valid  bool
	}{
		{budgetReason, true},
		{"runs in the later workflow; needs a Postgres service that the commit hook lacks", true},
		{"runs in the gate job", false},
		{"too slow; breaks the 30 s budget", false},
		{"runs in the later job; needs Postgres", false},
		{"runs in the gate job; fits within the 30 s budget", false},
		{"runs in the nightly job; breaks the cache\\n30 s is the ordinary runtime", false},
		{"runs in the gate job; has no budget to break", false},
		{"runs in the nightly job; it has no budget; the test requires Postgres", false},
		{"runs in the later job; needs Postgres and has no budget", false},
		{"runs in the nightly job; the test requires Postgres and lacks a CI budget", false},
		{"runs in the nightly job; needs Postgres; the budget is missing", false},
		{"Canary fixture for the test.deferral check, run only by the proofs job's canaries; it needs the canary fixture repository, which the hook and the gate job lack.", true},
		{"exceeds the 30 s T1 budget in the gate job", true},
		{"runs in the later job; the 30 s budget is exceeded", true},
	} {
		fs := deferralFindings(deferralRun(t, approvalWith("a/slow_test.go::TestSlow", "2999-12-31", "test.deferral", tc.reason)), deferredCollection("boundary && deferred"))
		if got := len(fs) == 0; got != tc.valid {
			t.Fatalf("reason %q: valid = %v, want %v: %v", tc.reason, got, tc.valid, fs)
		}
	}
}

const deferralSettings = `schema = 1

[layout]
exclude = []
fixtures_dir = "testdata"

[layout.test_tiers]
boundary_tag = "boundary"
deferred_tag = "deferred"
package_timeout = "60s"
`

func deferralCase(t *testing.T, fixture, exceptions string) []check.Finding {
	t.Helper()
	r := deferralRun(t, deferralSettings+exceptions)
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	r.Root, r.Explicit, r.TempDir = root, true, t.TempDir()
	r.Paths = []string{filepath.Join("tools", "gate", "testdata", "conformance", fixture)}
	col, err := testsource.Collect(r)
	if err != nil {
		t.Fatal(err)
	}
	return deferralFindings(r, col)
}

func TestDeferralConformanceCasesProduceTheirVerdicts(t *testing.T) {
	const file = "tools/gate/testdata/conformance/%s/engine/large_input_test.go"
	for _, tc := range []struct {
		id      string
		path    string
		finding bool
	}{
		{"deferral-approved-by-file", file, false},
		{"deferral-approved-by-test-id", file + "::TestTotalOfLargeInputStaysExact", false},
		{"deferral-unapproved", "", true},
	} {
		t.Run(tc.id, func(t *testing.T) {
			exceptions := ""
			if tc.path != "" {
				exceptions = approval(fmt.Sprintf(tc.path, tc.id), "2999-12-31")
			}
			fs := deferralCase(t, tc.id, exceptions)
			if got := strings.Contains(problems(fs), "TestTotalOfLargeInputStaysExact is deferred"); got != tc.finding || !tc.finding && len(fs) > 0 {
				t.Fatalf("%s: finding = %v, want %v: %v", tc.id, got, tc.finding, fs)
			}
		})
	}
}
