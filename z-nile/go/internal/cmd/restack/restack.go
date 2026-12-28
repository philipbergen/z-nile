package restack

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"time"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/optstack"
	"znile/internal/statebus"
	"znile/internal/store"
)

// ConflictExit is the distinct exit code returned when restack stops on a rebase conflict.
const ConflictExit = 3

// ErrRedCheck is returned when a restacked layer or raft fails check.sh.
var ErrRedCheck = errors.New("restack check failed")

// RedCheckError carries the user-facing message for a failed check.sh during restack.
type RedCheckError struct {
	Message string
}

// Error implements the error interface.
func (e *RedCheckError) Error() string { return e.Message }

// Unwrap returns ErrRedCheck.
func (e *RedCheckError) Unwrap() error { return ErrRedCheck }

type pendingPush struct {
	layer guardutil.Layer
	lease string
	sha   string
}

type exitCodeErr struct {
	code int
}

// Error implements the error interface.
func (e exitCodeErr) Error() string { return fmt.Sprintf("exit %d", e.code) }

// Run executes `./zn restack <R-id> [--continue | --abort]` and returns its exit code (0, 1, 3 or 137).
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := runRestack(ctx, e, args); err != nil {
		var codeErr exitCodeErr
		if errors.As(err, &codeErr) {
			return codeErr.code
		}
		var redErr *RedCheckError
		if errors.As(err, &redErr) {
			fmt.Fprintln(e.Stderr, redErr.Message)
			return 1
		}
		return stateutil.WriteErr(e.Stderr, "restack", err)
	}
	return 0
}

func runRestack(ctx context.Context, e guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, nil)
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: restack <R-id> [--continue | --abort]")
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raft, err := tracker.Get(pos[0])
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if raft.Kind != store.KindRaft {
		return stateutil.CLIFailf("%s is not a raft", raft.ID)
	}
	hasCont := len(opts["--continue"]) > 0
	hasAbort := len(opts["--abort"]) > 0
	hasCascade := len(opts["--cascade"]) > 0
	if hasCascade && (hasCont || hasAbort) {
		return stateutil.CLIFail("--cascade cannot be combined with --continue or --abort")
	}
	if hasCont && hasAbort {
		return stateutil.CLIFail("usage: restack <R-id> [--continue | --abort]")
	}
	mode := "start"
	flag := ""
	if hasCont {
		mode = "continue"
		flag = " --continue"
	} else if hasAbort {
		mode = "abort"
		flag = " --abort"
	} else if hasCascade {
		mode = "cascade"
		flag = " --cascade"
	}
	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "restack", raft.ID, fmt.Sprintf("zn restack %s%s", raft.ID, flag)); err != nil {
		return stateutil.CLIFail(err.Error())
	}

	r := &runner{
		ctx:     ctx,
		e:       e,
		tracker: tracker,
	}
	switch mode {
	case "continue":
		return r.continueRun(*raft)
	case "abort":
		return r.abortRun(*raft)
	case "cascade":
		return r.runCascade(*raft)
	default:
		return r.start(*raft)
	}
}

type runner struct {
	ctx             context.Context
	e               guardutil.Env
	tracker         *store.Tracker
	layers          []guardutil.Layer
	origByLayer     map[string]string
	judgedByLayer   map[string]string
	deferPush       bool
	oldBaseOverride string
	pendingPushes   []pendingPush
	pendingWasOn    bool
	pendingBasePr   string
}

func (r *runner) killAt(point string) error {
	if cli.EnvLookup(r.e.Environ, "ZN_RESTACK_KILL") == point {
		return exitCodeErr{code: 137}
	}
	return nil
}

// git runs git like legacy sh.git: trimmed stdout, or the failure as an engine error.
func (r *runner) git(args ...string) (string, error) {
	return deliveryutil.Git(r.ctx, r.e.RepoRoot, r.e.Environ, args...)
}

func (r *runner) gitDir() (string, error) {
	out, stderr, code, err := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "rev-parse", "--absolute-git-dir")
	if err != nil || code != 0 {
		return "", deliveryutil.GitFailure([]string{"rev-parse", "--absolute-git-dir"}, code, out, stderr, err)
	}
	return strings.TrimSpace(out), nil
}

func (r *runner) stateFile() (string, error) {
	gd, err := r.gitDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(gd, "zn-restack.state"), nil
}

func (r *runner) rebaseOn() bool {
	gd, err := r.gitDir()
	if err != nil {
		return false
	}
	return guardutil.IsDir(filepath.Join(gd, "rebase-merge")) || guardutil.IsDir(filepath.Join(gd, "rebase-apply"))
}

func (r *runner) readState() *State {
	p, err := r.stateFile()
	if err != nil || !guardutil.IsFile(p) {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return ParseState(string(raw))
}

func (r *runner) writeState(state *State) error {
	p, err := r.stateFile()
	if err != nil {
		return err
	}
	return fsx.ReplaceFile(p, []byte(RenderState(state)), 0o644)
}

func (r *runner) isAncestor(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	_, _, code, err := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "merge-base", "--is-ancestor", a, b)
	return err == nil && code == 0
}

func (r *runner) unmergedFiles() []string {
	out, _, _, _ := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "diff", "--name-only", "--diff-filter=U")
	return Lines(out)
}

