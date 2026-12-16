package dispatch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/dispatch"
	"znile/internal/frontmatter"
	"znile/internal/store"
)

const dispatchWorktree = "zn-dispatch" // where the dispatcher commits the rows it writes

// itemDir is the folder of id in the checkout wt, "" when it has none.
func itemDir(wt, id string) string {
	tracker, err := store.OpenTracker(wt)
	if err != nil {
		return ""
	}
	item, err := tracker.Find(id)
	if err != nil || item == nil {
		return ""
	}
	return item.Dir
}

// unmeasured names the cells of a row that nobody measured, in the form the ledger keeps.
func unmeasured(wall, cpu *float64, tokens int64) string {
	var cells []string
	if wall == nil {
		cells = append(cells, "wall", "ai")
	}
	if cpu == nil {
		cells = append(cells, "cpu")
	}
	if tokens == 0 {
		cells = append(cells, "tokens")
	}
	return strings.Join(cells, ",")
}

// buffer adds a row to the measure buffer of the checkout wt, which its next commit folds into the item's ledger.
func (d *dispatcher) buffer(wt string, row Row) error {
	branch, head := spendutil.BranchOf(d.ctx, wt, d.env.Environ)
	return spendutil.AppendBufferLine(wt, spendutil.BufferLine{
		Kind: "row", Phase: row.Phase, Subject: row.Note, Wall: row.Wall, CPU: row.CPU, AI: row.Wall, Tokens: &row.Tokens, Model: row.Model,
		Unmeasured: unmeasured(row.Wall, row.CPU, row.Tokens), ID: row.ID, Branch: branch, Head: head,
	})
}

// memberRows is what a measured row becomes. A raft has no ledger of its own: its lowest member holds the measure and every other member gets
// a row with none.
func memberRows(row Row) []Row {
	if !strings.HasPrefix(row.ID, "R") || len(row.Members) == 0 {
		return []Row{row}
	}
	var rows []Row
	for i, id := range slices.Sorted(slices.Values(row.Members)) {
		r := row
		r.ID, r.Members = id, nil
		if i > 0 {
			r.Tokens, r.Wall, r.CPU, r.Minutes = 0, nil, nil, 0
		}
		rows = append(rows, r)
	}
	return rows
}

// takeBack returns a buffer file to what it held before this run wrote it, and keeps what others appended since.
func takeBack(path, before, after string) error {
	now, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	since, ours := strings.CutPrefix(string(now), after)
	switch text := before + since; {
	case err != nil || !ours:
		return err
	case text == "":
		return os.Remove(path)
	default:
		return os.WriteFile(path, []byte(text), 0o644)
	}
}

