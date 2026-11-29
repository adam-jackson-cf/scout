package structure

import "scout/tools/gate/check"

func Checks() []check.Check {
	return []check.Check{
		{Name: "structure", Rules: []string{ruleDirection, rulePlacement, ruleSingleOwner, ruleSibling}, Run: runDirection},
		{Name: "rename", Rules: []string{ruleRename}, Run: runRename},
	}
}
