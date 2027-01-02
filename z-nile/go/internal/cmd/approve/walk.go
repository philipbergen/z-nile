package approve

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/query"
	"znile/internal/cmd/rework"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/statebus"
	"znile/internal/store"
	"znile/internal/taste"
)

const (
	usageHelp   = "usage: approve <issue-id>... [--check|--publish|--dry-run] | --wait --until <epoch> [--time <seconds>] <issue-id>... | [<R-id>|<tributary>] [--walk <issue-id>] [--queue] | --ruling <run> <issue-id> approve|change ... | --apply <run>"
	usageForms  = "usage: approve [<R-id>|<tributary>] [--walk <issue-id>] [--queue] | --ruling <run> <issue-id> approve|change ... | --apply <run>"
	usageScope  = "usage: approve [<R-id>|<tributary>] [--walk <issue-id>] [--queue]"
	usageRuling = "usage: approve --ruling <run> <issue-id> approve | change --stage idea|design|code [--guess G<n>|none] --note <owner's words> [--lesson <rule> --ask <question?>] [--into <skill>/<slug>]"
)

// Options are what a test replaces of the world around the command; the zero value is the real one.
type Options struct {
	StdinIsTTY   func() bool        // whether a person's terminal is on stdin
	ReadTerminal func() string      // one line from the terminal, "" when it cannot be read
	OpenPage     func(string) error // opens an issue's explainer page in a browser
	SpendTotals  SpendTotalsReader
	RunRework    func(ctx context.Context, env guardutil.Env, args []string) int
	RunDone      func(ctx context.Context, env guardutil.Env, args []string) int
	RunSync      func(ctx context.Context, env guardutil.Env) int
	LaunchCLI    func(ctx context.Context, root, model, opening, runID string) int
}

// terminal reads the person's answers from /dev/tty through one buffer, so that lines typed ahead of a question are not lost.
type terminal struct {
	file   *os.File
	lines  *bufio.Reader
	failed bool
}

func (t *terminal) read() string {
	if t.lines == nil && !t.failed {
		file, err := os.Open("/dev/tty")
		if err != nil {
			t.failed = true
		} else {
			t.file, t.lines = file, bufio.NewReader(file)
		}
	}
	if t.failed {
		return "" // no answer is a no
	}
	line, _ := t.lines.ReadString('\n')
	return strings.TrimSpace(line)
}

func (t *terminal) close() error {
	if t.file == nil {
		return nil
	}
	return t.file.Close()
}

// command is one run of `approve`.
type command struct {
	ctx           context.Context
	env           guardutil.Env
	opts          Options
	ownerWantHash string
	ownerMode     bool
	ownerLanded   bool
	ownerRaft     string
	ownerDoneCode int
	wantHashes    map[string]string
}

func (c *command) say(format string, args ...any) { fmt.Fprintf(c.env.Stdout, format+"\n", args...) }
func (c *command) warn(format string, args ...any) {
	fmt.Fprintf(c.env.Stderr, format+"\n", args...)
}

// confirm asks a y/N question on the terminal.
func (c *command) confirm(format string, args ...any) bool {
	fmt.Fprintf(c.env.Stdout, format+" [y/N] ", args...)
	answer := c.opts.ReadTerminal()
	c.say("")
	return answer == "y" || answer == "Y"
}

// within is the environment of a step that runs in the checkout at top, with more variables set.
func (c *command) within(top string, vars ...string) guardutil.Env {
	env := c.env
	env.RepoRoot, env.RelCwd = top, ""
	environ := stateutil.WithEnvOverride(env.Environ, "ZN_TOP", top)
	environ = stateutil.WithEnvOverride(environ, "ZN_CWD", "")
	for n := 0; n+1 < len(vars); n += 2 {
		environ = stateutil.WithEnvOverride(environ, vars[n], vars[n+1])
	}
	env.Environ = environ
	return env
}

// Run executes `zn approve ...` in env and returns the exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	return RunWithOptions(ctx, env, args, Options{})
}

