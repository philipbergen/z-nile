package approve

import (
	"context"
	"fmt"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/explainer"
	"znile/internal/gitx"
	"znile/internal/plumbing"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// mainPlace is how the messages name an approval recorded on origin/main's design and kept in its pending ref.
const (
	mainPlace           = "origin/main (pending ref)"
	originLayerMaxTries = 3
)

// pendingRef is the local ref of an approval of origin/main's design that could not be published yet (f0618).
func pendingRef(id string) string { return plumbing.PendingApproveRefPrefix + id }

// stagedOnly refuses an issue whose design is ready only in its open stage: approval is of a design on origin/main or
// in a physical worktree, so the stage lands first.
func (c *command) stagedOnly(id string, r *reader, main *Copy) string {
	if main != nil && main.Ready {
		return ""
	}
	meta, dir, found, err := plumbing.FindStage(r.mainRoot(), id)
	if err != nil || !found {
		return ""
	}
	doc, err := optionalFile(dir + "/" + meta.ItemDir + "/" + id + ".md")
	if err != nil || doc == nil || cli.LenientFront(*doc)["design"] != "ready" {
		return ""
	}
	return fmt.Sprintf("%s is prepared in its stage but not merged: run zn publish --prep %s first", id, id)
}

// refFiles reads issue id's folder, texts, and promoted specs as commit rev holds them.
func (r *reader) refFiles(rev, id string) (*folder, map[string]string, map[string]string, error) {
	t := r.at(rev)
	if t == nil {
		return nil, nil, nil, fmt.Errorf("%s cannot be read", rev)
	}
	f := t.folderOf(id)
	if f == nil {
		return nil, nil, nil, fmt.Errorf("%s is not at %s", id, rev)
	}
	if err := r.fetch(rev, f.files); err != nil {
		return nil, nil, nil, err
	}
	raw := r.copyBlobs(rev, f.files)
	files, promoted := map[string]string{}, map[string]string{}
	for _, p := range f.files {
		if rel, ok := strings.CutPrefix(p, f.dir+"/"); ok {
			files[rel] = raw[p]
		} else {
			promoted[strings.TrimPrefix(p, f.promoted+"/")] = raw[p]
		}
	}
	return f, files, promoted, nil
}

// originFiles is the issue's folder on origin/main: its texts by name, the promoted specs, and the item it is.
func (r *reader) originFiles(id string) (*folder, map[string]string, map[string]string, error) {
	return r.refFiles(originMain, id)
}

// rootOfDir returns the tracker root prefix containing dir, or "" when none matches.
func rootOfDir(dir string, roots []string) string {
	for _, rt := range roots {
		if strings.HasPrefix(dir, rt+"/") {
			return rt
		}
	}
	return ""
}

// checkSequesteredUnchanged fails closed if any non-watch.txt sequestered file for id changed between oldSHA and newSHA.
func checkSequesteredUnchanged(ctx context.Context, env guardutil.Env, id, oldSHA, newSHA, verb string) error {
	tr, terr := store.OpenTracker(env.RepoRoot)
	if terr != nil {
		return stateutil.CLIFailf("%s: could not verify acceptance files %s: %s", id, verb, terr)
	}
	diffChanges, derr := query.AcceptanceDiff(ctx, env.RepoRoot, env.Environ, tr.Registry.Roots(), oldSHA, newSHA)
	if derr != nil {
		return stateutil.CLIFailf("%s: could not verify acceptance files %s: %s", id, verb, derr)
	}
	for _, ch := range diffChanges {
		if ch.IssueID == id && ch.RelPath != "acceptance/watch.txt" {
			return stateutil.CLIFailf("%s: %s changed %s: nothing recorded", id, ch.RelPath, verb)
		}
	}
	return nil
}

// originLayerWork is the work of an active issue approved directly on origin/<layerName> without a local raft worktree.
func (c *command) originLayerWork(id string, f *folder, layerName, root string) *work {
	return &work{
		command: c,
		id:      id,
		top:     "",
		where:   "origin/" + layerName,
		item:    store.Item{ID: id, Kind: store.KindIssue, State: store.StateActive, Root: root, Dir: f.dir, Doc: f.dir + "/" + id + ".md"},
		path:    f.dir + "/" + query.ApprovalFile,
		rec:     f.dir + "/" + provenanceFile,
	}
}

// isNonFastForward reports whether git push stderr indicates a non-fast-forward rejection safe to retry after refetching.
func isNonFastForward(stderr string) bool {
	s := strings.ToLower(stderr)
	return strings.Contains(s, "non-fast-forward") ||
		strings.Contains(s, "fetch first") ||
		strings.Contains(s, "tip of your current branch is behind")
}

// originStillTopLayer checks origin via ls-remote to verify no higher layer of raft appeared during a retry.
func (c *command) originStillTopLayer(id, raft, layerName string) error {
	out, words, ok := stateutil.TryGit(c.ctx, c.env, "ls-remote", "--heads", "origin", "refs/heads/"+raft+"/*")
	if !ok {
		return stateutil.CLIFailf("%s: could not verify top layer of %s on origin: %s", id, raft, stateutil.RemoteWords(c.ctx, c.env.RepoRoot, c.env.Environ, words))
	}
	var remoteLayers []guardutil.Layer
	for _, line := range gitLines(out) {
		_, ref, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		short, ok := strings.CutPrefix(ref, "refs/heads/")
		if !ok {
			continue
		}
		l, ok := guardutil.ParseLayer(short)
		if !ok || l.Raft != raft {
			continue
		}
		remoteLayers = append(remoteLayers, l)
	}
	best, found := guardutil.OrderedTopLayer(c.ctx, c.env.RepoRoot, c.env.Environ, nil, raft, remoteLayers)
	if !found {
		return stateutil.CLIFailf("%s: origin/%s is no longer on origin", id, layerName)
	}
	if best.Name != layerName {
		return stateutil.CLIFailf("%s: origin/%s is no longer the top layer of %s (now origin/%s): re-run zn approve %s", id, layerName, raft, best.Name, id)
	}
	return nil
}

// approveOriginLayer records an approval directly on origin/<layerName> via index-free plumbing and a non-forced push.
// It fails loudly with no offline fallback and no refs/zn/pending-approve/<id> ref, retrying only non-fast-forward pushes
// while the contract hash, active raft state, and top layer remain unchanged.
func (c *command) approveOriginLayer(id string, r *reader, layerName string) error {
	layer, ok := guardutil.ParseLayer(layerName)
	if !ok {
		return stateutil.CLIFailf("%s: %s is not a valid layer branch", id, layerName)
	}
	who, err := (&work{command: c, id: id}).who()
	if err != nil {
		return err
	}
	if !stateutil.Publishing(c.ctx, c.env.RepoRoot, c.env.Environ, c.env.Stderr) {
		return stateutil.CLIFailf("%s: cannot approve on origin/%s: publishing is off (PICKMAN_PUBLISH=0, or inside a check)", id, layerName)
	}
	initialHash := ""
	initialBaseSHA := ""
	for attempt := 1; attempt <= originLayerMaxTries; attempt++ {
		if _, words, ok := stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin", "refs/heads/"+layerName+":refs/remotes/origin/"+layerName); !ok {
			return stateutil.CLIFailf("%s: origin/%s could not be fetched: %s", id, layerName, stateutil.RemoteWords(c.ctx, c.env.RepoRoot, c.env.Environ, words))
		}
		if attempt > 1 {
			if _, words, ok := stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin", "main"); !ok {
				return stateutil.CLIFailf("%s: origin/main could not be fetched on retry: %s", id, stateutil.RemoteWords(c.ctx, c.env.RepoRoot, c.env.Environ, words))
			}
			if err := c.originStillTopLayer(id, layer.Raft, layerName); err != nil {
				return err
			}
		}
		baseSHA, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--verify", "refs/remotes/origin/"+layerName+"^{commit}")
		if err != nil {
			return stateutil.CLIFailf("%s: %s", id, err)
		}
		mainSHA, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--verify", originMain+"^{commit}")
		if err != nil {
			return stateutil.CLIFailf("%s: %s", id, err)
		}
		f, files, promoted, err := r.refFiles(baseSHA, id)
		if err != nil {
			return stateutil.CLIFailf("%s: %s", id, err)
		}
		doc := files[id+".md"]
		raft := cli.LenientFront(doc)["raft"]
		if !strings.Contains(f.dir, "/issues/active/") || raft != layer.Raft || !r.raftActiveOnMainAt(mainSHA, raft) {
			return stateutil.CLIFailf("%s: %s is not active on origin/main: refusing to approve on origin/%s", id, layer.Raft, layerName)
		}
		root := ""
		if t := r.at(baseSHA); t != nil {
			root = rootOfDir(f.dir, t.reg.Roots())
		}
		w := c.originLayerWork(id, f, layerName, root)
		if rawGuesses, ok := files[query.GuessesFile]; ok {
			if _, err := query.ParseGuesses(rawGuesses); err != nil {
				return stateutil.CLIFailf("%s: %s/%s: %s", id, f.dir, query.GuessesFile, err)
			}
		}
		parts, err := query.BuildContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile])
		if err != nil {
			return stateutil.CLIFailf("%s: %s", id, err)
		}
		hash := query.HashContract(parts)
		if c.ownerWantHash != "" && hash != c.ownerWantHash {
			return stateutil.CLIFailf("%s: hash mismatch (expected %s, current %s)", id, c.ownerWantHash, hash)
		}
		if attempt == 1 {
			initialHash = hash
			initialBaseSHA = baseSHA
		} else {
			if hash != initialHash {
				return stateutil.CLIFailf("%s: origin/%s moved and its contract changed (was %.12s, now %.12s): re-run zn approve %s", id, layerName, initialHash, hash, id)
			}
			if baseSHA != initialBaseSHA {
				if err := checkSequesteredUnchanged(c.ctx, c.env, id, initialBaseSHA, baseSHA, "on retry"); err != nil {
					return err
				}
			}
		}
		var rows []query.ApprovalRow
		if was, ok := files[query.ApprovalFile]; ok {
			rows, err = query.ParseApproval(was)
			if err != nil {
				return stateutil.CLIFailf("%s: %s does not parse: %s", id, w.path, err)
			}
		}
		lastWhen := ""
		if len(rows) > 0 {
			lastWhen = rows[len(rows)-1].When
		}
		entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, mainSHA)
		if err != nil {
			return err
		}
		latestRework := ""
		reworkedSince := false
		if len(entries) > 0 {
			latestRework = entries[len(entries)-1].When
			layerState, patch, _, lerr := guardutil.LayerReworkState(c.ctx, c.env.RepoRoot, c.env.Environ, raft, id, map[int]string{layer.Position: baseSHA})
			if lerr != nil {
				return lerr
			}
			designHash, hasDesignHash := "", false
			if dParts, derr := query.BuildDesignReworkContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile]); derr == nil {
				designHash, hasDesignHash = query.HashContract(dParts), true
			}
			st := stateutil.EvalReworkState(entries, cli.LenientFront(doc)["design"] == "ready", hash, true, designHash, hasDesignHash, layerState, patch, lastWhen)
			if err := w.refuseOpenRework(st, ": finish the rework before approving"); err != nil {
				return err
			}
			reworkedSince = st.HasSince
		}
		needsPostCode := false
		var accSummary []string
		var postApprovalEdits []string
		tr, terr := store.OpenTracker(c.env.RepoRoot)
		if terr != nil {
			return stateutil.CLIFailf("%s: acceptance check failed: %s", id, terr)
		}
		if r.isBuiltLayerRef(raft, id) && r.collapsedRaftMode(tr, raft, id, doc) == "both" {
			provTxt, _, _ := r.text(baseSHA, w.rec)
			needsPostCode = !trackerfmt.HasPostCodeApproval(provTxt, hash)
		}
		sum, revName, aerr := query.CollectAcceptanceSummary(c.ctx, c.env.RepoRoot, c.env.Environ, tr, w.item, "", baseSHA, 0)
		if aerr != nil {
			return stateutil.CLIFailf("%s: acceptance check failed: %s", id, aerr)
		}
		accSummary = trackerfmt.FormatAcceptanceSummary(sum, revName)
		for _, rep := range sum.Reports {
			if rep.NeedsReapproval {
				postApprovalEdits = append(postApprovalEdits, rep.Change.RelPath)
			}
		}
		if len(rows) > 0 && len(query.ChangedParts(rows[len(rows)-1], parts)) == 0 && !reworkedSince && !needsPostCode && len(postApprovalEdits) == 0 {
			for _, line := range accSummary {
				c.say("%s", line)
			}
			c.say("%s is already approved on origin/%s", id, layerName)
			return nil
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
			return err
		}
		if attempt == 1 {
			for _, line := range accSummary {
				c.say("%s", line)
			}
			page := explainer.PagePath(f.dir)
			html, _, hasPage := stateutil.TryGit(c.ctx, c.env, "show", baseSHA+":"+page)
			if err := w.confirmExplainerHTML(html, page, hash, query.TouchedModules(doc), hasPage); err != nil {
				return err
			}
			// Re-fetch and confirm the contract did not change while the page was open.
			if _, _, ok := stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin", "refs/heads/"+layerName+":refs/remotes/origin/"+layerName); ok {
				if reSHA, rerr := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--verify", "refs/remotes/origin/"+layerName+"^{commit}"); rerr == nil && reSHA != baseSHA {
					if _, reFiles, rePromoted, ferr := r.refFiles(reSHA, id); ferr == nil {
						if reParts, perr := query.BuildContract(reFiles[id+".md"], reFiles["check.sh"], deliveryutil.ReadyCheckSpecs(reFiles, rePromoted), reFiles[query.GuessesFile]); perr == nil {
							if reHash := query.HashContract(reParts); reHash != hash {
								return stateutil.CLIFailf("%s: the contract changed while the page was open (was %.12s, now %.12s): nothing recorded", id, hash, reHash)
							}
						}
					}
					if err := checkSequesteredUnchanged(c.ctx, c.env, id, initialBaseSHA, reSHA, "while the page was open"); err != nil {
						return err
					}
					baseSHA = reSHA
				}
			}
		}
		newest, approvalText, err := nextApproval(id, rows, who, parts, latestRework)
		if err != nil {
			return err
		}
		provWas, provOK, err := r.text(baseSHA, w.rec)
		if err != nil {
			return err
		}
		minute := newest.When[:10] + " " + newest.When[11:16]
		detail := approvedDetail(newest.Hash)
		if r.isBuiltLayerRef(layer.Raft, id) {
			detail = approvedDetailFor(newest.Hash, true)
		}
		detail = stampProfile(c.env.Environ, detail)
		matched := &stateutil.ProvenanceRow{When: minute, Event: "approved", Actor: stateutil.ProvenanceHuman(who), Detail: detail}
		record, err := stateutil.RecordProvenance(provWas, provOK, id, "approved", matched.Actor, matched.Detail, minute)
		if err != nil {
			return stateutil.CLIFailf("%s: %s", id, err)
		}
		changes := []gitx.TreeChange{
			{Path: w.path, Content: []byte(approvalText), Mode: "100644"},
			{Path: w.rec, Content: []byte(record), Mode: "100644"},
		}
		candidate, err := gitx.PlumbingCommit(c.ctx, c.env.RepoRoot, changes, gitx.CommitOptions{
			Parent:  baseSHA,
			Message: "tracker: approve " + id,
			Env:     c.env.Environ,
		})
		if err != nil {
			return stateutil.CLIFailf("%s: could not build approval commit for origin/%s: %s", id, layerName, err)
		}
		if _, words, ok := stateutil.TryGit(c.ctx, c.env, "push", "-q", "origin", candidate+":refs/heads/"+layerName); ok {
			if tracking, _, tok := stateutil.TryGit(c.ctx, c.env, "rev-parse", "-q", "--verify", "refs/remotes/origin/"+layerName); !tok || tracking != candidate {
				if uerr := gitx.UpdateRefEnv(c.ctx, c.env.RepoRoot, c.env.Environ, "refs/remotes/origin/"+layerName, candidate, baseSHA); uerr != nil {
					c.warn("%s: origin/%s tracking ref was not updated: %v", id, layerName, uerr)
				}
			}
			stateutil.LiveEmit(c.ctx, c.env, "approved", stateutil.LiveFields{Unit: id, Raft: raft})
			deliveryutil.NotePushed(c.ctx, c.env, layerName, candidate)
			if c.ownerMode {
				c.ownerRaft = raft
				c.ownerLanded = false
			}
			c.say("approved %s %s on origin/%s", id, newest.Hash, layerName)
			c.say("It lands with %s: pushed to origin/%s, nothing to publish.", raft, layerName)
			return nil
		} else if !isNonFastForward(words) {
			return stateutil.CLIFailf("%s: failed to push approval to origin/%s: %s", id, layerName, stateutil.RemoteWords(c.ctx, c.env.RepoRoot, c.env.Environ, words))
		} else if attempt == originLayerMaxTries {
			return stateutil.CLIFailf("%s: push to origin/%s rejected as non-fast-forward after %d tries: %s", id, layerName, originLayerMaxTries, stateutil.RemoteWords(c.ctx, c.env.RepoRoot, c.env.Environ, words))
		}
	}
	return nil
}

