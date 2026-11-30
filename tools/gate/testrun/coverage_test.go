package testrun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergedProfileKeepsOnlyJudgedPackages(t *testing.T) {
	dir := t.TempDir()
	t1, t2, out := filepath.Join(dir, "t1.out"), filepath.Join(dir, "t2.out"), filepath.Join(dir, "merged.out")
	if err := os.WriteFile(t1, []byte("mode: set\nm/a/a.go:1.1,2.2 1 1\nm/b/b.go:1.1,2.2 1 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(t2, []byte("mode: set\nm/a/a.go:3.1,4.2 1 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := mergeProfiles(out, []string{t1, t2, filepath.Join(dir, "absent.out")}, map[string]bool{"m/a": true}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if want := "mode: set\nm/a/a.go:1.1,2.2 1 1\nm/a/a.go:3.1,4.2 1 1\n"; string(got) != want {
		t.Fatalf("merged profile %q, want %q", got, want)
	}
}

func TestBelowFloorNamesEachPackageUnderItsFloor(t *testing.T) {
	out := "Package coverage threshold (0%) satisfied:\tFAIL\n  below threshold:\t\t\t\tcoverage:\t\tthreshold:\n  internal/association\t\t\t\t84.0% (652/776)\t\t85%\n\nTotal test coverage: 84.0% (652/776)\n"
	fs := belowFloor(out)
	if len(fs) != 1 || !strings.Contains(fs[0].Problem, "internal/association coverage 84.0% (652/776) is below its floor 85%") {
		t.Fatalf("got %v", fs)
	}
	if fs := belowFloor("unexpected failure"); len(fs) != 1 || !strings.Contains(fs[0].Problem, "unexpected failure") {
		t.Fatalf("an unparsed failure must still be reported, got %v", fs)
	}
}
