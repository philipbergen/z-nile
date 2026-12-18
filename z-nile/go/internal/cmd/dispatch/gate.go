package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/audit"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/dispatch"
	"znile/internal/proc"
	"znile/internal/projects"
	"znile/internal/raftcheck"
	"znile/internal/store"
	"znile/internal/trackerstate"
)

const (
	raftTemplate   = "z-nile/templates/raft/check.sh"
	provenanceFile = "provenance.md"
	znLimit        = 30 * time.Minute // one ./zn command of the pipeline, a ready or a fold on a slow line included
)

var (
	raftLine   = regexp.MustCompile(`\nraft:[^\n]*`)
	lifeNames  = []string{"", "active/", "done/", "retired/"}
	passedRuns = []string{"SUCCESS", "NEUTRAL", "SKIPPED"}
)

// parsePR reads `gh pr view --json`, nil for what is no pull request. It is green when it has checks and each passed or was skipped.
func parsePR(text string) *dispatch.PR {
	var view struct {
		Number    *int   `json:"number"`
		State     string `json:"state"`
		Draft     bool   `json:"isDraft"`
		Mergeable string `json:"mergeable"`
		Head      string `json:"headRefOid"`
		Checks    []struct {
			Conclusion *string `json:"conclusion"`
			State      *string `json:"state"`
		} `json:"statusCheckRollup"`
	}
	if json.Unmarshal([]byte(text), &view) != nil || view.Number == nil {
		return nil
	}
	green := len(view.Checks) > 0
	for _, c := range view.Checks {
		said := c.Conclusion
		if said == nil {
			said = c.State
		}
		green = green && said != nil && slices.Contains(passedRuns, *said)
	}
	return &dispatch.PR{Number: *view.Number, State: view.State, Draft: view.Draft, Green: green, Mergeable: view.Mergeable == "MERGEABLE", Head: view.Head}
}

// frontValue returns the value of a document's frontmatter key, and whether the document has that line.
func frontValue(text, key string) (string, bool) {
	body, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return "", false
	}
	end := strings.Index(body, "\n---")
	if end < 0 {
		return "", false
	}
	for _, line := range strings.Split(body[:end], "\n") {
		if value, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.Trim(value, " \t"), true
		}
	}
	return "", false
}

// judgePR says why the dispatcher may not merge a pull request at a gate, "" when it may. The head fetched from the pinned URL must be the one
// GitHub reports, and what it changed must be tracker state under the gate's own narrower rule: a prep holds its issue's folder and skill
// lessons; a rafting pull request is judged by the shape of each item's change against the base, never by what it says. It fills in the main it
// judged against and the items the pull request carries.
func (d *dispatcher) judgePR(gate, id string, pr *dispatch.PR, folder string) (string, error) {
	if pr.Head == "" {
		return "its head commit is unknown", nil
	}
	main, err := d.freshMain()
	if err != nil {
		return "", err
	}
	if main == "" {
		return "origin's main could not be fetched", nil
	}
	head, ref, err := d.fetchInto(d.main, d.pinOrigin().fetch, fmt.Sprintf("refs/pull/%d/head", pr.Number), fmt.Sprintf("pr-%d", pr.Number))
	if err != nil {
		return "", err
	}
	if head == "" {
		return "its head could not be fetched", nil
	}
	if head != pr.Head {
		return fmt.Sprintf("its fetched head %s is not the head GitHub reports (%s)", head, pr.Head), nil
	}
	pr.JudgedMain = main
	if folder != "" {
		pr.ItemIDs = []string{id}
	}
	reg, ok := d.registryAt(main)
	if !ok {
		return "the registry could not be read", nil
	}
	base, related := d.inMain("merge-base", main, ref)
	opts := trackerstate.Options{Sequestered: true}
	doc := ""
	var rafts []string
	if gate == dispatch.GatePrep {
		if !related {
			base = trackerstate.EmptyTree
		}
		// the issue being prepared is the one item whose check.sh and specs this pull request may change
		opts.Own, opts.Allow = map[string]bool{id: true}, dispatch.IsLesson
		opts.Only = func(path string) string {
			if folder != "" && strings.HasPrefix(path, folder+"/") || dispatch.IsLesson(path) {
				return ""
			}
			return fmt.Sprintf("it carries %s, outside the issue's own folder and the skill lessons", path)
		}
		if folder != "" {
			doc = folder + "/" + id + ".md"
		}
	} else {
		if !related {
			return "it shares no history with origin's main", nil
		}
		j := &raftingJudge{dispatcher: d, reg: reg, roots: reg.Roots(), base: base, ref: ref, tip: main}
		why := j.read()
		if pr.ItemIDs = j.ids; why != "" {
			return why, nil
		}
		if why := j.readRafts(); why != "" {
			return why, nil
		}
		opts.Only = j.only
		rafts = j.raftIDs()
	}
	if why := trackerstate.Check(d.inMain, base, ref, reg.Roots(), opts); why != "" {
		return why, nil
	}
	return d.backstop(pr.Number, main, ref, reg.Roots(), rafts, doc)
}

