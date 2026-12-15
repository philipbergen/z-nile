// Package reachcheck is `zn reach-check`: the gate's check that no spec reaches engine Luau that is not there, that every
// load can be traced, and that no command lives in both forms. It ports z-nile/reach-check.luau.
package reachcheck

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"znile/internal/cmd/gostatus"
	"znile/internal/cmd/guardutil"
)

const usage = "usage: zn reach-check [--root <dir>] [--base <ref>]"

// Run prints every problem and exits 1 when there is one, 2 when the command line is wrong.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	root, base := "", ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
		case "--root", "--base":
			if i+1 >= len(args) {
				fmt.Fprintln(e.Stderr, usage)
				return 2
			}
			if args[i] == "--root" {
				root = args[i+1]
			} else {
				base = args[i+1]
			}
			i++
		default:
			fmt.Fprintf(e.Stderr, "reach-check: unknown argument %s\n", args[i])
			return 2
		}
	}
	dir := e.RepoRoot
	if root != "" {
		if dir = root; !filepath.IsAbs(dir) {
			dir = filepath.Join(e.RepoRoot, e.RelCwd, root)
		}
	}
	res, err := gostatus.LoadEnv(ctx, e.Environ, dir, base)
	if err != nil {
		text := err.Error()
		if root != "" {
			text = strings.ReplaceAll(text, dir, root) // name the folder as it was given
		}
		fmt.Fprintf(e.Stderr, "reach-check: %s\n", text)
		return 1
	}
	for _, p := range res.Problems {
		fmt.Fprintln(e.Stderr, p)
	}
	if len(res.Problems) > 0 {
		return 1
	}
	return 0
}
