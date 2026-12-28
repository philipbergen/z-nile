package work

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/stateutil"
)

// A worker session registers in the live layer, beats at every `work next`, claims the unit its action names and gives the claim up at
// its next action. All of it is best effort: with the layer off, absent, refusing or slow, `work next` answers what it always did. The
// durable claim (the ready commit, the preparing status) says who owns a unit and always wins; the live one keeps two workers of one
// machine from taking the same unit at once.

const (
	accountMax = 32
	maxClaims  = 4 // another worker may win the same unit more than once in a row: bounded, never a loop that waits
)

var (
	accountRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

const unfiltered = ": work next is not filtered by what a CLI can deliver"

// layersFunc reads the models files a worker's capability is judged by; nil when they cannot be read.
type layersFunc func() []guardutil.ModelsLayer

// worker is one `zn work` command's side of the live layer.
type worker struct {
	live        *liveClient
	env         guardutil.Env
	layersOf    layersFunc
	consentOf   func() ([]guardutil.ConsentRow, error)
	told        map[string]bool
	layers      []guardutil.ModelsLayer
	consent     []guardutil.ConsentRow
	consentErr  error
	read        bool
	consentRead bool
	explicitCLI bool
}

func newWorker(ctx context.Context, env guardutil.Env) *worker {
	w := &worker{live: &liveClient{env: env}, env: env, told: make(map[string]bool)}
	w.layersOf = func() []guardutil.ModelsLayer {
		if !w.read { // what a CLI can deliver is judged by one reading of the file
			w.layers, w.read = layersAtMain(ctx, env), true
		}
		return w.layers
	}
	w.consentOf = func() ([]guardutil.ConsentRow, error) {
		if !w.consentRead {
			w.consent, w.consentErr = guardutil.LoadConsentAt(func(rel string) (string, bool) {
				return show(ctx, env, "origin/main", rel)
			})
			w.consentRead = true
		}
		return w.consent, w.consentErr
	}
	return w
}

// invalidateConfig clears cached models and consent readings so the next decide reloads origin/main.
func (w *worker) invalidateConfig() {
	w.read = false
	w.consentRead = false
	w.consentErr = nil
	w.layers = nil
	w.consent = nil
}

// say prints a line on stderr once.
func (w *worker) say(text string) {
	if text != "" && !w.told[text] {
		w.told[text] = true
		fmt.Fprintln(w.env.Stderr, "zn: "+text)
	}
}

// layersAtMain reads the models walk of the repository root at origin/main, nil when it cannot be read.
func layersAtMain(ctx context.Context, env guardutil.Env) []guardutil.ModelsLayer {
	layers, err := guardutil.WalkLayersAt(".", func(rel string) (string, bool) {
		return show(ctx, env, "origin/main", rel)
	}, func(string) bool { return false })
	if err != nil {
		return nil
	}
	return append([]guardutil.ModelsLayer{}, layers...) // no file on the walk is a reading too
}

// show returns a file of a revision; false when it is not there.
func show(ctx context.Context, env guardutil.Env, ref, path string) (string, bool) {
	out, _, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, "show", ref+":"+path)
	if err != nil || code != 0 {
		return "", false
	}
	return out, true
}

// canFor returns the activity/level pairs the CLI delivers, and the model its session runs when the CLI needs one. problem is the line of
// a session that must name its model and does not.
func (w *worker) canFor(cliName string) (can []string, session, problem string) {
	layers := w.layersOf()
	if layers == nil {
		return nil, "", ""
	}
	session, problem, err := model.SessionModel(guardutil.EnvMap(w.env.Environ), layers, cliName)
	if err != nil || problem != "" {
		return nil, "", problem
	}
	consent, cerr := w.consentOf()
	if cerr != nil {
		return nil, "", ""
	}
	can, err = guardutil.CanListWithConsent(layers, cliName, session, consent)
	if err != nil {
		return nil, "", ""
	}
	return can, session, ""
}