// RunWithOptions is Run with parts of its world replaced.
func RunWithOptions(ctx context.Context, env guardutil.Env, args []string, opts Options) int {
	ctx, end := gitx.StartSession(ctx) // one Reader per repository for the command's reads (f0643 R18)
	defer end()
	env = env.Normalized()
	if env.Environ == nil {
		env.Environ = os.Environ()
	}
	if opts.StdinIsTTY == nil {
		opts.StdinIsTTY = env.IsTTY
	}
	env.StdinIsTTY = opts.StdinIsTTY
	if opts.RunRework == nil {
		opts.RunRework = rework.Run
	}
	if opts.ReadTerminal == nil {
		tty := &terminal{}
		defer func() {
			if err := tty.close(); err != nil {
				fmt.Fprintf(env.Stderr, "approve: closing the terminal: %v\n", err)
			}
		}()
		opts.ReadTerminal = tty.read
	}
	c := &command{ctx: ctx, env: env, opts: opts}
	if opts.LaunchCLI == nil {
		c.opts.LaunchCLI = c.launchClaude
	}
	return c.exit(c.run(args))
}

// exit is the exit code of a step, after saying its error.
func (c *command) exit(code int, err error) int {
	if err != nil {
		var ee exitCodeError
		if errors.As(err, &ee) {
			if ee.msg != "" {
				fmt.Fprintln(c.env.Stderr, ee.msg)
			}
			return ee.code
		}
		return stateutil.WriteErr(c.env.Stderr, "approve", err)
	}
	return code
}

// RefuseAgentFor is why an approval of what ("" for none) may not start here, "" when it may: under the dispatcher, in a walkthrough or
// an agent's session, or without a terminal, nobody can say that the owner approved.
func RefuseAgentFor(what string, env []string, isTTY func() bool) string {
	return refuseAgent(what, strings.TrimSpace("zn approve "+what), env, isTTY)
}

func refuseAgent(what, hint string, env []string, isTTY func() bool) string {
	lead := ""
	if what != "" {
		lead = what + ": "
	}
	if cli.EnvLookup(env, "ZN_DISPATCH") != "" {
		return fmt.Sprintf("%sapprove is refused while ZN_DISPATCH is set. Run %s yourself, in a terminal.", lead, hint)
	}
	if session := cli.EnvLookup(env, "ZN_APPROVE_SESSION"); session != "" {
		return fmt.Sprintf("%sapprove is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records an approval. Write rulings with zn approve --ruling, then ask the person to run zn approve --apply %s in a terminal.", lead, session)
	}
	if marker := stateutil.FirstSetEnv(env, stateutil.AgentMarkers); marker != "" {
		return fmt.Sprintf("%sapprove is refused inside an agent session (%s is set): only the person records an approval, in their own terminal. If this is your own terminal, open a new one that no agent CLI started.", lead, marker)
	}
	if !isTTY() {
		return fmt.Sprintf("%sapprove is refused without a terminal on stdin. Run %s yourself, in a terminal.", lead, hint)
	}
	return ""
}

func (c *command) refuseAgent(what, hint string) error {
	if refused := refuseAgent(what, hint, c.env.Environ, c.opts.StdinIsTTY); refused != "" {
		return stateutil.CLIFail(refused)
	}
	return nil
}

func has(opts map[string][]string, names ...string) bool {
	for _, name := range names {
		if len(opts[name]) > 0 {
			return true
		}
	}
	return false
}

// unknown returns the first option that is not one of known, "" when there is none.
func unknown(opts map[string][]string, known ...string) string {
	for _, k := range guardutil.SortedKeys(opts) {
		if !slices.Contains(known, k) {
			return k
		}
	}
	return ""
}

