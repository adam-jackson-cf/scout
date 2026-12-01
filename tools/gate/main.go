package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"scout/tools/gate/basediff"
	"scout/tools/gate/basediff/scenario"
	"scout/tools/gate/check"
	"scout/tools/gate/codeintegrity"
	"scout/tools/gate/featuremap"
	"scout/tools/gate/naming"
	"scout/tools/gate/proof"
	"scout/tools/gate/pyquality"
	"scout/tools/gate/selfcheck"
	"scout/tools/gate/skill"
	"scout/tools/gate/structure"
	"scout/tools/gate/testrun"
	"scout/tools/gate/testsource"
	"scout/tools/gate/tooling"
)

func registry() []check.Check {
	var all []check.Check
	for _, f := range []func() []check.Check{
		tooling.Checks, codeintegrity.Checks, pyquality.Checks,
		structure.Checks, naming.Checks, skill.Checks, featuremap.Checks, basediff.Checks,
		testsource.Checks, testrun.Checks, selfcheck.Checks,
	} {
		all = append(all, f()...)
	}
	return all
}

type pathList []string

func (p *pathList) String() string     { return strings.Join(*p, ",") }
func (p *pathList) Set(v string) error { *p = append(*p, v); return nil }

func main() { os.Exit(run(os.Args[1:])) }

type options struct {
	mode, base, only, tier string
	paths                  pathList
	args                   []string
}

const usage = "usage: go run ./tools/gate commit|ci|run|proofs|list [--base REF] [--tier TIER] [--only NAME,...] [--path P ...]\n" +
	"       go run ./tools/gate scenario --only NAME,... <fixture with base/ and head/>"

func parseArgs(args []string) (options, bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return options{}, false
	}
	o := options{mode: args[0]}
	fs := flag.NewFlagSet("gate", flag.ContinueOnError)
	fs.StringVar(&o.base, "base", "", "base ref for ci diffs")
	fs.StringVar(&o.only, "only", "", "comma-separated check names")
	fs.StringVar(&o.tier, "tier", "", "run mode: the tier to run, t1, t1-deferred, t2, t2-deferred or t3-<tag>")
	fs.Var(&o.paths, "path", "explicit path to judge (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		return o, false
	}
	o.args = fs.Args()
	if o.mode == "list" {
		return o, true
	}
	if o.mode == "scenario" {
		return o, scenarioArgs(o)
	}
	switch check.Mode(o.mode) {
	case check.Commit, check.CI, check.RunTier, check.Proofs:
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

func scenarioArgs(o options) bool {
	if o.only == "" || len(o.args) != 1 || o.base != "" || o.tier != "" || len(o.paths) > 0 {
		fmt.Fprintln(os.Stderr, usage)
		return false
	}
	return true
}

func runScenario(o options) int {
	gate, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "gate: scenario:", err)
		return 2
	}
	code, err := scenario.Run(scenario.Spec{Gate: gate, Fixture: o.args[0], Only: o.only})
	if err != nil {
		fmt.Fprintln(os.Stderr, "gate: scenario:", err)
		return 2
	}
	return code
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
	if o.mode == "scenario" {
		return runScenario(o)
	}
	checks := registry()
	if o.mode == "list" {
		for _, c := range checks {
			fmt.Printf("%s\t%s\n", c.Name, strings.Join(c.Rules, ","))
		}
		return 0
	}
	r, err := newRun(check.Mode(o.mode), o.base, o.paths, index)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gate:", err)
		return 2
	}
	r.Tier = o.tier
	defer removeTemp(r.TempDir)
	return execute(r, selectChecks(checks, r.Mode, o.only))
}

func newRun(mode check.Mode, base string, paths []string, index string) (*check.Run, error) {
	r := &check.Run{Mode: mode, Base: base, Paths: paths, Explicit: len(paths) > 0, IndexFile: index}
	top, err := r.Git("rev-parse", "--show-toplevel")
	if err != nil {
		wd, werr := os.Getwd()
		if werr != nil {
			return nil, errors.Join(err, werr)
		}
		r.Root = wd
	} else {
		r.Root = strings.TrimSpace(top)
	}
	for i, p := range r.Paths {
		if rel, ok := repoRelative(r.Root, p); ok {
			r.Paths[i] = rel
		}
	}
	if r.Proofs, err = proof.Load(filepath.Join(r.Root, "proofs.toml")); err != nil {
		return nil, err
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
