---
name: code-structure
description: Navigate Scout's Go packages, place changes in the correct layer, and verify import boundaries with the repository gate.
---

# Scout code structure

| Location                                                          | Owns                                                            |
| ----------------------------------------------------------------- | --------------------------------------------------------------- |
| `cmd/scout`                                                       | CLI dispatch, flags, output and exit codes                      |
| `internal/engine`                                                 | Assessment orchestration and scanner lane selection             |
| `internal/association`, `internal/shadow`, `internal/web`         | Merge association, shadow readiness and the read-only web UI    |
| `internal/state`, `internal/issues`, `internal/artifacts`         | Persistence, issue correlation and sanitized evidence           |
| `internal/analyzers`, `internal/clawpatch`, `internal/contextual` | Scanner and model integrations                                  |
| `internal/areas`, `internal/decisions`, `internal/measures`       | Ownership, ranking decisions and measured signals               |
| `internal/domain`, `internal/policy`, `internal/redact`           | Shared contracts, policy parsing and redaction                  |
| `tools/gate`                                                      | Gate dispatch, static checks, tier selection and coverage       |
| `scripts`                                                         | Tool bootstrap, sandbox setup, builds and the audit entry point |

Open `.golangci.yml` before changing a dependency. `depguard` keeps command packages
as entry points, keeps gate code out of Scout product code, and prevents the
foundation packages listed in the config from importing other Scout packages.
Shared internal packages cannot import association, engine, shadow or web. Pass
data or a narrow interface down from callers when a service needs upper-layer input.

Use the pinned tools from `.tools/activate`. Run `go run ./tools/gate ci --only golangci`
to check imports and Go static checks, `go run ./tools/gate commit` against the staged
worktree, or `go run ./tools/gate ci` for the full CI gate. Use `--skip-audit` or
`CI_GATE_OFFLINE=1` for CI verification with no OSV access. `go run ./tools/gate list`
shows the available check names.