// dirty reports uncommitted changes; a status git cannot give is an error, never "clean" (legacy sh.git raises).
func (r *runner) dirty() (bool, error) {
	out, err := deliveryutil.Git(r.ctx, r.e.RepoRoot, r.e.Environ, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return out != "", nil
}

// switchBack returns to the branch (or commit) the run started on; a failed git step is returned, as sh.git raises.
func (r *runner) switchBack(state *State) error {
	if state.Back != "" {
		cur, err := deliveryutil.Git(r.ctx, r.e.RepoRoot, r.e.Environ, "branch", "--show-current")
		if err != nil {
			return err
		}
		if cur != state.Back {
			if _, err := deliveryutil.Git(r.ctx, r.e.RepoRoot, r.e.Environ, "switch", "--quiet", state.Back); err != nil {
				return err
			}
		}
	} else if state.Start != "" {
		head, err := deliveryutil.Git(r.ctx, r.e.RepoRoot, r.e.Environ, "rev-parse", "HEAD")
		if err != nil {
			return err
		}
		if head != state.Start {
			if _, err := deliveryutil.Git(r.ctx, r.e.RepoRoot, r.e.Environ, "switch", "--quiet", "--detach", state.Start); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *runner) stoppedAt(state *State) string {
	if state.Conflict != "" {
		return state.Conflict
	}
	gd, err := r.gitDir()
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(gd, "rebase-merge", "head-name"))
	if err != nil {
		return ""
	}
	name := strings.TrimRight(string(raw), " \t\r\n")
	return strings.TrimPrefix(name, "refs/heads/")
}

func (r *runner) count(rng string) int {
	out, _, code, err := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "rev-list", "--count", "--first-parent", "--no-merges", rng)
	if err != nil || code != 0 {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(out))
	return n
}

type commitMeta struct {
	sha     string
	subject string
	parent  string
}

func (r *runner) upstreamOf(layer guardutil.Layer, raftID, tip, onto string) (string, error) {
	forkOut, _, forkCode, forkErr := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "merge-base", tip, onto)
	if forkErr != nil || forkCode != 0 {
		return "", nil
	}
	forkSHA := strings.TrimSpace(forkOut)
	raw, err := r.git("log", "--reverse", "--format=%H%x00%s%x00%P", forkSHA+".."+tip)
	if err != nil {
		return "", err
	}
	metas := make([]commitMeta, 0)
	rows := make([]deliveryutil.CommitRow, 0)
	for _, line := range strings.Split(raw, "\n") {
		if line == "" {
			continue
		}
		sha, rest, ok := strings.Cut(line, "\x00")
		if !ok {
			continue
		}
		subj, pars, ok := strings.Cut(rest, "\x00")
		if !ok {
			continue
		}
		parent := ""
		if fields := strings.Fields(pars); len(fields) > 0 {
			parent = fields[0]
		}
		metas = append(metas, commitMeta{sha: sha, subject: subj, parent: parent})
		rows = append(rows, deliveryutil.CommitRow{Subject: subj, Parent: parent})
	}
	if up := deliveryutil.RebaseUpstream(raftID, "", rows); up != "" {
		return up, nil
	}
	finishParent := r.finishParentOf(layer, tip, rows)
	if up := deliveryutil.RebaseUpstream(raftID, finishParent, rows); up != "" {
		return up, nil
	}
	if lowerTip := r.lowerTipIn(layer, forkSHA, metas); lowerTip != "" {
		return lowerTip, nil
	}
	return forkSHA, nil
}

func (r *runner) layerIndex(name string) int {
	for i, l := range r.layers {
		if l.Name == name {
			return i
		}
	}
	return -1
}

func (r *runner) orderLayers(raft store.Item, layers []guardutil.Layer) []guardutil.Layer {
	issues, err := deliveryutil.OrderedMembers(r.e.RepoRoot, r.tracker, raft)
	if err != nil || len(issues) == 0 {
		return layers
	}
	byIssue := guardutil.LayersByIssue(layers)
	seen := make(map[string]bool, len(layers))
	out := make([]guardutil.Layer, 0, len(layers))
	for _, iss := range issues {
		if l, ok := byIssue[iss.ID]; ok {
			out = append(out, l)
			seen[l.Name] = true
		}
	}
	for _, l := range layers {
		if !seen[l.Name] {
			out = append(out, l)
		}
	}
	return out
}

func (r *runner) lowerTipIn(layer guardutil.Layer, forkSHA string, metas []commitMeta) string {
	idx := r.layerIndex(layer.Name)
	if idx <= 0 || len(metas) == 0 {
		return ""
	}
	lower := r.layers[:idx]
	if len(lower) == 0 {
		return ""
	}
	bySHA := make(map[string]commitMeta, len(metas))
	indexBySHA := make(map[string]int, len(metas))
	for i, m := range metas {
		bySHA[m.sha] = m
		indexBySHA[m.sha] = i
	}
	// Same-run restack / --continue / hand-amended lower layer: prefer highest lower layer's deepest pre-restack tip across local (Orig) and origin (Judged).
	for i := len(lower) - 1; i >= 0; i-- {
		name := lower[i].Name
		bestSHA := ""
		bestIdx := -1
		for _, cand := range []string{r.origByLayer[name], r.judgedByLayer[name]} {
			if cand == "" || cand == forkSHA {
				continue
			}
			if idx, ok := indexBySHA[cand]; ok && idx > bestIdx {
				bestIdx = idx
				bestSHA = cand
			}
		}
		if bestSHA != "" {
			return bestSHA
		}
	}
	// Fallback when origByLayer holds already-rebased lower tips: walk the first-parent spine from forkSHA forward.
	rev := make([]commitMeta, 0, len(metas))
	seen := make(map[string]bool, len(metas))
	cur := metas[len(metas)-1].sha
	for cur != "" {
		if seen[cur] {
			break
		}
		m, ok := bySHA[cur]
		if !ok {
			break
		}
		seen[cur] = true
		rev = append(rev, m)
		cur = m.parent
	}
	spine := make([]commitMeta, len(rev))
	for i := range rev {
		spine[i] = rev[len(rev)-1-i]
	}
	curBase := forkSHA
	pos := 0
	for _, l := range lower {
		title := l.Issue
		if issue, err := r.tracker.Find(l.Issue); err == nil && issue != nil {
			title = guardutil.IssueTitle(r.e.RepoRoot, *issue)
		}
		want := guardutil.FinishSubject(l.Issue, title)
		if pos >= len(spine) || spine[pos].subject != want {
			continue
		}
		layerBase := curBase
		curBase = spine[pos].sha
		pos++
		for pos < len(spine) {
			if _, ok := guardutil.LayerFinishSHA(r.ctx, r.e.RepoRoot, r.e.Environ, r.tracker, l, layerBase, spine[pos].sha); !ok {
				break
			}
			curBase = spine[pos].sha
			pos++
		}
	}
	if curBase != forkSHA {
		return curBase
	}
	return ""
}

func (r *runner) finishParentOf(layer guardutil.Layer, tip string, rows []deliveryutil.CommitRow) string {
	title := layer.Issue
	if issue, err := r.tracker.Find(layer.Issue); err == nil && issue != nil {
		title = guardutil.IssueTitle(r.e.RepoRoot, *issue)
	}
	want := guardutil.FinishSubject(layer.Issue, title)
	for _, row := range rows {
		if row.Subject != want || row.Parent == "" {
			continue
		}
		if _, ok := guardutil.LayerFinishSHA(r.ctx, r.e.RepoRoot, r.e.Environ, r.tracker, layer, row.Parent, tip); ok {
			return row.Parent
		}
	}
	return ""
}

