// Package release implements the tracker CLI `release` command (giving back a rafting claim on refs/zn/state/status).
package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"znile/internal/agentenv"
	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/stop"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/statebus"
	"znile/internal/store"
)

type exitCodeError struct {
	code int
	msg  string
}

func (e exitCodeError) Error() string { return e.msg }

// Run executes `zn release <R-id> [--force]` or `zn release <id> --owner-release` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	if cli.WantsHelp(args) {
		fmt.Fprintln(e.Stdout, "usage: zn release <R-id> [--force]")
		return 0
	}
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	pos, opts := cli.ParseFlags(args, nil)
	var err error
	if len(opts["--owner-release"]) > 0 {
		err = runOwnerRelease(ctx, e, pos)
	} else {
		err = run(ctx, e, pos, opts)
	}
	if err != nil {
		var ee exitCodeError
		if errors.As(err, &ee) {
			if ee.msg != "" {
				fmt.Fprintln(e.Stderr, ee.msg)
			}
			return ee.code
		}
		return stateutil.WriteErr(e.Stderr, "release", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) < 1 || !store.IsRaftID(pos[0]) {
		return stateutil.CLIFail("usage: release <R-id> [--force]")
	}
	raftID := pos[0]
	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "release", "", ""); err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return stateutil.CLIFail("release needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	}
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return err
	}

	paths, roots, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return err
	}
	_, blobs, _, err := stateutil.OriginTreeWithBlobs(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	rp := stateutil.DocPath(paths, raftID)
	if rp == "" {
		return stateutil.CLIFailf("%s is not on origin/main", raftID)
	}
	shown, stderr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+rp)
	if gerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git show origin/main:%s: %s", rp, strings.TrimSpace(stderr)))
	}
	busRecs, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false)
	_, value, _ := stateutil.EffectiveStatusOverlayFor(cli.LenientFront(shown), string(stateutil.StateOfPath(rp)), blobs[rp], busRecs, raftID)
	if !strings.HasPrefix(value, "preparing-") {
		label := value
		if label == "" {
			label = "none"
		}
		return stateutil.CLIFailf("%s has no rafting claim on origin/main (status: %s)", raftID, label)
	}
	mine := stateutil.RememberedClaim(e.RepoRoot, raftID)
	force := len(opts["--force"]) > 0
	if mine != value && !force {
		return stateutil.CLIFailf("%s's claim %s is not this checkout's: give back only your own claim (--force when the user says it is abandoned)", raftID, value)
	}

	type target struct {
		id    string
		path  string
		value string
	}
	wantedMap := make(map[string]target)
	// Carriers on origin/main (legacy preparing-... stamps).
	carriers, cerr := stateutil.StampCarriers(ctx, e.RepoRoot, e.Environ, value, "", roots)
	if cerr != nil {
		return stateutil.CLIFailf("release: cannot list what carries %s: %s", value, cerr.Error())
	}
	for _, p := range carriers {
		if id, rel, _, ok := publish.ItemPath(p); ok && rel == id+".md" {
			wantedMap[id] = target{id: id, path: p, value: value}
		}
	}
	// Carriers on refs/zn/state/status.
	for id, rec := range busRecs {
		if rec.Stamp == value {
			if p := stateutil.DocPath(paths, id); p != "" {
				wantedMap[id] = target{id: id, path: p, value: value}
			}
		}
	}

	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raftItem, err := tracker.Find(raftID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if raftItem != nil {
		names := make(map[string]bool)
		rfm, rerr := tracker.ReadFront(raftItem.Doc)
		if rerr != nil {
			return stateutil.EngineErr(rerr)
		}
		issuesVal, _ := rfm.Get("issues")
		for _, id := range frontmatter.IDList(issuesVal) {
			names[id] = true
		}
		members, merr := tracker.Members(raftID)
		if merr != nil {
			return stateutil.EngineErr(merr)
		}
		for _, m := range members {
			names[m.ID] = true
		}
		for _, id := range guardutil.SortedKeys(names) {
			mineIssue := stateutil.RememberedClaim(e.RepoRoot, id)
			if mineIssue != "" && mineIssue != value {
				if p := stateutil.DocPath(paths, id); p != "" {
					wantedMap[id] = target{id: id, path: p, value: mineIssue}
				}
			}
		}
	}

	wantedIDs := make([]string, 0, len(wantedMap))
	for id := range wantedMap {
		wantedIDs = append(wantedIDs, id)
	}
	sort.Slice(wantedIDs, func(i, j int) bool {
		return wantedMap[wantedIDs[i]].path < wantedMap[wantedIDs[j]].path
	})

	// Pre-read origin/main docs for all wanted targets.
	targetDocs := make(map[string]map[string]string, len(wantedIDs))
	for _, id := range wantedIDs {
		p := wantedMap[id].path
		text, _, scode, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
		if serr == nil && scode == 0 {
			targetDocs[id] = cli.LenientFront(text)
		}
	}

	var done []string
	bus := stateutil.NewBus(e)
	_, berr := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		done = nil
		next := make(map[string]statebus.StatusRecord, len(cur)+len(wantedIDs))
		for k, v := range cur {
			next[k] = v
		}
		nowSec := float64(time.Now().UnixMilli()) / 1000.0
		changed := 0
		for _, id := range wantedIDs {
			w := wantedMap[id]
			if stateutil.StateOfPath(w.path) != store.StateBacklog {
				continue
			}
			fm, ok := targetDocs[id]
			if !ok {
				continue
			}
			_, curStamp, _ := stateutil.EffectiveStatusOverlayFor(fm, string(store.StateBacklog), blobs[w.path], cur, id)
			if curStamp != w.value {
				continue
			}
			to := "new"
			if fm["design"] == "ready" {
				to = "prepared"
			}
			stamp, serr := cli.CryptoStamp(to)
			if serr != nil {
				return nil, "", serr
			}
			next[id] = statebus.StatusRecord{
				Version:     1,
				ID:          id,
				State:       to,
				Stamp:       stamp,
				BaseDocBlob: blobs[w.path],
				UpdatedAt:   nowSec,
				Actor:       "release",
				Via:         "release",
				Unblocked:   cur[id].Unblocked,
			}
			done = append(done, fmt.Sprintf("%s (%s)", id, to))
			changed++
		}
		if changed == 0 {
			return nil, "", fmt.Errorf("%s: nothing on origin/main carries %s", raftID, value)
		}
		return next, fmt.Sprintf("tracker: release %s", raftID), nil
	})
	if berr != nil {
		return stateutil.CLIFailf("release: %s", berr.Error())
	}
	for _, d := range done {
		id, _, _ := strings.Cut(d, " ")
		stateutil.RemoveClaim(e.RepoRoot, id)
	}
	stateutil.LivePoke(ctx, e, fmt.Sprintf("tracker: %s release", raftID), "")
	fmt.Fprintf(e.Stdout, "released %s\n", strings.Join(done, ", "))
	fmt.Fprintln(e.Stdout, "this branch's own rafting commits are left as they are: reset it to origin/main or remove the worktree")
	return nil
}

