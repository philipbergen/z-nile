package guardutil

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"znile/internal/added"
	"znile/internal/cmd/cli"
	"znile/internal/completion"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/handoff"
	"znile/internal/stageproof"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// Layer identifies one raft stack layer branch (<raft>/<position>/<issue>).
type Layer struct {
	Raft     string
	Position int
	Issue    string
	Name     string
}

// StackRow describes one rendered row in ./zn stack output.
type StackRow struct {
	Position int
	Name     string
	Issue    string
	State    string
	SHA      string
}

// ReadyRecord captures the Lands, On/Ons, Optimistic, and Host trailers of a raft's latest ready commit.
type ReadyRecord struct {
	Lands      bool
	On         string
	Ons        []string
	Optimistic bool
	Host       string
}

var (
	finishCleanRe    = regexp.MustCompile("[\t\n\r]")
	readySubjectIDRe = regexp.MustCompile(`^tracker: (?:ready|stop|start) (R[0-9]{4})(?:\s|$)`)
	hostBadCharsRe   = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
	commitLogRowRe   = regexp.MustCompile(`^([0-9a-fA-F]+)\t([^\t]*)\t(.*)$`)
	firstHexRe       = regexp.MustCompile(`^([0-9a-fA-F]+)`)
	postReviewRe     = regexp.MustCompile(`^(?:review|refute|final-review|final-refute)-[0-9]+\.md$`)
	postTraceRe      = regexp.MustCompile(`^trace-[0-9]+\.md$`)
	postLessonRe     = regexp.MustCompile(`^(?:[A-Za-z0-9_-]+/)?skills/[A-Za-z0-9-]+/lessons/[a-z0-9-]+\.md$`)
	postIssueFileRe  = regexp.MustCompile(`/issues/(?:active/)?[fdc][0-9]{4}/(?:(?:approval|provenance|guesses|decisions|rework|harvest)\.md|explainer\.html|(?:review|refute)-[0-9]+\.md)$`)
	postIssueDocRe   = regexp.MustCompile(`/issues/(?:active/)?([fdc][0-9]{4})/([fdc][0-9]{4})\.md$`)
	issueRevNameRe   = regexp.MustCompile(`^review-([0-9]+)\.md$`)
	roundDigitsRe    = regexp.MustCompile(`([0-9]+)\.md$`)
)

// BaseSubject returns the base commit subject for raftID readied --on on.
func BaseSubject(raftID, on string) string {
	return fmt.Sprintf("tracker: base %s on %s", raftID, on)
}

// Branch returns the canonical layer branch name "<raftID>/<position>/<issueID>".
func Branch(raftID string, position int, issueID string) string {
	return fmt.Sprintf("%s/%d/%s", raftID, position, issueID)
}

// ParseLayer parses a local or origin/ layer branch ref into a Layer, rejecting zero-padded positions.
func ParseLayer(ref string) (Layer, bool) {
	raft, n, issue, ok := store.ParseLayerBranch(ref)
	if !ok {
		return Layer{}, false
	}
	return Layer{
		Raft:     raft,
		Position: n,
		Issue:    issue,
		Name:     fmt.Sprintf("%s/%d/%s", raft, n, issue),
	}, true
}

// Owns reports whether ref is a layer branch belonging to raftID.
func Owns(ref, raftID string) bool {
	l, ok := ParseLayer(ref)
	return ok && l.Raft == raftID
}

// FinishSubject formats the canonical finish commit subject "<issueID>: <cleaned title>".
func FinishSubject(issueID, title string) string {
	clean := finishCleanRe.ReplaceAllString(title, " ")
	return fmt.Sprintf("%s: %s", issueID, clean)
}

// Finished reports whether a layer commit matches count==1, parent==base, and subject==FinishSubject.
func Finished(count int, subject, parent, base, issueID, title string) bool {
	return count == 1 && parent == base && subject == FinishSubject(issueID, title)
}

// RenderStack renders the stack summary lines for raftID and rows.
func RenderStack(raftID string, rows []StackRow) string {
	lines := make([]string, 0, len(rows)+1)
	lines = append(lines, raftID)
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf("%d %s %s %s %s", r.Position, r.Name, r.Issue, r.State, r.SHA))
	}
	return strings.Join(lines, "\n")
}

// SHAOf resolves ref^{commit} in dir, returning ("", false) when absent.
func SHAOf(ctx context.Context, dir string, env []string, ref string) (string, bool) {
	out, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil || code != 0 {
		return "", false
	}
	s := strings.TrimSpace(out)
	return s, s != ""
}

// MainTip returns the commit SHA of origin/main, local main, or the non-layer ancestor branch of HEAD.
func MainTip(ctx context.Context, dir string, env []string) (string, error) {
	if sha, ok := SHAOf(ctx, dir, env, "origin/main"); ok {
		return sha, nil
	}
	if sha, ok := SHAOf(ctx, dir, env, "main"); ok {
		return sha, nil
	}
	curOut, _, curCode, curErr := cli.GitRun(ctx, dir, env, "branch", "--show-current")
	cur := ""
	if curErr == nil && curCode == 0 {
		cur = strings.TrimSpace(curOut)
	}
	if _, isLayer := ParseLayer(cur); cur == "" || !isLayer {
		if sha, ok := SHAOf(ctx, dir, env, "HEAD"); ok {
			return sha, nil
		}
		return "", errors.New("no main branch")
	}
	listed, _, lCode, lErr := cli.GitRun(ctx, dir, env, "for-each-ref", "--format=%(refname:short)", "refs/heads")
	if lErr == nil && lCode == 0 {
		for _, line := range strings.Split(listed, "\n") {
			if line == "" {
				continue
			}
			if _, isLayer := ParseLayer(line); isLayer {
				continue
			}
			if sha, ok := SHAOf(ctx, dir, env, line); ok {
				if _, _, ac, aerr := cli.GitRun(ctx, dir, env, "merge-base", "--is-ancestor", sha, "HEAD"); aerr == nil && ac == 0 {
					return sha, nil
				}
			}
		}
	}
	return "", errors.New("no main branch")
}

