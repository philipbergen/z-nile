package model

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/publish"
)

const consentUsageText = "usage: zn model --consent <cli>"

func consentAtOrigin(ctx context.Context, dir string, env []string) ([]guardutil.ConsentRow, error) {
	return guardutil.LoadConsentAt(func(rel string) (string, bool) {
		out, _, code, err := cli.GitRun(ctx, dir, env, "show", "origin/main:"+rel)
		if err != nil || code != 0 {
			return "", false
		}
		return out, true
	})
}

var openTTY = func() (io.ReadCloser, error) {
	return os.Open("/dev/tty")
}

func consentReader(opts query.Options) (read func() (string, error), closeFn func(), err error) {
	if opts.ReadTerminal != nil {
		return func() (string, error) {
			return strings.TrimSpace(opts.ReadTerminal()), nil
		}, func() {}, nil
	}
	f, oerr := openTTY()
	if oerr != nil {
		return nil, nil, fmt.Errorf("cannot open /dev/tty: %w", oerr)
	}
	r := bufio.NewReader(f)
	return func() (string, error) {
		line, rerr := r.ReadString('\n')
		if rerr != nil && line == "" {
			return "", rerr
		}
		return strings.TrimSpace(line), nil
	}, func() { _ = f.Close() }, nil
}

func sanitizeWho(raw string) string {
	repl := strings.NewReplacer("\t", " ", "\r", " ", "\n", " ")
	return strings.TrimSpace(repl.Replace(raw))
}

