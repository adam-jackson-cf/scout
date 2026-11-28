package testrun

import (
	"testing"

	"scout/tools/gate/testsource"
)

func TestListedTestWithNoCommittedSourceSelectsNoPackage(t *testing.T) {
	l := &listing{
		col:    &testsource.Collection{Tiers: testsource.Tiers{Boundary: "boundary", Deferred: "deferred"}},
		byTier: map[string]map[string]bool{},
		byKey:  map[string]testsource.StaticTest{"m/a.TestKept": {ImportPath: "m/a", Name: "TestKept"}},
	}
	l.assign(map[string]map[string]bool{"": {"m/a.TestKept": true, "m/a.TestUntracked": true}})
	if !l.byTier[TierT1]["m/a.TestKept"] || l.byTier[TierT1]["m/a.TestUntracked"] {
		t.Fatalf("t1 = %v; a test go test lists but the judged tree lacks must not be selected", l.byTier[TierT1])
	}
}
