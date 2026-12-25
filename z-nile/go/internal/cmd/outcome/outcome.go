// Package outcome implements the ./zn outcome CLI command for recording and listing post-merge outcome rows.
package outcome

import (
	"context"
	"fmt"
	"slices"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/outcomefacts"
	"znile/internal/cmd/stateutil"
	"znile/internal/outcomes"
	"znile/internal/projects"
	"znile/internal/store"
)

const usage = `usage:
  ./zn outcome record --merged <sha> --kind <revert|fix-forward|incident|post-merge-check> --ref <id> --summary "<text>" [--filed-at <RFC3339>] [--project <name>] [--match-finding <token>]... [--flagged yes|no]
  ./zn outcome list [--project <name>]`

// Run executes the `./zn outcome` command and returns its process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Fprintln(e.Stdout, usage)
		return 0
	}
	switch args[0] {
	case "record":
		if err := runRecord(ctx, e, args[1:]); err != nil {
			return stateutil.WriteErr(e.Stderr, "outcome", err)
		}
		return 0
	case "list":
		if err := runList(e, args[1:]); err != nil {
			return stateutil.WriteErr(e.Stderr, "outcome", err)
		}
		return 0
	default:
		fmt.Fprintf(e.Stderr, "outcome: unknown subcommand %q\n%s\n", args[0], usage)
		return 2
	}
}

func singleFlag(opts map[string][]string, name string) string {
	vals := opts[name]
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}

func validateFlags(opts map[string][]string, allowed map[string]bool, multi map[string]bool) error {
	keys := make([]string, 0, len(opts))
	for k := range opts {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if !allowed[k] {
			return stateutil.CLIFailf("unknown flag %q\n%s", k, usage)
		}
		vals := opts[k]
		if !multi[k] && len(vals) > 1 {
			return stateutil.CLIFailf("duplicate flag %q: may only be passed once", k)
		}
		for _, v := range vals {
			if v == "" {
				return stateutil.CLIFailf("flag %q requires a non-empty value", k)
			}
		}
	}
	return nil
}

