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
	mount, readOnly := effectiveMount(string(mounts), home)
	if !readOnly {
		t.Fatalf("real home %q is not on a read-only mount (effective mount %q)", home, mount)
	}
}

func effectiveMount(mountInfo, home string) (string, bool) {
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	var mount string
	var readOnly bool
	for _, line := range strings.Split(mountInfo, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		dir := unescape.Replace(fields[4])
		if len(dir) >= len(mount) && (dir == home || strings.HasPrefix(home, strings.TrimSuffix(dir, "/")+"/")) {
			mount = dir
			options, _, _ := strings.Cut(fields[5], ",")
			readOnly = options == "ro"
		}
	}
	return mount, readOnly
}

func TestEffectiveMountForHome(t *testing.T) {
	const mounts = `1 0 0:1 / / ro - rootfs rootfs rw
2 1 0:2 / /tmp rw - tmpfs tmpfs rw
3 1 0:3 / /home/test\040user/tmp rw - tmpfs tmpfs rw
4 1 0:4 / /home/test rw - tmpfs tmpfs rw
5 4 0:4 / /home/test/readonly ro - tmpfs tmpfs rw`
	for _, tc := range []struct {
		home  string
		mount string
		ro    bool
	}{
		{"/home/test user", "/", true},
		{"/home/test", "/home/test", false},
		{"/home/test/readonly", "/home/test/readonly", true},
		{"/home/test user/tmp/fixture", "/home/test user/tmp", false},
	} {
		if mount, ro := effectiveMount(mounts, tc.home); mount != tc.mount || ro != tc.ro {
			t.Errorf("effective mount for %q = %q, read-only %t, want %q, read-only %t", tc.home, mount, ro, tc.mount, tc.ro)
		}
	}
}
