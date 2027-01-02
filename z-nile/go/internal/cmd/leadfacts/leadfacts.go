// Package leadfacts reads the facts internal/leadtime splits a ticket's lead time with: the history's windows, the owner's rulings,
// the document's Open-to-the-human versions, the spend rows and this machine's dispatch logs. It is the edge; leadtime stays pure.
package leadfacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/rulings"
	"znile/internal/cmd/spendutil"
	"znile/internal/dispatch"
	"znile/internal/leadtime"
	"znile/internal/store"
)

// Input is where the facts are read: the checkout, its environment, its tracker, its history on HEAD (spendutil.HistoryRead) and
// the dispatch home of its main checkout ("" when there is none).
type Input struct {
	Ctx          context.Context
	Root         string
	Env          []string
	Tracker      *store.Tracker
	History      *spendutil.ParsedHistory
	DispatchHome string
}

// Skip is a closed ticket with no lead time, and why.
type Skip struct {
	ID  string
	Why string
}

// Why a closed ticket has no lead time.
const (
	NoStart  = "no first commit of its document in the history"
	NoEnd    = "no closing commit in the history"
	Backward = "it closes before its first commit"
)

// Facts are the tickets read, the closed tickets skipped, and how many spend rows inside the tickets gave no span.
type Facts struct {
	Tickets []leadtime.Ticket
	Skipped []Skip
	NoSpan  int
}

// Window is the closed lead-time window of a done item: from the commit that first added its document in its current life to its
// closing commit; false with the reason when the history has no such window.
func Window(in Input, item store.Item) (leadtime.Window, string) {
	w := leadtime.Window{ID: item.ID, Project: projectOf(in, item)}
	if in.History == nil {
		return w, NoStart
	}
	start, ok := in.History.FirstAt[item.ID]
	if !ok {
		return w, NoStart
	}
	end, ok := in.History.DoneAt[item.ID]
	if !ok {
		return w, NoEnd
	}
	w.Start, w.End = int64(start), int64(end)
	if w.End < w.Start {
		return w, Backward
	}
	return w, ""
}

func projectOf(in Input, item store.Item) string {
	if p, ok := in.Tracker.Registry.ProjectOf(item.Root); ok {
		return p.Name
	}
	return item.Root
}

// Collect reads the lead-time facts of the done items among items, in their order.
func Collect(in Input, items []store.Item) (Facts, error) {
	var out Facts
	type pending struct {
		item store.Item
		w    leadtime.Window
	}
	var todo []pending
	needRoots := make(map[string]bool)
	needIDs := make(map[string]bool)
	for _, item := range items {
		if item.Kind != store.KindIssue || item.State != store.StateDone {
			continue
		}
		w, why := Window(in, item)
		if why != "" {
			out.Skipped = append(out.Skipped, Skip{ID: item.ID, Why: why})
			continue
		}
		todo = append(todo, pending{item: item, w: w})
		if raw, err := os.ReadFile(filepath.Join(in.Root, filepath.FromSlash(item.Doc))); err == nil {
			if total, _ := leadtime.Bullets(string(raw)); total > 0 {
				needRoots[item.Root] = true
				needIDs[item.ID] = true
			}
		}
	}
	var batchedDocs map[string][]leadtime.DocVersion
	if len(needIDs) > 0 {
		var err error
		batchedDocs, err = batchDocVersions(in, needRoots, needIDs)
		if err != nil {
			return out, err
		}
	}
	for _, p := range todo {
		t, noSpan, err := ticketWithDocs(in, p.item, p.w, batchedDocs)
		if err != nil {
			return out, err
		}
		out.Tickets = append(out.Tickets, t)
		out.NoSpan += noSpan
	}
	return out, nil
}

// Ticket reads every span of item inside w, open or closed, and its quota availability; it also gives how many of its spend rows
// gave no span.
func Ticket(in Input, item store.Item, w leadtime.Window) (leadtime.Ticket, int, error) {
	return ticketWithDocs(in, item, w, nil)
}

