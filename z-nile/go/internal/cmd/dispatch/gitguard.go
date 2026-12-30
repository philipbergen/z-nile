package dispatch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/dispatch"
	"znile/internal/gitx"
	"znile/internal/modelstep"
	"znile/internal/projects"
	"znile/internal/trackerstate"
)

const (
	gitLimit   = 2 * time.Minute // one git or gh call, a fetch over a slow line included
	fetchTries = 4
	runRefs    = "refs/zn-dispatch/"
)

var (
	runRefID = regexp.MustCompile(`^refs/zn-dispatch/run-([A-Za-z0-9-]+)/`)
	fullSHA  = regexp.MustCompile(`^[0-9a-f]+$`)
)

// originURLs are origin's URLs as they were when the run started. Every fetch and push names them, never origin as the shared configuration
// resolves it later.
type originURLs struct{ fetch, push string }

// guard is what this process pinned at its start, held in memory alone: a step can rewrite the repository's configuration, never this. Nothing
// is remembered between runs.
type guard struct {
	origin *originURLs
	config string // what resolves origin's URLs
	mark   string // the main the run has accepted
	fresh  string // the main fetched last
	models string // the main .models.toml is read at, the same for the whole run
	runID  string
	lock   *os.File
	// target is the item the step this run serves works on, "" for none: the tripwire's own-target rule (f0618)
	target string
	// brokerPushed are the commits brokerLand put on main: the only way a step's own target becomes ready
	brokerPushed map[string]bool
	// gateMerged are the merge commits of the pull requests this dispatcher merged at its gates
	gateMerged map[string]bool
	// subSpec tracks the active attempt's substituted spec for brokerLand guess injection (F1).
	subSpec     *guardutil.Spec
	subActivity string
	subStep     string
	subLanded   bool
}

// snapshot is the main checkout before a step.
type snapshot struct{ head, status, diff string }

// git runs git in dir and returns its output without the white space around it.
func (d *dispatcher) git(dir string, args ...string) (string, bool) {
	out, _, ok := d.gitRaw(dir, args...)
	return strings.TrimSpace(out), ok
}

func (d *dispatcher) gitRaw(dir string, args ...string) (stdout, stderr string, ok bool) {
	ctx, cancel := context.WithTimeout(d.ctx, gitLimit)
	defer cancel()
	stdout, stderr, code, err := cli.GitRun(ctx, dir, d.env.Environ, args...)
	return stdout, stderr, err == nil && code == 0
}

func (d *dispatcher) runLocks(dir string) string {
	common, _ := d.git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return filepath.Join(common, "zn-dispatch-runs")
}

// runRef is this process's own ref for name: a ref two runs share fails to lock, and a late fetch can set it back. The lock file says the
// run lives.
func (d *dispatcher) runRef(dir, name string) (string, error) {
	if d.guard.runID == "" {
		id := d.deps.NewID()
		locks := d.runLocks(dir)
		if err := os.MkdirAll(locks, 0o755); err != nil {
			return "", err
		}
		held, ok := modelstep.HoldLock(filepath.Join(locks, id+".lock"))
		if !ok {
			return "", fmt.Errorf("could not lock this run's refs (%s/%s.lock)", locks, id)
		}
		d.guard.runID, d.guard.lock = id, held
	}
	return runRefs + "run-" + d.guard.runID + "/" + name, nil
}

// fetchInto fetches from into this run's ref name and returns the fetched commit, "" when it still fails after its tries.
func (d *dispatcher) fetchInto(dir, url, from, name string) (sha, ref string, err error) {
	ref, err = d.runRef(dir, name)
	if err != nil {
		return "", "", err
	}
	for try := 1; ; try++ {
		if _, ok := d.git(dir, "fetch", "-q", url, "+"+from+":"+ref); ok {
			if sha, ok := d.git(dir, "rev-parse", ref); ok && fullSHA.MatchString(sha) {
				return sha, ref, nil
			}
		}
		if try == fetchTries || !d.pause(time.Duration(try)*200*time.Millisecond) {
			return "", ref, nil
		}
	}
}

