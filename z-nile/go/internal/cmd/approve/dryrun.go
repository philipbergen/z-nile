package approve

import (
	"context"
	"fmt"
	"os"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/explain"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/explainer"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

type dryRunPlan struct {
	id          string
	action      string // "approve" | "publish" | "none"
	place       string
	hash        string
	notes       []string
	summary     []string
	alreadyLine string
}

type dryRunCandidate struct {
	id      string
	main    *Copy
	seen    []Seen
	choice  *Choice
	hereTop bool
	err     error
}

// formatDryRunCommands formats the exact runnable command line(s) for a passing dry-run batch.
func formatDryRunCommands(plans []dryRunPlan) []string {
	var approveIDs, publishIDs []string
	for _, p := range plans {
		switch p.action {
		case "approve":
			approveIDs = append(approveIDs, p.id)
		case "publish":
			publishIDs = append(publishIDs, p.id)
		}
	}
	var out []string
	if len(approveIDs) > 0 {
		out = append(out, "run: zn approve "+strings.Join(approveIDs, " "))
	}
	if len(publishIDs) > 0 {
		out = append(out, "run: zn approve "+strings.Join(publishIDs, " ")+" --publish")
	}
	if len(out) == 0 {
		return []string{"run: none (already approved)"}
	}
	return out
}

// remoteHeadsReadOnly queries origin heads via `git ls-remote --heads origin` without mutating .git or FETCH_HEAD.
func remoteHeadsReadOnly(ctx context.Context, env guardutil.Env, patterns ...string) (map[string]string, bool, error) {
	args := append([]string{"ls-remote", "--heads", "origin"}, patterns...)
	out, words, ok := stateutil.TryGit(ctx, env, args...)
	if !ok {
		return nil, false, fmt.Errorf("%s", stateutil.RemoteWords(ctx, env.RepoRoot, env.Environ, words))
	}
	heads := make(map[string]string)
	for _, line := range gitLines(out) {
		sha, ref, found := strings.Cut(line, "\t")
		if !found || sha == "" || ref == "" {
			continue
		}
		heads[ref] = strings.TrimSpace(sha)
	}
	return heads, true, nil
}

func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// checkRemoteDrift compares a reachable remote head against the local tracking ref without fetching.
func checkRemoteDrift(ctx context.Context, env guardutil.Env, remote map[string]string, reachable bool, remoteRef, localRef, displayName string, requireRemote bool) error {
	if !reachable {
		return nil
	}
	remoteSHA, hasRemote := remote[remoteRef]
	localSHA, _, hasLocal := stateutil.TryGit(ctx, env, "rev-parse", "-q", "--verify", localRef)
	localSHA = strings.TrimSpace(localSHA)
	switch {
	case !hasRemote:
		if requireRemote {
			return stateutil.CLIFailf("remote drift: %s (%s) is missing on origin; run git fetch origin", displayName, remoteRef)
		}
		return nil
	case !hasLocal:
		return stateutil.CLIFailf("remote drift: %s exists on origin (%.12s) but local tracking ref %s is missing; run git fetch origin", displayName, shortSHA(remoteSHA), localRef)
	case remoteSHA != localSHA:
		return stateutil.CLIFailf("remote drift: %s is at %s locally but origin has %s; run git fetch origin", displayName, shortSHA(localSHA), shortSHA(remoteSHA))
	default:
		return nil
	}
}

// checkHigherRemoteLayer verifies no remote layer of raft is ordered above layerName.
func checkHigherRemoteLayer(ctx context.Context, env guardutil.Env, remote map[string]string, reachable bool, raft, layerName string) error {
	if !reachable || raft == "" {
		return nil
	}
	prefix := "refs/heads/" + raft + "/"
	var layers []guardutil.Layer
	seenCur := false
	for ref := range remote {
		if !strings.HasPrefix(ref, prefix) {
			continue
		}
		short := strings.TrimPrefix(ref, "refs/heads/")
		if l, ok := guardutil.ParseLayer(short); ok && l.Raft == raft {
			layers = append(layers, l)
			if l.Name == layerName {
				seenCur = true
			}
		}
	}
	if len(layers) == 0 {
		return nil
	}
	if !seenCur {
		if cur, ok := guardutil.ParseLayer(layerName); ok && cur.Raft == raft {
			layers = append(layers, cur)
		}
	}
	best, found := guardutil.OrderedTopLayer(ctx, env.RepoRoot, env.Environ, nil, raft, layers)
	if found && best.Name != layerName {
		return stateutil.CLIFailf("origin/%s is no longer the top layer of %s (higher remote layer origin/%s exists): run git fetch origin", layerName, raft, best.Name)
	}
	return nil
}

func checkFastForward(ctx context.Context, env guardutil.Env, localRef, remoteRef, displayName string) error {
	if _, _, ok := stateutil.TryGit(ctx, env, "rev-parse", "-q", "--verify", remoteRef); !ok {
		return nil
	}
	if _, _, ok := stateutil.TryGit(ctx, env, "merge-base", "--is-ancestor", remoteRef, localRef); !ok {
		return stateutil.CLIFailf("%s is behind or non-fast-forward relative to %s; run git fetch origin and update the branch", displayName, remoteRef)
	}
	return nil
}

// dryRun validates every real `zn approve` precondition read-only without mutating files, refs, FETCH_HEAD, or launching a browser.
func (c *command) dryRun(ids []string) (int, error) {
	top, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--show-toplevel")
	if err != nil {
		return 0, err
	}
	hasOrigin := cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ)
	if hasOrigin && cli.EnvLookup(c.env.Environ, "PICKMAN_PUBLISH") == "0" {
		c.warn("warning: PICKMAN_PUBLISH=0 is set; real zn approve cannot publish while publishing is off")
	}
	if hasOrigin {
		if err := stateutil.RefuseStale(c.ctx, c.env.RepoRoot, c.env.Environ, false); err != nil {
			c.warn("approve: %s", err)
			return 1, nil
		}
	}
	r, err := newReader(c.ctx, c.env)
	if err != nil {
		return 0, err
	}
	usePlace := hasOrigin && cli.EnvLookup(c.env.Environ, "ZN_APPROVE_IN") != top
	cands := make([]dryRunCandidate, len(ids))
	patternSet := make(map[string]struct{})
	addPattern := func(p string) {
		if p != "" {
			patternSet[p] = struct{}{}
		}
	}
	if hasOrigin {
		addPattern("refs/heads/main")
	}
	for i, id := range ids {
		cand := dryRunCandidate{id: id}
		if !usePlace {
			cand.hereTop = true
			if branch, _, ok := stateutil.TryGit(c.ctx, c.env, "symbolic-ref", "--short", "-q", "HEAD"); ok && branch != "" {
				addPattern("refs/heads/" + branch)
			}
			if tr, terr := store.OpenTracker(c.env.RepoRoot); terr == nil {
				if item, ferr := tr.Get(id); ferr == nil && item != nil && item.State == store.StateActive {
					if front, rerr := readFront(c.env.RepoRoot, item.Doc); rerr == nil && front["raft"] != "" {
						addPattern("refs/heads/" + front["raft"] + "/*")
					}
				}
			}
			cands[i] = cand
			continue
		}
		main, seen, lerr := r.load(id)
		if lerr != nil {
			cand.err = lerr
			cands[i] = cand
			continue
		}
		entries, _, rerr := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, originMain)
		if rerr != nil {
			cand.err = rerr
			cands[i] = cand
			continue
		}
		if len(entries) > 0 {
			if merr := c.markReworked(id, entries, main, seen); merr != nil {
				cand.err = merr
				cands[i] = cand
				continue
			}
		}
		if refused := c.stagedOnly(id, r, main); refused != "" {
			cand.err = stateutil.CLIFail(refused)
			cands[i] = cand
			continue
		}
		choice, refused := Choose(id, main, seen, false)
		if choice == nil {
			cand.err = stateutil.CLIFail(refused)
			cands[i] = cand
			continue
		}
		cand.main, cand.seen, cand.choice = main, seen, choice
		if hasOrigin {
			if main != nil && main.Active && main.Raft != "" {
				addPattern("refs/heads/" + main.Raft + "/*")
			}
			if choice.Kind == "origin-layer" {
				layerName := strings.TrimPrefix(choice.Path, "refs/remotes/origin/")
				if l, ok := guardutil.ParseLayer(layerName); ok {
					addPattern("refs/heads/" + l.Raft + "/*")
				}
				addPattern("refs/heads/" + layerName)
			}
			if choice.Kind == "worktree" {
				if branch, _, ok := stateutil.TryGit(c.ctx, c.within(choice.Path), "symbolic-ref", "--short", "-q", "HEAD"); ok && branch != "" {
					addPattern("refs/heads/" + branch)
				}
				if tr, terr := store.OpenTracker(choice.Path); terr == nil {
					if item, ferr := tr.Get(id); ferr == nil && item != nil && item.State == store.StateActive {
						if front, ferr2 := readFront(choice.Path, item.Doc); ferr2 == nil && front["raft"] != "" {
							addPattern("refs/heads/" + front["raft"] + "/*")
						}
					}
				}
			}
			if choice.Kind == "pushed" {
				for _, w := range seen {
					if w.Name != choice.Name {
						continue
					}
					switch {
					case w.OriginLayer:
						layerName := strings.TrimPrefix(w.LayerRef, "refs/remotes/origin/")
						addPattern("refs/heads/" + layerName)
						if l, ok := guardutil.ParseLayer(layerName); ok {
							addPattern("refs/heads/" + l.Raft + "/*")
						}
					case w.Raft:
						layer, _ := r.topLayer(w.Copy.Raft)
						if layer != "" {
							addPattern("refs/heads/" + layer)
							if w.Copy.Raft != "" {
								addPattern("refs/heads/" + w.Copy.Raft + "/*")
							}
						} else if w.Path != "" {
							if branch, _, ok := stateutil.TryGit(c.ctx, c.within(w.Path), "symbolic-ref", "--short", "-q", "HEAD"); ok && branch != "" {
								addPattern("refs/heads/" + branch)
							}
						}
					case w.Path != "":
						if branch, _, ok := stateutil.TryGit(c.ctx, c.within(w.Path), "symbolic-ref", "--short", "-q", "HEAD"); ok && branch != "" {
							addPattern("refs/heads/" + branch)
						}
					}
				}
			}
		}
		cands[i] = cand
	}

	var remote map[string]string
	reachable := false
	if hasOrigin {
		patterns := guardutil.SortedKeys(patternSet)
		var remErr error
		remote, reachable, remErr = remoteHeadsReadOnly(c.ctx, c.env, patterns...)
		if !reachable {
			c.warn("warning: origin is unreachable (%s); falling back to local tracking refs", remErr)
		}
	}

	var globalDriftErr error
	if hasOrigin && reachable {
		globalDriftErr = checkRemoteDrift(c.ctx, c.env, remote, reachable, "refs/heads/main", "refs/remotes/origin/main", originMain, true)
	}

	var plans []dryRunPlan
	failed := false
	if globalDriftErr != nil {
		for _, cand := range cands {
			failed = true
			if cand.err != nil {
				c.warn("approve: %s", cand.err)
			} else {
				c.warn("approve: %s: %s", cand.id, globalDriftErr)
			}
		}
		return 1, nil
	}

	for _, cand := range cands {
		if cand.err != nil {
			failed = true
			c.warn("approve: %s", cand.err)
			continue
		}
		if cand.hereTop {
			plan, perr := c.dryRunWorktreeRecord(cand.id, r, top, top, remote, reachable)
			if perr != nil {
				failed = true
				c.warn("approve: %s", perr)
				continue
			}
			plans = append(plans, plan)
			continue
		}
		var plan dryRunPlan
		var perr error
		switch cand.choice.Kind {
		case "approved":
			plan = dryRunPlan{
				id:          cand.id,
				action:      "none",
				place:       originMain,
				hash:        cand.main.Hash,
				alreadyLine: fmt.Sprintf("%s is already approved on origin/main", cand.id),
			}
		case "pushed":
			if hasOrigin && reachable {
				for _, w := range cand.seen {
					if w.Name != cand.choice.Name {
						continue
					}
					switch {
					case w.OriginLayer:
						layerName := strings.TrimPrefix(w.LayerRef, "refs/remotes/origin/")
						perr = checkRemoteDrift(c.ctx, c.env, remote, reachable, "refs/heads/"+layerName, w.LayerRef, "origin/"+layerName, true)
						if perr == nil {
							if l, ok := guardutil.ParseLayer(layerName); ok {
								perr = checkHigherRemoteLayer(c.ctx, c.env, remote, reachable, l.Raft, layerName)
							}
						}
					case w.Raft:
						layer, _ := r.topLayer(w.Copy.Raft)
						if layer == "" && w.Path != "" {
							if branch, _, ok := stateutil.TryGit(c.ctx, c.within(w.Path), "symbolic-ref", "--short", "-q", "HEAD"); ok && branch != "" {
								layer = branch
							}
						}
						if layer != "" {
							perr = checkRemoteDrift(c.ctx, c.env, remote, reachable, "refs/heads/"+layer, "refs/remotes/origin/"+layer, "origin/"+layer, true)
							if perr == nil && w.Copy.Raft != "" {
								perr = checkHigherRemoteLayer(c.ctx, c.env, remote, reachable, w.Copy.Raft, layer)
							}
						}
					case w.Path != "":
						if branch, _, ok := stateutil.TryGit(c.ctx, c.within(w.Path), "symbolic-ref", "--short", "-q", "HEAD"); ok && branch != "" {
							perr = checkRemoteDrift(c.ctx, c.env, remote, reachable, "refs/heads/"+branch, "refs/remotes/origin/"+branch, "origin/"+branch, true)
						}
					}
				}
			}
			if perr == nil {
				var buf strings.Builder
				printer := &command{
					ctx: c.ctx,
					env: guardutil.Env{
						RepoRoot: c.env.RepoRoot,
						Environ:  c.env.Environ,
						Stdout:   &buf,
						Stderr:   c.env.Stderr,
					},
				}
				printer.sayPushed(cand.id, cand.main, cand.seen, cand.choice)
				plan = dryRunPlan{
					id:          cand.id,
					action:      "none",
					place:       cand.choice.Name,
					alreadyLine: strings.TrimSpace(buf.String()),
				}
			}
		case "main":
			plan, perr = c.dryRunMain(cand.id, r, cand.main, remote, reachable)
		case "pending-main":
			plan, perr = c.dryRunPending(cand.id, r, remote, reachable)
		case "origin-layer":
			layerName := strings.TrimPrefix(cand.choice.Path, "refs/remotes/origin/")
			plan, perr = c.dryRunOriginLayer(cand.id, r, layerName, remote, reachable)
		case "worktree":
			there := &command{ctx: c.ctx, env: c.within(cand.choice.Path, "ZN_APPROVE_IN", cand.choice.Path), opts: c.opts}
			if cand.choice.Record {
				plan, perr = there.dryRunWorktreeRecord(cand.id, r, cand.choice.Path, cand.choice.Name, remote, reachable)
			} else {
				plan, perr = there.dryRunWorktreePublish(cand.id, r, cand.choice.Path, cand.choice.Name, remote, reachable)
			}
		default:
			perr = stateutil.CLIFailf("%s: unknown approval destination %q", cand.id, cand.choice.Kind)
		}
		if perr != nil {
			failed = true
			c.warn("approve: %s", perr)
			continue
		}
		plans = append(plans, plan)
	}

	if failed {
		return 1, nil
	}
	for _, p := range plans {
		for _, line := range p.summary {
			c.say("%s", line)
		}
		if p.alreadyLine != "" {
			c.say("%s", p.alreadyLine)
			continue
		}
		parts := []string{
			"place: " + p.place,
			"contract: " + shortSHA(p.hash),
			"action: " + p.action,
		}
		parts = append(parts, p.notes...)
		c.say("%s: dry-run ok (%s)", p.id, strings.Join(parts, "; "))
	}
	for _, cmdLine := range formatDryRunCommands(plans) {
		c.say("%s", cmdLine)
	}
	return 0, nil
}