func (r *runner) stopOnConflict(raftID, layer string, own int, state *State, note string) error {
	files := r.unmergedFiles()
	state.Conflict = layer
	state.Red = ""
	state.RedSHA = ""
	state.Own = own
	state.Files = files
	if err := r.writeState(state); err != nil {
		return err
	}
	fmt.Fprintln(r.e.Stderr, ConflictMessage(raftID, layer, files, Published(state)))
	if note != "" {
		fmt.Fprintln(r.e.Stderr, note)
	}
	return exitCodeErr{code: ConflictExit}
}

type gitExecResult struct {
	ok     bool
	stdout string
	stderr string
}

func (r *runner) commitsOf(rng, raftID string, skipProvenance bool) ([]LayerCommit, error) {
	out, err := r.git("rev-list", "--reverse", rng)
	if err != nil {
		return nil, err
	}
	shas := Lines(out)
	commits := make([]LayerCommit, 0, len(shas))
	for _, sha := range shas {
		subj, err := r.git("log", "-1", "--format=%s", sha)
		if err != nil {
			return nil, err
		}
		patchOut, pErr, pCode, pExecErr := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "diff-tree", "-p", "-U0", "--binary", "--full-index", "--no-renames", "--no-commit-id", "-r", sha)
		if pExecErr != nil || pCode != 0 {
			return nil, deliveryutil.GitFailure([]string{"diff-tree", "-p", "-U0", "--binary", "--full-index", "--no-renames", "--no-commit-id", "-r", sha}, pCode, patchOut, pErr, pExecErr)
		}
		commits = append(commits, LayerCommit{
			Subject: subj,
			Change:  ChangeKey(patchOut, raftID, skipProvenance),
		})
	}
	return commits, nil
}

func (r *runner) settleRebase(went gitExecResult, maxStops int) (gitExecResult, string, bool) {
	stoppedWhy := ""
	settledProvenance := false
	limit := maxStops
	if limit < 1 {
		limit = 1
	}
	contEnv := deliveryutil.WithEnvOverride(r.e.Environ, "GIT_EDITOR", "true")
	for i := 0; i < limit+1; i++ {
		if went.ok || !r.rebaseOn() {
			break
		}
		settled, reason := deliveryutil.TakeDerivedSpend(r.ctx, r.e, stateutil.IsRecordPath)
		if !settled && reason != "" {
			stoppedWhy = reason
			break
		}
		if !settled {
			settled, reason = deliveryutil.SettleRebaseStop(r.ctx, r.e)
			if !settled {
				stoppedWhy = reason
				break
			}
			settledProvenance = true
		}
		stdout, stderr, code, err := cli.GitRun(r.ctx, r.e.RepoRoot, contEnv, "-c", "core.editor=true", "-c", "rerere.enabled=false", "rebase", "--continue")
		went = gitExecResult{ok: err == nil && code == 0, stdout: stdout, stderr: stderr}
	}
	if !went.ok && r.rebaseOn() && stoppedWhy == "" {
		stoppedWhy = "restack exceeded the maximum number of rebase stops while settling provenance records"
	}
	return went, stoppedWhy, settledProvenance
}

func (r *runner) retarget(layer guardutil.Layer, wasOn bool, basePr string) {
	if !(r.layerIndex(layer.Name) == 0 && wasOn && basePr == "main") {
		return
	}
	out, _, code, err := deliveryutil.CaptureCommand(r.ctx, r.e.RepoRoot, r.e.Environ,
		"gh", "pr", "list", "--head", layer.Name, "--state", "open", "--json", "number", "-q", ".[0].number")
	number := ""
	if err == nil && code == 0 {
		number = strings.TrimSpace(out)
	}
	if number != "" && number != "null" {
		if _, _, eCode, eErr := deliveryutil.CaptureCommand(r.ctx, r.e.RepoRoot, r.e.Environ, "gh", "pr", "edit", number, "--base", "main"); eErr != nil || eCode != 0 {
			fmt.Fprintf(r.e.Stderr, "warning: could not retarget the pull request for %s to main: gh pr edit %s --base main\n", layer.Name, number)
		}
	}
}

func (r *runner) pushLayer(layer guardutil.Layer, lease, raftID string, published []string) string {
	if !guardutil.Owns(layer.Name, raftID) {
		return fmt.Sprintf("%s is not a layer of %s", layer.Name, raftID)
	}
	_, stderr, code, err := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ,
		"push", "--quiet", fmt.Sprintf("--force-with-lease=refs/heads/%s:%s", layer.Name, lease), "origin", layer.Name)
	if err != nil || code != 0 {
		why := PushReason(stderr)
		return RefusedPushMessage(raftID, layer.Name, published, why)
	}
	return ""
}

func (r *runner) remoteTip(layer string) string {
	out, _, code, err := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "ls-remote", "origin", "refs/heads/"+layer)
	if err != nil || code != 0 {
		return ""
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func (r *runner) reconcile(state *State) error {
	changed := false
	for name, sha := range state.Pushing {
		if r.remoteTip(name) == sha {
			deliveryutil.NotePushed(r.ctx, r.e, name, sha)
			state.Pushed[name] = sha
			_, _, _, _ = cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "update-ref", "refs/remotes/origin/"+name, sha)
		}
		delete(state.Pushing, name)
		changed = true
	}
	if changed {
		return r.writeState(state)
	}
	return nil
}

func (r *runner) walk(raft store.Item, state *State, continued bool) error {
	err := r.walkBody(raft, state, continued)
	if err != nil {
		var codeErr exitCodeErr
		if errors.As(err, &codeErr) {
			return err
		}
		_ = r.switchBack(state) // legacy: pcall(switchBack, state), the first error stands
		return err
	}
	return nil
}

