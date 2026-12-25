package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultClaudeAllow lists the bare read-only/bounded zn commands allowed in .claude/settings.json.
// Read-only `zn status` is matched exactly (never wildcard `Bash(zn status:*)`).
var DefaultClaudeAllow = []string{
	"Bash(zn list:*)",
	"Bash(zn find:*)",
	"Bash(zn members:*)",
	"Bash(zn check:*)",
	"Bash(zn metrics:*)",
	"Bash(zn worktree:*)",
	"Bash(zn worktree-prune:*)",
	"Bash(zn run:*)",
	"Bash(zn status)",
	"Bash(zn audit:*)",
	"Bash(zn board:*)",
	"Bash(zn version:*)",
}

// ActiveHarnesses indicates which repo-local harness configurations should be wired by zn init.
type ActiveHarnesses struct {
	Claude bool
	Agy    bool
	Cursor bool
}

// DetectHarnesses determines which harnesses are active for root using lookPath and optional .models.toml text.
func DetectHarnesses(root string, lookPath func(string) (string, error), modelsTOML string) ActiveHarnesses {
	h := ActiveHarnesses{Claude: true}
	if lookPath != nil {
		if _, err := lookPath("agy"); err == nil {
			h.Agy = true
		}
		if _, err := lookPath("agent"); err == nil {
			h.Cursor = true
		}
	}
	if root != "" {
		if st, err := os.Stat(filepath.Join(root, ".agents")); err == nil && st.IsDir() {
			h.Agy = true
		}
		if st, err := os.Stat(filepath.Join(root, ".cursor")); err == nil && st.IsDir() {
			h.Cursor = true
		}
	}
	if strings.Contains(modelsTOML, "[clis.agy") || strings.Contains(modelsTOML, `cli = "agy"`) {
		h.Agy = true
	}
	if strings.Contains(modelsTOML, "[clis.agent") || strings.Contains(modelsTOML, `cli = "agent"`) {
		h.Cursor = true
	}
	return h
}

func parseJSONObject(existing, name string) (map[string]any, error) {
	if strings.TrimSpace(existing) == "" {
		return map[string]any{}, nil
	}
	var decoded any
	if err := json.Unmarshal([]byte(existing), &decoded); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", name, err)
	}
	obj, ok := decoded.(map[string]any)
	if !ok || obj == nil {
		return nil, fmt.Errorf("%s must be a JSON object", name)
	}
	return obj, nil
}