// pause waits, and says whether the run goes on.
func (d *dispatcher) pause(wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-d.ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// sweepRefs deletes the refs of runs whose lock nobody holds, never this run's own.
func (d *dispatcher) sweepRefs(dir string) {
	locks := d.runLocks(dir)
	refs, _ := d.git(dir, "for-each-ref", "--format=%(refname)", runRefs)
	var lost, lockFiles []string
	for _, ref := range strings.Fields(refs) {
		m := runRefID.FindStringSubmatch(ref)
		if m == nil || m[1] == d.guard.runID || modelstep.LockHeld(filepath.Join(locks, m[1]+".lock")) {
			continue
		}
		lost, lockFiles = append(lost, ref), append(lockFiles, filepath.Join(locks, m[1]+".lock"))
	}
	d.deleteRefs(dir, lost)
	for _, f := range lockFiles {
		_ = os.Remove(f) // a lost run may have left none
	}
}

// deleteRefs deletes refs in one transaction, in Go when gitx can be sure of git's result, else in one `update-ref
// --stdin` (f0643), and one by one when that transaction fails (a ref another sweep already took), as each `update-ref
// -d` would.
func (d *dispatcher) deleteRefs(dir string, refs []string) {
	if len(refs) == 0 || gitx.DeleteRefs(dir, d.env.Environ, refs) {
		return
	}
	if len(refs) > 1 {
		var b strings.Builder
		for _, ref := range refs {
			b.WriteString("delete " + ref + "\n")
		}
		ctx, cancel := context.WithTimeout(d.ctx, gitLimit)
		_, _, err := gitx.RunEnv(ctx, dir, d.env.Environ, []byte(b.String()), "update-ref", "--stdin")
		cancel()
		if err == nil {
			return
		}
	}
	for _, ref := range refs {
		d.git(dir, "update-ref", "-d", ref)
	}
}

func (d *dispatcher) dropRefs(dir string) {
	if d.guard.runID == "" {
		return
	}
	refs, _ := d.git(dir, "for-each-ref", "--format=%(refname)", runRefs+"run-"+d.guard.runID+"/")
	d.deleteRefs(dir, strings.Fields(refs))
	_ = os.Remove(d.guard.lock.Name())
	modelstep.Release(d.guard.lock)
}

func (d *dispatcher) originConfig() string {
	out, _ := d.git(d.main, "config", "--get-regexp", `^(remote\.origin\.|url\.)`)
	return out
}

func (d *dispatcher) pinOrigin() originURLs {
	if d.guard.origin == nil {
		fetch, _ := d.git(d.main, "ls-remote", "--get-url", "origin")
		push, _ := d.git(d.main, "remote", "get-url", "--push", "origin")
		d.guard.origin, d.guard.config = &originURLs{fetch: fetch, push: push}, d.originConfig()
	}
	return *d.guard.origin
}

// freshMain fetches origin's main and returns its commit, "" when it could not.
func (d *dispatcher) freshMain() (string, error) {
	sha, _, err := d.fetchInto(d.main, d.pinOrigin().fetch, "refs/heads/main", "main")
	if sha != "" {
		d.guard.fresh = sha
	}
	return sha, err
}

func (d *dispatcher) registryAt(ref string) (projects.Registry, bool) {
	ctx, cancel := context.WithTimeout(d.ctx, gitLimit)
	defer cancel()
	reg, err := projects.AtEnv(ctx, d.main, d.env.Environ, ref)
	return reg, err == nil
}

func (d *dispatcher) rootsAt(ref string) ([]string, bool) {
	reg, ok := d.registryAt(ref)
	return reg.Roots(), ok
}

func (d *dispatcher) isAncestor(older, newer string) bool {
	_, ok := d.git(d.main, "merge-base", "--is-ancestor", older, newer)
	return ok
}

func (d *dispatcher) inMain(args ...string) (string, bool) { return d.git(d.main, args...) }

type vetKind int

const (
	vetOK vetKind = iota
	vetNetwork
	vetPausedMain
	vetTripwire
)

// vetResult classifies a main/checkout verification outcome.
type vetResult struct {
	Kind      vetKind
	Detail    string
	pausedSHA string
}

func (r vetResult) outcome() string {
	switch r.Kind {
	case vetNetwork:
		return dispatch.OutcomeNetwork
	case vetPausedMain:
		return dispatch.OutcomePausedMain
	case vetTripwire:
		return dispatch.OutcomeTripwire
	default:
		return ""
	}
}

func (r vetResult) exitCode() int {
	switch r.Kind {
	case vetNetwork:
		return dispatch.ExitFailure
	case vetPausedMain:
		return dispatch.ExitPaused
	case vetTripwire:
		return dispatch.ExitTripwire
	default:
		return 0
	}
}

func vetLabel(k vetKind) string {
	switch k {
	case vetPausedMain:
		return "PAUSED"
	case vetNetwork:
		return "NETWORK"
	default:
		return "TRIPWIRE"
	}
}

// acceptMainCommit says whether sha may land on main despite not being plain tracker state.
func (d *dispatcher) acceptMainCommit(sha string) bool {
	if d.guard.brokerPushed[sha] {
		return true
	}
	if ok, _ := trackerstate.VetBindCommit(d.inMain, sha, d.registryAt); ok {
		return true
	}
	if ok, _ := trackerstate.VetWatchNetCommit(d.inMain, sha, d.registryAt); ok {
		return true
	}
	if ok, _ := trackerstate.VetApprovalRulesCommit(d.inMain, sha, d.registryAt); ok {
		return true
	}
	if ok, _ := trackerstate.VetModelConsentCommit(d.inMain, sha, d.registryAt); ok {
		return true
	}
	if parent, ok := d.inMain("rev-parse", "--verify", "-q", sha+"^1"); ok {
		if roots, ok := d.rootsAt(parent); ok {
			if id, ok := trackerstate.IsValidStagedPrep(d.inMain, parent, sha, roots); ok && id != d.guard.target {
				return true // another item's prep or re-prep, landed by its own run's broker or its person
			}
		}
		if id, affected, ok := trackerstate.IsValidStagedRaft(d.inMain, parent, sha, d.registryAt); ok &&
			id != d.guard.target && !slices.Contains(affected, d.guard.target) {
			return true // another raft's staged landing, not touching this run's target
		}
	}
	return d.prMerged(sha)
}

// vetSingleCommit says whether sha alone is tracker state or accepted by acceptMainCommit.
func (d *dispatcher) vetSingleCommit(sha string) bool {
	base, registry := trackerstate.EmptyTree, sha
	if parent, ok := d.inMain("rev-parse", "--verify", "-q", sha+"^1"); ok {
		base, registry = parent, parent
	}
	opts := trackerstate.Options{Sequestered: true, Allow: trackerstate.IsWatchPassed}
	if roots, ok := d.rootsAt(registry); ok {
		if trackerstate.Check(d.inMain, base, sha, roots, opts) == "" {
			return true
		}
	}
	return d.acceptMainCommit(sha)
}

// legitFastForwardPastPause says whether HEAD fast-forwarded along origin/main's first-parent line
// to a vetted commit strictly ahead of the commit that paused vetMainResult.
func (d *dispatcher) legitFastForwardPastPause(before, after string, res vetResult) bool {
	if res.Kind != vetPausedMain || res.pausedSHA == "" || d.guard.fresh == "" || !d.isAncestor(before, after) {
		return false
	}
	list, ok := d.git(d.main, "rev-list", "--first-parent", res.pausedSHA+".."+d.guard.fresh)
	if !ok || !slices.Contains(strings.Fields(list), after) {
		return false
	}
	return d.vetSingleCommit(after)
}

// vetMainResult checks main forward commit-by-commit, advancing d.guard.mark across vetted prefix commits.
func (d *dispatcher) vetMainResult() (vetResult, error) {
	fresh, err := d.freshMain()
	if err != nil {
		return vetResult{}, err
	}
	mark := d.guard.mark
	switch {
	case fresh == "":
		return vetResult{
			Kind:   vetNetwork,
			Detail: "origin's main could not be fetched (after retries: the network?); rerun zn dispatch once it is back",
		}, nil
	case mark != "" && mark != fresh && !d.isAncestor(mark, fresh):
		return vetResult{
			Kind:   vetTripwire,
			Detail: fmt.Sprintf("origin's main was rewritten during this run: %s is no longer in it", mark),
		}, nil
	case mark != "" && mark != fresh:
		if why := d.ownTargetLanded(mark, fresh); why != "" {
			return vetResult{Kind: vetTripwire, Detail: why}, nil
		}
		opts := trackerstate.Options{Sequestered: true, Allow: trackerstate.IsWatchPassed}
		list, ok := d.git(d.main, "rev-list", "--reverse", "--first-parent", mark+".."+fresh)
		if !ok {
			return vetResult{
				Kind:   vetPausedMain,
				Detail: fmt.Sprintf("main has could not list %s..%s, which arrived during this run and is not tracker state, a verified watch-net or bind commit, or a pull request's merge into main", mark, fresh),
			}, nil
		}
		prev := mark
		for _, sha := range strings.Fields(list) {
			if why := trackerstate.CheckEach(d.inMain, prev, sha, d.rootsAt, opts, d.acceptMainCommit); why != "" {
				return vetResult{
					Kind:      vetPausedMain,
					Detail:    fmt.Sprintf("main has %s, which arrived during this run and is not tracker state, a verified watch-net or bind commit, or a pull request's merge into main", why),
					pausedSHA: sha,
				}, nil
			}
			d.guard.mark = sha
			prev = sha
		}
	}
	d.guard.mark = fresh
	return vetResult{}, nil
}

// vetMain says why the run stops, "" when main is as it may be. Main may only move forward, by tracker state or by a pull request's merge. The
// first call accepts the main it finds, so a fresh clone or a second machine starts.
func (d *dispatcher) vetMain() (string, error) {
	res, err := d.vetMainResult()
	return res.Detail, err
}

// ownTargetLanded says which first-parent commit of mark..fresh made the run's own target ready by any way but this
// run's brokerLand or a pull request's merge, "" for none (f0618): judged before any accept rule, since the first
// takes a document-only move.
func (d *dispatcher) ownTargetLanded(mark, fresh string) string {
	target := d.guard.target
	if target == "" {
		return ""
	}
	list, _ := d.git(d.main, "rev-list", "--first-parent", "--reverse", mark+".."+fresh)
	for _, sha := range strings.Fields(list) {
		roots, ok := d.rootsAt(sha + "^")
		if !ok {
			continue // CheckEach refuses a commit whose registry cannot be read
		}
		ids, _ := trackerstate.Readied(d.inMain, sha+"^", sha, roots)
		if slices.Contains(ids, target) && !d.guard.brokerPushed[sha] && !d.guard.gateMerged[sha] && !d.prMerged(sha) {
			return fmt.Sprintf("main has %s, which makes this run's own %s ready by a way other than its broker (zn publish inside a step goes through ZN_PUBLISH_BROKER)", sha, target)
		}
	}
	return ""
}

// guardStart is how every run that starts a step begins. It returns the verification outcome.
func (d *dispatcher) guardStart() (vetResult, error) {
	d.sweepRefs(d.main)
	d.pinOrigin()
	return d.vetMainResult()
}

func (d *dispatcher) snapshot() snapshot {
	head, _ := d.git(d.main, "rev-parse", "HEAD")
	status, _ := d.git(d.main, "status", "--porcelain", "--untracked-files=all")
	diff, _ := d.git(d.main, "diff", "HEAD")
	return snapshot{head: head, status: status, diff: diff}
}

// violationFiles returns violations.jsonl paths under stateDir up to depth 4, skipping gh/ and broker/.
func violationFiles(stateDir string) []string {
	if stateDir == "" {
		return nil
	}
	var out []string
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		p := filepath.Join(dir, dispatch.ViolationsFile)
		if _, err := os.Lstat(p); err == nil {
			out = append(out, p)
		}
		if depth >= 4 {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if name == "gh" || name == "broker" {
				continue
			}
			walk(filepath.Join(dir, name), depth+1)
		}
	}
	walk(stateDir, 0)
	return out
}