// registerArgs are the registration's arguments. The model goes with it, marked `(declared)` when no session file names it, and the
// daemon fixes it for the worker's life.
func registerArgs(cliName string, pid int, can []string, session string) []string {
	args := []string{"--cli", cliName, "--pid", strconv.Itoa(pid), "--mode", "session"}
	if len(can) > 0 {
		args = append(args, "--can", strings.Join(can, ","))
	}
	if session != "" {
		if !guardutil.SessionReadCLIs[cliName] {
			session += " (declared)"
		}
		args = append(args, "--model", session)
	}
	return args
}

// prefer returns the validated ZN_PREFER override for this worker session, "" when unset.
func (w *worker) prefer() string {
	return strings.TrimSpace(cli.EnvLookup(w.env.Environ, "ZN_PREFER"))
}

// preferMatched reports whether any model or resolved spec on cliName satisfies prefer,
// returning the first resolved SpecID that matched (or "" when none resolved).
func preferMatched(layers []guardutil.ModelsLayer, cliName, prefer string) (matched bool, topID string, models []string) {
	models, _ = guardutil.ModelsOf(layers, cliName)
	for _, m := range models {
		if guardutil.MatchesPrefer(m, "", prefer) {
			matched = true
			break
		}
	}
	for _, act := range guardutil.Activities {
		for _, lvl := range guardutil.LevelsOf(act) {
			sp, _, err := guardutil.ResolveActivityPreferred(layers, cliName, act, lvl, "", "", 0, prefer)
			if err != nil || sp == nil {
				continue
			}
			id := guardutil.SpecID(*sp)
			if guardutil.MatchesPrefer(id, sp.Family, prefer) {
				matched = true
				if topID == "" {
					topID = id
				}
			}
		}
	}
	return matched, topID, models
}

// PreferUnmatchedNotice returns a stderr notice when prefer matches no model configured for cliName,
// keeping strict preference order without crashing.
func PreferUnmatchedNotice(layers []guardutil.ModelsLayer, cliName, prefer string) string {
	if prefer == "" || cliName == "" || layers == nil {
		return ""
	}
	if _, err := guardutil.Config(layers); err != nil {
		return ""
	}
	matched, _, models := preferMatched(layers, cliName, prefer)
	if matched {
		return ""
	}
	list := "none"
	if len(models) > 0 {
		list = strings.Join(models, ", ")
	}
	return fmt.Sprintf("--prefer %s matches no model configured for %s (%s); keeping strict preference order", prefer, cliName, list)
}

// PreferMismatchPrompt returns a single stderr line when a live session model does not match prefer.
func PreferMismatchPrompt(layers []guardutil.ModelsLayer, cliName, session, prefer string) string {
	if prefer == "" || cliName == "" || session == "" || layers == nil {
		return ""
	}
	if guardutil.MatchesPrefer(session, "", prefer) {
		return ""
	}
	if _, err := guardutil.Config(layers); err != nil {
		return ""
	}
	matched, topID, _ := preferMatched(layers, cliName, prefer)
	if matched && topID != "" {
		return fmt.Sprintf("session model mismatch: %s is running %s, which does not match --prefer %s; run /model %s to switch", cliName, session, prefer, topID)
	}
	return fmt.Sprintf("session model mismatch: %s is running %s, which does not match --prefer %s; remove --prefer (ZN_PREFER) or switch CLIs", cliName, session, prefer)
}