func runConsent(ctx context.Context, pos []string, flagOpts map[string][]string, opts query.Options) int {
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
	die := func(code int, msg string) int {
		fmt.Fprintln(stderr, msg)
		return code
	}

	// Exclusive with activity/alias positional args and all other flags.
	for _, k := range guardutil.SortedKeys(flagOpts) {
		if k != "--consent" {
			return die(2, fmt.Sprintf("model --consent: unknown or incompatible option %s\n%s", k, consentUsageText))
		}
	}
	vals := flagOpts["--consent"]
	if len(vals) != 1 || len(pos) > 0 {
		return die(2, fmt.Sprintf("model --consent: name exactly one CLI\n%s", consentUsageText))
	}
	cliName := strings.TrimSpace(vals[0])
	if cliName == "" || !slices.Contains(guardutil.CLIs, cliName) {
		return die(2, fmt.Sprintf("model --consent: %q is not a supported CLI (%s)\n%s", cliName, strings.Join(guardutil.CLIs, ", "), consentUsageText))
	}

	env := guardutil.Env{
		RepoRoot:   dir,
		Environ:    opts.Env,
		Stdin:      opts.Stdin,
		Stdout:     stdout,
		Stderr:     stderr,
		StdinIsTTY: opts.StdinIsTTY,
	}
	if err := guardutil.RefuseAgentFor(env, "model --consent", "", fmt.Sprintf("zn model --consent %s", cliName)); err != nil {
		return die(1, err.Error())
	}

	whoRaw, _, whoCode, whoErr := cli.GitRun(ctx, dir, opts.Env, "config", "user.name")
	who := sanitizeWho(whoRaw)
	if whoErr != nil || whoCode != 0 || who == "" {
		return die(1, "model --consent: git config user.name is empty; set your name before recording consent")
	}

	pub := stateutil.Publishing(ctx, dir, opts.Env, stderr)
	if !pub {
		return die(1, "model --consent: publishing is disabled (PICKMAN_PUBLISH=0) or no origin remote is configured")
	}
	if err := stateutil.RefuseStale(ctx, dir, opts.Env, pub); err != nil {
		return die(1, err.Error())
	}

	if _, fetchErr, code, err := cli.GitRun(ctx, dir, opts.Env, "fetch", "-q", "origin", "main"); err != nil || code != 0 {
		return die(1, fmt.Sprintf("model --consent: could not fetch origin/main: %s", strings.TrimSpace(fetchErr)))
	}

	layers, err := layersAtOrigin(ctx, dir, opts.Env, ".")
	if err != nil {
		return die(2, "model --consent: "+err.Error())
	}
	if _, err := consentAtOrigin(ctx, dir, opts.Env); err != nil {
		return die(2, "model --consent: "+err.Error())
	}

	gaps, err := guardutil.ComputeGaps(layers, cliName)
	if err != nil {
		return die(2, "model --consent: "+err.Error())
	}

	eligible := make([]guardutil.ConsentGap, 0, len(gaps))
	for _, g := range gaps {
		if g.Eligible {
			eligible = append(eligible, g)
		} else {
			fmt.Fprintf(stdout, "skip %s/%s: %s\n", g.Kind, g.Needed, g.Reason)
		}
	}
	if len(eligible) == 0 {
		fmt.Fprintf(stdout, "model --consent: %s has no eligible one-step-down gaps\n", cliName)
		return 0
	}

	readAns, closeTTY, err := consentReader(opts)
	if err != nil {
		return die(1, "model --consent: "+err.Error())
	}
	defer closeTTY()
	newRows := make([]guardutil.ConsentRow, 0, len(eligible))
	for _, g := range eligible {
		fmt.Fprintf(stdout, "Allow %s (%s) to substitute %s (%s) for %s? [y/N]: ",
			cliName, g.Kind, g.StandInAlias, strings.Join(g.StandInIDs, ", "), g.Needed)
		ansRaw, rerr := readAns()
		if rerr != nil {
			return die(1, fmt.Sprintf("model --consent: aborted reading terminal (%v); nothing published", rerr))
		}
		ansRaw = strings.ToLower(ansRaw)
		answer := "no"
		if ansRaw == "y" || ansRaw == "yes" {
			answer = "yes"
		}
		newRows = append(newRows, guardutil.ConsentRow{
			When:    time.Now().UTC().Format("2006-01-02T15:04:05Z"),
			Who:     who,
			CLI:     cliName,
			Kind:    g.Kind,
			Needed:  g.Needed,
			StandIn: append([]string(nil), g.StandInIDs...),
			Answer:  answer,
		})
	}

	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		existing, hasExisting, rerr := snap.Read(guardutil.ConsentFile)
		if rerr != nil {
			return nil, rerr
		}
		var rows []guardutil.ConsentRow
		if hasExisting {
			parsed, perr := guardutil.ParseConsent(existing, guardutil.ConsentFile)
			if perr != nil {
				return nil, perr
			}
			rows = parsed
		}
		rows = append(rows, newRows...)
		rendered, merr := guardutil.RenderConsent(rows)
		if merr != nil {
			return nil, merr
		}
		return []publish.Change{{
			Path:    guardutil.ConsentFile,
			Content: rendered,
			Mode:    "100644",
		}}, nil
	}

	gOpts := stateutil.GuardOptions(nil)
	gOpts.ValidateConsent = func(path, existing string, hasExisting bool, content string) error {
		return guardutil.ValidateConsentEdit(existing, hasExisting, content, path, cliName)
	}
	subject := fmt.Sprintf("tracker: model-consent %s", cliName)
	if _, err := stateutil.PublishCommit(ctx, env, build, func() string { return subject }, publish.Options{
		Guard: gOpts,
		Env:   opts.Env,
	}); err != nil {
		return die(1, "model --consent: "+err.Error())
	}

	if inMain, merr := cli.InMainCheckout(ctx, dir, opts.Env); merr == nil && inMain {
		if _, pullErr := stateutil.PullMain(ctx, env); pullErr != nil {
			fmt.Fprintf(stderr, "model --consent: published, but could not fast-forward main: %v\n", pullErr)
		}
	}
	fmt.Fprintf(stdout, "model --consent: recorded %d decision(s) for %s in %s\n", len(newRows), cliName, guardutil.ConsentFile)
	return 0
}