func validateOriginMainPublish(r *reader, id, provPath, originAppWas string, originAppOK bool, newest query.ApprovalRow, matched *stateutil.ProvenanceRow) error {
	if matched == nil {
		return nil
	}
	var baseRows []query.ApprovalRow
	if originAppOK {
		if parsed, perr := query.ParseApproval(originAppWas); perr == nil {
			baseRows = parsed
		}
	}
	newAppText, aerr := query.RenderApproval(append(baseRows, newest))
	if aerr != nil {
		return stateutil.CLIFailf("%s: %s", id, aerr)
	}
	originProvWas, originProvOK, perr := r.text(originMain, provPath)
	if perr != nil {
		return perr
	}
	newProvText, perr := stateutil.RecordProvenance(originProvWas, originProvOK, id, "approved", matched.Actor, matched.Detail, matched.When)
	if perr != nil {
		return stateutil.CLIFailf("%s: %s: %s", id, provPath, perr)
	}
	if err := ApprovedPublishProblem(originProvWas, originProvOK, newProvText, id, originAppWas, originAppOK, newAppText); err != nil {
		return stateutil.CLIFailf("%s: %s", id, err)
	}
	return nil
}

func (c *command) refuseDoneOrClosed(id, dir, doc string) error {
	if strings.Contains(dir, "/done/") {
		return stateutil.CLIFailf("%s is done: finished issues cannot be approved", id)
	}
	if cli.IsClosed(cli.LenientFront(doc)) {
		return stateutil.CLIFailf("%s is closed: closed issues cannot be approved", id)
	}
	return nil
}