func runRecord(ctx context.Context, e guardutil.Env, args []string) error {
	for _, a := range args {
		if a == "--help" || a == "-h" {
			fmt.Fprintln(e.Stdout, usage)
			return nil
		}
	}
	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "outcome record", "", ""); err != nil {
		return err
	}
	allowed := map[string]bool{
		"--merged":        true,
		"--kind":          true,
		"--ref":           true,
		"--summary":       true,
		"--filed-at":      true,
		"--project":       true,
		"--match-finding": true,
		"--flagged":       true,
	}
	pos, opts := cli.ParseFlags(args, allowed)
	if len(pos) > 0 {
		return stateutil.CLIFailf("unexpected positional argument %q\n%s", pos[0], usage)
	}
	if err := validateFlags(opts, allowed, map[string]bool{"--match-finding": true}); err != nil {
		return err
	}
	merged := singleFlag(opts, "--merged")
	kind := singleFlag(opts, "--kind")
	ref := singleFlag(opts, "--ref")
	summary := singleFlag(opts, "--summary")
	if merged == "" || kind == "" || ref == "" || summary == "" {
		return stateutil.CLIFailf("record requires --merged, --kind, --ref, and --summary\n%s", usage)
	}
	filedAt := time.Now().UTC().Truncate(time.Second)
	if raw := singleFlag(opts, "--filed-at"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return stateutil.CLIFailf("invalid --filed-at timestamp %q: must be UTC RFC3339", raw)
		}
		filedAt = t.UTC().Truncate(time.Second)
	}
	tr, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return err
	}
	ch, findings, projRoot, err := outcomefacts.ResolveChange(ctx, e.RepoRoot, e.Environ, tr, merged)
	if err != nil {
		return err
	}
	if projName := singleFlag(opts, "--project"); projName != "" {
		p, ok := tr.Registry.Named(projName)
		if !ok {
			return stateutil.CLIFailf("--project %s is not registered in z-nile/projects.toml", projName)
		}
		projRoot = p.Root
	}
	if !outcomes.WithinWindow(ch.MergedAt, filedAt.Unix()) {
		return stateutil.CLIFailf("filed_at %s is outside the %d-day window after merged_at %s",
			filedAt.Format("2006-01-02T15:04:05Z"),
			outcomes.WindowDays,
			time.Unix(ch.MergedAt, 0).UTC().Format("2006-01-02T15:04:05Z"),
		)
	}
	matched := opts["--match-finding"]
	for _, tok := range matched {
		if !slices.Contains(findings, tok) {
			return stateutil.CLIFailf("--match-finding %q does not match any linked review finding for %s", tok, ch.SHA)
		}
	}
	flagged := len(matched) > 0
	if rawFlagged := singleFlag(opts, "--flagged"); rawFlagged != "" {
		switch rawFlagged {
		case "yes":
			if len(findings) == 0 {
				return stateutil.CLIFailf("flagged=yes refused: commit %s has no linked review findings", ch.SHA)
			}
			flagged = true
		case "no":
			if len(matched) > 0 {
				return stateutil.CLIFailf("--flagged no contradicts --match-finding: omit --flagged or pass --flagged yes")
			}
			flagged = false
		default:
			return stateutil.CLIFailf("invalid --flagged value %q: must be yes or no", rawFlagged)
		}
	}
	existing, _, err := outcomefacts.LoadAll(e.RepoRoot, tr)
	if err != nil {
		return err
	}
	for _, old := range existing {
		if old.Merged == ch.SHA && old.Kind == kind && old.Ref == ref {
			return stateutil.CLIFailf("duplicate outcome row (%s, %s, %s) already recorded across project ledgers", ch.SHA, kind, ref)
		}
	}
	rec := outcomes.Record{
		Merged:   ch.SHA,
		MergedAt: ch.MergedAt,
		FiledAt:  filedAt.Unix(),
		Kind:     kind,
		Ref:      ref,
		Risk:     ch.Risk,
		Approval: ch.Approval,
		Findings: findings,
		Flagged:  flagged,
		Summary:  summary,
	}
	rel, err := outcomefacts.RecordToFile(e.RepoRoot, projRoot, rec)
	if err != nil {
		return err
	}
	shortSHA := ch.SHA
	if len(shortSHA) > 12 {
		shortSHA = shortSHA[:12]
	}
	fmt.Fprintf(e.Stdout, "outcome: recorded %s %s for %s in %s\n", rec.Kind, rec.Ref, shortSHA, rel)
	return nil
}

func runList(e guardutil.Env, args []string) error {
	for _, a := range args {
		if a == "--help" || a == "-h" {
			fmt.Fprintln(e.Stdout, usage)
			return nil
		}
	}
	allowed := map[string]bool{
		"--project": true,
	}
	pos, opts := cli.ParseFlags(args, allowed)
	if len(pos) > 0 {
		return stateutil.CLIFailf("unexpected positional argument %q\n%s", pos[0], usage)
	}
	if err := validateFlags(opts, allowed, nil); err != nil {
		return err
	}
	tr, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return err
	}
	if projName := singleFlag(opts, "--project"); projName != "" {
		p, ok := tr.Registry.Named(projName)
		if !ok {
			return stateutil.CLIFailf("--project %s is not registered in z-nile/projects.toml", projName)
		}
		tr = store.NewTracker(e.RepoRoot, filterRegistry(tr.Registry, p.Root))
	}
	records, _, err := outcomefacts.LoadAll(e.RepoRoot, tr)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		fmt.Fprintln(e.Stdout, "outcomes: none")
		return nil
	}
	fmt.Fprint(e.Stdout, outcomes.Format(records))
	return nil
}

func filterRegistry(reg projects.Registry, root string) projects.Registry {
	var out projects.Registry
	for _, p := range reg.Projects {
		if p.Root == root {
			out.Projects = append(out.Projects, p)
		}
	}
	return out
}
