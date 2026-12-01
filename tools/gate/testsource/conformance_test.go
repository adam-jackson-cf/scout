package testsource

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"scout/tools/gate/check"
	"scout/tools/gate/proof"
)

const conformanceSettings = `schema = 1

[layout]
exclude = []
support_dir = "support"
fixtures_dir = "testdata"

[structure]
adapter_interfaces = ["canary/gateway.Gateway"]

[layout.test_tiers]
boundary_tag = "boundary"
deferred_tag = "deferred"
package_timeout = "60s"
`

const approvedSkip = `
[[exception]]
rule = "TEST.no-evasion"
path = "engine/engine_test.go"
reason = "conformance case approved-static-skip"
approved_by = "conformance fixture"
expires = "2999-12-31"
`

const approvedSkipTest = `
[[exception]]
rule = "TEST.no-evasion"
path = "engine/engine_test.go::TestTotalMatchesTheVendorReference"
reason = "conformance case approved-static-skip, approved for one test"
approved_by = "conformance fixture"
expires = "2999-12-31"
`

const approvedSkipOtherTest = `
[[exception]]
rule = "TEST.no-evasion"
path = "engine/engine_test.go::TestSomeOtherTest"
reason = "approves a different test than the one that skips"
approved_by = "conformance fixture"
expires = "2999-12-31"
`

