//go:build boundary

package selfcheck

import (
	"strings"
	"testing"
	"time"

	"scout/tools/gate/check"
)

func TestFailingCommandBecomesAFinding(t *testing.T) {
	r := &check.Run{Root: t.TempDir()}
	fail := job{rule: "GATE.self-check", fix: "fix it", argv: []string{"sh", "-c", "exit 3"}}
	got, err := command(r, fail)
	if err == nil {
		t.Fatalf("a timed-out command must be an error, got %v", got)
	}
	fail.limit = 10 * time.Second
	got, err = command(r, fail)
	if err != nil || len(got) != 1 || got[0].Rule != "GATE.self-check" || !strings.Contains(got[0].Problem, "exit status 3") {
		t.Fatalf("got %v, %v", got, err)
	}
	pass := job{rule: "GATE.self-check", limit: 10 * time.Second, fix: "fix it", argv: []string{"sh", "-c", "exit 0"}}
	if got, err := command(r, pass); err != nil || len(got) != 0 {
		t.Fatalf("passing command: %v, %v", got, err)
	}
}
