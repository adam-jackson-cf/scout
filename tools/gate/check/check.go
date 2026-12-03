package check

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Mode string

const (
	Commit  Mode = "commit"
	CI      Mode = "ci"
	RunTier Mode = "run"
)

type Finding struct {
	File    string
	Line    int
	Rule    string
	Problem string
	Fix     string
}

func (f Finding) String() string {
	loc := f.File
	if f.Line > 0 {
		loc = fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	return fmt.Sprintf("%s: %s: %s; %s", loc, f.Rule, f.Problem, f.Fix)
}

type Change struct {
	Status string
	Path   string
	From   string
}

type Run struct {
	Deadline  context.Context
	Root      string
	Mode      Mode
	Paths     []string
	Explicit  bool
	IndexFile string
	Tier      string
	TempDir   string
}

func (r *Run) Context() context.Context {
	if r.Deadline != nil {
		return r.Deadline
	}
	return context.Background()
}

type Check struct {
	Name  string
	Rules []string
	Modes []Mode
	Run   func(*Run) ([]Finding, error)
}

func (c Check) Runs(m Mode) bool {
	if len(c.Modes) == 0 {
		return m == Commit || m == CI
	}
	for _, x := range c.Modes {
		if x == m {
			return true
		}
	}
	return false
}

func (r *Run) Git(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	env := r.GitEnv()
	if len(args) > 0 && args[0] == "-C" {
		env = os.Environ()
	}
	cmd := Command(ctx, r.Root, env, "git", args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// RequireStagedWorktree keeps checks that read disk in sync with the commit index.
func (r *Run) RequireStagedWorktree() error {
	unstaged, err := r.Git("diff", "--name-only", "-z", "--ignore-submodules=none", "--no-ext-diff", "--no-textconv")
	if err != nil {
		return err
	}
	untracked, err := r.Git("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	if unstaged != "" || untracked != "" {
		return fmt.Errorf("commit requires a staged-only worktree; stage or stash unstaged edits and untracked files (see git status --short)")
	}
	ignored, err := r.Git("ls-files", "--others", "--ignored", "--exclude-standard", "-z", "--",
		"*.go", ":(exclude).tools/**", ":(exclude)third_party/**")
	if err != nil {
		return err
	}
	if first, _, _ := strings.Cut(ignored, "\x00"); first != "" {
		return fmt.Errorf("commit requires a staged-only worktree; remove ignored Go source %q or explicitly stage it if it belongs in the commit", first)
	}
	return nil
}

func (r *Run) StagedChanges() ([]Change, error) {
	args := []string{"diff", "--name-status", "-z", "--find-renames", "--no-ext-diff", "--cached"}
	raw, err := r.Git(args...)
	if err != nil {
		return nil, err
	}
	return parseNameStatus(raw), nil
}

func parseNameStatus(raw string) []Change {
	parts := strings.Split(strings.TrimRight(raw, "\x00"), "\x00")
	var out []Change
	for i := 0; i < len(parts); i++ {
		st := parts[i]
		if st == "" {
			continue
		}
		if st[0] == 'R' || st[0] == 'C' {
			if i+2 >= len(parts) {
				break
			}
			out = append(out, Change{Status: st[:1], From: parts[i+1], Path: parts[i+2]})
			i += 2
			continue
		}
		if i+1 >= len(parts) {
			break
		}
		out = append(out, Change{Status: st[:1], Path: parts[i+1]})
		i++
	}
	return out
}

func (r *Run) Tracked() ([]string, error) {
	if r.Explicit {
		return append([]string(nil), r.Paths...), nil
	}
	raw, err := r.Git("ls-files", "-z", "--cached")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range strings.Split(raw, "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

func IsolateGitEnv() (string, error) {
	var index string
	if idx := os.Getenv("GIT_INDEX_FILE"); idx != "" {
		abs, err := filepath.Abs(idx)
		if err != nil {
			return "", fmt.Errorf("GIT_INDEX_FILE %q: %w", idx, err)
		}
		index = abs
	}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "GIT_") && k != "GIT_CEILING_DIRECTORIES" {
			if err := os.Unsetenv(k); err != nil {
				return "", err
			}
		}
	}
	return index, nil
}

func (r *Run) GitEnv() []string {
	env := os.Environ()
	if r.IndexFile != "" {
		env = append(env, "GIT_INDEX_FILE="+r.IndexFile)
	}
	return env
}
