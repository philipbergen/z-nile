package work

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/kzone"
	"znile/internal/modelstep"
	"znile/internal/projects"
	"znile/internal/questions"
	"znile/internal/store"
	"znile/internal/workprofile"
)

const usage = "[--prefer <model-or-family>] [<R-id>|<issue-id>|<tributary>] | next [--fresh] [--released <n>] [--gave <unit>] [--one] [--prefer <model-or-family>] [<R-id>|<issue-id>|<tributary>] | fanout [--dry-run] [--json] [--fresh] [--concurrency <n>] [--max-waves <n>] | graph <R-id> | queue | status [--fresh]"

var digitsRe = regexp.MustCompile(`^\d+$`)

// command is one `zn work` run.
type command struct {
	ctx  context.Context
	env  guardutil.Env
	pos  []string
	opts map[string][]string
}

type exitError struct {
	code int
	msg  string
}

// Error implements the error interface.
func (e exitError) Error() string { return e.msg }

// Run prints what a worker session is to do: the z-work skill, its next action, the queue, who holds what or a raft's graph.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := run(ctx, e, args); err != nil {
		var ee exitError
		if errors.As(err, &ee) {
			if ee.msg != "" {
				fmt.Fprintln(e.Stderr, ee.msg)
			}
			return ee.code
		}
		return stateutil.WriteErr(e.Stderr, "work", err)
	}
	return 0
}

func run(ctx context.Context, env guardutil.Env, args []string) error {
	c := &command{ctx: ctx, env: env}
	valued := map[string]bool{
		"--json":        false,
		"--fresh":       false,
		"--dry-run":     false,
		"--back":        false,
		"--once":        false,
		"--concurrency": true,
		"--max-waves":   true,
		"--cli":         true,
		"--prefer":      true,
		"--timeout":     true,
		"--max":         true,
		"--for":         true,
	}
	c.pos, c.opts = cli.ParseFlags(args, valued)
	for _, option := range sortedKeys(c.opts) {
		if !slices.Contains([]string{"--released", "--one", "--gave", "--ui", "--fresh", "--optimistic", "--dry-run", "--json", "--concurrency", "--max-waves", "--cli", "--prefer", "--back", "--timeout", "--once", "--max", "--for"}, option) {
			return stateutil.CLIFailf("usage: work %s (unknown option %s)", usage, option)
		}
	}
	released := 0
	if raw := c.opts["--released"]; raw != nil {
		n, err := strconv.Atoi(raw[0])
		if err != nil || !digitsRe.MatchString(raw[0]) {
			return stateutil.CLIFail("usage: work next --released <n>")
		}
		released = n
	}
	sub := ""
	if len(c.pos) > 0 {
		sub = c.pos[0]
	}
	switch sub {
	case "fanout":
		return c.fanout()
	case "queue":
		return c.queue()
	case "status":
		return c.status()
	case "graph":
		return c.graph()
	case "next":
		return c.next(released)
	case "release":
		return c.release()
	case "wait":
		return c.waitCmd()
	case "run":
		return c.runLoop()
	}
	return c.start(sub)
}

// allowOnly reports whether every flag given on the command line is in allowed.
func (c *command) allowOnly(allowed ...string) bool {
	for option := range c.opts {
		if !slices.Contains(allowed, option) {
			return false
		}
	}
	return true
}

// has says whether one of the options was given.
func (c *command) has(options ...string) bool {
	return slices.ContainsFunc(options, func(o string) bool { return c.opts[o] != nil })
}

func (c *command) print(lines ...string) {
	for _, line := range lines {
		fmt.Fprintln(c.env.Stdout, line)
	}
}

// scope is the tracker root of the project folder ./zn was run from, "" for every project.
func (c *command) scope() (string, error) {
	here := cli.HereDir(c.env.RepoRoot, c.env.Environ)
	if here == "" {
		return "", nil
	}
	reg, err := projects.Load(c.env.RepoRoot)
	if err != nil {
		return "", err
	}
	p, _ := reg.InDir(here)
	return p.Root, nil
}

