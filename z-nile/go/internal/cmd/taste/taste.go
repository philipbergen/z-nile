// Package taste implements `zn taste mine [--last N]` (f0531): it prints the latest owner rulings on origin/main as taste candidates,
// newest first, and writes nothing.
package taste

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/projects"
	"znile/internal/publish"
	tastefile "znile/internal/taste"
)

const usage = "usage: taste mine [--last N]"

// Run executes `zn taste mine [--last N]`.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	n, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(env.Stderr, "%s (%s)\n", usage, err.Error())
		return 1
	}

	rev := "HEAD"
	if out, _, code, gerr := cli.GitRun(ctx, env.RepoRoot, env.Environ, "rev-parse", "--verify", "--quiet", "origin/main^{commit}"); gerr == nil && code == 0 && strings.TrimSpace(out) != "" {
		rev = "origin/main"
	} else {
		if hOut, hErr, hCode, hGErr := cli.GitRun(ctx, env.RepoRoot, env.Environ, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); hGErr != nil || hCode != 0 || strings.TrimSpace(hOut) == "" {
			msg := strings.TrimSpace(hErr)
			if msg == "" {
				msg = "no origin/main or HEAD commit found"
			}
			fmt.Fprintf(env.Stderr, "taste mine: %s\n", msg)
			return 1
		}
	}

	reg, err := projects.AtEnv(ctx, env.RepoRoot, env.Environ, rev)
	if err != nil {
		fmt.Fprintf(env.Stderr, "taste mine: %v\n", err)
		return 1
	}
	roots := reg.Roots()
	if len(roots) == 0 {
		fmt.Fprintf(env.Stderr, "taste mine: 0 of 0 owner rulings on %s, newest first\n", rev)
		return 0
	}

	lsArgs := append([]string{"ls-tree", "-r", "--name-only", rev, "--"}, roots...)
	lsOut, lsErr, lsCode, gerr := cli.GitRun(ctx, env.RepoRoot, env.Environ, lsArgs...)
	if gerr != nil || lsCode != 0 {
		msg := strings.TrimSpace(lsErr)
		if msg == "" && gerr != nil {
			msg = gerr.Error()
		}
		fmt.Fprintf(env.Stderr, "taste mine: git ls-tree: %s\n", msg)
		return 1
	}

	type target struct {
		id     string
		path   string
		rework bool
	}
	var targets []target
	var specs []string
	for _, line := range strings.Split(lsOut, "\n") {
		p := strings.TrimSpace(line)
		if p == "" {
			continue
		}
		id, rel, _, ok := publish.ItemPath(p)
		if !ok {
			continue
		}
		if rel == id+".md" {
			targets = append(targets, target{id: id, path: p, rework: false})
			specs = append(specs, rev+":"+p)
		} else if rel == stateutil.ReworkFile && !strings.HasPrefix(id, "R") {
			targets = append(targets, target{id: id, path: p, rework: true})
			specs = append(specs, rev+":"+p)
		}
	}

	var blobs map[string]string
	if len(specs) > 0 {
		blobs, err = guardutil.BatchBlobs(ctx, env.RepoRoot, env.Environ, specs)
		if err != nil {
			fmt.Fprintf(env.Stderr, "taste mine: %v\n", err)
			return 1
		}
	}

	var all []tastefile.Ruling
	reworkFailed := false
	for _, t := range targets {
		spec := rev + ":" + t.path
		text, ok := blobs[spec]
		if !ok {
			continue
		}
		if !t.rework {
			all = append(all, tastefile.ScanDoc(t.id, t.path, text)...)
			continue
		}
		entries, perr := stateutil.ParseRework(text)
		if perr != nil {
			fmt.Fprintf(env.Stderr, "taste mine: %s: %v; its rulings are not read\n", t.path, perr)
			reworkFailed = true
			continue
		}
		for _, re := range entries {
			date := re.When
			if len(date) > 10 {
				date = date[:10]
			}
			all = append(all, tastefile.Ruling{
				Date: date,
				ID:   t.id,
				Kind: "rework",
				Line: re.N,
				Path: t.path,
				Text: re.Owner,
			})
		}
	}

	kept, total := tastefile.Latest(all, n)
	for _, r := range kept {
		fmt.Fprintln(env.Stdout, tastefile.CandidateLine(r.Date, r.Ref(), r.Text))
	}
	fmt.Fprintf(env.Stderr, "taste mine: %d of %d owner rulings on %s, newest first\n", len(kept), total, rev)
	if reworkFailed {
		return 1
	}
	return 0
}

func parseArgs(args []string) (int, error) {
	if len(args) == 0 || args[0] != "mine" {
		if len(args) == 0 {
			return 0, fmt.Errorf("missing subcommand")
		}
		return 0, fmt.Errorf("unknown subcommand %q", args[0])
	}
	last := tastefile.DefaultLast
	sawLast := false
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "--last" {
			if sawLast {
				return 0, fmt.Errorf("--last given more than once")
			}
			if i+1 >= len(args) {
				return 0, fmt.Errorf("missing value for --last")
			}
			i++
			v, err := strconv.Atoi(args[i])
			if err != nil || v < 1 {
				return 0, fmt.Errorf("--last must be a whole number >= 1, got %q", args[i])
			}
			last = v
			sawLast = true
			continue
		}
		if strings.HasPrefix(arg, "--last=") {
			if sawLast {
				return 0, fmt.Errorf("--last given more than once")
			}
			raw := strings.TrimPrefix(arg, "--last=")
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 {
				return 0, fmt.Errorf("--last must be a whole number >= 1, got %q", raw)
			}
			last = v
			sawLast = true
			continue
		}
		if strings.HasPrefix(arg, "-") {
			return 0, fmt.Errorf("unknown option %s", arg)
		}
		return 0, fmt.Errorf("unexpected argument %q", arg)
	}
	return last, nil
}
