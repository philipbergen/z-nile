package dispatch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/spendutil"
	"znile/internal/dispatch"
	"znile/internal/fsx"
	"znile/internal/modelstep"
)

const (
	outcomeRunning = "running"
	outcomeFailed  = "failed"
	outcomeLost    = "lost"
	outcomeStopped = "stopped"

	modeChain = "chain"
	modeStep  = "step"

	questionsFile = "questions.md"
	trailFile     = "trail.log"
	tokensFile    = "live-tokens"
	beatFile      = "beat"

	nestedBeatSeconds = 300  // how long a nested run beats outside its CLI before its author may call it stalled
	maxNested         = 1000 // runs of one step another step may start
)

// list is a list in state.json. The Luau engine writes an empty one as {}, and both engines read the file.
type list[T any] []T

// MarshalJSON writes an empty list as {}.
func (l list[T]) MarshalJSON() ([]byte, error) {
	if len(l) == 0 {
		return []byte("{}"), nil
	}
	return encode([]T(l))
}

// UnmarshalJSON reads {} as an empty list.
func (l *list[T]) UnmarshalJSON(raw []byte) error {
	if bytes.HasPrefix(raw, []byte("{")) {
		*l = nil
		return nil
	}
	return json.Unmarshal(raw, (*[]T)(l))
}

func encode(v any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return bytes.TrimSpace(out.Bytes()), err
}

// Attempt is one try of a step.
type Attempt struct {
	CLI     string   `json:"cli"`
	CostUSD float64  `json:"cost_usd,omitempty"`
	CPU     *float64 `json:"cpu,omitempty"`
	Detail  string   `json:"detail"`
	Minutes float64  `json:"minutes"`
	Model   string   `json:"model"`
	Outcome string   `json:"outcome"` // a model step's outcome, "tripwire", or "failed" for a CLI that never started
	Runtime string   `json:"runtime"`
	Step    string   `json:"step"`
	Tokens  int64    `json:"tokens"`
	Wall    *float64 `json:"wall,omitempty"`
}

// Row is a spend row that waits to be written.
type Row = spendutil.PendingRow

// group names the running step's process group, so that a later process can tell whether it is still the same run.
type group struct {
	LockFile string `json:"lockFile"`
	PGID     int    `json:"pgid"`
}

// PushIntent records a broker push (base and candidate SHA) before git push runs.
type PushIntent struct {
	Base string `json:"base"`
	SHA  string `json:"sha"`
}

// State is a run's state.json. Its keys stand in alphabetical order, as the Luau engine writes them.
type State struct {
	Answering  string            `json:"answering,omitempty"` // SHA-256 of questions.md while recording its answer
	CLI        string            `json:"cli,omitempty"`
	Carried    string            `json:"carried,omitempty"` // SHA-256 of resolved escalation.md carried into exchange
	Detail     string            `json:"detail,omitempty"`
	Dir        string            `json:"dir"`               // the folder this state lives in
	Follows    string            `json:"follows,omitempty"` // the raft an issue's chain went on to
	History    list[Attempt]     `json:"history"`
	ID         string            `json:"id"`
	Merged     list[int]         `json:"merged"` // the pull requests the dispatcher merged
	Mode       string            `json:"mode"`   // "chain" or "step"
	Model      string            `json:"model,omitempty"`
	Outcome    string            `json:"outcome,omitempty"`
	Pending    list[Row]         `json:"pending"`
	Pushed     list[string]      `json:"pushed"`           // the commits its broker put on main
	Pushes     []PushIntent      `json:"pushes,omitempty"` // broker push intents recorded before git push
	ReviewMode string            `json:"reviewMode,omitempty"`
	Run        *group            `json:"run,omitempty"`
	Runtime    string            `json:"runtime,omitempty"`
	Sealed     map[string]string `json:"sealed,omitempty"` // SHA-256 hex digest per file in exchange/
	StartedAt  string            `json:"startedAt,omitempty"`
	Step       string            `json:"step,omitempty"`
	Tokens     *int64            `json:"tokens,omitempty"`
	Worktree   string            `json:"worktree,omitempty"`
}

func (st *State) text() (string, error) {
	raw, err := encode(st)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, raw, "", "  "); err != nil {
		return "", err
	}
	return out.String(), nil
}

func blank(id, dir string) *State { return &State{ID: id, Dir: dir, Mode: modeChain} }

// loadAt reads the state in dir. One that is missing or does not parse is a blank one.
func loadAt(id, dir string) *State {
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		return blank(id, dir)
	}
	st := blank(id, dir)
	if json.Unmarshal(raw, st) != nil {
		return blank(id, dir)
	}
	st.Dir = dir
	return st
}

func save(st *State) error {
	text, err := st.text()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(st.Dir, 0o755); err != nil {
		return err
	}
	return fsx.ReplaceFile(filepath.Join(st.Dir, "state.json"), []byte(text+"\n"), 0o644)
}

// dirOf is the state folder of id: the one a step another step dispatched has claimed, else the item's own.
func (d *dispatcher) dirOf(id string) string {
	if d.nested != "" {
		return d.nested
	}
	return filepath.Join(d.home, id)
}

// lock takes the run lock of dir for as long as this process lives, so a dead dispatcher's lock is free at once. It returns why it could
// not, "" when it did.
func (d *dispatcher) lock(dir string) string {
	if d.locks[dir] != nil {
		return ""
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err.Error()
	}
	held, ok := modelstep.HoldLock(filepath.Join(dir, "lock"))
	if !ok {
		return dir + " is being dispatched by another live zn dispatch: wait for it, or zn dispatch stop"
	}
	d.locks[dir] = held
	return ""
}

