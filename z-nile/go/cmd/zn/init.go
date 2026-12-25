package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/gitx"
	"znile/internal/harness"
	"znile/internal/host"
	"znile/internal/setup"
)

const exitUsage = 2

const initUsage = "usage: zn init [--models] [--gitignore] [--track-harness] [--fork <remote>] [--upstream <remote>] [--project <name>] [<tracker-address>]"

// walkthrough is what `zn init` with no address prints. It changes nothing.
const walkthrough = `zn keeps its tickets, designs and reviews in a repository of its own that you own and name yourself, so the
project you work on (the host) never carries them. Set it up once:

1. Create an EMPTY repository for it on GitHub: no README, no licence, no .gitignore. Use the website's
   new-repository page, or run
       gh repo create <you>/<name> --public
   Anything committed to it is public if the repository is public, so choose private if you want the work record
   kept to yourself.
2. In the base directory of the host project (its main checkout), run
       zn init <the address of that repository>
   zn clones it to .trackers there, writes a README and the minimal skeleton into it when it is empty, and pushes that
   to the address you typed (the one thing it sends anywhere). It keeps .trackers, .worktree and .cache out of the host
   through the clone's own .git/info/exclude, so nothing tracked changes and nothing reaches the host's upstream. Add
   --gitignore to put those lines in the host's tracked .gitignore instead, for a host you own (zn never commits it).

zn never creates the repository or an account, never runs gh repo create, and never asks for or reads a token: git and
gh use the sign-in you already have. Running init again changes nothing.

The project's name in the tracker is taken from the upstream repository's name; if that cannot be a project name, or you
want another, pass --project <name> (lower-case words joined by hyphens).

By default, generated harness integration files are listed in .git/info/exclude; pass --track-harness to leave them
unexcluded so you can commit them.
`

// runInit is `zn init`, answered in Go: no engine is started.
func runInit(args []string, d deps) int {
	var (
		o               host.InitOptions
		addr            []string
		modelsOnly      bool
		hasGitignore    bool
		trackHarness    bool
		hasTrackHarness bool
	)
	usage := func(why string) int {
		fmt.Fprintf(d.stderr, "zn init: %s\n%s\n", why, initUsage)
		return exitUsage
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--models":
			modelsOnly = true
		case a == "--gitignore":
			o.Gitignore = true
			hasGitignore = true
		case a == "--track-harness":
			trackHarness = true
			hasTrackHarness = true
		case a == "--project":
			if i+1 >= len(args) {
				return usage("--project needs a name")
			}
			i++
			o.Project = args[i]
		case strings.HasPrefix(a, "--project="):
			o.Project = strings.TrimPrefix(a, "--project=")
		case a == "--fork" || a == "--upstream":
			if i+1 >= len(args) {
				return usage(a + " needs a remote name")
			}
			i++
			if a == "--fork" {
				o.Overrides.Fork = args[i]
			} else {
				o.Overrides.Upstream = args[i]
			}
		case strings.HasPrefix(a, "--fork="):
			o.Overrides.Fork = strings.TrimPrefix(a, "--fork=")
		case strings.HasPrefix(a, "--upstream="):
			o.Overrides.Upstream = strings.TrimPrefix(a, "--upstream=")
		case strings.HasPrefix(a, "-") && a != "-":
			return usage("unknown option " + a)
		default:
			addr = append(addr, a)
		}
	}
	if modelsOnly && len(addr) > 0 {
		return usage("--models does not take a tracker address")
	}
	if len(addr) > 1 {
		return usage("one tracker address, not several")
	}
	if len(addr) == 0 {
		var trackPtr *bool
		if hasTrackHarness {
			v := trackHarness
			trackPtr = &v
		}
		return runInitInteractive(d, o, modelsOnly, hasGitignore, trackPtr)
	}
	cwd, err := d.cwd()
	if err != nil {
		fmt.Fprintf(d.stderr, "zn init: %v\n", err)
		return exitRefused
	}
	o.Root, o.Tracker, o.Lookup = cwd, addr[0], d.lookup
	steps, err := host.Init(o)
	for _, s := range steps {
		fmt.Fprintln(d.stdout, s)
	}
	if err != nil {
		fmt.Fprintf(d.stderr, "zn init: %v\n", err)
		return exitRefused
	}
	hSteps, hWarnings, herr := harness.ApplyRepoWiring(harness.RepoWiringOptions{
		Root:         cwd,
		TrackHarness: trackHarness,
		LookPath:     func(name string) (string, error) { return lookPathInEnv(d.env, name) },
	})
	for _, w := range hWarnings {
		fmt.Fprintf(d.stderr, "zn init: warning: %s\n", w)
	}
	for _, s := range hSteps {
		fmt.Fprintln(d.stdout, s)
	}
	if herr != nil {
		fmt.Fprintf(d.stderr, "zn init: %v\n", herr)
		return exitRefused
	}
	if len(steps) == 0 && len(hSteps) == 0 {
		fmt.Fprintln(d.stdout, "zn is already set up here: nothing to do")
	}
	return 0
}