// HostName returns the sanitized durable-claim host name from ZN_HOST or os.Hostname(), or "" if empty.
func HostName(env []string) string {
	raw := cli.EnvLookup(env, "ZN_HOST")
	if raw == "" {
		h, err := os.Hostname()
		if err != nil {
			return ""
		}
		raw = h
	}
	cleaned := hostBadCharsRe.ReplaceAllString(strings.TrimSpace(raw), "-")
	return strings.Trim(cleaned, "-")
}

func parseReadyBody(raftID, body string) ReadyRecord {
	subject := body
	if nl := strings.IndexByte(subject, '\n'); nl >= 0 {
		subject = subject[:nl]
	}
	prefix := fmt.Sprintf("tracker: ready %s ", raftID)
	if !strings.HasPrefix(subject, prefix) {
		return ReadyRecord{}
	}
	tr := trackerfmt.ParseReadyTrailers(body)
	rec := ReadyRecord{
		Lands:      tr.Lands,
		Ons:        tr.Ons,
		Optimistic: tr.Optimistic,
		Host:       tr.Host,
	}
	if len(tr.Ons) > 0 {
		rec.On = tr.Ons[0]
	}
	return rec
}

// ReadyRecordOf reads the Lands, On, and Optimistic trailers from raftID's newest ready commit on origin/main or main.
func ReadyRecordOf(ctx context.Context, dir string, env []string, raftID string) ReadyRecord {
	ref := ""
	if _, ok := SHAOf(ctx, dir, env, "origin/main"); ok {
		ref = "origin/main"
	} else if _, ok := SHAOf(ctx, dir, env, "main"); ok {
		ref = "main"
	}
	if ref == "" {
		return ReadyRecord{}
	}
	out, _, code, err := cli.GitRun(ctx, dir, env,
		"log", "--first-parent", "-1", "-E",
		fmt.Sprintf("--grep=^tracker: (ready|stop) %s ", raftID),
		fmt.Sprintf("--grep=^tracker: start %s", raftID),
		"--format=%B", ref,
	)
	if err != nil || code != 0 {
		return ReadyRecord{}
	}
	return parseReadyBody(raftID, out)
}

// ReadyRecordsAll reads the newest ready/stop/start trailer record per raft ID on origin/main or main in one git log call.
func ReadyRecordsAll(ctx context.Context, dir string, env []string) map[string]ReadyRecord {
	res := make(map[string]ReadyRecord)
	ref := ""
	if _, ok := SHAOf(ctx, dir, env, "origin/main"); ok {
		ref = "origin/main"
	} else if _, ok := SHAOf(ctx, dir, env, "main"); ok {
		ref = "main"
	}
	if ref == "" {
		return res
	}
	out, _, code, err := cli.GitRun(ctx, dir, env,
		"log", "--first-parent", "-E",
		"--grep=^tracker: (ready|stop) R[0-9]{4} ",
		"--grep=^tracker: start R[0-9]{4}",
		"--format=%x1e%B", ref,
	)
	if err != nil || code != 0 {
		return res
	}
	seen := make(map[string]bool)
	for _, raw := range strings.Split(out, "\x1e") {
		body := strings.TrimSpace(raw)
		if body == "" {
			continue
		}
		subj := body
		if nl := strings.IndexByte(subj, '\n'); nl >= 0 {
			subj = subj[:nl]
		}
		m := readySubjectIDRe.FindStringSubmatch(subj)
		if m == nil {
			continue
		}
		rid := m[1]
		if seen[rid] {
			continue
		}
		seen[rid] = true
		if rec := parseReadyBody(rid, body); rec.Lands || rec.On != "" || len(rec.Ons) > 0 || rec.Optimistic || rec.Host != "" {
			res[rid] = rec
		}
	}
	return res
}

// RaftBase returns the base commit SHA and PR base branch name ("main" or "<raftID>/base") for raftID.
func RaftBase(ctx context.Context, dir string, env []string, tracker *store.Tracker, raftID string) (string, string, error) {
	rec := ReadyRecordOf(ctx, dir, env, raftID)
	ons := rec.Ons
	if len(ons) == 0 && rec.On != "" {
		ons = []string{rec.On}
	}
	if len(ons) == 0 {
		tip, err := MainTip(ctx, dir, env)
		return tip, "main", err
	}
	allDone := true
	ref := MainRef(ctx, dir, env)
	if ref == "" {
		ref = "origin/main"
	}
	for _, on := range ons {
		foundDone := false
		for _, root := range tracker.Roots() {
			doc := fmt.Sprintf("%s/%s.md", store.DirFor(store.KindRaft, store.StateDone, on, root), on)
			if _, _, code, err := cli.GitRun(ctx, dir, env, "cat-file", "-e", ref+":"+doc); err == nil && code == 0 {
				foundDone = true
				break
			}
		}
		if !foundDone {
			allDone = false
			break
		}
	}
	if allDone {
		tip, merr := MainTip(ctx, dir, env)
		return tip, "main", merr
	}
	name := raftID + "/base"
	if tip, ok := SHAOf(ctx, dir, env, "origin/"+name); ok {
		return tip, name, nil
	}
	if tip, ok := SHAOf(ctx, dir, env, name); ok {
		return tip, name, nil
	}
	tip, err := MainTip(ctx, dir, env)
	return tip, "main", err
}

// MainFork returns the commit where tip's first-parent chain left mainSHA (or MainTip when mainSHA is empty).
func MainFork(ctx context.Context, dir string, env []string, tip, mainSHA string) (string, error) {
	onto := mainSHA
	if onto == "" {
		var err error
		onto, err = MainTip(ctx, dir, env)
		if err != nil {
			return "", err
		}
	}
	walked, _, wCode, wErr := cli.GitRun(ctx, dir, env, "rev-list", "--first-parent", "^"+onto, tip)
	if wErr == nil && wCode == 0 {
		oldest := ""
		for _, line := range strings.Split(walked, "\n") {
			if line != "" {
				oldest = line
			}
		}
		if oldest != "" {
			parOut, _, pCode, pErr := cli.GitRun(ctx, dir, env, "rev-parse", "--verify", oldest+"^1")
			if pErr == nil && pCode == 0 {
				if psha := strings.TrimSpace(parOut); psha != "" {
					return psha, nil
				}
			}
		}
	}
	mbOut, _, mbCode, mbErr := cli.GitRun(ctx, dir, env, "merge-base", onto, tip)
	if mbErr == nil && mbCode == 0 {
		if sha := strings.TrimSpace(mbOut); sha != "" {
			return sha, nil
		}
	}
	return onto, nil
}

