package approve

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"znile/internal/approvalrules"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/dispatch"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/trace"
	"znile/internal/fsx"
	"znile/internal/store"
)

const (
	// DigestFile stores the low-risk digest snapshot covered by an approval run.
	DigestFile   = "digest.tsv"
	digestHead   = "id\trule\thash\ttitle"
	digestTicket = "digest"
)

// DigestRow is one covered low-risk ticket recorded in digest.tsv.
type DigestRow struct {
	ID    string
	Rule  string
	Hash  string
	Title string
}

var nonFailureDispatchOutcomes = map[string]bool{
	"ok":                true,
	"awaiting-approval": true,
	"awaiting-land":     true,
	"quota":             true,
}

// RenderDigest formats rows as digest.tsv sorted by ticket ID.
func RenderDigest(rows []DigestRow) string {
	sorted := slices.Clone(rows)
	slices.SortFunc(sorted, func(a, b DigestRow) int {
		return strings.Compare(a.ID, b.ID)
	})
	cells := make([][]string, 0, len(sorted))
	for _, r := range sorted {
		cells = append(cells, []string{r.ID, r.Rule, r.Hash, r.Title})
	}
	return renderTable(digestHead, cells)
}

// ParseDigest parses and validates digest.tsv.
func ParseDigest(text string) ([]DigestRow, error) {
	rows, err := parseTable(text, digestHead, DigestFile)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(rows))
	out := make([]DigestRow, 0, len(rows))
	for _, c := range rows {
		switch {
		case !ValidTicket(c[0]):
			return nil, fmt.Errorf("%s: %q is not a ticket id", DigestFile, c[0])
		case seen[c[0]]:
			return nil, fmt.Errorf("%s: %s is listed twice", DigestFile, c[0])
		case strings.TrimSpace(c[1]) == "":
			return nil, fmt.Errorf("%s: %s has no rule id", DigestFile, c[0])
		case strings.TrimSpace(c[2]) == "":
			return nil, fmt.Errorf("%s: %s has no contract hash", DigestFile, c[0])
		}
		seen[c[0]] = true
		out = append(out, DigestRow{ID: c[0], Rule: c[1], Hash: c[2], Title: c[3]})
	}
	return out, nil
}

// WriteDigest writes digest.tsv into the run directory using atomic rename.
func WriteDigest(root, run string, rows []DigestRow) error {
	dir := RunDir(root, run)
	if dir == "" {
		return fmt.Errorf("%s is not a run id", run)
	}
	return fsx.ReplaceFile(filepath.Join(dir, DigestFile), []byte(RenderDigest(rows)), 0o644)
}

func detectFailedCheck(r *reader, s *standing, item store.Item, raftID, mainRoot string) string {
	if mainRoot != "" {
		dispatchHome := spendutil.DispatchHomeAt(mainRoot)
		dirs := []string{filepath.Join(dispatchHome, item.ID)}
		if raftID != "" {
			dirs = append(dirs, filepath.Join(dispatchHome, raftID))
		}
		for _, dir := range dirs {
			attempts, err := dispatch.ReadAttemptTimes(dir)
			if err != nil {
				return "failed check (dispatch attempts unreadable)"
			}
			if len(attempts) > 0 {
				newest := attempts[len(attempts)-1]
				if !nonFailureDispatchOutcomes[newest.Outcome] {
					return "failed check (dispatch " + newest.Outcome + ")"
				}
			}
		}
	}
	if r != nil && s != nil {
		text, ok, err := r.read(s, item.Dir+"/results.txt")
		if err != nil {
			return "failed check (results.txt unreadable)"
		}
		if ok {
			for _, line := range strings.Split(text, "\n") {
				if strings.HasPrefix(line, "FAIL") {
					return "failed check (results.txt FAIL)"
				}
			}
			if _, parseErr := trace.ParseResults(text); parseErr != "" {
				return "failed check (results.txt unreadable)"
			}
		}
	}
	return ""
}