// raftingJudge judges each path of a rafting pull request by its shape against the base.
type raftingJudge struct {
	*dispatcher
	reg            projects.Registry
	roots          []string
	base, ref, tip string // tip is the main it is judged against
	paths          []string
	ids            []string        // the items it carries
	rafts          map[string]bool // "<root>/<id>" of each raft it carries -> whether the raft is new
}

// diffNames returns the paths git diff --no-renames reports between from and to using NUL-delimited output (-z),
// preserving spaces, non-ASCII bytes, and leading whitespace without C-quoting or empty-diff ambiguity.
func (d *dispatcher) diffNames(from, to string) ([]string, bool) {
	out, _, ok := d.gitRaw(d.main, "diff", "-z", "--name-only", "--no-renames", from, to)
	if !ok {
		return nil, false
	}
	if out == "" {
		return nil, true
	}
	parts := strings.Split(out, "\x00")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts, true
}

func (j *raftingJudge) changed(from, to string) ([]string, bool) {
	return j.diffNames(from, to)
}

func (j *raftingJudge) show(rev, path string) (string, bool) { return j.inMain("show", rev+":"+path) }

func (j *raftingJudge) rootOf(path string) string {
	root, _, _ := projects.RootOf(path, j.roots)
	return root
}

// lifeOnBase is the lifecycle folder an item lies in on the base, "" for the backlog.
func (j *raftingJudge) lifeOnBase(root, kind, id string) (life string, exists bool) {
	for _, life := range lifeNames {
		if _, ok := j.inMain("cat-file", "-e", fmt.Sprintf("%s:%s/%s/%s%s/%s.md", j.base, root, kind, life, id, id)); ok {
			return life, true
		}
	}
	return "", false
}

// read lists what the pull request changes. The merge lands on today's main and not on the base, so a rule that reads an item on the base
// holds only while main left that item alone: an item main changed since is refused, whatever the pull request does to it.
func (j *raftingJudge) read() string {
	paths, ok := j.changed(j.base, j.ref)
	if !ok {
		return "what it changes could not be read"
	}
	j.paths = paths
	moved, ok := j.changed(j.base, j.tip)
	if !ok {
		return "what origin's main changed since this PR was cut could not be read"
	}
	movedItems := map[string]string{}
	for _, path := range moved {
		if item, ok := trackerstate.ItemOf(path, j.roots); ok {
			movedItems[item.ID] = path
		}
	}
	clash := ""
	for _, path := range j.paths {
		item, ok := trackerstate.ItemOf(path, j.roots)
		if !ok {
			continue
		}
		if !slices.Contains(j.ids, item.ID) {
			j.ids = append(j.ids, item.ID)
		}
		if there := movedItems[item.ID]; there != "" && clash == "" {
			clash = fmt.Sprintf("it carries %s, but origin's main changed %s since this PR was cut: run ./zn sync in its worktree (it merges main and unites a provenance.md both sides appended), then push", path, there)
		}
	}
	return clash
}

