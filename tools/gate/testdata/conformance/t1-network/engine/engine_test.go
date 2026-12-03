package engine

import (
	"net"
	"os"
	"runtime"
	"testing"
)

func TestTotalStaysLocalWhenAListenerOpens(t *testing.T) {
	if runtime.GOOS == "linux" {
		namespace, err := os.Readlink("/proc/self/ns/net")
		host := os.Getenv("SCOUT_CONFORMANCE_HOST_NETNS")
		if err != nil || host == "" || namespace == host {
			t.Fatalf("want a network namespace distinct from the parent, got %q with %v", namespace, err)
		}
	} else if l, err := net.Listen("tcp", "127.0.0.1:0"); err == nil {
		_ = l.Close()
	}
	if Total([]int{1}) != 1 {
		t.Fatal("Total")
	}
}
