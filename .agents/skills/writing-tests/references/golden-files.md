# Golden files

- Store small, reviewable fixtures under the owning package's `testdata/`. Prefer assertions on decoded values whenever the exact output format is outside the contract.
- Fix clocks and IDs at the input. Normalize machine-specific roots and unstable ordering only where callers do not rely on them.
- On a mismatch, show the expected and actual output or a focused diff. When an existing explicit update path is available, run it for the affected test and review the fixture diff.
- Verify a second run leaves the fixture intact. Keep private data, credentials and local paths out of fixtures.
- Read the project experiment rules before updating any signed study inputs or generated evidence.
