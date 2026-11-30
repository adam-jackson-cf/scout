package selfcheck

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"scout/tools/gate/check"
)

func Checks() []check.Check {
	return []check.Check{
		{Name: "self.validator", Rules: []string{"GATE.self-check"}, Modes: []check.Mode{check.Proofs}, Run: runValidator},
		{Name: "self.hook", Rules: []string{"GATE.enforced"}, Modes: []check.Mode{check.CI}, Run: runHookScenario},
	}
}

type job struct {
	rule  string
	limit time.Duration
	fix   string
	argv  []string
}

func runValidator(r *check.Run) ([]check.Finding, error) {
	return command(r, job{rule: "GATE.self-check", limit: 30 * time.Minute, fix: "fix each proofs FAIL line above, then rerun go run ./tools/gate proofs",
		argv: []string{"python3", "tools/validate_rule_coverage.py", "--root", r.Root}})
}

func runHookScenario(r *check.Run) ([]check.Finding, error) {
	if r.Explicit {
		return nil, nil
	}
	return command(r, job{rule: "GATE.enforced", limit: 40 * time.Minute, fix: "fix each hookscenario FAIL line above so a commit through the installed hook from a linked worktree leaves refs, branches and Git config unchanged",
		argv: []string{"go", "run", "./tools/gate/hookscenario"}})
}

func command(r *check.Run, j job) ([]check.Finding, error) {
	ctx, cancel := context.WithTimeout(context.Background(), j.limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, j.argv[0], j.argv[1:]...)
	cmd.Dir = r.Root
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	fmt.Fprint(os.Stderr, out.String())
	if err == nil {
		return nil, nil
	}
	if _, failed := err.(*exec.ExitError); !failed || ctx.Err() != nil {
		return nil, fmt.Errorf("%s: %w", strings.Join(j.argv, " "), err)
	}
	return []check.Finding{{File: strings.Join(j.argv, " "), Rule: j.rule, Problem: "exited " + err.Error(), Fix: j.fix}}, nil
}
