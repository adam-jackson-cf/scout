package testsource

import (
	"go/parser"
	"go/token"
	"testing"

	"scout/tools/gate/check"
	"scout/tools/gate/proof"
)

func parsedFile(t *testing.T, fset *token.FileSet, p, src string) *goFile {
	t.Helper()
	f := &goFile{Path: p, Dir: p[:len(p)-len("/x.go")], Test: len(p) > 8 && p[len(p)-8:] == "_test.go", Src: []byte(src)}
	var err error
	if f.AST, err = parser.ParseFile(fset, p, src, 0); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestExcludedPackageCallsCountAsProductionUse(t *testing.T) {
	fset := token.NewFileSet()
	lib := parsedFile(t, fset, "internal/lib/x.go", "package lib\n\nfunc Load() int { return 1 }\n")
	test := parsedFile(t, fset, "internal/lib/x_test.go", "package lib\n\nimport \"testing\"\n\nfunc TestLoad(t *testing.T) { _ = Load() }\n")
	test.Dir = "internal/lib"
	c := &corpus{fset: fset, module: "m", files: []*goFile{lib, test}}
	if got := symbolsUsedOnlyByTests(c); len(got) != 1 {
		t.Fatalf("without the excluded caller want 1 finding, got %v", got)
	}
	caller := parsedFile(t, fset, "tool/x.go", "package main\n\nimport \"m/internal/lib\"\n\nfunc main() { _ = lib.Load() }\n")
	c.callers = []*goFile{caller}
	if got := symbolsUsedOnlyByTests(c); len(got) != 0 {
		t.Fatalf("an excluded production caller must count as use, got %v", got)
	}
}

func TestExcludedCallerSkipsTestsAndFixtures(t *testing.T) {
	ex := []string{"evaluation/**"}
	for p, want := range map[string]bool{
		"evaluation/replay.go":             true,
		"evaluation/replay_test.go":        false,
		"evaluation/x/testdata/fixture.go": false,
		"evaluation/x/goldens/fixture.go":  false,
		"evaluation/__snapshots__/view.go": false,
		"internal/eval/corpus.go":          false,
		"evaluation/notes.md":              false,
	} {
		if got := excludedCaller(ex, p); got != want {
			t.Errorf("excludedCaller(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestApprovedExceptionNamesOneSymbol(t *testing.T) {
	fset := token.NewFileSet()
	lib := parsedFile(t, fset, "internal/lib/x.go", "package lib\n\nfunc Load() int { return 1 }\n\nfunc Save() int { return 2 }\n")
	test := parsedFile(t, fset, "internal/lib/x_test.go", "package lib\n\nimport \"testing\"\n\nfunc TestLoad(t *testing.T) { _ = Load() + Save() }\n")
	test.Dir = "internal/lib"
	pf := &proof.File{Exceptions: []proof.Exception{{Rule: "TEST.no-test-hooks", Path: "internal/lib/x.go", Check: "test.hooks:Load", Reason: "r", ApprovedBy: "owner"}}}
	c := &corpus{fset: fset, module: "m", files: []*goFile{lib, test}, run: &check.Run{Proofs: pf}}
	got := symbolsUsedOnlyByTests(c)
	if len(got) != 1 || got[0].Line != 5 {
		t.Fatalf("want only Save reported, got %v", got)
	}
}

func usedOnlyByTestsIn(t *testing.T, dir, src, testSrc string) []check.Finding {
	t.Helper()
	fset := token.NewFileSet()
	prod := parsedFile(t, fset, dir+"/x.go", src)
	test := parsedFile(t, fset, dir+"/x_test.go", testSrc)
	test.Dir = dir
	return symbolsUsedOnlyByTests(&corpus{fset: fset, module: "m", files: []*goFile{prod, test}})
}

func TestAFieldThatProductionReadsIsAProductionInput(t *testing.T) {
	src := "package stamp\n\nimport \"time\"\n\ntype options struct {\n\tnow func() time.Time\n}\n\n" +
		"func year(o options) int {\n\tnow := time.Now\n\tif o.now != nil {\n\t\tnow = o.now\n\t}\n\treturn now().Year()\n}\n\nvar _ = year(options{})\n"
	testSrc := "package stamp\n\nimport \"testing\"\n\nfunc TestYear(t *testing.T) { _ = year(options{now: nil}) }\n"
	if got := usedOnlyByTestsIn(t, "internal/stamp", src, testSrc); len(got) != 0 {
		t.Fatalf("a field production reads was reported: %v", got)
	}
	unread := "package stamp\n\nimport \"time\"\n\ntype options struct {\n\tnow func() time.Time\n}\n\nfunc year(o options) int { return time.Now().Year() }\n\nvar _ = year(options{})\n"
	if got := usedOnlyByTestsIn(t, "internal/stamp", unread, testSrc); len(got) != 1 || got[0].Problem != "field now is used only by tests" {
		t.Fatalf("a field only tests set was not reported: %v", got)
	}
}

func TestExportedNamesCountAsUseOnlyOutsideMainAndInternal(t *testing.T) {
	testSrc := "package lib\n\nimport \"testing\"\n\nfunc TestLoad(t *testing.T) { _ = Load() }\n"
	for dir, want := range map[string]int{"lib": 0, "tools/gate/lib": 0, "internal/lib": 1, "lib/internal/store": 1} {
		if got := usedOnlyByTestsIn(t, dir, "package lib\n\nfunc Load() int { return 1 }\n", testSrc); len(got) != want {
			t.Errorf("%s: want %d findings, got %v", dir, want, got)
		}
	}
	mainTest := "package main\n\nimport \"testing\"\n\nfunc TestLoad(t *testing.T) { _ = Load() }\n"
	if got := usedOnlyByTestsIn(t, "cmd/app", "package main\n\nfunc Load() int { return 1 }\n\nfunc main() {}\n", mainTest); len(got) != 1 {
		t.Errorf("an exported name in package main counted as use: %v", got)
	}
}