func (c *command) dryRunMain(id string, r *reader, main *Copy, remote map[string]string, reachable bool) (dryRunPlan, error) {
	if err := checkRemoteDrift(c.ctx, c.env, remote, reachable, "refs/heads/main", "refs/remotes/origin/main", originMain, true); err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	f, files, promoted, err := r.originFiles(id)
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	doc := files[id+".md"]
	if err := c.refuseDoneOrClosed(id, f.dir, doc); err != nil {
		return dryRunPlan{}, err
	}
	w := c.mainWork(id, f, originMain)
	guessed := func() (string, error) {
		return stateutil.GuessedProblem(id, doc, id, func(other string) (string, bool) {
			if !store.IsIssueID(other) {
				return "", false
			}
			t := r.at(originMain)
			if t == nil {
				return "", false
			}
			of := t.folderOf(other)
			if of == nil {
				return "", false
			}
			text, ok, err := r.text(originMain, of.dir+"/"+query.GuessesFile)
			return text, ok && err == nil
		}), nil
	}
	openGap := func() (string, error) { return deliveryutil.DesignOpenFiles(files, doc), nil }
	hasCheck := func() bool { _, ok := files["check.sh"]; return ok }
	if err := approvable(id, doc, openGap, []func() (string, error){guessed}, hasCheck); err != nil {
		return dryRunPlan{}, err
	}
	who, err := w.who()
	if err != nil {
		return dryRunPlan{}, err
	}
	parts, err := query.BuildContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile])
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	var notes []string
	var rows []query.ApprovalRow
	approvalWas, hasApproval := files[query.ApprovalFile]
	if hasApproval {
		if rows, err = query.ParseApproval(approvalWas); err != nil {
			rows = nil
			notes = append(notes, "approval.md on origin/main does not parse: this approval replaces it")
		}
	}
	lastWhen := ""
	if len(rows) > 0 {
		lastWhen = rows[len(rows)-1].When
	}
	entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, originMain)
	if err != nil {
		return dryRunPlan{}, err
	}
	latestRework := ""
	if len(entries) > 0 {
		latestRework = entries[len(entries)-1].When
		st := stateutil.EvalReworkState(entries, main.Ready, main.Hash, main.HasHash, main.DesignHash, main.HasDesignHash, "backlog", "", lastWhen)
		if err := w.refuseOpenRework(st, ": finish the rework before approving"); err != nil {
			return dryRunPlan{}, err
		}
	}
	newest, approvalText, err := nextApproval(id, rows, who, parts, latestRework)
	if err != nil {
		return dryRunPlan{}, err
	}
	page := explainer.PagePath(f.dir)
	html, hasPage, err := r.text(originMain, page)
	if err != nil {
		return dryRunPlan{}, err
	}
	if err := validateExplainerHTML(w, html, page, newest.Hash, query.TouchedModules(doc), hasPage); err != nil {
		return dryRunPlan{}, err
	}
	provWas, provOK, err := r.text(originMain, w.rec)
	if err != nil {
		return dryRunPlan{}, err
	}
	minute := newest.When[:10] + " " + newest.When[11:16]
	detail := stampProfile(c.env.Environ, approvedDetail(newest.Hash))
	actor := stateutil.ProvenanceHuman(who)
	record, err := stateutil.RecordProvenance(provWas, provOK, id, "approved", actor, detail, minute)
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	if err := ApprovedPublishProblem(provWas, provOK, record, id, approvalWas, hasApproval, approvalText); err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	return dryRunPlan{id: id, action: "approve", place: originMain, hash: newest.Hash, notes: notes}, nil
}