func parseTicketSize(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func buildDigestCandidate(r *reader, s *standing, item store.Item, raftID, mainRoot, doc string, front map[string]string, hash string) approvalrules.DigestCandidate {
	guessesErr := false
	if gText, gOK, gErr := r.read(s, item.Dir+"/"+query.GuessesFile); gErr != nil {
		guessesErr = true
	} else if gOK {
		if _, pErr := query.ParseGuesses(gText); pErr != nil {
			guessesErr = true
		}
	}
	meta := approvalrules.TicketMeta{
		ID:           item.ID,
		Type:         front["type"],
		Risk:         front["risk"],
		Tributary:    front["tributary"],
		ApprovalMode: s.fact.Mode,
		Size:         parseTicketSize(front["size"]),
		TouchedPaths: query.TouchedModules(doc),
	}
	notab := approvalrules.NotabilityInput{
		ApprovalState:   s.fact.Approval,
		Guesses:         s.fact.Guesses,
		GuessesParseErr: guessesErr,
		RejectCount:     len(s.rework),
		FailedCheck:     detectFailedCheck(r, s, item, raftID, mainRoot),
		StackHeld:       s.fact.StackHold != "",
		HasOpenToHuman:  len(stateutil.OpenWaiting(doc)) > 0,
	}
	return approvalrules.DigestCandidate{
		Meta:       meta,
		Title:      titleOf(doc),
		Hash:       hash,
		Place:      s.place,
		Why:        s.verdict.Why,
		Notability: notab,
	}
}

func (a *applier) applyDigestApprove(r Ruling) error {
	if r.Action != "approve" {
		a.refuse("digest: ruling must be approve, got %s", r.Action)
		return nil
	}
	found, err := ReadRun(a.root, a.run)
	if err != nil {
		return stateutil.CLIFailf("approve --apply: %s", err)
	}
	if len(found.Digest) == 0 {
		a.refuse("digest: run %s has no low-risk digest in %s", a.run, DigestFile)
		return nil
	}

	rulesByRoot := make(map[string]approvalrules.RulesFile)
	rulesErrByRoot := make(map[string]error)
	getRules := func(root string) (approvalrules.RulesFile, error) {
		if rf, ok := rulesByRoot[root]; ok {
			return rf, rulesErrByRoot[root]
		}
		rf, _, lerr := loadRulesFromOrigin(a.ctx, a.env, root)
		rulesByRoot[root] = rf
		rulesErrByRoot[root] = lerr
		if lerr != nil {
			a.warn("%s/%s: %v (failing closed to high-risk)", root, approvalrules.FileName, lerr)
		}
		return rf, lerr
	}

	type verifiedItem struct {
		row     DigestRow
		subject *subject
		title   string
		rule    string
		hash    string
	}
	var verified []verifiedItem
	for _, row := range found.Digest {
		s, dropReason, lerr := a.lookQuiet(row.ID)
		if lerr != nil {
			return lerr
		}
		if dropReason != "" || s == nil {
			a.warn("digest %s: dropped %s (%s); left waiting for one-at-a-time approval", a.run, row.ID, dropReason)
			continue
		}
		if s.now.verdict.State != "waits" {
			a.warn("digest %s: dropped %s (no longer waits: %s)", a.run, row.ID, s.now.verdict.Why)
			continue
		}
		if s.queued.Hash == "-" || !s.now.copy.HasHash || s.now.copy.Hash != row.Hash || s.now.copy.Hash != s.queued.Hash {
			a.warn("digest %s: dropped %s (contract hash changed since queue %s); left waiting for one-at-a-time approval", a.run, row.ID, a.run)
			continue
		}
		doc, ok, derr := s.reader.read(s.now, s.item.Doc)
		if derr != nil || !ok {
			a.warn("digest %s: dropped %s (document unreadable); left waiting for one-at-a-time approval", a.run, row.ID)
			continue
		}
		rf, rerr := getRules(s.item.Root)
		if rerr != nil {
			a.warn("digest %s: dropped %s (%s invalid); left waiting for one-at-a-time approval", a.run, row.ID, approvalrules.FileName)
			continue
		}
		front := cli.LenientFront(doc)
		cand := buildDigestCandidate(s.reader, s.now, s.item, s.raft, a.root, doc, front, s.now.copy.Hash)
		cls := approvalrules.Classify(cand.Meta, rf)
		if cls.Tier != approvalrules.TierLowRisk {
			a.warn("digest %s: dropped %s (no longer matches an owner-approved low-risk rule); left waiting for one-at-a-time approval", a.run, row.ID)
			continue
		}
		if reasons := approvalrules.NotabilityOf(cand.Notability); len(reasons) > 0 {
			a.warn("digest %s: dropped %s (notable: %s); left waiting for one-at-a-time approval", a.run, row.ID, strings.Join(reasons, ", "))
			continue
		}
		verified = append(verified, verifiedItem{
			row:     row,
			subject: s,
			title:   cand.Title,
			rule:    cls.RuleID,
			hash:    s.now.copy.Hash,
		})
	}
	if len(verified) == 0 {
		a.refuse("digest %s: no covered tickets remain eligible after re-verification; nothing approved", a.run)
		return nil
	}

	a.say("digest %s: covering %d low-risk ticket(s):", a.run, len(verified))
	verifiedIDs := make([]string, 0, len(verified))
	wantHashes := make(map[string]string, len(verified))
	for _, v := range verified {
		verifiedIDs = append(verifiedIDs, v.row.ID)
		wantHashes[v.row.ID] = v.hash
		a.say("  - %s %s [rule=%s, contract=%.12s]", v.row.ID, v.title, v.rule, v.hash)
	}
	if !a.confirm("Approve digest of %d ticket(s) listed above?", len(verified)) {
		a.tally.waiting++
		a.say("digest: nothing recorded; the ruling waits for a later zn approve --apply %s", a.run)
		return nil
	}
	batchCmd := &command{ctx: a.ctx, env: a.within(a.top, "ZN_APPROVE_RUN", a.run, "ZN_APPROVE_NO_DONE", "1"), opts: a.opts, wantHashes: wantHashes}
	if code := batchCmd.exit(batchCmd.batchPreconfirmed(verifiedIDs)); code != 0 {
		a.refuse("digest: batch approve failed (%d); nothing is marked applied: fix it, then zn approve --apply %s", code, a.run)
		return nil
	}
	a.tally.recorded++
	for _, v := range verified {
		if v.subject.item.State == store.StateActive || v.subject.now.copy.Active {
			rid := v.subject.raft
			if rid == "" {
				rid = v.subject.now.copy.Raft
			}
			if rid != "" && !slices.Contains(a.touchedRafts, rid) {
				a.touchedRafts = append(a.touchedRafts, rid)
			}
		}
	}
	return a.mark(r, "recorded")
}

func (c *command) buildUnitOf() map[string]string {
	unitOf := map[string]string{}
	if tracker, terr := store.OpenTracker(c.env.RepoRoot); terr == nil {
		if list, uerr := universe(c.env.RepoRoot, tracker); uerr == nil {
			for _, tk := range list {
				if tk.unit != "" && tk.unit != tk.item.ID {
					unitOf[tk.item.ID] = tk.unit
				}
			}
		}
	}
	if r, rerr := newReader(c.ctx, c.env); rerr == nil {
		for rid, rRoot := range r.originActiveRafts() {
			if name, ref := r.originTopLayer(rid); name != "" {
				if t := r.at(ref); t != nil {
					prefix := rRoot + "/issues/active/"
					for _, p := range t.under(rRoot + "/issues/active") {
						if rel, ok := strings.CutPrefix(p, prefix); ok {
							if mid, file, okF := strings.Cut(rel, "/"); okF && store.IsIssueID(mid) && file == mid+".md" {
								if txt, okT, _ := r.text(ref, p); okT && cli.LenientFront(txt)["raft"] == rid {
									unitOf[mid] = rid
								}
							}
						}
					}
				}
			}
		}
	}
	return unitOf
}

func (c *command) digestApply(run string) (int, error) {
	if err := c.refuseAgent(run, "zn approve --digest "+run); err != nil {
		return 0, err
	}
	mainRoot, err := cli.MainRoot(c.ctx, c.env.RepoRoot, c.env.Environ)
	if err != nil {
		return 0, err
	}
	found, err := ReadRun(mainRoot, run)
	if err != nil {
		return 0, stateutil.CLIFailf("approve --digest: %s", err)
	}
	if len(found.Digest) == 0 {
		return 0, stateutil.CLIFailf("approve --digest: run %s has no low-risk digest in %s", run, DigestFile)
	}
	r := Ruling{Ticket: digestTicket, Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}
	if slices.ContainsFunc(found.Applied, func(ap Applied) bool { return ap.answers(r) }) {
		c.say("%s: digest ruling already applied", run)
		return 0, nil
	}
	unitOf := c.buildUnitOf()
	inDigest := func(id string) bool {
		return slices.ContainsFunc(found.Digest, func(d DigestRow) bool { return d.ID == id })
	}
	for _, old := range found.Rulings {
		if old.Ticket == digestTicket && old.Action == "approve" {
			continue
		}
		if inDigest(old.Ticket) {
			return 0, stateutil.CLIFailf("approve --digest: run %s has conflicting ruling for %s (%s) overlapping %s", run, old.Ticket, old.Action, DigestFile)
		}
		if store.IsRaftID(old.Ticket) {
			for _, d := range found.Digest {
				if unitOf[d.ID] == old.Ticket {
					return 0, stateutil.CLIFailf("approve --digest: run %s has conflicting raft ruling for %s overlapping digest member %s", run, old.Ticket, d.ID)
				}
			}
		}
	}
	top, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--show-toplevel")
	if err != nil {
		return 0, err
	}
	if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
		c.fetchMain()
		if qr, qerr := newReader(c.ctx, c.env); qerr == nil && qr.needsOriginFetch() {
			_, _, _ = stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin")
		}
	}
	a := &applier{command: c, run: run, root: mainRoot, top: top, done: found.Applied, queue: found.Queue, reworked: make(map[string]bool)}
	if err := a.applyDigestApprove(r); err != nil {
		return 0, err
	}
	if code, err := a.autoLandTouchedRafts(); err != nil || code != 0 {
		return code, err
	}
	if a.tally.refused > 0 {
		return 1, nil
	}
	return 0, nil
}