// LayerOneBase returns the base commit SHA and PR base branch name against which layer 1 of raftID is judged.
func LayerOneBase(ctx context.Context, dir string, env []string, tracker *store.Tracker, raftID, firstTip, mainSHA string) (string, string, error) {
	tip, pr, err := RaftBase(ctx, dir, env, tracker, raftID)
	if err != nil {
		return "", "", err
	}
	if pr != "main" {
		return tip, pr, nil
	}
	onto := mainSHA
	if onto == "" {
		onto = tip
	}
	if firstTip == "" {
		return onto, pr, nil
	}
	fork, err := MainFork(ctx, dir, env, firstTip, onto)
	if err != nil {
		return "", "", err
	}
	heldOut, _, heldCode, heldErr := cli.GitRun(ctx, dir, env,
		"log", "-1", "--format=%H", "--fixed-strings",
		"--grep="+BaseSubject(raftID, ""),
		fork+".."+firstTip,
	)
	if heldErr != nil || heldCode != 0 || strings.TrimSpace(heldOut) != "" {
		return onto, pr, nil
	}
	return fork, pr, nil
}

// LayersOf discovers all local and origin/ layer branches for raftID, sorted by ascending position.
func LayersOf(ctx context.Context, dir string, env []string, raftID string) []Layer {
	listed, _, code, err := cli.GitRun(ctx, dir, env, "for-each-ref", "--format=%(refname:short)", "refs/heads", "refs/remotes/origin")
	byPos := make(map[int]Layer)
	if err == nil && code == 0 {
		for _, line := range strings.Split(listed, "\n") {
			if line == "" {
				continue
			}
			if l, ok := ParseLayer(line); ok && l.Raft == raftID {
				byPos[l.Position] = l
			}
		}
	}
	out := make([]Layer, 0, len(byPos))
	for _, l := range byPos {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Position < out[j].Position
	})
	return out
}

// LayerTip returns the commit SHA of origin/<layer> or local <layer>.
func LayerTip(ctx context.Context, dir string, env []string, layer Layer) (string, bool) {
	if sha, ok := SHAOf(ctx, dir, env, "origin/"+layer.Name); ok {
		return sha, true
	}
	return SHAOf(ctx, dir, env, layer.Name)
}

// LocalOrOriginTip returns local <layer> when it fast-forwards origin/<layer>, else origin/<layer>, else whichever exists.
func LocalOrOriginTip(ctx context.Context, dir string, env []string, layer Layer) (string, bool) {
	loc, hasLoc := SHAOf(ctx, dir, env, layer.Name)
	rem, hasRem := SHAOf(ctx, dir, env, "origin/"+layer.Name)
	if hasLoc && hasRem {
		if _, _, code, err := cli.GitRun(ctx, dir, env, "merge-base", "--is-ancestor", rem, loc); err == nil && code == 0 {
			return loc, true
		}
		return rem, true
	}
	if hasLoc {
		return loc, true
	}
	return rem, hasRem
}

// SyncMergePaths reports whether sha is a clean 2-parent sync merge of an ancestor of mainSHA and returns any extra modified paths.
func SyncMergePaths(ctx context.Context, dir string, env []string, sha, parents, mainSHA string) (bool, []string) {
	ps := strings.Fields(parents)
	if len(ps) != 2 {
		return false, nil
	}
	onto := mainSHA
	if onto == "" {
		var err error
		onto, err = MainTip(ctx, dir, env)
		if err != nil || onto == "" {
			return false, nil
		}
	}
	if _, _, code, err := cli.GitRun(ctx, dir, env, "merge-base", "--is-ancestor", ps[1], onto); err != nil || code != 0 {
		return false, nil
	}
	mtOut, _, mtCode, mtErr := cli.GitRun(ctx, dir, env, "merge-tree", "--write-tree", ps[0], ps[1])
	if mtErr != nil || mtCode != 0 {
		return false, nil
	}
	m := firstHexRe.FindStringSubmatch(mtOut)
	if m == nil {
		return false, nil
	}
	cleanTree := m[1]
	ctOut, _, ctCode, ctErr := cli.GitRun(ctx, dir, env, "rev-parse", sha+"^{tree}")
	if ctErr != nil || ctCode != 0 {
		return false, nil
	}
	commitTree := strings.TrimSpace(ctOut)
	if commitTree == "" {
		return false, nil
	}
	if cleanTree == commitTree {
		return true, []string{}
	}
	diffOut, _, dCode, dErr := cli.GitRun(ctx, dir, env, "diff-tree", "--no-commit-id", "--name-only", "-r", cleanTree, commitTree)
	if dErr != nil || dCode != 0 {
		return false, nil
	}
	extra := make([]string, 0)
	for _, p := range strings.Split(diffOut, "\n") {
		if p != "" {
			extra = append(extra, p)
		}
	}
	return true, extra
}

// IssueTitle returns the frontmatter title of item or item.ID when absent.
func IssueTitle(dir string, item store.Item) string {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc)))
	if err != nil {
		return item.ID
	}
	if title := cli.LenientFront(string(raw))["title"]; title != "" {
		return title
	}
	return item.ID
}