func clearViolations(stateDir string) {
	for _, p := range violationFiles(stateDir) {
		_ = os.Remove(p)
	}
}

func collectViolations(stateDir string, since time.Time) ([]dispatch.Violation, error) {
	var all []dispatch.Violation
	for _, p := range violationFiles(stateDir) {
		raw, err := os.ReadFile(p)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		vs, err := dispatch.ParseViolations(string(raw))
		if err != nil {
			return nil, fmt.Errorf("malformed %s: %w", p, err)
		}
		for _, v := range vs {
			if v.When == "" {
				return nil, fmt.Errorf("%s: missing violation timestamp", p)
			}
			ts, err := time.Parse(time.RFC3339Nano, v.When)
			if err != nil {
				return nil, fmt.Errorf("%s: invalid violation timestamp %q: %w", p, v.When, err)
			}
			if !since.IsZero() && ts.Before(since) {
				continue
			}
			all = append(all, v)
		}
	}
	return all, nil
}

// tripwire says what moved during a step that only the dispatcher may move: the main checkout's files, origin's
// configuration, main itself, and the checkout's HEAD, which may only go forward along vetted main.
func (d *dispatcher) tripwire(before snapshot) (vetResult, error) {
	return d.tripwireState(before, "", time.Time{}, false)
}

