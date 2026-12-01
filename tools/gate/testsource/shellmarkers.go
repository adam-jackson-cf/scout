package testsource

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"scout/tools/gate/check"
)

var (
	shellRead   = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)`)
	shellAssign = []*regexp.Regexp{
		regexp.MustCompile(`(?:^|[\s;&|(])([A-Za-z_][A-Za-z0-9_]*)\+?=`),
		regexp.MustCompile(`\bfor\s+([A-Za-z_][A-Za-z0-9_]*)\s+in\b`),
		regexp.MustCompile(`\bread\s+(?:-\w+\s+)*([A-Za-z_][A-Za-z0-9_]*)`),
	}
)

func scriptMarkerFindings(c *corpus) ([]check.Finding, error) {
	var out []check.Finding
	for _, p := range c.scripts {
		if !c.productionPath(p) || !regularFile(filepath.Join(c.root, filepath.FromSlash(p))) {
			continue
		}
		src, err := c.read(p)
		if err != nil {
			return nil, err
		}
		if !check.ShellScript(p, src) {
			continue
		}
		for _, m := range shellMarkerReads(src) {
			out = append(out, check.Finding{
				File: c.display(p), Line: m.line, Rule: "TEST.no-test-hooks",
				Problem: fmt.Sprintf("production code reads test-marker environment variable %s", m.name),
				Fix:     hookFix,
			})
		}
	}
	return out, nil
}

func regularFile(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.Mode().IsRegular()
}

type shellMarker struct {
	line int
	name string
}

type shellAssignment struct {
	name string
	end  int
}

func shellMarkerReads(src []byte) []shellMarker {
	code := shellCode(src)
	assignments := shellAssignments(code)
	var out []shellMarker
	for _, m := range shellRead.FindAllSubmatchIndex(code, -1) {
		name := string(code[m[2]:m[3]])
		if testEnvName.MatchString(name) && !assignedBefore(assignments, name, m[0]) {
			out = append(out, shellMarker{line: bytes.Count(code[:m[0]], []byte("\n")) + 1, name: name})
		}
	}
	return out
}

func shellAssignments(code []byte) []shellAssignment {
	var out []shellAssignment
	for i, re := range shellAssign {
		for _, m := range re.FindAllSubmatchIndex(code, -1) {
			end := m[1]
			if i == 0 {
				end = assignmentEnd(code, m[1])
			}
			out = append(out, shellAssignment{name: string(code[m[2]:m[3]]), end: end})
		}
	}
	return out
}

func assignedBefore(assignments []shellAssignment, name string, at int) bool {
	for _, a := range assignments {
		if a.name == name && a.end <= at {
			return true
		}
	}
	return false
}

type wordScan struct {
	depth int
	quote byte
}

func assignmentEnd(code []byte, i int) int {
	var w wordScan
	for ; i < len(code); i++ {
		if w.ends(code[i]) {
			return i
		}
	}
	return len(code)
}

func (w *wordScan) ends(c byte) bool {
	switch {
	case w.quote != 0:
		if c == w.quote {
			w.quote = 0
		}
	case c == '"' || c == '\'':
		w.quote = c
	case c == '(' || c == '{':
		w.depth++
	case c == ')' || c == '}':
		w.depth--
		return w.depth < 0
	default:
		return w.depth == 0 && bytes.IndexByte([]byte(" \t\n;&|"), c) >= 0
	}
	return false
}

type shellLexer struct {
	code  []byte
	quote byte
}

func shellCode(src []byte) []byte {
	l := &shellLexer{code: append([]byte(nil), src...)}
	for i := 0; i < len(l.code); i++ {
		i = l.step(i)
	}
	return l.code
}

func (l *shellLexer) step(i int) int {
	c := l.code[i]
	switch {
	case l.quote != 0:
		return l.quoted(i)
	case c == '\\':
		l.blank(i + 1)
		return i + 1
	case c == '\'' || c == '"':
		l.quote = c
	case c == '#' && (i == 0 || bytes.IndexByte([]byte(" \t\n;&|("), l.code[i-1]) >= 0):
		return l.comment(i)
	}
	return i
}

func (l *shellLexer) quoted(i int) int {
	c := l.code[i]
	switch {
	case c == l.quote:
		l.quote = 0
	case l.quote == '\'':
		l.blank(i)
	case c == '\\':
		l.blank(i + 1)
		return i + 1
	}
	return i
}

func (l *shellLexer) blank(i int) {
	if i < len(l.code) && l.code[i] != '\n' {
		l.code[i] = ' '
	}
}

func (l *shellLexer) comment(i int) int {
	for ; i < len(l.code) && l.code[i] != '\n'; i++ {
		l.code[i] = ' '
	}
	return i - 1
}
