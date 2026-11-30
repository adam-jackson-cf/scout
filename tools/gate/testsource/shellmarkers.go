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

func shellMarkerReads(src []byte) []shellMarker {
	code := shellCode(src)
	assigned := map[string]bool{}
	for _, re := range shellAssign {
		for _, m := range re.FindAllSubmatch(code, -1) {
			assigned[string(m[1])] = true
		}
	}
	var out []shellMarker
	for _, m := range shellRead.FindAllSubmatchIndex(code, -1) {
		name := string(code[m[2]:m[3]])
		if testEnvName.MatchString(name) && !assigned[name] {
			out = append(out, shellMarker{line: bytes.Count(code[:m[0]], []byte("\n")) + 1, name: name})
		}
	}
	return out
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
