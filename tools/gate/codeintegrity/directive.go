package codeintegrity

import (
	"regexp"
	"strings"
)

var directivePrefixes = []string{
	"type: ignore", "type:ignore", "pyright:", "fmt:", "ruff:", "isort:", "pylint:", "eslint-",
	"@ts-expect-error", "@ts-ignore", "@ts-nocheck", "prettier-ignore", "biome-ignore", "nolint",
	"SPDX-License-Identifier:", "markdownlint-",
}

var (
	shellcheckLine = regexp.MustCompile(`^shellcheck\s+(?:disable|enable|source|source-path|shell|external-sources)=\S`)
	exampleOutput  = regexp.MustCompile(`(?i)^\s*(?:unordered )?output:`)
	vimModeline    = regexp.MustCompile(`^(?:vi|vim|Vim|ex):\s*(?:(?:se|set)\s+\S.*|\S*=\S*(?:\s+\S+)*)$`)
	encodingCookie = regexp.MustCompile(`^[ \t\f]*#.*?coding[:=][ \t]*[-\w.]+`)
)

func isDirective(c comment, lang language) bool {
	return isHeaderDirective(c, lang) || isBodyDirective(c.Body)
}

func isHeaderDirective(c comment, lang language) bool {
	if c.Line == 1 && strings.HasPrefix(c.Raw, "#!") {
		return true
	}
	if lang == goSource && (strings.HasPrefix(c.Raw, "//go:") || strings.HasPrefix(c.Raw, "//nolint")) {
		return true
	}
	return c.Line <= 2 && encodingCookie.MatchString(c.Raw)
}

func hasDirectivePrefix(body string) bool {
	for _, p := range directivePrefixes {
		if strings.HasPrefix(body, p) {
			return true
		}
	}
	return false
}

func isBodyDirective(body string) bool {
	if strings.HasPrefix(strings.ToLower(body), "noqa") || hasDirectivePrefix(body) || shellcheckLine.MatchString(body) {
		return true
	}
	if strings.HasPrefix(body, "-*-") && strings.Contains(body[3:], "-*-") {
		return true
	}
	return vimModeline.MatchString(body)
}

func exampleOutputLines(name string, lang language, comments []comment) map[int]bool {
	kept := map[int]bool{}
	if lang != goSource || !strings.HasSuffix(name, "_test.go") {
		return kept
	}
	inOutput := false
	for i, c := range comments {
		lineComment := strings.HasPrefix(c.Raw, "//")
		switch {
		case lineComment && exampleOutput.MatchString(c.Body):
			inOutput = true
		case !lineComment || i == 0 || c.Line != comments[i-1].EndLine+1:
			inOutput = false
		}
		kept[i] = inOutput
	}
	return kept
}
