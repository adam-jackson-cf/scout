package guardrails

import "testing"

func TestIsTestPathAndSupportsClassification(t *testing.T) {
	cases := []struct {
		path    string
		support bool
		isTest  bool
	}{
		{"internal/history/cochange.go", true, false},
		{"internal/history/cochange_test.go", true, true},
		{"src/pkg/auth.py", true, false},
		{"tests/test_auth.py", true, true},
		{"src/pkg/auth_test.py", true, true},
		{"tests/conftest.py", true, true},
		{"src/ui/Button.tsx", true, false},
		{"src/ui/Button.test.tsx", true, true},
		{"src/ui/Button.spec.js", true, true},
		{"src/ui/__tests__/Button.tsx", true, true},
		{"src/lib.rs", false, false},
		{"web/index.html", false, false},
	}
	for _, tc := range cases {
		if got := SupportsTestClassification(tc.path); got != tc.support {
			t.Errorf("SupportsTestClassification(%q) = %v, want %v", tc.path, got, tc.support)
		}
		if got := IsTestPath(tc.path); got != tc.isTest {
			t.Errorf("IsTestPath(%q) = %v, want %v", tc.path, got, tc.isTest)
		}
	}
}

func TestIsPairedTestAcrossLanguages(t *testing.T) {
	cases := []struct {
		prod string
		test string
		want bool
	}{
		{"internal/history/cochange.go", "internal/history/cochange_test.go", true},
		{"internal/history/cochange.go", "internal/history/cochange_edge_test.go", true},
		{"internal/history/cochange.go", "internal/engine/cochange_test.go", false},
		{"internal/history/cochange.go", "internal/history/other_test.go", false},
		{"src/pkg/auth.py", "tests/test_auth.py", true},
		{"src/pkg/auth.py", "tests/unit/auth_test.py", true},
		{"src/pkg/auth.py", "tests/test_auth_integration.py", true},
		{"src/pkg/auth.py", "tests/conftest.py", false},
		{"src/pkg/auth.py", "tests/test_billing.py", false},
		{"src/ui/Button.tsx", "src/ui/Button.test.tsx", true},
		{"src/ui/Button.tsx", "src/ui/__tests__/Button.spec.ts", true},
		{"src/ui/Button.tsx", "src/ui/__tests__/Button.tsx", true},
		{"src/ui/Button.tsx", "src/ui/Button.accessibility.test.tsx", true},
		{"src/api/client.js", "tests/client.test.mjs", true},
		{"src/api/client.js", "tests/other.test.js", false},
		{"src/pkg/auth.py", "internal/auth_test.go", false},
		{"tests/test_auth.py", "tests/test_auth.py", false},
		{"src/lib.rs", "tests/lib.rs", false},
	}
	for _, tc := range cases {
		if got := IsPairedTest(tc.prod, tc.test); got != tc.want {
			t.Errorf("IsPairedTest(%q, %q) = %v, want %v", tc.prod, tc.test, got, tc.want)
		}
	}
}