func (r *runner) walkBody(raft store.Item, state *State, continued bool) error {
	layers := r.orderLayers(raft, guardutil.LayersOf(r.ctx, r.e.RepoRoot, r.e.Environ, raft.ID))
	if len(layers) == 0 {
		return stateutil.CLIFailf("%s has no layers", raft.ID)
	}
	r.layers = layers
	r.origByLayer = make(map[string]string, len(state.Orig))
	for _, o := range state.Orig {
		if o.SHA != "" {
			r.origByLayer[o.Name] = o.SHA
		}
	}
	r.judgedByLayer = make(map[string]string, len(state.Judged))
	for name, sha := range state.Judged {
		if sha != "" {
			r.judgedByLayer[name] = sha
		}
	}
	if _, err := deliveryutil.BuildBase(r.ctx, r.e, r.tracker, raft); err != nil {
		return err
	}
	baseTip, basePr, err := guardutil.RaftBase(r.ctx, r.e.RepoRoot, r.e.Environ, r.tracker, raft.ID)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	readyRec := guardutil.ReadyRecordOf(r.ctx, r.e.RepoRoot, r.e.Environ, raft.ID)
	wasOn := len(readyRec.Ons) > 0 || readyRec.On != ""
	hasRemote := cli.HasOrigin(r.ctx, r.e.RepoRoot, r.e.Environ)
	state.Red = ""
	state.RedSHA = ""
	below := baseTip
	rebased := continued
	pushedAny := false

	left := func(name, sha string) error {
		if state.Left[name] != sha {
			state.Left[name] = sha
			return r.writeState(state)
		}
		return nil
	}
	noteLeft := func(layer guardutil.Layer) error {
		if now, ok := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/heads/"+layer.Name); ok && now != "" {
			return left(layer.Name, now)
		}
		return nil
	}

	prevLanded := false
	for idx, layer := range layers {
		if guardutil.Landed(r.ctx, r.e.RepoRoot, r.e.Environ, r.tracker, layer.Issue) {
			prevLanded = true
			below = baseTip
			continue
		}
		onto := below
		if idx == 0 || prevLanded {
			onto = baseTip
		}
		prevLanded = false
		localSHA, hasLocal := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/heads/"+layer.Name)
		originSHA, hasOrigin := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/remotes/origin/"+layer.Name)
		facts := Facts{
			HasRemote:   hasRemote,
			HasLocal:    hasLocal,
			HasOrigin:   hasOrigin,
			LocalExtra:  hasLocal && hasOrigin && !r.isAncestor(localSHA, originSHA),
			OriginExtra: hasLocal && hasOrigin && !r.isAncestor(originSHA, localSHA),
		}
		from := Source(facts)
		tip := originSHA
		if from == "local" {
			tip = localSHA
		}
		if tip == "" {
			return stateutil.CLIFailf("%s has no tip", layer.Name)
		}
		facts.OntoInTip = r.isAncestor(onto, tip)
		if from == "local" && facts.OriginExtra {
			facts.Foreign = !Trusted(originSHA, deliveryutil.PushedTip(r.ctx, r.e, layer.Name))
		}
		plan := Decide(facts)
		if plan.Action == "foreign" {
			return stateutil.CLIFailf("restack stopped at %s: origin's branch (%s) holds a commit that your local branch (%s) was never based on, so it is someone else's work. Nothing was changed for this layer or any after it. To go on: git fetch, rebuild your commits on origin's tip (%s) (rebase %s onto origin/%s), then run zn restack %s again; or ask whoever pushed it.", layer.Name, originSHA, localSHA, originSHA, layer.Name, layer.Name, raft.ID)
		}
		before := tip
		if state.Conflict == layer.Name && plan.Action != "rebase" && state.Own > 0 {
			if Emptied(state.Own, r.count(onto+".."+before)) {
				return stateutil.CLIFailf("restack stopped at %s: the resolution emptied a commit of %s: its change is already below; stop and ask the owner. Do not git rebase --skip and do not commit it empty. zn restack %s --abort puts every branch back.", layer.Name, layer.Issue, raft.ID)
			}
		}
		if plan.Action == "skip" {
			if err := noteLeft(layer); err != nil {
				return err
			}
			below = before
			continue
		}
		if err := deliveryutil.CheckoutLayer(r.ctx, r.e, layer); err != nil {
			return err
		}
		ownBefore := 0
		if plan.Action == "rebase" {
			headOut, err := r.git("rev-parse", "HEAD")
			if err != nil {
				return err
			}
			if headOut != before {
				if gout, rErr, rCode, rerr := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "reset", "--hard", before); rerr != nil || rCode != 0 {
					return deliveryutil.GitFailure([]string{"reset", "--hard", before}, rCode, gout, rErr, rerr)
				}
			}
			if err := left(layer.Name, before); err != nil {
				return err
			}
			upstream := ""
			if layer.Position == 1 && r.oldBaseOverride != "" && r.isAncestor(r.oldBaseOverride, before) {
				upstream = r.oldBaseOverride
			} else {
				var uerr error
				upstream, uerr = r.upstreamOf(layer, raft.ID, before, onto)
				if uerr != nil {
					return uerr
				}
			}
			if upstream == "" {
				return stateutil.CLIFailf("restack stopped at %s: no common base", layer.Name)
			}
			held, err := r.commitsOf(upstream+".."+before, raft.ID, false)
			if err != nil {
				return err
			}
			ownBefore = len(held)
			if gout, dErr, dCode, derr := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "switch", "--quiet", "--detach", before); derr != nil || dCode != 0 {
				return deliveryutil.GitFailure([]string{"switch", "--quiet", "--detach", before}, dCode, gout, dErr, derr)
			}
			rbOut, rbErr, rbCode, rbExecErr := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "-c", "rerere.enabled=false", "rebase", "--quiet", "--reapply-cherry-picks", "--empty=keep", "--onto", onto, upstream)
			rebasing, stoppedWhy, settledProvenance := r.settleRebase(gitExecResult{ok: rbExecErr == nil && rbCode == 0, stdout: rbOut, stderr: rbErr}, ownBefore)
			if !rebasing.ok {
				if r.rebaseOn() {
					return r.stopOnConflict(raft.ID, layer.Name, ownBefore, state, stoppedWhy)
				}
				return stateutil.CLIFailf("restack stopped at %s: the rebase failed\n%s", layer.Name, rebasing.stderr)
			}
			if settledProvenance {
				held, err = r.commitsOf(upstream+".."+before, raft.ID, true)
				if err != nil {
					return err
				}
			}
			rebuiltCommits, err := r.commitsOf(onto+"..HEAD", raft.ID, settledProvenance)
			if err != nil {
				return err
			}
			if diff := KeepsCommits(held, rebuiltCommits); diff != "" {
				_ = r.switchBack(state)
				if len(state.Pushed) == 0 {
					if sf, serr := r.stateFile(); serr == nil && guardutil.IsFile(sf) {
						_ = os.Remove(sf)
					}
				}
				return stateutil.CLIFailf("restack stopped at %s: %s; nothing was changed for this layer. Rewrite or drop that commit by hand (git rebase --onto %s %s %s), push it with --force-with-lease, and run ./zn restack %s again.", layer.Name, diff, onto, upstream, layer.Name, raft.ID)
			}
			rebuilt, err := r.git("rev-parse", "HEAD")
			if err != nil {
				return err
			}
			if gout, sErr, sCode, serr := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "switch", "--quiet", "-C", layer.Name, rebuilt); serr != nil || sCode != 0 {
				return deliveryutil.GitFailure([]string{"switch", "--quiet", "-C", layer.Name, rebuilt}, sCode, gout, sErr, serr)
			}
			rebased = true
			if err := left(layer.Name, rebuilt); err != nil {
				return err
			}
		}

		issue, _ := r.tracker.Find(layer.Issue)
		checkOK := false
		if issue != nil {
			var cerr error
			checkOK, cerr = deliveryutil.RunCheck(r.ctx, r.e, *issue, nil)
			if cerr != nil {
				return cerr
			}
		}
		if !checkOK {
			headNow, err := r.git("rev-parse", "HEAD")
			if err != nil {
				return err
			}
			state.Red = layer.Name
			state.RedSHA = headNow
			if err := r.writeState(state); err != nil {
				return err
			}
			return &RedCheckError{Message: RedMessage(raft.ID, layer.Name, layer.Issue, Published(state))}
		}
		now, err := r.git("rev-parse", "HEAD")
		if err != nil {
			return err
		}
		if err := noteLeft(layer); err != nil {
			return err
		}
		if hasRemote && (!hasOrigin || now != originSHA) {
			lease := state.Pushed[layer.Name]
			if lease == "" {
				lease = state.Judged[layer.Name]
			}
			if r.deferPush {
				r.pendingPushes = append(r.pendingPushes, pendingPush{layer: layer, lease: lease, sha: now})
				r.pendingWasOn = wasOn
				r.pendingBasePr = basePr
			} else {
				state.Pushing[layer.Name] = now
				if err := r.writeState(state); err != nil {
					return err
				}
				if err := r.killAt("before-push"); err != nil {
					return err
				}
				if problem := r.pushLayer(layer, lease, raft.ID, Published(state)); problem != "" {
					delete(state.Pushing, layer.Name)
					if err := r.writeState(state); err != nil {
						return err
					}
					return stateutil.CLIFail(problem)
				}
				if err := r.killAt("after-push"); err != nil {
					return err
				}
				deliveryutil.NotePushed(r.ctx, r.e, layer.Name, now)
				if err := r.killAt("after-note"); err != nil {
					return err
				}
				state.Pushed[layer.Name] = now
				delete(state.Pushing, layer.Name)
				if err := r.writeState(state); err != nil {
					return err
				}
				pushedAny = true
				r.retarget(layer, wasOn, basePr)
			}
		}
		below = now
	}

	if r.deferPush {
		raftOK, cerr := deliveryutil.RunCheck(r.ctx, r.e, raft, nil)
		if cerr != nil {
			return cerr
		}
		if !raftOK {
			msg := fmt.Sprintf("restack stopped at %s: raft check.sh failed on the restacked tip; nothing was pushed", raft.ID)
			if rerr := r.rollbackDeferred(state); rerr != nil {
				msg = fmt.Sprintf("%s (rollback error: %v)", msg, rerr)
			}
			return &RedCheckError{Message: msg}
		}
		if err := r.flushPendingPushes(raft.ID, state); err != nil {
			return err
		}
		pushedAny = pushedAny || len(r.pendingPushes) > 0
	}

	if sf, err := r.stateFile(); err == nil && guardutil.IsFile(sf) {
		_ = os.Remove(sf)
	}
	if err := r.switchBack(state); err != nil {
		return err
	}
	if rebased || pushedAny {
		deliveryutil.RefreshPRBodies(r.ctx, r.e, r.tracker, raft)
		fields := map[string]any{"raft": raft.ID}
		if p, ok := r.tracker.Registry.ProjectOf(raft.Root); ok && p.Name != "" {
			fields["project"] = p.Name
		}
		deliveryutil.DefaultEmitter().Emit(r.ctx, r.e, "restacked", fields)
		fmt.Fprintf(r.e.Stdout, "restacked %s\n", raft.ID)
	} else {
		fmt.Fprintf(r.e.Stdout, "%s is already stacked\n", raft.ID)
	}
	return nil
}