// IsPostFinishPath reports whether path is an allowed post-finish tracker file for raftID.
func IsPostFinishPath(path, raftID string) bool {
	if strings.Contains(path, "/spend.d/") || postLessonRe.MatchString(path) {
		return true
	}
	raftPrefix := "/rafts/active/" + raftID + "/"
	if idx := strings.Index(path, raftPrefix); idx >= 0 {
		name := path[idx+len(raftPrefix):]
		if !strings.Contains(name, "/") {
			if name == "trace.md" || postTraceRe.MatchString(name) || name == "spend.md" || name == "staged.md" || name == "harvest.md" || name == raftID+".md" || name == handoff.FileName || postReviewRe.MatchString(name) {
				return true
			}
		}
	}
	if postIssueFileRe.MatchString(path) {
		return true
	}
	if m := postIssueDocRe.FindStringSubmatch(path); m != nil && m[1] == m[2] {
		return true
	}
	return false
}

// CatBatch reads git blobs for specs in request order via BatchBlobs, returning "" for missing objects and an error if git fails.
func CatBatch(ctx context.Context, dir string, env []string, specs []string) ([]string, error) {
	out := make([]string, len(specs))
	if len(specs) == 0 {
		return out, nil
	}
	got, err := BatchBlobs(ctx, dir, env, specs)
	if err != nil {
		return nil, err
	}
	for i, spec := range specs {
		out[i] = got[spec]
	}
	return out, nil
}

// StagedMemberDirs returns sorted active member directories for raftID derived from rev's ls-tree and one CatBatch read.
func StagedMemberDirs(ctx context.Context, dir string, env []string, rev, lsTreeText, raftRoot, raftID string) ([]string, error) {
	paths := stageproof.CandidateDocPaths(lsTreeText, raftRoot)
	if len(paths) == 0 {
		return nil, nil
	}
	specs := make([]string, len(paths))
	for i, p := range paths {
		specs[i] = rev + ":" + p
	}
	bodies, err := CatBatch(ctx, dir, env, specs)
	if err != nil {
		return nil, err
	}
	docsByPath := make(map[string]string, len(paths))
	for i, p := range paths {
		if bodies[i] != "" {
			docsByPath[p] = bodies[i]
		}
	}
	return stageproof.MemberDirsFromDocs(docsByPath, raftRoot, raftID), nil
}

// LayerFinishSHA returns the finish commit SHA for layer on base (allowing post-finish metadata commits above it).
func LayerFinishSHA(ctx context.Context, dir string, env []string, tracker *store.Tracker, layer Layer, base, overrideTip string) (string, bool) {
	tip := overrideTip
	if tip == "" {
		var ok bool
		tip, ok = LayerTip(ctx, dir, env, layer)
		if !ok {
			return "", false
		}
	}
	if tip == "" || base == "" {
		return "", false
	}
	cntOut, _, cntCode, cntErr := cli.GitRun(ctx, dir, env, "rev-list", "--count", base+".."+tip)
	if cntErr != nil || cntCode != 0 {
		return "", false
	}
	count, _ := strconv.Atoi(strings.TrimSpace(cntOut))
	if count == 0 {
		return "", false
	}
	title := layer.Issue
	if issue, ferr := tracker.Find(layer.Issue); ferr == nil && issue != nil {
		title = IssueTitle(dir, *issue)
	}
	if count == 1 {
		subjOut, _, sCode, sErr := cli.GitRun(ctx, dir, env, "log", "-1", "--format=%s", tip)
		parOut, _, pCode, pErr := cli.GitRun(ctx, dir, env, "rev-parse", tip+"^")
		if sErr != nil || sCode != 0 || pErr != nil || pCode != 0 {
			return "", false
		}
		if Finished(count, strings.TrimSpace(subjOut), strings.TrimSpace(parOut), base, layer.Issue, title) {
			return tip, true
		}
		return "", false
	}
	raw, _, rCode, rErr := cli.GitRun(ctx, dir, env, "log", "--first-parent", "--reverse", "--format=%H%x09%P%x09%s", base+".."+tip)
	if rErr != nil || rCode != 0 {
		return "", false
	}
	type commitRec struct {
		sha, parent, parents, subject string
	}
	commits := make([]commitRec, 0)
	for _, line := range strings.Split(raw, "\n") {
		m := commitLogRowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		firstParent := ""
		if pm := firstHexRe.FindStringSubmatch(m[2]); pm != nil {
			firstParent = pm[1]
		}
		commits = append(commits, commitRec{
			sha:     m[1],
			parent:  firstParent,
			parents: m[2],
			subject: m[3],
		})
	}
	if len(commits) == 0 {
		return "", false
	}
	first := commits[0]
	if !Finished(1, first.subject, first.parent, base, layer.Issue, title) {
		return "", false
	}
	for i := 1; i < len(commits); i++ {
		c := commits[i]
		isSync, syncExtra := SyncMergePaths(ctx, dir, env, c.sha, c.parents, "")
		if isSync {
			for _, p := range syncExtra {
				if !IsPostFinishPath(p, layer.Raft) {
					return "", false
				}
			}
			continue
		}
		if strings.Contains(c.parents, " ") {
			return "", false
		}
		var diffOut string
		var dCode int
		var dErr error
		if c.parent != "" {
			diffOut, _, dCode, dErr = cli.GitRun(ctx, dir, env, "diff-tree", "--no-commit-id", "--name-only", "-r", c.parent, c.sha)
		} else {
			diffOut, _, dCode, dErr = cli.GitRun(ctx, dir, env, "diff-tree", "--no-commit-id", "--name-only", "-r", c.sha)
		}
		if dErr != nil || dCode != 0 {
			return "", false
		}
		fileCount := 0
		for _, p := range strings.Split(diffOut, "\n") {
			if p == "" {
				continue
			}
			fileCount++
			if !IsPostFinishPath(p, layer.Raft) {
				return "", false
			}
		}
		if fileCount == 0 {
			return "", false
		}
	}
	return first.sha, true
}

// LayerFinished reports whether layer has a valid finish commit on base.
func LayerFinished(ctx context.Context, dir string, env []string, tracker *store.Tracker, layer Layer, base string) bool {
	_, ok := LayerFinishSHA(ctx, dir, env, tracker, layer, base, "")
	return ok
}

