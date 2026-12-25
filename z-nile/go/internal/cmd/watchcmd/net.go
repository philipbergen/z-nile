package watchcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/outcomefacts"
	"znile/internal/cmd/reap"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/outcomes"
	"znile/internal/proc"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/watchmap"
)

const (
	maxRounds     = 4
	netBranch     = "watch-net"
	firstRunDepth = 30 // how many commits a net with no recorded pass looks back over
	rebasedOnMain = "origin/main"
)

var shaRe = regexp.MustCompile(`^[0-9a-fA-F]+$`)

// net is one run of the watch net.
type net struct {
	env      guardutil.Env
	out, err io.Writer
	main     repo // the main checkout
	wt       repo // the net's own worktree of it
	start    time.Duration
	ready    string    // the file that says the net has its worktree, "" for none
	began    time.Time // when the net started; with limit, the time its rounds may still use (the Go budget's step)
	limit    int       // the net's limit in seconds, 0 for none known
}

// RunNet is `./zn watch-net [--ready FILE] [--start S] [--limit S]`: it runs every project's fast suite on the newest main in the net's
// own worktree and pushes what it learns onto main: the commit the suite passed on, or the watch files a failure shows were short, with
// a defect. After a pass it runs the slow tier. One net runs at a time: another asks it for one more round and ends.
func RunNet(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	_, opts := cli.ParseFlags(args, map[string]bool{"--ready": true, "--start": true, "--limit": true})
	n := &net{env: e, out: e.Stdout, err: e.Stderr, start: startSeconds * time.Second}
	if s := seconds(opts, "--start"); s > 0 {
		n.start = time.Duration(s) * time.Second
	}
	if given := opts["--ready"]; len(given) > 0 && given[0] != "" {
		n.ready = given[0]
		if !filepath.IsAbs(n.ready) {
			n.ready = filepath.Join(e.RepoRoot, n.ready)
		}
	}
	if err := n.run(ctx, watchmap.NetLimit(seconds(opts, "--limit"), reap.NetSeconds)); err != nil {
		return stateutil.WriteErr(e.Stderr, "watch-net", err)
	}
	return 0
}

func (n *net) run(ctx context.Context, limit int) (err error) {
	began := time.Now()
	n.began, n.limit = began, limit
	// The main checkout is read once, while the kick that started this net still waits in its folder, which is gone soon after. Every
	// later step names the main checkout or the net's worktree, never the folder the net was started in.
	main, err := mainDir(ctx, repo{dir: n.env.RepoRoot, env: n.env.Environ})
	if err != nil {
		return err
	}
	n.main = repo{dir: main, env: n.env.Environ}
	n.wt = repo{dir: watchmap.NetDir(main), env: n.env.Environ}
	l, holder, err := takeLock(ctx, watchmap.FilesDir(main))
	if err != nil {
		return err
	}
	if holder != 0 {
		fmt.Fprintf(n.out, "%s (pid %d); a rerun is requested\n", watchmap.Already, holder)
		return nil
	}
	defer func() { err = errors.Join(err, l.giveBack()) }()

	var rounds []int
	for round := 1; ; round++ {
		roundStart := time.Now()
		if err := n.round(ctx); err != nil {
			return err
		}
		n.ready = "" // the kick that waits for it waits for the first round only
		rounds = append(rounds, int(time.Since(roundStart).Seconds()))
		left := limit - int(time.Since(began).Seconds())
		next, err := l.finishRound(ctx, round, rounds, left)
		if err != nil {
			return err
		}
		switch next {
		case roundDone:
			return nil
		case roundHandoff:
			return n.handOff(ctx)
		}
		fmt.Fprintln(n.out, "watch-net: a rerun was requested; running again")
	}
}

