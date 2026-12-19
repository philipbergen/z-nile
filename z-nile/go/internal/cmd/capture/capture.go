// Package capture implements the native Go handler for `./zn capture <id>`.
package capture

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/gitx"
)

var captureIDRe = regexp.MustCompile(`^[fdcR]\d{4}$`)

// Run executes `./zn capture <id>` and returns its exit code.
func Run(ctx context.Context, pos []string, _ map[string][]string, opts query.Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	fail := func(msg string) int {
		fmt.Fprintln(stderr, msg)
		return 1
	}

	if len(pos) == 0 || !captureIDRe.MatchString(pos[0]) {
		return fail("usage: capture <id>")
	}
	id := pos[0]
	kind := "issues"
	if strings.HasPrefix(id, "R") {
		kind = "rafts"
	}

	head := "HEAD"
	if _, _, code, err := cli.GitRun(ctx, dir, opts.Env, "rev-parse", "--verify", "-q", "origin/main"); err == nil && code == 0 {
		head = "origin/main"
	}

	commits, notes, ok := guardutil.ReadTrail(ctx, dir, opts.Env, kind, id, guardutil.IsDoc, head, nil, false)
	var found *guardutil.Commit
	isCapture := false
	if ok {
		found, isCapture = guardutil.Capture(commits)
	}
	if found == nil {
		return fail(fmt.Sprintf("capture: no history for %s on %s", id, head))
	}

	shown, _, code, err := cli.GitRun(ctx, dir, opts.Env, "show", found.SHA+":"+found.Path)
	if err != nil || code != 0 {
		return fail(fmt.Sprintf("capture: cannot read %s at %s", found.Path, found.SHA))
	}

	var marks strings.Builder
	if !isCapture {
		marks.WriteString(" (no capture commit: first add)")
	}
	if guardutil.Ambiguous(commits) {
		marks.WriteString(" (ambiguous: two items held this id at once)")
	}
	for _, note := range notes {
		fmt.Fprintf(&marks, " (history before %s not followed: it changed %s)", note.SHA, note.File)
	}
	fmt.Fprintf(stdout, "capture %s %s %s%s\n", found.SHA, found.Path, found.Subject, marks.String())
	fmt.Fprint(stdout, shown)
	return 0
}
