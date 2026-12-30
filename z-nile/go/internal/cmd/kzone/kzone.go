// Package kzone implements the `zn kzone` utility command (d0426).
package kzone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	zkzone "znile/internal/kzone"
)

const usage = "usage: zn kzone [--guard | --json]"

// Options configures a `zn kzone` invocation.
type Options struct {
	Environ  []string
	RepoRoot string
	Stdout   io.Writer
	Stderr   io.Writer
}

// Run prints or guards the current macOS data.kalloc.1024 kernel zone status.
func Run(ctx context.Context, args []string, opts Options) int {
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	wantJSON := false
	wantGuard := false
	for _, a := range args {
		switch a {
		case "--help", "-h":
			fmt.Fprintln(stdout, usage)
			return 0
		case "--json":
			wantJSON = true
		case "--guard":
			wantGuard = true
		default:
			fmt.Fprintf(stderr, "kzone: unknown argument %q\n%s\n", a, usage)
			return 2
		}
	}
	if wantJSON && wantGuard {
		fmt.Fprintf(stderr, "kzone: --json and --guard cannot be used together\n%s\n", usage)
		return 2
	}
	st, warn := zkzone.ReadWithWarning(ctx, opts.Environ, opts.RepoRoot)
	if warn != "" {
		fmt.Fprintln(stderr, warn)
	}
	if wantJSON {
		if err := json.NewEncoder(stdout).Encode(st); err != nil {
			fmt.Fprintf(stderr, "kzone: encode json: %v\n", err)
			return 1
		}
		return 0
	}
	if wantGuard {
		msg, code := zkzone.GuardMessage(st)
		if msg != "" {
			fmt.Fprintln(stderr, msg)
		}
		return code
	}
	fmt.Fprintln(stdout, zkzone.FormatLine(st))
	return 0
}