func (r *runner) start(raft store.Item) error {
	if r.rebaseOn() {
		if st := r.readState(); st != nil && st.Raft == raft.ID {
			return stateutil.CLIFail(InProgressMessage(st.Raft, r.stoppedAt(st)))
		}
		return stateutil.CLIFailf("a git rebase is in progress in this worktree and it is not a restack's: finish it (git rebase --continue) or git rebase --abort, then run zn restack %s again", raft.ID)
	}
	if d, err := r.dirty(); err != nil {
		return err
	} else if d {
		return stateutil.CLIFail("working tree is not clean")
	}
	hasOrigin := cli.HasOrigin(r.ctx, r.e.RepoRoot, r.e.Environ)
	if hasOrigin {
		if gout, fErr, fCode, ferr := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "fetch", "--quiet", "origin"); ferr != nil || fCode != 0 {
			return deliveryutil.GitFailure([]string{"fetch", "--quiet", "origin"}, fCode, gout, fErr, ferr)
		}
	}
	if sf, err := r.stateFile(); err == nil && guardutil.IsFile(sf) {
		if old := r.readState(); old != nil && hasOrigin {
			if err := r.reconcile(old); err != nil {
				return err
			}
		}
	}
	if why := deliveryutil.OldShapeRefusal(r.ctx, r.e, raft); why != "" {
		return stateutil.CLIFail(why)
	}
	orig := make([]OrigBranch, 0)
	judged := make(map[string]string)
	left := make(map[string]string)
	for _, layer := range guardutil.LayersOf(r.ctx, r.e.RepoRoot, r.e.Environ, raft.ID) {
		now, _ := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/heads/"+layer.Name)
		orig = append(orig, OrigBranch{Name: layer.Name, SHA: now})
		j, _ := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/remotes/origin/"+layer.Name)
		judged[layer.Name] = j
		if now != "" {
			left[layer.Name] = now
		}
	}
	backOut, err := r.git("branch", "--show-current")
	if err != nil {
		return err
	}
	startOut, err := r.git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	state := &State{
		Raft:    raft.ID,
		Back:    backOut,
		Start:   startOut,
		Orig:    orig,
		Judged:  judged,
		Left:    left,
		Pushed:  make(map[string]string),
		Pushing: make(map[string]string),
		Files:   make([]string, 0),
	}
	if err := r.writeState(state); err != nil {
		return stateutil.EngineErr(err)
	}
	return r.walk(raft, state, false)
}

func (r *runner) described(sha string) string {
	out, _, code, err := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "log", "-1", "--date=iso", "--format=%H %s (%cd)", sha)
	if err != nil || code != 0 {
		return sha
	}
	return strings.TrimSpace(out)
}

