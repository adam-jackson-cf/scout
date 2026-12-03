# Flaky tests

Record the failing package, test, tier, event and environment. Reproduce with
`go test -count=20 -run '^TestName$' ./path/to/package`, adding `-tags boundary`
when applicable. Repeat with `-shuffle=on` if ordering or shared state is suspect.
Confirm the fix through the gate tier so the regular sandbox and temporary home apply.

- Replace sleeps with a bounded wait for the event the test needs.
- Keep global state changes out of parallel tests. Restore an unavoidable change with cleanup, or inject a local dependency.
- Make teardown wait for servers, channels or subprocesses to exit. Report the state a deadline expired in.
- Keep the failing assertion in place while fixing the cause. The gate reports unexpected runtime skips as findings.
