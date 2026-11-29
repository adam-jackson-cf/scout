package testrun

import (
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

func approval(path, expires string) string {
	return "[[exception]]\nrule = \"TEST.tier-selectors\"\ncheck = \"test.deferral\"\npath = \"" + path + "\"\nreason = \"r\"\napproved_by = \"owner\"\nexpires = \"" + expires + "\"\n"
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
	if got := problems(fs); !strings.Contains(got, "approves deferrals by path") || !strings.Contains(got, "TestSlow is deferred (t1-deferred)") {
		t.Fatalf("got %v", fs)
	}
}

func TestApprovalNamingNoDeferredTestIsStale(t *testing.T) {
	fs := deferralFindings(deferralRun(t, approval("a/slow_test.go::TestSlow", "2999-12-31")), deferredCollection("boundary"))
	if !strings.Contains(problems(fs), "no deferred test has that ID") {
		t.Fatalf("stale approval passed: %v", fs)
	}
}

func TestDeferralApprovalNeedsTheDeferralCheck(t *testing.T) {
	noCheck := strings.Replace(approval("a/slow_test.go::TestSlow", "2999-12-31"), "check = \"test.deferral\"\n", "", 1)
	if fs := deferralFindings(deferralRun(t, noCheck), deferredCollection("boundary && deferred")); !strings.Contains(problems(fs), "TestSlow is deferred (t2-deferred) without") {
		t.Fatalf("an exception without check = \"test.deferral\" approved the deferral: %v", fs)
	}
}