// publishMeasured writes a row to its item's ledger in the dispatcher's own worktree and commits those files alone. An error leaves the buffer
// and the files as they were.
func (d *dispatcher) publishMeasured(row Row) (err error) {
	wt, err := d.worktree(dispatchWorktree)
	if err != nil {
		return err
	}
	d.zn(wt, "sync") // a stale worktree still takes the row
	if itemDir(wt, row.ID) == "" {
		return fmt.Errorf("no folder for %s", row.ID)
	}
	if strings.HasPrefix(row.ID, "R") && len(row.Members) == 0 {
		return fmt.Errorf("%s lists no members", row.ID)
	}
	rows := memberRows(row)
	homes := map[string]string{} // every member is found before anything is written
	for _, r := range rows {
		if homes[r.ID] = itemDir(wt, r.ID); homes[r.ID] == "" {
			return fmt.Errorf("no folder for %s", r.ID)
		}
	}
	path := spendutil.BufferFile(wt)
	held := func() string { raw, _ := os.ReadFile(path); return string(raw) } // no file is an empty buffer
	before := held()
	var planned spendutil.Planned
	after := before
	defer func() {
		if err != nil {
			spendutil.RestorePlanned(planned)
			err = errors.Join(err, takeBack(path, before, after))
		}
	}()
	for _, r := range rows {
		err := d.buffer(wt, r)
		after = held()
		if err != nil {
			return fmt.Errorf("could not buffer the row: %w", err)
		}
	}
	if planned, err = spendutil.PlanFold(d.ctx, wt, d.env.Environ, homes, nil, false); err != nil {
		return err
	}
	paths, err := spendutil.WritePlannedFiles(planned)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return errors.New("no row")
	}
	if _, ok := d.git(wt, append([]string{"add", "--"}, paths...)...); !ok {
		return fmt.Errorf("could not stage the row in %s", paths[0])
	}
	commit := []string{"commit", "-q", "--only", "-m", fmt.Sprintf("tracker: spend %s %s", row.ID, row.Phase), "--"}
	if _, said, ok := d.gitRaw(wt, append(commit, paths...)...); !ok {
		return fmt.Errorf("%s: %s", paths[0], strings.TrimSpace(said))
	}
	if err := spendutil.WritePlannedBuffer(wt, planned); err != nil {
		d.warn("dispatch: the row is committed and its buffer line could not be taken out: %v", err)
	}
	for _, r := range rows {
		stateutil.LiveSpent(d.ctx, d.env, r.ID, r.Phase, r.Model, &r.Tokens, r.Wall, r.Wall) // AI seconds are the row's wall
	}
	return nil
}

// record writes what a step's attempts spent: in the item's ledger now when it may take a row, else as pending for the run that can. An author's
// rows hold no minutes, because the author's skill records its own; a reviewer's hold the attempt's, because no skill does.
func (d *dispatcher) record(st *State, id, phase string, attempts []Attempt, note string, reviewer bool, cwd string) {
	d.recordWithNotes(st, id, phase, attempts, note, nil, reviewer, cwd)
}

func (d *dispatcher) recordWithNotes(st *State, id, phase string, attempts []Attempt, note string, attemptNotes []string, reviewer bool, cwd string) {
	if phase == "code-review" {
		d.recordFinalReview(id, attempts, note, attemptNotes, cwd)
		return
	}
	var members []string
	if strings.HasPrefix(id, "R") {
		// the members as the step's own worktree holds them, which a rafting pull request may not have merged yet
		if raw, err := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(itemDir(cwd, id)), id+".md")); err == nil {
			members = frontmatter.IDList(cli.LenientFront(string(raw))["issues"])
		}
	}
	for _, a := range attempts {
		if a.Tokens <= 0 {
			continue
		}
		row := Row{ID: id, Phase: phase, Tokens: a.Tokens, Model: a.Model, Note: note, Wall: a.Wall, CPU: a.CPU, Members: members}
		if reviewer {
			row.Minutes = a.Minutes
		}
		state := d.stateOnMain(id)
		switch {
		case phase == "deliver":
			st.Pending = append(st.Pending, row)
		case state != "" && state != string(store.StateBacklog): // no run writes it while the item is outside the backlog, so it is said now
			d.warn("dispatch: UNRECORDED spend: %s (%s); ./zn dispatch status %s lists it", spendutil.PendingLine(row), dispatch.PendingFate(id, phase, state, len(members) > 0), id)
			st.Pending = append(st.Pending, row)
		default:
			if err := d.publishMeasured(row); err != nil {
				d.warn("dispatch: could not record %s's %s row (%v): kept as pending", id, phase, err)
				d.warn("dispatch: UNRECORDED spend: %s; ./zn dispatch status %s lists it", spendutil.PendingLine(row), id)
				st.Pending = append(st.Pending, row)
				continue
			}
			d.say("spend: %s %s %d tokens %s", id, phase, a.Tokens, a.Model)
		}
	}
}

