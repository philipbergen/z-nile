// Package livecmd implements the `live` and `app` subcommands and daemon wiring shared by cmd/znlive and cmd/zn.
package livecmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"znile/internal/testpool"
	"znile/internal/tty"
)

// Options configures a livecmd invocation with build provenance, extracted app root, and optional I/O overrides.
type Options struct {
	Version       string
	AppRoot       string
	RepoRoot      string
	QueueExplicit bool
	ServePrefix   []string
	Stdout        io.Writer
	Stderr        io.Writer
	StdinTTY      *bool
	StdoutTTY     *bool
	Env           []string
	Stdin         io.Reader
	RefreshStats  func(ctx context.Context, repoRoot string, env []string) error
}

func (o Options) isStdinTTY() bool {
	if o.StdinTTY != nil {
		return *o.StdinTTY
	}
	return tty.IsTerminal(os.Stdin.Fd())
}

func (o Options) isStdoutTTY() bool {
	if o.StdoutTTY != nil {
		return *o.StdoutTTY
	}
	return tty.IsTerminal(os.Stdout.Fd())
}

func (o Options) envList() []string {
	if o.Env != nil {
		return o.Env
	}
	return os.Environ()
}

func (o Options) in() io.Reader {
	if o.Stdin != nil {
		return o.Stdin
	}
	return os.Stdin
}

func (o Options) out() io.Writer {
	if o.Stdout != nil {
		return o.Stdout
	}
	return os.Stdout
}

func (o Options) err() io.Writer {
	if o.Stderr != nil {
		return o.Stderr
	}
	return os.Stderr
}

func (o Options) version() string {
	if o.Version != "" {
		return o.Version
	}
	return "dev"
}

// Exit codes, kept from the design's contract.
const (
	ExitOK          = 0
	ExitRefused     = 1
	ExitUsage       = 2
	ExitUnavailable = 3
	ExitTimeout     = 75
)

const usageText = "usage: znlive serve|register|beat|claim|release|gone|stop|workers|claims|wait|events|poke|emit|app|progress|session|term|status|shutdown|pool-exec|pool-status|pool-drain|index-list|index-status|index-work|index-snapshot|bus-sync|train-enqueue|train-report|train-status|train-cancel [flags]"

type limits map[string]int

// String makes limits a flag.Value; the flag package prints nothing useful for it.
func (l limits) String() string { return "" }

// Set adds one class=n pair.
func (l limits) Set(v string) error {
	class, n, ok := strings.Cut(v, "=")
	k, err := strconv.Atoi(n)
	if !ok || class == "" || err != nil || k < 1 {
		return fmt.Errorf("want class=n with n at least 1, got %q", v)
	}
	l[class] = k
	return nil
}

// duration reads seconds ("30", "1.5") or a Go duration ("30s", "2m").
func duration(s string) (time.Duration, error) {
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return time.Duration(f * float64(time.Second)), nil
	}
	return time.ParseDuration(s)
}

// RunLive executes a `live` subcommand (serve, register, beat, claim, ..., app, status, shutdown) and returns its exit code.
func RunLive(args []string, opts Options) int {
	stderr := opts.err()
	if len(args) == 0 {
		fmt.Fprintln(stderr, usageText)
		return ExitUsage
	}
	op, rest := args[0], args[1:]
	switch op {
	case "test-worker":
		return testpool.RunWorker(rest, opts.in(), opts.out(), opts.err())
	case "test-exec":
		return testpool.RunExec(rest, opts.err())
	case "pool-exec":
		return runPoolExec(rest, opts)
	case "pool-status":
		return runPoolStatus(rest, opts)
	case "pool-drain":
		return runPoolDrain(rest, opts)
	}
	kind := ""
	if op == "emit" && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		kind, rest = rest[0], rest[1:]
	}
	fs := flag.NewFlagSet(op, flag.ContinueOnError)
	fs.SetOutput(stderr)
	o := &optsState{limit: limits{}}
	o.bind(fs)
	if op == "serve" {
		fs.IntVar(&o.maxWorkers, "max-workers", 0, "serve: max warm test pool workers (overrides ZN_POOL_MAX_WORKERS; conflicts with --pool-max)")
	}
	if err := fs.Parse(rest); err != nil {
		return ExitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "znlive %s: unexpected argument %q\n", op, fs.Arg(0))
		return ExitUsage
	}
	o.visited = map[string]bool{}
	fs.Visit(func(f *flag.Flag) { o.visited[f.Name] = true })
	switch op {
	case "serve":
		return serve(o, opts)
	case "register", "beat", "claim", "release", "gone", "stop", "workers", "claims", "wait", "events", "poke",
		"emit", "app", "status", "shutdown", "progress", "session",
		"index-list", "index-status", "index-work", "index-snapshot", "bus-sync",
		"train-enqueue", "train-report", "train-status", "train-cancel":
		return client(op, kind, o, opts)
	case "term":
		return runTerm(o, opts)
	}
	fmt.Fprintf(stderr, "znlive: unknown command %q. %s\n", op, usageText)
	return ExitUsage
}

// RunApp executes `app [--open] [--owner] [--url-stderr] [flags]`, starting the daemon if needed, printing its URL, and opening the browser on `--open`.
func RunApp(args []string, opts Options) int {
	return RunLive(append([]string{"app"}, args...), opts)
}

var openURLTimeout = 5 * time.Second

func openURL(url string, stderr io.Writer, env []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), openURLTimeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "open", url)
	} else {
		cmd = exec.CommandContext(ctx, "xdg-open", url)
	}
	cmd.WaitDelay = 300 * time.Millisecond
	cmd.Env = env
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(stderr, "cannot open a browser; open %s\n", url)
		return err
	}
	return nil
}