var patchIDHexRe = regexp.MustCompile(`^([0-9a-f]{40})(?:\s|$)`)

// PatchID returns the stable 40-hex git patch-id of commit sha, or "" when unavailable.
func PatchID(ctx context.Context, dir string, env []string, sha string) (string, error) {
	if sha == "" {
		return "", nil
	}
	diffOut, _, err := gitx.RunEnv(ctx, dir, env, nil, "diff-tree", "-p", sha)
	if err != nil {
		return "", nil
	}
	pidOut, _, err := gitx.RunEnv(ctx, dir, env, []byte(diffOut), "patch-id", "--stable")
	if err != nil {
		return "", nil
	}
	if m := patchIDHexRe.FindStringSubmatch(pidOut); m != nil {
		return m[1], nil
	}
	return "", nil
}

// LayerReworkState classifies an active issue's layer as "backlog", "unfinished", or "finished" with its finish patch-id and SHA.
func LayerReworkState(ctx context.Context, dir string, env []string, raftID, issueID string, tipOverrides map[int]string) (state, patchID, finishSHA string, err error) {
	if raftID == "" {
		return "backlog", "", "", nil
	}
	layers := LayersOf(ctx, dir, env, raftID)
	if len(layers) == 0 {
		return "backlog", "", "", nil
	}
	tracker, terr := store.OpenTracker(dir)
	if terr != nil {
		return "", "", "", terr
	}
	layers = OrderedLayers(ctx, dir, env, tracker, raftID, layers)
	tipOf := func(layer Layer) string {
		if tipOverrides != nil {
			if ov, ok := tipOverrides[layer.Position]; ok && ov != "" {
				return ov
			}
		}
		if t, ok := LocalOrOriginTip(ctx, dir, env, layer); ok {
			return t
		}
		return ""
	}
	base, _, berr := LayerOneBase(ctx, dir, env, tracker, raftID, tipOf(layers[0]), "")
	if berr != nil {
		return "backlog", "", "", nil
	}
	for _, layer := range layers {
		tip := tipOf(layer)
		if layer.Issue == issueID {
			if tip == "" || base == "" {
				return "backlog", "", "", nil
			}
			if fsha, ok := LayerFinishSHA(ctx, dir, env, tracker, layer, base, tip); ok && fsha != "" {
				pid, perr := PatchID(ctx, dir, env, fsha)
				if perr != nil {
					return "", "", "", perr
				}
				return "finished", pid, fsha, nil
			}
			cntOut, _, cntCode, cntErr := cli.GitRun(ctx, dir, env, "rev-list", "--count", base+".."+tip)
			count := 0
			if cntErr == nil && cntCode == 0 {
				count, _ = strconv.Atoi(strings.TrimSpace(cntOut))
			}
			if count == 0 {
				return "backlog", "", "", nil
			}
			logOut, _, logCode, logErr := cli.GitRun(ctx, dir, env, "log", "--format=%s", base+".."+tip)
			if logErr == nil && logCode == 0 {
				allMeta := true
				anyLine := false
				for _, line := range strings.Split(logOut, "\n") {
					if line == "" {
						continue
					}
					anyLine = true
					if !strings.HasPrefix(line, "tracker: start") && !strings.HasPrefix(line, "tracker: approve") {
						allMeta = false
						break
					}
				}
				if anyLine && allMeta {
					return "backlog", "", "", nil
				}
			}
			return "unfinished", "", "", nil
		}
		base = tip
	}
	return "backlog", "", "", nil
}

// FinishPatchID returns the stable patch-id and commit SHA of issueID's finished layer in raftID, or ("", "", nil) if not finished.
func FinishPatchID(ctx context.Context, dir string, env []string, raftID, issueID string, tipOverrides map[int]string) (patchID, finishSHA string, err error) {
	st, pid, sha, err := LayerReworkState(ctx, dir, env, raftID, issueID, tipOverrides)
	if err != nil {
		return "", "", err
	}
	if st != "finished" {
		return "", "", nil
	}
	return pid, sha, nil
}

// MainRef returns "origin/main" when present, else "main", else "".
func MainRef(ctx context.Context, dir string, env []string) string {
	if _, ok := SHAOf(ctx, dir, env, "origin/main"); ok {
		return "origin/main"
	}
	if _, ok := SHAOf(ctx, dir, env, "main"); ok {
		return "main"
	}
	return ""
}

// Landed reports whether issueID is under issues/done/<id>/<id>.md on origin/main (or main when no origin exists).
func Landed(ctx context.Context, dir string, env []string, tracker *store.Tracker, issueID string) bool {
	ref := MainRef(ctx, dir, env)
	if ref == "" || tracker == nil {
		return false
	}
	for _, root := range tracker.Roots() {
		doc := fmt.Sprintf("%s/%s.md", store.DirFor(store.KindIssue, store.StateDone, issueID, root), issueID)
		if _, _, code, err := cli.GitRun(ctx, dir, env, "cat-file", "-e", ref+":"+doc); err == nil && code == 0 {
			return true
		}
	}
	return false
}

// Marked reports whether raft carries `layers: reviewed` in its frontmatter on origin/main (or main when no origin exists).
func Marked(ctx context.Context, dir string, env []string, raft store.Item) bool {
	ref := MainRef(ctx, dir, env)
	if ref == "" {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc)))
		return err == nil && cli.LenientFront(string(raw))["layers"] == "reviewed"
	}
	for _, st := range []store.State{store.StateActive, store.StateDone, store.StateBacklog} {
		doc := fmt.Sprintf("%s/%s.md", store.DirFor(store.KindRaft, st, raft.ID, raft.Root), raft.ID)
		if out, _, code, err := cli.GitRun(ctx, dir, env, "show", ref+":"+doc); err == nil && code == 0 {
			return cli.LenientFront(out)["layers"] == "reviewed"
		}
	}
	return false
}

