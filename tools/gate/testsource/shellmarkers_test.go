package testsource

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"scout/tools/gate/check"
)

func TestShellMarkerReadsFindTestMarkersTheScriptDoesNotSet(t *testing.T) {
	src := "#!/usr/bin/env bash\nif [ -n \"${BATS_TEST_FILENAME:-}\" ]; then exit 0; fi\necho \"$APP_TEST_MODE\"\necho \"$APP_MODE ${#items[@]}\"\n"
	got := shellMarkerReads([]byte(src))
	want := []shellMarker{{line: 2, name: "BATS_TEST_FILENAME"}, {line: 3, name: "APP_TEST_MODE"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestShellMarkerReadsSkipAssignedPinsQuotedTextAndComments(t *testing.T) {
	src := "GO_TEST_COVERAGE_VERSION=\"$(pin GO_TEST_COVERAGE_VERSION)\"\necho \"v${GO_TEST_COVERAGE_VERSION}\"\nlocal RUN_TESTS=1; echo \"$RUN_TESTS\"\nfor UNIT_TEST in a b; do echo \"$UNIT_TEST\"; done\necho '$APP_TEST_MODE'\necho \\$APP_TEST_MODE\n# echo $APP_TEST_MODE\n"
	if got := shellMarkerReads([]byte(src)); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestShellMarkerReadsCountTheRightSideOfTheirOwnAssignment(t *testing.T) {
	src := "APP_TEST_MODE=${APP_TEST_MODE:-off}\necho \"$APP_TEST_MODE\"\nexport RUN_TESTS=\"$(printf %s \"$RUN_TESTS\")\"\n"
	got := shellMarkerReads([]byte(src))
	want := []shellMarker{{line: 1, name: "APP_TEST_MODE"}, {line: 3, name: "RUN_TESTS"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestShellMarkerReadsBeforeALaterAssignmentAreReported(t *testing.T) {
	src := "echo \"$UNIT_TEST_DIR\"\nUNIT_TEST_DIR=/tmp/units\necho \"$UNIT_TEST_DIR\"\n"
	got := shellMarkerReads([]byte(src))
	want := []shellMarker{{line: 1, name: "UNIT_TEST_DIR"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestExplicitShellFileIsJudgedForTestMarkers(t *testing.T) {
	root := t.TempDir()
	script := filepath.Join(root, "scripts", "run.sh")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("#!/usr/bin/env bash\necho \"$BATS_TEST_FILENAME\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &corpus{run: &check.Run{Root: root, Explicit: true, Paths: []string{"scripts/run.sh"}}, root: root}
	goFiles, err := c.explicitPaths()
	if err != nil {
		t.Fatal(err)
	}
	found, err := scriptMarkerFindings(c)
	if err != nil {
		t.Fatal(err)
	}
	if len(goFiles) != 0 || len(found) != 1 || found[0].File != "scripts/run.sh" || found[0].Line != 2 {
		t.Fatalf("go files %v, findings %v", goFiles, found)
	}
}

func TestShellMarkerCommandPrefixAssignmentDoesNotHideLaterReads(t *testing.T) {
	src := "APP_TEST_MODE=off run\necho \"$APP_TEST_MODE\"\necho UNIT_TEST=1\necho \"$UNIT_TEST\"\nif true; then RUN_TESTS=1; fi\necho \"$RUN_TESTS\"\n"
	got := shellMarkerReads([]byte(src))
	want := []shellMarker{{line: 2, name: "APP_TEST_MODE"}, {line: 4, name: "UNIT_TEST"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestShellMarkerAssignmentInsideAFunctionHidesReadsOnlyInThatFunction(t *testing.T) {
	src := "configure() { local APP_TEST_MODE=off; }\necho \"$APP_TEST_MODE\"\nRUN_TESTS=1\nrun() {\n\tlocal UNIT_TEST=1\n\techo \"$UNIT_TEST $RUN_TESTS\"\n}\necho \"$UNIT_TEST\"\n"
	got := shellMarkerReads([]byte(src))
	want := []shellMarker{{line: 2, name: "APP_TEST_MODE"}, {line: 8, name: "UNIT_TEST"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
