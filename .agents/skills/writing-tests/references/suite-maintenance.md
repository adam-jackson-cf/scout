# Suite maintenance

- Untagged tests are T1. `boundary` is T2. `deferred` is T1 deferred, and `boundary && deferred` is T2 deferred.
- Commit runs T1 and the affected T2 packages. CI runs T1, deferred T1 and all T2. The nightly workflow runs deferred T2 and any supported later tiers with tests.
- Check tag changes with `go run ./tools/gate ci --only test.tiers`. Check full T1 and T2 coverage with `go run ./tools/gate ci --only test.coverage`. CI enforces the 68% total floor in `.testcoverage.yml`. Commit enforces a 60% total floor for T1 and affected T2 coverage. Both use the 85% association package floor when judging that package.
- Measure performance with uncached `-count=1` test executions. Record wall time separately from any slow individual test. The commit T1 Go invocation has a 120-second budget and the CI gate has 300 seconds.
- Keep build-tag decisions tied to a test's dependencies. For large fixtures, use the smallest input that preserves the behavior under test.
