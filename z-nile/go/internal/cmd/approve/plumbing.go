package approve

import (
	"fmt"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/plumbing"
	"znile/internal/store"
)

// mainPlace is how the messages name an approval recorded on origin/main's design and kept in its pending ref.
const mainPlace = "origin/main (pending ref)"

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
	return fmt.Sprintf("%s is prepared in its stage but not landed: run ./zn land --prep %s first", id, id)
}

// originFiles is the issue's folder on origin/main: its texts by name, the promoted specs, and the item it is.
func (r *reader) originFiles(id string) (*folder, map[string]string, map[string]string, error) {
	t := r.at(originMain)
	if t == nil {
		return nil, nil, nil, fmt.Errorf("origin/main cannot be read")
	}
	f := t.folderOf(id)
	if f == nil {
		return nil, nil, nil, fmt.Errorf("%s is not on origin/main", id)
	}
	if err := r.fetch(originMain, f.files); err != nil {
		return nil, nil, nil, err
	}
	files, promoted := map[string]string{}, map[string]string{}
	for _, p := range f.files {
		if rel, ok := strings.CutPrefix(p, f.dir+"/"); ok {
			files[rel] = r.blobs[originMain+":"+p]
		} else {
			promoted[strings.TrimPrefix(p, f.promoted+"/")] = r.blobs[originMain+":"+p]
		}
	}
	return f, files, promoted, nil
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
	doc, ok := files[id+".md"]
	if !ok || cli.LenientFront(doc)["design"] != "ready" {
		return stateutil.CLIFailf("%s is not design: ready", id)
	}
	if pending := stateutil.OpenWaiting(doc); len(pending) > 0 {
		return stateutil.CLIFailf("%s has an unruled open-list bullet (%s): rule each under ## Open to the human, then ./zn approve %s", id, strings.Join(pending, ", "), id)
	}
	if gap := stateutil.GuessedProblem(id, doc, id, func(other string) (string, bool) {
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
	}); gap != "" {
		return stateutil.CLIFail(gap)
	}
	if _, ok := files["check.sh"]; !ok {
		return stateutil.CLIFailf("%s has no check.sh", id)
	}
	who, err := w.who()
	if err != nil {
		return err
	}
	parts, err := query.BuildContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile])
	if err != nil {
		return stateutil.CLIFailf("%s: %s", id, err)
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
		st := stateutil.EvalReworkState(entries, main.Ready, main.Hash, main.HasHash, "backlog", "", lastWhen)
		if st.Open {
			return stateutil.CLIFailf("%s: rework W%d (%s) is still open: finish the rework before approving", id, st.OpenEntry.N, st.OpenEntry.Stage)
		}
	}
	when := stateutil.AfterISO(time.Now().UTC().Format(isoStamp), latestRework)
	hash := query.HashContract(parts)
	newest := query.ApprovalRow{When: when, Who: who, Hash: hash, Parts: query.PartHashes(parts)}
	approvalText, err := query.RenderApproval(append(rows, newest))
	if err != nil {
		return stateutil.CLIFailf("%s: %s", id, err)
	}
	provWas, provOK, err := r.text(originMain, w.rec)
	if err != nil {
		return err
	}
	minute := when[:10] + " " + when[11:16]
	matched := &stateutil.ProvenanceRow{When: minute, Event: "approved", Actor: stateutil.ProvenanceHuman(who), Detail: approvedDetail(hash)}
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
	f, _, _, err := r.originFiles(id)
	if err != nil {
		return stateutil.CLIFailf("%s: %s", id, err)
	}
	w := c.mainWork(id, f, mainPlace)
	text, ok, err := r.text(ref, w.path)
	if err != nil || !ok {
		return stateutil.CLIFailf("%s has no recorded approval to publish. Run ./zn approve %s.", id, id)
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
				if list[i].Event == "approved" && list[i].Actor == actor && list[i].Detail == detail {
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
		st := stateutil.EvalReworkState(entries, true, newest.Hash, true, "backlog", "", newest.When)
		if st.Open {
			return stateutil.CLIFailf("%s: rework W%d (%s) is still open", id, st.OpenEntry.N, st.OpenEntry.Stage)
		}
		if st.HasSince {
			return stateutil.CLIFailf("%s: reworked since approval (W%d). Run ./zn approve %s again.", id, st.Since, id)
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