// theme returns word when it names a tributary of the project the folder holds, or of every project; any other word is refused.
func (c *command) theme(word string) (string, error) {
	scope, err := c.scope()
	if err != nil {
		return "", err
	}
	reg, err := projects.Load(c.env.RepoRoot)
	if err != nil {
		return "", err
	}
	listed, err := query.ListTributaries(c.env.RepoRoot, reg, scope)
	if err != nil {
		return "", err
	}
	names := slices.DeleteFunc(listed, func(name string) bool { return name == query.TributaryEarlier })
	if word == query.TributaryEarlier {
		return "", stateutil.CLIFailf("work: %s holds only finished units, so there is nothing to work in it; tributaries: %s", word, strings.Join(names, ", "))
	}
	if !slices.Contains(names, word) {
		return "", stateutil.CLIFailf("work: %s is not a raft, a ticket or a tributary here; tributaries: %s", word, strings.Join(names, ", "))
	}
	return word, nil
}

// collect fetches main, best effort (and refs/zn/state/*), and reads the facts.
func (c *command) collect(asked string) (Input, error) {
	fresh := c.has("--fresh")
	if !fresh {
		if in, ok := CollectHot(c.ctx, c.env, asked); ok {
			return in, nil
		}
	}
	if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
		_, _, _, _ = cli.GitRun(c.ctx, c.env.RepoRoot, c.env.Environ, "fetch", "--quiet", "origin", "main")
		if err := stateutil.FetchAllBus(c.ctx, c.env.RepoRoot, c.env.Environ, fresh); err != nil && fresh {
			return Input{}, err
		}
	}
	return Collect(c.ctx, c.env, asked)
}

// collectWith fetches origin/main and refs/zn/state/* only when fetch is true, and reads the facts.
func (c *command) collectWith(asked string, fetch bool) (Input, error) {
	if !fetch {
		if in, ok := CollectHot(c.ctx, c.env, asked); ok {
			return in, nil
		}
		return Collect(c.ctx, c.env, asked)
	}
	if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
		_, _, _, _ = cli.GitRun(c.ctx, c.env.RepoRoot, c.env.Environ, "fetch", "--quiet", "origin", "main")
		if err := stateutil.FetchAllBus(c.ctx, c.env.RepoRoot, c.env.Environ, true); err != nil {
			return Input{}, err
		}
	}
	return Collect(c.ctx, c.env, asked)
}

// collectForExec fetches origin/main and refs/zn/state/* for execution mode, bypassing CollectHot on wave > 0.
func (c *command) collectForExec(asked string, bypassHot, strictFetch bool) (Input, error) {
	if !bypassHot && !strictFetch {
		if in, ok := CollectHot(c.ctx, c.env, asked); ok {
			return in, nil
		}
	}
	if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
		_, _, _, _ = cli.GitRun(c.ctx, c.env.RepoRoot, c.env.Environ, "fetch", "--quiet", "origin", "main")
		if err := stateutil.FetchAllBus(c.ctx, c.env.RepoRoot, c.env.Environ, strictFetch); err != nil && strictFetch {
			return Input{}, err
		}
	}
	return Collect(c.ctx, c.env, asked)
}

func parsePositiveIntFlag(raw []string, name string) (int, error) {
	if raw == nil {
		return 0, nil
	}
	if len(raw) != 1 || !digitsRe.MatchString(raw[0]) {
		return 0, stateutil.CLIFailf("%s must be a positive integer", name)
	}
	n, err := strconv.Atoi(raw[0])
	if err != nil || n < 1 {
		return 0, stateutil.CLIFailf("%s must be a positive integer", name)
	}
	return n, nil
}

func readOriginDoc(ctx context.Context, env guardutil.Env, docPath string) string {
	if docPath == "" {
		return ""
	}
	if out, _, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, "show", originMain+":"+docPath); err == nil && code == 0 {
		return out
	}
	if out, _, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, "show", "HEAD:"+docPath); err == nil && code == 0 {
		return out
	}
	return ""
}