// readRafts lists the rafts the pull request carries, by root and id, since an issue may name only a raft of its own root. Each is new or in
// the backlog on the base, and in the backlog at the head too, with its own document.
func (j *raftingJudge) readRafts() string {
	j.rafts = map[string]bool{}
	newIn := map[string]string{}
	var live []string
	for _, path := range j.paths {
		item, ok := trackerstate.ItemOf(path, j.roots)
		if !ok || !store.IsRaftID(item.ID) {
			continue
		}
		root := j.rootOf(path)
		life, exists := j.lifeOnBase(root, "rafts", item.ID)
		for _, other := range j.roots {
			if _, there := j.lifeOnBase(other, "rafts", item.ID); there && other != root {
				return fmt.Sprintf("it carries %s, but raft %s belongs to %s", path, item.ID, other)
			}
		}
		inBacklog := item.Dir == root+"/rafts/"+item.ID
		switch {
		case !exists && !inBacklog:
			return fmt.Sprintf("it adds raft %s outside the backlog folder (%s)", item.ID, path)
		case !exists && newIn[item.ID] != "" && newIn[item.ID] != root:
			return fmt.Sprintf("it adds raft %s in two roots (%s and %s)", item.ID, newIn[item.ID], root)
		case !exists:
			newIn[item.ID] = root
			j.rafts[root+"/"+item.ID] = true
		case life != "":
			live = append(live, fmt.Sprintf("%s (raft %s is %s)", path, item.ID, strings.TrimSuffix(life, "/")))
		case !inBacklog:
			return fmt.Sprintf("it moves raft %s out of the backlog folder (%s): a rafting PR leaves a backlog raft where it is", item.ID, path)
		default:
			j.rafts[root+"/"+item.ID] = false
		}
	}
	if len(live) > 0 {
		return "it changes an active, done or retired raft: " + strings.Join(live, ", ")
	}
	for _, key := range guardutil.SortedKeys(j.rafts) {
		root, id := filepath.Split(key)
		doc := fmt.Sprintf("%srafts/%s/%s.md", root, id, id)
		text, _ := j.show(j.ref, doc)
		if named, _ := frontValue(text, "id"); named != id {
			return fmt.Sprintf("it carries raft %s without a valid %s (the file must exist, with id: %s)", id, doc, id)
		}
	}
	return ""
}

func (j *raftingJudge) raftIDs() []string {
	var out []string
	for _, key := range guardutil.SortedKeys(j.rafts) {
		out = append(out, filepath.Base(key))
	}
	return out
}

// only says why a path is not this pull request's to carry.
func (j *raftingJudge) only(path string) string {
	if path == trackerstate.Counter || slices.Contains(trackerstate.LegacyCounters(), path) {
		return fmt.Sprintf("it carries %s: a rafting PR never carries the id counter", path) // ./zn new reserves ids by its own push, and a bad counter stops every capture
	}
	item, ok := trackerstate.ItemOf(path, j.roots)
	switch {
	case !ok:
		return fmt.Sprintf("it carries %s, which is not one of the raft's own items", path)
	case store.IsRaftID(item.ID):
		return j.raftPath(path, item)
	}
	return j.issuePath(path, item)
}

func (j *raftingJudge) raftPath(path string, item trackerstate.Item) string {
	root := j.rootOf(path)
	if item.Rel == provenanceFile {
		return fmt.Sprintf("it changes %s: a rafting PR does not write a raft's record", path)
	}
	if !j.rafts[root+"/"+item.ID] || item.Rel != "check.sh" {
		return ""
	}
	project := root
	if p, ok := j.reg.ProjectOf(root); ok {
		project = p.Name
	}
	template, okTemplate := j.show(j.tip, raftTemplate)
	text, okText := j.show(j.ref, path)
	if !okTemplate || !okText {
		return fmt.Sprintf("it carries %s, which could not be judged against the raft template", path)
	}
	if why := raftcheck.Judge(text, raftcheck.Render(template, map[string]string{"ID": item.ID, "PROJECT": project})); why != "" {
		return fmt.Sprintf("it carries %s: %s", path, why)
	}
	return ""
}

