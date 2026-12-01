package testrun

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"scout/tools/gate/check"
	"scout/tools/gate/proof"
	"scout/tools/gate/testsource"
)

const (
	deferralRule  = "TEST.tier-selectors"
	deferralCheck = "test.deferral"
	reasonRule    = "a deferral reason names the job that runs the test (the word job or workflow) and either the budget it breaks (breaks, exceeds, over, beyond or too slow for, followed in the same clause by budget, time limit, timeout or a duration such as 30 s, or the budget is exceeded or broken) or the environment it needs (needs, requires or environment) and, in the same clause, the point that lacks it (lacks, without, missing, unavailable or has no, where a missing budget does not count)"
)

var (
	reasonJob     = regexp.MustCompile(`(?i)\b(job|workflow)s?\b`)
	reasonBudget  = regexp.MustCompile(`(?i)\b(breaks?|breaking|broke|exceeds?|exceeded|exceeding|over|beyond|too slow for)\b[^.;\n]{0,60}?(\bbudget\b|\btime ?limit\b|\btimeout\b|\b\d+(\.\d+)?\s*(ms|s|sec|secs|seconds?|m|min|mins|minutes?|h|hours?)\b)|\b(budget|time ?limit|timeout)\s+(is|are|was|gets)\s+(exceeded|broken)\b`)
	reasonNeeds   = regexp.MustCompile(`(?i)\b(needs?|requires?|environment)\b`)
	reasonLacking = regexp.MustCompile(`(?i)\b(lacks?|without|missing|unavailable|has no|have no)\b`)
	noBudget      = regexp.MustCompile(`(?i)\b(lacks?|lacking|without|missing|unavailable|has no|have no)\s+(\w+\s+){0,3}?budget\b|\bbudget\s+(is|are|was)\s+(missing|unavailable|lacking)\b`)
	clauseBreak   = regexp.MustCompile(`;|\.\s|\.$|\n`)
)

type deferralApprovals struct {
	ids   map[string]bool
	files map[string]bool
}

func (a deferralApprovals) covers(t testsource.StaticTest) bool {
	return a.ids[t.ID()] || a.files[t.Display]
}

func deferralFindings(r *check.Run, col *testsource.Collection) []check.Finding {
	approved, out := readDeferralApprovals(r)
	deferred := map[string]bool{}
	deferredFiles := map[string]bool{}
	for _, t := range col.Tests {
		tier := expectedTier(t.Constraint, col.Tiers)
		if tier != TierT1Deferred && tier != TierT2Deferred {
			continue
		}
		deferred[t.ID()], deferredFiles[t.Display] = true, true
		if !approved.covers(t) {
			out = append(out, check.Finding{File: t.Display, Rule: deferralRule, Problem: fmt.Sprintf("%s is deferred (%s) without an unexpired [[exception]] approving it", t.Name, tier),
				Fix: fmt.Sprintf("remove the %s tag, or record the owner's approval as [[exception]] rule = %q, check = %q, path = %q (or the test file %q), with a reason: %s", col.Tiers.Deferred, deferralRule, deferralCheck, t.ID(), t.Display, reasonRule)})
		}
	}
	inScope := deferralScope(r, col)
	out = append(out, staleDeferrals(approved.ids, deferred, inScope, "approves a deferral, but no deferred test has that ID")...)
	return append(out, staleDeferrals(approved.files, deferredFiles, inScope, "approves the deferrals in a file, but no deferred test is in that file")...)
}

func readDeferralApprovals(r *check.Run) (deferralApprovals, []check.Finding) {
	approved := deferralApprovals{ids: map[string]bool{}, files: map[string]bool{}}
	var out []check.Finding
	for _, e := range r.Proofs.Active(deferralRule, deferralCheck) {
		switch {
		case e.IsTestID():
			approved.ids[e.Path] = true
		case exactTestFile(e.Path):
			approved.files[e.Path] = true
		default:
			out = append(out, check.Finding{File: "proofs.toml", Rule: deferralRule, Problem: fmt.Sprintf("[[exception]] %s approves deferrals by a path glob or a path that is not a test file; a deferral approval names one test or one test file", e.Path), Fix: "set path to the deferred test's ID <file>::<TestName> or to its exact _test.go file, never a glob"})
			continue
		}
		if !deferralReason(e) {
			out = append(out, check.Finding{File: "proofs.toml", Rule: deferralRule, Problem: fmt.Sprintf("[[exception]] %s gives a deferral reason that names no job and no budget or missing environment", e.Path), Fix: "rewrite the reason so that " + reasonRule})
		}
	}
	return approved, out
}

func exactTestFile(path string) bool {
	return strings.HasSuffix(path, "_test.go") && !strings.ContainsAny(path, "*?[")
}

func deferralReason(e proof.Exception) bool {
	if !reasonJob.MatchString(e.Reason) {
		return false
	}
	return reasonBudget.MatchString(e.Reason) || missingEnvironment(e.Reason)
}

func missingEnvironment(reason string) bool {
	for _, clause := range clauseBreak.Split(reason, -1) {
		clause = noBudget.ReplaceAllString(clause, "")
		if reasonNeeds.MatchString(clause) && reasonLacking.MatchString(clause) {
			return true
		}
	}
	return false
}

func staleDeferrals(approved, deferred map[string]bool, inScope func(string) bool, problem string) []check.Finding {
	var paths []string
	for p := range approved {
		file, _, _ := strings.Cut(p, "::")
		if !deferred[p] && inScope(file) {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	out := make([]check.Finding, 0, len(paths))
	for _, p := range paths {
		out = append(out, check.Finding{File: "proofs.toml", Rule: deferralRule, Problem: fmt.Sprintf("[[exception]] %s %s", p, problem), Fix: "remove the exception once the deferral is lifted, or correct its path to the deferred test's <file>::<TestName> or its _test.go file"})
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