func latestRulingCommitUnix(ctx context.Context, env guardutil.Env, docPath string) int64 {
	if docPath == "" {
		return 0
	}
	out, _, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, "log", "-n", "20", "--format=ZN_COMMIT %ct", "-p", originMain, "--", docPath)
	if err != nil || code != 0 {
		out, _, code, err = cli.GitRun(ctx, env.RepoRoot, env.Environ, "log", "-n", "20", "--format=ZN_COMMIT %ct", "-p", "HEAD", "--", docPath)
		if err != nil || code != 0 {
			return 0
		}
	}
	return questions.LatestRulingCommitUnix(out)
}

func activeDispatchQuestionPath(ctx context.Context, env guardutil.Env, mainRoot, id, docPath string) string {
	if mainRoot == "" || id == "" {
		return ""
	}
	paths := questions.DispatchQuestionPaths(filepath.Join(spendutil.DispatchHomeAt(mainRoot), id))
	if len(paths) == 0 {
		return ""
	}
	if docPath != "" {
		if docText := readOriginDoc(ctx, env, docPath); docText != "" && questions.AllOpenHumanRuled(docText) {
			return ""
		}
	}
	var rulingTS int64
	rulingChecked := false
	for _, full := range paths {
		rel := filepath.ToSlash(full)
		if r, err := filepath.Rel(mainRoot, full); err == nil {
			rel = filepath.ToSlash(r)
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			return rel
		}
		if questions.IsInlineRuled(string(raw)) {
			continue
		}
		if docPath != "" {
			if !rulingChecked {
				rulingTS = latestRulingCommitUnix(ctx, env, docPath)
				rulingChecked = true
			}
			if rulingTS > 0 {
				if st, serr := os.Stat(full); serr == nil && st.ModTime().Unix() < rulingTS {
					continue
				}
			}
		}
		return rel
	}
	return ""
}

func isDispatchQuestionPath(mainRoot, qPath string) bool {
	if mainRoot == "" || qPath == "" {
		return false
	}
	dispAbs := spendutil.DispatchHomeAt(mainRoot)
	if strings.HasPrefix(qPath, filepath.ToSlash(dispAbs)+"/") {
		return true
	}
	if rel, err := filepath.Rel(mainRoot, dispAbs); err == nil {
		return strings.HasPrefix(qPath, filepath.ToSlash(rel)+"/")
	}
	return false
}

func filterFanoutInput(ctx context.Context, env guardutil.Env, mainRoot string, in *Input) {
	if in == nil {
		return
	}
	keptRafts := make([]RaftFact, 0, len(in.Rafts))
	for _, r := range in.Rafts {
		if isEmptyBacklogRaft(r) {
			continue
		}
		keptRafts = append(keptRafts, r)
	}
	in.Rafts = keptRafts
	if mainRoot == "" {
		return
	}
	for i := range in.Issues {
		iss := &in.Issues[i]
		if iss.Status == "closed" || !iss.Questions || !isDispatchQuestionPath(mainRoot, iss.QuestionsPath) {
			continue
		}
		if active := activeDispatchQuestionPath(ctx, env, mainRoot, iss.ID, iss.DocPath); active != "" {
			iss.Questions = true
			iss.QuestionsPath = active
		} else {
			iss.Questions = false
			iss.QuestionsPath = ""
		}
	}
	for i := range in.Rafts {
		rf := &in.Rafts[i]
		if rf.Where == "done" || !rf.Questions || !isDispatchQuestionPath(mainRoot, rf.QuestionsPath) {
			continue
		}
		if active := activeDispatchQuestionPath(ctx, env, mainRoot, rf.ID, rf.DocPath); active != "" {
			rf.Questions = true
			rf.QuestionsPath = active
		} else {
			rf.Questions = false
			rf.QuestionsPath = ""
		}
	}
}