func runInitInteractive(d deps, o host.InitOptions, modelsOnly, hasGitignore bool, trackHarness *bool) int {
	stdinTTY := d.stdinIsTTY != nil && d.stdinIsTTY()
	stdoutTTY := d.stdoutIsTTY != nil && d.stdoutIsTTY()
	dispatched := envLookup(d.env, "ZN_DISPATCH") != ""
	if modelsOnly {
		if !stdinTTY || !stdoutTTY {
			fmt.Fprintln(d.stderr, "zn init --models requires a terminal on stdin and stdout (use zn app --owner or zn work --ui)")
			return exitUsage
		}
		if dispatched {
			fmt.Fprintln(d.stderr, "zn init --models requires a terminal on stdin and stdout (refused under zn dispatch)")
			return exitUsage
		}
	} else if dispatched || !stdinTTY || !stdoutTTY {
		io.WriteString(d.stdout, walkthrough)
		return 0
	}
	cwd, err := d.cwd()
	if err != nil {
		fmt.Fprintf(d.stderr, "zn init: %v\n", err)
		return exitRefused
	}
	liveDir := envLookup(d.env, "ZN_LIVE_DIR")
	if liveDir == "" {
		liveDir = filepath.Join(cwd, ".cache", "live")
	}
	return setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:             cwd,
		LiveDir:          liveDir,
		ModelsOnly:       modelsOnly,
		Project:          o.Project,
		Gitignore:        o.Gitignore,
		HasGitignoreFlag: hasGitignore,
		TrackHarness:     trackHarness,
		Overrides:        o.Overrides,
		Lookup:           d.lookup,
		LookPath:         func(name string) (string, error) { return lookPathInEnv(d.env, name) },
		Runner:           envCLIRunner(d.env),
		Stdin:            d.stdin,
		Stdout:           d.stdout,
		Stderr:           d.stderr,
		XDGDataHome:      envLookup(d.env, "XDG_DATA_HOME"),
	})
}

func envCLIRunner(env []string) setup.CLIRunner {
	return func(ctx context.Context, name string, args ...string) (string, error) {
		p, err := lookPathInEnv(env, name)
		if err != nil {
			return "", err
		}
		cmd := exec.CommandContext(ctx, p, args...)
		cmd.WaitDelay = 300 * time.Millisecond
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

func lookPathInEnv(env []string, name string) (string, error) {
	if strings.ContainsRune(name, os.PathSeparator) {
		st, err := os.Stat(name)
		if err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return name, nil
		}
		return "", fmt.Errorf("%s: not executable", name)
	}
	pathVal := envLookup(env, "PATH")
	if pathVal == "" {
		p, err := exec.LookPath(name)
		if err == nil && name == "git" {
			return gitx.PreferRealGit(p), nil
		}
		return p, err
	}
	for _, dir := range filepath.SplitList(pathVal) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, name)
		st, err := os.Stat(cand)
		if err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			if name == "git" {
				return gitx.PreferRealGit(cand), nil
			}
			return cand, nil
		}
	}
	return "", fmt.Errorf("%s: not found in PATH", name)
}

// ghRunner runs gh with arguments and returns its output; an error carries gh's own message.
type ghRunner func(args ...string) ([]byte, error)

// runGH is the production runner: the user's own gh, which holds the sign-in. zn never sees a token.
func runGH(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.WaitDelay = 300 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("gh %s: %s", args[0], strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("gh could not be run: %w", err)
	}
	return out, nil
}

// ghLookup answers host.Lookup from gh via setup.NewGHLookup.
func ghLookup(gh ghRunner) host.Lookup {
	return setup.NewGHLookup(gh)
}

func osCwd() (string, error) { return os.Getwd() }