func TestStaticSkipFollowsAnExceptionThatNamesTheTest(t *testing.T) {
	for _, tc := range []struct {
		extra   string
		finding bool
	}{{approvedSkipTest, false}, {approvedSkipOtherTest, true}} {
		findings, err := runEvasion(conformanceRun(t, "approved-static-skip", tc.extra))
		if err != nil {
			t.Fatal(err)
		}
		if got := len(findings) > 0; got != tc.finding {
			t.Fatalf("finding = %v, want %v: %v", got, tc.finding, findings)
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func conformanceRun(t *testing.T, fixture, extra string) *check.Run {
	t.Helper()
	path := filepath.Join(t.TempDir(), "proofs.toml")
	if err := os.WriteFile(path, []byte(conformanceSettings+extra), 0o600); err != nil {
		t.Fatal(err)
	}
	pf, err := proof.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return &check.Run{Root: repoRoot(t), Mode: check.CI, Paths: []string{filepath.Join("tools", "gate", "testdata", "conformance", fixture)}, Explicit: true, Proofs: pf, TempDir: t.TempDir()}
}

type conformanceCase struct {
	id      string
	run     func(*check.Run) ([]check.Finding, error)
	rule    string
	finding bool
	extra   string
}

var sourceCases = []conformanceCase{
	{"self-mocking-dotted-target", runSelfMocking, "TEST.no-self-mocking", true, ""},
	{"self-mocking-imported-object", runSelfMocking, "TEST.no-self-mocking", true, ""},
	{"self-mocking-assignment", runSelfMocking, "TEST.no-self-mocking", true, ""},
	{"self-mocking-spec", runSelfMocking, "TEST.no-self-mocking", true, ""},
	{"self-mocking-adapter-patch", runSelfMocking, "TEST.no-self-mocking", true, ""},
	{"boundary-fake-allowed", runSelfMocking, "TEST.no-self-mocking", false, ""},
	{"unapproved-static-skip", runEvasion, "TEST.no-evasion", true, ""},
	{"approved-static-skip", runEvasion, "TEST.no-evasion", false, approvedSkip},
	{"production-test-flag", runTestHooks, "TEST.no-test-hooks", true, ""},
	{"production-test-hook-parameter", runTestHooks, "TEST.no-test-hooks", true, ""},
	{"production-clean", runTestHooks, "TEST.no-test-hooks", false, ""},
	{"behaviour-name-present", runGrowth, "TEST.growth.justified", false, ""},
	{"behaviour-name-missing", runGrowth, "TEST.growth.justified", true, ""},
	{"behaviour-name-placeholder", runGrowth, "TEST.growth.justified", true, ""},
}

var runReportCases = []string{"t1-network", "t1-process", "t1-teardown-process", "t1-swallowed-violation", "t1-clean", "user-data-write", "user-data-temporary-home", "runtime-skip-recorded", "empty-collection", "tier-selection"}

var collectionCases = []string{"deferral-approved-by-file", "deferral-approved-by-test-id", "deferral-unapproved"}

var notExpressibleCases = map[string]string{
	"retry-marker":              "Go testing has no rerun-until-green marker",
	"expected-failure-marker":   "Go testing has no expected-failure marker",
	"expected-failure-recorded": "go test -json has no xfail outcome",
}

var blockedCases = map[string]string{
	"property-without-seed": "TEST.property-seed is not applicable: proofs.toml [[not_applicable]] records no property or fuzz tests (approved by the owner, 2026-11-27)",
	"property-with-seed":    "TEST.property-seed is not applicable: proofs.toml [[not_applicable]] records no property or fuzz tests (approved by the owner, 2026-11-27)",
}

var allConformanceCases = []string{
	"self-mocking-dotted-target", "self-mocking-imported-object", "self-mocking-assignment", "self-mocking-spec",
	"boundary-fake-allowed", "unapproved-static-skip", "approved-static-skip", "retry-marker", "expected-failure-marker",
	"property-without-seed", "property-with-seed", "production-test-flag", "production-test-hook-parameter",
	"production-clean", "t1-network", "t1-process", "t1-teardown-process", "t1-swallowed-violation", "t1-clean",
	"user-data-write", "user-data-temporary-home", "runtime-skip-recorded", "expected-failure-recorded",
	"behaviour-name-present", "behaviour-name-missing", "behaviour-name-placeholder", "empty-collection", "tier-selection",
	"self-mocking-adapter-patch", "deferral-approved-by-file", "deferral-approved-by-test-id", "deferral-unapproved",
}

func TestSourceConformanceCasesProduceTheirVerdicts(t *testing.T) {
	for _, tc := range sourceCases {
		t.Run(tc.id, func(t *testing.T) {
			findings, err := tc.run(conformanceRun(t, tc.id, tc.extra))
			if err != nil {
				t.Fatal(err)
			}
			got := false
			for _, f := range findings {
				got = got || f.Rule == tc.rule
			}
			if got != tc.finding {
				t.Fatalf("%s: finding = %v, want %v: %v", tc.id, got, tc.finding, findings)
			}
		})
	}
}

func TestSelfMockingFindingsNameTheTestAndAProductionInputFix(t *testing.T) {
	for fixture, test := range map[string]string{"self-mocking-adapter-patch": "TestChargePostsToTheGateway", "self-mocking-spec": "TestWarmReportsAMissingKey"} {
		findings, err := runSelfMocking(conformanceRun(t, fixture, ""))
		if err != nil {
			t.Fatal(err)
		}
		if len(findings) == 0 {
			t.Fatalf("%s: no finding", fixture)
		}
		for _, f := range findings {
			if !strings.Contains(f.Problem, test) || !strings.Contains(f.Fix, "in through a production input; never reassign owned or adapter state") {
				t.Fatalf("%s: finding %v does not name %s and a production-input fix", fixture, f, test)
			}
		}
	}
}

func TestSelfMockingFindsARebindInAPackageLevelInitializer(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod":             "module canary\n\ngo 1.26.0\n",
		"gateway/gateway.go": "package gateway\n\nvar post = func() int { return 1 }\n\nfunc Charge() int { return post() }\n",
		"gateway/gateway_test.go": "package gateway\n\nimport \"testing\"\n\nvar _ = func() int { post = func() int { return 2 }; return 0 }()\n\n" +
			"func TestChargeUsesThePost(t *testing.T) {\n\tif Charge() != 2 {\n\t\tt.Fatal(\"charge\")\n\t}\n}\n",
	}
	for name, src := range files {
		path := filepath.Join(root, "fixture", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := conformanceRun(t, "self-mocking-adapter-patch", "")
	r.Root, r.Paths = root, []string{"fixture"}
	findings, err := runSelfMocking(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || !strings.Contains(findings[0].Problem, "a package-level initializer rebinds owned canary/gateway.post") {
		t.Fatalf("findings = %v", findings)
	}
}

func TestEveryConformanceCaseIsCoveredNotExpressibleOrNamedAsABlocker(t *testing.T) {
	covered := map[string]bool{}
	for _, tc := range sourceCases {
		covered[tc.id] = true
	}
	for _, id := range append(append([]string{}, runReportCases...), collectionCases...) {
		covered[id] = true
	}
	var missing []string
	for _, id := range allConformanceCases {
		if !covered[id] && notExpressibleCases[id] == "" && blockedCases[id] == "" {
			missing = append(missing, id)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("conformance cases with no fixture, no not-expressible reason and no named blocker: %s", strings.Join(missing, ", "))
	}
}