func (d *dispatcher) tripwireState(before snapshot, stateDir string, since time.Time, writeJailed bool) (vetResult, error) {
	// The step just finished as an external process and may have edited .git/config or refs outside gitx.
	gitx.InvalidateSession(d.ctx)
	if stateDir != "" {
		vs, err := collectViolations(stateDir, since)
		if err != nil {
			return vetResult{Kind: vetTripwire, Detail: "could not read violation log: " + err.Error()}, nil
		}
		if len(vs) > 0 {
			return vetResult{Kind: vetTripwire, Detail: "forbidden main-checkout write during the step: " + dispatch.FormatViolations(vs)}, nil
		}
	}
	after := d.snapshot()
	if after.status != before.status || after.diff != before.diff {
		if !writeJailed {
			return vetResult{Kind: vetTripwire, Detail: "the main checkout changed during the step: " + after.status}, nil
		}
		msg := "dispatch: external main-checkout change observed during jailed step (not attributed to this step): " + after.status
		d.warn("%s", msg)
		if stateDir != "" {
			appendLine(filepath.Join(stateDir, trailFile), msg)
		}
	}
	if now := d.originConfig(); now != d.guard.config {
		return vetResult{Kind: vetTripwire, Detail: "origin's configuration changed during the step (remote.origin.* or url.*): " + now}, nil
	}
	res, err := d.vetMainResult()
	if err != nil {
		return vetResult{}, err
	}
	if after.head != before.head && (d.guard.mark == "" || !(d.isAncestor(before.head, after.head) && d.isAncestor(after.head, d.guard.mark))) {
		if d.legitFastForwardPastPause(before.head, after.head, res) {
			return res, nil
		}
		return vetResult{Kind: vetTripwire, Detail: fmt.Sprintf("the main checkout's HEAD moved from %s to %s, off origin's main", before.head, after.head)}, nil
	}
	if res.Kind != vetOK {
		return res, nil
	}
	return vetResult{}, nil
}