func marshalJSON(obj map[string]any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(obj); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func stringSliceContains(list []any, want string) bool {
	for _, item := range list {
		if s, ok := item.(string); ok && s == want {
			return true
		}
	}
	return false
}

func matcherHasToken(matcher any, want string) bool {
	s, ok := matcher.(string)
	if !ok {
		return false
	}
	for _, tok := range strings.Split(s, "|") {
		if strings.TrimSpace(tok) == want {
			return true
		}
	}
	return false
}

func claudeHookWired(groups any, matcherToken, subcmd string) bool {
	arr, ok := groups.([]any)
	if !ok {
		return false
	}
	scriptToken := "scripts/hooks/" + subcmd + ".sh"
	znToken := "zn hook " + subcmd
	for _, rawGroup := range arr {
		g, ok := rawGroup.(map[string]any)
		if !ok {
			continue
		}
		if matcherToken != "" && !matcherHasToken(g["matcher"], matcherToken) {
			continue
		}
		hs, ok := g["hooks"].([]any)
		if !ok {
			continue
		}
		for _, rh := range hs {
			h, ok := rh.(map[string]any)
			if !ok {
				continue
			}
			cmd, _ := h["command"].(string)
			if strings.Contains(cmd, scriptToken) || strings.Contains(cmd, znToken) {
				return true
			}
		}
	}
	return false
}

// MergeClaudeSettings non-destructively merges bare zn permissions, Agent(fork) deny, and hooks into .claude/settings.json.
func MergeClaudeSettings(existing string, vendored bool) (merged string, changed bool, err error) {
	return MergeClaudeSettingsWithScripts(existing, vendored, nil)
}

// MergeClaudeSettingsWithScripts merges .claude/settings.json using scriptsPresent for vendored missing-hook parity.
func MergeClaudeSettingsWithScripts(existing string, vendored bool, scriptsPresent map[string]bool) (merged string, changed bool, err error) {
	obj, err := parseJSONObject(existing, ".claude/settings.json")
	if err != nil {
		return "", false, err
	}
	perms, ok := obj["permissions"].(map[string]any)
	if !ok || perms == nil {
		if _, exists := obj["permissions"]; exists {
			return "", false, fmt.Errorf(".claude/settings.json permissions must be a JSON object")
		}
		perms = map[string]any{}
		obj["permissions"] = perms
		changed = true
	}

	var allow []any
	if raw, exists := perms["allow"]; exists {
		a, ok := raw.([]any)
		if !ok {
			return "", false, fmt.Errorf(".claude/settings.json permissions.allow must be a JSON array")
		}
		allow = a
	}
	for _, entry := range DefaultClaudeAllow {
		if !stringSliceContains(allow, entry) {
			allow = append(allow, entry)
			changed = true
		}
	}
	perms["allow"] = allow

	var deny []any
	if raw, exists := perms["deny"]; exists {
		d, ok := raw.([]any)
		if !ok {
			return "", false, fmt.Errorf(".claude/settings.json permissions.deny must be a JSON array")
		}
		deny = d
	}
	if !stringSliceContains(deny, "Agent(fork)") {
		deny = append(deny, "Agent(fork)")
		changed = true
	}
	perms["deny"] = deny

	hooks, ok := obj["hooks"].(map[string]any)
	if !ok || hooks == nil {
		if _, exists := obj["hooks"]; exists {
			return "", false, fmt.Errorf(".claude/settings.json hooks must be a JSON object")
		}
		hooks = map[string]any{}
		obj["hooks"] = hooks
		changed = true
	}

	type hookSpec struct {
		event        string
		matcherToken string
		matcher      string
		subcmd       string
		timeout      int
	}
	specs := []hookSpec{
		{event: "PreToolUse", matcherToken: "Bash", matcher: "Bash|Monitor", subcmd: "pre-bash", timeout: 10},
		{event: "PreToolUse", matcherToken: "Edit", matcher: "Edit|Write|MultiEdit|NotebookEdit", subcmd: "pre-edit", timeout: 10},
		{event: "PostToolUse", matcherToken: "Edit", matcher: "Edit|Write|MultiEdit", subcmd: "post-edit", timeout: 30},
		{event: "SessionEnd", subcmd: "session-end", timeout: 20},
	}
	for _, sp := range specs {
		if claudeHookWired(hooks[sp.event], sp.matcherToken, sp.subcmd) {
			continue
		}
		cmd := "zn hook " + sp.subcmd
		scriptRel := "scripts/hooks/" + sp.subcmd + ".sh"
		if vendored && (scriptsPresent == nil || scriptsPresent[scriptRel]) {
			cmd = `"$CLAUDE_PROJECT_DIR"/` + scriptRel
		}
		group := map[string]any{
			"hooks": []any{
				map[string]any{
					"type":    "command",
					"command": cmd,
					"timeout": sp.timeout,
				},
			},
		}
		if sp.matcher != "" {
			group["matcher"] = sp.matcher
		}
		var arr []any
		if raw, exists := hooks[sp.event]; exists {
			a, ok := raw.([]any)
			if !ok {
				return "", false, fmt.Errorf(".claude/settings.json hooks.%s must be a JSON array", sp.event)
			}
			arr = a
		}
		hooks[sp.event] = append(arr, group)
		changed = true
	}

	if !changed {
		return existing, false, nil
	}
	out, err := marshalJSON(obj)
	if err != nil {
		return "", false, err
	}
	return out, true, nil
}

func agentsHookWiredNested(obj map[string]any, event, subcmd string) bool {
	scriptToken := "scripts/hooks/" + subcmd + ".sh"
	znToken := "zn hook " + subcmd
	for _, rawSpec := range obj {
		spec, ok := rawSpec.(map[string]any)
		if !ok {
			continue
		}
		arr, ok := spec[event].([]any)
		if !ok {
			continue
		}
		for _, rg := range arr {
			g, ok := rg.(map[string]any)
			if !ok {
				continue
			}
			hs, ok := g["hooks"].([]any)
			if !ok {
				continue
			}
			for _, rh := range hs {
				h, ok := rh.(map[string]any)
				if !ok {
					continue
				}
				cmd, _ := h["command"].(string)
				if strings.Contains(cmd, scriptToken) || strings.Contains(cmd, znToken) {
					return true
				}
			}
		}
	}
	return false
}

func agentsHookWiredFlat(obj map[string]any, event, subcmd string) bool {
	scriptToken := "scripts/hooks/" + subcmd + ".sh"
	znToken := "zn hook " + subcmd
	for _, rawSpec := range obj {
		spec, ok := rawSpec.(map[string]any)
		if !ok {
			continue
		}
		arr, ok := spec[event].([]any)
		if !ok {
			continue
		}
		for _, rh := range arr {
			h, ok := rh.(map[string]any)
			if !ok {
				continue
			}
			cmd, _ := h["command"].(string)
			if strings.Contains(cmd, scriptToken) || strings.Contains(cmd, znToken) {
				return true
			}
		}
	}
	return false
}

// MergeAgentsHooks non-destructively merges z-nile's five Antigravity hook groups into .agents/hooks.json.
func MergeAgentsHooks(existing string, vendored bool) (merged string, changed bool, err error) {
	return MergeAgentsHooksWithScripts(existing, vendored, nil)
}

// MergeAgentsHooksWithScripts merges .agents/hooks.json using scriptsPresent for vendored missing-hook parity.
func MergeAgentsHooksWithScripts(existing string, vendored bool, scriptsPresent map[string]bool) (merged string, changed bool, err error) {
	obj, err := parseJSONObject(existing, ".agents/hooks.json")
	if err != nil {
		return "", false, err
	}
	cmdFor := func(subcmd string) string {
		scriptRel := "scripts/hooks/" + subcmd + ".sh"
		if vendored && (scriptsPresent == nil || scriptsPresent[scriptRel]) {
			return "../" + scriptRel
		}
		return "zn hook " + subcmd
	}
	ensureGroup := func(key string) (string, map[string]any) {
		if g, ok := obj[key].(map[string]any); ok {
			return key, g
		}
		if _, exists := obj[key]; exists {
			key = "zn-" + key
			if g, ok := obj[key].(map[string]any); ok {
				return key, g
			}
		}
		g := map[string]any{}
		obj[key] = g
		return key, g
	}
	appendEvent := func(groupKey string, g map[string]any, event string, item map[string]any) error {
		var arr []any
		if raw, exists := g[event]; exists {
			a, ok := raw.([]any)
			if !ok {
				return fmt.Errorf(".agents/hooks.json %s.%s must be a JSON array", groupKey, event)
			}
			arr = a
		}
		g[event] = append(arr, item)
		changed = true
		return nil
	}

	if !agentsHookWiredNested(obj, "PreToolUse", "pre-bash") {
		gk, g := ensureGroup("guard-bash")
		if err := appendEvent(gk, g, "PreToolUse", map[string]any{
			"matcher": "run_command",
			"hooks":   []any{map[string]any{"type": "command", "command": cmdFor("pre-bash"), "timeout": 10}},
		}); err != nil {
			return "", false, err
		}
	}
	if !agentsHookWiredNested(obj, "PreToolUse", "pre-edit") {
		gk, g := ensureGroup("guard-edit")
		if err := appendEvent(gk, g, "PreToolUse", map[string]any{
			"matcher": "write_to_file|replace_file_content|multi_replace_file_content|edit_file|write_file",
			"hooks":   []any{map[string]any{"type": "command", "command": cmdFor("pre-edit"), "timeout": 10}},
		}); err != nil {
			return "", false, err
		}
	}
	if !agentsHookWiredNested(obj, "PostToolUse", "post-edit") {
		gk, g := ensureGroup("post-edit-lint")
		if err := appendEvent(gk, g, "PostToolUse", map[string]any{
			"matcher": "write_to_file|replace_file_content|multi_replace_file_content|edit_file|write_file",
			"hooks":   []any{map[string]any{"type": "command", "command": cmdFor("post-edit"), "timeout": 30}},
		}); err != nil {
			return "", false, err
		}
	}
	if !agentsHookWiredFlat(obj, "PreInvocation", "post-edit") {
		gk, g := ensureGroup("post-edit-lint")
		if err := appendEvent(gk, g, "PreInvocation", map[string]any{"type": "command", "command": cmdFor("post-edit"), "timeout": 10}); err != nil {
			return "", false, err
		}
	}
	if !agentsHookWiredNested(obj, "PostToolUse", "post-steps") {
		gk, g := ensureGroup("progress-sync")
		if err := appendEvent(gk, g, "PostToolUse", map[string]any{
			"matcher": "update_steps",
			"hooks":   []any{map[string]any{"type": "command", "command": cmdFor("post-steps"), "timeout": 5}},
		}); err != nil {
			return "", false, err
		}
	}
	if !agentsHookWiredFlat(obj, "Stop", "session-end") {
		gk, g := ensureGroup("session-reap")
		if err := appendEvent(gk, g, "Stop", map[string]any{"type": "command", "command": cmdFor("session-end"), "timeout": 20}); err != nil {
			return "", false, err
		}
	}

	if !changed {
		return existing, false, nil
	}
	out, err := marshalJSON(obj)
	if err != nil {
		return "", false, err
	}
	return out, true, nil
}

// MergeAgentsSkills non-destructively merges localDirs into .agents/skills.json's entries array.
func MergeAgentsSkills(existing string, localDirs []string) (merged string, changed bool, err error) {
	obj, err := parseJSONObject(existing, ".agents/skills.json")
	if err != nil {
		return "", false, err
	}
	var entries []any
	if raw, exists := obj["entries"]; exists {
		a, ok := raw.([]any)
		if !ok {
			return "", false, fmt.Errorf(".agents/skills.json entries must be a JSON array")
		}
		entries = a
	}
	have := make(map[string]bool, len(entries))
	for _, item := range entries {
		if m, ok := item.(map[string]any); ok {
			if p, ok := m["path"].(string); ok {
				have[p] = true
			}
		}
	}
	for _, dir := range localDirs {
		if dir == "" || have[dir] {
			continue
		}
		entries = append(entries, map[string]any{"path": dir})
		have[dir] = true
		changed = true
	}
	if !changed {
		return existing, false, nil
	}
	obj["entries"] = entries
	out, err := marshalJSON(obj)
	if err != nil {
		return "", false, err
	}
	return out, true, nil
}

func cursorHookWired(arr []any, subcmd string) bool {
	znToken := "zn hook " + subcmd
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		cmd, _ := m["command"].(string)
		if strings.Contains(cmd, znToken) {
			return true
		}
	}
	return false
}

