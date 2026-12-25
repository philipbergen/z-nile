// Package decision implements the tracker CLI `decision` command (`add|none|show|check`).
package decision

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/decisions"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

const decisionUsage = `usage: decision <add|none|show|check> <issue-id> [options]
  add <issue-id> --stage idea|design|implementation --title <text> --trigger choice|guess|assumption --choice <text> --alternatives <text> --pros <text> --cons <text> [--ref none|G1[,G2...]] [--staged]
  none <issue-id> [--staged]
  show <issue-id> [--json]
  check <issue-id>`

type showPayload struct {
	ID      string            `json:"id"`
	None    bool              `json:"none"`
	Entries []decisions.Entry `json:"entries"`
}

// Run executes `zn decision <add|none|show|check> ...` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx)
	defer endSession()
	e := env.Normalized()
	if len(args) == 0 {
		fmt.Fprintln(e.Stderr, decisionUsage)
		return 1
	}
	if args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(e.Stdout, decisionUsage)
		return 0
	}
	sub, rest := args[0], args[1:]
	var err error
	switch sub {
	case "add":
		err = runAdd(ctx, e, rest)
	case "none":
		err = runNone(ctx, e, rest)
	case "show":
		err = runShow(ctx, e, rest)
	case "check":
		err = runCheck(ctx, e, rest)
	default:
		err = stateutil.CLIFailf("%s (unknown subcommand %q)", decisionUsage, sub)
	}
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "decision", err)
	}
	return 0
}

func lastFlag(opts map[string][]string, name string) string {
	vals := opts[name]
	if len(vals) == 0 {
		return ""
	}
	return vals[len(vals)-1]
}

func resolveIssue(ctx context.Context, e guardutil.Env, id string, mutate bool, requireStaged bool) (base string, item *store.Item, staged bool, err error) {
	if !store.IsIssueID(id) {
		return "", nil, false, stateutil.CLIFailf("%s is not an issue ID (raft IDs are not supported)", id)
	}
	st, isStaged, serr := stateutil.FindStaged(ctx, e, id)
	if serr != nil {
		return "", nil, false, serr
	}
	if !isStaged && requireStaged {
		return "", nil, false, stateutil.CLIFailf("%s has no stage: open one with ./zn stage %s", id, id)
	}
	if mutate && !isStaged {
		if rerr := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "decision", "", ""); rerr != nil {
			return "", nil, false, stateutil.CLIFail(rerr.Error())
		}
	}
	base = e.RepoRoot
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return "", nil, false, stateutil.EngineErr(err)
	}
	if isStaged {
		base = st.Dir
		tracker = store.NewTracker(base, tracker.Registry)
	}
	item, err = tracker.Find(id)
	if err != nil {
		return "", nil, false, stateutil.EngineErr(err)
	}
	if item == nil {
		return "", nil, false, stateutil.CLIFailf("%s is not an issue in this checkout", id)
	}
	if mutate && item.State == store.StateDone {
		return "", nil, false, stateutil.CLIFailf("%s is done: cannot modify decisions.md", id)
	}
	return base, item, isStaged, nil
}

func verifyGuessRefs(base string, item *store.Item, refRaw string) error {
	refs, err := decisions.ParseRefList(refRaw)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if len(refs) == 0 {
		return nil
	}
	guessRel := item.Dir + "/" + trackerfmt.GuessesFile
	guessAbs := filepath.Join(base, filepath.FromSlash(guessRel))
	raw, rerr := os.ReadFile(guessAbs)
	if rerr != nil {
		return stateutil.CLIFailf("%s: cannot read guesses.md to verify --ref %s", guessRel, strings.Join(refs, ", "))
	}
	guesses, perr := trackerfmt.ParseGuesses(string(raw))
	if perr != nil {
		return stateutil.CLIFailf("%s: invalid guesses.md: %s", guessRel, perr.Error())
	}
	known := make(map[string]bool, len(guesses))
	for _, g := range guesses {
		known[g.ID] = true
	}
	for _, ref := range refs {
		if !known[ref] {
			return stateutil.CLIFailf("%s: unknown guess ref %s (not found in %s)", item.ID, ref, guessRel)
		}
	}
	return nil
}

func readOptional(absPath string) (string, error) {
	raw, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", stateutil.EngineErr(err)
	}
	return string(raw), nil
}