func (c *command) fanout() error {
	if len(c.pos) != 1 || !c.allowOnly("--dry-run", "--json", "--fresh", "--concurrency", "--max-waves") {
		return stateutil.CLIFail("usage: zn work fanout [--dry-run] [--json] [--fresh] [--concurrency <n>] [--max-waves <n>]")
	}
	conc, err := parsePositiveIntFlag(c.opts["--concurrency"], "--concurrency")
	if err != nil {
		return err
	}
	maxWaves, err := parsePositiveIntFlag(c.opts["--max-waves"], "--max-waves")
	if err != nil {
		return err
	}
	reg, err := projects.Load(c.env.RepoRoot)
	if err != nil {
		return err
	}
	homes := make([]string, 0, len(reg.Projects))
	for _, p := range reg.Projects {
		homes = append(homes, p.Home)
	}
	homeOf := func(root string) string {
		if p, ok := reg.ProjectOf(root); ok {
			return p.Home
		}
		return defaultHomeOf(root)
	}
	mainRoot, _ := cli.MainRoot(c.ctx, c.env.RepoRoot, c.env.Environ)
	dispatchHome := ""
	if mainRoot != "" {
		dispatchHome = spendutil.DispatchHomeAt(mainRoot)
	}
	prepare := func(ctx context.Context, fetchFn func() (Input, error)) (Input, []string, error) {
		in, cerr := fetchFn()
		if cerr != nil {
			return Input{}, nil, cerr
		}
		if in.Scope, cerr = c.scope(); cerr != nil {
			return Input{}, nil, cerr
		}
		if mainRoot != "" {
			in.Rafts = ApplyDispatchOutcomes(in.Rafts, board.ReadDispatch(mainRoot))
		}
		filterFanoutInput(ctx, c.env, mainRoot, &in)
		if view := board.Slim(stateutil.LiveSnapshot(ctx, c.env)); view != nil {
			if in.Claims == nil {
				in.Claims = make(map[string]string, len(view.Claims))
			}
			for _, cl := range view.Claims {
				if cl.Unit != "" {
					in.Claims[cl.Unit] = cmp.Or(cl.Worker, "claimed")
				}
			}
		}
		var activeHeld []string
		if dispatchHome != "" {
			for _, r := range in.Rafts {
				if r.Where == "done" {
					continue
				}
				if modelstep.LockHeld(filepath.Join(dispatchHome, r.ID, "lock")) {
					activeHeld = append(activeHeld, r.ID)
				}
			}
			for _, i := range in.Issues {
				if i.Status == "closed" {
					continue
				}
				if modelstep.LockHeld(filepath.Join(dispatchHome, i.ID, "lock")) {
					activeHeld = append(activeHeld, i.ID)
				}
			}
		}
		w := newWorker(ctx, c.env)
		can, why := w.capability()
		if w.consentErr != nil {
			return Input{}, nil, exitError{code: 2, msg: "work: " + w.consentErr.Error()}
		}
		if why != "" && c.env.Stderr != nil {
			fmt.Fprintln(c.env.Stderr, why)
		}
		in.Capable = can
		return in, activeHeld, nil
	}
	opts := FanoutOpts{
		MaxConcurrency: conc,
		Isolated:       map[string]string{},
		Homes:          homes,
		HomeOf:         homeOf,
	}
	if c.has("--dry-run") {
		in, activeHeld, perr := prepare(c.ctx, func() (Input, error) {
			return c.collectWith("", c.has("--fresh"))
		})
		if perr != nil {
			return perr
		}
		opts.ActiveHeld = activeHeld
		plan := PlanFanout(in, opts)
		if c.has("--json") {
			raw, merr := json.MarshalIndent(plan, "", "  ")
			if merr != nil {
				return merr
			}
			fmt.Fprintln(c.env.Stdout, string(raw))
			return nil
		}
		fmt.Fprint(c.env.Stdout, FormatFanoutPlan(plan))
		return nil
	}
	znExe := ResolveZNExecutable(mainRoot)
	childDir := cmp.Or(mainRoot, c.env.RepoRoot)
	execFn := func(ctx context.Context, argv []string) (int, string) {
		if len(argv) == 0 {
			return 1, "empty command"
		}
		exe := argv[0]
		if exe == "zn" {
			exe = znExe
		}
		cmd := exec.CommandContext(ctx, exe, argv[1:]...)
		cmd.Dir = childDir
		cmd.Env = c.env.Environ
		out, cerr := cmd.CombinedOutput()
		if cerr == nil {
			return 0, string(out)
		}
		if ee, ok := cerr.(*exec.ExitError); ok {
			return ee.ExitCode(), string(out)
		}
		return 1, cerr.Error() + "\n" + string(out)
	}
	waveIdx := 0
	collectFn := func(ctx context.Context) (Input, error) {
		bypassHot := waveIdx > 0
		waveIdx++
		strictFetch := c.has("--fresh")
		in, activeHeld, perr := prepare(ctx, func() (Input, error) {
			return c.collectForExec("", bypassHot, strictFetch)
		})
		if perr != nil {
			return Input{}, perr
		}
		if len(activeHeld) > 0 {
			if in.Claims == nil {
				in.Claims = make(map[string]string, len(activeHeld))
			}
			for _, id := range activeHeld {
				if _, ok := in.Claims[id]; !ok {
					in.Claims[id] = "active dispatch lock"
				}
			}
		}
		return in, nil
	}
	res, err := RunFanoutLoop(c.ctx, collectFn, execFn, defaultStageProbe(mainRoot), opts, maxWaves)
	if err != nil {
		return err
	}
	if c.has("--json") {
		raw, merr := json.MarshalIndent(res, "", "  ")
		if merr != nil {
			return merr
		}
		fmt.Fprintln(c.env.Stdout, string(raw))
	} else {
		fmt.Fprint(c.env.Stdout, FormatFanoutResult(res))
	}
	if res.GlobalStop != "" {
		return stateutil.CLIFailf("fanout stopped globally: %s", res.GlobalStop)
	}
	return nil
}