// MergeCursorHooks non-destructively merges version 1 beforeShellExecution and stop hooks into .cursor/hooks.json.
func MergeCursorHooks(existing string) (merged string, changed bool, err error) {
	obj, err := parseJSONObject(existing, ".cursor/hooks.json")
	if err != nil {
		return "", false, err
	}
	if _, ok := obj["version"]; !ok {
		obj["version"] = 1
		changed = true
	}
	hooks, ok := obj["hooks"].(map[string]any)
	if !ok || hooks == nil {
		if _, exists := obj["hooks"]; exists {
			return "", false, fmt.Errorf(".cursor/hooks.json hooks must be a JSON object")
		}
		hooks = map[string]any{}
		obj["hooks"] = hooks
		changed = true
	}
	for _, sp := range []struct {
		event   string
		subcmd  string
		timeout int
	}{
		{event: "beforeShellExecution", subcmd: "pre-bash", timeout: 10},
		{event: "stop", subcmd: "session-end", timeout: 20},
	} {
		var arr []any
		if raw, exists := hooks[sp.event]; exists {
			a, ok := raw.([]any)
			if !ok {
				return "", false, fmt.Errorf(".cursor/hooks.json hooks.%s must be a JSON array", sp.event)
			}
			arr = a
		}
		if !cursorHookWired(arr, sp.subcmd) {
			hooks[sp.event] = append(arr, map[string]any{
				"command": "zn hook " + sp.subcmd,
				"timeout": sp.timeout,
			})
			changed = true
		}
	}
	if !changed {
		return existing, false, nil
	}
	out, err := marshalJSON(obj)
	if err != nil {
		return "", false, err
	}
	return out, true, nil
}

// MissingExcludeLines returns the lines from want not already present in existing exclude file contents.
func MissingExcludeLines(existing string, want []string) []string {
	have := make(map[string]bool)
	for _, raw := range strings.Split(existing, "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		have[line] = true
	}
	var out []string
	seen := make(map[string]bool)
	for _, w := range want {
		if w == "" || have[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}
