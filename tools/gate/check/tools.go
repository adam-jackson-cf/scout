package check

import (
	"fmt"
	"os"
	"path/filepath"
)

func ToolsDir(root string) string {
	if d := os.Getenv("SCOUT_TOOLS_DIR"); d != "" {
		return d
	}
	return filepath.Join(root, ".tools")
}

func ToolPath(root, name string) (string, error) {
	p := filepath.Join(ToolsDir(root), "bin", name)
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("%s is not installed at %s; run scripts/bootstrap-tools.sh and source .tools/activate", name, p)
	}
	return p, nil
}