// reportPrefer emits unmatched notice and session mismatch prompt once when ZN_PREFER is set
// and ZN_DISPATCH is unset.
func (w *worker) reportPrefer() {
	if cli.EnvLookup(w.env.Environ, "ZN_DISPATCH") != "" {
		return
	}
	prefer := w.prefer()
	if prefer == "" {
		return
	}
	environ := guardutil.EnvMap(w.env.Environ)
	name, _ := guardutil.CLIOf("", environ)
	if name == "" || !slices.Contains(guardutil.CLIs, name) {
		return
	}
	layers := w.layersOf()
	if layers == nil {
		return
	}
	if _, err := guardutil.Config(layers); err != nil {
		return
	}
	if notice := PreferUnmatchedNotice(layers, name, prefer); notice != "" {
		w.say(notice)
	}
	session, problem, err := model.SessionModel(environ, layers, name)
	if err == nil && problem == "" && session != "" {
		if prompt := PreferMismatchPrompt(layers, name, session, prefer); prompt != "" {
			w.say(prompt)
		}
	}
}

// capability is what this session's CLI can deliver, for `work next` to filter by. When there is no filter, why is a line the person
// should see, "" for a dispatcher's step (the dispatcher settles its own CLI).
func (w *worker) capability() (can *Capability, why string) {
	if !w.explicitCLI && cli.EnvLookup(w.env.Environ, "ZN_DISPATCH") != "" {
		return nil, ""
	}
	environ := guardutil.EnvMap(w.env.Environ)
	name, problem := guardutil.CLIOf("", environ)
	if name == "" {
		if problem == "" {
			problem = "no CLI is named (set ZN_CLI to claude, grok, agent, kimi or agy)"
		}
		return nil, problem + unfiltered
	}
	if !slices.Contains(guardutil.CLIs, name) {
		return nil, fmt.Sprintf("%s is not a supported CLI (%s)%s", name, strings.Join(guardutil.CLIs, ", "), unfiltered)
	}
	layers := w.layersOf()
	if layers == nil {
		return nil, "the models file at origin/main cannot be read" + unfiltered
	}
	if !slices.ContainsFunc(layers, func(l guardutil.ModelsLayer) bool { return l.HasActivities || len(l.Roles) > 0 }) {
		return nil, "no models file on the walk sets any role or activity" + unfiltered
	}
	if _, err := guardutil.Config(layers); err != nil { // a file that parses but does not merge fails here, not inside a decision
		return nil, fmt.Sprintf("the models file is not valid (%v)%s", err, unfiltered)
	}
	session, problem, err := model.SessionModel(environ, layers, name)
	if err != nil {
		return nil, fmt.Sprintf("the models file is not valid (%v)%s", err, unfiltered)
	}
	if problem != "" {
		// a session that must name its model and does not is handed nothing, and the one line says what to set
		return &Capability{CLI: name, Lacks: func(string, string, int) string {
			return fmt.Sprintf("a session that names its model (%s)", problem)
		}}, ""
	}
	consent, cerr := w.consentOf()
	if cerr != nil {
		return nil, ""
	}
	return CapabilityOfPreferredWithConsent(layers, name, session, w.prefer(), consent), ""
}

// waitingLines names the active rafts whose next activity no registered worker can deliver.
func (w *worker) waitingLines(rafts []RaftFact, workers []board.LiveWorker) []string {
	layers := w.layersOf()
	if layers == nil {
		return nil
	}
	if _, err := guardutil.Config(layers); err != nil {
		return nil
	}
	prefer := w.prefer()
	return WaitingFor(rafts, workers, func(activity, level string, turn int) string {
		need, err := guardutil.WaitingPreferred(layers, activity, level, turn, prefer)
		if err != nil {
			return activity + "/" + level
		}
		return need
	})
}