func runAdd(ctx context.Context, e guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, map[string]bool{"--staged": false})
	allowed := map[string]bool{
		"--stage": true, "--title": true, "--trigger": true,
		"--choice": true, "--alternatives": true, "--pros": true,
		"--cons": true, "--ref": true, "--staged": true,
	}
	for _, k := range guardutil.SortedKeys(opts) {
		if !allowed[k] {
			return stateutil.CLIFailf("%s (unknown option %s)", decisionUsage, k)
		}
	}
	if len(pos) != 1 {
		return stateutil.CLIFail(decisionUsage)
	}
	for _, req := range []string{"--stage", "--title", "--trigger", "--choice", "--alternatives", "--pros", "--cons"} {
		if strings.TrimSpace(lastFlag(opts, req)) == "" {
			return stateutil.CLIFailf("decision add: missing required flag %s", req)
		}
	}
	id := pos[0]
	base, item, _, err := resolveIssue(ctx, e, id, true, len(opts["--staged"]) > 0)
	if err != nil {
		return err
	}
	ref := lastFlag(opts, "--ref")
	if strings.TrimSpace(ref) == "" {
		ref = "none"
	}
	if err := verifyGuessRefs(base, item, ref); err != nil {
		return err
	}
	relPath := item.Dir + "/" + decisions.FileName
	absPath := filepath.Join(base, filepath.FromSlash(relPath))
	existing, rerr := readOptional(absPath)
	if rerr != nil {
		return rerr
	}
	text, newID, aerr := decisions.Append(
		existing,
		lastFlag(opts, "--stage"),
		stateutil.TodayUTC(),
		lastFlag(opts, "--title"),
		lastFlag(opts, "--trigger"),
		lastFlag(opts, "--choice"),
		lastFlag(opts, "--alternatives"),
		lastFlag(opts, "--pros"),
		lastFlag(opts, "--cons"),
		ref,
	)
	if aerr != nil {
		return stateutil.CLIFailf("%s: %s", relPath, aerr.Error())
	}
	if err := fsx.ReplaceFile(absPath, []byte(text), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintf(e.Stdout, "%s: recorded %s in %s\n", id, newID, relPath)
	return nil
}

func runNone(ctx context.Context, e guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, map[string]bool{"--staged": false})
	for _, k := range guardutil.SortedKeys(opts) {
		if k != "--staged" {
			return stateutil.CLIFailf("%s (unknown option %s)", decisionUsage, k)
		}
	}
	if len(pos) != 1 {
		return stateutil.CLIFail(decisionUsage)
	}
	id := pos[0]
	base, item, _, err := resolveIssue(ctx, e, id, true, len(opts["--staged"]) > 0)
	if err != nil {
		return err
	}
	relPath := item.Dir + "/" + decisions.FileName
	absPath := filepath.Join(base, filepath.FromSlash(relPath))
	existing, rerr := readOptional(absPath)
	if rerr != nil {
		return rerr
	}
	text, merr := decisions.MarkNone(existing)
	if merr != nil {
		return stateutil.CLIFailf("%s: %s", relPath, merr.Error())
	}
	if err := fsx.ReplaceFile(absPath, []byte(text), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintf(e.Stdout, "%s: marked no interesting choices in %s\n", id, relPath)
	return nil
}

func readAndParse(base string, item *store.Item) (relPath string, doc decisions.Document, err error) {
	relPath = item.Dir + "/" + decisions.FileName
	absPath := filepath.Join(base, filepath.FromSlash(relPath))
	raw, rerr := os.ReadFile(absPath)
	if rerr != nil {
		if os.IsNotExist(rerr) {
			return relPath, decisions.Document{}, stateutil.CLIFailf("%s: no decisions.md", relPath)
		}
		return relPath, decisions.Document{}, stateutil.EngineErr(rerr)
	}
	doc, probs := decisions.Parse(string(raw))
	if len(probs) > 0 {
		return relPath, decisions.Document{}, stateutil.CLIFailf("%s: %s", relPath, strings.Join(probs, "; "))
	}
	if doc.Entries == nil {
		doc.Entries = []decisions.Entry{}
	}
	return relPath, doc, nil
}

func runShow(ctx context.Context, e guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, map[string]bool{"--json": false})
	for _, k := range guardutil.SortedKeys(opts) {
		if k != "--json" {
			return stateutil.CLIFailf("%s (unknown option %s)", decisionUsage, k)
		}
	}
	if len(pos) != 1 {
		return stateutil.CLIFail(decisionUsage)
	}
	id := pos[0]
	base, item, _, err := resolveIssue(ctx, e, id, false, false)
	if err != nil {
		return err
	}
	_, doc, err := readAndParse(base, item)
	if err != nil {
		return err
	}
	if len(opts["--json"]) > 0 {
		payload := showPayload{
			ID:      id,
			None:    doc.None,
			Entries: doc.Entries,
		}
		b, merr := json.MarshalIndent(payload, "", "  ")
		if merr != nil {
			return stateutil.EngineErr(merr)
		}
		fmt.Fprintln(e.Stdout, string(b))
		return nil
	}
	fmt.Fprint(e.Stdout, decisions.Render(doc))
	return nil
}

func runCheck(ctx context.Context, e guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, map[string]bool{})
	if len(opts) > 0 || len(pos) != 1 {
		return stateutil.CLIFail(decisionUsage)
	}
	id := pos[0]
	base, item, _, err := resolveIssue(ctx, e, id, false, false)
	if err != nil {
		return err
	}
	_, doc, err := readAndParse(base, item)
	if err != nil {
		return err
	}
	if doc.None {
		fmt.Fprintf(e.Stdout, "%s: ok (no interesting choices)\n", id)
		return nil
	}
	fmt.Fprintf(e.Stdout, "%s: ok (%d decisions)\n", id, len(doc.Entries))
	return nil
}
