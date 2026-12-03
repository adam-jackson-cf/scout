package testrun

import (
	"fmt"
	"reflect"
	"regexp"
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

func TestT2ShardsSelectEachTestOnce(t *testing.T) {
	names := map[string]bool{}
	for i := range t2ShardMinTests + 1 {
		names[fmt.Sprintf("TestBoundary%d", i)] = true
	}
	runs := shardPackage([]string{"test"}, "m/boundary", names)
	if len(runs) != t2Workers {
		t.Fatalf("got %d shards, want %d", len(runs), t2Workers)
	}
	for name := range names {
		matches := 0
		for _, run := range runs {
			if regexp.MustCompile(run[2]).MatchString(name) {
				matches++
			}
		}
		if matches != 1 {
			t.Errorf("%s belongs to %d shards, want 1", name, matches)
		}
	}
}