// register makes this session a worker (again: it can be repeated) and returns its id, "" when it is none. refused is the daemon's line
// when it holds another model for this session, which is fixed for its life: the caller then hands out nothing.
func (w *worker) register(ctx context.Context) (id, refused string) {
	if w.live.binary() == "" {
		return "", ""
	}
	cliName, pid, shared := guardutil.WorkerIdentity(w.env.Environ)
	if shared != "" {
		w.say(fmt.Sprintf("this session's process looks like %s, which several terminals share, so it is not a worker. To make it one set ZN_WORKER_PID=<the pid of this terminal's %s> (one terminal only, never exported to several).", shared, cliName))
	}
	if pid == 0 {
		return "", ""
	}
	account := cli.EnvLookup(w.env.Environ, "ZN_ACCOUNT")
	if account != "" && (len(account) > accountMax || !accountRe.MatchString(account)) {
		w.say(fmt.Sprintf("ZN_ACCOUNT is not a short label (letters, digits, dot, dash or underscore, at most %d): this terminal shows no account.", accountMax))
		account = ""
	}
	can, session, problem := w.canFor(cliName)
	if problem != "" {
		w.say(problem + ": this session is not registered as a worker")
		return "", ""
	}
	args := registerArgs(cliName, pid, can, session)
	labelled := args
	if account != "" {
		labelled = append(slices.Clone(args), "--account", account)
	}
	code, reply := w.live.run(ctx, "register", labelled...)
	if code == 2 && account != "" {
		w.say("the live daemon is older than ZN_ACCOUNT: this terminal is registered without its account. Rebuild it with zn live build.")
		code, reply = w.live.run(ctx, "register", args...)
	}
	if code == 1 && reply["refused"] == "model" {
		refused = fmt.Sprintf("%v: this session is not registered as a worker, and is handed nothing", reply["why"])
		w.say(refused)
		return "", refused
	}
	id, _ = reply["worker"].(string)
	if code != 0 || id == "" {
		w.live.gone = true
		return "", ""
	}
	return id, ""
}

type held struct{ unit, activity string }

// me is this session as the daemon knows it.
type me struct {
	worker string
	others map[string]string // unit -> the other worker that holds it
	mine   *held
}

// join registers, beats and reads who holds what; nil when this session is not a worker or the layer did not answer.
func (w *worker) join(ctx context.Context) (m *me, refused string) {
	id := guardutil.AssignedWorker(w.env.Environ)
	if id == "" {
		if id, refused = w.register(ctx); id == "" {
			return nil, refused
		}
	}
	w.live.call(ctx, "beat", "--worker", id)
	code, reply := w.live.call(ctx, "claims")
	if code != 0 {
		return nil, ""
	}
	claims, ok := reply["claims"].([]any)
	if !ok {
		return nil, ""
	}
	m = &me{worker: id, others: make(map[string]string)}
	for _, raw := range claims {
		c, _ := raw.(map[string]any)
		unit, _ := c["unit"].(string)
		holder, _ := c["worker"].(string)
		switch {
		case unit == "" || holder == "":
		case holder == id:
			activity, _ := c["activity"].(string)
			m.mine = &held{unit, activity}
		default:
			m.others[unit] = holder
		}
	}
	return m, ""
}

// claimOf returns the unit and the activity an answer asks the worker to hold; "" for a stop, a wait or a nothing.
func claimOf(d Decision) (unit, activity string) {
	unit = d.Raft
	if unit == "" {
		unit = d.Ticket
	}
	if d.Owed != nil || unit == "" || slices.Contains([]string{"end", "wait", "none", "release"}, d.Action) || !accountRe.MatchString(d.Action) {
		return "", ""
	}
	return unit, d.Action
}

func (w *worker) release(ctx context.Context, m *me) {
	if m.mine != nil {
		w.live.call(ctx, "release", "--worker", m.worker, "--outcome", "done")
		m.mine = nil
	}
}

