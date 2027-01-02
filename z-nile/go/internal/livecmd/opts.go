package livecmd

import (
	"flag"
	"os"
	"strings"

	"znile/internal/live"
)

// optsState holds every flag of every op; an op reads the ones it uses.
type optsState struct {
	dir, worker, cli, as, session, mode, can   string
	account                                    string
	unit, activity, action, step, needs        string
	outcome, ref, reason, kind                 string
	raft, project, tributary, risk, model      string
	pid, round                                 int
	tokens, seconds, wall, since               int64
	tokensIn, tokensOut, tokensCached          int64
	listUSD, gateSeconds                       float64
	linesAdded, linesRemoved                   int
	gateRuns, landings, reviewRounds           int
	findings, guesses, sendBacks               int
	skillsSHA, workProfile, reworkKind, alias  string
	timeout                                    float64
	follow                                     bool
	limit                                      limits
	lostAfter, idleExit, tickEvery, checkEvery string
	busSyncEvery, repoRoot                     string
	state, channel                             string
	sockDir, page                              string
	port                                       int
	http, owner, open, board, urlStderr        bool
	visited                                    map[string]bool
	skill, done, now, next, status             string
	doneCount, total                           int
	poolMax, poolPerKey, maxWorkers            int
	poolIdle, poolScratch                      string
	bindSHA, tip, forkBase, slot, result, sha  string
	why, trainLandTimeout, trainVerifyTimeout  string
	gen                                        int64
	trainMaxQueue, trainMaxVerifying           int
}

func (o *optsState) bind(fs *flag.FlagSet) {
	for name, p := range map[string]*string{"dir": &o.dir, "worker": &o.worker, "cli": &o.cli, "as": &o.as,
		"session": &o.session, "mode": &o.mode, "account": &o.account, "can": &o.can, "unit": &o.unit, "activity": &o.activity,
		"action": &o.action, "step": &o.step, "needs": &o.needs, "outcome": &o.outcome, "ref": &o.ref,
		"reason": &o.reason, "kind": &o.kind, "raft": &o.raft, "project": &o.project, "tributary": &o.tributary,
		"risk": &o.risk, "model": &o.model, "lost-after": &o.lostAfter, "idle-exit": &o.idleExit,
		"tick-every": &o.tickEvery, "check-every": &o.checkEvery, "sock-dir": &o.sockDir, "page": &o.page,
		"skill": &o.skill, "done": &o.done, "now": &o.now, "next": &o.next, "status": &o.status,
		"pool-idle": &o.poolIdle, "pool-scratch": &o.poolScratch,
		"bus-sync-every": &o.busSyncEvery, "repo-root": &o.repoRoot,
		"state": &o.state, "channel": &o.channel, "bind": &o.bindSHA, "tip": &o.tip, "fork-base": &o.forkBase,
		"slot": &o.slot, "result": &o.result, "sha": &o.sha, "why": &o.why,
		"train-land-timeout": &o.trainLandTimeout, "train-verify-timeout": &o.trainVerifyTimeout,
		"skills-sha": &o.skillsSHA, "work-profile": &o.workProfile, "rework-kind": &o.reworkKind, "alias": &o.alias} {
		fs.StringVar(p, name, "", name)
	}
	fs.IntVar(&o.poolMax, "pool-max", 0, "serve: max warm test pool workers (named --dir only)")
	fs.IntVar(&o.poolPerKey, "pool-per-key", 0, "serve: max warm test pool workers per key (named --dir only)")
	fs.IntVar(&o.pid, "pid", 0, "pid")
	fs.Int64Var(&o.gen, "gen", 0, "train-report: the generation of the line answered")
	fs.IntVar(&o.trainMaxQueue, "train-max-queue", 0, "serve: the merge train's queue bound in slots (named --dir only)")
	fs.IntVar(&o.trainMaxVerifying, "train-max-verifying", 0, "serve: the merge train's concurrent verification bound (named --dir only)")
	fs.IntVar(&o.doneCount, "done-count", 0, "steps done")
	fs.IntVar(&o.total, "total", 0, "steps in all")
	fs.IntVar(&o.round, "round", 0, "round")
	fs.IntVar(&o.port, "port", 0, "TCP port of the app on 127.0.0.1 (0: any free one)")
	fs.BoolVar(&o.http, "http", false, "serve: also serve the app on 127.0.0.1")
	fs.BoolVar(&o.owner, "owner", false, "app: mint an owner token fragment when called from a clean human terminal")
	fs.BoolVar(&o.open, "open", false, "app: open the app URL in a browser")
	fs.BoolVar(&o.board, "board", false, "app: return the /board URL serving .cache/board.html")
	fs.BoolVar(&o.urlStderr, "url-stderr", false, "app: write the app URL to stderr instead of stdout")
	fs.Int64Var(&o.tokens, "tokens", 0, "tokens")
	fs.Int64Var(&o.tokensIn, "tokens-in", 0, "input tokens")
	fs.Int64Var(&o.tokensOut, "tokens-out", 0, "output tokens")
	fs.Int64Var(&o.tokensCached, "tokens-cached", 0, "cached input tokens")
	fs.Float64Var(&o.listUSD, "list-usd", 0, "CLI-reported list-price dollars")
	fs.Float64Var(&o.gateSeconds, "gate-seconds", 0, "gate machine seconds")
	fs.IntVar(&o.linesAdded, "lines-added", 0, "lines added")
	fs.IntVar(&o.linesRemoved, "lines-removed", 0, "lines removed")
	fs.IntVar(&o.gateRuns, "gate-runs", 0, "gate run count")
	fs.IntVar(&o.landings, "landings", 0, "landing count")
	fs.IntVar(&o.reviewRounds, "review-rounds", 0, "review round count")
	fs.IntVar(&o.findings, "findings", 0, "finding count")
	fs.IntVar(&o.guesses, "guesses", 0, "guess count")
	fs.IntVar(&o.sendBacks, "send-backs", 0, "send-back count")
	fs.Int64Var(&o.seconds, "seconds", 0, "AI seconds")
	fs.Int64Var(&o.wall, "wall", 0, "wall-clock seconds")
	fs.Int64Var(&o.since, "since", 0, "events after this seq")
	fs.Float64Var(&o.timeout, "timeout", 0, "seconds")
	fs.BoolVar(&o.follow, "follow", false, "stream events")
	fs.Var(o.limit, "limit", "class=n, repeatable")
}

