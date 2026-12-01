package codeintegrity

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"strings"
	"unicode"
	"unicode/utf8"

	"scout/tools/gate/check"
	"scout/tools/gate/codeintegrity/repofile"
)

func goComments(src []byte) ([]comment, error) {
	fset := token.NewFileSet()
	file := fset.AddFile("source.go", -1, len(src))
	var errs scanner.ErrorList
	var s scanner.Scanner
	s.Init(file, src, func(pos token.Position, msg string) { errs.Add(pos, msg) }, scanner.ScanComments)
	var out []comment
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok != token.COMMENT {
			continue
		}
		line := fset.Position(pos).Line
		body := strings.TrimPrefix(lit, "//")
		if strings.HasPrefix(lit, "/*") {
			body = strings.TrimSuffix(strings.TrimPrefix(lit, "/*"), "*/")
		}
		out = append(out, comment{
			Line: line, EndLine: line + strings.Count(lit, "\n"),
			Raw: lit, Body: strings.TrimSpace(body),
		})
	}
	if errs.Len() > 0 {
		errs.Sort()
		return out, fmt.Errorf("line %d: %s", errs[0].Pos.Line, errs[0].Msg)
	}
	return out, nil
}

func goParseFailure(f repofile.File, err error, rule string) *check.Finding {
	return &check.Finding{
		File: f.Path, Line: 1, Rule: rule,
		Problem: "cannot parse Go source: " + err.Error(),
		Fix:     "fix the Go syntax error so the file parses",
	}
}

func exampleOutputLines(name string, lang language, src []byte) map[int]bool {
	lines := map[int]bool{}
	if lang != goSource || !strings.HasSuffix(name, "_test.go") {
		return lines
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return lines
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && goExample(fn) {
			markExampleOutput(fset, lastBodyComment(file.Comments, fn.Body), lines)
		}
	}
	return lines
}

func goExample(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || fn.Body == nil || fn.Type.TypeParams != nil || fn.Type.Params.NumFields() != 0 || fn.Type.Results.NumFields() != 0 {
		return false
	}
	rest, ok := strings.CutPrefix(fn.Name.Name, "Example")
	if !ok {
		return false
	}
	first, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !unicode.IsLower(first)
}

func lastBodyComment(groups []*ast.CommentGroup, body *ast.BlockStmt) *ast.CommentGroup {
	var last *ast.CommentGroup
	for _, g := range groups {
		if g.Pos() > body.Lbrace && g.End() < body.Rbrace {
			last = g
		}
	}
	return last
}

func markExampleOutput(fset *token.FileSet, group *ast.CommentGroup, lines map[int]bool) {
	if group == nil || !strings.HasPrefix(group.List[0].Text, "//") || !exampleOutput.MatchString(group.Text()) {
		return
	}
	for _, c := range group.List {
		for l := fset.Position(c.Pos()).Line; l <= fset.Position(c.End()).Line; l++ {
			lines[l] = true
		}
	}
}
