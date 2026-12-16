package modelstep

func FinalAnswer(raw string) string { panic(0) }

func ToolInputs(raw string) []string { panic(0) }

var ProjectHookFiles = []string{".claude/settings.json", ".claude/settings.local.json", ".agents/hooks.json", ".cursor/hooks.json"}

var ToolInputRuntimes = []string{"claude-cli", "cursor-cli", "agy"}