// mainWork is the work of an issue whose design is on origin/main: no checkout holds it, so it records nothing on disk.
func (c *command) mainWork(id string, f *folder, where string) *work {
	return &work{command: c, id: id, top: "", where: where, item: store.Item{ID: id, Kind: store.KindIssue, State: store.StateBacklog, Dir: f.dir, Doc: f.dir + "/" + id + ".md"},
		path: f.dir + "/" + query.ApprovalFile, rec: f.dir + "/" + provenanceFile}
}

// approveMainPlumbing records an approval of origin/main's design and publishes it, with no worktree: the rows are
// rendered from origin/main's own files, every refusal of a recorded approval is made first, and the commit goes by
// publish.Commit. When it cannot be published, the commit is kept in refs/zn/pending-approve/<id> for --publish.
func (c *command) approveMainPlumbing(id string, r *reader, main *Copy) error {
	// a stale pending approval (of a design origin/main no longer holds) gives way to this one
	if _, ok := r.git("rev-parse", "-q", "--verify", pendingRef(id)); ok {
		if _, words, ok := stateutil.TryGit(c.ctx, c.env, "update-ref", "-d", pendingRef(id)); !ok {
			return stateutil.CLIFailf("%s: %s cannot be removed: %s", id, pendingRef(id), words)
		}
	}
	f, files, promoted, err := r.originFiles(id)
	if err != nil {
		return stateutil.CLIFailf("%s: %s", id, err)
	}
	w := c.mainWork(id, f, mainPlace)
	doc := files[id+".md"]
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
		return err
	}
	who, err := w.who()
	if err != nil {
		return err
	}
	parts, err := query.BuildContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile])
	if err != nil {
		return stateutil.CLIFailf("%s: %s", id, err)
	}
	if c.ownerWantHash != "" {
		if live := query.HashContract(parts); live != c.ownerWantHash {
			return stateutil.CLIFailf("%s: hash mismatch (expected %s, current %s)", id, c.ownerWantHash, live)
		}
	}
	var rows []query.ApprovalRow
	if was, ok := files[query.ApprovalFile]; ok {
		if rows, err = query.ParseApproval(was); err != nil {
			rows = nil // its rows cannot be read, so none is lost
			c.say("%s: origin/main's %s does not parse: this approval replaces it", id, w.path)
		}
	}
	lastWhen := ""
	if len(rows) > 0 {
		lastWhen = rows[len(rows)-1].When
	}
	entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, originMain)
	if err != nil {
		return err
	}
	latestRework := ""
	if len(entries) > 0 {
		latestRework = entries[len(entries)-1].When
		st := stateutil.EvalReworkState(entries, main.Ready, main.Hash, main.HasHash, main.DesignHash, main.HasDesignHash, "backlog", "", lastWhen)
		if err := w.refuseOpenRework(st, ": finish the rework before approving"); err != nil {
			return err
		}
	}
	newest, approvalText, err := nextApproval(id, rows, who, parts, latestRework)
	if err != nil {
		return err
	}
	when, hash := newest.When, newest.Hash
	page := explainer.PagePath(f.dir)
	html, _, hasPage := stateutil.TryGit(c.ctx, c.env, "show", originMain+":"+page)
	if err := w.confirmExplainerHTML(html, page, hash, query.TouchedModules(doc), hasPage); err != nil {
		return err
	}
	if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
		_, _, _ = stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin", "main")
		if r2, rerr := newReader(c.ctx, c.env); rerr == nil {
			if _, reFiles, rePromoted, ferr := r2.originFiles(id); ferr == nil {
				if reParts, perr := query.BuildContract(reFiles[id+".md"], reFiles["check.sh"], deliveryutil.ReadyCheckSpecs(reFiles, rePromoted), reFiles[query.GuessesFile]); perr == nil {
					if reHash := query.HashContract(reParts); reHash != hash {
						return stateutil.CLIFailf("%s: the contract changed while the page was open (was %.12s, now %.12s): nothing recorded", id, hash, reHash)
					}
				}
			}
		}
	}
	provWas, provOK, err := r.text(originMain, w.rec)
	if err != nil {
		return err
	}
	minute := when[:10] + " " + when[11:16]
	detail := stampProfile(c.env.Environ, approvedDetail(hash))
	matched := &stateutil.ProvenanceRow{When: minute, Event: "approved", Actor: stateutil.ProvenanceHuman(who), Detail: detail}
	record, err := stateutil.RecordProvenance(provWas, provOK, id, "approved", matched.Actor, matched.Detail, minute)
	if err != nil {
		return stateutil.CLIFailf("%s: %s", id, err)
	}
	c.say("%s: approving in %s", id, originMain)
	stateutil.LiveEmit(c.ctx, c.env, "approved", stateutil.LiveFields{Unit: id})
	c.say("approved %s %s on origin/main's design", id, hash)
	if err := w.publishing(); err != nil {
		return c.keepPending(w, approvalText, record, err)
	}
	w.warnPageNotOnMain(r)
	if err := w.publishWith(newest, matched); err != nil {
		return c.keepPending(w, approvalText, record, err)
	}
	c.afterPublish(id)
	return nil
}