func ticketWithDocs(in Input, item store.Item, w leadtime.Window, batchedDocs map[string][]leadtime.DocVersion) (leadtime.Ticket, int, error) {
	t := leadtime.Ticket{Window: w}
	abs := filepath.Join(in.Root, filepath.FromSlash(item.Dir))
	rs, err := rulings.Load(abs)
	if err != nil {
		return t, 0, err
	}
	var approvals []int64
	for _, r := range rs {
		if r.Kind == rulings.Approval {
			approvals = append(approvals, r.At)
		}
	}
	var prepared []int64
	if in.History != nil {
		for _, sp := range in.History.Spells[item.ID] {
			if strings.SplitN(sp.State, "-", 2)[0] == "prepared" {
				if at, ok := spendutil.ParseISOSeconds(sp.From); ok {
					prepared = append(prepared, int64(at))
				}
			}
		}
	}
	t.Spans = append(t.Spans, leadtime.ApprovalSpans(prepared, approvals)...)

	var versions []leadtime.DocVersion
	if batchedDocs != nil {
		versions = batchedDocs[item.ID]
	} else {
		versions, err = docVersions(in, item)
		if err != nil {
			return t, 0, err
		}
	}
	t.Spans = append(t.Spans, leadtime.OpenSpans(versions, approvals, w.End)...)

	rows, err := spendutil.RowsIn(abs)
	if err != nil {
		return t, 0, err
	}
	noSpan := 0
	for _, r := range rows {
		s, ok := leadtime.SpendSpan(SpendRow(r))
		if !ok {
			noSpan++
			continue
		}
		t.Spans = append(t.Spans, s)
	}

	d, err := readDispatch(in, item)
	if err != nil {
		return t, 0, err
	}
	spans, q := leadtime.DispatchSpans(d, w)
	t.Spans = append(t.Spans, spans...)
	t.Quota = q
	return t, noSpan, nil
}

var runsRe = regexp.MustCompile(`^(\d+) runs\b`)

// SpendRow is the lead time's view of one spend row: its end, its measured wall (none when its unmeasured cell names wall), typed
// minutes only for a row with no measured cell at all, whether its tokens or AI were not read, and how many runs it sums.
func SpendRow(r spendutil.Row) leadtime.SpendRow {
	out := leadtime.SpendRow{Phase: r.Phase, Runs: 1}
	if at, err := time.Parse("2006-01-02 15:04", r.When); err == nil {
		out.End = at.Unix()
	} else {
		out.Runs = 0 // a row with no time has no span
		return out
	}
	flags := "," + strings.ReplaceAll(r.Unmeasured, " ", "") + ","
	if r.Wall != nil && !strings.Contains(flags, ",wall,") {
		out.Wall = r.Wall
	}
	measured := r.Wall != nil || r.CPU != nil || r.AI != nil || r.Test != nil || r.Unmeasured != ""
	if !measured {
		out.Typed = r.Minutes
	}
	out.Unread = strings.Contains(flags, ",tokens,") || strings.Contains(flags, ",ai,")
	if m := runsRe.FindStringSubmatch(r.Subject); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 1 {
			out.Runs = n
		}
	}
	return out
}

// docVersions reads every committed text of item's document on HEAD, in any folder, when its current text has an Open-to-the-human
// bullet; none otherwise.
func docVersions(in Input, item store.Item) ([]leadtime.DocVersion, error) {
	raw, err := os.ReadFile(filepath.Join(in.Root, filepath.FromSlash(item.Doc)))
	if err != nil {
		return nil, err
	}
	if total, _ := leadtime.Bullets(string(raw)); total == 0 {
		return nil, nil
	}
	out, _, code, err := cli.GitRun(in.Ctx, in.Root, in.Env, "log", "--reverse", "--format=@@C %cI %H", "--name-only", "--no-renames", "--",
		":(glob)"+item.Root+"/issues/**/"+item.ID+".md")
	if err != nil || code != 0 {
		return nil, fmt.Errorf("%s: the history of its document could not be read", item.ID)
	}
	type ref struct {
		at   int64
		spec string
	}
	var refs []ref
	var at int64
	var sha string
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "@@C "); ok {
			when, h, _ := strings.Cut(rest, " ")
			s, _ := spendutil.ParseISOSeconds(when)
			at, sha = int64(s), h
			continue
		}
		if line = strings.TrimSpace(line); line != "" && sha != "" {
			refs = append(refs, ref{at, sha + ":" + line})
		}
	}
	specs := make([]string, 0, len(refs))
	for _, r := range refs {
		specs = append(specs, r.spec)
	}
	blobs, err := guardutil.BatchBlobs(in.Ctx, in.Root, in.Env, specs)
	if err != nil {
		return nil, err
	}
	vs := make([]leadtime.DocVersion, 0, len(refs))
	for _, r := range refs {
		if text, ok := blobs[r.spec]; ok { // a commit that deleted the file has no text there
			vs = append(vs, leadtime.DocVersion{At: r.at, Text: text})
		}
	}
	return vs, nil
}

