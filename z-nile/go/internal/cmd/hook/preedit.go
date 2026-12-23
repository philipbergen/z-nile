package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"strings"

	"znile/internal/boundcmd"
	"znile/internal/cmd/guardutil"
)

// PreEditInput holds the parsed fields of a Claude Code or Antigravity PreToolUse edit/write payload.
type PreEditInput struct {
	Harness boundcmd.Harness
	File    string
	Cwd     string
}

// ParsePreEdit decodes a Claude Code or Antigravity PreToolUse edit/write JSON payload.
func ParsePreEdit(raw []byte) (PreEditInput, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return PreEditInput{}, false
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil || payload == nil {
		return PreEditInput{}, false
	}
	toolCall, hasToolCallMap := payload["toolCall"].(map[string]any)
	eventVal, hasEvent := payload["hookEventName"]
	isAgy := hasToolCallMap || (hasEvent && eventVal != nil)

	out := PreEditInput{Harness: boundcmd.HarnessClaude}
	if isAgy {
		out.Harness = boundcmd.HarnessAgy
		var args map[string]any
		if hasToolCallMap {
			args, _ = toolCall["args"].(map[string]any)
			for _, k := range agyFileKeys {
				if v, ok := args[k].(string); ok && v != "" {
					out.File = stripCRLF(v)
					break
				}
			}
		}
		for _, cwd := range []any{args["Cwd"], args["cwd"], payload["cwd"]} {
			if s, ok := cwd.(string); ok && s != "" {
				out.Cwd = stripCRLF(s)
				break
			}
		}
		return out, true
	}

	if cwd, ok := payload["cwd"].(string); ok && cwd != "" {
		out.Cwd = stripCRLF(cwd)
	}
	if inp, ok := payload["tool_input"].(map[string]any); ok {
		for _, k := range []string{"file_path", "notebook_path"} {
			if v, ok := inp[k].(string); ok && v != "" {
				out.File = stripCRLF(v)
				break
			}
		}
	}
	if out.File == "" {
		if v, ok := payload["file_path"].(string); ok && v != "" {
			out.File = stripCRLF(v)
		}
	}
	return out, true
}

func runPreEdit(ctx context.Context, env guardutil.Env, _ []string, d Deps) int {
	raw, ok := readHookStdin(env.Stdin)
	if !ok || len(raw) == 0 {
		return 0
	}
	in, ok := ParsePreEdit(raw)
	if !ok || in.File == "" {
		return 0
	}
	startDir := in.Cwd
	if startDir == "" {
		startDir = env.RelCwd
	}
	if startDir == "" {
		if wd, err := os.Getwd(); err == nil {
			startDir = wd
		}
	}
	var gitFn func(dir string, env []string, args ...string) (string, error)
	if d.Git != nil {
		gitFn = func(dir string, callEnv []string, args ...string) (string, error) {
			return d.Git(ctx, dir, callEnv, args...)
		}
	}
	fence := guardutil.ResolveSessionFence(env.Environ, startDir, gitFn)
	if !fence.Fenced || fence.MainRoot == "" {
		return 0
	}
	target := in.File
	if !filepath.IsAbs(target) && startDir != "" {
		target = strings.TrimRight(startDir, "/") + "/" + target
	}
	resolved, err := guardutil.ResolveExistingPrefixStrict(target)
	if err != nil {
		code, out, errText := boundcmd.FormatHookResponse(in.Harness, boundcmd.Verdict{
			OK:   false,
			Rule: "main-checkout",
			Say:  "could not safely resolve write target " + target + ": " + err.Error(),
		})
		writeString(env.Stdout, out)
		writeString(env.Stderr, errText)
		return code
	}
	if allowed, reason := boundcmd.MainWriteRefusal(resolved, fence.MainRoot, fence.Worktree, fence.StageDir); !allowed {
		code, out, errText := boundcmd.FormatHookResponse(in.Harness, boundcmd.Verdict{
			OK:   false,
			Rule: "main-checkout",
			Say:  reason,
		})
		writeString(env.Stdout, out)
		writeString(env.Stderr, errText)
		return code
	}
	return 0
}