// recordFinalReview puts one code-review row per token-spending attempt (plus an unmeasured-tokens row if the winning ok attempt spent 0) in the
// author's measure buffer and prints the commit command using the winning ok attempt's model (or the last token-spending attempt's model).
func (d *dispatcher) recordFinalReview(id string, attempts []Attempt, note string, attemptNotes []string, cwd string) {
	okIdx := -1
	okModel := ""
	lastTokenModel := ""
	for i, a := range attempts {
		if a.Outcome == dispatch.OutcomeOK && a.Model != "" {
			okIdx = i
			okModel = a.Model
		}
		if a.Tokens > 0 && a.Model != "" {
			lastTokenModel = a.Model
		}
	}
	winningModel := okModel
	if winningModel == "" {
		winningModel = lastTokenModel
	}
	if winningModel == "" {
		return
	}
	d.say(`record: ./zn commit -m "%s: %s" --phase code-review --model %s`, id, note, winningModel)
	noteAt := func(i int) string {
		if i < len(attemptNotes) && attemptNotes[i] != "" {
			return attemptNotes[i]
		}
		return note
	}
	for i, a := range attempts {
		if a.Tokens <= 0 || a.Model == "" {
			continue
		}
		row := Row{ID: id, Phase: "code-review", Tokens: a.Tokens, Model: a.Model, Note: noteAt(i), Wall: a.Wall, CPU: a.CPU}
		if err := d.buffer(cwd, row); err != nil {
			d.warn("dispatch: the final review's row could not be buffered in %s: %v", cwd, err)
		}
	}
	if okIdx >= 0 && attempts[okIdx].Tokens == 0 {
		a := attempts[okIdx]
		row := Row{ID: id, Phase: "code-review", Tokens: 0, Model: a.Model, Note: noteAt(okIdx), Wall: a.Wall, CPU: a.CPU}
		if err := d.buffer(cwd, row); err != nil {
			d.warn("dispatch: the final review's row could not be buffered in %s: %v", cwd, err)
		}
	}
}

// flushRows writes the rows whose item may take them now and returns the others. A row that fails again is kept and said.
func (d *dispatcher) flushRows(rows []Row) []Row {
	var keep []Row
	for _, row := range rows {
		if !dispatch.RowWritable(row.ID, row.Phase, d.stateOnMain(row.ID), len(row.Members) > 0) {
			keep = append(keep, row)
			continue
		}
		if err := d.publishMeasured(row); err != nil {
			d.warn("dispatch: %s's pending %s row still can't be written (%v)", row.ID, row.Phase, err)
			keep = append(keep, row)
			continue
		}
		d.say("spend: %s %s %d tokens %s (pending, now written)", row.ID, row.Phase, row.Tokens, row.Model)
	}
	return keep
}

// flush writes the pending rows of st, and those of its item that a nested run of any item kept, as a review its author started does. Another
// item's own state is its own run's, under its lock, and a run still going keeps its rows. The state on disk follows each time rows were
// written, so a run that dies later does not write them again.
func (d *dispatcher) flush(st *State) error {
	if waiting := len(st.Pending); waiting > 0 {
		st.Pending = d.flushRows(st.Pending)
		if len(st.Pending) < waiting {
			if err := save(st); err != nil {
				return err
			}
		}
	}
	for _, dir := range spendutil.DispatchRuns(d.home) {
		rel, err := filepath.Rel(d.home, dir)
		if err != nil || dir == st.Dir || !strings.Contains(filepath.ToSlash(rel), "/") {
			continue
		}
		other := loadAt("", dir)
		if other.Outcome == outcomeRunning {
			continue
		}
		var mine, rest []Row
		for _, row := range other.Pending {
			if row.ID == st.ID {
				mine = append(mine, row)
			} else {
				rest = append(rest, row)
			}
		}
		if len(mine) == 0 {
			continue
		}
		if kept := d.flushRows(mine); len(kept) < len(mine) {
			other.Pending = append(rest, kept...)
			if err := save(other); err != nil {
				return err
			}
		}
	}
	return nil
}