// handOff starts a fresh net, with its own full time, for a request that does not fit this one. The lock is already given back. The
// fresh net removes the request when it takes the lock, so only a landing after that can ask for another.
func (n *net) handOff(ctx context.Context) error {
	var said bytes.Buffer
	res, err := proc.RunBounded(ctx, filepath.Join(n.wt.dir, "zn"), []string{"watch-kick"}, proc.RunOptions{
		Dir: n.wt.dir, Env: n.env.Environ, Stdout: &said, Stderr: &said, Timeout: (startSeconds + 2*startMarginSeconds) * time.Second,
	})
	if err == nil && res.ExitCode == 0 {
		fmt.Fprintf(n.out, "watch-net: the rerun goes to a fresh net: %s\n", oneLine(said.String()))
		return nil
	}
	if err != nil {
		fmt.Fprintln(&said, err)
	}
	fmt.Fprintf(n.out, "watch-net: the rerun could not be handed to a fresh net: %s; the next landing's kick runs it\n", oneLine(said.String()))
	return stateutil.CLIFail("")
}

// prepare gives the net its worktree at the newest main, within the time the kick waits for it.
func (n *net) prepare(ctx context.Context) error {
	deadline := time.Now().Add(n.start)
	step := func(label, dir string, args ...string) (string, bool, error) {
		late := stateutil.CLIFailf("watch-net: no worktree after %d s (%s)", int(n.start.Seconds()), label)
		left := time.Until(deadline)
		if left < time.Second {
			return "", false, late
		}
		git, err := stateutil.LookPathInEnv("git", dir, n.env.Environ)
		if err != nil {
			return "", false, err
		}
		var out, said bytes.Buffer
		res, err := proc.RunBounded(ctx, git, args, proc.RunOptions{Dir: dir, Env: n.env.Environ, Stdout: &out, Stderr: &said, Timeout: left})
		if err != nil {
			return "", false, err
		}
		if res.TimedOut {
			return "", false, late
		}
		return oneLine(said.String() + out.String()), res.ExitCode == 0, nil
	}
	wt := n.wt.dir
	if why, ok, err := step("git fetch origin main", n.main.dir, "fetch", "--quiet", "origin", "main"); err != nil {
		return err
	} else if !ok {
		return stateutil.CLIFail("watch-net: git fetch origin main failed: " + why)
	}
	if _, err := os.Lstat(filepath.Join(wt, ".git")); errors.Is(err, fs.ErrNotExist) {
		if guardutil.IsDir(wt) {
			return stateutil.CLIFailf("watch-net: %s exists and is not a worktree", wt)
		}
		args := []string{"worktree", "add", "-q", "-b", netBranch, wt, rebasedOnMain}
		if n.main.ok(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+netBranch) {
			args = []string{"worktree", "add", "-q", wt, netBranch}
		}
		if why, ok, err := step("git worktree add", n.main.dir, args...); err != nil {
			return err
		} else if !ok {
			return stateutil.CLIFailf("watch-net: git %s failed: %s", strings.Join(args, " "), why)
		}
	} else if err != nil {
		return err
	}
	if why, ok, err := step("git fetch in "+wt, wt, "fetch", "--quiet", "origin"); err != nil {
		return err
	} else if !ok {
		return stateutil.CLIFailf("watch-net: fetch in %s failed: %s", wt, why)
	}
	why, ok, err := step("git rebase in "+wt, wt, "rebase", "--quiet", rebasedOnMain)
	if err != nil || !ok {
		n.wt.ok(ctx, "rebase", "--abort") // it fails when no rebase stopped
	}
	if err != nil {
		return err
	}
	if !ok {
		return stateutil.CLIFail("watch-net: rebase onto origin/main failed: " + why)
	}
	return nil
}