// run hands a bare issue id to the single-ticket form and everything else to the walkthrough's.
func (c *command) run(args []string) (int, error) {
	if slices.Contains(args, "--owner-apply") {
		return c.ownerApply(args)
	}
	if slices.Contains(args, "--owner-answer") {
		return c.ownerAnswer(args)
	}
	pos, opts := cli.ParseFlags(args, map[string]bool{
		"--publish":      false,
		"--wait":         false,
		"--until":        true,
		"--time":         true,
		"--rules":        false,
		"--rule-approve": true,
		"--rule-reject":  true,
		"--rule-revoke":  true,
		"--digest":       true,
		"--project":      true,
	})
	if has(opts, "--help", "-h") {
		c.say(usageHelp)
		return 0, nil
	}
	if has(opts, "--wait") {
		return c.wait(pos, opts)
	}
	if has(opts, "--rules") {
		if len(pos) > 0 || has(opts, "--rule-approve", "--rule-reject", "--rule-revoke", "--digest", "--queue", "--walk", "--ruling", "--apply", "--check", "--publish", "--dry-run") {
			return 0, stateutil.CLIFail("usage: approve --rules [--project <name>]")
		}
		if k := unknown(opts, "--rules", "--project"); k != "" {
			return 0, stateutil.CLIFailf("usage: approve --rules [--project <name>] (unknown option %s)", k)
		}
		proj := ""
		if vals := opts["--project"]; len(vals) > 0 {
			proj = vals[len(vals)-1]
			if strings.TrimSpace(proj) == "" {
				return 0, stateutil.CLIFail("usage: approve --rules [--project <name>]")
			}
		}
		return c.showRules(proj)
	}
	ruleActions := []struct{ flag, action string }{
		{"--rule-approve", "approve"},
		{"--rule-reject", "reject"},
		{"--rule-revoke", "revoke"},
	}
	ruleCount := 0
	var chosenRule struct{ flag, action string }
	for _, ra := range ruleActions {
		if has(opts, ra.flag) {
			ruleCount++
			chosenRule = ra
		}
	}
	if ruleCount > 0 {
		if ruleCount > 1 || len(pos) > 0 || has(opts, "--digest", "--queue", "--walk", "--ruling", "--apply", "--check", "--publish", "--dry-run") {
			return 0, stateutil.CLIFail("usage: approve --rule-approve|--rule-reject|--rule-revoke <rule-id> [--project <name>]")
		}
		if k := unknown(opts, chosenRule.flag, "--project"); k != "" {
			return 0, stateutil.CLIFailf("usage: approve %s <rule-id> [--project <name>] (unknown option %s)", chosenRule.flag, k)
		}
		ruleID := strings.TrimSpace(opts[chosenRule.flag][len(opts[chosenRule.flag])-1])
		if ruleID == "" {
			return 0, stateutil.CLIFailf("usage: approve %s <rule-id> [--project <name>]", chosenRule.flag)
		}
		proj := ""
		if vals := opts["--project"]; len(vals) > 0 {
			proj = vals[len(vals)-1]
			if strings.TrimSpace(proj) == "" {
				return 0, stateutil.CLIFailf("usage: approve %s <rule-id> [--project <name>]", chosenRule.flag)
			}
		}
		return c.decideRule(chosenRule.action, ruleID, proj)
	}
	if has(opts, "--digest") {
		if len(pos) > 0 || has(opts, "--queue", "--walk", "--ruling", "--apply", "--check", "--publish", "--dry-run") {
			return 0, stateutil.CLIFail("usage: approve --digest <run>")
		}
		if k := unknown(opts, "--digest"); k != "" {
			return 0, stateutil.CLIFailf("usage: approve --digest <run> (unknown option %s)", k)
		}
		run := strings.TrimSpace(opts["--digest"][len(opts["--digest"])-1])
		if run == "" {
			return 0, stateutil.CLIFail("usage: approve --digest <run>")
		}
		return c.digestApply(run)
	}
	walks := has(opts, "--queue", "--ruling", "--apply", "--walk") || len(pos) == 0 || !store.IsIssueID(pos[0])
	if !walks {
		return c.single(pos, opts)
	}
	ruling, apply := has(opts, "--ruling"), has(opts, "--apply")
	if ruling && apply || (ruling || apply) && has(opts, "--check", "--publish", "--dry-run", "--queue", "--walk") {
		return 0, stateutil.CLIFail(usageForms)
	}
	switch {
	case ruling:
		return 0, c.ruling(pos, opts)
	case apply:
		if len(pos) != 1 {
			return 0, stateutil.CLIFail("usage: approve --apply <run>")
		}
		if k := unknown(opts, "--apply"); k != "" {
			return 0, stateutil.CLIFailf("usage: approve --apply <run> (unknown option %s)", k)
		}
		return c.apply(pos[0], "", nil)
	case has(opts, "--check", "--publish", "--dry-run"):
		return 0, stateutil.CLIFail("usage: approve <issue-id> [--check|--publish|--dry-run] (a scope takes --queue, or no option)")
	}
	if k := unknown(opts, "--queue", "--walk"); k != "" {
		return 0, stateutil.CLIFailf("%s (unknown option %s)", usageScope, k)
	}
	return c.walk(pos, opts)
}