// sessionEnv are the variables a CLI exports its session id in, in the order they are tried.
var sessionEnv = []string{"CLAUDE_CODE_SESSION_ID", "KIMI_SESSION_ID", "GROK_SESSION_ID", "ANTIGRAVITY_CONVERSATION_ID"}

// request builds the wire request. Every op but register takes its worker from ZN_WORKER when --worker is absent;
// register never reads it (a subagent's register would otherwise take its parent's id), and takes its session from
// the CLI's own variable when --session is absent.
func (o *optsState) request(op, kind, dir string) live.Request {
	w := o.worker
	// progress and session name their session, never a worker: a read must not revive one from the environment
	if w == "" && op != "register" && op != "progress" && op != "session" {
		w = os.Getenv("ZN_WORKER")
	}
	session := o.session
	if session == "" && op == "register" {
		for _, name := range sessionEnv {
			if v := os.Getenv(name); v != "" {
				session = v
				break
			}
		}
	}
	r := live.Request{Op: op, Dir: dir, Proto: live.Proto, Worker: w, CLI: o.cli, As: o.as, PID: o.pid,
		Session: session, Mode: o.mode, Account: o.account, Unit: o.unit, Activity: o.activity, Action: o.action, Step: o.step,
		Needs: o.needs, Tags: live.Tags{Raft: o.raft, Project: o.project, Tributary: o.tributary, Risk: o.risk,
			Round: o.round, Model: o.model},
		Outcome: o.outcome, Tokens: o.tokens, TokensIn: o.tokensIn, TokensOut: o.tokensOut, TokensCached: o.tokensCached,
		Seconds: o.seconds, Wall: o.wall, GateSeconds: o.gateSeconds,
		LinesAdded: o.linesAdded, LinesRemoved: o.linesRemoved, GateRuns: o.gateRuns, Landings: o.landings,
		ReviewRounds: o.reviewRounds, Findings: o.findings, Guesses: o.guesses, SendBacks: o.sendBacks,
		SkillsSHA: o.skillsSHA, WorkProfile: o.workProfile, ReworkKind: o.reworkKind, Alias: o.alias,
		Ref: o.ref, Reason: o.reason, Kind: kind,
		Follow: o.follow, Timeout: o.timeout, Port: o.port, Page: o.page, Owner: o.owner, Skill: o.skill, Done: o.done,
		Now: o.now, Next: o.next, Status: o.status, DoneCount: o.doneCount, Total: o.total,
		State: o.state, Channel: o.channel}
	if o.can != "" {
		r.Can = strings.Split(o.can, ",")
	}
	if len(o.limit) > 0 {
		r.Limit = o.limit
	}
	if o.visited["list-usd"] {
		usd := o.listUSD
		r.ListUSD = &usd
	}
	if o.visited["since"] {
		s := o.since
		r.Since = &s
	}
	if op == "events" {
		r.Kind = o.kind
	}
	if strings.HasPrefix(op, "train-") {
		r.Train = &live.TrainRequest{Root: o.repoRoot, Raft: o.raft, Bind: o.bindSHA, Tip: o.tip, ForkBase: o.forkBase,
			Slot: o.slot, Gen: o.gen, Result: o.result, SHA: o.sha, Why: o.why}
	}
	return r
}
