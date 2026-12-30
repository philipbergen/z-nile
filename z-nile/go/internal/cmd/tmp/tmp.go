// Package tmp implements the `./zn tmp` command.
package tmp

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/tmp"
)

const usageText = `usage: zn tmp <new|root|verify|sweep|jail|rm|leftovers> ...
  new <kind> [--owner <pid>] [--dir <dir>]         create a fresh tree under .cache/.tmp
  root [--dir <dir>]                               ensure .cache/.tmp and print its path
  verify <tree>                                    print "isolated" or "not isolated: <why>"
  sweep [--dry-run] [--dir <dir>]                  remove stale trees (reports on stderr)
  jail [--time <s>] <tree> -- <command>...         run a command jailed in <tree>
  rm <tree>                                        remove one tree made by tmp new
  leftovers [--remove <name>...] [--dir <dir>]     list (or remove named) old system temp trees
`

// Options supplies caller context to Run.
type Options struct {
	Cwd    string
	Env    []string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

func envGet(env []string, key string) string {
	return cli.EnvLookup(env, key)
}

func resolveDir(flagDir, znTop, cwd string) string {
	if flagDir != "" {
		return flagDir
	}
	if znTop != "" {
		return znTop
	}
	return cwd
}

func hasTmpDir(tmpdir string) string {
	if tmpdir == "" {
		return ""
	}
	clean := filepath.Clean(tmpdir)
	parts := strings.Split(clean, string(filepath.Separator))
	for i := len(parts) - 1; i >= 1; i-- {
		if parts[i] == ".tmp" && parts[i-1] == ".cache" {
			prefix := strings.Join(parts[:i-1], string(filepath.Separator))
			if strings.HasPrefix(clean, string(filepath.Separator)) && !strings.HasPrefix(prefix, string(filepath.Separator)) {
				prefix = string(filepath.Separator) + prefix
			}
			return prefix
		}
	}
	return ""
}

// Run executes `zn tmp <subcmd> ...`.
func Run(ctx context.Context, args []string, opt Options) int {
	stdout := opt.Stdout
	stderr := opt.Stderr
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		_, _ = io.WriteString(stdout, usageText)
		return 0
	}
	sub := args[0]
	rest := args[1:]
	znTop := envGet(opt.Env, "ZN_TOP")
	tmpdir := envGet(opt.Env, "TMPDIR")

	switch sub {
	case "root":
		flagDir := ""
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--dir":
				if i+1 >= len(rest) {
					fmt.Fprintln(stderr, "tmp: --dir requires a path")
					return 1
				}
				i++
				flagDir = rest[i]
			case "--help", "-h":
				_, _ = io.WriteString(stdout, usageText)
				return 0
			default:
				fmt.Fprintf(stderr, "tmp: unknown option %s\n", rest[i])
				return 1
			}
		}
		dir := resolveDir(flagDir, znTop, opt.Cwd)
		root, err := tmp.Root(dir)
		if err != nil {
			fmt.Fprintf(stderr, "tmp: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, root)
		return 0

	case "new":
		kind := ""
		owner := ""
		flagDir := ""
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--owner":
				if i+1 >= len(rest) {
					fmt.Fprintln(stderr, "tmp: --owner requires a pid")
					return 1
				}
				i++
				owner = rest[i]
			case "--dir":
				if i+1 >= len(rest) {
					fmt.Fprintln(stderr, "tmp: --dir requires a path")
					return 1
				}
				i++
				flagDir = rest[i]
			case "--help", "-h":
				_, _ = io.WriteString(stdout, usageText)
				return 0
			default:
				if kind == "" && !strings.HasPrefix(rest[i], "-") {
					kind = rest[i]
				} else {
					fmt.Fprintf(stderr, "tmp: unexpected argument %s\n", rest[i])
					return 1
				}
			}
		}
		if kind == "" {
			fmt.Fprintln(stderr, "tmp: new requires a kind")
			return 1
		}
		if !tmp.IsValidKind(kind) {
			fmt.Fprintf(stderr, "tmp: invalid kind %q\n", kind)
			return 1
		}
		jailed := envGet(opt.Env, "PICKMAN_TEST_JAIL") != ""
		place, err := tmp.PlaceJailed(flagDir, tmpdir, znTop, opt.Cwd, jailed)
		if err != nil {
			fmt.Fprintf(stderr, "tmp: %v\n", err)
			return 1
		}
		tree, err := tmp.New(place, kind, owner, tmp.RealProbes())
		if err != nil {
			fmt.Fprintf(stderr, "tmp: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, tree)
		return 0

	case "verify":
		tree := ""
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--dir":
				// verify ignores --dir; root comes from <tree>.
				if i+1 >= len(rest) {
					fmt.Fprintln(stderr, "tmp: --dir requires a path")
					return 1
				}
				i++
			case "--help", "-h":
				_, _ = io.WriteString(stdout, usageText)
				return 0
			default:
				if tree == "" {
					tree = rest[i]
				} else {
					fmt.Fprintf(stderr, "tmp: unexpected argument %s\n", rest[i])
					return 1
				}
			}
		}
		status, err := tmp.Verify(tree)
		if err != nil {
			fmt.Fprintf(stdout, "not isolated: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, status)
		return 0

	case "rm":
		tree := ""
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--dir":
				// rm ignores --dir.
				if i+1 >= len(rest) {
					fmt.Fprintln(stderr, "tmp: --dir requires a path")
					return 1
				}
				i++
			case "--help", "-h":
				_, _ = io.WriteString(stdout, usageText)
				return 0
			default:
				if tree == "" {
					tree = rest[i]
				} else {
					fmt.Fprintf(stderr, "tmp: unexpected argument %s\n", rest[i])
					return 1
				}
			}
		}
		allowed := ""
		if envGet(opt.Env, "PICKMAN_TEST_JAIL") != "" {
			allowed = tmpdir
		}
		if err := tmp.RemoveTreeIn(tree, allowed); err != nil {
			fmt.Fprintf(stderr, "tmp: %v\n", err)
			return 1
		}
		return 0

	case "sweep":
		dryRun := false
		flagDir := ""
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--dry-run":
				dryRun = true
			case "--dir":
				if i+1 >= len(rest) {
					fmt.Fprintln(stderr, "tmp: --dir requires a path")
					return 1
				}
				i++
				flagDir = rest[i]
			case "--help", "-h":
				_, _ = io.WriteString(stdout, usageText)
				return 0
			default:
				fmt.Fprintf(stderr, "tmp: unknown option %s\n", rest[i])
				return 1
			}
		}
		dir := resolveDir(flagDir, znTop, opt.Cwd)
		seen := map[string]bool{}
		targets := []string{}
		addTarget := func(p string) {
			if p == "" {
				return
			}
			clean := filepath.Clean(p)
			if !seen[clean] {
				seen[clean] = true
				targets = append(targets, clean)
			}
		}
		addTarget(dir)
		for _, home := range tmp.HomesOf(dir) {
			addTarget(home)
		}
		if sessionCheckout := hasTmpDir(tmpdir); sessionCheckout != "" {
			addTarget(sessionCheckout)
		}
		probes := tmp.RealProbes()
		for _, target := range targets {
			if _, err := tmp.Sweep(target, dryRun, probes, stderr); err != nil {
				fmt.Fprintf(stderr, "tmp: sweep %s: %v\n", target, err)
			}
		}
		return 0

	case "jail":
		timeout := tmp.DefaultJailTimeout
		tree := ""
		var cmdArgv []string
		for i := 0; i < len(rest); i++ {
			if rest[i] == "--" {
				cmdArgv = rest[i+1:]
				break
			}
			switch rest[i] {
			case "--time":
				if i+1 >= len(rest) {
					fmt.Fprintln(stderr, "tmp: --time requires seconds")
					return 1
				}
				i++
				sec, err := strconv.Atoi(rest[i])
				if err != nil || sec <= 0 {
					fmt.Fprintf(stderr, "tmp: invalid --time %q\n", rest[i])
					return 1
				}
				timeout = time.Duration(sec) * time.Second
			case "--help", "-h":
				_, _ = io.WriteString(stdout, usageText)
				return 0
			default:
				if tree == "" {
					tree = rest[i]
				} else {
					fmt.Fprintf(stderr, "tmp: unexpected argument %s\n", rest[i])
					return 1
				}
			}
		}
		inh := tmp.Inherited{
			Ceilings: envGet(opt.Env, "GIT_CEILING_DIRECTORIES"),
			RealGit:  envGet(opt.Env, "PICKMAN_FENCE_REAL_GIT"),
		}
		return tmp.RunJail(ctx, tree, timeout, cmdArgv, inh, opt.Env, opt.Stdin, stdout, stderr)

	case "leftovers":
		flagDir := ""
		var remove []string
		inRemove := false
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--dir":
				inRemove = false
				if i+1 >= len(rest) {
					fmt.Fprintln(stderr, "tmp: --dir requires a path")
					return 1
				}
				i++
				flagDir = rest[i]
			case "--remove":
				inRemove = true
			case "--help", "-h":
				_, _ = io.WriteString(stdout, usageText)
				return 0
			default:
				if inRemove {
					remove = append(remove, rest[i])
				} else {
					fmt.Fprintf(stderr, "tmp: unknown option %s\n", rest[i])
					return 1
				}
			}
		}
		items, err := tmp.Leftovers(remove, flagDir, tmp.RealProbes())
		if err != nil {
			fmt.Fprintf(stderr, "tmp: %v\n", err)
			return 1
		}
		for _, it := range items {
			tag := ""
			if it.IsRepo {
				tag += " repo"
			}
			if it.InUse != "" {
				tag += " " + it.InUse
			}
			if it.Removed {
				tag += " REMOVED"
			}
			fmt.Fprintf(stdout, "%s\t%d\t%.1fh%s\n", it.Name, it.Size, it.IdleHours, tag)
		}
		return 0

	default:
		fmt.Fprintf(stderr, "tmp: unknown subcommand %q\n", sub)
		return 1
	}
}