func (c *command) dryRunPending(id string, r *reader, remote map[string]string, reachable bool) (dryRunPlan, error) {
	if err := checkRemoteDrift(c.ctx, c.env, remote, reachable, "refs/heads/main", "refs/remotes/origin/main", originMain, true); err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	ref := pendingRef(id)
	f, files, promoted, err := r.originFiles(id)
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	if err := c.refuseDoneOrClosed(id, f.dir, files[id+".md"]); err != nil {
		return dryRunPlan{}, err
	}
	w := c.mainWork(id, f, mainPlace)
	text, ok, err := r.text(ref, w.path)
	if err != nil || !ok {
		return dryRunPlan{}, stateutil.CLIFailf("%s has no recorded approval to publish. Run zn approve %s.", id, id)
	}
	rows, err := query.ParseApproval(text)
	if err != nil || len(rows) == 0 {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s in %s does not parse", id, w.path, ref)
	}
	newest := rows[len(rows)-1]
	var matched *stateutil.ProvenanceRow
	if prov, ok, _ := r.text(ref, w.rec); ok {
		list, perr := stateutil.ParseProvenance(prov)
		if perr != nil {
			return dryRunPlan{}, stateutil.CLIFailf("%s: %s in %s does not parse: %s", id, w.rec, ref, perr)
		}
		actor, detail := stateutil.ProvenanceHuman(newest.Who), approvedDetail(newest.Hash)
		for i := len(list) - 1; i >= 0; i-- {
			if list[i].Event == "approved" && list[i].Actor == actor && approvedDetailMatches(list[i].Detail, detail) {
				row := list[i]
				matched = &row
				break
			}
		}
	}
	originAppWas, originAppOK := files[query.ApprovalFile]
	if err := validateOriginMainPublish(r, id, w.rec, originAppWas, originAppOK, newest, matched); err != nil {
		return dryRunPlan{}, err
	}
	entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, originMain)
	if err != nil {
		return dryRunPlan{}, err
	}
	if len(entries) > 0 {
		designHash, hasDesignHash := "", false
		if dParts, derr := query.DesignReworkPartsOf(id, files, promoted); derr == nil {
			designHash, hasDesignHash = query.HashContract(dParts), true
		}
		st := stateutil.EvalReworkState(entries, true, newest.Hash, true, designHash, hasDesignHash, "backlog", "", newest.When)
		if st.Open {
			return dryRunPlan{}, stateutil.CLIFailf("%s: rework W%d (%s) is still open", id, st.OpenEntry.N, st.OpenEntry.Stage)
		}
		if st.HasSince {
			return dryRunPlan{}, stateutil.CLIFailf("%s: reworked since approval (W%d). Run zn approve %s again.", id, st.Since, id)
		}
	}
	return dryRunPlan{id: id, action: "publish", place: ref, hash: newest.Hash}, nil
}