func (c *command) queue() error {
	if len(c.pos) != 1 || !c.allowOnly("--fresh") {
		return stateutil.CLIFail("usage: zn work queue")
	}
	in, err := c.collect("")
	if err != nil {
		return err
	}
	if in.Scope, err = c.scope(); err != nil {
		return err
	}
	c.print(Queue(in)...)
	return nil
}

func (c *command) status() error {
	if len(c.pos) != 1 || !c.allowOnly("--fresh") {
		return stateutil.CLIFail("usage: zn work status")
	}
	in, err := c.collect("")
	if err != nil {
		return err
	}
	scope, err := c.scope()
	if err != nil {
		return err
	}
	rafts := Kept(in.Rafts, scope)
	if mainRoot, merr := cli.MainRoot(c.ctx, c.env.RepoRoot, c.env.Environ); merr == nil {
		rafts = ApplyDispatchOutcomes(rafts, board.ReadDispatch(mainRoot))
	}
	lines := Status(rafts)
	if len(lines) == 0 {
		lines = []string{"nobody holds a raft"}
	}
	c.print(lines...)
	// the live layer's workers, when its daemon answers: a read, so it never starts one
	view := board.Slim(stateutil.LiveSnapshot(c.ctx, c.env))
	if view == nil || len(view.Workers) == 0 {
		return nil
	}
	c.print(view.WorkerLines()...)
	c.print(newWorker(c.ctx, c.env).waitingLines(rafts, view.Workers)...)
	c.print(view.HeldLines("", true)...)
	return nil
}

func (c *command) graph() error {
	if len(c.pos) != 2 || !c.allowOnly("--fresh") || !store.IsRaftID(c.pos[1]) {
		return stateutil.CLIFail("usage: zn work graph <R-id>")
	}
	return c.printGraph(c.pos[1])
}

func (c *command) printGraph(raft string) error {
	in, err := c.collect("")
	if err != nil {
		return err
	}
	c.print(GraphOf(in, raft, nil))
	return nil
}

