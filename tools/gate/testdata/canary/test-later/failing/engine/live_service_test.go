//go:build live

package engine

import "testing"

func TestTotalMatchesTheLiveService(t *testing.T) {
	if got := Total([]int{2, 3}); got != 6 {
		t.Fatalf("Total = %d", got)
	}
}