func (d *dispatcher) unlock(dir string) {
	if held := d.locks[dir]; held != nil {
		modelstep.Release(held)
		delete(d.locks, dir)
	}
}

// claimNested takes a state folder under the step that started this run. A plain mkdir fails when another nested step took the name first.
func (d *dispatcher) claimNested(parent, step, mode, id string) error {
	if mode == "" {
		mode = modeStep
	}
	for n := 1; n <= maxNested; n++ {
		dir := filepath.Join(parent, fmt.Sprintf("%s-%s-%s-%d", step, mode, id, n))
		if os.Mkdir(dir, 0o755) == nil {
			d.nested = dir
			return nil
		}
	}
	return fmt.Errorf("could not claim a state folder under %s", parent)
}

// holdBeat lets the nested run beat for another nestedBeatSeconds.
func (d *dispatcher) holdBeat() { d.beatUntil.Store(d.deps.Now().Unix() + nestedBeatSeconds) }

// keepBeating beats for a nested run's whole process, not only while its CLI runs: a review whose CLI is done still has its review to land.
// A step that hangs after it stops beating, and its author stalls. The returned function ends it.
func (d *dispatcher) keepBeating(dir string) (stop func()) {
	done, ended := make(chan struct{}), make(chan struct{})
	d.holdBeat()
	go func() {
		defer close(ended)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for n := 1; ; n++ {
			if now := d.deps.Now().Unix(); now < d.beatUntil.Load() {
				_ = os.WriteFile(filepath.Join(dir, beatFile), fmt.Appendf(nil, "%d process %d", now, n), 0o644) // a missed beat is made good by the next
			}
			select {
			case <-done:
				return
			case <-tick.C:
			}
		}
	}()
	return func() { close(done); <-ended }
}

// runsUnder returns dir and the folders of the steps its steps dispatched, a parent before its children.
func runsUnder(dir string) []string {
	out := []string{dir}
	entries, _ := os.ReadDir(dir) // no folder, no nested runs
	for _, e := range entries {
		child := filepath.Join(dir, e.Name())
		if guardutil.IsFile(filepath.Join(child, "state.json")) {
			out = append(out, runsUnder(child)...)
		}
	}
	return out
}

// stopAt stops the run in dir: the marker first, then the process group, and only when it is still the same run. A group that is gone is
// marked lost and nothing is signalled.
func (d *dispatcher) stopAt(id, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := fsx.ReplaceFile(filepath.Join(dir, modelstep.StopFile), []byte(d.stamp()+"\n"), 0o644); err != nil {
		return "", err
	}
	st := loadAt(id, dir)
	said := "not running"
	switch {
	case st.Run != nil && d.deps.SameRun(modelstep.Identity{PGID: st.Run.PGID, LockFile: st.Run.LockFile}):
		d.deps.Kill(st.Run.PGID)
		st.Outcome, st.Detail, said = outcomeStopped, "stopped by zn dispatch stop", "stopped"
	case st.Outcome == outcomeRunning && modelstep.LockHeld(filepath.Join(dir, "lock")):
		return "stop requested (the step is starting)", nil // its dispatcher lives, and the marker stops the CLI before it starts
	case st.Outcome == outcomeRunning:
		st.Outcome, st.Detail, said = outcomeLost, "its process group is gone or is no longer this run's: nothing was signalled", "lost"
	}
	st.Run = nil
	return said, save(st)
}

func (d *dispatcher) stop(id string) error {
	runs := runsUnder(d.dirOf(id))
	for i := len(runs) - 1; i >= 0; i-- { // the deepest first, so no parent starts another while its child is stopped
		said, err := d.stopAt(id, runs[i])
		if err != nil {
			return err
		}
		d.say("dispatch: %s (%s): %s", id, runs[i], said)
	}
	return nil
}

// status prints each run of id: its trail, its tokens and its state, then every spend row of id that waits. It starts nothing and takes no
// lock.
func (d *dispatcher) status(id string) error {
	for _, dir := range runsUnder(d.dirOf(id)) {
		st := loadAt(id, dir)
		trail, _ := os.ReadFile(filepath.Join(dir, trailFile)) // a run that has not spoken yet has no trail
		tokens := 0
		if st.Tokens != nil {
			tokens = int(*st.Tokens)
		}
		if raw, err := os.ReadFile(filepath.Join(dir, tokensFile)); err == nil {
			if live, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil {
				tokens = live
			}
		}
		for _, line := range dispatch.TrailReport(string(trail), tokens, st.Outcome == outcomeRunning) {
			d.say("%s", line)
		}
		if dispatch.IsAwaitingOutcome(st.Outcome) {
			if st.Detail != "" {
				d.say("status: %s (%s)", st.Outcome, st.Detail)
			} else {
				d.say("status: %s", st.Outcome)
			}
		}
		text, err := st.text()
		if err != nil {
			return err
		}
		d.say("%s", text)
	}
	fate := func(row Row) string {
		return dispatch.PendingFate(row.ID, row.Phase, d.stateOnMain(row.ID), len(row.Members) > 0)
	}
	for _, line := range spendutil.PendingLines(d.home, id, fate) {
		d.say("%s", line)
	}
	return nil
}
