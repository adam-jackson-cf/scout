package codeintegrity

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"

	"scout/tools/gate/check"
	"scout/tools/gate/codeintegrity/repofile"
)

const (
	pythonPlaceholderFix = "implement the function, delete it, or declare it as a Protocol, abstract or @overload method"
	placeholderFix       = "implement the function or delete it"
)

var (
	placeholderText  = regexp.MustCompile(`(?i)\b(todo|tbd|not (yet )?implemented|unimplemented|implement me)\b`)
	shellFuncHeader  = regexp.MustCompile(`^[ \t]*(?:function[ \t]+([A-Za-z_][A-Za-z0-9_:.-]*)[ \t]*(?:\(\))?|([A-Za-z_][A-Za-z0-9_:.-]*)[ \t]*\(\))[ \t]*(\{.*)?$`)
	shellPrint       = regexp.MustCompile(`^(?:echo|printf)[ \t]`)
	shellFailingExit = regexp.MustCompile(`^(?:exit|return)[ \t]+[1-9][0-9]*$`)
	shellStatement   = regexp.MustCompile(`[;\n]`)
)

type placeholder struct {
	line    int
	endLine int
	name    string
	fix     string
}

func runPlaceholders(r *check.Run) ([]check.Finding, error) {
	a, err := analyse(r)
	if err != nil {
		return nil, err
	}
	l, err := loadLayout(r)
	if err != nil {
		return nil, err
	}
	return filter(r, "code-placeholders", productPlaceholders(l, a)), nil
}

func productPlaceholders(l layout, a *analysis) []check.Finding {
	var out []check.Finding
	for _, f := range a.files {
		if l.testPath(f.Path) {
			continue
		}
		found, failure := filePlaceholders(f, a.python[f.Path])
		if failure != nil {
			out = append(out, *failure)
			continue
		}
		out = append(out, placeholderFindings(f, found)...)
	}
	return out
}

func filePlaceholders(f repofile.File, rep pyReport) ([]placeholder, *check.Finding) {
	lang, _ := classify(f.Path, f.Data)
	switch {
	case lang == pythonSource && strings.HasSuffix(f.Path, ".pyi"):
		return nil, nil
	case lang == pythonSource && rep.Error != "":
		failure := parseFailure(f, rep, rulePlaceholders)
		return nil, &failure
	case lang == pythonSource:
		return pythonPlaceholders(rep), nil
	case lang == goSource:
		return goPlaceholders(f)
	case check.ShellScript(f.Path, f.Data):
		return shellPlaceholders(f.Data), nil
	}
	return nil, nil
}

func placeholderFindings(f repofile.File, found []placeholder) []check.Finding {
	var out []check.Finding
	for _, p := range found {
		if line, ok := f.AnyAdded(p.line, p.endLine); ok {
			out = append(out, check.Finding{
				File: f.Path, Line: line, Rule: rulePlaceholders,
				Problem: fmt.Sprintf("placeholder body in function %q", p.name),
				Fix:     p.fix,
			})
		}
	}
	return out
}

func pythonPlaceholders(rep pyReport) []placeholder {
	out := make([]placeholder, 0, len(rep.Placeholders))
	for _, p := range rep.Placeholders {
		out = append(out, placeholder{line: p.Line, endLine: p.EndLine, name: p.Name, fix: pythonPlaceholderFix})
	}
	return out
}

func goPlaceholders(f repofile.File) ([]placeholder, *check.Finding) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, f.Path, f.Data, parser.SkipObjectResolution)
	if err != nil {
		return nil, goParseFailure(f, err, rulePlaceholders)
	}
	var out []placeholder
	add := func(node ast.Node, body *ast.BlockStmt, name string) {
		if placeholderPanic(body) {
			out = append(out, placeholder{line: fset.Position(node.Pos()).Line, endLine: fset.Position(node.End()).Line, name: name, fix: placeholderFix})
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch fn := n.(type) {
		case *ast.FuncDecl:
			add(fn, fn.Body, fn.Name.Name)
		case *ast.FuncLit:
			add(fn, fn.Body, "function literal")
		}
		return true
	})
	return out, nil
}

