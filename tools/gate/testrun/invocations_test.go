package testrun

import (
	"reflect"
	"testing"
	"time"

	"scout/tools/gate/testsource"
)

func TestT2RunKeepsAnUntaggedTestWithASelectedNameOutOfItsPackage(t *testing.T) {
	byKey := map[string]testsource.StaticTest{}
	for _, st := range []testsource.StaticTest{
		{ImportPath: "m/baseline", Name: "TestShared"},
		{ImportPath: "m/shadow", Name: "TestShared"},
		{ImportPath: "m/shadow", Name: "TestBoundary"},
	} {
		byKey[pkgKey(st.ImportPath, st.Name)] = st
	}
	s := &session{col: &testsource.Collection{Tiers: testsource.Tiers{Boundary: "boundary"}}, list: &listing{byKey: byKey}, timeout: time.Minute}
	want := map[string]bool{"m/baseline.TestShared": true, "m/shadow.TestBoundary": true}
	runs, _ := s.invocations(TierT2, want)
	got := [][]string{}
	for _, r := range runs {
		got = append(got, r[len(r)-3:])
	}
	wantRuns := [][]string{{"-run", "^(TestBoundary|TestShared)$", "m/baseline"}, {"-run", "^(TestBoundary)$", "m/shadow"}}
	if !reflect.DeepEqual(got, wantRuns) {
		t.Fatalf("runs = %v, want %v", got, wantRuns)
	}
}
