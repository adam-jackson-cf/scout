package testrun

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"scout/tools/gate/check"
	"scout/tools/gate/testsource"
)

const (
	deferralRule  = "TEST.tier-selectors"
	deferralCheck = "test.deferral"
)

func deferralFindings(r *check.Run, col *testsource.Collection) []check.Finding {
	var out []check.Finding
	approved := map[string]bool{}
	for _, e := range r.Proofs.Active(deferralRule, deferralCheck) {
		if e.Check != deferralCheck {
			continue
		}
		if !e.IsTestID() {
			out = append(out, check.Finding{File: "proofs.toml", Rule: deferralRule, Problem: fmt.Sprintf("[[exception]] %s approves deferrals by path; a deferral approval names one test", e.Path), Fix: "set path to the deferred test's ID <file>::<TestName>, one exception per test"})
			continue
		}
		approved[e.Path] = true
	}
	deferred := map[string]bool{}
	for _, t := range col.Tests {
		tier := expectedTier(t.Constraint, col.Tiers)
		if tier != TierT1Deferred && tier != TierT2Deferred {
			continue
		}
		deferred[t.ID()] = true
		if !approved[t.ID()] {
			out = append(out, check.Finding{File: t.Display, Rule: deferralRule, Problem: fmt.Sprintf("%s is deferred (%s) without an unexpired [[exception]] approving it", t.Name, tier),
				Fix: fmt.Sprintf("remove the %s tag, or record the owner's approval as [[exception]] rule = %q, check = %q, path = %q, with the reason and the budget it breaks", col.Tiers.Deferred, deferralRule, deferralCheck, t.ID())})
		}
	}
	return append(out, staleDeferrals(r, col, approved, deferred)...)
}

func staleDeferrals(r *check.Run, col *testsource.Collection, approved, deferred map[string]bool) []check.Finding {
	inScope := deferralScope(r, col)
	var ids []string
	for id := range approved {
		file, _, _ := strings.Cut(id, "::")
		if !deferred[id] && inScope(file) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	out := make([]check.Finding, 0, len(ids))
	for _, id := range ids {
		out = append(out, check.Finding{File: "proofs.toml", Rule: deferralRule, Problem: fmt.Sprintf("[[exception]] %s approves a deferral, but no deferred test has that ID", id), Fix: "remove the exception once the deferral is lifted, or correct its path to the deferred test's <file>::<TestName>"})
	}
	return out
}

func deferralScope(r *check.Run, col *testsource.Collection) func(string) bool {
	if col.Fixture {
		prefix := fixturePrefix(r, col)
		return func(file string) bool { return strings.HasPrefix(file, prefix) }
	}
	if r.Explicit {
		collected := map[string]bool{}
		for _, f := range col.Files {
			collected[f.Display] = true
		}
		return func(file string) bool { return collected[file] }
	}
	return func(file string) bool { return !testsource.Excluded(col.Exclude, file) }
}

func fixturePrefix(r *check.Run, col *testsource.Collection) string {
	rel, err := filepath.Rel(r.Root, col.Root)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "\x00"
	}
	return filepath.ToSlash(rel) + "/"
}
