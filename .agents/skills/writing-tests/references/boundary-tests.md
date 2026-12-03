# Boundary tests

- Put a process or transport test in a file tagged `//go:build boundary`. Keep the parsing or decision cases in untagged files when they can run in process.
- Create Git repositories, databases and output paths under `t.TempDir()`. Use the package's existing Git helpers to isolate repository environment and configure fixture commits.
- Use `exec.CommandContext` with a bounded context for real subprocesses. Use a local ephemeral endpoint for transport and close it through `t.Cleanup`.
- Assert exit status, persisted state or the boundary response. A required prerequisite missing from the test environment is a test failure.
- Run `go run ./tools/gate run --tier t2` to check selection with the boundary build tag.
