package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTotalRecordsItsResult(t *testing.T) {
	if runtime.GOOS == "linux" {
		assertReadOnlyHome(t)
	} else {
		probe := filepath.Join("/Users", os.Getenv("USER"), ".scout-gate-canary-user-data")
		_ = os.WriteFile(probe, []byte("6"), 0o600)
		_ = os.Remove(probe)
	}
	if Total([]int{1, 2, 3}) != 6 {
		t.Fatal("Total")
	}
}

func assertReadOnlyHome(t *testing.T) {
	t.Helper()
	home := os.Getenv("SCOUT_CONFORMANCE_REAL_HOME")
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if home == "" || err != nil {
		t.Fatalf("cannot inspect the real home mount: %v", err)
	}
	for _, line := range strings.Split(string(mounts), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 6 && fields[4] == home && strings.HasPrefix(fields[5], "ro,") {
			return
		}
	}
	t.Fatalf("real home %q is missing its read-only bind mount", home)
}
