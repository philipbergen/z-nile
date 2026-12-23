// Package guardbash is the PreToolUse hook of the worker CLIs (c0191): it reads the tool call on stdin and refuses a
// command nothing bounds, naming the wrapper to use. Anything unreadable lets the command run: a broken seatbelt must not
// stop all work, and `./zn reap` is the backstop for what it misses.
package guardbash

import (
	"context"
	"encoding/json"
	"io"

	"znile/internal/boundcmd"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
)

// maxCall bounds one tool call's JSON; a longer one is let through like any other the hook cannot read.
const maxCall = 64 << 20

// Run judges the tool call on env.Stdin. ZN_CHECKOUT is the checkout whose `zn` the reason names.
func Run(_ context.Context, env guardutil.Env, _ []string) int {
	if env.Stdin == nil {
		return 0
	}
	raw, err := io.ReadAll(io.LimitReader(env.Stdin, maxCall))
	if err != nil {
		return 0
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil || payload == nil {
		return 0
	}
	call := boundcmd.ParseHookCall(payload)
	if !call.HasCommand {
		return 0
	}
	cwd := call.Cwd
	if cwd == "" {
		cwd = env.RelCwd
	}
	fence := guardutil.ResolveSessionFence(env.Environ, cwd, nil)
	ctx := boundcmd.Context{
		Monitor:        call.Monitor,
		Background:     call.Background,
		Cwd:            cwd,
		Dispatched:     fence.Dispatched,
		MainRoot:       fence.MainRoot,
		Worktree:       fence.Worktree,
		StageDir:       fence.StageDir,
		GitWorkTree:    cli.EnvLookup(env.Environ, "GIT_WORK_TREE"),
		ResolvePath:    guardutil.ResolveExistingPrefix,
		ResolvePathErr: guardutil.ResolveExistingPrefixStrict,
		ResolveGitTop: func(dir string) string {
			top, _ := guardutil.ResolveGitTop(dir, env.Environ, nil)
			return top
		},
	}
	if checkout := cli.EnvLookup(env.Environ, "ZN_CHECKOUT"); checkout != "" {
		ctx.ZN, ctx.Checkout = checkout+"/zn", checkout
		// any problem reading the registry leaves Homes empty, and the tooling's own entries decide
		if reg, err := projects.Load(checkout); err == nil {
			for _, p := range reg.Projects {
				ctx.Homes = append(ctx.Homes, p.Home)
			}
		}
	}
	code, out, errText := boundcmd.FormatHookResponse(call.Harness, boundcmd.Check(call.Command, &ctx))
	io.WriteString(env.Stdout, out)
	io.WriteString(env.Stderr, errText)
	return code
}