// keepPending keeps a recorded approval that did not publish in refs/zn/pending-approve/<id>: one plumbing commit on
// origin/main holding the new approval.md and provenance.md, no worktree. why is the publish's refusal, returned.
func (c *command) keepPending(w *work, approvalText, record string, why error) error {
	base, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--verify", originMain+"^{commit}")
	if err != nil {
		return err
	}
	changes := []gitx.TreeChange{{Path: w.path, Content: []byte(approvalText), Mode: "100644"}, {Path: w.rec, Content: []byte(record), Mode: "100644"}}
	if _, err := gitx.PlumbingCommit(c.ctx, c.env.RepoRoot, changes, gitx.CommitOptions{Parent: base, Message: "tracker: approve " + w.id, UpdateRef: pendingRef(w.id), Env: c.env.Environ}); err != nil {
		return stateutil.CLIFailf("%s: the approval could not be kept in %s: %s (the publish refused: %s)", w.id, pendingRef(w.id), err, why)
	}
	return why
}

// publishPending publishes the approval refs/zn/pending-approve/<id> keeps, exactly as it was recorded, and removes
// the ref once it counts.
func (c *command) publishPending(id string, r *reader) error {
	ref := pendingRef(id)
	f, files, promoted, err := r.originFiles(id)
	if err != nil {
		return stateutil.CLIFailf("%s: %s", id, err)
	}
	w := c.mainWork(id, f, mainPlace)
	text, ok, err := r.text(ref, w.path)
	if err != nil || !ok {
		return stateutil.CLIFailf("%s has no recorded approval to publish. Run zn approve %s.", id, id)
	}
	rows, err := query.ParseApproval(text)
	if err != nil || len(rows) == 0 {
		return stateutil.CLIFailf("%s: %s in %s does not parse", id, w.path, ref)
	}
	newest := rows[len(rows)-1]
	var matched *stateutil.ProvenanceRow
	if prov, ok, _ := r.text(ref, w.rec); ok {
		if list, err := stateutil.ParseProvenance(prov); err == nil {
			actor, detail := stateutil.ProvenanceHuman(newest.Who), approvedDetail(newest.Hash)
			for i := len(list) - 1; i >= 0; i-- {
				if list[i].Event == "approved" && list[i].Actor == actor && approvedDetailMatches(list[i].Detail, detail) {
					row := list[i]
					matched = &row
					break
				}
			}
		}
	}
	entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, originMain)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		designHash, hasDesignHash := "", false
		if dParts, derr := query.DesignReworkPartsOf(id, files, promoted); derr == nil {
			designHash, hasDesignHash = query.HashContract(dParts), true
		}
		st := stateutil.EvalReworkState(entries, true, newest.Hash, true, designHash, hasDesignHash, "backlog", "", newest.When)
		if st.Open {
			return stateutil.CLIFailf("%s: rework W%d (%s) is still open", id, st.OpenEntry.N, st.OpenEntry.Stage)
		}
		if st.HasSince {
			return stateutil.CLIFailf("%s: reworked since approval (W%d). Run zn approve %s again.", id, st.Since, id)
		}
	}
	c.say("%s: publishing from %s", id, ref)
	if err := w.publishing(); err != nil {
		return err
	}
	if err := w.publishWith(newest, matched); err != nil {
		return err
	}
	if _, words, ok := stateutil.TryGit(c.ctx, c.env, "update-ref", "-d", ref); !ok {
		c.warn("%s: %s could not be removed (%s); it is no longer needed", id, ref, words)
	}
	c.afterPublish(id)
	return nil
}

// afterPublish brings a clean main checkout up to what was published, so `./zn approve <id> --check`, which reads it,
// passes at once.
func (c *command) afterPublish(id string) {
	if inMain, err := cli.InMainCheckout(c.ctx, c.env.RepoRoot, c.env.Environ); err == nil && inMain {
		if words, _ := stateutil.PullMain(c.ctx, c.env); words != "" {
			c.warn("%s: the main checkout was not brought up to origin/main: %s", id, words)
		}
	}
}
