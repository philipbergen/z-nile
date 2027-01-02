// Package query implements native Go handlers for z-nile's nine Wave A2 read-only query and tracker commands.
package query

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"znile/internal/cmd/cli"
	"znile/internal/gitx"
	"znile/internal/store"
	"znile/internal/termstyle"
)

// Options configures working directory, environment, and output streams for query commands.
type Options struct {
	Dir               string
	Env               []string
	Stdin             io.Reader
	Stdout            io.Writer
	Stderr            io.Writer
	StdinIsTTY        func() bool
	StdoutIsTTY       func() bool
	ReadTerminal      func() string
	ColorMode         string
	ApplyRunner       func(ctx context.Context, args []string) error
	VerifyDesignReady func(ctx context.Context, itemRoot string, tracker *store.Tracker, item *store.Item) bool
	ResolveStaged     func(ctx context.Context, id string, tracker *store.Tracker) (string, *store.Item, error)
}

// TermProfile returns the detected terminal styling profile for o's stdout and environment.
func (o Options) TermProfile() termstyle.Profile {
	mode, err := termstyle.ParseColorMode(o.ColorMode)
	if err != nil {
		mode = termstyle.ColorNever
	}
	return termstyle.Detect(o.Stdout, o.Env, mode, o.StdoutIsTTY)
}

type cliFailError struct {
	msg string
}

// Error returns the direct CLI failure message.
func (e cliFailError) Error() string { return e.msg }

type engineError struct {
	err error
}

// Error returns the underlying engine error string.
func (e engineError) Error() string { return e.err.Error() }

type silentFailError struct{}

// Error returns an empty string for failures whose stderr output was already printed.
func (silentFailError) Error() string { return "" }

func cliFail(msg string) error { return cliFailError{msg: msg} }

func engineErr(err error) error { return engineError{err: err} }

func (o Options) normalized() Options {
	out := o
	if out.Dir == "" {
		out.Dir = "."
	}
	if out.Stdout == nil {
		out.Stdout = os.Stdout
	}
	if out.Stderr == nil {
		out.Stderr = os.Stderr
	}
	return out
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// Handles reports whether name is one of the nine Wave A2 query commands handled natively in Go.
func Handles(name string) bool {
	switch name {
	case "find", "members", "list", "stamp", "guesses", "prompt", "raft-plan", "rounds", "workstreams":
		return true
	}
	return false
}

func needsRepoRootGuard(name string) bool {
	switch name {
	case "prompt", "raft-plan", "rounds":
		return true
	}
	return false
}

// Run dispatches a Wave A2 query command, enforcing ZN_SPEC_TRACE and repo-root guards, and returns (exitCode, handled).
func Run(ctx context.Context, name string, args []string, opts Options) (int, bool) {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	if !Handles(name) {
		return 0, false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	opts = opts.normalized()
	if err := cli.RecordSpecTrace(cli.EnvLookup(opts.Env, "ZN_SPEC_TRACE"), name); err != nil {
		fmt.Fprintln(opts.Stderr, err.Error())
		return 2, true
	}
	if needsRepoRootGuard(name) {
		if err := cli.GuardRepoRoot(ctx, opts.Dir, opts.Env); err != nil {
			fmt.Fprintln(opts.Stderr, err.Error())
			return 1, true
		}
	}
	pos, flagOpts := cli.ParseFlags(args, nil)

	var err error
	switch name {
	case "find":
		err = RunFind(ctx, pos, opts)
	case "members":
		err = RunMembers(ctx, pos, opts)
	case "stamp":
		err = RunStamp(ctx, pos, opts)
	case "raft-plan":
		err = RunRaftPlan(ctx, pos, flagOpts, opts)
	case "prompt":
		err = RunPrompt(ctx, pos, flagOpts, opts)
	case "list":
		err = RunList(ctx, pos, flagOpts, opts)
	case "guesses":
		err = RunGuesses(ctx, pos, flagOpts, opts)
	case "rounds":
		err = RunRounds(ctx, pos, flagOpts, opts)
	case "workstreams":
		err = RunWorkstreams(ctx, pos, opts)
	}
	if err == nil {
		return 0, true
	}
	var sf silentFailError
	if errors.As(err, &sf) {
		return 1, true
	}
	var cf cliFailError
	if errors.As(err, &cf) {
		fmt.Fprintln(opts.Stderr, cf.msg)
		return 1, true
	}
	var ee engineError
	if errors.As(err, &ee) {
		fmt.Fprintf(opts.Stderr, "tracker %s: %s\n", name, ee.err.Error())
		return 1, true
	}
	fmt.Fprintf(opts.Stderr, "tracker %s: %s\n", name, err.Error())
	return 1, true
}
