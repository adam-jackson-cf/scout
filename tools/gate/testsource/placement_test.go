package testsource

import (
	"strings"
	"testing"
)

func TestGoldenAndSnapshotFoldersAreTestDataBesideTheirTests(t *testing.T) {
	c := &corpus{set: settings{Layout: layout{FixturesDir: "testdata"}}, byPath: map[string]*goFile{}}
	owners := pkgDirs{tests: map[string]bool{"internal/report": true}}
	for _, p := range []string{"internal/report/golden/out.txt", "internal/report/goldens/out.json", "internal/report/__snapshots__/view.snap", "internal/report/testdata/in.json"} {
		if got := placementFindings(c, p, owners); len(got) != 0 {
			t.Errorf("%s: %v", p, got)
		}
	}
	got := placementFindings(c, "internal/other/goldens/out.json", owners)
	if len(got) != 1 || !strings.Contains(got[0].Problem, "internal/other/goldens") || !strings.Contains(got[0].Fix, "<package>/goldens/") {
		t.Fatalf("golden data with no tests beside it: %v", got)
	}
}