// Rounds returns sorted integer round numbers for files named <prefix>NNN.md in raftDir at ref (or worktree when ref == "").
func Rounds(ctx context.Context, dir string, env []string, ref, raftDir, prefix string) []int {
	var names []string
	if ref != "" {
		out, _, code, err := cli.GitRun(ctx, dir, env, "ls-tree", "--name-only", ref, raftDir+"/")
		if err != nil || code != 0 {
			return nil
		}
		for _, p := range strings.Split(out, "\n") {
			if p != "" {
				names = append(names, filepath.Base(p))
			}
		}
	} else {
		entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(raftDir)))
		if err != nil {
			return nil
		}
		for _, e := range entries {
			if !e.IsDir() {
				names = append(names, e.Name())
			}
		}
	}
	nums := make([]int, 0)
	for _, name := range names {
		rest, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}
		m := roundDigitsRe.FindStringSubmatch(rest)
		if m == nil || len(rest) != len(m[0]) {
			continue
		}
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			nums = append(nums, n)
		}
	}
	sort.Ints(nums)
	return nums
}

// AboveLandingBase returns the fork commit below a layer whose predecessor already landed, or mainSHA if its base is not on main.
func AboveLandingBase(ctx context.Context, dir string, env []string, tip, mainSHA, issueID, raftID string) (string, error) {
	onto := mainSHA
	if onto == "" {
		var err error
		onto, err = MainTip(ctx, dir, env)
		if err != nil {
			return "", err
		}
	}
	if tip == "" {
		return onto, nil
	}
	fork, err := MainFork(ctx, dir, env, tip, onto)
	if err != nil {
		return onto, err
	}
	raw, _, code, lerr := cli.GitRun(ctx, dir, env, "log", "--first-parent", "--reverse", "--format=%H%x09%P%x09%s", fork+".."+tip)
	if lerr != nil || code != 0 {
		return onto, nil
	}
	finishPrefix := issueID + ": "
	startMark := "tracker: start " + raftID
	ownBase := ""
	for _, line := range strings.Split(raw, "\n") {
		m := commitLogRowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		subj := m[3]
		if strings.HasPrefix(subj, finishPrefix) || strings.HasPrefix(subj, startMark) {
			if pm := firstHexRe.FindStringSubmatch(m[2]); pm != nil {
				ownBase = pm[1]
			}
			break
		}
	}
	if ownBase == "" {
		return onto, nil
	}
	if _, _, ac, aerr := cli.GitRun(ctx, dir, env, "merge-base", "--is-ancestor", ownBase, onto); aerr == nil && ac == 0 {
		return ownBase, nil
	}
	return onto, nil
}

// BaseOf returns the base commit SHA and PR base branch name for the layer at 1-based pos.
func BaseOf(ctx context.Context, dir string, env []string, tracker *store.Tracker, raftID string, pos int, issueID, tip, prevTip string, prevLanded bool, mainSHA string) (string, string, error) {
	if pos <= 1 {
		return LayerOneBase(ctx, dir, env, tracker, raftID, tip, mainSHA)
	}
	if prevLanded {
		baseTip, prBase, err := RaftBase(ctx, dir, env, tracker, raftID)
		if err != nil {
			return "", "", err
		}
		if prBase != "main" {
			return baseTip, prBase, nil
		}
		onto := mainSHA
		if onto == "" {
			onto = baseTip
		}
		if tip == "" {
			return onto, "main", nil
		}
		b, berr := AboveLandingBase(ctx, dir, env, tip, onto, issueID, raftID)
		return b, "main", berr
	}
	return prevTip, "", nil
}

// LayersByIssue indexes layers by their issue ID.
func LayersByIssue(layers []Layer) map[string]Layer {
	out := make(map[string]Layer, len(layers))
	for _, l := range layers {
		out[l.Issue] = l
	}
	return out
}

// NextLayerPos returns the next free layer branch number (1 when none exist, else max position + 1).
func NextLayerPos(layers []Layer) int {
	best := 0
	for _, l := range layers {
		if l.Position > best {
			best = l.Position
		}
	}
	return best + 1
}

