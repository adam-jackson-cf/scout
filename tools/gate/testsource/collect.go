package testsource

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"scout/tools/gate/check"
)

type StaticTest struct {
	ImportPath string
	Display    string
	Name       string
	Constraint string
}

type Collection struct {
	Root   string
	Module string
	Tiers  Tiers
	Tests  []StaticTest
	Files  []StaticFile
}

type StaticFile struct {
	Display    string
	Dir        string
	Constraint string
}

func Collect(r *check.Run) (*Collection, error) {
	root, paths, err := testPaths(r)
	if err != nil {
		return nil, err
	}
	module, err := modulePath(root)
	if err != nil {
		return nil, err
	}
	col := &Collection{Root: root, Module: module, Tiers: ScoutTiers()}
	for _, name := range paths {
		if !strings.HasSuffix(name, "_test.go") || strings.Contains("/"+name, "/testdata/") || check.RoutineExcluded(name) {
			continue
		}
		if err := col.addTestFile(r.Root, name); err != nil {
			return nil, err
		}
	}
	return col, nil
}

func testPaths(r *check.Run) (string, []string, error) {
	if !r.Explicit {
		paths, err := r.Tracked()
		return r.Root, paths, err
	}
	for _, name := range r.Paths {
		root := filepath.Join(r.Root, name)
		info, err := os.Stat(root)
		if err != nil {
			return "", nil, err
		}
		if info.IsDir() {
			if len(r.Paths) != 1 {
				return "", nil, fmt.Errorf("--path %s: a test fixture directory must be selected on its own", name)
			}
			paths, err := fixturePaths(root)
			return root, paths, err
		}
	}
	return r.Root, r.Paths, nil
}

func fixturePaths(root string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&fs.ModeSymlink != 0 {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err == nil {
			paths = append(paths, filepath.ToSlash(rel))
		}
		return err
	})
	return paths, err
}

func (col *Collection) addTestFile(repo, name string) error {
	file := filepath.Join(col.Root, name)
	src, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	display, err := filepath.Rel(repo, file)
	if err != nil {
		return err
	}
	dir, tag := path.Dir(name), buildConstraint(src)
	display = filepath.ToSlash(display)
	col.Files = append(col.Files, StaticFile{Display: display, Dir: dir, Constraint: tag})
	parsed, _ := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if parsed == nil {
		return nil
	}
	pkg := path.Join(col.Module, dir)
	for _, decl := range parsed.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && isTestName(fn.Name.Name) {
			col.Tests = append(col.Tests, StaticTest{ImportPath: pkg, Display: display, Name: fn.Name.Name, Constraint: tag})
		}
	}
	return nil
}

func isTestName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Test")
	return ok && name != "TestMain" && (rest == "" || rest[0] < 'a' || rest[0] > 'z')
}

func (s StaticTest) ID() string { return fmt.Sprintf("%s::%s", s.Display, s.Name) }
