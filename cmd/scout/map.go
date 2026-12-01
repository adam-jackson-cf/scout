package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"scout/internal/clawpatch"
	"scout/internal/domain"
	"scout/internal/engine"
	"scout/internal/policy"
)

func resolveMapInputs(flags *commonFlags, authorized bool) (engine.Config, policy.Policy, error) {
	root, err := filepath.Abs(flags.root)
	if err != nil {
		return engine.Config{}, policy.Policy{}, err
	}
	flags.root = root
	cfg, err := engineConfig(flags, authorized)
	if err != nil {
		return engine.Config{}, policy.Policy{}, err
	}
	pol, err := headPolicy(root)
	if err != nil {
		return engine.Config{}, policy.Policy{}, err
	}
	return cfg, pol, nil
}

// mapCmd is `scout map`: the Clawpatch agent map runs only at onboarding (the
// `--event` check, attempted until one map has completed) and on manual
// `--refresh` (REQ-13).
func mapCmd(ctx context.Context, args []string) int {
	set := flag.NewFlagSet("map", flag.ContinueOnError)
	flags := common(set)
	var force, defaultBranch, authorized bool
	var event string
	set.BoolVar(&force, "refresh", false, "force one agent map now")
	set.BoolVar(&authorized, "allow-egress", false, "authorize source egress for the agent mapper")
	set.StringVar(&event, "event", "", "run kind for the onboarding check: pr|push|nightly")
	set.BoolVar(&defaultBranch, "default-branch", false, "the push targets the default branch")
	if !parse(set, args, flags) {
		return exitUnavailable
	}
	if !force && event == "" {
		return emit(flags, "unavailable", exitUnavailable, nil, errors.New("--event or --refresh is required"))
	}
	cfg, pol, err := resolveMapInputs(flags, authorized)
	if err != nil {
		return emit(flags, "unavailable", exitUnavailable, nil, err)
	}
	root := flags.root
	store, err := openStore(flags)
	if err != nil {
		return emit(flags, "unavailable", exitUnavailable, nil, err)
	}
	defer closeStore(store)
	client, err := clawpatch.New(root, clawpatch.Config{BinaryPath: cfg.ClawpatchBinary, EgressAuthorized: cfg.ClawpatchEgressAuthorized, Provider: cfg.ClawpatchProvider})
	if err != nil {
		return emit(flags, "unavailable", exitUnavailable, nil, err)
	}
	run := engine.RefreshRun{Event: domain.LaneTrigger(event), DefaultBranch: defaultBranch, Force: force}
	head, err := exec.CommandContext(ctx, "git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return emit(flags, "unavailable", exitUnavailable, nil, fmt.Errorf("resolve HEAD for the area snapshot: %w", err))
	}
	revision := strings.TrimSpace(string(head))
	refresher := &engine.Refresher{Store: store, Mapper: client, Now: time.Now, Areas: engine.AreaSnapshot{Root: root, Revision: revision, MatchJaccard: pol.Mapping().AreasMatchJaccard}}
	outcome, err := refresher.Run(ctx, run)
	if err != nil {
		return emit(flags, "unavailable", exitUnavailable, nil, err)
	}
	code := exitComplete
	if outcome.Status == engine.RefreshBlocked {
		code = exitPartial
	}
	return emit(flags, string(outcome.Status), code, outcome, nil)
}