// walk queues what waits in a scope and, unless only the queue was asked for, starts the person's CLI on it and applies the rulings.
func (c *command) walk(pos []string, opts map[string][]string) (int, error) {
	scope, scopeArgs, scopeKind := "", "", "project"
	switch {
	case has(opts, "--walk"):
		scope = opts["--walk"][0]
		if len(pos) > 0 || !store.IsIssueID(scope) {
			return 0, stateutil.CLIFail("usage: approve --walk <issue-id> [--queue]")
		}
		scopeArgs, scopeKind = "--walk "+scope, "issue"
	case len(pos) > 0:
		scope, scopeArgs = pos[0], pos[0]
		if store.IsIssueID(scope) {
			return 0, stateutil.CLIFailf("approve: %s is a ticket: use zn approve --walk %s [--queue]", scope, scope)
		}
		if len(pos) > 1 {
			return 0, stateutil.CLIFailf("approve: %s is not a raft or a ticket. Scopes are a raft id (R0050), a tributary name, --walk <issue-id> and none (the folder's project).", scope)
		}
		if store.IsRaftID(scope) {
			scopeKind = "raft"
		} else {
			reg, err := projects.Load(c.env.RepoRoot)
			if err != nil {
				return 0, err
			}
			root, err := c.projectRoot()
			if err != nil {
				return 0, err
			}
			tribs, err := query.ListTributaries(c.env.RepoRoot, reg, root)
			if err != nil {
				return 0, err
			}
			if !slices.Contains(tribs, scope) {
				return 0, stateutil.CLIFailf("approve: unknown tributary %q. Valid tributaries: %s.", scope, strings.Join(tribs, ", "))
			}
			scopeKind = "tributary"
		}
	}
	queueOnly := has(opts, "--queue")
	if !queueOnly {
		if err := c.refuseAgent(scope, strings.TrimSpace("zn approve "+scopeArgs)); err != nil {
			return 0, err
		}
	}
	mainRoot, err := cli.MainRoot(c.ctx, c.env.RepoRoot, c.env.Environ)
	if err != nil {
		return 0, err
	}
	run, g, err := c.writeRunScoped(mainRoot, scope, scopeKind)
	if err != nil {
		return 0, err
	}
	if run == "" {
		c.say("nothing waits for approval in %s (%d still being worked)", scopeText(scope), g.working+g.drafts)
		return 0, nil
	}
	c.printQueue(run, mainRoot, g)
	if queueOnly {
		c.say("In a session, run /z-approve %s; it writes rulings, then the person runs zn approve --apply %s in a terminal.", run, run)
		return 0, nil
	}
	code, err := c.launch(run, mainRoot, scopeArgs, walkTurn(g.rows))
	if err != nil {
		return 0, err
	}
	if code != 0 {
		c.say("claude exited with code %d", code)
		found, err := ReadRun(mainRoot, run)
		if err != nil {
			return 0, stateutil.CLIFailf("approve: %s", err)
		}
		if len(found.Rulings) == 0 {
			c.say("the session wrote no rulings; nothing to apply. zn approve --apply %s applies any written later", run)
			return 0, nil
		}
		if !c.confirm("the session ended with an error; apply the %d rulings it wrote?", len(found.Rulings)) {
			c.say("not applied: zn approve --apply %s applies them later", run)
			return 0, nil
		}
	}
	return c.apply(run, mainRoot, g.rows)
}