func refreshOwnerFacts(ctx context.Context, e guardutil.Env) {
	if mainRoot, err := cli.MainRoot(ctx, e.RepoRoot, e.Environ); err == nil && mainRoot != "" {
		_ = board.RefreshThemesAndUnits(ctx, e, mainRoot)
	}
}

func printOwnerReleaseJSON(e guardutil.Env, action, id, summary string) {
	raw, _ := json.Marshal(map[string]string{
		"action":  action,
		"id":      id,
		"summary": summary,
	})
	fmt.Fprintln(e.Stdout, string(raw))
}

func runOwnerRelease(ctx context.Context, e guardutil.Env, pos []string) error {
	for _, k := range agentenv.All() {
		if v := cli.EnvLookup(e.Environ, k); v != "" {
			return exitCodeError{code: 2, msg: fmt.Sprintf("release --owner-release refused: agent environment variable %s is set", k)}
		}
	}
	if len(pos) != 1 || (!store.IsIssueID(pos[0]) && !store.IsRaftID(pos[0])) {
		return exitCodeError{code: 2, msg: "usage: release <issue-id|R-id> --owner-release"}
	}
	id := pos[0]
	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return exitCodeError{code: 2, msg: "release --owner-release needs an origin remote (PICKMAN_PUBLISH=0 disables it)"}
	}
	_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin", "main")
	paths, roots, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return err
	}
	_, blobs, _, err := stateutil.OriginTreeWithBlobs(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	docPath := stateutil.DocPath(paths, id)
	if docPath == "" {
		return exitCodeError{code: 3, msg: fmt.Sprintf("%s is not on origin/main", id)}
	}
	st := stateutil.StateOfPath(docPath)
	if st == store.StateDone {
		return exitCodeError{code: 3, msg: fmt.Sprintf("%s is done and cannot be released", id)}
	}
	shown, stderr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+docPath)
	if gerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git show origin/main:%s: %s", docPath, strings.TrimSpace(stderr)))
	}
	fm := cli.LenientFront(shown)
	busRecs, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false)
	effState, effStamp, _ := stateutil.EffectiveStatusOverlayFor(fm, string(st), blobs[docPath], busRecs, id)
	if strings.HasPrefix(effState, "closed") || strings.HasPrefix(effStamp, "closed") {
		return exitCodeError{code: 3, msg: fmt.Sprintf("%s is closed and cannot be released", id)}
	}

	// Active raft or active orphan issue -> delegate in-process to stop.Run.
	if st == store.StateActive {
		action := "stop-issue"
		if store.IsRaftID(id) {
			action = "stop-raft"
		}
		if rc := stop.Run(ctx, e, []string{id}); rc != 0 {
			return exitCodeError{code: 3, msg: fmt.Sprintf("stop %s failed (exit %d)", id, rc)}
		}
		refreshOwnerFacts(ctx, e)
		stateutil.LivePoke(ctx, e, fmt.Sprintf("tracker: %s release", id), "")
		printOwnerReleaseJSON(e, action, id, fmt.Sprintf("stopped %s back to backlog", id))
		return nil
	}

	if !strings.HasPrefix(effStamp, "preparing-") {
		label := effStamp
		if label == "" {
			label = "none"
		}
		return exitCodeError{code: 3, msg: fmt.Sprintf("%s has no preparing or active claim (status: %s)", id, label)}
	}

	// Backlog preparing issue -> status new + unblocked provenance.
	if store.IsIssueID(id) {
		who := "owner"
		if name, _, nc, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "config", "user.name"); nc == 0 && strings.TrimSpace(name) != "" {
			who = strings.TrimSpace(name)
		}
		actor := stateutil.ProvenanceHuman(who)
		bus := stateutil.NewBus(e)
		if _, berr := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
			next := make(map[string]statebus.StatusRecord, len(cur)+1)
			for k, v := range cur {
				next[k] = v
			}
			_, curStamp, _ := stateutil.EffectiveStatusOverlayFor(fm, string(store.StateBacklog), blobs[docPath], cur, id)
			if !strings.HasPrefix(curStamp, "preparing-") {
				return nil, "", fmt.Errorf("%s is no longer preparing (status: %s)", id, curStamp)
			}
			stamp, serr := cli.CryptoStamp("new")
			if serr != nil {
				return nil, "", serr
			}
			next[id] = statebus.StatusRecord{
				Version:     1,
				ID:          id,
				State:       "new",
				Stamp:       stamp,
				BaseDocBlob: blobs[docPath],
				UpdatedAt:   float64(time.Now().UnixMilli()) / 1000.0,
				Actor:       actor,
				Via:         "owner-release",
				Unblocked:   cur[id].Unblocked,
			}
			return next, fmt.Sprintf("tracker: owner release %s", id), nil
		}); berr != nil {
			return exitCodeError{code: 3, msg: fmt.Sprintf("release --owner-release %s: %s", id, berr.Error())}
		}
		// Append unblocked row to provenance.md on origin/main.
		buildProv := func(snap publish.Snapshot) ([]publish.Change, error) {
			doc := stateutil.DocPath(snap.Paths, id)
			if doc == "" {
				return nil, fmt.Errorf("%s is not on origin/main", id)
			}
			rec := doc[:strings.LastIndexByte(doc, '/')+1] + "provenance.md"
			existing, hasExisting, rerr := snap.Read(rec)
			if rerr != nil {
				existing, hasExisting = "", false
			}
			text, perr := stateutil.RecordProvenance(existing, hasExisting, id, "unblocked", actor, "via=owner-release", stateutil.NowProvenanceUTC())
			if perr != nil {
				return nil, perr
			}
			return []publish.Change{{Path: rec, Content: text}}, nil
		}
		if _, perr := stateutil.PublishCommit(ctx, e, buildProv, func() string {
			return fmt.Sprintf("tracker: %s record unblocked", id)
		}, publish.Options{
			Guard: stateutil.GuardOptions(nil),
			Env:   e.Environ,
		}); perr != nil {
			return exitCodeError{code: 3, msg: fmt.Sprintf("release --owner-release %s provenance: %s", id, perr.Error())}
		}
		_ = stateutil.MergeOrigin(ctx, e.RepoRoot, e.Environ)
		stateutil.RemoveClaim(e.RepoRoot, id)
		refreshOwnerFacts(ctx, e)
		stateutil.LivePoke(ctx, e, fmt.Sprintf("tracker: %s release", id), "")
		printOwnerReleaseJSON(e, "status-new", id, fmt.Sprintf("released %s back to new", id))
		return nil
	}

	// Backlog preparing raft -> release all carriers of effStamp via refs/zn/state/status CAS.
	type target struct {
		id    string
		path  string
		value string
	}
	wantedMap := make(map[string]target)
	if carriers, cerr := stateutil.StampCarriers(ctx, e.RepoRoot, e.Environ, effStamp, "", roots); cerr == nil {
		for _, p := range carriers {
			if cid, rel, _, ok := publish.ItemPath(p); ok && rel == cid+".md" {
				wantedMap[cid] = target{id: cid, path: p, value: effStamp}
			}
		}
	}
	for cid, rec := range busRecs {
		if rec.Stamp == effStamp {
			if p := stateutil.DocPath(paths, cid); p != "" {
				wantedMap[cid] = target{id: cid, path: p, value: effStamp}
			}
		}
	}
	wantedMap[id] = target{id: id, path: docPath, value: effStamp}

	wantedIDs := make([]string, 0, len(wantedMap))
	for cid := range wantedMap {
		wantedIDs = append(wantedIDs, cid)
	}
	sort.Slice(wantedIDs, func(i, j int) bool {
		return wantedMap[wantedIDs[i]].path < wantedMap[wantedIDs[j]].path
	})
	targetDocs := make(map[string]map[string]string, len(wantedIDs))
	for _, cid := range wantedIDs {
		p := wantedMap[cid].path
		text, _, scode, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
		if serr == nil && scode == 0 {
			targetDocs[cid] = cli.LenientFront(text)
		}
	}
	var done []string
	bus := stateutil.NewBus(e)
	if _, berr := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		done = nil
		next := make(map[string]statebus.StatusRecord, len(cur)+len(wantedIDs))
		for k, v := range cur {
			next[k] = v
		}
		nowSec := float64(time.Now().UnixMilli()) / 1000.0
		changed := 0
		for _, cid := range wantedIDs {
			w := wantedMap[cid]
			if stateutil.StateOfPath(w.path) != store.StateBacklog {
				continue
			}
			tfm, ok := targetDocs[cid]
			if !ok {
				continue
			}
			_, curStamp, _ := stateutil.EffectiveStatusOverlayFor(tfm, string(store.StateBacklog), blobs[w.path], cur, cid)
			if curStamp != w.value {
				continue
			}
			to := "new"
			if tfm["design"] == "ready" {
				to = "prepared"
			}
			stamp, serr := cli.CryptoStamp(to)
			if serr != nil {
				return nil, "", serr
			}
			next[cid] = statebus.StatusRecord{
				Version:     1,
				ID:          cid,
				State:       to,
				Stamp:       stamp,
				BaseDocBlob: blobs[w.path],
				UpdatedAt:   nowSec,
				Actor:       "owner-release",
				Via:         "owner-release",
				Unblocked:   cur[cid].Unblocked,
			}
			done = append(done, fmt.Sprintf("%s (%s)", cid, to))
			changed++
		}
		if changed == 0 {
			return nil, "", fmt.Errorf("%s: nothing carries %s", id, effStamp)
		}
		return next, fmt.Sprintf("tracker: owner release %s", id), nil
	}); berr != nil {
		return exitCodeError{code: 3, msg: fmt.Sprintf("release --owner-release %s: %s", id, berr.Error())}
	}
	for _, d := range done {
		cid, _, _ := strings.Cut(d, " ")
		stateutil.RemoveClaim(e.RepoRoot, cid)
	}
	refreshOwnerFacts(ctx, e)
	stateutil.LivePoke(ctx, e, fmt.Sprintf("tracker: %s release", id), "")
	printOwnerReleaseJSON(e, "release-raft", id, fmt.Sprintf("released %s", strings.Join(done, ", ")))
	return nil
}
