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
	shellRead       = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)`)
	shellFuncHeader = regexp.MustCompile(`(?m)^[ \t]*(?:function[ \t]+[A-Za-z_][A-Za-z0-9_:.-]*[ \t]*(?:\(\))?|[A-Za-z_][A-Za-z0-9_:.-]*[ \t]*\(\))[ \t\n]*\{`)
	shellAssignWord = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\+?=`)
	shellDeclare    = map[string]bool{"export": true, "local": true, "readonly": true, "declare": true, "typeset": true}
	shellReserved   = map[string]bool{"then": true, "do": true, "else": true, "elif": true, "if": true, "while": true, "until": true, "{": true, "}": true, "!": true}
	shellAssign     = []*regexp.Regexp{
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
	name  string
	start int
	end   int
	scope shellSpan
}

type shellSpan struct {
	start int
	end   int
}

func (s shellSpan) contains(at int) bool { return s.start <= at && at < s.end }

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
	for _, cmd := range shellCommands(code) {
		out = append(out, persistentAssignments(code, cmd)...)
	}
	for _, re := range shellAssign {
		for _, m := range re.FindAllSubmatchIndex(code, -1) {
			out = append(out, shellAssignment{name: string(code[m[2]:m[3]]), start: m[0], end: m[1]})
		}
	}
	bodies := shellFunctionBodies(code)
	for i := range out {
		out[i].scope = innermost(bodies, out[i].start, len(code))
	}
	return out
}

func shellFunctionBodies(code []byte) []shellSpan {
	var out []shellSpan
	for _, m := range shellFuncHeader.FindAllIndex(code, -1) {
		out = append(out, shellSpan{start: m[1], end: braceEnd(code, m[1])})
	}
	return out
}

func braceEnd(code []byte, i int) int {
	depth := 1
	var quote byte
	for ; i < len(code); i++ {
		switch c := code[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			depth--
		}
		if depth == 0 {
			return i
		}
	}
	return len(code)
}

func innermost(bodies []shellSpan, at, size int) shellSpan {
	scope := shellSpan{start: 0, end: size}
	for _, b := range bodies {
		if b.contains(at) && b.end-b.start < scope.end-scope.start {
			scope = b
		}
	}
	return scope
}

func persistentAssignments(code []byte, words []shellWord) []shellAssignment {
	for len(words) > 0 && shellReserved[words[0].text(code)] {
		words = words[1:]
	}
	declared := len(words) > 0 && shellDeclare[words[0].text(code)]
	if declared {
		words = words[1:]
	}
	var out []shellAssignment
	for _, w := range words {
		m := shellAssignWord.FindStringSubmatch(w.text(code))
		switch {
		case m != nil:
			out = append(out, shellAssignment{name: m[1], start: w.start, end: w.end})
		case !declared:
			return nil
		}
	}
	return out
}

func assignedBefore(assignments []shellAssignment, name string, at int) bool {
	for _, a := range assignments {
		if a.name == name && a.end <= at && a.scope.contains(at) {
			return true
		}
	}
	return false
}

type shellWord struct {
	start int
	end   int
}

func (w shellWord) text(code []byte) string { return string(code[w.start:w.end]) }

func shellSeparator(c byte) bool {
	return bytes.IndexByte([]byte("\n;&|()"), c) >= 0
}

func shellCommands(code []byte) [][]shellWord {
	var out [][]shellWord
	var cur []shellWord
	for i := 0; i < len(code); {
		switch c := code[i]; {
		case c == ' ' || c == '\t':
			i++
		case shellSeparator(c):
			if len(cur) > 0 {
				out, cur = append(out, cur), nil
			}
			i++
		default:
			end := shellWordEnd(code, i)
			cur = append(cur, shellWord{start: i, end: end})
			i = end
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

type wordScan struct {
	depth int
	quote byte
	prev  byte
}

func shellWordEnd(code []byte, i int) int {
	var w wordScan
	for ; i < len(code); i++ {
		if w.ends(code[i]) {
			return i
		}
		w.prev = code[i]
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
	case w.nests(c):
	default:
		return w.depth == 0 && (c == ' ' || c == '\t' || shellSeparator(c))
	}
	return false
}

func (w *wordScan) nests(c byte) bool {
	switch {
	case (c == '(' || c == '{') && (w.prev == '$' || w.depth > 0):
		w.depth++
	case (c == ')' || c == '}') && w.depth > 0:
		w.depth--
	default:
		return false
	}
	return true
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
