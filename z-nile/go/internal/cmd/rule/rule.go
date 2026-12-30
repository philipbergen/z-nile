// Package rule implements the human-terminal-only `zn rule` command for publishing a single owner ruling onto origin/main.
package rule

import (
	"context"
	"fmt"
	"strings"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

const usageLine = `usage: rule <issue-id> <finding-ref> --note "<text>"`

var nowUTC = time.Now

func parseArgs(args []string) (id, ref, note string, help bool, err error) {
	var pos []string
	var hasNote bool
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--help" || a == "-h" {
			return "", "", "", true, nil
		}
		if a == "--note" {
			if hasNote {
				return "", "", "", false, fmt.Errorf("duplicate --note flag\n%s", usageLine)
			}
			if i+1 >= len(args) {
				return "", "", "", false, fmt.Errorf("missing value for --note\n%s", usageLine)
			}
			i++
			note = args[i]
			hasNote = true
			continue
		}
		if strings.HasPrefix(a, "--note=") {
			if hasNote {
				return "", "", "", false, fmt.Errorf("duplicate --note flag\n%s", usageLine)
			}
			note = strings.TrimPrefix(a, "--note=")
			hasNote = true
			continue
		}
		if strings.HasPrefix(a, "-") {
			return "", "", "", false, fmt.Errorf("unknown flag %q\n%s", a, usageLine)
		}
		pos = append(pos, a)
	}
	if len(pos) != 2 {
		return "", "", "", false, fmt.Errorf("%s", usageLine)
	}
	id, ref = pos[0], pos[1]
	if !store.IsIssueID(id) {
		return "", "", "", false, fmt.Errorf("invalid issue id %q\n%s", id, usageLine)
	}
	if strings.TrimSpace(ref) == "" {
		return "", "", "", false, fmt.Errorf("empty finding ref\n%s", usageLine)
	}
	if !hasNote {
		return "", "", "", false, fmt.Errorf("missing --note\n%s", usageLine)
	}
	if strings.Contains(note, "\r") || strings.Contains(note, "\n") {
		return "", "", "", false, fmt.Errorf("ruling note must be a single line")
	}
	if strings.TrimSpace(note) == "" {
		return "", "", "", false, fmt.Errorf("ruling note must not be empty")
	}
	return id, ref, strings.TrimSpace(note), false, nil
}

// Run executes `zn rule <issue-id> <finding-ref> --note "<text>"` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	for _, a := range args {
		if a == "--help" || a == "-h" {
			fmt.Fprintln(e.Stdout, usageLine)
			return 0
		}
	}
	hintID := "<issue-id>"
	if len(args) > 0 && store.IsIssueID(args[0]) {
		hintID = args[0]
	}
	hint := fmt.Sprintf(`zn rule %s "<finding-ref>" --note "<text>"`, hintID)
	if err := guardutil.RefuseAgentFor(e, "rule", hintID, hint); err != nil {
		fmt.Fprintln(e.Stderr, err.Error())
		return 1
	}
	id, ref, note, _, perr := parseArgs(args)
	if perr != nil {
		fmt.Fprintf(e.Stderr, "rule: %s\n", perr.Error())
		return 2
	}

	ctx, endSession := gitx.StartSession(ctx)
	defer endSession()

	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		fmt.Fprintf(e.Stderr, "rule: needs an origin remote (PICKMAN_PUBLISH=0 disables it)\n")
		return 1
	}
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return stateutil.WriteErr(e.Stderr, "rule", err)
	}
	if err := stateutil.RefuseInWindow(ctx, e.RepoRoot, e.Environ, "rule", true); err != nil {
		return stateutil.WriteErr(e.Stderr, "rule", err)
	}

	date := nowUTC().UTC().Format("2006-01-02")
	guardOpts := stateutil.GuardOptions(nil)
	guardOpts.ValidateOpenRule = func(_ string, docID, existing, content string) (bool, error) {
		if docID != id {
			return false, nil
		}
		return trackerfmt.ValidateOpenRuleEdit(existing, content)
	}

	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		docPath := stateutil.DocPath(snap.Paths, id)
		if docPath == "" {
			return nil, fmt.Errorf("%s is not on origin/main", id)
		}
		if stateutil.StateOfPath(docPath) != store.StateBacklog {
			return nil, fmt.Errorf("%s is not a backlog issue on origin/main", id)
		}
		if strings.Contains(docPath, "/active/") || strings.Contains(docPath, "/done/") || strings.Contains(docPath, "/retired/") {
			return nil, fmt.Errorf("%s is not a backlog issue on origin/main", id)
		}
		existing, hasDoc, rerr := snap.Read(docPath)
		if rerr != nil {
			return nil, rerr
		}
		if !hasDoc {
			return nil, fmt.Errorf("cannot read %s on origin/main", docPath)
		}
		updated, aerr := trackerfmt.ApplyOpenRule(existing, ref, date, note)
		if aerr != nil {
			return nil, aerr
		}
		return []publish.Change{{Path: docPath, Content: updated}}, nil
	}

	res, err := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: rule %s %s", id, ref)
	}, publish.Options{
		Guard: guardOpts,
		Env:   e.Environ,
	})
	if err != nil {
		fmt.Fprintf(e.Stderr, "rule: %s\n", err.Error())
		return 1
	}
	fmt.Fprintf(e.Stdout, "ruled %s %s on origin/main (%s)\n", id, ref, res.SHA)
	return 0
}
