package testrun

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"scout/tools/gate/check"
)

const (
	coverageRule   = "TEST.coverage-floor"
	coverageConfig = ".testcoverage.yml"
	coverageFix    = "add tests for the uncovered lines it lists"
)

func (s *session) coverProfile(r *check.Run, tier string) string {
	if (tier != TierT1 && tier != TierT2) || (r.Mode != check.Commit && r.Mode != check.CI) {
		return ""
	}
	p := filepath.Join(r.TempDir, "cover-"+tier+".out")
	s.covers[tier] = p
	return p
}

func runCoverage(r *check.Run) ([]check.Finding, error) {
	s := sessionFor(r)
	if err := s.prepare(r); err != nil {
		return nil, err
	}
	config := s.coverageConfig(r)
	if _, err := os.Stat(config); err != nil {
		return []check.Finding{{File: coverageConfig, Rule: coverageRule, Problem: "no coverage floor config", Fix: "restore " + coverageConfig + " with the owner-approved floors"}}, nil
	}
	for _, tier := range []string{TierT1, TierT2} {
		if _, err := s.run(r, tier); err != nil {
			return nil, err
		}
	}
	keep, err := s.judgedPackages(r)
	if err != nil {
		return nil, err
	}
	merged := filepath.Join(r.TempDir, "cover-merged.out")
	if err := mergeProfiles(merged, []string{s.covers[TierT1], s.covers[TierT2]}, keep); err != nil {
		return nil, err
	}
	tool, err := check.ToolPath(r.Root, "go-test-coverage")
	if err != nil {
		return nil, err
	}
	return floorCheck(r, s.col.Root, tool, config, merged)
}

func (s *session) untestedPackages() ([]string, error) {
	res, err := goCommand(s.ctx, s.col.Root, s.list.env, 5*time.Minute, "list", "-f", "{{.ImportPath}}\t{{join .GoFiles \",\"}}", "./...")
	if err != nil {
		return nil, err
	}
	if res.exit != 0 {
		return nil, fmt.Errorf("go list ./...: %s", strings.TrimSpace(string(res.out)))
	}
	tested := map[string]bool{}
	for _, p := range s.list.packages {
		tested[p] = true
	}
	var out []string
	for _, line := range strings.Split(string(res.out), "\n") {
		pkg, files, _ := strings.Cut(line, "\t")
		first, _, _ := strings.Cut(files, ",")
		if first != "" && !tested[pkg] && s.judged(pkg, first) {
			out = append(out, pkg)
		}
	}
	return out, nil
}

func (s *session) judged(pkg, file string) bool {
	dir := strings.TrimPrefix(strings.TrimPrefix(pkg, s.col.Module), "/")
	if check.RoutineExcluded(path.Join(dir, file)) {
		return false
	}
	return dir != "internal/state/statetest" && !strings.HasPrefix(dir, "internal/state/statetest/")
}

func (s *session) coverageConfig(r *check.Run) string {
	config := filepath.Join(s.col.Root, coverageConfig)
	if r.Mode != check.Commit || r.Explicit {
		return config
	}
	staged := filepath.Join(r.TempDir, "testcoverage-staged.yml")
	data, err := r.Git("show", ":"+coverageConfig)
	if err != nil || os.WriteFile(staged, []byte(data), 0o600) != nil {
		return staged + ".missing"
	}
	return staged
}

func (s *session) judgedPackages(r *check.Run) (map[string]bool, error) {
	if r.Mode != check.Commit || r.Explicit {
		return nil, nil
	}
	affected, err := s.affected(r)
	if err != nil || affected == nil {
		return nil, err
	}
	skipped := map[string]bool{}
	for key := range s.list.byTier[TierT2] {
		if pkg := s.list.byKey[key].ImportPath; !affected[pkg] {
			skipped[pkg] = true
		}
	}
	keep := map[string]bool{}
	for _, pkg := range s.list.packages {
		keep[pkg] = !skipped[pkg]
	}
	for _, pkg := range s.untested {
		keep[pkg] = true
	}
	return keep, nil
}

func mergeProfiles(out string, profiles []string, keep map[string]bool) error {
	lines := []string{"mode: set"}
	for _, p := range profiles {
		if p == "" {
			continue
		}
		data, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		sc := bufio.NewScanner(strings.NewReader(string(data)))
		for sc.Scan() {
			line := sc.Text()
			file, _, ok := strings.Cut(line, ":")
			if !ok || strings.HasPrefix(line, "mode:") || keep != nil && !keep[path.Dir(file)] {
				continue
			}
			lines = append(lines, line)
		}
	}
	return os.WriteFile(out, []byte(strings.Join(lines, "\n")+"\n"), 0o600)
}

func floorCheck(r *check.Run, root, tool, config, profile string) ([]check.Finding, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	args := []string{"--config", config, "--profile", profile}
	if r.Mode == check.Commit {
		args = append(args, "--threshold-total", "60")
	}
	cmd := check.Command(ctx, root, nil, tool, args...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var exit *exec.ExitError
	if err == nil {
		return nil, nil
	}
	if !errors.As(err, &exit) {
		return nil, fmt.Errorf("go-test-coverage: %w", err)
	}
	return belowFloor(string(out)), nil
}

func belowFloor(out string) []check.Finding {
	var fs []check.Finding
	in := false
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.Contains(line, "below threshold:"):
			in = true
		case strings.TrimSpace(line) == "":
			in = false
		case in:
			if f := strings.Fields(line); len(f) >= 4 {
				fs = append(fs, check.Finding{File: coverageConfig, Rule: coverageRule, Problem: fmt.Sprintf("%s coverage %s %s is below its floor %s", f[0], f[1], f[2], f[3]), Fix: coverageFix})
			}
		}
	}
	if len(fs) == 0 {
		fs = append(fs, check.Finding{File: coverageConfig, Rule: coverageRule, Problem: "go-test-coverage failed: " + strings.Join(strings.Fields(out), " "), Fix: coverageFix})
	}
	return fs
}
