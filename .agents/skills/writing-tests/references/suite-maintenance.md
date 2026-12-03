# Suite maintenance

- Untagged tests are T1. `boundary` is T2. `deferred` is T1 deferred, and `boundary && deferred` is T2 deferred.
- Commit runs T1 and the affected T2 packages. CI runs T1, deferred T1 and all T2. The nightly workflow runs deferred T2 and any supported later tiers with tests.
- Check tag changes with `go run ./tools/gate ci --only test.tiers`. Check T1 and T2 coverage together with `go run ./tools/gate ci --only test.coverage`. `.testcoverage.yml` sets the total gate and the association package floor.
- Measure performance with uncached `-count=1` test executions. Record wall time separately from any slow individual test. The commit T1 Go invocation has a 120-second budget and the CI gate has 300 seconds.
- Keep build-tag decisions tied to a test's dependencies. For large fixtures, use the smallest input that preserves the behavior under test.