func (r *runner) straysOf(state *State) ([]Stray, error) {
	out := make([]Stray, 0)
	here, err := r.git("branch", "--show-current")
	if err != nil {
		return nil, err
	}
	for _, o := range state.Orig {
		now, _ := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/heads/"+o.Name)
		left := state.Left[o.Name]
		if Strayed(now, o.SHA, left) {
			logOut, _, logCode, logErr := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "log", "--oneline", left+".."+now)
			logText := ""
			if logErr == nil && logCode == 0 {
				logText = strings.TrimSpace(logOut)
			}
			out = append(out, Stray{
				Layer:   o.Name,
				LeftSHA: left,
				Left:    r.described(left),
				Now:     r.described(now),
				Log:     logText,
				Here:    o.Name == here,
			})
		}
	}
	return out, nil
}

func (r *runner) continueRun(raft store.Item) error {
	st := r.readState()
	if st == nil || st.Raft != raft.ID {
		return stateutil.CLIFailf("no restack of %s is in progress: nothing to continue (zn restack %s starts one)", raft.ID, raft.ID)
	}
	if cli.HasOrigin(r.ctx, r.e.RepoRoot, r.e.Environ) {
		if err := r.reconcile(st); err != nil {
			return err
		}
	}
	strays, err := r.straysOf(st)
	if err != nil {
		return err
	}
	if len(strays) > 0 {
		return stateutil.CLIFail(StrayedMessage(raft.ID, strays))
	}
	if r.rebaseOn() {
		unmerged := r.unmergedFiles()
		marked := make([]string, 0)
		st.Conflict = r.stoppedAt(st)
		files := st.Files
		if len(files) == 0 {
			files = unmerged
		}
		if len(files) > 0 {
			chkArgs := append([]string{"diff", "--check", "HEAD", "--"}, files...)
			chkOut, chkErr, _, _ := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, chkArgs...)
			marked = Markers(chkOut + "\n" + chkErr)
		}
		if len(unmerged) > 0 || len(marked) > 0 {
			return stateutil.CLIFail(UnresolvedMessage(raft.ID, unmerged, marked))
		}
		onto := ""
		if gd, gerr := r.gitDir(); gerr == nil {
			if raw, rerr := os.ReadFile(filepath.Join(gd, "rebase-merge", "onto")); rerr == nil {
				onto = strings.TrimSpace(string(raw))
			}
		}
		before, _ := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/heads/"+st.Conflict)
		layer, hasLayer := guardutil.ParseLayer(st.Conflict)
		upstream := ""
		if onto != "" && before != "" && hasLayer {
			r.layers = r.orderLayers(raft, guardutil.LayersOf(r.ctx, r.e.RepoRoot, r.e.Environ, raft.ID))
			r.origByLayer = make(map[string]string, len(st.Orig))
			for _, o := range st.Orig {
				if o.SHA != "" {
					r.origByLayer[o.Name] = o.SHA
				}
			}
			r.judgedByLayer = make(map[string]string, len(st.Judged))
			for name, sha := range st.Judged {
				if sha != "" {
					r.judgedByLayer[name] = sha
				}
			}
			upstream, _ = r.upstreamOf(layer, raft.ID, before, onto)
		}
		contEnv := deliveryutil.WithEnvOverride(r.e.Environ, "GIT_EDITOR", "true")
		stdout, stderr, code, err := cli.GitRun(r.ctx, r.e.RepoRoot, contEnv, "-c", "core.editor=true", "-c", "rerere.enabled=false", "rebase", "--continue")
		went, stoppedWhy, settledProvenance := r.settleRebase(gitExecResult{ok: err == nil && code == 0, stdout: stdout, stderr: stderr}, st.Own)
		if !went.ok {
			if r.rebaseOn() {
				return r.stopOnConflict(raft.ID, st.Conflict, st.Own, st, stoppedWhy)
			}
			return stateutil.CLIFailf("restack of %s could not continue the rebase:\n%s%s", raft.ID, went.stderr, went.stdout)
		}
		curBranch, _ := r.git("branch", "--show-current")
		if curBranch == "" {
			if onto != "" {
				afterCommits, err := r.commitsOf(onto+"..HEAD", raft.ID, settledProvenance)
				if err != nil {
					return err
				}
				emptied := Emptied(st.Own, len(afterCommits))
				if !emptied && before != "" && upstream != "" {
					heldBefore, err := r.commitsOf(upstream+".."+before, raft.ID, settledProvenance)
					if err != nil {
						return err
					}
					if len(afterCommits) == len(heldBefore) {
						for i := range heldBefore {
							if heldBefore[i].Change != "" && afterCommits[i].Change == "" {
								emptied = true
								break
							}
						}
					}
				}
				if emptied {
					_ = r.switchBack(st)
					issueName := layer.Issue
					if issueName == "" {
						issueName = st.Conflict
					}
					return stateutil.CLIFailf("restack stopped at %s: the resolution emptied a commit of %s: its change is already below; stop and ask the owner. Do not git rebase --skip and do not commit it empty. zn restack %s --abort puts every branch back.", st.Conflict, issueName, raft.ID)
				}
			}
			resolvedTip, err := r.git("rev-parse", "HEAD")
			if err != nil {
				return err
			}
			if gout, sErr, sCode, serr := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "switch", "--quiet", "-C", st.Conflict, resolvedTip); serr != nil || sCode != 0 {
				return deliveryutil.GitFailure([]string{"switch", "--quiet", "-C", st.Conflict, resolvedTip}, sCode, gout, sErr, serr)
			}
			st.Left[st.Conflict] = resolvedTip
			if err := r.writeState(st); err != nil {
				return err
			}
		} else if resolvedTip, ok := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/heads/"+st.Conflict); ok && resolvedTip != "" {
			st.Left[st.Conflict] = resolvedTip
			if err := r.writeState(st); err != nil {
				return err
			}
		}
	} else if d, err := r.dirty(); err != nil {
		return err
	} else if d {
		return stateutil.CLIFailf("restack of %s cannot continue: the worktree has uncommitted changes and no rebase is in progress. Commit or discard them first.", raft.ID)
	}
	return r.walk(raft, st, true)
}

