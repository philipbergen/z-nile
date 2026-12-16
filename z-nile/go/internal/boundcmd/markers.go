package boundcmd

// AgentMarkers lists the environment variables by which each worker CLI marks its sessions, in the order they are looked for.
var AgentMarkers = []string{
	"CLAUDECODE",
	"AI_AGENT",
	"CLAUDE_CODE_SESSION_ID",
	"CURSOR_AGENT",
	"GROK_SESSION_ID",
	"KIMI_SESSION_ID",
	"KIMI_CODE_SESSION_ID",
	"ANTIGRAVITY_AGENT",
}

// AgentOwn lists z-nile's own session markers.
var AgentOwn = []string{"ZN_DISPATCH", "ZN_APPROVE_SESSION"}
