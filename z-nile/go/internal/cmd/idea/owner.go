package idea

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"znile/internal/agentenv"
	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/ideawork"
	"znile/internal/publish"
	"znile/internal/store"
)

var ownerHex64Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

type ownerExitError struct {
	code int
	msg  string
}

func (e ownerExitError) Error() string { return e.msg }

func ownerErr(code int, format string, args ...any) error {
	return ownerExitError{code: code, msg: fmt.Sprintf(format, args...)}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func refuseOwnerAgent(env guardutil.Env, flagName string) error {
	if cli.EnvLookup(env.Environ, "ZN_DISPATCH") != "" {
		return ownerErr(3, "idea %s is refused while ZN_DISPATCH is set", flagName)
	}
	if cli.EnvLookup(env.Environ, "ZN_APPROVE_SESSION") != "" {
		return ownerErr(3, "idea %s is refused inside a walkthrough session (ZN_APPROVE_SESSION is set)", flagName)
	}
	if marker := agentenv.FirstSet(func(k string) string { return cli.EnvLookup(env.Environ, k) }, agentenv.All()); marker != "" {
		return ownerErr(3, "idea %s is refused inside an agent session (%s is set)", flagName, marker)
	}
	return nil
}

type ownerEditPayload struct {
	Title         *string `json:"title,omitempty"`
	Problem       *string `json:"problem,omitempty"`
	Solution      *string `json:"solution,omitempty"`
	NonGoals      *string `json:"nonGoals,omitempty"`
	Tributary     *string `json:"tributary,omitempty"`
	ScopeDecision string  `json:"scopeDecision,omitempty"`
}

func hasIdeaReview(paths []string, dir string) bool {
	prefix := dir + "/"
	for _, p := range paths {
		if !strings.HasPrefix(p, prefix) {
			continue
		}
		rel := strings.TrimPrefix(p, prefix)
		if !strings.Contains(rel, "/") && strings.HasPrefix(rel, "idea-review-") && strings.HasSuffix(rel, ".md") {
			return true
		}
	}
	return false
}

func validateTributaryAtSnap(snap publish.Snapshot, root, trib string) error {
	if trib == "" {
		return nil
	}
	text, ok, err := snap.Read(root + "/" + query.TributariesFile)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("unknown tributary %q: %s/%s not found", trib, root, query.TributariesFile)
	}
	defs, perr := query.ParseTributaries(text)
	if perr != nil {
		return perr
	}
	for _, d := range defs {
		if d.Name == trib {
			return nil
		}
	}
	return fmt.Errorf("unknown tributary %q in %s/%s", trib, root, query.TributariesFile)
}