func (r *runner) abortRun(raft store.Item) error {
	st := r.readState()
	if st == nil || st.Raft != raft.ID {
		return stateutil.CLIFailf("no restack of %s is in progress: nothing to abort", raft.ID)
	}
	if cli.HasOrigin(r.ctx, r.e.RepoRoot, r.e.Environ) {
		if err := r.reconcile(st); err != nil {
			return err
		}
	}
	rebasing := r.rebaseOn()
	if !rebasing {
		d, err := r.dirty()
		if err != nil {
			return err
		}
		if d {
			return stateutil.CLIFailf("restack of %s cannot be aborted: the worktree has uncommitted changes and no rebase is in progress. Commit or discard them first.", raft.ID)
		}
	}
	moved := make([]string, 0)
	for _, o := range st.Orig {
		cur, _ := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/heads/"+o.Name)
		if AbortRefuses(cur, o.SHA, st.Left[o.Name], st.Pushed[o.Name]) {
			moved = append(moved, o.Name)
		}
	}
	if len(moved) > 0 {
		return stateutil.CLIFailf("restack of %s cannot be aborted: %s moved since the restack left it. Nothing was changed. Put the branch back (or decide it is yours) and run zn restack %s --abort again.", raft.ID, strings.Join(moved, ", "), raft.ID)
	}
	// Every step below raises like legacy sh.git: the first that fails stops the abort with the marker kept, so
	// --abort can run again; the marker goes only once every branch is back.
	if rebasing {
		if _, err := r.git("rebase", "--abort"); err != nil {
			return err
		}
	}
	if _, err := r.git("reset", "--hard", "--quiet"); err != nil {
		return err
	}
	if st.Back == "" {
		target := st.Start
		if target == "" {
			target = "HEAD"
		}
		if _, err := r.git("switch", "--quiet", "--detach", target); err != nil {
			return err
		}
	} else if _, err := r.git("switch", "--quiet", st.Back); err != nil {
		return err
	}
	current, err := r.git("branch", "--show-current")
	if err != nil {
		return err
	}
	moves := make([]Move, 0)
	for _, o := range st.Orig {
		now, _ := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/heads/"+o.Name)
		target := RestoreTo(st, o.Name, o.SHA)
		if now == target || (target == "" && o.Name == current) {
			continue
		}
		var stepErr error
		if target == "" {
			_, stepErr = r.git("update-ref", "-d", "refs/heads/"+o.Name)
		} else if o.Name == current {
			_, stepErr = r.git("reset", "--hard", "--quiet", target)
		} else {
			_, stepErr = r.git("update-ref", "refs/heads/"+o.Name, target)
		}
		if stepErr != nil {
			return stepErr
		}
		moves = append(moves, Move{Name: o.Name, From: now, To: target})
	}
	sf, err := r.stateFile()
	if err != nil {
		return err
	}
	if err := os.Remove(sf); err != nil && !os.IsNotExist(err) {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintln(r.e.Stdout, AbortMessage(raft.ID, Published(st), moves))
	return nil
}

func (r *runner) flushPendingPushes(raftID string, state *State) error {
	for _, p := range r.pendingPushes {
		state.Pushing[p.layer.Name] = p.sha
		if err := r.writeState(state); err != nil {
			return err
		}
		if problem := r.pushLayer(p.layer, p.lease, raftID, Published(state)); problem != "" {
			delete(state.Pushing, p.layer.Name)
			_ = r.writeState(state)
			return stateutil.CLIFail(problem)
		}
		deliveryutil.NotePushed(r.ctx, r.e, p.layer.Name, p.sha)
		state.Pushed[p.layer.Name] = p.sha
		delete(state.Pushing, p.layer.Name)
		if err := r.writeState(state); err != nil {
			return err
		}
		r.retarget(p.layer, r.pendingWasOn, r.pendingBasePr)
	}
	return nil
}

func (r *runner) rollbackDeferred(st *State) error {
	if _, err := r.git("reset", "--hard", "--quiet"); err != nil {
		return err
	}
	if st.Back == "" {
		target := st.Start
		if target == "" {
			target = "HEAD"
		}
		if _, err := r.git("switch", "--quiet", "--detach", target); err != nil {
			return err
		}
	} else if _, err := r.git("switch", "--quiet", st.Back); err != nil {
		return err
	}
	current, err := r.git("branch", "--show-current")
	if err != nil {
		return err
	}
	for _, o := range st.Orig {
		now, _ := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "refs/heads/"+o.Name)
		target := RestoreTo(st, o.Name, o.SHA)
		if now == target || (target == "" && o.Name == current) {
			continue
		}
		var stepErr error
		if target == "" {
			_, stepErr = r.git("update-ref", "-d", "refs/heads/"+o.Name)
		} else if o.Name == current {
			_, stepErr = r.git("reset", "--hard", "--quiet", target)
		} else {
			_, stepErr = r.git("update-ref", "refs/heads/"+o.Name, target)
		}
		if stepErr != nil {
			return stepErr
		}
	}
	sf, err := r.stateFile()
	if err != nil {
		return err
	}
	if err := os.Remove(sf); err != nil && !os.IsNotExist(err) {
		return stateutil.EngineErr(err)
	}
	return nil
}

func (r *runner) persistCascadeHolds(update func(cur map[string]statebus.StackHoldRecord) map[string]statebus.StackHoldRecord, msg string) error {
	bus := stateutil.NewBus(r.e)
	_, err := bus.MutateStackHoldsCAS(r.ctx, true, func(cur map[string]statebus.StackHoldRecord) (map[string]statebus.StackHoldRecord, string, error) {
		return update(cur), msg, nil
	})
	return err
}