// passedAt is the commit the net last passed on, "" when none is recorded.
func (n *net) passedAt(ctx context.Context) string {
	for _, rel := range passedFiles {
		raw, err := os.ReadFile(filepath.Join(n.wt.dir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		sha := strings.TrimSpace(string(raw))
		if !shaRe.MatchString(sha) {
			return ""
		}
		full, _, _ := n.wt.try(ctx, "rev-parse", "--verify", "--quiet", sha)
		return full
	}
	return ""
}

// landed gives the newest commit of main and the sources that changed since the last pass, or, with none recorded, in the last commits.
func (n *net) landed(ctx context.Context) (sources []string, head string, err error) {
	if head, err = n.wt.must(ctx, "rev-parse", rebasedOnMain); err != nil {
		return nil, "", err
	}
	diff := func(from, to string) ([]string, error) {
		out, err := n.wt.must(ctx, "diff", "--name-only", from, to)
		return watchmap.SourceOf(linesOf(out)), err
	}
	if base := n.passedAt(ctx); base != "" {
		if base == head {
			return nil, head, nil
		}
		sources, err = diff(base, head)
		return sources, head, err
	}
	for at, i := head, 0; i < firstRunDepth; i++ {
		parent, _, ok := n.wt.try(ctx, "rev-parse", "--verify", "--quiet", at+"^1")
		if !ok || parent == "" {
			break
		}
		some, err := diff(parent, at)
		if err != nil {
			return nil, "", err
		}
		sources = append(sources, some...)
		at = parent
	}
	return watchmap.Unique(sources), head, nil
}

// suite runs one mode of the gate over the net's worktree, with every Luau spec even while the gate suspends z-nile's.
func (n *net) suite(ctx context.Context, mode string) (output string, code int, err error) {
	bash, err := stateutil.LookPathInEnv("bash", n.wt.dir, n.env.Environ)
	if err != nil {
		return "", 0, err
	}
	var out, said bytes.Buffer
	runEnv := stateutil.WithEnvOverride(n.env.Environ, "ZN_LUAU_SPECS", "run")
	runEnv = stateutil.WithEnvOverride(runEnv, "ZN_GO_TEST_CACHE", "off")
	runEnv = stateutil.WithEnvOverride(runEnv, "ZN_STATIC_CACHE", "off")
	runEnv = stateutil.WithEnvOverride(runEnv, "ZN_PROOF_CACHE", "off")
	res, err := proc.RunBounded(ctx, bash, []string{"z-nile/check.sh", mode}, proc.RunOptions{
		Dir: n.wt.dir, Env: runEnv, Stdout: &out, Stderr: &said, Timeout: proc.MaxTimeout,
	})
	if err != nil {
		return "", 0, err
	}
	if res.TimedOut {
		return "", 0, stateutil.CLIFailf("watch-net: z-nile/check.sh %s ran past its %d s", mode, int(proc.MaxTimeout.Seconds()))
	}
	return out.String() + "\n" + said.String(), res.ExitCode, nil
}

// round is one run over the newest main.
func (n *net) round(ctx context.Context) error {
	if err := n.prepare(ctx); err != nil {
		return err
	}
	if n.ready != "" {
		if err := os.WriteFile(n.ready, []byte("ready\n"), 0o644); err != nil {
			return err
		}
	}
	sources, head, err := n.landed(ctx)
	if err != nil {
		return err
	}
	if len(sources) == 0 && n.passedAt(ctx) != "" {
		fmt.Fprintln(n.out, "watch-net: nothing to do") // only the tracker changed since the last pass
		return nil
	}
	fmt.Fprintf(n.out, "watch-net: fast suite of every project in %s\n", n.wt.dir)
	output, code, err := n.suite(ctx, "--full")
	if err != nil {
		return err
	}
	switch code {
	case 0:
		prevPassed := n.passedAt(ctx)
		if err := n.recordPass(ctx, head); err != nil {
			return err
		}
		if err := n.slowTier(ctx, prevPassed, head); err != nil {
			return err
		}
		// The Go suite's time does not depend on the slow tier: its budget is judged after it, passed or failed (f0643 G8).
		n.budget(ctx, head)
		return nil
	}
	if len(watchmap.FailingSpecs(output)) == 0 {
		fmt.Fprint(n.err, output)
		return stateutil.CLIFail("watch-net: the suite failed and named no spec")
	}
	prevPassed := n.passedAt(ctx)
	if pushed, err := n.repairAndPush(ctx, output, prevPassed, head); err != nil || pushed {
		return err
	}
	// Another machine landed first. This net's commit is still HEAD, so start again from the newest main and mend its tree.
	if !n.wt.ok(ctx, "fetch", "--quiet", "origin", "main") {
		return stateutil.CLIFail("watch-net: could not fetch main after the push was rejected")
	}
	if _, err := n.wt.must(ctx, "reset", "--quiet", "--hard", rebasedOnMain); err != nil {
		return err
	}
	pushed, err := n.repairAndPush(ctx, output, prevPassed, head)
	if err == nil && !pushed {
		err = stateutil.CLIFail("watch-net: push rejected twice")
	}
	return err
}

// recordPass commits that the suite passed on head.
func (n *net) recordPass(ctx context.Context, head string) error {
	oldTracked := n.wt.ok(ctx, "ls-files", "--error-unmatch", "--", passedFiles[1])
	if n.passedAt(ctx) == head && !oldTracked {
		fmt.Fprintln(n.out, "watch-net: nothing to do")
		return nil
	}
	file := filepath.Join(n.wt.dir, filepath.FromSlash(passedFiles[0]))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	if err := fsx.ReplaceFile(file, []byte(head+"\n"), 0o644); err != nil {
		return err
	}
	if oldTracked {
		if _, err := n.wt.must(ctx, "rm", "-q", passedFiles[1]); err != nil {
			return err
		}
	}
	if err := n.commit(ctx, PassSubject); err != nil {
		return err
	}
	pushed, err := n.push(ctx)
	if err != nil {
		return err
	}
	if !pushed {
		return stateutil.CLIFail("watch-net: could not record the passing commit on main")
	}
	fmt.Fprintln(n.out, "watch-net: pushed main")
	return nil
}

// sanitizeOutcomeSummary normalizes an outcome summary to a single non-empty line free of '|' characters.
func sanitizeOutcomeSummary(summary string) string {
	s := strings.ReplaceAll(summary, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", "/")
	s = strings.TrimSpace(s)
	if s == "" {
		return "post-merge check failed"
	}
	return s
}

// recordOutcome appends a post-merge-check row against the newest qualifying commit in prevPassed..head (or firstRunDepth when prevPassed is empty).
func (n *net) recordOutcome(ctx context.Context, prevPassed, head, defectID, summary string) error {
	if prevPassed != "" {
		if prevPassed == head {
			return nil
		}
		if !n.wt.ok(ctx, "merge-base", "--is-ancestor", prevPassed, head) {
			return nil
		}
		// Ensure prevPassed lies strictly on head's first-parent line so the loop cannot walk past it.
		var revArgs []string
		if pOut, _, hasP := n.wt.try(ctx, "rev-parse", "--verify", "--quiet", prevPassed+"^1"); hasP && pOut != "" {
			revArgs = []string{"rev-list", "--first-parent", pOut + ".." + head}
		} else {
			revArgs = []string{"rev-list", "--first-parent", head}
		}
		fpOut, _, okFP := n.wt.try(ctx, revArgs...)
		if !okFP || !slices.Contains(strings.Fields(fpOut), prevPassed) {
			return nil
		}
	}
	tr, err := store.OpenTracker(n.wt.dir)
	if err != nil {
		return err
	}
	filedAt := time.Now().UTC().Truncate(time.Second).Unix()
	limit := firstRunDepth
	if prevPassed != "" {
		limit = 0
	}
	at := head
	for i := 0; ; i++ {
		if at == "" || (prevPassed != "" && at == prevPassed) {
			return nil
		}
		if limit > 0 && i >= limit {
			return nil
		}
		parent, _, hasParent := n.wt.try(ctx, "rev-parse", "--verify", "--quiet", at+"^1")
		if !hasParent || parent == "" {
			return nil
		}
		ch, findings, projRoot, rerr := outcomefacts.ResolveChange(ctx, n.wt.dir, n.env.Environ, tr, at)
		if rerr == nil {
			if !outcomes.WithinWindow(ch.MergedAt, filedAt) {
				return nil
			}
			rec := outcomes.Record{
				Merged:   ch.SHA,
				MergedAt: ch.MergedAt,
				FiledAt:  filedAt,
				Kind:     "post-merge-check",
				Ref:      defectID,
				Risk:     ch.Risk,
				Approval: ch.Approval,
				Findings: findings,
				Flagged:  false,
				Summary:  sanitizeOutcomeSummary(summary),
			}
			rel, werr := outcomefacts.RecordToFile(n.wt.dir, projRoot, rec)
			if werr != nil {
				if strings.Contains(strings.ToLower(werr.Error()), "duplicate") {
					return nil
				}
				return werr
			}
			short := ch.SHA
			if len(short) > 12 {
				short = short[:12]
			}
			fmt.Fprintf(n.out, "watch-net: recorded outcome for %s (%s) in %s\n", short, defectID, rel)
			return nil
		}
		at = parent
	}
}

// slowTier runs after a pass, off the landing path. A failure opens one defect and leaves the pass recorded.
func (n *net) slowTier(ctx context.Context, prevPassed, head string) error {
	fmt.Fprintln(n.out, "watch-net: slow tier")
	output, code, err := n.suite(ctx, "--slow")
	if err != nil {
		return err
	}
	switch code {
	case 0:
		fmt.Fprintln(n.out, "watch-net: slow tier passed")
		return nil
	}
	names := watchmap.FailingSpecs(output)
	if len(names) == 0 {
		fmt.Fprint(n.err, output)
	}
	if openDefect(ctx, n.wt, slowRed) {
		fmt.Fprintf(n.out, "watch-net: the slow tier failed; defect %s is already open\n", slowRed)
		return nil
	}
	defectID, err := n.write(ctx, slowDefect(names, head))
	if err != nil {
		return err
	}
	summary := "slow tier failed"
	if len(names) > 0 {
		summary += ": " + strings.Join(names, ", ")
	}
	if err := n.recordOutcome(ctx, prevPassed, head, defectID, summary); err != nil {
		return err
	}
	if err := n.commit(ctx, "watch-net: the slow tier failed"); err != nil {
		return err
	}
	pushed, err := n.push(ctx)
	if err != nil {
		return err
	}
	if !pushed {
		return stateutil.CLIFail("watch-net: could not push the slow-tier defect")
	}
	fmt.Fprintln(n.out, "watch-net: the slow tier failed; pushed a defect")
	return nil
}

// specAt finds the spec a FAIL line names, whose path is from its project's home.
func (n *net) specAt(reg projects.Registry, named string) string {
	if guardutil.IsFile(filepath.Join(n.wt.dir, filepath.FromSlash(named))) {
		return named
	}
	for _, p := range reg.Projects {
		rel := named
		if p.Home != "." {
			rel = p.Home + "/" + named
		}
		if guardutil.IsFile(filepath.Join(n.wt.dir, filepath.FromSlash(rel))) {
			return rel
		}
	}
	return ""
}

// existingPaths filters list to regular files that exist in n.wt.dir.
func (n *net) existingPaths(list []string) []string {
	var out []string
	for _, p := range list {
		if guardutil.IsFile(filepath.Join(n.wt.dir, filepath.FromSlash(p))) {
			out = append(out, p)
		}
	}
	return out
}

// extend adds existing sources to the watch file of spec and prunes missing entries already present (d0605).
// It reports whether the watch file changed and which live paths were newly added.
func (n *net) extend(spec string, sources []string) (bool, []string, error) {
	rel := watchmap.FileFor(spec)
	file := filepath.Join(n.wt.dir, filepath.FromSlash(rel))
	raw, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, nil, err
	}
	var current []string
	if err == nil {
		paths, why := watchmap.Parse(string(raw))
		if why != "" {
			return false, nil, stateutil.CLIFailf("watch-net: %s: %s", rel, why)
		}
		current = paths
	}
	liveCurrent := n.existingPaths(current)
	liveSources := watchmap.Unique(n.existingPaths(sources))
	seenCurrent := make(map[string]bool, len(liveCurrent))
	for _, p := range liveCurrent {
		seenCurrent[p] = true
	}
	var added []string
	for _, s := range liveSources {
		if !seenCurrent[s] {
			added = append(added, s)
		}
	}
	merged := watchmap.Unique(append(watchmap.Unique(liveCurrent), liveSources...))
	if len(merged) == 0 {
		return false, nil, nil
	}
	text := watchmap.Render(merged)
	if text == watchmap.Render(current) {
		return false, nil, nil
	}
	return true, added, fsx.ReplaceFile(file, []byte(text), 0o644)
}

// repairAndPush writes what a failed suite shows onto main: for each failing spec whose watch file did not name what landed, the longer
// file and a defect, and for the others one suite defect. It is true when that is pushed or there was nothing to write.
func (n *net) repairAndPush(ctx context.Context, output, prevPassed, head string) (bool, error) {
	reg, err := projects.Load(n.wt.dir)
	if err != nil {
		return false, err
	}
	landed, commit, err := n.landed(ctx)
	if err != nil {
		return false, err
	}
	var names []string // every failing spec, as its file where that is known
	var missed []missEntry
	extended, covered := false, false
	for _, named := range watchmap.FailingSpecs(output) {
		spec := n.specAt(reg, named)
		if spec == "" {
			fmt.Fprintf(n.err, "watch-net: FAIL line names no spec: %s\n", named)
			names = append(names, named)
			continue
		}
		names = append(names, spec)
		sources := watchmap.ForSuite(spec, landed, &reg)
		if len(sources) == 0 {
			fmt.Fprintf(n.err, "watch-net: %s failed and the landed commits change no source file\n", spec)
			covered = true
			continue
		}
		longer, added, err := n.extend(spec, sources)
		if err != nil {
			return false, err
		}
		if !longer {
			covered = true
			continue
		}
		extended = true
		if len(added) > 0 {
			fmt.Fprintf(n.out, "watch-net: %s now watches %s from %s\n", spec, strings.Join(added, " "), commit)
			missed = append(missed, missEntry{spec: spec, sources: added})
		} else {
			fmt.Fprintf(n.out, "watch-net: %s pruned missing entries from its watch file\n", spec)
			covered = true
		}
	}
	if len(missed) > 0 {
		if openChore(ctx, n.wt, mapMiss) {
			fmt.Fprintf(n.out, "watch-net: chore %s is already open\n", mapMiss)
		} else if _, err := n.write(ctx, missChore(missed, commit)); err != nil {
			return false, err
		}
	}
	red, open := false, covered && openDefect(ctx, n.wt, suiteRed)
	if open {
		fmt.Fprintf(n.out, "watch-net: the suite failed; defect %s is already open\n", suiteRed)
	} else if covered {
		defectID, err := n.write(ctx, suiteDefect(names, head))
		if err != nil {
			return false, err
		}
		summary := "suite failed"
		if len(names) > 0 {
			summary += ": " + strings.Join(names, ", ")
		}
		if err := n.recordOutcome(ctx, prevPassed, head, defectID, summary); err != nil {
			return false, err
		}
		red = true
	}
	subject, said := "watch-net: extend the map for a missed failure", "watch-net: pushed main"
	if !extended {
		if !red {
			if !open {
				fmt.Fprintln(n.out, "watch-net: nothing to do")
			}
			return true, nil
		}
		subject, said = "watch-net: the suite failed", "watch-net: the suite failed; pushed defect "+suiteRed
	}
	if err := n.commit(ctx, subject); err != nil {
		return false, err
	}
	pushed, err := n.push(ctx)
	if pushed {
		fmt.Fprintln(n.out, said)
	}
	return pushed, err
}

func (n *net) commit(ctx context.Context, subject string) error {
	if _, err := n.wt.must(ctx, "add", "-A"); err != nil {
		return err
	}
	if _, said, ok := n.wt.try(ctx, "commit", "-q", "-m", subject); !ok {
		return stateutil.CLIFail("watch-net: commit failed: " + said)
	}
	return nil
}

// push puts the net's commit on main, never by force. A push that main outran is tried once more on top of the new main; when nothing
// is left to push, the other machine landed the same.
func (n *net) push(ctx context.Context) (bool, error) {
	once := func() bool { return n.wt.ok(ctx, "push", "-q", "origin", "HEAD:refs/heads/main") }
	if once() {
		return true, nil
	}
	if !n.wt.ok(ctx, "fetch", "--quiet", "origin", "main") {
		return false, nil
	}
	if !n.wt.ok(ctx, "rebase", "--quiet", rebasedOnMain) {
		_, err := n.wt.must(ctx, "rebase", "--abort")
		return false, err
	}
	ahead, err := n.wt.must(ctx, "rev-list", "--count", rebasedOnMain+"..HEAD")
	if err != nil {
		return false, err
	}
	return ahead == "0" || once(), nil
}
