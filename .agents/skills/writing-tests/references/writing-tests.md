# Writing tests

- Put the test next to the package that owns the behavior and name it for the outcome a caller observes.
- Exercise Scout command dispatch through `run` when checking argument handling and exit codes. When testing a renderer, pass an `io.Writer` backed by `bytes.Buffer` to assert the payload without changing process-wide output.
- Decode JSON and assert contract fields. Use fixed inputs and explicit clocks or deadlines when time is part of the behavior.
- Use `t.TempDir()` and existing seed helpers for state. Test what the caller reads back and make setup fail immediately if it cannot establish the fixture.
- Run the relevant gate tier to verify selection and sandbox behavior. A focused `go test -run` is useful while iterating.
