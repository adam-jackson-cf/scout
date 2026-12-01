package check

import (
	"bytes"
	"path"
	"strings"
)

func ShellScript(name string, data []byte) bool {
	switch path.Ext(name) {
	case ".sh", ".bash":
		return true
	case "":
		return shellShebang(data)
	}
	return false
}

func shellShebang(data []byte) bool {
	first, _, _ := bytes.Cut(data, []byte("\n"))
	line := string(first)
	if !strings.HasPrefix(line, "#!") {
		return false
	}
	fields := strings.Fields(strings.TrimPrefix(line, "#!"))
	if len(fields) == 0 {
		return false
	}
	interp := path.Base(fields[0])
	if interp == "env" && len(fields) > 1 {
		interp = fields[len(fields)-1]
	}
	switch interp {
	case "sh", "bash", "dash", "ksh":
		return true
	}
	return false
}
