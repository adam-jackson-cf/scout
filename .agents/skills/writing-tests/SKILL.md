---
name: writing-tests
description: Add, revise, classify or debug Scout tests and fixtures using the repository's tiered Go test gate.
---

# Writing Scout tests

Prefer the package's caller-facing contract and existing test doubles. Keep
deterministic, in-process tests untagged (T1). Use `//go:build boundary` (T2) when
the behavior depends on Git, subprocesses or transport. Use temporary paths and
explicit timeouts at boundaries. Preserve signed experiment files under
`evaluation/` under the root project rules.

- [Writing tests](references/writing-tests.md) for assertions, fixtures and CLI tests.
- [Boundary tests](references/boundary-tests.md) for process, filesystem and transport checks.
- [Flaky tests](references/flaky-tests.md) for reproducing and diagnosing intermittent failures.
- [Suite maintenance](references/suite-maintenance.md) for tier changes, coverage and budgets.
- [Golden files](references/golden-files.md) for canonical outputs and fixture updates.

Run `go run ./tools/gate run --tier t1` or `--tier t2` after activating the pinned
tools. Use `go run ./tools/gate ci --skip-audit` to verify tier registration,
static checks and coverage together when the audit is unavailable.