func scopeText(scope string) string {
	if scope == "" {
		return "the folder's project"
	}
	return scope
}

// projectRoot is the tracker root an empty scope means: the project of the folder the command was started in, "" for every project.
func (c *command) projectRoot() (string, error) {
	reg, err := projects.Load(c.env.RepoRoot)
	if err != nil {
		return "", err
	}
	root, _, err := cli.ListedRoot(c.env.RepoRoot, c.env.Environ, nil, reg)
	return root, err
}

func digestRowsOf(g *gathered) []DigestRow {
	if g == nil || len(g.digest.Covered) == 0 {
		return nil
	}
	rows := make([]DigestRow, 0, len(g.digest.Covered))
	for _, d := range g.digest.Covered {
		rows = append(rows, DigestRow{ID: d.ID, Rule: d.RuleID, Hash: d.Hash, Title: d.Title})
	}
	return rows
}

// newRun makes the folder of a run for what g holds, and returns its id.
func newRun(root, scope string, g *gathered) (string, error) {
	now := time.Now()
	if err := Prune(root, now, runMaxDays); err != nil {
		return "", stateutil.CLIFailf("approve: %s", err)
	}
	run, err := NewRun(root, now)
	if err != nil {
		return "", stateutil.CLIFailf("approve: %s", err)
	}
	digestRows := digestRowsOf(g)
	brief := RenderBriefWithDigest(run, scopeText(scope), g.entries, g.notes, g.drafts, digestRows)
	if err := WriteRun(root, run, g.rows, brief); err != nil {
		return "", stateutil.CLIFailf("approve: %s", err)
	}
	if len(digestRows) > 0 {
		if err := WriteDigest(root, run, digestRows); err != nil {
			return "", stateutil.CLIFailf("approve: %s", err)
		}
	}
	return run, nil
}

// writeRun gathers what waits in scope and writes its run and the facts the app shows; run is "" when nothing waits, and the facts are
// written all the same, so that the view stops showing what no longer waits.
func (c *command) writeRun(mainRoot, scope string) (run string, g *gathered, err error) {
	scopeKind := "project"
	switch {
	case store.IsRaftID(scope):
		scopeKind = "raft"
	case store.IsIssueID(scope):
		scopeKind = "issue"
	case scope != "":
		scopeKind = "tributary"
	}
	return c.writeRunScoped(mainRoot, scope, scopeKind)
}

func (c *command) writeRunScoped(mainRoot, scope, scopeKind string) (run string, g *gathered, err error) {
	if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
		c.fetchMain()
		_ = stateutil.NewBus(c.env).FetchRemoteChannels(c.ctx, statebus.ChannelStackHold)
		if qr, qerr := newReader(c.ctx, c.env); qerr == nil && qr.needsOriginFetch() {
			_, _, _ = stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin")
		}
	}
	root := ""
	if scopeKind == "project" || scopeKind == "tributary" {
		if root, err = c.projectRoot(); err != nil {
			return "", nil, err
		}
	}
	from, err := newGatherer(c.ctx, c.env, c.opts.SpendTotals)
	if err != nil {
		return "", nil, err
	}
	if g, err = from.gatherScoped(scope, scopeKind, root); err != nil {
		return "", nil, err
	}
	if g.waits > 0 {
		if run, err = newRun(mainRoot, scope, g); err != nil {
			return "", nil, err
		}
	}
	c.writeFacts(mainRoot, run, scope, g)
	c.themesAfter(mainRoot, from.top)
	return run, g, nil
}

// fetchMain brings origin/main up to date, best effort: without the network the last known one is judged.
func (c *command) fetchMain() {
	_, _, _ = stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin", "main")
}

func factsOf(run, scope string, g *gathered, qs []livefacts.QuestionEntry, projs []string) livefacts.ApprovalFacts {
	return livefacts.BuildApprovals(livefacts.ApprovalInput{
		At: time.Now().Unix(), Run: run, Scope: scope, Themes: g.themes, Entries: g.facts, Questions: qs, Projects: projs,
	})
}