func (r *runner) runCascade(raft store.Item) error {
	if cli.HasOrigin(r.ctx, r.e.RepoRoot, r.e.Environ) {
		if gout, fErr, fCode, ferr := cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "fetch", "--quiet", "origin"); ferr != nil || fCode != 0 {
			return deliveryutil.GitFailure([]string{"fetch", "--quiet", "origin"}, fCode, gout, fErr, ferr)
		}
	}
	nodes, err := stateutil.ReadStackGraph(r.ctx, r.e, r.tracker, false)
	if err != nil {
		return stateutil.CLIFailf("cascade: %s", err.Error())
	}
	for _, n := range nodes {
		if n.ID == raft.ID {
			if n.HasOpenRework {
				return stateutil.CLIFailf("cascade: %s still has open rework; finish rework before running --cascade", raft.ID)
			}
			if !n.AllFinished {
				return stateutil.CLIFailf("cascade: %s is not finished yet; finish all layers before running --cascade", raft.ID)
			}
			break
		}
	}
	if err := r.start(raft); err != nil {
		return err
	}
	steps := optstack.PlanCascade(nodes, raft.ID)
	if len(steps) == 0 {
		fmt.Fprintf(r.e.Stdout, "cascade: no rafts stacked on %s\n", raft.ID)
		return nil
	}
	mainRoot, err := cli.MainRoot(r.ctx, r.e.RepoRoot, r.e.Environ)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	actor := stateutil.StackActor(r.ctx, r.e)
	skipped := map[string]bool{}
	exitCode := 0

	holdFailed := func(failingRaft, cause, detail, baseSHA string, code int) {
		for _, rid := range optstack.TransitiveDependents(nodes, failingRaft) {
			skipped[rid] = true
		}
		skipped[failingRaft] = true
		if perr := r.persistCascadeHolds(func(cur map[string]statebus.StackHoldRecord) map[string]statebus.StackHoldRecord {
			return optstack.HoldSubtree(cur, failingRaft, raft.ID, cause, detail, baseSHA, now, actor, nodes)
		}, fmt.Sprintf("statebus: cascade hold %s (%s)", failingRaft, cause)); perr != nil {
			fmt.Fprintf(r.e.Stderr, "cascade: FAILED to persist stack hold for %s: %v\n", failingRaft, perr)
		}
		fmt.Fprintf(r.e.Stderr, "cascade: held %s (%s: %s)\n", failingRaft, cause, detail)
		if code == 0 {
			code = 1
		}
		if code == ConflictExit || exitCode == 0 {
			exitCode = code
		}
	}

	for _, step := range steps {
		if skipped[step.Raft] {
			continue
		}
		layers := guardutil.LayersOf(r.ctx, r.e.RepoRoot, r.e.Environ, step.Raft)
		_, hasLocalBase := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, step.Raft+"/base")
		_, hasOriginBase := guardutil.SHAOf(r.ctx, r.e.RepoRoot, r.e.Environ, "origin/"+step.Raft+"/base")
		if len(layers) == 0 && !hasLocalBase && !hasOriginBase {
			if perr := r.persistCascadeHolds(func(cur map[string]statebus.StackHoldRecord) map[string]statebus.StackHoldRecord {
				return optstack.ClearOnCascadePass(cur, step.Raft, nodes)
			}, fmt.Sprintf("statebus: cascade clear unstarted %s", step.Raft)); perr != nil {
				fmt.Fprintf(r.e.Stderr, "cascade: FAILED to clear stack hold for %s: %v\n", step.Raft, perr)
				if exitCode == 0 {
					exitCode = 1
				}
				continue
			}
			fmt.Fprintf(r.e.Stdout, "cascade: %s has no layers yet; hold cleared\n", step.Raft)
			continue
		}

		wtPath := filepath.Join(mainRoot, ".worktree", step.Raft)
		if !guardutil.IsDir(wtPath) {
			holdFailed(step.Raft, statebus.HoldCauseNeedsRestack, fmt.Sprintf("worktree %s is missing", wtPath), "", 1)
			continue
		}
		stepEnv := r.e
		stepEnv.RepoRoot = wtPath
		stepEnv.RelCwd = ""
		stepEnv.Environ = stateutil.WithEnvOverride(stepEnv.Environ, "ZN_TOP", wtPath)
		stepEnv.Environ = stateutil.WithEnvOverride(stepEnv.Environ, "ZN_CWD", "")

		stOut, stErr, stCode, stExecErr := cli.GitRun(r.ctx, wtPath, stepEnv.Environ, "status", "--porcelain")
		if stExecErr != nil || stCode != 0 || strings.TrimSpace(stOut) != "" {
			detail := fmt.Sprintf("worktree %s is not clean", wtPath)
			if stExecErr != nil || stCode != 0 {
				detail = fmt.Sprintf("cannot check worktree %s: %s", wtPath, strings.TrimSpace(stErr))
			}
			holdFailed(step.Raft, statebus.HoldCauseNeedsRestack, detail, "", 1)
			continue
		}
		stepTracker, terr := store.OpenTracker(wtPath)
		if terr != nil {
			holdFailed(step.Raft, statebus.HoldCauseNeedsRestack, fmt.Sprintf("cannot open tracker in %s: %v", wtPath, terr), "", 1)
			continue
		}
		stepRaft, ferr := stepTracker.Find(step.Raft)
		if ferr != nil || stepRaft == nil || stepRaft.Kind != store.KindRaft {
			holdFailed(step.Raft, statebus.HoldCauseNeedsRestack, fmt.Sprintf("raft %s not found in %s", step.Raft, wtPath), "", 1)
			continue
		}
		// Capture oldBase BEFORE BuildBase overwrites <step.Raft>/base.
		oldBase, _ := guardutil.SHAOf(r.ctx, wtPath, stepEnv.Environ, step.Raft+"/base")
		if oldBase == "" {
			oldBase, _ = guardutil.SHAOf(r.ctx, wtPath, stepEnv.Environ, "origin/"+step.Raft+"/base")
		}
		parentLayers := guardutil.LayersOf(r.ctx, wtPath, stepEnv.Environ, step.Parent)
		parentTip := ""
		if top, ok := guardutil.OrderedTopLayer(r.ctx, wtPath, stepEnv.Environ, stepTracker, step.Parent, parentLayers); ok {
			parentTip, _ = guardutil.LayerTip(r.ctx, wtPath, stepEnv.Environ, top)
		}

		stepRunner := &runner{
			ctx:             r.ctx,
			e:               stepEnv,
			tracker:         stepTracker,
			deferPush:       true,
			oldBaseOverride: oldBase,
		}
		serr := stepRunner.start(*stepRaft)
		if serr != nil {
			var codeErr exitCodeErr
			switch {
			case errors.As(serr, &codeErr) && codeErr.code == ConflictExit:
				holdFailed(step.Raft, statebus.HoldCauseConflict, fmt.Sprintf("merge conflict restacking %s onto %s", step.Raft, step.Parent), parentTip, ConflictExit)
			case errors.Is(serr, ErrRedCheck):
				holdFailed(step.Raft, statebus.HoldCauseCheckRed, serr.Error(), parentTip, 1)
			default:
				holdFailed(step.Raft, statebus.HoldCauseNeedsRestack, serr.Error(), parentTip, 1)
			}
			continue
		}

		if perr := r.persistCascadeHolds(func(cur map[string]statebus.StackHoldRecord) map[string]statebus.StackHoldRecord {
			return optstack.ClearOnCascadePass(cur, step.Raft, nodes)
		}, fmt.Sprintf("statebus: cascade pass %s", step.Raft)); perr != nil {
			fmt.Fprintf(r.e.Stderr, "cascade: FAILED to clear stack hold for %s: %v\n", step.Raft, perr)
			if exitCode == 0 {
				exitCode = 1
			}
			continue
		}
		tipShort := parentTip
		if len(tipShort) > 12 {
			tipShort = tipShort[:12]
		}
		fmt.Fprintf(r.e.Stdout, "cascade: %s restacked and checked on %s\n", step.Raft, tipShort)
	}
	if exitCode != 0 {
		return exitCodeErr{code: exitCode}
	}
	return nil
}
