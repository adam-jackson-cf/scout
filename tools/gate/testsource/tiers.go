package testsource

import "fmt"

type Tiers struct {
	Boundary string
	Deferred string
	Later    []string
}

func ScoutTiers() Tiers {
	return Tiers{Boundary: "boundary", Deferred: "deferred", Later: []string{"live", "exploratory", "mutation", "load"}}
}

func TierFix(t Tiers) string {
	fix := fmt.Sprintf("use no build constraint (T1), //go:build %s (T2), //go:build %s or //go:build %s && %s", t.Boundary, t.Deferred, t.Boundary, t.Deferred)
	for _, tag := range t.Later {
		fix += ", //go:build " + tag
	}
	if len(t.Later) > 0 {
		fix += " (T3)"
	}
	return fix
}

func ValidTier(expr string, t Tiers) bool {
	switch expr {
	case "", t.Boundary, t.Deferred, t.Boundary + " && " + t.Deferred, t.Deferred + " && " + t.Boundary:
		return true
	}
	return LaterTag(expr, t)
}

func LaterTag(expr string, t Tiers) bool {
	for _, tag := range t.Later {
		if expr == tag {
			return true
		}
	}
	return false
}
