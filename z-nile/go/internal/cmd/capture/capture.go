// Package capture implements the native Go handler for `./zn capture <id>`.
package capture

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/gitx"
	"znile/internal/termstyle"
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
	p := opts.TermProfile()
	if !p.Layout {
		fmt.Fprintf(stdout, "capture %s %s %s%s\n", found.SHA, found.Path, found.Subject, marks.String())
		fmt.Fprint(stdout, shown)
		return 0
	}
	absDoc := filepath.Join(dir, filepath.FromSlash(found.Path))
	linkedPath := p.Hyperlink(termstyle.FileURL(absDoc), found.Path)
	markStr := marks.String()
	if markStr != "" {
		markStr = p.Amber(markStr)
	}
	subject := found.Subject
	if p.Hyperlinks {
		if remoteOut, _, rcode, rerr := cli.GitRun(ctx, dir, opts.Env, "remote", "get-url", "origin"); rerr == nil && rcode == 0 {
			subject = p.LinkPRs(subject, strings.TrimSpace(remoteOut))
		}
	}
	fmt.Fprintf(stdout, "%s %s %s %s%s\n", p.Accent("capture "+id), p.Dim(found.SHA), linkedPath, p.Dim(subject), markStr)
	fmt.Fprintln(stdout, p.Rule(p.Width))
	fmt.Fprint(stdout, styleCaptureDoc(p, shown))
	return 0
}

func styleCaptureDoc(p termstyle.Profile, doc string) string {
	lines := strings.Split(doc, "\n")
	inFM := false
	var out strings.Builder
	for i, line := range lines {
		switch {
		case i == 0 && line == "---":
			inFM = true
			out.WriteString(p.Dim(line))
		case inFM && line == "---":
			inFM = false
			out.WriteString(p.Dim(line))
		case inFM:
			if k, v, ok := strings.Cut(line, ":"); ok {
				out.WriteString(p.Teal(k+":") + v)
			} else {
				out.WriteString(line)
			}
		case strings.HasPrefix(line, "#"):
			out.WriteString(p.Accent(line))
		default:
			out.WriteString(line)
		}
		if i < len(lines)-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}
