package approve

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"znile/internal/agentenv"
	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/questions"
	"znile/internal/store"
)

var (
	ownerHex64Re  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	ownerItemIDRe = regexp.MustCompile(`^[fdcR][0-9]{4}$`)
)

type exitCodeError struct {
	code int
	msg  string
}

func (e exitCodeError) Error() string { return e.msg }

func ownerErr(code int, format string, args ...any) error {
	return exitCodeError{code: code, msg: fmt.Sprintf(format, args...)}
}

func refuseAgentNoTTY(what, hint string, env []string) error {
	lead := ""
	if what != "" {
		lead = what + ": "
	}
	if cli.EnvLookup(env, "ZN_DISPATCH") != "" {
		return ownerErr(3, "%sapprove is refused while ZN_DISPATCH is set. Run %s yourself, in a terminal.", lead, hint)
	}
	if session := cli.EnvLookup(env, "ZN_APPROVE_SESSION"); session != "" {
		return ownerErr(3, "%sapprove is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records an approval. Write rulings with zn approve --ruling, then ask the person to run zn approve --apply %s in a terminal.", lead, session)
	}
	if marker := agentenv.FirstSet(func(k string) string { return cli.EnvLookup(env, k) }, agentenv.Markers); marker != "" {
		return ownerErr(3, "%sapprove is refused inside an agent session (%s is set): only the person records an approval, in their own terminal.", lead, marker)
	}
	return nil
}

func sameQKeys(a, b []livefacts.QuestionKey) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func hasUnansweredQuestion(qs []livefacts.QuestionEntry) bool {
	for _, q := range qs {
		if !q.Answered {
			return true
		}
	}
	return false
}

func questionMeta(root string, tracker *store.Tracker, id string) (title, project, tributary string) {
	title = id
	if tracker == nil {
		return title, "", ""
	}
	item, err := tracker.Find(id)
	if err != nil || item == nil {
		return title, "", ""
	}
	if p, ok := tracker.Registry.ProjectOf(item.Root); ok {
		project = p.Name
	}
	if raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(item.Doc))); rerr == nil {
		fm := cli.LenientFront(string(raw))
		if fm["title"] != "" {
			title = fm["title"]
		}
		tributary = fm["tributary"]
	}
	return title, project, tributary
}

// collectQuestions gathers all dispatch and open-tracker questions.md entries plus project names.
func collectQuestions(root string) ([]livefacts.QuestionEntry, []string) {
	var projs []string
	if reg, err := projects.Load(root); err == nil {
		for _, p := range reg.Projects {
			projs = append(projs, p.Name)
		}
	}
	if projs == nil {
		projs = []string{}
	}
	tracker, _ := store.OpenTracker(root)
	out := []livefacts.QuestionEntry{}

	for _, entry := range questions.DispatchQuestionFiles(root) {
		title, project, tributary := questionMeta(root, tracker, entry.ID)
		secs := entry.Parsed.Sections
		if secs == nil {
			secs = []questions.Section{}
		}
		out = append(out, livefacts.QuestionEntry{
			ID:        entry.ID,
			Title:     title,
			Project:   project,
			Tributary: tributary,
			Source:    "dispatch",
			Path:      entry.Path,
			SHA256:    entry.Parsed.SHA256,
			Raw:       entry.Raw,
			Sections:  secs,
			Answered:  entry.Parsed.Answered,
		})
	}

	if tracker != nil {
		for _, kind := range []store.Kind{store.KindIssue, store.KindRaft} {
			items, err := tracker.All(kind)
			if err != nil {
				continue
			}
			for _, item := range items {
				if item.State == store.StateDone {
					continue
				}
				docRaw, derr := os.ReadFile(filepath.Join(root, filepath.FromSlash(item.Doc)))
				if derr != nil {
					continue
				}
				fm := cli.LenientFront(string(docRaw))
				if cli.IsClosed(fm) {
					continue
				}
				qRel := item.Dir + "/questions.md"
				qAbs := filepath.Join(root, filepath.FromSlash(qRel))
				st, serr := os.Stat(qAbs)
				if serr != nil || !st.Mode().IsRegular() {
					continue
				}
				raw, rerr := os.ReadFile(qAbs)
				if rerr != nil {
					continue
				}
				text := string(raw)
				parsed := questions.Parse(text)
				secs := parsed.Sections
				if secs == nil {
					secs = []questions.Section{}
				}
				title := fm["title"]
				if title == "" {
					title = item.ID
				}
				project := ""
				if p, ok := tracker.Registry.ProjectOf(item.Root); ok {
					project = p.Name
				}
				out = append(out, livefacts.QuestionEntry{
					ID:        item.ID,
					Title:     title,
					Project:   project,
					Tributary: fm["tributary"],
					Source:    "tracker",
					Path:      filepath.ToSlash(qRel),
					SHA256:    parsed.SHA256,
					Raw:       text,
					Sections:  secs,
					Answered:  parsed.Answered,
				})
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].ID != out[j].ID {
			return out[i].ID < out[j].ID
		}
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].Path < out[j].Path
	})
	return out, projs
}