// writeFacts writes what the app's Approvals view reads and wakes its listeners. When it cannot, the earlier file is removed, so that the
// view never shows old facts as current; the queue stands without it.
func (c *command) writeFacts(mainRoot, run, scope string, g *gathered) {
	dir := livefacts.LiveDir(mainRoot, c.env.Environ)
	if dir == "" {
		return
	}
	qs, projs := collectQuestions(mainRoot)
	err := livefacts.WriteApprovals(dir, factsOf(run, scope, g, qs, projs))
	if err == nil {
		stateutil.LiveFactsPoke(c.ctx, c.env, "approvals")
		return
	}
	if rerr := os.Remove(filepath.Join(dir, livefacts.FactsFile)); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
		err = errors.Join(err, rerr)
	}
	c.warn("approval facts not written (%s): the app's Approvals view shows none until zn approve --queue succeeds", firstLine(err))
}

// themesAfter makes the themes facts again in the main checkout: they carry the counts of the queue just written. It fails nothing.
func (c *command) themesAfter(mainRoot, top string) {
	if top != mainRoot {
		return
	}
	if err := board.RefreshThemesAndUnits(c.ctx, c.env, mainRoot); err != nil {
		c.warn("warning: theme facts not refreshed (%s)", firstLine(err))
	}
}

func firstLine(err error) string {
	line, _, _ := strings.Cut(strings.TrimSpace(err.Error()), "\n")
	return line
}

// RefreshAll writes the approval facts of every project of the checkout at root, without fetching, and reports whether it wrote: facts
// that list the same tickets with the same contracts stay as they are.
func RefreshAll(ctx context.Context, env guardutil.Env, root string) (bool, error) {
	env = env.Normalized()
	if env.Environ == nil {
		env.Environ = os.Environ()
	}
	env.RepoRoot = root
	dir := livefacts.LiveDir(root, env.Environ)
	if dir == "" {
		return false, nil
	}
	from, err := newGatherer(ctx, env, nil)
	if err != nil {
		return false, err
	}
	from.anyPlace = true
	g, err := from.gather("", "")
	if err != nil {
		return false, err
	}
	qs, projs := collectQuestions(root)
	facts := factsOf("", "", g, qs, projs)
	if prior, priorQ, ok := livefacts.PriorApprovalState(filepath.Join(dir, livefacts.FactsFile)); ok && samePairs(prior, livefacts.ApprovalPairs(facts)) && sameQKeys(priorQ, livefacts.QuestionKeys(facts)) {
		return false, nil
	}
	if _, err := livefacts.EncodeApprovals(facts); err != nil {
		return false, err // before a run folder is made or the facts are touched
	}
	if g.waits > 0 || hasUnansweredQuestion(qs) {
		if g.waits > 0 {
			if facts.Run, err = newRun(root, "", g); err != nil {
				return false, err
			}
		}
	}
	if err := livefacts.WriteApprovals(dir, facts); err != nil {
		return false, err
	}
	stateutil.LiveFactsPoke(ctx, env, "approvals")
	return true, nil
}

// Refresh is RefreshAll for a caller that only has to know whether it failed (board.Deps).
func Refresh(ctx context.Context, env guardutil.Env, root string) error {
	_, err := RefreshAll(ctx, env, root)
	return err
}

func samePairs(a, b []livefacts.ApprovalPair) bool {
	if len(a) != len(b) {
		return false
	}
	for n := range a {
		if a[n] != b[n] {
			return false
		}
	}
	return true
}