// issuePath judges an issue's path: of a backlog issue, its document's raft: line and its record's rafted rows may change, and nothing else.
func (j *raftingJudge) issuePath(path string, item trackerstate.Item) string {
	root := j.rootOf(path)
	folder := root + "/issues/" + item.ID
	doc := folder + "/" + item.ID + ".md"
	life, exists := j.lifeOnBase(root, "issues", item.ID)
	switch {
	case !exists:
		return fmt.Sprintf("it adds issue %s (%s): a rafting PR adds no issue", item.ID, path)
	case life != "":
		return fmt.Sprintf("it changes %s, an issue in %s: a rafting PR changes only a backlog issue's raft: line", path, life)
	case path != doc && path != folder+"/"+provenanceFile:
		return fmt.Sprintf("it changes %s: a rafting PR changes only a backlog issue's raft: line", path)
	}
	before, hadDoc := j.show(j.base, doc)
	after, hasDoc := j.show(j.ref, doc)
	was, hadLine := frontValue(before, "raft")
	became, hasLine := frontValue(after, "raft")
	if path != doc {
		return j.recordPath(path, item.ID, was, became)
	}
	if !hadDoc || !hasDoc || !hadLine || !hasLine {
		return fmt.Sprintf("it changes %s: no raft: line to judge", path)
	}
	// with the base's raft: line put back, the pull request's document must be the base's
	if at := raftLine.FindStringIndex(after); at == nil || after[:at[0]]+raftLine.FindString(before)+after[at[1]:] != before {
		return fmt.Sprintf("it changes %s beyond its raft: line", path)
	}
	for _, raft := range []string{was, became} {
		if _, carried := j.rafts[root+"/"+raft]; raft != "" && !carried {
			return fmt.Sprintf("it moves %s's raft: line from %s to %s: only between empty and a raft this PR carries", item.ID, orEmpty(was), orEmpty(became))
		}
	}
	return ""
}

func orEmpty(raft string) string {
	if raft == "" {
		return "empty"
	}
	return raft
}

// recordPath judges an issue's record: every old row stays byte for byte, and only rafted rows that name the raft the pull request puts the
// issue in follow.
func (j *raftingJudge) recordPath(path, id, was, became string) string {
	now, _, ok := j.gitRaw(j.main, "show", j.ref+":"+path)
	if !ok {
		return fmt.Sprintf("it removes %s: a rafting PR only appends rafted rows to a record", path)
	}
	if became == "" || became == was {
		return fmt.Sprintf("it changes %s, but not %s's raft: line: a rafted row rides the PR that rafts the issue", path, id)
	}
	old, _, had := j.gitRaw(j.main, "show", j.base+":"+path)
	if why := stateutil.RaftedProblem(old, had, now, id, became); why != "" {
		return fmt.Sprintf("it changes %s: %s", path, why)
	}
	return ""
}

