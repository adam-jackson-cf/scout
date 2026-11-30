package codeintegrity

import (
	"testing"

	"scout/tools/gate/codeintegrity/repofile"
)

func TestCommentKeptOnAnEditedLineIsNotAdded(t *testing.T) {
	f := repofile.File{Path: "a.go", Added: map[int]bool{1: true, 2: true}, Removed: []string{"x := 0 // keeps the order stable"}}
	kept := comment{Line: 1, EndLine: 1, Raw: "// keeps the order stable"}
	added := comment{Line: 2, EndLine: 2, Raw: "// a new note"}
	got := commentFindings(f, []comment{kept, added}, goSource)
	if len(got) != 1 || got[0].Line != 2 {
		t.Fatalf("want only the new comment reported, got %v", got)
	}
}