// decide is Decide for a worker of the live layer: the units other workers hold are left to them, the unit the answer names is claimed
// before it is printed, and the claim of the worker's previous action is given up. Without the layer it is Decide itself.
func (w *worker) decide(ctx context.Context, in Input) Decision {
	if in.Capable == nil && !in.MechanicalOnly {
		can, why := w.capability()
		if w.consentErr != nil {
			return Decision{Action: "none", Why: w.consentErr.Error()}
		}
		in.Capable = can
		w.say(why)
	}
	if w.prefer() != "" {
		w.reportPrefer()
	}
	if !in.Paused && in.PausedUnits == nil && !w.live.gone {
		if snap := stateutil.LiveSnapshot(ctx, w.env); snap != nil {
			in.Paused = snap.Paused
			if len(snap.PausedUnits) > 0 {
				in.PausedUnits = make(map[string]bool, len(snap.PausedUnits))
				for _, u := range snap.PausedUnits {
					in.PausedUnits[u] = true
				}
			}
		}
	}
	m, refused := w.join(ctx)
	if refused != "" {
		return Decision{Action: "none", Why: refused}
	}
	if m == nil {
		return Decide(in)
	}
	if in.Paused && in.Asked == "" {
		w.release(ctx, m)
		return Decision{Action: "wait", Why: "paused by owner"}
	}
	gateSlots := guardutil.WorkersOf(w.layersOf()).GateSlots
	unit, holder := "", ""
	retriedCap := false
	for range maxClaims {
		in.Claims = m.others // a unit others hold is no candidate, but still a fact: a missing one reads as landed
		d := Decide(in)
		var activity string
		unit, activity = claimOf(d)
		if unit == "" {
			if retriedCap && (d.Action == "none" || d.Action == "wait") {
				w.release(ctx, m)
				return Decision{Raft: d.Raft, Ticket: d.Ticket, Action: "wait", Why: "gate_slots cap reached: ask again when a gating slot frees"}
			}
			w.release(ctx, m)
			return w.nameHolders(ctx, m, d)
		}
		holder = m.others[unit]
		if holder == "" {
			if m.mine != nil && *m.mine != (held{unit, activity}) {
				w.release(ctx, m)
			}
			args := []string{"--worker", m.worker, "--unit", unit, "--activity", activity}
			if d.Raft != "" {
				args = append(args, "--raft", d.Raft)
			}
			if d.Layer != "" {
				args = append(args, "--step", d.Layer)
			}
			if gatingActions[activity] {
				args = append(args, "--limit", fmt.Sprintf("gate=%d", gateSlots))
			}
			code, reply := w.live.call(ctx, "claim", args...)
			if code == 1 && reply["refused"] == "cap" {
				if !retriedCap {
					retriedCap = true
					in.ExcludeGating = true
					continue
				}
				w.release(ctx, m)
				return Decision{Raft: d.Raft, Ticket: d.Ticket, Action: "wait", Why: "gate_slots cap reached: ask again when a gating slot frees"}
			}
			other, _ := reply["holder"].(string)
			if code != 1 || reply["refused"] != "held" || other == "" {
				return d // claimed, or the layer could not say: the answer stands
			}
			holder = other
			m.others[unit] = other
		}
		if in.Asked != "" && (in.Asked == unit || in.One) {
			break // the one unit asked for is held: nothing else is on offer
		}
	}
	w.release(ctx, m)
	return Decision{Raft: unit, Action: "wait", Why: fmt.Sprintf("%s is held by %s: ask again when it has finished", unit, holder)}
}

// nameHolders adds to an answer with nothing for this worker who holds what, and how a gone worker's unit is freed.
func (w *worker) nameHolders(ctx context.Context, m *me, d Decision) Decision {
	if d.Owed != nil || len(m.others) == 0 || (d.Action != "none" && d.Action != "wait") || strings.Contains(d.Why, " is held by ") || w.live.gone {
		return d
	}
	if view := board.Slim(stateutil.LiveSnapshot(ctx, w.env)); view != nil {
		if lines := view.HeldLines(m.worker, false); len(lines) > 0 {
			d.Why = fmt.Sprintf("%s Held by other workers: %s.", d.Why, strings.Join(lines, "; "))
			return d
		}
	}
	var pairs []string
	for u, h := range m.others {
		pairs = append(pairs, fmt.Sprintf("%s is held by %s", u, h))
	}
	slices.Sort(pairs)
	d.Why = fmt.Sprintf("%s Held by other workers: %s.", d.Why, strings.Join(pairs, "; "))
	return d
}