// backstop is a gate's last word: the tracker's own readers on what the merge would make of today's main. A merged tree with an audit error
// main does not have, or a carried raft whose list and members disagree, is refused whatever the shape of the change. issueDoc is a prep's
// document, whose raft is held to its list too.
func (d *dispatcher) backstop(number int, main, ref string, roots, rafts []string, issueDoc string) (string, error) {
	out, ok := d.inMain("merge-tree", "--write-tree", main, ref)
	if !ok {
		return "its merge with origin's main conflicts or could not be made", nil
	}
	tree, _, _ := strings.Cut(out, "\n")
	if !fullSHA.MatchString(tree) {
		return "its merge with origin's main made no tree", nil
	}
	if err := os.MkdirAll(d.home, 0o755); err != nil {
		return "", err
	}
	scratch, err := os.MkdirTemp(d.home, fmt.Sprintf("judge-%d-", number))
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	paths := append([]string{projects.File, trackerstate.Counter}, trackerstate.LegacyCounters()...)
	paths = append(paths, roots...)
	before, why := d.audited(filepath.Join(scratch, "main"), main, paths)
	if why != "" {
		return why, nil
	}
	merged := filepath.Join(scratch, "merged")
	after, why := d.audited(merged, tree, paths)
	if why != "" {
		return why, nil
	}
	for _, problem := range after {
		if !slices.Contains(before, problem) {
			return "its merge would add an audit error: " + problem, nil
		}
	}
	if raw, err := os.ReadFile(filepath.Join(merged, filepath.FromSlash(issueDoc))); issueDoc != "" && err == nil {
		if raft := audit.Front(string(raw))["raft"]; raft != "" {
			rafts = append(slices.Clone(rafts), raft)
		}
	}
	bad, err := audit.Membership(merged, rafts)
	if err != nil {
		return fmt.Sprintf("the merged tree's raft membership could not be read: %v", err), nil
	}
	if len(bad) > 0 {
		return "its merge would leave a carried raft inconsistent: " + bad[0], nil
	}
	return "", nil
}

// audited puts the tracker's part of a commit or tree in dir, as a repository of its own, and returns the errors its audit finds.
func (d *dispatcher) audited(dir, rev string, paths []string) (errs []string, why string) {
	label := filepath.Base(dir)
	var here []string
	for _, path := range paths {
		if _, ok := d.inMain("cat-file", "-e", rev+":"+path); ok {
			here = append(here, path)
		}
	}
	tar := dir + ".tar"
	if len(here) == 0 || os.MkdirAll(dir, 0o755) != nil {
		return nil, fmt.Sprintf("the %s tree could not be exported for the audit", label)
	}
	if _, ok := d.inMain(append([]string{"archive", "--format=tar", "-o", tar, rev, "--"}, here...)...); !ok || d.untar(tar, dir) != nil {
		return nil, fmt.Sprintf("the %s tree could not be exported for the audit", label)
	}
	_, made := d.git(dir, "init", "-q")
	if made = made && guardutil.IsDir(filepath.Join(dir, ".git")); made { // without its own .git the next command would stage in the repository around it
		_, made = d.git(dir, "add", "-A")
	}
	if !made {
		return nil, fmt.Sprintf("the %s tree could not be prepared for the audit", label)
	}
	for _, p := range audit.RunAudit(d.ctx, dir, d.env.Environ) {
		if p.Level == "error" {
			errs = append(errs, audit.Format(p))
		}
	}
	return errs, ""
}

func (d *dispatcher) untar(tar, dir string) error {
	ctx, cancel := context.WithTimeout(d.ctx, gitLimit)
	defer cancel()
	cmd, err := stateutil.CommandInEnv(ctx, dir, d.env.Environ, "tar", "-xf", tar, "-C", dir)
	if err != nil {
		return err
	}
	return cmd.Run()
}

// merge merges a gate's pull request with the person's credential, pinned to the head the gate judged: a push since voids it.
func (d *dispatcher) merge(st *State, pr int, head string) (bool, error) {
	out, said, ok := d.gh("pr", "merge", strconv.Itoa(pr), "--squash", "--match-head-commit", head)
	fmt.Fprint(d.env.Stdout, out)
	fmt.Fprint(d.env.Stderr, said)
	if !ok {
		return false, nil
	}
	st.Merged = append(st.Merged, pr)
	if err := save(st); err != nil {
		return true, err
	}
	d.zn(d.main, "sync")       // the next fetch reads main anyway
	d.zn(d.main, "watch-kick") // the watch net repairs main after a landing; it returns at once and decides nothing here
	return true, nil
}

