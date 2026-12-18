package skills

// moveMark is the c0115 freeze path checked by busy.
const moveMark = ".claude/skills/testing/SKILL.md"

func init() {
	RenamedSkills = map[string]string{
		"make-issue":   "z-ticket",
		"ticket-prep":  "z-design",
		"ready-raft":   "z-ready",
		"launch-raft":  "z-run",
		"execute-raft": "zz-execute",
		"stop-raft":    "z-stop",
		"review":       "zz-review",
		"tracker":      "zz-rules",
		"metrics":      "zz-stats",
		"testing":      "zz-test",
		"architecture": "zz-arch",
	}
}

// MoveMark returns the c0115 freeze path checked by busy.
func MoveMark() string {
	return moveMark
}
