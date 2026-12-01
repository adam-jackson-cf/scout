package testsource

import (
	"fmt"
	"go/ast"
	"regexp"
	"slices"
	"strings"

	"scout/tools/gate/check"
)

var (
	nameToken  = regexp.MustCompile(`[A-Z]*[a-z0-9]+|[A-Z]+`)
	hookTokens = map[string][]string{"for": {"test", "tests", "testing"}, "test": {"only", "hook", "hooks", "seam", "seams"}, "testing": {"only"}}
)

type namedDecl struct {
	id   *ast.Ident
	kind string
}

func hookNameFindings(c *corpus, f *goFile) []check.Finding {
	var out []check.Finding
	for _, d := range f.AST.Decls {
		for _, n := range declNames(d) {
			if !hookNamed(n.id.Name) || hookExcepted(c, symbol{file: f, name: n.id.Name}) {
				continue
			}
			out = append(out, check.Finding{File: c.display(f.Path), Line: c.line(n.id.Pos()), Rule: "TEST.no-test-hooks",
				Problem: fmt.Sprintf("%s %s is named as a test-only path", n.kind, n.id.Name), Fix: hookFix})
		}
	}
	return out
}

func hookNamed(name string) bool {
	if strings.HasSuffix(name, "_test") || strings.HasSuffix(name, "_testing") {
		return true
	}
	toks := nameToken.FindAllString(name, -1)
	for i := 0; i+1 < len(toks); i++ {
		if slices.Contains(hookTokens[strings.ToLower(toks[i])], strings.ToLower(toks[i+1])) {
			return true
		}
	}
	return false
}

func declNames(d ast.Decl) []namedDecl {
	switch d := d.(type) {
	case *ast.FuncDecl:
		kind := "function"
		if d.Recv != nil {
			kind = "method"
		}
		return append([]namedDecl{{d.Name, kind}}, fieldNames(d.Type.Params, "parameter")...)
	case *ast.GenDecl:
		return specNames(d)
	}
	return nil
}

func specNames(d *ast.GenDecl) []namedDecl {
	var out []namedDecl
	for _, s := range d.Specs {
		switch s := s.(type) {
		case *ast.TypeSpec:
			out = append(out, namedDecl{s.Name, "type"})
			if st, ok := s.Type.(*ast.StructType); ok {
				out = append(out, fieldNames(st.Fields, "field")...)
			}
		case *ast.ValueSpec:
			for _, n := range s.Names {
				out = append(out, namedDecl{n, d.Tok.String()})
			}
		}
	}
	return out
}

func fieldNames(fl *ast.FieldList, kind string) []namedDecl {
	if fl == nil {
		return nil
	}
	var out []namedDecl
	for _, f := range fl.List {
		for _, n := range f.Names {
			out = append(out, namedDecl{n, kind})
		}
	}
	return out
}
