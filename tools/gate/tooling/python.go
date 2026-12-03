package tooling

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"scout/tools/gate/check"
)

type ruffDiagnostic struct {
	Code     *string `json:"code"`
	Message  string  `json:"message"`
	Filename string  `json:"filename"`
	Location struct {
		Row int `json:"row"`
	} `json:"location"`
	URL *string `json:"url"`
}

func runRuff(r *check.Run) ([]check.Finding, error) {
	files, err := selectFiles(r, byExt(".py", ".pyi"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, nil
	}
	bin, err := resolveTool(r, ruffTool)
	if err != nil {
		return nil, err
	}
	inv := invocation{parent: r.Context(), dir: r.Root, env: toolEnv(r), timeout: 5 * time.Minute}
	config := filepath.Join(r.Root, "ruff.toml")
	lint, err := ruffLint(inv, bin, config, r.Root, files)
	if err != nil {
		return nil, err
	}
	format, err := ruffFormat(inv, bin, config, files)
	if err != nil {
		return nil, err
	}
	return append(lint, format...), nil
}

func ruffLint(inv invocation, bin, config, root string, files []string) ([]check.Finding, error) {
	res, err := runTool(inv, bin, append([]string{"check", "--config", config, "--no-cache", "--force-exclude", "--ignore-noqa", "--no-fix", "--output-format=json", "--"}, files...)...)
	if err != nil {
		return nil, err
	}
	lint, err := parseRuff(root, res.stdout)
	if err != nil || (res.exitCode != 0 && len(lint) == 0) {
		return nil, fmt.Errorf("ruff check exited %d: %v %s", res.exitCode, err, res.stderr)
	}
	return lint, nil
}

func ruffFormat(inv invocation, bin, config string, files []string) ([]check.Finding, error) {
	res, err := runTool(inv, bin, append([]string{"format", "--config", config, "--no-cache", "--force-exclude", "--check", "--output-format=concise", "--"}, files...)...)
	if err != nil {
		return nil, err
	}
	format := parseRuffFormat(res.stdout)
	if res.exitCode != 0 && len(format) == 0 {
		return nil, fmt.Errorf("ruff format exited %d: %s%s", res.exitCode, res.stdout, res.stderr)
	}
	return format, nil
}

func parseRuff(root, out string) ([]check.Finding, error) {
	var diags []ruffDiagnostic
	if err := json.Unmarshal([]byte(out), &diags); err != nil {
		return nil, fmt.Errorf("ruff report: %w", err)
	}
	findings := make([]check.Finding, 0, len(diags))
	for _, d := range diags {
		code := "syntax"
		if d.Code != nil {
			code = *d.Code
		}
		fix := "fix the code; inline noqa is ignored, so a justified exception goes in ruff.toml per-file-ignores with a rationale comment"
		if d.URL != nil {
			fix = "change the code as " + *d.URL + " describes; inline noqa is ignored"
		}
		findings = append(findings, check.Finding{File: relTo(root, d.Filename), Line: d.Location.Row, Rule: "RUFF." + code, Problem: d.Message, Fix: fix})
	}
	return findings, nil
}

var ruffUnformatted = regexp.MustCompile(`^(.+?):\d+:\d+: unformatted: `)

func parseRuffFormat(out string) []check.Finding {
	var findings []check.Finding
	for _, line := range strings.Split(out, "\n") {
		m := ruffUnformatted.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		findings = append(findings, check.Finding{File: m[1], Rule: "RUFF.FORMAT", Problem: "not formatted as ruff.toml [format] requires", Fix: "run ruff format " + m[1]})
	}
	return findings
}

func relTo(root, file string) string {
	if rel, err := filepath.Rel(root, file); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(file)
}

var mypyLine = regexp.MustCompile(`^(.+?):(\d+): error: (.*?)(?:  \[([a-z-]+)\])?$`)

func runMypy(r *check.Run) ([]check.Finding, error) {
	var files []string
	if r.Explicit {
		var err error
		if files, err = selectFiles(r, byExt(".py", ".pyi")); err != nil || len(files) == 0 {
			return nil, err
		}
	}
	bin, err := resolveTool(r, mypyTool)
	if err != nil {
		return nil, err
	}
	args := append([]string{"--config-file", filepath.Join(r.Root, "mypy.ini"), "--cache-dir", filepath.Join(r.TempDir, "mypy"), "--no-error-summary", "--no-pretty"}, files...)
	res, err := runTool(invocation{parent: r.Context(), dir: r.Root, env: toolEnv(r), timeout: 5 * time.Minute}, bin, args...)
	if err != nil {
		return nil, err
	}
	typed := parseMypy(res.stdout)
	if res.exitCode != 0 && len(typed) == 0 {
		return nil, fmt.Errorf("mypy exited %d: %s%s", res.exitCode, res.stdout, res.stderr)
	}
	return typed, nil
}

func parseMypy(out string) []check.Finding {
	var findings []check.Finding
	for _, line := range strings.Split(out, "\n") {
		m := mypyLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		code := m[4]
		if code == "" {
			code = "error"
		}
		findings = append(findings, check.Finding{File: m[1], Line: n, Rule: "MYPY." + code, Problem: m[3], Fix: "fix the type error"})
	}
	return findings
}