func (c *command) refreshFactsAfterOwner(mainRoot string) {
	if _, err := RefreshAll(c.ctx, c.env, mainRoot); err != nil {
		c.warn("warning: approval facts not refreshed (%s)", firstLine(err))
	}
	if err := board.RefreshThemesAndUnits(c.ctx, c.env, mainRoot); err != nil {
		c.warn("warning: theme facts not refreshed (%s)", firstLine(err))
	}
	stateutil.LiveFactsPoke(c.ctx, c.env, "approvals")
}

// ownerApply implements `zn approve --owner-apply <id> --hash <hash> [--run <run>]`.
func (c *command) ownerApply(args []string) (int, error) {
	if slices.Contains(args, "-h") || slices.Contains(args, "--help") {
		c.say(usageHelp)
		return 0, nil
	}
	pos, opts := cli.ParseFlags(args, map[string]bool{
		"--owner-apply": true,
		"--hash":        true,
		"--run":         true,
	})
	if k := unknown(opts, "--owner-apply", "--hash", "--run"); k != "" {
		return 0, ownerErr(2, "usage: approve --owner-apply <id> --hash <64-hex> [--run <run>] (unknown option %s)", k)
	}
	if len(pos) != 0 {
		return 0, ownerErr(2, "usage: approve --owner-apply <id> --hash <64-hex> [--run <run>]")
	}
	if len(opts["--owner-apply"]) == 0 || len(opts["--hash"]) == 0 {
		return 0, ownerErr(2, "usage: approve --owner-apply <id> --hash <64-hex> [--run <run>]")
	}
	id := strings.TrimSpace(opts["--owner-apply"][0])
	wantHash := strings.TrimSpace(opts["--hash"][0])
	runID := ""
	if has(opts, "--run") {
		runID = strings.TrimSpace(opts["--run"][0])
	}
	if !store.IsIssueID(id) {
		return 0, ownerErr(2, "invalid issue id %q", id)
	}
	if !ownerHex64Re.MatchString(wantHash) {
		return 0, ownerErr(2, "invalid --hash %q (want 64 lowercase hex)", wantHash)
	}
	if runID != "" && !ValidRun(runID) {
		return 0, ownerErr(2, "invalid --run %q", runID)
	}
	if err := refuseAgentNoTTY(id, "zn approve "+id, c.env.Environ); err != nil {
		return 0, err
	}

	top, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--show-toplevel")
	if err != nil {
		return 0, ownerErr(3, "%s", err)
	}
	c.fetchMain()
	r, err := newReader(c.ctx, c.env)
	if err != nil {
		return 0, ownerErr(3, "%s", err)
	}
	if mainAt, _ := r.atRev(originMain, id); r.needsOriginFetch() || (mainAt != nil && mainAt.Active) {
		_, _, _ = stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin")
		if r, err = newReader(c.ctx, c.env); err != nil {
			return 0, ownerErr(3, "%s", err)
		}
	}
	main, seen, err := r.load(id)
	if err != nil {
		return 0, ownerErr(3, "%s", err)
	}
	if main == nil && len(seen) == 0 {
		return 0, ownerErr(3, "%s is not found on origin/main or in any worktree", id)
	}

	// Check done/closed on origin/main before choosing place.
	if t := r.at(originMain); t != nil {
		if f := t.folderOf(id); f != nil {
			if strings.Contains(f.dir+"/", "/done/") {
				return 0, ownerErr(3, "%s is done on origin/main: cannot approve a done issue", id)
			}
			if doc, ok, _ := r.text(originMain, f.dir+"/"+id+".md"); ok && cli.IsClosed(cli.LenientFront(doc)) {
				return 0, ownerErr(3, "%s is closed on origin/main: cannot approve a closed issue", id)
			}
		}
	}

	entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, originMain)
	if err != nil {
		return 0, ownerErr(3, "%s", err)
	}
	if len(entries) > 0 {
		if err := c.markReworked(id, entries, main, seen); err != nil {
			return 0, ownerErr(3, "%s", err)
		}
	}
	if refused := c.stagedOnly(id, r, main); refused != "" {
		return 0, ownerErr(3, "%s", refused)
	}
	choice, refused := Choose(id, main, seen, false)
	if choice == nil {
		return 0, ownerErr(3, "%s", refused)
	}

	var chosen *Copy
	var docText string
	switch choice.Kind {
	case "main", "approved", "pending-main":
		chosen = main
		if t := r.at(originMain); t != nil {
			if f := t.folderOf(id); f != nil {
				docText, _, _ = r.text(originMain, f.dir+"/"+id+".md")
			}
		}
	case "worktree":
		at := slices.IndexFunc(seen, func(w Seen) bool { return w.Path == choice.Path })
		if at >= 0 {
			chosen = &seen[at].Copy
			if tracker, terr := store.OpenTracker(choice.Path); terr == nil {
				if item, gerr := tracker.Get(id); gerr == nil {
					if raw, rerr := os.ReadFile(filepath.Join(choice.Path, filepath.FromSlash(item.Doc))); rerr == nil {
						docText = string(raw)
					}
				}
			}
		}
	case "origin-layer":
		at := slices.IndexFunc(seen, func(w Seen) bool { return w.LayerRef == choice.Path })
		if at >= 0 {
			chosen = &seen[at].Copy
			if t := r.at(choice.Path); t != nil {
				if f := t.folderOf(id); f != nil {
					docText, _, _ = r.text(choice.Path, f.dir+"/"+id+".md")
				}
			}
		}
	}
	if chosen == nil {
		return 0, ownerErr(3, "%s: no approvable copy found", id)
	}
	// Eligibility checks BEFORE hash comparison.
	if !chosen.Ready {
		return 0, ownerErr(3, "%s is draft (not design: ready)", id)
	}
	if pending := stateutil.OpenWaiting(docText); len(pending) > 0 {
		return 0, ownerErr(3, "%s has an unruled open-list bullet (%s) under ## Open to the human", id, strings.Join(pending, ", "))
	}
	if chosen.Reworked {
		return 0, ownerErr(3, "%s has open rework: finish the rework before approving", id)
	}
	if !chosen.HasHash {
		return 0, ownerErr(3, "%s: cannot build contract hash", id)
	}
	if chosen.Hash != wantHash {
		return 0, ownerErr(3, "%s: hash mismatch (expected %s, current %s)", id, wantHash, chosen.Hash)
	}

	// Execute real approval across all 3 approveplace places with TTY bypassed (agentenv already enforced).
	// Explainer page validation (f0339) still runs and fails closed; only browser open and /dev/tty prompt are bypassed.
	savedTTY := c.opts.StdinIsTTY
	savedRead := c.opts.ReadTerminal
	savedOpen := c.opts.OpenPage
	savedWant := c.ownerWantHash
	savedMode := c.ownerMode
	c.opts.StdinIsTTY = func() bool { return true }
	c.opts.ReadTerminal = func() string { return "y" }
	c.opts.OpenPage = func(string) error { return nil }
	c.ownerWantHash = wantHash
	c.ownerMode = true
	c.ownerLanded = false
	c.ownerRaft = ""
	c.ownerDoneCode = 0
	code, perr := c.place(id, top, false)
	landed := c.ownerLanded
	raftID := c.ownerRaft
	doneCode := c.ownerDoneCode
	c.opts.StdinIsTTY = savedTTY
	c.opts.ReadTerminal = savedRead
	c.opts.OpenPage = savedOpen
	c.ownerWantHash = savedWant
	c.ownerMode = savedMode
	if perr != nil {
		return 0, ownerErr(3, "%s", perr.Error())
	}
	if code != 0 {
		if code == 1 {
			return 3, nil
		}
		return code, nil
	}
	if runID != "" {
		dir := filepath.Join(r.mainRoot(), ".cache", "approve", runID)
		if _, serr := os.Stat(dir); serr == nil {
			_ = AddApplied(r.mainRoot(), runID, Applied{
				Ticket:  id,
				Guess:   "-",
				Outcome: "recorded",
				When:    time.Now().UTC().Format(isoStamp),
			})
		}
	}
	c.refreshFactsAfterOwner(r.mainRoot())
	if doneCode != 0 {
		fmt.Fprintf(c.env.Stderr, "approval was recorded for %s, but zn done %s failed (exit %d)\n", id, raftID, doneCode)
		return 1, nil
	}
	reply := struct {
		Applied bool   `json:"applied"`
		Landed  bool   `json:"landed"`
		Raft    string `json:"raft,omitempty"`
	}{
		Applied: true,
		Landed:  landed,
		Raft:    raftID,
	}
	out, _ := json.Marshal(reply)
	fmt.Fprintln(c.env.Stdout, string(out))
	return 0, nil
}

