---
name: "testing-approach"
description: "Use when writing, changing, moving or deleting tests in scout."
---

# Task

## Precedence

- This repository's instruction files and the files each route names take precedence; this skill routes to them and fills gaps.
- Read the route for the task before starting it, and every file the route names, in order.

## Tiers and facts

- T1 (untagged; repository build constraint none): selected by test files with no `//go:build` line, outside `proofs.toml` `[layout] exclude`; run `go run ./tools/gate run --tier t1` (the hook's selection under its T1 sandbox and temporary HOME) on every change locally and per commit, where the commit hook runs it through `go run ./tools/gate commit` and the CI `gate` job through `go run ./tools/gate ci --base origin/main`; budget 30 s wall on machine `darwin-arm64-apple-m5-pro-go1-26-11`, report-only on other machines (`proofs.toml` `[[test_budget.machine]]`, checked by `test.budget` at commit, whose over-budget finding names the five slowest T1 tests).
- T2 (boundary; repository build constraint `boundary`): selected by `//go:build boundary`; run `go run ./tools/gate run --tier t2` (every T2 test); `go run ./tools/gate commit` runs the T2 tests a change affects locally and per commit, and `go run ./tools/gate ci --base origin/main` runs every T2 test before merge in the CI `gate` job; budget 15 minutes (owner default; no check or documented limit sets one).
- T1 deferred (deferred): selected by `//go:build deferred`; run `go run ./tools/gate run --tier t1-deferred`, with T2 before merge in the CI `gate` job (`go run ./tools/gate ci --base origin/main`); no tests yet.
- T2 deferred (boundary, deferred): selected by `//go:build boundary && deferred`; run `go run ./tools/gate run --tier t2-deferred` by hand, and nightly in the `Later tests` workflow (`.github/workflows/later.yml`), which runs each later tier that has test files; no tests yet.
- T3 (live; repository build constraint `live`): selected by `//go:build live`; run `go run ./tools/gate run --tier t3-live` by hand, and nightly in the `Later tests` workflow once the tier has test files; no budget; no tests yet; ask the user where the first one goes.
- T3 (exploratory; repository build constraint `exploratory`): selected by `//go:build exploratory`; run `go run ./tools/gate run --tier t3-exploratory` by hand, and nightly in the `Later tests` workflow once the tier has test files; no budget; no tests yet; ask the user where the first one goes.
- T3 (mutation; repository build constraint `mutation`): selected by `//go:build mutation`; run `go run ./tools/gate run --tier t3-mutation` by hand, and nightly in the `Later tests` workflow once the tier has test files; no budget; no tests yet; ask the user where the first one goes.
- T3 (load; repository build constraint `load`): selected by `//go:build load`; run `go run ./tools/gate run --tier t3-load` by hand, and nightly in the `Later tests` workflow once the tier has test files; no budget; no tests yet; ask the user where the first one goes.
- Deferral approvals: recorded in proofs.toml as `[[exception]]` entries with `rule = "TEST.tier-selectors"`, `check = "test.deferral"` (recommended, optional), `path` set to the test ID `"<file>::<TestName>"` (preferred, one entry per deferred test) or the exact `_test.go` file, `reason` (naming the job that runs the test and either the budget it breaks or the environment it needs and the point that lacks it), `approved_by` and `expires`. `test.tiers` fails on a deferred test without an unexpired approval, on an approval that names a path glob, on a reason that names no job and no broken budget or missing environment, and on an approval no deferred test matches (a file approval once no deferred test is in that file).
- Public entry points: `cmd/scout`: the `scout` CLI (`init`, `assess`, `diff`, `issues`, `triage`, `signals`, `state`, `serve`, …), driven in process through `run(ctx, args)`; `tools/gate`: `go run ./tools/gate commit|ci|run|proofs|list`; `internal/<package>`: its exported names.
- Layout: `*_test.go` beside the package it tests, one tier per file; test data in `<package>/testdata/` beside the tests that load it. Fixtures: `TestMain` in per-package `gitenv_test.go`, which unsets inherited `GIT_*` variables. Support code: `internal/state/statetest` and per-package support-only `_test.go` files such as `cmd/scout/subprocess_test.go`.
- Production inputs: `Now func() time.Time` fields with the production default `time.Now`, such as `engine.Refresher{Now: time.Now}` in `cmd/scout/map.go`.
- Name tests like `TestAssessKeepsIdentityAcrossRenameAfterPartialRun`.
- Coverage: floors in `.testcoverage.yml`: file 0, package 0, total 0; `^internal/association$` 85; measured at commit and in CI by `test.coverage` (proofs.toml claim test.coverage-ratchet, rule TEST.coverage-ratchet) over the T1 and T2 coverage profiles, leaving out at commit the packages whose T2 tests were not selected. Per-test limits: `proofs.toml` `[layout.test_tiers]` sets `package_timeout = "300s"` (a per-package hang guard).
- Boundary launch: child processes through `exec.CommandContext(boundedTestContext(t), …)` (30 s, per-package `subprocess_test.go`), and the CLI in process through `run(...)` over `git init` fixtures in `t.TempDir()`, with the pinned toolchain active (`source .tools/activate`) and the scanner sandbox present.
- Golden files: the globs in `proofs.toml` `[golden] globs`; verify with `go run ./tools/gate commit`; regenerate the parity fixtures with `python3 internal/association/testdata/gen/parity-fixtures.py --fastapi <clone> --axum <clone>` (CONTRIBUTING.md); no other golden has a regeneration command, so ask the user before adding one; record each change in `CHANGELOG.md` (`[golden] change_record`) as an entry naming the file and why it changed.

## Every task

- Tier a test by its design (what it drives) first, then its cost; never move a test to another tier because of its speed alone.
- Before handing over, run the commit hook configured in `.githooks/pre-commit` (installed with `git config core.hooksPath .githooks`), which runs `go run ./tools/gate commit` with the toolchain active (`source .tools/activate`). CI runs `go run ./tools/gate ci --base origin/main` (job `gate`, which also commits through the installed hook from a linked worktree) and `go run ./tools/gate proofs` (job `proofs`) on pull requests. `scout-nightly.yml` runs the pinned Scout guardian assessment on a schedule. `later.yml` runs `go run ./tools/gate run --tier <tier>` for each later tier that has test files on a schedule. Targeted runs never replace these.
- When a commit hook is installed, let it run and never bypass it. Automatic fixes: only through the commands the gate's findings name (`golangci-lint fmt`, `ruff format <file>`, `prettier --write <file>`).
- Never add skip, xfail, only, retry or quarantine markers, rerun until green, raise a timeout or loosen an assertion
  to get a pass, unless the user asks for it.

## Task routes

- Writing, changing, moving or deleting a test: [.agents/skills/testing-approach/references/writing-tests.md](references/writing-tests.md).
- Adding or changing a T2 boundary test or journey: [.agents/skills/testing-approach/references/boundary-tests.md](references/boundary-tests.md).
- A test passes and fails on the same tree: [.agents/skills/testing-approach/references/flaky-tests.md](references/flaky-tests.md).
- Reviewing or deleting tests, or changing the suite's run time: [.agents/skills/testing-approach/references/suite-maintenance.md](references/suite-maintenance.md).
- Adding or changing a property test: [.agents/skills/testing-approach/references/property-tests.md](references/property-tests.md).
- Adding, changing or regenerating golden or snapshot files: [.agents/skills/testing-approach/references/golden-files.md](references/golden-files.md).

## Repository decisions

- Adoption: option `full` and migration breadth `exemplars`, chosen by the owner on 2026-11-28.
- Property-tests runbook installed although no property library or property test exists yet (owner decision 2026-11-28, ongoing guidance). Name the library at the first property test; no `Property library` line exists until then.
- Deferral reasons and approvals go in `proofs.toml` `[[exception]]` entries with `rule = "TEST.tier-selectors"`, `check = "test.deferral"` (recommended, optional), `path` set to the test ID `<file>::<TestName>` (preferred, one per test) or the exact `_test.go` file, and a reason naming the job and either the budget it breaks or the environment it needs and the point that lacks it, never in a comment or in this skill (owner decision 2026-11-28, file paths and an optional check adopted from the skill contract 2026-11-30; enforced by `test.tiers`). Each deferral records its approval there and nowhere else, as `- Deferred T<n>: <path>; runs with <job>; approval in proofs.toml.`
- Research ledger: adopting this skill adds no row to `docs/research-ledger.md` (default kept by the owner, 2026-11-28; human documentation is never edited by this skill).
- Tests named by `docs/features/*.md`: migrations skip them, because renaming or rewriting them needs a feature-document edit and `SURFACE.feature-map` fails when a named test disappears (default kept by the owner, 2026-11-28).
- `evaluation/**` test files are frozen study checks that their own study runs; they sit in no tier and no gate or tier command selects them (owner decision 2026-11-28).
- `PATH` is a production input: production finds third-party CLIs (codex, claude, node, clawpatch, git, scanners) with `exec.LookPath`, so a T2 test may put a recorded or fake third-party CLI first on `PATH` with `t.Setenv`; never a fake of Scout's own binary or packages (agent decision under the owner's delegation, 2026-12-01).
- Tests that read files outside their package read repository artefacts on purpose, and only these: the declared golden inputs under `evaluation/` (`internal/history/activehours_panel_test.go`, `internal/eval/corpus_regression_test.go`), the shipped rule pack `internal/analyzers/rules` (`internal/eval/bundled_rules_test.go`), sibling package sources for import-boundary checks (`internal/decisions/eligibility_rank_test.go`), and `.github/workflows` and `scripts/` for the guardian workflow contract (`cmd/scout/guardian_workflow_test.go`). A new test reads its own package's `testdata/` (agent decision under the owner's delegation, 2026-12-01).
- Skill layout: routes to repository files are plain `path (heading)` text, because the gate's `SKILL.metadata` check refuses links that leave the skill folder; runbooks sit one level down in `references/` as `proofs.toml` `[layout.skills]` allows.
- Installed by this skill: .agents/skills/testing-approach/SKILL.md, .agents/skills/testing-approach/references/writing-tests.md, .agents/skills/testing-approach/references/boundary-tests.md, .agents/skills/testing-approach/references/flaky-tests.md, .agents/skills/testing-approach/references/suite-maintenance.md, .agents/skills/testing-approach/references/property-tests.md, .agents/skills/testing-approach/references/golden-files.md, AGENTS.md (Tests).