// afterMerge says why a person must look after a gate's merge, "" for no reason. GitHub merges into whatever main is by then, so the merge
// commit's parent is compared with the main that was judged: a change between them to an item the pull request carries is a state nobody judged.
func (d *dispatcher) afterMerge(pr dispatch.PR, id string) (string, error) {
	if pr.JudgedMain == "" {
		return "", nil
	}
	retry := fmt.Sprintf(", then run ./zn dispatch retry %s", id)
	commit := ""
	if out, _, ok := d.gh("pr", "view", strconv.Itoa(pr.Number), "--json", "mergeCommit"); ok {
		var view struct {
			MergeCommit struct {
				OID string `json:"oid"`
			} `json:"mergeCommit"`
		}
		if json.Unmarshal([]byte(out), &view) == nil && fullSHA.MatchString(view.MergeCommit.OID) {
			commit = view.MergeCommit.OID
		}
	}
	if commit != "" {
		if d.guard.gateMerged == nil {
			d.guard.gateMerged = map[string]bool{}
		}
		d.guard.gateMerged[commit] = true // this dispatcher's own gate merge: a pull request's merge, for the tripwire
	}
	if commit == "" {
		return fmt.Sprintf("PR #%d: GitHub names no merge commit for it (a merge queue, a delay, or gh failing), so nothing was compared with the main it was judged against: look at main%s", pr.Number, retry), nil
	}
	fresh, err := d.freshMain()
	if err != nil {
		return "", err
	}
	merged := fmt.Sprintf("PR #%d merged as %s", pr.Number, commit)
	if _, there := d.inMain("cat-file", "-e", commit+"^{commit}"); fresh == "" || !there {
		return merged + ", which could not be fetched from origin, so nothing was compared with the main it was judged against: look at main" + retry, nil
	}
	parent, ok := d.inMain("rev-parse", commit+"^1")
	if !ok {
		return merged + ", whose parent could not be read: look at main" + retry, nil
	}
	if parent == pr.JudgedMain {
		return "", nil
	}
	onto := fmt.Sprintf("%s onto %s, not the main it was judged against (%s), and ", merged, parent, pr.JudgedMain)
	names, ok := d.diffNames(pr.JudgedMain, parent)
	if !ok {
		return onto + "the difference could not be read: look at it" + retry, nil
	}
	roots, ok := d.rootsAt(parent)
	if !ok {
		return onto + "the registry could not be read: look at it" + retry, nil
	}
	for _, path := range names {
		if item, ok := trackerstate.ItemOf(path, roots); ok && slices.Contains(pr.ItemIDs, item.ID) {
			return fmt.Sprintf("%smain changed %s, an item the PR carries: look at it%s", onto, path, retry), nil
		}
	}
	return "", nil
}

// zn runs <dir>/zn and returns what it said, for a command whose output is not the person's.
func (d *dispatcher) zn(dir string, args ...string) (stdout, stderr string, ok bool) {
	var out, said strings.Builder
	code := d.runZn(dir, d.env.Environ, &out, &said, args...)
	return strings.TrimSpace(out.String()), strings.TrimSpace(said.String()), code == 0
}

func (d *dispatcher) runZn(dir string, environ []string, stdout, stderr io.Writer, args ...string) int {
	res, err := proc.RunBounded(d.ctx, filepath.Join(dir, "zn"), args, proc.RunOptions{Dir: dir, Env: environ, Stdout: stdout, Stderr: stderr, Timeout: znLimit})
	if err != nil && res.ExitCode == 0 {
		return 1
	}
	return res.ExitCode
}

// worktree makes, or finds, the worktree name from the main checkout.
func (d *dispatcher) worktree(name string) (string, error) {
	out, said, ok := d.zn(d.main, "worktree", name)
	if !ok {
		return "", errors.New("./zn worktree " + name + ": " + said + out)
	}
	return out[strings.LastIndexByte(out, '\n')+1:], nil
}
