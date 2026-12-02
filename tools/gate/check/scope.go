package check

import "strings"

func RoutineExcluded(file string) bool {
	for _, dir := range []string{"evaluation/", "third_party/", ".tools/", "tools/gate/testdata/"} {
		if strings.HasPrefix(file, dir) {
			return true
		}
	}
	return false
}
