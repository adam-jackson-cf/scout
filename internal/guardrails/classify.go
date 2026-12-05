package guardrails

import (
	"path"
	"slices"
	"sort"
	"strings"
)

type lang int

const (
	langNone lang = iota
	langPython
	langGo
	langTS
)

func langOf(p string) lang {
	switch strings.ToLower(path.Ext(p)) {
	case ".py":
		return langPython
	case ".go":
		return langGo
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts":
		return langTS
	}
	return langNone
}

func isTestPath(p string, l lang) bool {
	return inTestDir(strings.ToLower(p)) || isTestBase(path.Base(p), l)
}

// SupportsTestClassification reports whether p has a language extension
// understood by the guardrails test-path classifier (Go, Python, JS/TS).
func SupportsTestClassification(p string) bool {
	return langOf(p) != langNone
}

// IsTestPath reports whether p is a test file in a supported language based on
// its directory segments or filename conventions.
func IsTestPath(p string) bool {
	l := langOf(p)
	if l == langNone {
		return false
	}
	return isTestPath(p, l)
}

// IsPairedTest reports whether testPath is a paired test file for production
// source file prodPath in the same language.
func IsPairedTest(prodPath, testPath string) bool {
	pl, tl := langOf(prodPath), langOf(testPath)
	if pl == langNone || pl != tl || isTestPath(prodPath, pl) || !isTestPath(testPath, tl) {
		return false
	}
	prodStem := fileStem(path.Base(prodPath))
	testStem := testFileStem(path.Base(testPath), tl)
	if prodStem == "" || testStem == "" {
		return false
	}
	return stemsPair(pl, prodPath, testPath, prodStem, testStem)
}

func stemsPair(l lang, prodPath, testPath, prodStem, testStem string) bool {
	if l == langGo && path.Dir(prodPath) != path.Dir(testPath) {
		return false
	}
	if testStem == prodStem || strings.HasPrefix(testStem, prodStem+"_") {
		return true
	}
	return l == langTS && strings.HasPrefix(testStem, prodStem+".")
}

func fileStem(base string) string {
	lower := strings.ToLower(base)
	return strings.TrimSuffix(lower, path.Ext(lower))
}

func testFileStem(base string, l lang) string {
	lower := strings.ToLower(base)
	stem := fileStem(lower)
	switch l {
	case langGo:
		return strings.TrimSuffix(stem, "_test")
	case langPython:
		if lower == "conftest.py" {
			return ""
		}
		stem = strings.TrimPrefix(stem, "test_")
		return strings.TrimSuffix(stem, "_test")
	case langTS:
		stem = strings.TrimSuffix(stem, ".test")
		return strings.TrimSuffix(stem, ".spec")
	}
	return ""
}

func inTestDir(lower string) bool {
	for _, seg := range strings.Split(path.Dir(lower), "/") {
		if seg == "tests" || seg == "test" || seg == "__tests__" {
			return true
		}
	}
	return false
}

func isTestBase(base string, l lang) bool {
	switch l {
	case langGo:
		return strings.HasSuffix(base, "_test.go")
	case langPython:
		return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") || base == "conftest.py"
	case langTS:
		lb := strings.ToLower(base)
		return strings.Contains(lb, ".test.") || strings.Contains(lb, ".spec.")
	}
	return false
}

func isGenerated(content []byte) bool {
	lines := strings.SplitN(string(content), "\n", 21)
	if len(lines) > 20 {
		lines = lines[:20]
	}
	for _, l := range lines {
		if strings.Contains(l, "@generated") || strings.Contains(l, "DO NOT EDIT") ||
			strings.Contains(l, "Code generated") {
			return true
		}
	}
	return false
}

func splitLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	s := strings.TrimSuffix(string(b), "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

func contains(xs []string, x string) bool { return slices.Contains(xs, x) }

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// scanHeadFiles runs scan over each distinct path in changed (every head path
// when changed is empty) that exists in head, and returns the sorted findings.
func scanHeadFiles(head map[string][]byte, changed []string, scan func(p string, content []byte) []Finding) []Finding {
	paths := changed
	if len(paths) == 0 {
		for p := range head {
			paths = append(paths, p)
		}
	}
	seen := map[string]bool{}
	var out []Finding
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		hc, ok := head[p]
		if !ok {
			continue // deleted in head
		}
		out = append(out, scan(p, hc)...)
	}
	sortFindings(out)
	return out
}