func (c *command) printQueue(run, root string, g *gathered) {
	c.say("approval run %s: %d waiting for the owner, %d still being worked", run, g.waits, g.working+g.drafts)
	for _, line := range raftCheckpointLines(run, g.entries) {
		c.say("  %s", line)
	}
	if len(g.digest.Covered) > 0 {
		c.say("  digest (%d low-risk tickets; 1 ruling: zn approve --ruling %s digest approve):", len(g.digest.Covered), run)
		for _, d := range g.digest.Covered {
			c.say("    - %s %s [rule=%s]", d.ID, d.Title, d.RuleID)
		}
		if len(g.digest.Individual) > 0 {
			c.say("  one-at-a-time (%d tickets):", len(g.digest.Individual))
			for i, d := range g.digest.Individual {
				tag := "[high-risk]"
				if len(d.Reasons) > 0 {
					tag = "[notable: " + strings.Join(d.Reasons, ", ") + "]"
				}
				c.say("    %d. %s %s: %s %s", i+1, d.ID, d.Title, d.Why, tag)
			}
		}
		c.say("brief: %s", filepath.Join(RunDir(root, run), BriefFile))
		return
	}
	n := 0
	for at, row := range g.rows {
		if row.State == "waits" {
			n++
			c.say("  %d. %s %s: %s", n, row.ID, g.entries[at].Title, row.Why)
		}
	}
	c.say("brief: %s", filepath.Join(RunDir(root, run), BriefFile))
}

// ruling writes one row in a run's rulings. It records no approval.
func (c *command) ruling(pos []string, opts map[string][]string) error {
	run := opts["--ruling"][0]
	if cli.EnvLookup(c.env.Environ, "ZN_DISPATCH") != "" {
		return stateutil.CLIFailf("%s: --ruling is refused while ZN_DISPATCH is set: only a person's session writes a ruling.", run)
	}
	if k := unknown(opts, "--ruling", "--stage", "--guess", "--note", "--lesson", "--ask", "--into", "--taste"); k != "" {
		return stateutil.CLIFailf("%s (unknown option %s)", usageRuling, k)
	}
	if len(pos) != 2 || pos[1] != "approve" && pos[1] != "change" {
		return stateutil.CLIFail(usageRuling)
	}
	hasTaste := len(opts["--taste"]) > 0
	tasteText := ""
	if hasTaste {
		tasteText = Cell(opts["--taste"][len(opts["--taste"])-1])
		if tasteText == "" || tasteText == "-" {
			return stateutil.CLIFail("approve --ruling: --taste needs the rule, in one line of the owner's words")
		}
	}
	root, err := cli.MainRoot(c.ctx, c.env.RepoRoot, c.env.Environ)
	if err != nil {
		return err
	}
	candPath := ""
	if hasTaste {
		candPath = taste.CandidatesPath(root)
		if err := taste.CheckCandidatesPath(candPath); err != nil {
			return stateutil.CLIFailf("approve --ruling: %s is not a regular file: nothing is written", candPath)
		}
	}
	value := func(name string) string {
		if got := opts[name]; len(got) > 0 {
			return Cell(got[len(got)-1])
		}
		return "-"
	}
	r := Ruling{
		Ticket: pos[0], Guess: value("--guess"), Action: pos[1], Stage: value("--stage"),
		Note: value("--note"), Lesson: value("--lesson"), Ask: value("--ask"), Into: value("--into"),
	}
	if r.Guess == "none" {
		r.Guess = "-"
	}
	if r.Action == "approve" && (r.Note != "-" || r.Lesson != "-" || r.Ask != "-" || r.Into != "-") {
		return stateutil.CLIFailf("%s: an approval takes no --note, --lesson, --ask or --into; the owner approves, nothing else", r.Ticket)
	}
	unitOf := c.buildUnitOf()
	if refused := AddRulingWithUnits(root, run, r, unitOf); refused != "" {
		return stateutil.CLIFailf("approve --ruling: %s", refused)
	}
	guess := ""
	if r.Guess != "-" {
		guess = " " + r.Guess
	}
	c.say("ruling written for %s in %s: %s%s. Nothing is recorded until the person runs zn approve --apply %s.", r.Ticket, run, r.Action, guess, run)
	if hasTaste {
		date := time.Now().UTC().Format("2006-01-02")
		line := taste.CandidateLine(date, taste.RulingRef(r.Ticket, r.Guess, run), tasteText)
		if err := taste.AppendCandidate(candPath, line); err != nil {
			return stateutil.CLIFailf("approve --ruling: the ruling is written, but its taste candidate is not (%v): add this line to %s by hand: %s", err, candPath, line)
		}
		c.say("taste candidate added to %s: %s", candPath, line)
	}
	return nil
}

