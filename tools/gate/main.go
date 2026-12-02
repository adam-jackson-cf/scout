package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"scout/tools/gate/check"
	"scout/tools/gate/testrun"
	"scout/tools/gate/tooling"
)

func registry() []check.Check {
	return append(tooling.Checks(), testrun.Checks()...)
}

type pathList []string

func (p *pathList) String() string     { return strings.Join(*p, ",") }
func (p *pathList) Set(v string) error { *p = append(*p, v); return nil }

func main() { os.Exit(run(os.Args[1:])) }

type options struct {
	mode, only, tier string
	paths            pathList
}

func parseArgs(args []string) (options, bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/gate commit|ci|run|list|later-tiers [--tier TIER] [--only NAME,...] [--path P ...]")
		return options{}, false
	}
	o := options{mode: args[0]}
	fs := flag.NewFlagSet("gate", flag.ContinueOnError)
	fs.StringVar(&o.only, "only", "", "comma-separated check names")
	fs.StringVar(&o.tier, "tier", "", "run mode: the tier to run, t1, t1-deferred, t2, t2-deferred or t3-<tag>")
	fs.Var(&o.paths, "path", "explicit path to judge (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		return o, false
	}
	if o.mode == "list" || o.mode == "later-tiers" {
		return o, true
	}
	switch check.Mode(o.mode) {
	case check.Commit, check.CI, check.RunTier:
	default:
		fmt.Fprintf(os.Stderr, "gate: unknown mode %q\n", o.mode)
		return o, false
	}
	if (o.mode == string(check.RunTier)) != (o.tier != "") {
		fmt.Fprintln(os.Stderr, "gate: --tier is required by run mode and used only there")
		return o, false
	}
	return o, true
}

func run(args []string) int {
	index, err := check.IsolateGitEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, "gate:", err)
		return 2
	}
	o, ok := parseArgs(args)
	if !ok {
		return 2
	}
	checks := registry()
	if o.mode == "list" {
		for _, c := range checks {
			fmt.Printf("%s\t%s\n", c.Name, strings.Join(c.Rules, ","))
		}
		return 0
	}
	r, err := newRun(check.Mode(o.mode), o.paths, index)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gate:", err)
		return 2
	}
	defer removeTemp(r.TempDir)
	if o.mode == "later-tiers" {
		tiers, err := testrun.LaterTiers(r)
		if err == nil {
			err = json.NewEncoder(os.Stdout).Encode(tiers)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "gate:", err)
			return 1
		}
		return 0
	}
	r.Tier = o.tier
	return execute(r, selectChecks(checks, r.Mode, o.only))
}

func newRun(mode check.Mode, paths []string, index string) (*check.Run, error) {
	r := &check.Run{Mode: mode, Paths: paths, Explicit: len(paths) > 0, IndexFile: index}
	top, err := r.Git("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	r.Root = strings.TrimSpace(top)
	for i, p := range r.Paths {
		if rel, ok := repoRelative(r.Root, p); ok {
			r.Paths[i] = rel
		}
	}
	if r.TempDir, err = os.MkdirTemp("", "scout-gate-"); err != nil {
		return nil, err
	}
	return r, nil
}

func removeTemp(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, "gate:", err)
	}
}

func selectChecks(checks []check.Check, mode check.Mode, only string) []check.Check {
	want := map[string]bool{}
	for _, n := range strings.Split(only, ",") {
		if n != "" {
			want[n] = true
		}
	}
	var out []check.Check
	for _, c := range checks {
		if (len(want) == 0 || want[c.Name]) && c.Runs(mode) {
			out = append(out, c)
		}
	}
	return out
}

func execute(r *check.Run, checks []check.Check) int {
	status := 0
	for _, c := range checks {
		findings, err := c.Run(r)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gate: %s: %v\n", c.Name, err)
			status = 1
			continue
		}
		for _, f := range findings {
			fmt.Println(f.String())
			status = 1
		}
	}
	if status == 0 {
		fmt.Fprintf(os.Stderr, "gate: %s: %d checks passed\n", r.Mode, len(checks))
	}
	return status
}

func repoRelative(root, p string) (string, bool) {
	if !filepath.IsAbs(p) {
		return "", false
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		resolvedRoot = root
	}
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		resolved = p
	}
	rel, err := filepath.Rel(resolvedRoot, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return filepath.ToSlash(rel), true
}
