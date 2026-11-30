package testsource

import (
	"reflect"
	"testing"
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