func runOwnerEdit(ctx context.Context, env guardutil.Env, pos []string, opts map[string][]string) error {
	if err := refuseOwnerAgent(env, "--owner-edit"); err != nil {
		return err
	}
	if len(pos) != 1 || !issueRe.MatchString(pos[0]) {
		return ownerErr(2, "usage: idea --owner-edit <id> --hash <64-hex> [--edit-json-stdin]")
	}
	id := pos[0]
	hash := ""
	if vals := opts["--hash"]; len(vals) > 0 {
		hash = strings.TrimSpace(vals[0])
	}
	if !ownerHex64Re.MatchString(hash) {
		return ownerErr(2, "invalid --hash: must be a 64-character lowercase hex digest")
	}
	var payload ownerEditPayload
	raw, rerr := io.ReadAll(io.LimitReader(env.Stdin, 64<<10))
	if rerr != nil {
		return ownerErr(2, "cannot read edit payload from stdin: %s", rerr)
	}
	if len(strings.TrimSpace(string(raw))) > 0 {
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&payload); err != nil {
			return ownerErr(2, "invalid edit JSON: %s", err)
		}
	}
	in := ideawork.EditInput{
		ScopeDecision: payload.ScopeDecision,
		Today:         stateutil.TodayLocal(),
	}
	if payload.Title != nil {
		in.HasTitle, in.Title = true, *payload.Title
	}
	if payload.Problem != nil {
		in.HasProblem, in.Problem = true, *payload.Problem
	}
	if payload.Solution != nil {
		in.HasSolution, in.Solution = true, *payload.Solution
	}
	if payload.NonGoals != nil {
		in.HasNonGoals, in.NonGoals = true, *payload.NonGoals
	}
	if payload.Tributary != nil {
		in.HasTributary, in.Tributary = true, *payload.Tributary
	}

	pub := stateutil.Publishing(ctx, env.RepoRoot, env.Environ, env.Stderr)
	if !pub {
		return ownerErr(3, "idea --owner-edit needs publishing: an origin, and PICKMAN_PUBLISH not 0")
	}
	if err := stateutil.RefuseStale(ctx, env.RepoRoot, env.Environ, pub); err != nil {
		return ownerErr(3, "%s", err.Error())
	}
	if err := stateutil.RefuseInWindow(ctx, env.RepoRoot, env.Environ, "idea --owner-edit", pub); err != nil {
		return ownerErr(3, "%s", err.Error())
	}

	var outHash, outScopeLine string
	var outScopeChanged bool
	var exitCode int

	guard := stateutil.GuardOptions(nil)
	guard.ValidateIdeaDoc = func(_ string, docID, existing, content string) (bool, error) {
		if docID != id {
			return false, nil
		}
		if err := ideawork.ValidatePublishIdeaDoc(existing, content); err != nil {
			return true, err
		}
		return true, nil
	}

	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		docPath := stateutil.DocPath(snap.Paths, id)
		if docPath == "" {
			exitCode = 3
			return nil, fmt.Errorf("%s is not on origin/main", id)
		}
		if stateutil.StateOfPath(docPath) != store.StateBacklog {
			exitCode = 3
			return nil, fmt.Errorf("%s is not in the backlog on origin/main", id)
		}
		_, rel, root, ok := publish.ItemPath(docPath)
		if !ok {
			exitCode = 3
			return nil, fmt.Errorf("invalid tracker path %s", docPath)
		}
		existing, hasDoc, rerr := snap.Read(docPath)
		if rerr != nil || !hasDoc {
			exitCode = 3
			return nil, fmt.Errorf("cannot read %s on origin/main", docPath)
		}
		if sha256Hex(existing) != hash {
			exitCode = 3
			return nil, fmt.Errorf("hash mismatch for %s: reload the item before editing", id)
		}
		if in.HasTributary {
			if verr := validateTributaryAtSnap(snap, root, strings.TrimSpace(in.Tributary)); verr != nil {
				exitCode = 2
				return nil, verr
			}
		}
		itemDir := docPath[:len(docPath)-len(rel)-1]
		fm := cli.LenientFront(existing)
		captured := ideawork.IsCaptured(fm["idea"], hasIdeaReview(snap.Paths, itemDir))
		res, eerr := ideawork.ApplyIdeaEdit(existing, captured, in)
		if eerr != nil {
			if errors.Is(eerr, ideawork.ErrStateConflict) {
				exitCode = 3
			} else {
				exitCode = 2
			}
			return nil, eerr
		}
		if err := ideawork.ValidatePublishIdeaDoc(existing, res.Content); err != nil {
			exitCode = 2
			return nil, err
		}
		outHash = sha256Hex(res.Content)
		outScopeChanged = res.ScopeChanged
		outScopeLine = res.ScopeLine
		return []publish.Change{{Path: docPath, Content: res.Content}}, nil
	}

	_, perr := stateutil.PublishCommit(ctx, env, build, func() string {
		return fmt.Sprintf("tracker: edit idea %s", id)
	}, publish.Options{
		Guard: guard,
		Env:   env.Environ,
	})
	if perr != nil {
		if exitCode == 0 {
			exitCode = 3
		}
		return ownerErr(exitCode, "%s", perr.Error())
	}
	if stateutil.InMain(ctx, env) {
		if _, pullErr := stateutil.PullMain(ctx, env); pullErr != nil {
			fmt.Fprintf(env.Stderr, "warning: main checkout not fast-forwarded (%s)\n", pullErr)
		}
	}
	if err := board.RefreshThemesAndUnits(ctx, env, env.RepoRoot); err != nil {
		fmt.Fprintf(env.Stderr, "warning: theme facts not refreshed (%s)\n", err)
	}
	stateutil.LiveFactsPoke(ctx, env, "themes")
	resp := map[string]any{
		"ok":           true,
		"id":           id,
		"hash":         outHash,
		"scopeChanged": outScopeChanged,
		"scopeLine":    outScopeLine,
	}
	b, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	fmt.Fprintln(env.Stdout, string(b))
	return nil
}