type answerCandidate struct {
	source string
	path   string
	raw    string
	sha256 string
	abs    string
}

// ownerAnswer implements `zn approve --owner-answer <id> --hash <hash> [--source dispatch|tracker]`.
func (c *command) ownerAnswer(args []string) (int, error) {
	if slices.Contains(args, "-h") || slices.Contains(args, "--help") {
		c.say(usageHelp)
		return 0, nil
	}
	pos, opts := cli.ParseFlags(args, map[string]bool{
		"--owner-answer": true,
		"--hash":         true,
		"--source":       true,
	})
	if k := unknown(opts, "--owner-answer", "--hash", "--source"); k != "" {
		return 0, ownerErr(2, "usage: approve --owner-answer <id> --hash <64-hex> [--source dispatch|tracker] (unknown option %s)", k)
	}
	if len(pos) != 0 {
		return 0, ownerErr(2, "usage: approve --owner-answer <id> --hash <64-hex> [--source dispatch|tracker]")
	}
	if len(opts["--owner-answer"]) == 0 || len(opts["--hash"]) == 0 {
		return 0, ownerErr(2, "usage: approve --owner-answer <id> --hash <64-hex> [--source dispatch|tracker]")
	}
	id := strings.TrimSpace(opts["--owner-answer"][0])
	wantHash := strings.TrimSpace(opts["--hash"][0])
	source := ""
	if has(opts, "--source") {
		source = strings.TrimSpace(opts["--source"][0])
	}
	if !ownerItemIDRe.MatchString(id) {
		return 0, ownerErr(2, "invalid item id %q", id)
	}
	if !ownerHex64Re.MatchString(wantHash) {
		return 0, ownerErr(2, "invalid --hash %q (want 64 lowercase hex)", wantHash)
	}
	if source != "" && source != "dispatch" && source != "tracker" {
		return 0, ownerErr(2, "invalid --source %q (want empty, dispatch, or tracker)", source)
	}
	if err := refuseAgentNoTTY(id, "zn approve "+id, c.env.Environ); err != nil {
		return 0, err
	}

	rawStdin, err := io.ReadAll(io.LimitReader(c.env.Stdin, 64<<10))
	if err != nil {
		return 0, ownerErr(2, "cannot read answers stdin: %s", err)
	}
	var inputs []questions.AnswerInput
	if err := json.Unmarshal(rawStdin, &inputs); err != nil || len(inputs) == 0 {
		return 0, ownerErr(2, "invalid answers JSON on stdin: expected non-empty array")
	}

	top, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--show-toplevel")
	if err != nil {
		return 0, ownerErr(3, "%s", err)
	}
	mainRoot := top
	if mr, _, ok := stateutil.TryGit(c.ctx, c.env, "rev-parse", "--path-format=absolute", "--git-common-dir"); ok && strings.TrimSpace(mr) != "" {
		mr = strings.TrimSpace(mr)
		if filepath.Base(mr) == ".git" {
			mainRoot = filepath.Dir(mr)
		}
	}

	var candidates []answerCandidate
	if source == "" || source == "dispatch" {
		for _, entry := range questions.DispatchQuestionFiles(mainRoot) {
			if entry.ID == id {
				candidates = append(candidates, answerCandidate{
					source: "dispatch",
					path:   entry.Path,
					raw:    entry.Raw,
					sha256: entry.Parsed.SHA256,
					abs:    filepath.Join(mainRoot, filepath.FromSlash(entry.Path)),
				})
			}
		}
	}
	if source == "" || source == "tracker" {
		c.fetchMain()
		r, rerr := newReader(c.ctx, c.env)
		if rerr != nil {
			return 0, ownerErr(3, "%s", rerr)
		}
		if t := r.at(originMain); t != nil {
			for _, root := range t.reg.Roots() {
				kind := store.KindIssue
				if store.IsRaftID(id) {
					kind = store.KindRaft
				}
				for _, st := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
					qPath := store.DirFor(kind, st, id, root) + "/questions.md"
					rawQ, okQ, _ := r.text(originMain, qPath)
					if !okQ {
						continue
					}
					if st == store.StateDone {
						return 0, ownerErr(3, "%s is done on origin/main: cannot answer questions.md on a done item", id)
					}
					docPath := store.DirFor(kind, st, id, root) + "/" + id + ".md"
					if docRaw, okDoc, _ := r.text(originMain, docPath); okDoc && cli.IsClosed(cli.LenientFront(docRaw)) {
						return 0, ownerErr(3, "%s is closed on origin/main: cannot answer questions.md on a closed item", id)
					}
					parsed := questions.Parse(rawQ)
					candidates = append(candidates, answerCandidate{
						source: "tracker",
						path:   qPath,
						raw:    rawQ,
						sha256: parsed.SHA256,
					})
				}
			}
		}
	}

	if len(candidates) == 0 {
		return 0, ownerErr(3, "%s: no matching questions.md found", id)
	}
	var matched []answerCandidate
	for _, cand := range candidates {
		if cand.sha256 == wantHash {
			matched = append(matched, cand)
		}
	}
	if len(matched) == 0 {
		return 0, ownerErr(3, "%s: questions.md hash mismatch (reload before answering)", id)
	}
	if len(matched) > 1 {
		return 0, ownerErr(3, "%s: ambiguous questions.md match (%d files match hash); pass --source", id, len(matched))
	}
	target := matched[0]
	nextText, aerr := questions.ApplyAnswers(target.raw, inputs)
	if aerr != nil {
		return 0, ownerErr(2, "%s: %s", id, aerr.Error())
	}

	nextHint := "answered"
	if target.source == "dispatch" {
		if err := fsx.ReplaceFile(target.abs, []byte(nextText), 0o644); err != nil {
			return 0, ownerErr(3, "%s: write %s: %s", id, target.path, err)
		}
		if !questions.IsUnanswered(nextText) {
			nextHint = fmt.Sprintf("run zn dispatch retry %s", id)
		}
	} else {
		if err := stateutil.RefuseStale(c.ctx, c.env.RepoRoot, c.env.Environ, true); err != nil {
			return 0, ownerErr(3, "%s", err.Error())
		}
		build := func(snap publish.Snapshot) ([]publish.Change, error) {
			existing, ok, rerr := snap.Read(target.path)
			if rerr != nil || !ok {
				return nil, fmt.Errorf("%s disappeared on origin/main", target.path)
			}
			if questions.Parse(existing).SHA256 != wantHash {
				return nil, fmt.Errorf("%s changed on origin/main (hash mismatch)", target.path)
			}
			return []publish.Change{{Path: target.path, Content: nextText}}, nil
		}
		if _, perr := stateutil.PublishCommit(c.ctx, c.env, build, func() string {
			return fmt.Sprintf("tracker: answer %s questions.md", id)
		}, publish.Options{
			Guard: stateutil.GuardOptions(nil),
			Env:   c.env.Environ,
		}); perr != nil {
			return 0, ownerErr(3, "%s", perr.Error())
		}
		if inMain, merr := cli.InMainCheckout(c.ctx, c.env.RepoRoot, c.env.Environ); merr == nil && inMain {
			if _, pullErr := stateutil.PullMain(c.ctx, c.env); pullErr != nil {
				c.warn("warning: main checkout not fast-forwarded (%s)", firstLine(pullErr))
			}
		}
		if !questions.IsUnanswered(nextText) {
			nextHint = fmt.Sprintf("unblocked %s", id)
		}
	}
	c.refreshFactsAfterOwner(mainRoot)
	out, _ := json.Marshal(map[string]string{"source": target.source, "nextHint": nextHint})
	fmt.Fprintln(c.env.Stdout, string(out))
	return 0, nil
}
