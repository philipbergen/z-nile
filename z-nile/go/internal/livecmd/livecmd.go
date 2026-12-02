// Package livecmd implements the `live` and `app` subcommands and daemon wiring shared by cmd/znlive and cmd/zn.
package livecmd

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Options configures a livecmd invocation with build provenance, extracted app root, and optional I/O overrides.
type Options struct {
	Version     string
	AppRoot     string
	ServePrefix []string
	Stdout      io.Writer
	Stderr      io.Writer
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

const usageText = "usage: znlive serve|register|beat|claim|release|gone|stop|workers|claims|wait|events|poke|emit|app|status|shutdown [flags]"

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
	kind := ""
	if op == "emit" && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		kind, rest = rest[0], rest[1:]
	}
	fs := flag.NewFlagSet(op, flag.ContinueOnError)
	fs.SetOutput(stderr)
	o := &optsState{limit: limits{}}
	o.bind(fs)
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
		"emit", "app", "status", "shutdown":
		return client(op, kind, o, opts)
	}
	fmt.Fprintf(stderr, "znlive: unknown command %q. %s\n", op, usageText)
	return ExitUsage
}

// RunApp executes `app [--open] [flags]`, starting the daemon if needed, printing its URL, and opening the browser on `--open`.
func RunApp(args []string, opts Options) int {
	openBrowser := false
	filtered := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--open" {
			openBrowser = true
		} else {
			filtered = append(filtered, a)
		}
	}
	var capOut bytes.Buffer
	callOpts := opts
	callOpts.Stdout = &capOut
	code := RunLive(append([]string{"app"}, filtered...), callOpts)
	if capOut.Len() > 0 {
		opts.out().Write(capOut.Bytes())
	}
	if code == ExitOK && openBrowser {
		url := strings.TrimSpace(capOut.String())
		if url != "" {
			openURL(url, opts.err())
		}
	}
	return code
}

func openURL(url string, stderr io.Writer) {
	if runtime.GOOS == "darwin" {
		_ = exec.Command("open", url).Run()
		return
	}
	if err := exec.Command("xdg-open", url).Run(); err != nil {
		fmt.Fprintf(stderr, "cannot open a browser; open %s\n", url)
	}
}