func placeholderPanic(body *ast.BlockStmt) bool {
	if body == nil || len(body.List) != 1 {
		return false
	}
	stmt, ok := body.List[0].(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := stmt.X.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	if callee, ok := call.Fun.(*ast.Ident); !ok || callee.Name != "panic" {
		return false
	}
	return placeholderLiteral(call.Args[0])
}

func placeholderLiteral(arg ast.Expr) bool {
	lit, ok := arg.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	message, err := strconv.Unquote(lit.Value)
	return err == nil && placeholderText.MatchString(message)
}

type shellScan struct {
	found   []placeholder
	name    string
	start   int
	pending bool
	inside  bool
	depth   int
	quote   byte
	body    strings.Builder
}

type shellStep int

const (
	shellKeep shellStep = iota
	shellComment
	shellClosed
)

func shellPlaceholders(src []byte) []placeholder {
	s := &shellScan{}
	for i, line := range strings.Split(string(src), "\n") {
		s.line(i+1, line)
	}
	return s.found
}

func (s *shellScan) line(n int, text string) {
	trimmed := strings.TrimLeft(text, " \t")
	switch {
	case s.inside:
		s.consume(n, text)
		return
	case s.pending && trimmed == "":
		return
	case s.pending && strings.HasPrefix(trimmed, "{"):
		s.open(n, trimmed[1:])
		return
	}
	s.pending = false
	m := shellFuncHeader.FindStringSubmatch(text)
	if m == nil {
		return
	}
	s.name, s.start = m[1]+m[2], n
	if m[3] == "" {
		s.pending = true
		return
	}
	s.open(n, m[3][1:])
}

func (s *shellScan) open(n int, rest string) {
	s.depth, s.quote, s.inside, s.pending = 1, 0, true, false
	s.body.Reset()
	s.consume(n, rest)
}

func (s *shellScan) consume(n int, text string) {
	prev := byte(' ')
	for i := 0; i < len(text); i++ {
		c := text[i]
		if s.quote == '"' && c == '\\' {
			s.body.WriteString(text[i:min(i+2, len(text))])
			i++
			continue
		}
		switch s.step(c, prev) {
		case shellComment:
			s.body.WriteByte('\n')
			return
		case shellClosed:
			s.close(n)
			return
		}
		s.body.WriteByte(c)
		prev = c
	}
	s.body.WriteByte('\n')
}

func (s *shellScan) step(c, prev byte) shellStep {
	switch {
	case s.quote != 0:
		if c == s.quote {
			s.quote = 0
		}
	case c == '"' || c == '\'':
		s.quote = c
	case c == '#' && strings.IndexByte(" \t;", prev) >= 0:
		return shellComment
	case c == '{':
		s.depth++
	case c == '}':
		s.depth--
		if s.depth == 0 {
			return shellClosed
		}
	}
	return shellKeep
}

func (s *shellScan) close(n int) {
	s.inside = false
	if shellPlaceholderBody(s.body.String()) {
		s.found = append(s.found, placeholder{line: s.start, endLine: n, name: s.name, fix: placeholderFix})
	}
}

func shellPlaceholderBody(body string) bool {
	var kept []string
	for _, part := range shellStatement.Split(body, -1) {
		if st := strings.TrimSpace(part); st != "" {
			kept = append(kept, st)
		}
	}
	switch len(kept) {
	case 1:
		return kept[0] == ":" || kept[0] == "true" || shellPlaceholderPrint(kept[0])
	case 2:
		return shellPlaceholderPrint(kept[0]) && shellFailingExit.MatchString(kept[1])
	}
	return false
}

func shellPlaceholderPrint(statement string) bool {
	return shellPrint.MatchString(statement) && placeholderText.MatchString(statement)
}