func (c *command) dryRunOriginLayer(id string, r *reader, layerName string, remote map[string]string, reachable bool) (dryRunPlan, error) {
	layer, ok := guardutil.ParseLayer(layerName)
	if !ok {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s is not a valid layer branch", id, layerName)
	}
	who, err := (&work{command: c, id: id}).who()
	if err != nil {
		return dryRunPlan{}, err
	}
	if err := checkRemoteDrift(c.ctx, c.env, remote, reachable, "refs/heads/main", "refs/remotes/origin/main", originMain, true); err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	if err := checkRemoteDrift(c.ctx, c.env, remote, reachable, "refs/heads/"+layerName, "refs/remotes/origin/"+layerName, "origin/"+layerName, true); err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	if err := checkHigherRemoteLayer(c.ctx, c.env, remote, reachable, layer.Raft, layerName); err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	baseSHA, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--verify", "refs/remotes/origin/"+layerName+"^{commit}")
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	mainSHA, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--verify", originMain+"^{commit}")
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	f, files, promoted, err := r.refFiles(baseSHA, id)
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	doc := files[id+".md"]
	raft := cli.LenientFront(doc)["raft"]
	if !strings.Contains(f.dir, "/issues/active/") || raft != layer.Raft || !r.raftActiveOnMainAt(mainSHA, raft) {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s is not active on origin/main: refusing to approve on origin/%s", id, layer.Raft, layerName)
	}
	root := ""
	if t := r.at(baseSHA); t != nil {
		root = rootOfDir(f.dir, t.reg.Roots())
	}
	w := c.originLayerWork(id, f, layerName, root)
	if rawGuesses, ok := files[query.GuessesFile]; ok {
		if _, err := query.ParseGuesses(rawGuesses); err != nil {
			return dryRunPlan{}, stateutil.CLIFailf("%s: %s/%s: %s", id, f.dir, query.GuessesFile, err)
		}
	}
	parts, err := query.BuildContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile])
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	hash := query.HashContract(parts)
	var rows []query.ApprovalRow
	if was, ok := files[query.ApprovalFile]; ok {
		rows, err = query.ParseApproval(was)
		if err != nil {
			return dryRunPlan{}, stateutil.CLIFailf("%s: %s does not parse: %s", id, w.path, err)
		}
	}
	lastWhen := ""
	if len(rows) > 0 {
		lastWhen = rows[len(rows)-1].When
	}
	entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, mainSHA)
	if err != nil {
		return dryRunPlan{}, err
	}
	latestRework := ""
	if len(entries) > 0 {
		latestRework = entries[len(entries)-1].When
		layerState, patch, _, lerr := guardutil.LayerReworkState(c.ctx, c.env.RepoRoot, c.env.Environ, raft, id, map[int]string{layer.Position: baseSHA})
		if lerr != nil {
			return dryRunPlan{}, lerr
		}
		designHash, hasDesignHash := "", false
		if dParts, derr := query.BuildDesignReworkContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile]); derr == nil {
			designHash, hasDesignHash = query.HashContract(dParts), true
		}
		st := stateutil.EvalReworkState(entries, cli.LenientFront(doc)["design"] == "ready", hash, true, designHash, hasDesignHash, layerState, patch, lastWhen)
		if err := w.refuseOpenRework(st, ": finish the rework before approving"); err != nil {
			return dryRunPlan{}, err
		}
	}
	tr, terr := store.OpenTracker(c.env.RepoRoot)
	if terr != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: acceptance check failed: %s", id, terr)
	}
	var notes []string
	if r.isBuiltLayerRef(raft, id) && r.collapsedRaftMode(tr, raft, id, doc) == "both" {
		provTxt, _, _ := r.text(baseSHA, w.rec)
		if !trackerfmt.HasPostCodeApproval(provTxt, hash) {
			notes = append(notes, "post-code: needed")
		}
	}
	sum, revName, aerr := query.CollectAcceptanceSummary(c.ctx, c.env.RepoRoot, c.env.Environ, tr, w.item, "", baseSHA, 0)
	if aerr != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: acceptance check failed: %s", id, aerr)
	}
	var postEdits []string
	for _, rep := range sum.Reports {
		if rep.NeedsReapproval {
			postEdits = append(postEdits, rep.Change.RelPath)
		}
	}
	if len(postEdits) > 0 {
		notes = append(notes, "post-approval-edits: "+strings.Join(postEdits, ", "))
	}
	guessed := func() (string, error) {
		return stateutil.GuessedProblem(id, doc, id, func(other string) (string, bool) {
			if !store.IsIssueID(other) {
				return "", false
			}
			for _, rev := range []string{baseSHA, mainSHA} {
				t := r.at(rev)
				if t == nil {
					continue
				}
				of := t.folderOf(other)
				if of == nil {
					continue
				}
				text, ok, err := r.text(rev, of.dir+"/"+query.GuessesFile)
				if ok && err == nil {
					return text, true
				}
			}
			return "", false
		}), nil
	}
	kept := func() (string, error) {
		t := r.at(mainSHA)
		if t == nil {
			return "", nil
		}
		layerGuesses, hasLayerGuesses := files[query.GuessesFile]
		for _, root := range t.reg.Roots() {
			for _, st := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
				at := store.DirFor(store.KindIssue, st, id, root) + "/" + query.GuessesFile
				mainGuesses, ok, err := r.text(mainSHA, at)
				if err != nil {
					return "", err
				}
				if ok {
					if prob := deliveryutil.GuessesDroppedProblem(id, mainGuesses, layerGuesses, hasLayerGuesses); prob != "" {
						return prob, nil
					}
				}
			}
		}
		return "", nil
	}
	openGap := func() (string, error) { return deliveryutil.DesignOpenFiles(files, doc), nil }
	hasCheck := func() bool { _, ok := files["check.sh"]; return ok }
	if err := approvable(id, doc, openGap, []func() (string, error){guessed, kept}, hasCheck); err != nil {
		return dryRunPlan{}, err
	}
	newest, _, err := nextApproval(id, rows, who, parts, latestRework)
	if err != nil {
		return dryRunPlan{}, err
	}
	page := explainer.PagePath(f.dir)
	html, hasPage, err := r.text(baseSHA, page)
	if err != nil {
		return dryRunPlan{}, err
	}
	if err := validateExplainerHTML(w, html, page, newest.Hash, query.TouchedModules(doc), hasPage); err != nil {
		return dryRunPlan{}, err
	}
	provWas, provOK, err := r.text(baseSHA, w.rec)
	if err != nil {
		return dryRunPlan{}, err
	}
	minute := newest.When[:10] + " " + newest.When[11:16]
	detail := approvedDetail(newest.Hash)
	if r.isBuiltLayerRef(layer.Raft, id) {
		detail = approvedDetailFor(newest.Hash, true)
	}
	detail = stampProfile(c.env.Environ, detail)
	if _, err := stateutil.RecordProvenance(provWas, provOK, id, "approved", stateutil.ProvenanceHuman(who), detail, minute); err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", id, err)
	}
	return dryRunPlan{
		id:      id,
		action:  "approve",
		place:   "origin/" + layerName,
		hash:    newest.Hash,
		notes:   notes,
		summary: trackerfmt.FormatAcceptanceSummary(sum, revName),
	}, nil
}

