package hooks

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/fsx"
)

const usageText = "usage: ./zn hooks [--check]\n"

// Options supplies caller context for Run.
type Options struct {
	Dir    string
	Env    []string
	Stdout io.Writer
	Stderr io.Writer
}

// Run executes `./zn hooks [--check]`.
func Run(ctx context.Context, args []string, opts Options) int {
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	check := false
	for _, arg := range args {
		switch arg {
		case "--help", "-h":
			_, _ = io.WriteString(stdout, usageText)
			return 0
		case "--check":
			check = true
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "usage: ./zn hooks [--check] (unknown option %s)\n", arg)
			} else {
				fmt.Fprint(stderr, usageText)
			}
			return 1
		}
	}

	common, errOut, rc, err := cli.GitRun(ctx, dir, opts.Env, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || rc != 0 {
		msg := strings.TrimSpace(errOut)
		if msg == "" && err != nil {
			msg = err.Error()
		}
		fmt.Fprintf(stderr, "hooks: cannot locate git common dir: %s\n", msg)
		return 1
	}
	common = strings.TrimSpace(common)
	hooksDir := filepath.Join(common, "hooks")
	dest := filepath.Join(hooksDir, Name)

	kind := "absent"
	executable := false
	var installed string
	if info, statErr := os.Lstat(dest); statErr == nil {
		mode := info.Mode()
		switch {
		case mode&os.ModeSymlink != 0:
			kind = "link"
		case mode.IsRegular():
			kind = "file"
			executable = mode.Perm()&0o111 != 0
			b, readErr := os.ReadFile(dest)
			if readErr != nil {
				fmt.Fprintf(stderr, "hooks: cannot read %s: %v\n", dest, readErr)
				return 1
			}
			installed = string(b)
		default:
			kind = "other"
		}
	} else if !os.IsNotExist(statErr) {
		fmt.Fprintf(stderr, "hooks: cannot stat %s: %v\n", dest, statErr)
		return 1
	}

	from := "tree"
	var source string

	remotes, remErrOut, rrc, rerr := cli.GitRun(ctx, dir, opts.Env, "remote")
	if rerr != nil || rrc != 0 {
		msg := strings.TrimSpace(remErrOut)
		if msg == "" && rerr != nil {
			msg = rerr.Error()
		}
		fmt.Fprintf(stderr, "hooks: cannot list remotes: %s\n", msg)
		return 1
	}
	originListed := false
	for _, remote := range strings.Split(remotes, "\n") {
		if strings.TrimSpace(remote) == "origin" {
			originListed = true
			break
		}
	}
	_, _, vrc, verr := cli.GitRun(ctx, dir, opts.Env, "rev-parse", "--verify", "-q", "refs/remotes/origin/main")
	fetched := verr == nil && vrc == 0
	if originListed && !fetched {
		fmt.Fprintln(stderr, "hooks: origin has no main fetched; run git fetch origin main")
		return 1
	}
	if fetched {
		from = "origin/main"
		listed, lerrOut, lrc, lerr := cli.GitRun(ctx, dir, opts.Env, "ls-tree", "--name-only", "origin/main", "--", Source)
		if lerr != nil || lrc != 0 {
			msg := strings.TrimSpace(lerrOut)
			if msg == "" && lerr != nil {
				msg = lerr.Error()
			}
			fmt.Fprintf(stderr, "hooks: cannot read origin/main: %s\n", msg)
			return 1
		}
		if strings.TrimSpace(listed) != "" {
			shown, serrOut, src, serr := cli.GitRun(ctx, dir, opts.Env, "cat-file", "blob", "origin/main:"+Source)
			if serr != nil || src != 0 {
				msg := strings.TrimSpace(serrOut)
				if msg == "" && serr != nil {
					msg = serr.Error()
				}
				fmt.Fprintf(stderr, "hooks: cannot read origin/main: %s\n", msg)
				return 1
			}
			source = shown
		}
	} else {
		top, _, trc, terr := cli.GitRun(ctx, dir, opts.Env, "rev-parse", "--show-toplevel")
		if terr == nil && trc == 0 && strings.TrimSpace(top) != "" {
			if b, readErr := os.ReadFile(filepath.Join(strings.TrimSpace(top), filepath.FromSlash(Source))); readErr == nil {
				source = string(b)
			}
		}
	}

	reviewed := false
	if from == "origin/main" && source != "" && installed != "" && installed != source && IsOurs(installed) {
		logOut, logErr, lrc, lerr := cli.GitRun(ctx, dir, opts.Env, "log", "--first-parent", "--format=", "--raw", "--no-abbrev", "origin/main", "--", Source)
		if lerr != nil || lrc != 0 {
			msg := strings.TrimSpace(logErr)
			if msg == "" && lerr != nil {
				msg = lerr.Error()
			}
			fmt.Fprintf(stderr, "hooks: cannot read origin/main's history of %s: %s\n", Source, msg)
			return 1
		}
		hashOut, hashErr, hrc, herr := cli.GitRun(ctx, dir, opts.Env, "hash-object", dest)
		if herr != nil || hrc != 0 {
			msg := strings.TrimSpace(hashErr)
			if msg == "" && herr != nil {
				msg = herr.Error()
			}
			fmt.Fprintf(stderr, "hooks: cannot hash %s: %s\n", dest, msg)
			return 1
		}
		reviewed = BlobIDs(logOut)[strings.TrimSpace(hashOut)]
	}

	cfgOut, cfgErrOut, cfgRC, cfgErr := cli.GitRun(ctx, dir, opts.Env, "config", "--show-scope", "--get-all", ConfigKey)
	if cfgRC == 1 {
		cfgOut = ""
	} else if cfgErr != nil || cfgRC != 0 {
		msg := strings.TrimSpace(cfgErrOut)
		if msg == "" && cfgErr != nil {
			msg = cfgErr.Error()
		}
		fmt.Fprintf(stderr, "hooks: cannot read git configuration: %s\n", msg)
		return 1
	}
	res := Plan(State{
		Dest:       dest,
		From:       from,
		Source:     source,
		Kind:       kind,
		Installed:  installed,
		Executable: executable,
		Reviewed:   reviewed,
		Redirects:  Redirects(cfgOut, hooksDir),
	})

	if res.Action == "none" {
		fmt.Fprintln(stdout, res.Problems[0])
		return 0
	}
	if check {
		if res.Action == "install" && res.Older {
			fmt.Fprintln(stdout, res.Problems[0])
			return 0
		}
		if res.Action != "ok" {
			fmt.Fprintln(stderr, strings.Join(res.Problems, "\n"))
			return 1
		}
		fmt.Fprintf(stdout, "hooks: %s installed in %s, ok\n", Name, hooksDir)
		return 0
	}
	if res.Action == "refuse" {
		fmt.Fprintln(stderr, strings.Join(res.Problems, "\n"))
		return 1
	}
	if res.Action == "ok" {
		fmt.Fprintf(stdout, "hooks: %s is up to date\n", dest)
		return 0
	}
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		fmt.Fprintf(stderr, "hooks: could not install %s: %v\n", dest, err)
		return 1
	}
	if err := fsx.ReplaceFile(dest, []byte(source), 0o755); err != nil {
		fmt.Fprintf(stderr, "hooks: could not install %s: %v\n", dest, err)
		return 1
	}
	verb := "updated"
	if kind == "absent" {
		verb = "installed"
	}
	fmt.Fprintf(stdout, "hooks: %s %s\n", verb, dest)
	return 0
}
