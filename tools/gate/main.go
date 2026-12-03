package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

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
	skipAudit        bool
}

func parseArgs(args []string) (options, bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/gate commit|ci|run|list|later-tiers [--skip-audit] [--tier TIER] [--only NAME,...] [--path P ...]")
		return options{}, false
	}
	o := options{mode: args[0]}
	fs := flag.NewFlagSet("gate", flag.ContinueOnError)
	fs.StringVar(&o.only, "only", "", "comma-separated check names")
	fs.StringVar(&o.tier, "tier", "", "run mode: the tier to run, t1, t1-deferred, t2, t2-deferred or t3-<tag>")
	if o.mode == string(check.CI) {
		fs.BoolVar(&o.skipAudit, "skip-audit", false, "leave dependency auditing out of this CI run")
	}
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
	return runGate(o, checks, index)
}

const ciBudget = 300 * time.Second

func runGate(o options, checks []check.Check, index string) int {
	mode := check.Mode(o.mode)
	ctx := context.Background()
	if mode == check.CI {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, ciBudget)
		defer cancel()
	}
	if err := configureGo(mode); err != nil {
		fmt.Fprintln(os.Stderr, "gate:", err)
		return 2
	}
	r, err := newRun(ctx, mode, o.paths, index)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gate:", err)
		return 2
	}
	defer removeTemp(r.TempDir)
	if o.mode == "later-tiers" {
		return runLaterTiers(r)
	}
	r.Tier = o.tier
	skipAudit := mode == check.CI && (o.skipAudit || offlineCI() || os.Getenv("SCOUT_SKIP_AUDIT") == "1")
	if skipAudit {
		fmt.Fprintln(os.Stderr, "gate: dependency audit skipped")
	}
	return execute(r, selectChecks(checks, mode, o.only, skipAudit))
}

func runLaterTiers(r *check.Run) int {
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

func offlineCI() bool { return os.Getenv("CI_GATE_OFFLINE") == "1" }

func configureGo(mode check.Mode) error {
	settings := map[string]string{"CGO_ENABLED": "0"}
	if mode == check.Commit || mode == check.CI && offlineCI() {
		settings["GOPROXY"] = "off"
		settings["GONOPROXY"] = "none"
		settings["GOSUMDB"] = "off"
		settings["GOVCS"] = "*:off"
	}
	for key, value := range settings {
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return nil
}

func newRun(ctx context.Context, mode check.Mode, paths []string, index string) (*check.Run, error) {
	r := &check.Run{Deadline: ctx, Mode: mode, Paths: paths, Explicit: len(paths) > 0, IndexFile: index}
	top, err := r.Git("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	r.Root = strings.TrimSpace(top)
	if mode == check.Commit {
		if err := r.RequireStagedWorktree(); err != nil {
			return nil, err
		}
	}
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

func selectChecks(checks []check.Check, mode check.Mode, only string, skipAudit bool) []check.Check {
	want := map[string]bool{}
	for _, n := range strings.Split(only, ",") {
		if n != "" {
			want[n] = true
		}
	}
	var out []check.Check
	for _, c := range checks {
		if skipAudit && c.Name == "dependency-audit" {
			continue
		}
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
		if r.Context().Err() != nil {
			fmt.Fprintf(os.Stderr, "gate: CI exceeded its %s wall-clock budget during %s\n", ciBudget, c.Name)
			return 1
		}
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