func (c *command) next(released int) error {
	if len(c.pos) > 2 || !c.allowOnly("--fresh", "--released", "--gave", "--one", "--optimistic", "--cli", "--prefer") {
		return stateutil.CLIFail("usage: zn work next [--fresh] [--released <n>] [--one] [--prefer <model-or-family>] [<R-id>|<issue-id>|<tributary>]")
	}
	asked, theme := "", ""
	if len(c.pos) == 2 {
		asked = c.pos[1]
		if !store.IsRaftID(asked) && !store.IsIssueID(asked) {
			if c.has("--one") {
				return stateutil.CLIFail("usage: zn work next --one [<R-id>|<issue-id>]")
			}
			named, err := c.theme(asked)
			if err != nil {
				return err
			}
			asked, theme = "", named
		}
	}
	if c.has("--optimistic") && theme == "" {
		return stateutil.CLIFail("--optimistic requires an explicit tributary name: zn work next <tributary> --optimistic")
	}
	in, err := c.collect(asked)
	if err != nil {
		return err
	}
	if in.Scope, err = c.scope(); err != nil {
		return err
	}
	if theme != "" {
		if _, err := lookupPlan(in, theme); err != nil {
			return err
		}
	}
	in.Tributary, in.Released, in.Optimistic = theme, released, c.has("--optimistic")
	if gave := c.opts["--gave"]; gave != nil {
		in.GivenBack = gave[0]
	}
	workerEnv := c.env
	cliVal, ok := parseCLIFlag(c.opts["--cli"], false)
	if !ok {
		return stateutil.CLIFail("usage: zn work next [--fresh] [--released <n>] [--one] [--cli <name>] [<R-id>|<issue-id>|<tributary>]")
	}
	if cliVal == "none" {
		in.MechanicalOnly = true
	} else if cliVal != "" {
		workerEnv.Environ = stateutil.WithEnvOverride(workerEnv.Environ, "ZN_CLI", cliVal)
	}
	prefer, err := parsePrefer(c.opts["--prefer"], workerEnv.Environ)
	if err != nil {
		return err
	}
	if prefer != "" {
		workerEnv.Environ = stateutil.WithEnvOverride(workerEnv.Environ, "ZN_PREFER", prefer)
	}
	// a named raft is walked with its dependencies, unless --one asks for its own next action; the dispatcher runs one raft at a time
	in.One = c.has("--one") || cli.EnvLookup(c.env.Environ, "ZN_DISPATCH") != ""
	w := newWorker(c.ctx, workerEnv)
	w.explicitCLI = cliVal != "" && cliVal != "none"
	d := w.decide(c.ctx, in)
	if w.consentErr != nil {
		return exitError{code: 2, msg: "work: " + w.consentErr.Error()}
	}
	if d.CLIGap && isHeadlessWork(c.env) {
		return exitError{code: 1, msg: d.Why}
	}
	if err := c.carry(in, d, asked); err != nil {
		return err
	}
	reg, err := projects.Load(c.env.RepoRoot)
	if err != nil {
		return err
	}
	c.print(Report(in, d, &reg))
	if d.CLIGap {
		for _, gap := range d.Gaps {
			c.print(guardutil.FormatGapPrompt(gap))
		}
	}
	if d.Owed != nil {
		if ks := kzone.Read(c.ctx, c.env.Environ, c.env.RepoRoot); ks.Available {
			fmt.Fprintln(c.env.Stderr, kzone.FormatLine(ks))
		}
	}
	return nil
}

func isHeadlessWork(env guardutil.Env) bool {
	if cli.EnvLookup(env.Environ, "ZN_DISPATCH") != "" || cli.EnvLookup(env.Environ, "ZN_HEADLESS") != "" {
		return true
	}
	if env.IsTTY() {
		return false
	}
	for _, pair := range guardutil.SessionVars {
		if cli.EnvLookup(env.Environ, pair[0]) != "" {
			return false
		}
	}
	return true
}