// OrderedLayers reorders layers by raft execution order (Order & dependencies plus added.Place) without renaming branches.
func OrderedLayers(ctx context.Context, dir string, env []string, tracker *store.Tracker, raftID string, layers []Layer) []Layer {
	if len(layers) <= 1 || raftID == "" {
		return layers
	}
	if tracker == nil {
		var err error
		tracker, err = store.OpenTracker(dir)
		if err != nil {
			return layers
		}
	}
	raft, err := tracker.Get(raftID)
	if err != nil || raft == nil {
		return layers
	}
	ref := ""
	if raft.State == store.StateActive {
		ref = MainRef(ctx, dir, env)
	}
	reader := gitx.ReaderFor(ctx, gitx.ReaderOptions{Dir: dir, Env: env})
	raftDoc := ""
	if ref != "" {
		if obj, ok, rerr := reader.Read(ref + ":" + raft.Doc); rerr == nil && ok {
			raftDoc = string(obj.Data)
		}
	}
	if raftDoc == "" {
		if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc))); rerr == nil {
			raftDoc = string(raw)
		}
	}
	raftFM := cli.LenientFront(raftDoc)
	byIssue := LayersByIssue(layers)
	idSet := make(map[string]bool, len(layers)+4)
	for _, l := range layers {
		idSet[l.Issue] = true
	}
	for _, id := range frontmatter.IDList(raftFM["issues"]) {
		idSet[id] = true
	}
	facts := make([]added.Fact, 0, len(idSet))
	baseSet := make(map[string]bool, len(idSet))
	specs := make([]trackerfmt.OrderMember, 0, len(idSet))
	for id := range idSet {
		doc := ""
		docDir := ""
		if ref != "" {
			for _, st := range []store.State{store.StateDone, store.StateActive, store.StateBacklog} {
				candDir := store.DirFor(store.KindIssue, st, id, raft.Root)
				candDoc := candDir + "/" + id + ".md"
				if obj, ok, rerr := reader.Read(ref + ":" + candDoc); rerr == nil && ok {
					doc = string(obj.Data)
					docDir = candDir
					break
				}
			}
		}
		if doc == "" {
			if it, ferr := tracker.Find(id); ferr == nil && it != nil {
				if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(it.Doc))); rerr == nil {
					doc = string(raw)
					docDir = it.Dir
				}
			}
		}
		fm := cli.LenientFront(doc)
		waits := fm["waits"]
		approved := false
		if waits != "" && docDir != "" {
			if ref != "" {
				_, _, _, ok, _ := reader.Info(ref + ":" + docDir + "/approval.md")
				approved = ok
			} else {
				_, serr := os.Stat(filepath.Join(dir, filepath.FromSlash(docDir), "approval.md"))
				approved = serr == nil
			}
		}
		facts = append(facts, added.Fact{
			ID:       id,
			Landed:   Landed(ctx, dir, env, tracker, id),
			Waits:    waits,
			Before:   fm["before"],
			Approved: approved,
		})
		if waits == "" {
			baseSet[id] = true
			specs = append(specs, trackerfmt.OrderMember{
				ID:        id,
				DependsOn: frontmatter.IDList(fm["depends_on"]),
			})
		}
	}
	var baseIDs []string
	if orderedBase, oerr := trackerfmt.OrderMembers(raftID, trackerfmt.OrderSection(raftDoc), specs); oerr == nil && len(orderedBase) > 0 {
		baseIDs = orderedBase
	} else {
		baseIDs = make([]string, 0, len(baseSet))
		seenBase := make(map[string]bool, len(baseSet))
		for _, id := range frontmatter.IDList(trackerfmt.OrderSection(raftDoc)) {
			if baseSet[id] && !seenBase[id] {
				seenBase[id] = true
				baseIDs = append(baseIDs, id)
			}
		}
		var rest []string
		for id := range baseSet {
			if !seenBase[id] {
				rest = append(rest, id)
			}
		}
		sort.Strings(rest)
		baseIDs = append(baseIDs, rest...)
	}
	ordered := added.Place(baseIDs, facts)
	out := make([]Layer, 0, len(layers))
	seen := make(map[string]bool, len(layers))
	for _, id := range ordered {
		if l, ok := byIssue[id]; ok {
			out = append(out, l)
			seen[id] = true
		}
	}
	for _, l := range layers {
		if !seen[l.Issue] {
			out = append(out, l)
		}
	}
	return out
}

// OrderedTopLayer returns the last layer of raftID in execution order.
func OrderedTopLayer(ctx context.Context, dir string, env []string, tracker *store.Tracker, raftID string, layers []Layer) (Layer, bool) {
	if len(layers) == 0 {
		return Layer{}, false
	}
	ordered := OrderedLayers(ctx, dir, env, tracker, raftID, layers)
	return ordered[len(ordered)-1], true
}

// TopLayer returns the last ordered member in issues (up to through when set) that has a layer branch.
func TopLayer(issues []store.Item, layers []Layer, through string) (Layer, bool) {
	if len(layers) == 0 {
		return Layer{}, false
	}
	if len(issues) == 0 {
		return layers[len(layers)-1], true
	}
	byIssue := LayersByIssue(layers)
	limit := len(issues)
	if through != "" {
		for i, iss := range issues {
			if iss.ID == through {
				limit = i + 1
				break
			}
		}
	}
	for i := limit - 1; i >= 0; i-- {
		if l, ok := byIssue[issues[i].ID]; ok {
			return l, true
		}
	}
	return Layer{}, false
}

// LayerBelow returns the base commit SHA and PR base branch name for issueID using ordered issues and existing layers.
func LayerBelow(ctx context.Context, dir string, env []string, tracker *store.Tracker, raftID string, issues []store.Item, layers []Layer, issueID, mainSHA string) (string, string, error) {
	byIssue := LayersByIssue(layers)
	idx := -1
	for i, iss := range issues {
		if iss.ID == issueID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return "", "", fmt.Errorf("%s is not a member of %s", issueID, raftID)
	}
	tip := ""
	if cur, ok := byIssue[issueID]; ok {
		tip, _ = LocalOrOriginTip(ctx, dir, env, cur)
	}
	anyLanded := false
	for j := idx - 1; j >= 0; j-- {
		if Landed(ctx, dir, env, tracker, issues[j].ID) {
			anyLanded = true
			continue
		}
		if prev, ok := byIssue[issues[j].ID]; ok {
			prevTip, _ := LocalOrOriginTip(ctx, dir, env, prev)
			b, _, err := BaseOf(ctx, dir, env, tracker, raftID, 2, issueID, tip, prevTip, false, mainSHA)
			if err != nil {
				return "", "", err
			}
			return b, prev.Name, nil
		}
	}
	if anyLanded {
		return BaseOf(ctx, dir, env, tracker, raftID, 2, issueID, tip, "", true, mainSHA)
	}
	return BaseOf(ctx, dir, env, tracker, raftID, 1, issueID, tip, "", false, mainSHA)
}

// BaseFor computes the base commit SHA and PR base branch name for pos (1-based) using ordered issues and existing layers.
func BaseFor(ctx context.Context, dir string, env []string, tracker *store.Tracker, raftID string, issues []store.Item, have map[int]Layer, pos int, mainSHA string) (string, string, error) {
	if pos < 1 || pos > len(issues) {
		return "", "", fmt.Errorf("%s has no issue at position %d", raftID, pos)
	}
	tip := ""
	if cur, ok := have[pos]; ok {
		tip, _ = LocalOrOriginTip(ctx, dir, env, cur)
	}
	if pos == 1 {
		return BaseOf(ctx, dir, env, tracker, raftID, 1, issues[0].ID, tip, "", false, mainSHA)
	}
	prevIssue := issues[pos-2]
	prevLanded := Landed(ctx, dir, env, tracker, prevIssue.ID)
	prevTip := ""
	prevName := Branch(raftID, pos-1, prevIssue.ID)
	if prev, ok := have[pos-1]; ok {
		prevTip, _ = LocalOrOriginTip(ctx, dir, env, prev)
		prevName = prev.Name
	}
	b, pr, err := BaseOf(ctx, dir, env, tracker, raftID, pos, issues[pos-1].ID, tip, prevTip, prevLanded, mainSHA)
	if err != nil {
		return "", "", err
	}
	if !prevLanded {
		pr = prevName
	}
	return b, pr, nil
}