// layers reads the .models.toml files from dir up, from a main of this run's own fetch: never origin by name, the tracking ref a step can
// rewrite, or the working tree.
func (d *dispatcher) layers(dir string) ([]guardutil.ModelsLayer, error) {
	if d.guard.models == "" {
		d.guard.models = d.guard.fresh
	}
	if d.guard.models == "" {
		url := d.pinOrigin().fetch
		if url == "" {
			return nil, fmt.Errorf("origin has no fetch URL, so .models.toml is not read from it")
		}
		sha, _, err := d.fetchInto(d.root, url, "refs/heads/main", "models")
		if err != nil {
			return nil, err
		}
		if sha == "" {
			return nil, fmt.Errorf("could not fetch main from %s to read .models.toml: no walk without it", url)
		}
		d.guard.models = sha
	}
	read := func(rel string) (string, bool) {
		out, _, ok := d.gitRaw(d.root, "show", d.guard.models+":"+rel)
		return out, ok
	}
	present := func(rel string) bool { return guardutil.IsFile(filepath.Join(d.root, filepath.FromSlash(rel))) }
	return guardutil.WalkLayersAt(dir, read, present)
}

// consent reads model-consent.md from the same pinned fetch as .models.toml (fail closed if malformed).
func (d *dispatcher) consent() ([]guardutil.ConsentRow, error) {
	if d.guard.models == "" {
		if _, err := d.layers(""); err != nil {
			return nil, err
		}
	}
	return guardutil.LoadConsentAt(func(rel string) (string, bool) {
		out, _, ok := d.gitRaw(d.root, "show", d.guard.models+":"+rel)
		return out, ok
	})
}

// gh runs the real gh: the wrapper in z-nile/bin refuses what the dispatcher alone may do.
func (d *dispatcher) gh(args ...string) (stdout, stderr string, ok bool) {
	ctx, cancel := context.WithTimeout(d.ctx, gitLimit)
	defer cancel()
	bin := d.realTool(d.deps.GH, "gh")
	if bin == "" {
		return "", "gh is not installed", false
	}
	cmd, err := stateutil.CommandInEnv(ctx, d.root, d.env.Environ, bin, args...)
	if err != nil {
		return "", err.Error(), false
	}
	var out, said strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &said
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	return out.String(), said.String(), err == nil
}

func (d *dispatcher) onGitHub() bool { return deliveryutil.OnGitHub(d.ctx, d.root, d.env.Environ) }

// prMerged says whether GitHub confirms sha as a pull request's merge into main.
func (d *dispatcher) prMerged(sha string) bool {
	return d.onGitHub() && dispatch.CheckPRMerged(sha, func(endpoint string) (string, bool) {
		out, _, ok := d.gh("api", endpoint)
		return out, ok
	})
}
