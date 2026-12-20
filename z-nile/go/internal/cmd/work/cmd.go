package work

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/store"
)

const usage = "[<R-id>|<issue-id>|<tributary>] | next [--fresh] [--released <n>] [--gave <unit>] [--one] [<R-id>|<issue-id>|<tributary>] | graph <R-id> | queue | status [--fresh]"

var digitsRe = regexp.MustCompile(`^\d+$`)

// command is one `zn work` run.
type command struct {
	ctx  context.Context
	env  guardutil.Env
	pos  []string
	opts map[string][]string
}

// Run prints what a worker session is to do: the z-work skill, its next action, the queue, who holds what or a raft's graph.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := run(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "work", err)
	}
	return 0
}

func run(ctx context.Context, env guardutil.Env, args []string) error {
	c := &command{ctx: ctx, env: env}
	c.pos, c.opts = cli.ParseFlags(args, nil)
	for _, option := range sortedKeys(c.opts) {
		if !slices.Contains([]string{"--released", "--one", "--gave", "--ui", "--fresh", "--optimistic"}, option) {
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
	case "queue":
		return c.queue()
	case "status":
		return c.status()
	case "graph":
		return c.graph()
	case "next":
		return c.next(released)
	}
	return c.start(sub)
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

func (c *command) queue() error {
	if len(c.pos) != 1 || c.has("--released", "--one", "--ui", "--optimistic") {
		return stateutil.CLIFail("usage: ./zn work queue")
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
	if len(c.pos) != 1 || c.has("--released", "--one", "--ui", "--optimistic") {
		return stateutil.CLIFail("usage: ./zn work status")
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
	if len(c.pos) != 2 || c.has("--released", "--one", "--ui", "--optimistic") || !store.IsRaftID(c.pos[1]) {
		return stateutil.CLIFail("usage: ./zn work graph <R-id>")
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
	if len(c.pos) > 2 || c.has("--ui") {
		return stateutil.CLIFail("usage: ./zn work next [--fresh] [--released <n>] [--one] [<R-id>|<issue-id>|<tributary>]")
	}
	asked, theme := "", ""
	if len(c.pos) == 2 {
		asked = c.pos[1]
		if !store.IsRaftID(asked) && !store.IsIssueID(asked) {
			if c.has("--one") {
				return stateutil.CLIFail("usage: ./zn work next --one [<R-id>|<issue-id>]")
			}
			named, err := c.theme(asked)
			if err != nil {
				return err
			}
			asked, theme = "", named
		}
	}
	if c.has("--optimistic") && theme == "" {
		return stateutil.CLIFail("--optimistic requires an explicit tributary name: ./zn work next <tributary> --optimistic")
	}
	in, err := c.collect(asked)
	if err != nil {
		return err
	}
	if in.Scope, err = c.scope(); err != nil {
		return err
	}
	in.Tributary, in.Released, in.Optimistic = theme, released, c.has("--optimistic")
	if gave := c.opts["--gave"]; gave != nil {
		in.GivenBack = gave[0]
	}
	// a named raft is walked with its dependencies, unless --one asks for its own next action; the dispatcher runs one raft at a time
	in.One = c.has("--one") || cli.EnvLookup(c.env.Environ, "ZN_DISPATCH") != ""
	d := newWorker(c.ctx, c.env).decide(c.ctx, in)
	if err := c.carry(in, d, asked); err != nil {
		return err
	}
	reg, err := projects.Load(c.env.RepoRoot)
	if err != nil {
		return err
	}
	c.print(Report(in, d, &reg))
	return nil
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
	if c.has("--released", "--one", "--fresh", "--optimistic") || len(c.pos) > 1 {
		return stateutil.CLIFail("usage: ./zn work [<R-id>|<issue-id>|<tributary>] | next [--fresh] [--released <n>] [--one] [<R-id>|<issue-id>|<tributary>] | graph <R-id> | queue | status [--fresh]")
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
	newWorker(c.ctx, c.env).register(c.ctx) // silent, best effort
	text, err := skillText(c.env)
	if err != nil {
		return err
	}
	fmt.Fprint(c.env.Stdout, skillBody(text))
	switch {
	case sub == "":
	case !isID:
		c.print(fmt.Sprintf("This session's theme is the tributary %s. Pass it to every ./zn work next: ./zn work next %s.", sub, sub))
	case store.IsRaftID(sub):
		c.print(fmt.Sprintf("This session's raft is %s. Pass it to every ./zn work next.", sub))
		return c.printGraph(sub)
	default:
		c.print(fmt.Sprintf("This session's issue is %s. Pass it to every ./zn work next.", sub))
	}
	return nil
}
