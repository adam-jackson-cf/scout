//go:build boundary

package measures

import (
	"context"
	"testing"
	"time"
)

func boundedTestContext(t testing.TB) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}
