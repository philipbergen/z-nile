// Package hook implements the native Go agent hook subcommands (`zn hook <pre-bash|post-edit|post-steps|session-end>`).
package hook

import (
	"context"
	"io"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardbash"
	"znile/internal/cmd/guardutil"
)

const (
	maxHookInput = 64 << 20
	hookUsage    = "usage: zn hook <pre-bash|post-edit|post-steps|session-end>\n"
)

// Run dispatches `zn hook <pre-bash|post-edit|post-steps|session-end>` with the caller's environment and cwd intact.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	if len(args) == 0 {
		writeString(env.Stderr, hookUsage)
		return 2
	}
	switch args[0] {
	case "-h", "--help":
		writeString(env.Stdout, hookUsage)
		return 0
	case "pre-bash":
		return guardbash.Run(ctx, ensureCheckoutEnv(env), args[1:])
	case "post-edit":
		return runPostEdit(ctx, env, args[1:])
	case "post-steps":
		return runPostSteps(ctx, env, args[1:])
	case "session-end":
		return runSessionEnd(ctx, env, args[1:])
	default:
		writeString(env.Stderr, hookUsage)
		return 2
	}
}

func ensureCheckoutEnv(env guardutil.Env) guardutil.Env {
	if cli.EnvLookup(env.Environ, "ZN_CHECKOUT") != "" {
		return env
	}
	top := cli.EnvLookup(env.Environ, "ZN_LAUNCHER_TOP")
	if top == "" {
		return env
	}
	next := make([]string, 0, len(env.Environ)+1)
	next = append(next, env.Environ...)
	next = append(next, "ZN_CHECKOUT="+top)
	env.Environ = next
	return env
}

func readHookStdin(r io.Reader) ([]byte, bool) {
	if r == nil {
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(r, maxHookInput))
	if err != nil {
		return nil, false
	}
	return raw, true
}

func writeString(w io.Writer, s string) {
	if w != nil && s != "" {
		_, _ = io.WriteString(w, s)
	}
}

func stripCRLF(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(s)
}

func stateRootOf(environ []string) string {
	if v := cli.EnvLookup(environ, "XDG_STATE_HOME"); v != "" {
		return v
	}
	if home := cli.EnvLookup(environ, "HOME"); home != "" {
		return home + "/.local/state"
	}
	return ""
}
