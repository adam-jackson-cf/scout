//go:build boundary

package check

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRequireStagedWorktreeRejectsIgnoredGoSource(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	r := &Run{Root: t.TempDir(), Deadline: ctx}
	git := func(args ...string) {
		t.Helper()
		if _, err := r.Git(args...); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, contents string) {
		t.Helper()
		full := filepath.Join(r.Root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	git("init", "--quiet")
	write(".gitignore", "local.go\n.tools/\nthird_party/\n")
	write("internal/example/example.go", "package example\n")
	git("add", ".")
	write(".tools/cache.go", "package cache\n")
	write("third_party/vendor.go", "package vendor\n")
	if err := r.RequireStagedWorktree(); err != nil {
		t.Fatal(err)
	}

	const ignored = "internal/example/local.go"
	write(ignored, "package example\n")
	if err := r.RequireStagedWorktree(); err == nil || !strings.Contains(err.Error(), "ignored Go source") || !strings.Contains(err.Error(), ignored) {
		t.Fatalf("expected the staged-worktree guard to identify %s, got %v", ignored, err)
	}
	git("add", "-f", ignored)
	if err := r.RequireStagedWorktree(); err != nil {
		t.Fatal(err)
	}
}
