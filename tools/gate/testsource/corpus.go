package testsource

import (
	"bytes"
	"errors"
	"fmt"
	"go/build/constraint"
	"os"
	"path/filepath"
	"strings"
)

func modulePath(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("owned module: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "module" {
			return f[1], nil
		}
	}
	return "", errors.New("go.mod declares no module path")
}

func buildConstraint(src []byte) string {
	for _, line := range bytes.Split(src, []byte("\n")) {
		s := strings.TrimSpace(string(line))
		if constraint.IsGoBuild(s) {
			if e, err := constraint.Parse(s); err == nil {
				return e.String()
			}
			return s
		}
		if strings.HasPrefix(s, "package ") {
			return ""
		}
	}
	return ""
}