func (c *command) dryRunWorktreeRecord(id string, r *reader, top, placeName string, remote map[string]string, reachable bool) (dryRunPlan, error) {
	if err := cli.RefuseInMainCheckout(c.ctx, c.env.RepoRoot, c.env.Environ, "approve", "", ""); err != nil {
		return dryRunPlan{}, stateutil.CLIFail(err.Error())
	}
	w, err := c.open(id, top)
	if err != nil {
		return dryRunPlan{}, err
	}
	docBytes, err := os.ReadFile(w.abs(w.item.Doc))
	if err != nil {
		return dryRunPlan{}, err
	}
	doc := string(docBytes)
	raft := cli.LenientFront(doc)["raft"]
	if err := w.readyToApproveWith(doc, false); err != nil {
		return dryRunPlan{}, err
	}
	who, err := w.who()
	if err != nil {
		return dryRunPlan{}, err
	}
	parts, paths, err := query.CollectContract(w.env.RepoRoot, w.tracker.Registry, w.item)
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
	}
	if line, err := w.dirty(paths...); err != nil {
		return dryRunPlan{}, err
	} else if line != "" {
		return dryRunPlan{}, stateutil.CLIFailf("%s: commit the contract first (%s), then zn approve %s", w.id, line, w.id)
	}
	if err := w.rightBranch(raft); err != nil {
		if w.item.State == store.StateActive && strings.Contains(err.Error(), "is on no branch") {
			layers := guardutil.LayersOf(w.ctx, w.env.RepoRoot, w.env.Environ, raft)
			if topLayer, ok := guardutil.OrderedTopLayer(w.ctx, w.env.RepoRoot, w.env.Environ, nil, raft, layers); ok {
				return dryRunPlan{}, stateutil.CLIFailf("%s (expected top layer %s)", err.Error(), topLayer.Name)
			}
		}
		return dryRunPlan{}, err
	}
	page, hash, problems, err := explain.CheckItem(w.env.RepoRoot, w.tracker, w.item)
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
	}
	if len(problems) > 0 {
		for _, p := range problems {
			w.warn("%s", p)
		}
		return dryRunPlan{}, stateutil.CLIFailf("%s: the explainer page does not hold: %s", w.id, strings.Join(problems, "; "))
	}
	if pageDirty, perr := w.dirty(page); perr != nil {
		return dryRunPlan{}, perr
	} else if pageDirty != "" {
		return dryRunPlan{}, stateutil.CLIFailf("%s: commit %s first (%s), then zn approve %s", w.id, page, pageDirty, w.id)
	}
	current, err := optionalFile(w.abs(w.path))
	if err != nil {
		return dryRunPlan{}, err
	}
	var notes []string
	var rows []query.ApprovalRow
	if current != nil {
		if rows, err = query.ParseApproval(*current); err != nil {
			if w.where != scratchPlace {
				return dryRunPlan{}, stateutil.CLIFailf("%s: %s does not parse: %s", w.id, w.path, err)
			}
			rows = nil
			notes = append(notes, "origin/main's "+w.path+" does not parse: this approval replaces it")
		}
	}
	lastWhen := ""
	if len(rows) > 0 {
		lastWhen = rows[len(rows)-1].When
	}
	latestRework := ""
	hasOrigin := cli.HasOrigin(w.ctx, w.env.RepoRoot, w.env.Environ)
	if hasOrigin {
		entries, _, err := stateutil.ReadOriginRework(w.ctx, w.env.RepoRoot, w.env.Environ, w.id, originMain)
		if err != nil {
			return dryRunPlan{}, err
		}
		if len(entries) > 0 {
			latestRework = entries[len(entries)-1].When
			st, err := deliveryutil.ReworkStateFor(w.ctx, w.env, w.tracker, w.item, lastWhen)
			if err != nil {
				return dryRunPlan{}, err
			}
			if err := w.refuseOpenRework(st, ": finish the rework before approving"); err != nil {
				return dryRunPlan{}, err
			}
		}
	}
	newest, _, err := nextApproval(w.id, rows, who, parts, latestRework)
	if err != nil {
		return dryRunPlan{}, err
	}
	if line, err := w.dirty(w.rec); err != nil {
		return dryRunPlan{}, err
	} else if line != "" {
		return dryRunPlan{}, stateutil.CLIFailf("%s: commit %s first, then zn approve %s", w.id, w.rec, w.id)
	}
	prov, err := optionalFile(w.abs(w.rec))
	if err != nil {
		return dryRunPlan{}, err
	}
	was := ""
	if prov != nil {
		was = *prov
	}
	minute := newest.When[:10] + " " + newest.When[11:16]
	detail := approvedDetail(newest.Hash)
	var summary []string
	if w.item.State == store.StateActive {
		if r == nil {
			r, _ = newReader(w.ctx, w.env)
		}
		if r != nil {
			built := r.isBuiltLayerRef(raft, w.id)
			if built {
				detail = approvedDetailFor(newest.Hash, true)
			}
			if built && r.collapsedRaftMode(w.tracker, raft, w.id, doc) == "both" && !trackerfmt.HasPostCodeApproval(was, hash) {
				notes = append(notes, "post-code: needed")
			}
		}
		sum, revName, serr := query.CollectAcceptanceSummary(w.ctx, w.env.RepoRoot, w.env.Environ, w.tracker, w.item, "", "HEAD", 0)
		if serr != nil {
			return dryRunPlan{}, stateutil.CLIFailf("%s: acceptance check failed: %s", w.id, serr)
		}
		summary = trackerfmt.FormatAcceptanceSummary(sum, revName)
		var postEdits []string
		for _, rep := range sum.Reports {
			if rep.NeedsReapproval {
				postEdits = append(postEdits, rep.Change.RelPath)
			}
		}
		if len(postEdits) > 0 {
			notes = append(notes, "post-approval-edits: "+strings.Join(postEdits, ", "))
		}
	}
	detail = stampProfile(w.env.Environ, detail)
	if _, err := stateutil.RecordProvenance(was, prov != nil, w.id, "approved", stateutil.ProvenanceHuman(who), detail, minute); err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
	}
	if hasOrigin {
		branch, _, _ := stateutil.TryGit(w.ctx, w.env, "symbolic-ref", "--short", "-q", "HEAD")
		if w.item.State == store.StateActive && reachable {
			if err := checkHigherRemoteLayer(w.ctx, w.env, remote, reachable, raft, branch); err != nil {
				return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
			}
		}
		if branch != "" {
			_, isLayer := guardutil.ParseLayer(branch)
			_, _, hasLocalTracking := stateutil.TryGit(w.ctx, w.env, "rev-parse", "-q", "--verify", "refs/remotes/origin/"+branch)
			_, hasRemoteBranch := remote["refs/heads/"+branch]
			pushable := isLayer || branch == "prep-"+w.item.Slug || hasLocalTracking || hasRemoteBranch
			if pushable {
				if err := checkRemoteDrift(w.ctx, w.env, remote, reachable, "refs/heads/"+branch, "refs/remotes/origin/"+branch, "origin/"+branch, false); err != nil {
					return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
				}
				if err := checkFastForward(w.ctx, w.env, "HEAD", "refs/remotes/origin/"+branch, branch); err != nil {
					return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
				}
			} else {
				notes = append(notes, branch+" is not on origin")
			}
		}
	}
	return dryRunPlan{id: id, action: "approve", place: placeName, hash: hash, notes: notes, summary: summary}, nil
}