// batchDocVersions reads committed document history for every needed item ID in one git log per project root
// and one BatchBlobs call, avoiding one git log subprocess per done ticket.
func batchDocVersions(in Input, roots map[string]bool, needIDs map[string]bool) (map[string][]leadtime.DocVersion, error) {
	type docRef struct {
		id   string
		at   int64
		spec string
	}
	var refs []docRef
	for root := range roots {
		out, _, code, err := cli.GitRun(in.Ctx, in.Root, in.Env, "log", "--reverse", "--format=@@C %cI %H", "--name-only", "--no-renames", "--",
			":(glob)"+root+"/issues/**/*.md")
		if err != nil || code != 0 {
			return nil, fmt.Errorf("%s: the history of issue documents could not be read", root)
		}
		var at int64
		var sha string
		for _, line := range strings.Split(out, "\n") {
			if rest, ok := strings.CutPrefix(line, "@@C "); ok {
				when, h, _ := strings.Cut(rest, " ")
				s, _ := spendutil.ParseISOSeconds(when)
				at, sha = int64(s), h
				continue
			}
			if line = strings.TrimSpace(line); line != "" && sha != "" {
				base := filepath.Base(line)
				if id, ok := strings.CutSuffix(base, ".md"); ok && needIDs[id] {
					refs = append(refs, docRef{id: id, at: at, spec: sha + ":" + line})
				}
			}
		}
	}
	specs := make([]string, 0, len(refs))
	for _, r := range refs {
		specs = append(specs, r.spec)
	}
	blobs, err := guardutil.BatchBlobs(in.Ctx, in.Root, in.Env, specs)
	if err != nil {
		return nil, err
	}
	res := make(map[string][]leadtime.DocVersion, len(needIDs))
	for _, r := range refs {
		if text, ok := blobs[r.spec]; ok {
			res[r.id] = append(res[r.id], leadtime.DocVersion{At: r.at, Text: text})
		}
	}
	return res, nil
}

// readDispatch reads the run folders of item and of its raft, and the runs they dispatched, under the dispatch home.
func readDispatch(in Input, item store.Item) (leadtime.Dispatch, error) {
	var d leadtime.Dispatch
	if in.DispatchHome == "" {
		return d, nil
	}
	since, ok, err := dispatch.LoggedSince(in.DispatchHome)
	switch {
	case err != nil:
		d.Unreadable = true
	case ok:
		d.Since = since.Unix()
	}
	ids := []string{item.ID}
	if fm, ferr := in.Tracker.ReadFront(item.Doc); ferr == nil {
		if raft, _ := fm.Get("raft"); raft != "" {
			ids = append(ids, raft)
		}
	}
	for _, id := range ids {
		for _, dir := range runs(filepath.Join(in.DispatchHome, id)) {
			hasState := guardutil.IsFile(filepath.Join(dir, "state.json"))
			hasLog := guardutil.IsFile(filepath.Join(dir, dispatch.AttemptsFile))
			if !hasState && !hasLog {
				continue
			}
			d.Found = true
			if !hasLog {
				if attempted(filepath.Join(dir, "state.json")) {
					d.Unlogged = true
				}
				continue
			}
			rows, rerr := dispatch.ReadAttemptTimes(dir)
			if rerr != nil {
				d.Unreadable = true
				continue
			}
			for _, r := range rows {
				d.Attempts = append(d.Attempts, leadtime.Attempt{Start: r.Started.Unix(), End: r.Ended.Unix(), Outcome: r.Outcome, Questions: r.Questions})
			}
		}
	}
	return d, nil
}

// runs is dir and every folder under it that holds a run's state, a parent before its children.
func runs(dir string) []string {
	out := []string{dir}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		child := filepath.Join(dir, e.Name())
		if e.IsDir() && guardutil.IsFile(filepath.Join(child, "state.json")) {
			out = append(out, runs(child)...)
		}
	}
	return out
}

// attempted says whether a state.json records an attempt; one that does not parse is taken to.
func attempted(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return !errors.Is(err, os.ErrNotExist)
	}
	var st struct {
		History []json.RawMessage `json:"history"`
	}
	if json.Unmarshal(raw, &st) != nil {
		return true
	}
	return len(st.History) > 0
}