// carry records who carries what, so another session of this person does not resume it unnamed.
func (c *command) carry(in Input, d Decision, asked string) error {
	if in.Session == "" {
		return nil
	}
	mainRoot, err := cli.MainRoot(c.ctx, c.env.RepoRoot, c.env.Environ)
	if err != nil {
		return err
	}
	item := cmp.Or(d.Raft, d.Ticket)
	idle := slices.Contains([]string{"end", "wait", "none"}, d.Action)
	if asked != "" {
		return carry(mainRoot, cmp.Or(item, asked), in.Session, !idle)
	}
	if item != "" && !idle && d.Action != "release" {
		return carry(mainRoot, item, in.Session, true)
	}
	return nil
}

// start registers the session as a worker and prints the skill it follows, with what it was started for.
func (c *command) start(sub string) error {
	if !c.allowOnly("--ui", "--prefer") || len(c.pos) > 1 {
		return stateutil.CLIFail("usage: zn work " + usage)
	}
	workerEnv := c.env
	prefer, err := parsePrefer(c.opts["--prefer"], workerEnv.Environ)
	if err != nil {
		return err
	}
	if prefer != "" {
		workerEnv.Environ = stateutil.WithEnvOverride(workerEnv.Environ, "ZN_PREFER", prefer)
	}
	isID := store.IsRaftID(sub) || store.IsIssueID(sub)
	if sub != "" && !isID {
		if _, err := c.theme(sub); err != nil {
			return err
		}
	}
	// the app itself is opened by the front door, which says so
	if c.has("--ui") && cli.EnvLookup(c.env.Environ, "ZN_WORK_UI_OPENED") != "1" && cli.EnvLookup(c.env.Environ, "ZN_LIVE") == "off" {
		fmt.Fprintln(c.env.Stderr, "zn work --ui: live UI disabled (ZN_LIVE=off)")
	}
	w := newWorker(c.ctx, workerEnv)
	w.register(c.ctx) // silent, best effort
	if prefer != "" {
		w.reportPrefer()
	}
	if profile, _ := workprofile.RawFromEnv(c.env.Environ); profile != "" {
		c.print("Work profile: " + profile)
	}
	text, err := skillText(c.env)
	if err != nil {
		return err
	}
	fmt.Fprint(c.env.Stdout, skillBody(text))
	if prefer != "" {
		c.print(fmt.Sprintf("This session's preferred model order is %s. Pass --prefer %s to every zn work next (or set ZN_PREFER=%s).", prefer, prefer, prefer))
	}
	switch {
	case sub == "":
	case !isID:
		c.print(fmt.Sprintf("This session's theme is the tributary %s. Pass it to every zn work next: zn work next %s.", sub, sub))
	case store.IsRaftID(sub):
		c.print(fmt.Sprintf("This session's raft is %s. Pass it to every zn work next.", sub))
		return c.printGraph(sub)
	default:
		c.print(fmt.Sprintf("This session's issue is %s. Pass it to every zn work next.", sub))
	}
	return nil
}

// parsePrefer validates --prefer (overriding ZN_PREFER) or ZN_PREFER against guardutil.IsModelID.
func parsePrefer(raw []string, environ []string) (string, error) {
	if raw != nil {
		if len(raw) != 1 {
			return "", stateutil.CLIFail("--prefer accepts a single model or family id (matching IsModelID)")
		}
		val := strings.TrimSpace(raw[0])
		if val == "" || !guardutil.IsModelID(val) {
			return "", stateutil.CLIFailf("--prefer %q is not a valid model or family id (letters, digits, '.', '_', '-')", raw[0])
		}
		return val, nil
	}
	val := strings.TrimSpace(cli.EnvLookup(environ, "ZN_PREFER"))
	if val == "" {
		return "", nil
	}
	if !guardutil.IsModelID(val) {
		return "", stateutil.CLIFailf("ZN_PREFER=%q is not a valid model or family id (letters, digits, '.', '_', '-')", val)
	}
	return val, nil
}

// parseCLIFlag validates a single non-empty --cli flag value (rejecting repeated or blank values).
func parseCLIFlag(raw []string, required bool) (string, bool) {
	if raw == nil {
		return "", !required
	}
	if len(raw) != 1 {
		return "", false
	}
	val := strings.TrimSpace(raw[0])
	if val == "" {
		return "", false
	}
	return val, true
}