func (c *command) dryRunWorktreePublish(id string, r *reader, top, placeName string, remote map[string]string, reachable bool) (dryRunPlan, error) {
	if err := cli.RefuseInMainCheckout(c.ctx, c.env.RepoRoot, c.env.Environ, "approve", "", ""); err != nil {
		return dryRunPlan{}, stateutil.CLIFail(err.Error())
	}
	w, err := c.open(id, top)
	if err != nil {
		return dryRunPlan{}, err
	}
	if w.item.State == store.StateActive {
		front, err := readFront(w.env.RepoRoot, w.item.Doc)
		if err != nil {
			return dryRunPlan{}, err
		}
		raft := front["raft"]
		layers := guardutil.LayersOf(w.ctx, w.env.RepoRoot, w.env.Environ, raft)
		topLayer, okTop := guardutil.OrderedTopLayer(w.ctx, w.env.RepoRoot, w.env.Environ, nil, raft, layers)
		if !okTop {
			return dryRunPlan{}, stateutil.CLIFailf("%s is active in %s, which has no layer: nothing to push", w.id, raft)
		}
		name := topLayer.Name
		if reachable {
			if err := checkHigherRemoteLayer(w.ctx, w.env, remote, reachable, raft, name); err != nil {
				return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
			}
		}
		ref := "refs/heads/" + name
		_, _, onHere := stateutil.TryGit(w.ctx, w.env, "rev-parse", "-q", "--verify", ref)
		if !onHere {
			ref = "refs/remotes/origin/" + name
		}
		approval, _, ok := stateutil.TryGit(w.ctx, w.env, "show", ref+":"+w.path)
		if !ok {
			return dryRunPlan{}, stateutil.CLIFailf("%s has no approval on %s. Run zn approve %s first.", w.id, name, w.id)
		}
		if err := w.refuseReworked(stateutil.LastApprovalWhen(approval + "\n")); err != nil {
			return dryRunPlan{}, err
		}
		if onHere {
			if err := checkRemoteDrift(w.ctx, w.env, remote, reachable, "refs/heads/"+name, "refs/remotes/origin/"+name, "origin/"+name, false); err != nil {
				return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
			}
			if err := checkFastForward(w.ctx, w.env, "refs/heads/"+name, "refs/remotes/origin/"+name, name); err != nil {
				return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
			}
		}
		hash := ""
		if rows, perr := query.ParseApproval(approval + "\n"); perr == nil && len(rows) > 0 {
			hash = rows[len(rows)-1].Hash
		}
		return dryRunPlan{id: id, action: "publish", place: placeName + " (" + name + ")", hash: hash}, nil
	}
	local, err := optionalFile(w.abs(w.path))
	if err != nil {
		return dryRunPlan{}, err
	}
	if local == nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s has no approval in %s. Run zn approve %s first.", w.id, w.where, w.id)
	}
	rows, err := query.ParseApproval(*local)
	if err != nil {
		return dryRunPlan{}, stateutil.CLIFailf("%s: %s does not parse: %s", w.id, w.path, err)
	}
	newest := rows[len(rows)-1]
	if r == nil {
		var rerr error
		r, rerr = newReader(w.ctx, w.env)
		if rerr != nil {
			return dryRunPlan{}, rerr
		}
	}
	doc, ok, err := r.text(originMain, w.item.Doc)
	if err != nil {
		return dryRunPlan{}, err
	}
	pushBranch := !ok || cli.LenientFront(doc)["design"] != "ready"
	if !pushBranch {
		parts, perr := w.partsOnMain()
		if perr != nil {
			return dryRunPlan{}, perr
		}
		if deliveryutil.ApprovalReasonOf(w.id, w.path, parts, *local, true, true) != "" {
			if mine := deliveryutil.ApprovalRefusal(w.env.RepoRoot, w.tracker.Registry, w.item, true); mine != "" {
				return dryRunPlan{}, stateutil.CLIFail(mine)
			}
			pushBranch = true
		}
	}
	if pushBranch {
		branch, _, _ := stateutil.TryGit(w.ctx, w.env, "symbolic-ref", "--short", "-q", "HEAD")
		if branch == "" {
			return dryRunPlan{}, stateutil.CLIFailf("%s: %s is on no branch, so there is nothing to push", w.id, w.top)
		}
		_, isLayer := guardutil.ParseLayer(branch)
		_, _, hasLocalTracking := stateutil.TryGit(w.ctx, w.env, "rev-parse", "-q", "--verify", "refs/remotes/origin/"+branch)
		_, hasRemoteBranch := remote["refs/heads/"+branch]
		if isLayer || branch == "prep-"+w.item.Slug || hasLocalTracking || hasRemoteBranch {
			if err := checkRemoteDrift(w.ctx, w.env, remote, reachable, "refs/heads/"+branch, "refs/remotes/origin/"+branch, "origin/"+branch, false); err != nil {
				return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
			}
			if err := checkFastForward(w.ctx, w.env, "HEAD", "refs/remotes/origin/"+branch, branch); err != nil {
				return dryRunPlan{}, stateutil.CLIFailf("%s: %s", w.id, err)
			}
		}
		return dryRunPlan{id: id, action: "publish", place: placeName, hash: newest.Hash}, nil
	}
	onMain, onMainOK, err := r.text(originMain, w.path)
	if err != nil {
		return dryRunPlan{}, err
	}
	if lastIs(onMain, newest) {
		return dryRunPlan{
			id:          id,
			action:      "none",
			place:       originMain,
			hash:        newest.Hash,
			alreadyLine: fmt.Sprintf("%s is already approved on origin/main", id),
		}, nil
	}
	if f, files, _, ferr := r.originFiles(id); ferr == nil {
		if err := c.refuseDoneOrClosed(id, f.dir, files[id+".md"]); err != nil {
			return dryRunPlan{}, err
		}
	} else {
		if err := c.refuseDoneOrClosed(id, w.item.Dir, doc); err != nil {
			return dryRunPlan{}, err
		}
	}
	if err := w.refuseReworked(newest.When); err != nil {
		return dryRunPlan{}, err
	}
	matched, err := w.approvedRow(newest)
	if err != nil {
		return dryRunPlan{}, err
	}
	if err := validateOriginMainPublish(r, id, w.rec, onMain, onMainOK, newest, matched); err != nil {
		return dryRunPlan{}, err
	}
	if err := stateutil.RefuseStale(w.ctx, w.env.RepoRoot, w.env.Environ, false); err != nil {
		return dryRunPlan{}, err
	}
	return dryRunPlan{id: id, action: "publish", place: placeName, hash: newest.Hash}, nil
}
