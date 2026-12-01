package check

import "testing"

func TestShellScriptRecognisesShellExtensionsAndShebangs(t *testing.T) {
	cases := []struct {
		name string
		data string
		want bool
	}{
		{"scripts/run.sh", "", true},
		{"scripts/run.bash", "", true},
		{".githooks/pre-commit", "#!/usr/bin/env bash\nset -e\n", true},
		{"bin/tool", "#!/bin/sh\n", true},
		{"bin/tool", "#!/usr/bin/env python3\n", false},
		{"bin/tool", "plain text\n", false},
		{"notes.txt", "#!/bin/sh\n", false},
	}
	for _, tc := range cases {
		if got := ShellScript(tc.name, []byte(tc.data)); got != tc.want {
			t.Errorf("ShellScript(%q, %q) = %v, want %v", tc.name, tc.data, got, tc.want)
		}
	}
}
