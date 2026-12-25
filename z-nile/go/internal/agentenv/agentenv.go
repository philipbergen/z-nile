// Package agentenv lists the environment variables that identify an agent or dispatched session.
package agentenv

// Owners maps each AI agent CLI marker environment variable to its worker CLI name.
var Owners = [][2]string{
	{"CLAUDECODE", "claude"},
	{"AI_AGENT", "claude"},
	{"CLAUDE_CODE_SESSION_ID", "claude"},
	{"CURSOR_AGENT", "agent"},
	{"GROK_SESSION_ID", "grok"},
	{"KIMI_SESSION_ID", "kimi"},
	{"KIMI_CODE_SESSION_ID", "kimi"},
	{"ANTIGRAVITY_AGENT", "agy"},
	{"ANTIGRAVITY_CONVERSATION_ID", "agy"},
}

// Markers are the environment variables exported by AI agent CLIs, in Owners order.
var Markers = []string{
	"CLAUDECODE",
	"AI_AGENT",
	"CLAUDE_CODE_SESSION_ID",
	"CURSOR_AGENT",
	"GROK_SESSION_ID",
	"KIMI_SESSION_ID",
	"KIMI_CODE_SESSION_ID",
	"ANTIGRAVITY_AGENT",
	"ANTIGRAVITY_CONVERSATION_ID",
}

// Own are the environment variables exported by z-nile itself for dispatched runs and approval walkthroughs.
var Own = []string{
	"ZN_DISPATCH",
	"ZN_APPROVE_SESSION",
}

// All returns a fresh slice containing Markers followed by Own.
func All() []string {
	out := make([]string, 0, len(Markers)+len(Own))
	out = append(out, Markers...)
	out = append(out, Own...)
	return out
}

// FirstSet returns the first variable in names whose lookup value is non-empty, or "" when none are set.
func FirstSet(lookup func(string) string, names []string) string {
	for _, name := range names {
		if lookup(name) != "" {
			return name
		}
	}
	return ""
}
