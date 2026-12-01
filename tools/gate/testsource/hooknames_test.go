package testsource

import (
	"go/token"
	"sort"
	"strings"
	"testing"
)

func TestNamesThatMarkATestOnlyPathAreReported(t *testing.T) {
	src := "package clock\n\nimport \"time\"\n\n" +
		"var testOnlyClock = time.Now\n\nconst mode_test = 1\n\n" +
		"type Clock struct {\n\tresetTestHook func()\n\tLatestOnly bool\n\tNow func() time.Time\n}\n\n" +
		"type TestSeam interface{}\n\n" +
		"func ResetForTesting() {}\n\n" +
		"func (c Clock) Read(nowForTest func() time.Time, contest int) time.Time { return c.Now() }\n\n" +
		"func runHooks(testing bool, attestOnly int) {}\n"
	fset := token.NewFileSet()
	f := parsedFile(t, fset, "clock/x.go", src)
	var got []string
	for _, fd := range hookNameFindings(&corpus{fset: fset}, f) {
		got = append(got, fd.Problem)
	}
	sort.Strings(got)
	want := []string{
		"const mode_test is named as a test-only path",
		"field resetTestHook is named as a test-only path",
		"function ResetForTesting is named as a test-only path",
		"parameter nowForTest is named as a test-only path",
		"type TestSeam is named as a test-only path",
		"var testOnlyClock is named as a test-only path",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
