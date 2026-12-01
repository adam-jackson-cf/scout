package main

import (
	"context"
	"flag"
	"os"

	"scout/internal/baseline"
	"scout/internal/domain"
	"scout/internal/engine"
	"scout/internal/policy"
)

// diff gates a pull request: head issues are attributed against the merge
// base, policy read from the base ref decides which introduced issues block.
func (c cli) diff(ctx context.Context, args []string) int {
	set := flag.NewFlagSet("diff", flag.ContinueOnError)
	flags := c.common(set)
	var base, head, summary, actor, text, remote, branch string
	var fork, noEgress bool
	set.StringVar(&base, "base", "", "base ref (required)")
	set.StringVar(&head, "head", "HEAD", "head ref; must be the checked-out HEAD")
	set.StringVar(&summary, "summary", "", "write the Markdown summary (<= 60 lines) to this file")
	set.StringVar(&actor, "override-actor", "", "actor who requested the override")
	set.StringVar(&text, "override-text", "", "PR body or label text carrying `scout:allow <id> reason=... ref=...` or `scout-override`")
	set.StringVar(&remote, "baseline-remote", "", "git remote (name, path or URL) holding the scout/state baseline")
	set.StringVar(&branch, "baseline-branch", "", "baseline branch (default scout/state)")
	set.BoolVar(&fork, "fork", false, "fork pull request: Jev never runs, ranking is the deterministic baseline")
	set.BoolVar(&noEgress, "no-egress", false, "forbid the Jev call even when consented")
	if !parse(set, args, flags) {
		return exitUnavailable
	}
	cfg := engine.DiffConfig{
		Config:  engine.Config{Root: flags.root, ClawpatchBinary: flags.binary, Provider: providerConfig(false)},
		BaseRef: base, HeadRef: head, OverrideActor: actor, OverrideText: text, Log: flags.stderr, JevKey: jevKey(), Fork: fork, NoEgress: noEgress,
	}
	if remote != "" {
		cfg.Baseline = func(ctx context.Context) (*engine.BaseState, error) {
			loaded, ok, err := baseline.LoadBase(ctx, baseline.Options{Repo: flags.root, Remote: remote, Branch: branch})
			if err != nil || !ok {
				return nil, err
			}
			state := &engine.BaseState{Issues: loaded.Issues, Revision: loaded.Revision, ToolDigest: loaded.ToolDigest, PolicyDigest: loaded.PolicyDigest}
			state.Gaps = engine.BaseGaps{}
			for _, gap := range loaded.Uninspected {
				state.Gaps[gap.Family] = "baseline family " + string(gap.Family) + " not fully inspected: " + gap.Reason
			}
			return state, nil
		}
	}
	report, err := engine.Diff(ctx, cfg)
	if err != nil {
		return emit(flags, report.Gate.Status, report.Gate.ExitCode, report, err)
	}
	text = engine.Summary(engine.SummaryInput{Gate: report.Gate, Ranking: report.Ranking, Issues: report.Issues, WouldBlock: report.WouldBlock, PreExisting: report.PreExisting, Health: report.Health, Pending: report.PendingAreas, Guard: report.AssociationGuard})
	if summary != "" {
		if writeErr := os.WriteFile(summary, []byte(text), 0o644); writeErr != nil {
			report.Gate.Reasons = append(report.Gate.Reasons, "summary not written: "+writeErr.Error())
			report.Gate.ExitCode = engine.ExitCode(true, false, false)
			report.Gate.Status = engine.StatusOf(report.Gate.ExitCode)
			return emit(flags, report.Gate.Status, report.Gate.ExitCode, report, writeErr)
		}
	}
	if !flags.json {
		return flags.printStdout(text, report.Gate.ExitCode)
	}
	return emit(flags, report.Gate.Status, report.Gate.ExitCode, report, nil)
}

// assessGate derives the gate block for a plain assessment under the policy
// committed at HEAD: with no base there is no differential, so nothing can be
// introduced or gated; only an incomplete required lane changes the exit code.
func assessGate(pol policy.Policy, result engine.Result) engine.GateOutput {
	return engine.Evaluate(engine.GateInput{
		Policy: pol, Head: result.Issues, Comparison: domain.ComparisonNone, Lanes: result.Lanes,
	})
}
