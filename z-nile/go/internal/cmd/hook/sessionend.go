package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	cmdreap "znile/internal/cmd/reap"
)

// SessionEndInput holds the parsed Claude Code SessionEnd or Antigravity Stop hook payload.
type SessionEndInput struct {
	IsAgy  bool
	Skip   bool
	ConvID string
}

// ParseSessionEnd decodes a Claude Code SessionEnd or Antigravity Stop JSON payload, failing safe to Claude reap on invalid input.
func ParseSessionEnd(raw []byte) SessionEndInput {
	if len(bytes.TrimSpace(raw)) == 0 {
		return SessionEndInput{}
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil || payload == nil {
		return SessionEndInput{}
	}
	_, hasToolCallMap := payload["toolCall"].(map[string]any)
	eventVal, hasEvent := payload["hookEventName"]
	isAgy := hasToolCallMap || (hasEvent && eventVal != nil)

	reason, _ := payload["reason"].(string)
	term, _ := payload["terminationReason"].(string)

	idleFalse := false
	if isAgy {
		if val, exists := payload["fullyIdle"]; exists && val != nil {
			switch v := val.(type) {
			case bool:
				idleFalse = !v
			case float64:
				idleFalse = v == 0
			case string:
				idleFalse = v == "" || v == "0"
			}
		}
	}

	skip := reason == "resume" || term == "resume" || idleFalse
	conv, _ := payload["conversationId"].(string)
	if !safeConvIDRe.MatchString(conv) || strings.Contains(conv, "..") {
		conv = ""
	}
	return SessionEndInput{
		IsAgy:  isAgy,
		Skip:   skip,
		ConvID: stripCRLF(conv),
	}
}

// BuildReapArgs builds the in-process `reap` arguments for a parsed SessionEndInput and log file path.
func BuildReapArgs(in SessionEndInput, logFile string) []string {
	if in.IsAgy {
		if in.ConvID != "" {
			return []string{"--session-end", "--conversation", in.ConvID, "--min-age", "60", "--log", logFile}
		}
		return []string{"--min-age", "60", "--log", logFile}
	}
	return []string{"--session-end", "--min-age", "60", "--log", logFile}
}

type reapRunnerFunc func(ctx context.Context, args []string, repoDir string, environ []string) int

func runSessionEnd(ctx context.Context, env guardutil.Env, _ []string) int {
	return runSessionEndWith(ctx, env, func(ctx context.Context, args []string, repoDir string, environ []string) int {
		return cmdreap.Run(ctx, args, cmdreap.Runner{
			Dir:    repoDir,
			Env:    environ,
			Stdout: io.Discard,
			Stderr: io.Discard,
			UID:    os.Getuid(),
		})
	})
}

func runSessionEndWith(ctx context.Context, env guardutil.Env, reapFn reapRunnerFunc) int {
	raw, _ := readHookStdin(env.Stdin)
	in := ParseSessionEnd(raw)
	if in.Skip {
		if in.IsAgy {
			writeString(env.Stdout, `{"decision":"allow"}`+"\n")
		}
		return 0
	}

	stateRoot := stateRootOf(env.Environ)
	logDir := filepath.Join(stateRoot, "z-nile")
	if stateRoot != "" {
		_ = os.MkdirAll(logDir, 0o755)
	}
	logFile := filepath.Join(logDir, "reaped.log")

	repoDir := cli.EnvLookup(env.Environ, "ZN_CHECKOUT")
	if repoDir == "" {
		repoDir = cli.EnvLookup(env.Environ, "ZN_LAUNCHER_TOP")
	}
	if repoDir == "" {
		repoDir = env.RelCwd
	}
	if repoDir == "" {
		if wd, err := os.Getwd(); err == nil {
			repoDir = wd
		}
	}

	_ = reapFn(ctx, BuildReapArgs(in, logFile), repoDir, env.Environ)
	if in.IsAgy {
		writeString(env.Stdout, `{"decision":"allow"}`+"\n")
	}
	return 0
}