// FinishStamp returns the finish commit SHA and stable patch-id for layer on base.
func FinishStamp(ctx context.Context, dir string, env []string, tracker *store.Tracker, layer Layer, base, overrideTip string) (finishSHA, patchID string, ok bool) {
	fsha, fin := LayerFinishSHA(ctx, dir, env, tracker, layer, base, overrideTip)
	if !fin || fsha == "" {
		return "", "", false
	}
	pid, _ := PatchID(ctx, dir, env, fsha)
	return fsha, pid, true
}

// LatestIssueReview reads the highest review-NNN.md and matching refute-NNN.md in issueDir at ref (or worktree when ref == "").
func LatestIssueReview(ctx context.Context, dir string, env []string, ref, issueDir string) (reviewName, reviewText, refuteName, refuteText string, num int) {
	var names []string
	if ref != "" {
		out, _, code, err := cli.GitRun(ctx, dir, env, "ls-tree", "--name-only", ref, issueDir+"/")
		if err == nil && code == 0 {
			for _, p := range strings.Split(out, "\n") {
				if p != "" {
					names = append(names, filepath.Base(p))
				}
			}
		}
	} else {
		if entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(issueDir))); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					names = append(names, e.Name())
				}
			}
		}
	}
	for _, name := range names {
		if m := issueRevNameRe.FindStringSubmatch(name); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > num {
				num = n
				reviewName = name
			}
		}
	}
	if num == 0 {
		return "", "", "", "", 0
	}
	refuteName = fmt.Sprintf("refute-%03d.md", num)
	read := func(name string) string {
		rel := issueDir + "/" + name
		if ref != "" {
			out, _, code, err := cli.GitRun(ctx, dir, env, "show", ref+":"+rel)
			if err == nil && code == 0 {
				return out
			}
			return ""
		}
		if raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))); err == nil {
			return string(raw)
		}
		return ""
	}
	return reviewName, read(reviewName), refuteName, read(refuteName), num
}

// IssueRiskOnMain returns issue's risk: frontmatter from origin/main (or main when no origin exists), or "".
func IssueRiskOnMain(ctx context.Context, dir string, env []string, issue store.Item) string {
	ref := MainRef(ctx, dir, env)
	candidates := []string{
		issue.Doc,
		store.DirFor(store.KindIssue, store.StateActive, issue.ID, issue.Root) + "/" + issue.ID + ".md",
		store.DirFor(store.KindIssue, store.StateDone, issue.ID, issue.Root) + "/" + issue.ID + ".md",
		store.DirFor(store.KindIssue, store.StateBacklog, issue.ID, issue.Root) + "/" + issue.ID + ".md",
	}
	seen := make(map[string]bool, len(candidates))
	for _, rel := range candidates {
		if rel == "" || seen[rel] {
			continue
		}
		seen[rel] = true
		if out, _, code, err := cli.GitRun(ctx, dir, env, "show", ref+":"+rel); err == nil && code == 0 {
			return cli.LenientFront(out)["risk"]
		}
	}
	return ""
}

// CompleteReason returns "" when layer is complete (finished, and if risky on a marked raft, reviewed and current), else a refusal.
func CompleteReason(ctx context.Context, dir string, env []string, tracker *store.Tracker, raft, issue store.Item, layer Layer, base, overrideTip string) string {
	return CompleteReasonWithWaiver(ctx, dir, env, tracker, raft, issue, layer, base, overrideTip, false)
}

// CompleteReasonWithWaiver enforces FinishStamp unconditionally and waives only the per-layer review check when skipPerLayerReview is true.
func CompleteReasonWithWaiver(ctx context.Context, dir string, env []string, tracker *store.Tracker, raft, issue store.Item, layer Layer, base, overrideTip string, skipPerLayerReview bool) string {
	tip := overrideTip
	if tip == "" {
		tip, _ = LocalOrOriginTip(ctx, dir, env, layer)
	}
	finishSHA, patchID, ok := FinishStamp(ctx, dir, env, tracker, layer, base, tip)
	if !ok {
		return fmt.Sprintf("%s is not finished: zn finish %s", issue.ID, issue.ID)
	}
	if skipPerLayerReview || !Marked(ctx, dir, env, raft) {
		return ""
	}
	issueDoc := ""
	if tip != "" {
		if out, _, code, err := cli.GitRun(ctx, dir, env, "show", tip+":"+issue.Doc); err == nil && code == 0 {
			issueDoc = out
		}
	}
	if issueDoc == "" {
		if raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(issue.Doc))); err == nil {
			issueDoc = string(raw)
		}
	}
	// Fail closed: require per-layer review if either origin/main or the branch says risk: risky,
	// while reading ## Open to the human rulings from the branch tip (F5).
	risk := cli.LenientFront(issueDoc)["risk"]
	if completion.RequiresReview(IssueRiskOnMain(ctx, dir, env, issue)) {
		risk = "risky"
	}
	if !completion.RequiresReview(risk) {
		return ""
	}
	revName, revText, refName, refText, _ := LatestIssueReview(ctx, dir, env, tip, issue.Dir)
	checks := AnswerChecksFor(ctx, dir, env, tracker, issue)
	checks.HasNotWorthDoingLesson = func(id string) bool {
		return HasNotWorthDoingLessonAt(ctx, dir, env, tracker.Registry, tip, id)
	}
	why := completion.Layer(completion.LayerInput{
		Risk:       risk,
		FinishSHA:  finishSHA,
		PatchID:    patchID,
		Review:     revText,
		Refute:     refText,
		Doc:        issueDoc,
		ReviewName: revName,
		RefuteName: refName,
		TargetID:   issue.ID,
		IsBacklog:  checks.IsBacklog,
		Checks:     checks,
	})
	if why != "" {
		return fmt.Sprintf("%s is not complete: %s", issue.ID, why)
	}
	return ""
}