func runOwnerChallenge(ctx context.Context, env guardutil.Env, pos []string, opts map[string][]string) error {
	if err := refuseOwnerAgent(env, "--owner-challenge"); err != nil {
		return err
	}
	if len(pos) != 1 || !issueRe.MatchString(pos[0]) {
		return ownerErr(2, "usage: idea --owner-challenge <id> --hash <64-hex>")
	}
	id := pos[0]
	hash := ""
	if vals := opts["--hash"]; len(vals) > 0 {
		hash = strings.TrimSpace(vals[0])
	}
	if !ownerHex64Re.MatchString(hash) {
		return ownerErr(2, "invalid --hash: must be a 64-character lowercase hex digest")
	}

	pub := stateutil.Publishing(ctx, env.RepoRoot, env.Environ, env.Stderr)
	if !pub {
		return ownerErr(3, "idea --owner-challenge needs publishing: an origin, and PICKMAN_PUBLISH not 0")
	}
	if err := stateutil.RefuseStale(ctx, env.RepoRoot, env.Environ, pub); err != nil {
		return ownerErr(3, "%s", err.Error())
	}
	if err := stateutil.RefuseInWindow(ctx, env.RepoRoot, env.Environ, "idea --owner-challenge", pub); err != nil {
		return ownerErr(3, "%s", err.Error())
	}

	var outHash string
	var exitCode int

	guard := stateutil.GuardOptions(nil)
	guard.ValidateIdeaDoc = func(_ string, docID, existing, content string) (bool, error) {
		if docID != id {
			return false, nil
		}
		if err := ideawork.ValidatePublishIdeaDoc(existing, content); err != nil {
			return true, err
		}
		return true, nil
	}

	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		docPath := stateutil.DocPath(snap.Paths, id)
		if docPath == "" {
			exitCode = 3
			return nil, fmt.Errorf("%s is not on origin/main", id)
		}
		if stateutil.StateOfPath(docPath) != store.StateBacklog {
			exitCode = 3
			return nil, fmt.Errorf("%s is not in the backlog on origin/main", id)
		}
		existing, hasDoc, rerr := snap.Read(docPath)
		if rerr != nil || !hasDoc {
			exitCode = 3
			return nil, fmt.Errorf("cannot read %s on origin/main", docPath)
		}
		if sha256Hex(existing) != hash {
			exitCode = 3
			return nil, fmt.Errorf("hash mismatch for %s: reload the item before re-challenging", id)
		}
		next, cerr := ideawork.ApplyIdeaChallenge(existing)
		if cerr != nil {
			if errors.Is(cerr, ideawork.ErrStateConflict) {
				exitCode = 3
			} else {
				exitCode = 2
			}
			return nil, cerr
		}
		if err := ideawork.ValidatePublishIdeaDoc(existing, next); err != nil {
			exitCode = 2
			return nil, err
		}
		outHash = sha256Hex(next)
		return []publish.Change{{Path: docPath, Content: next}}, nil
	}

	_, perr := stateutil.PublishCommit(ctx, env, build, func() string {
		return fmt.Sprintf("tracker: queue idea %s", id)
	}, publish.Options{
		Guard: guard,
		Env:   env.Environ,
	})
	if perr != nil {
		var oe ownerExitError
		if errors.As(perr, &oe) {
			return oe
		}
		if exitCode == 0 {
			exitCode = 3
		}
		return ownerErr(exitCode, "%s", perr.Error())
	}
	if stateutil.InMain(ctx, env) {
		if _, pullErr := stateutil.PullMain(ctx, env); pullErr != nil {
			fmt.Fprintf(env.Stderr, "warning: main checkout not fast-forwarded (%s)\n", pullErr)
		}
	}
	if err := board.RefreshThemesAndUnits(ctx, env, env.RepoRoot); err != nil {
		fmt.Fprintf(env.Stderr, "warning: theme facts not refreshed (%s)\n", err)
	}
	stateutil.LiveFactsPoke(ctx, env, "themes")
	resp := map[string]any{
		"ok":   true,
		"id":   id,
		"hash": outHash,
		"idea": "queued",
	}
	b, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	fmt.Fprintln(env.Stdout, string(b))
	return nil
}
