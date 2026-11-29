package selfcheck

import (
	"testing"

	"scout/tools/gate/check"
)

func TestEachSelfCheckRunsOnlyInItsMode(t *testing.T) {
	modes := map[string]check.Mode{"self.validator": check.Proofs, "self.hook": check.CI}
	for _, c := range Checks() {
		want := modes[c.Name]
		for _, m := range []check.Mode{check.Commit, check.CI, check.RunTier, check.Proofs} {
			if c.Runs(m) != (m == want) {
				t.Errorf("%s runs in %s: %v", c.Name, m, c.Runs(m))
			}
		}
	}
}