// walkTurn is the turn (f0661) of a walkthrough: the lowest number among the tickets it walks, 0 for none (a raft's turn
// for a run of one raft's members, an issue's own for --walk <issue>).
func walkTurn(rows []QueueRow) int {
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	return guardutil.TurnOf("R", ids)
}

// walkModel is the model that walks the owner through a run, and why there is none. where names the table that says so.
func (c *command) walkModel(turn int) (spec *guardutil.Spec, where, reason string) {
	where = "[roles.approve]"
	layers, err := guardutil.WalkLayers(c.env.RepoRoot, ".")
	if err != nil {
		return nil, where, err.Error()
	}
	cfg, err := guardutil.Config(layers)
	if err != nil {
		return nil, where, err.Error()
	}
	if !cfg.Legacy {
		where = "[activities.approve]"
	}
	name, problem, err := guardutil.CLIFor(layers, "approve", "", cli.EnvLookup(c.env.Environ, "ZN_CLI"), "approve")
	if err != nil {
		return nil, where, err.Error()
	}
	if name == "" {
		return nil, where, problem
	}
	spec, why, rerr := guardutil.ResolveActivityAt(layers, name, "approve", "normal", "", "", turn)
	if rerr != nil {
		return nil, where, rerr.Error()
	}
	if spec != nil {
		return spec, where, ""
	}
	reason, err = guardutil.Refusal(layers, name, "approve", "normal", why)
	if err != nil {
		reason = err.Error()
	}
	return nil, where, reason
}

// launch starts the owner's CLI on the run, at the terminal, and returns its exit code.
func (c *command) launch(run, root, scopeArgs string, turn int) (int, error) {
	help := fmt.Sprintf("The run is written: %s --queue prints it, and /z-approve %s in a session walks it; then zn approve --apply %s.",
		strings.TrimSpace("zn approve "+scopeArgs), run, run)
	spec, where, reason := c.walkModel(turn)
	if spec == nil {
		return 0, stateutil.CLIFailf("approve: .models.toml names no usable %s (%s). %s", where, reason, help)
	}
	if spec.CLI != "claude" {
		return 0, stateutil.CLIFailf("approve: the walkthrough is started interactively only on claude, and %s names %s. %s", where, spec.CLI, help)
	}
	if _, err := stateutil.LookPathInEnv("claude", root, c.env.Environ); err != nil {
		return 0, stateutil.CLIFailf("approve: claude is not on PATH. %s", help)
	}
	opening := fmt.Sprintf("Use the z-approve skill for approval run %s. The brief is %s: read it first, then walk me through the tickets.",
		run, filepath.Join(RunDir(root, run), BriefFile))
	c.say("starting claude (%s) on run %s; exit it when the walk is done, and the command asks you to confirm each ruling", spec.Model, run)
	return c.opts.LaunchCLI(c.ctx, root, spec.Model, opening, run), nil
}

// launchClaude runs claude at the terminal with an environment of its own: nothing it sets comes back to this process, which records.
func (c *command) launchClaude(ctx context.Context, root, model, opening, run string) int {
	fail := func(err error) int {
		c.warn("approve: claude could not start: %v", err)
		return 1
	}
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return fail(err)
	}
	defer func() { _ = tty.Close() }() // opened to read: nothing can be lost
	environ := stateutil.WithEnvOverride(c.env.Environ, "ZN_APPROVE_SESSION", run)
	cmd, err := stateutil.CommandInEnv(ctx, root, environ, "claude", "--model", model, opening)
	if err != nil {
		return fail(err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, c.env.Stdout, c.env.Stderr
	// a Ctrl-C at the terminal is the session's to handle; this process still has its rulings to apply
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return max(exit.ExitCode(), 1)
	}
	if err != nil {
		return fail(err)
	}
	return 0
}
