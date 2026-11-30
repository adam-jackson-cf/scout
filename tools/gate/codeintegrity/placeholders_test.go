package codeintegrity

import (
	"reflect"
	"testing"

	"scout/tools/gate/codeintegrity/repofile"
)

func placeholderNames(found []placeholder) []string {
	var out []string
	for _, p := range found {
		out = append(out, p.name)
	}
	return out
}

func TestGoPlaceholdersFindOnlyWholeBodyPlaceholderPanics(t *testing.T) {
	src := "package p\n\nfunc now() int64\n\nfunc Total() int {\n\tpanic(\"not implemented\")\n}\n\nfunc Later() {\n\tpanic(\"TODO: later\")\n}\n\nfunc Guard(n int) {\n\tif n < 0 {\n\t\tpanic(\"todo\")\n\t}\n}\n\nfunc Fail() {\n\tpanic(\"negative total\")\n}\n\nvar f = func() { panic(\"unimplemented\") }\n"
	got, failure := goPlaceholders(repofile.File{Path: "p/p.go", Data: []byte(src)})
	if failure != nil {
		t.Fatal(failure)
	}
	if want := []string{"Total", "Later", "function literal"}; !reflect.DeepEqual(placeholderNames(got), want) {
		t.Fatalf("got %v, want %v", placeholderNames(got), want)
	}
	if got[0].line != 5 || got[0].endLine != 7 {
		t.Fatalf("span = %d-%d", got[0].line, got[0].endLine)
	}
}

func TestGoPlaceholdersFailClosedOnSyntaxErrors(t *testing.T) {
	if _, failure := goPlaceholders(repofile.File{Path: "p.go", Data: []byte("package p\nfunc {")}); failure == nil {
		t.Fatal("unparseable Go source judged clean")
	}
}

func TestShellPlaceholdersFindStubFunctions(t *testing.T) {
	src := "#!/usr/bin/env bash\npublish() { :; }\n\ntag_release() {\n\techo \"TODO: tag the release\"\n\texit 1\n}\n\nfunction notes {\n\tprintf 'not implemented\\n'\n}\n\ndeploy()\n{\n\techo \"TODO: deploy\"\n}\n"
	got := shellPlaceholders([]byte(src))
	if want := []string{"publish", "tag_release", "notes", "deploy"}; !reflect.DeepEqual(placeholderNames(got), want) {
		t.Fatalf("got %v, want %v", placeholderNames(got), want)
	}
	lines := []int{got[0].line, got[1].line, got[2].line, got[3].line}
	if want := []int{2, 4, 9, 13}; !reflect.DeepEqual(lines, want) {
		t.Fatalf("lines %v, want %v", lines, want)
	}
}

func TestShellPlaceholdersPassImplementedFunctions(t *testing.T) {
	src := "#!/usr/bin/env bash\npublish() {\n\tgit push origin \"$1\"\n}\n\ntag_release() {\n\tif [ -z \"$1\" ]; then\n\t\techo \"a release tag is required\"\n\t\texit 1\n\tfi\n\tgit tag \"$1\"\n}\n\nnoop_hook() {\n\ttrue\n\tgit status --short\n}\n\nnotify() {\n\techo \"todo }\"\n\tgit log -1 --format='{%h}'\n}\n\nbanner()\n{\n\tprintf '%s\\n' \"release ready\" # no { here\n\tgit describe --tags\n}\n\nwarn() {\n\techo \"TODO: tidy\"\n\texit 0\n}\n"
	if got := shellPlaceholders([]byte(src)); len(got) != 0 {
		t.Fatalf("implemented functions reported: %v", placeholderNames(got))
	}
}

func TestPlaceholderCheckSkipsTestSupportAndFixturePaths(t *testing.T) {
	stub := pyReport{Placeholders: []pySpan{{Line: 1, EndLine: 2, Name: "total"}}}
	paths := []string{"pkg/test_total.py", "tests/support/fake.py", "tests/fixtures/data.py", "pkg/total.py"}
	a := &analysis{python: map[string]pyReport{}}
	for _, p := range paths {
		a.files = append(a.files, repofile.File{Path: p, Data: []byte("def total():\n    pass\n")})
		a.python[p] = stub
	}
	a.files = append(a.files, repofile.File{Path: "pkg/total_test.go", Data: []byte("package pkg\n\nfunc fake() { panic(\"todo\") }\n")})
	l := layout{SupportDir: "tests/support", FixturesDir: "tests/fixtures"}
	got := productPlaceholders(l, a)
	if len(got) != 1 || got[0].File != "pkg/total.py" {
		t.Fatalf("findings = %v", got)
	}
}
