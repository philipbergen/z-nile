package talk

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/board"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/store"
)

type liveSnap struct {
	Seq     int64        `json:"seq"`
	Workers []liveWorker `json:"workers"`
	Claims  []liveClaim  `json:"claims"`
}

type liveWorker struct {
	ID      string   `json:"id"`
	CLI     string   `json:"cli"`
	State   string   `json:"state"`
	Mode    string   `json:"mode"`
	Account string   `json:"account,omitempty"`
	Started float64  `json:"started"`
	Heard   float64  `json:"heard"`
	Can     []string `json:"can"`
}

type liveClaim struct {
	Unit     string  `json:"unit"`
	Activity string  `json:"activity"`
	Worker   string  `json:"worker"`
	Since    float64 `json:"since"`
}

type liveEvent struct {
	Seq      int64   `json:"seq"`
	At       float64 `json:"at"`
	Kind     string  `json:"kind"`
	Worker   string  `json:"worker,omitempty"`
	CLI      string  `json:"cli,omitempty"`
	Unit     string  `json:"unit,omitempty"`
	Activity string  `json:"activity,omitempty"`
	Action   string  `json:"action,omitempty"`
	Step     string  `json:"step,omitempty"`
	Outcome  string  `json:"outcome,omitempty"`
}

func resolveStateDir(repoRoot string, environ []string) string {
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "ZN_LIVE_DIR="); ok && v != "" {
			return v
		}
	}
	if d := livefacts.LiveDir(repoRoot, environ); d != "" {
		return d
	}
	return filepath.Join(repoRoot, ".cache", "live")
}

func loadTracker(repoRoot string) (*store.Tracker, projects.Registry, error) {
	reg, err := projects.Load(repoRoot)
	if err != nil {
		return nil, projects.Registry{}, err
	}
	return store.NewTracker(repoRoot, reg), reg, nil
}

func loadLiveSnap(stateDir string) (*liveSnap, error) {
	p := filepath.Join(stateDir, "snapshot.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var s liveSnap
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func loadLiveEvents(stateDir string) ([]liveEvent, error) {
	p := filepath.Join(stateDir, "events.jsonl")
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []liveEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev liveEvent
		if json.Unmarshal([]byte(line), &ev) == nil && ev.Seq > 0 {
			out = append(out, ev)
		}
	}
	return out, sc.Err()
}

func absRepoPath(repoRoot, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(repoRoot, filepath.FromSlash(p))
}

func findItem(repoRoot, id string) (store.Item, string, error) {
	tr, _, err := loadTracker(repoRoot)
	if err != nil {
		return store.Item{}, "", err
	}
	it, err := tr.Get(id)
	if err != nil {
		return store.Item{}, "", fmt.Errorf("%s not found in tracker (checked backlog, active, done, and closed): %w", id, err)
	}
	out := *it
	out.Dir = absRepoPath(repoRoot, out.Dir)
	out.Doc = absRepoPath(repoRoot, out.Doc)
	return out, out.Dir, nil
}

func readGuesses(itemDir string) ([]query.Guess, string) {
	p := filepath.Join(itemDir, "guesses.md")
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, ""
	}
	raw := string(b)
	gs, err := query.ParseGuesses(raw)
	if err != nil {
		return nil, raw
	}
	return gs, raw
}

func readReviews(itemDir string) string {
	entries, err := os.ReadDir(itemDir)
	if err != nil {
		return ""
	}
	var names []string
	for _, e := range entries {
		nm := e.Name()
		if !e.IsDir() && strings.HasSuffix(nm, ".md") &&
			(strings.HasPrefix(nm, "idea-review-") ||
				strings.HasPrefix(nm, "design-review-") ||
				strings.HasPrefix(nm, "final-review-") ||
				strings.HasPrefix(nm, "review-")) {
			names = append(names, nm)
		}
	}
	slices.Sort(names)
	var b strings.Builder
	for _, nm := range names {
		raw, err := os.ReadFile(filepath.Join(itemDir, nm))
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "### %s\n\n%s\n\n", nm, strings.TrimSpace(string(raw)))
	}
	return strings.TrimSpace(b.String())
}

func readSpend(itemDir string) string {
	rows, err := spendutil.RowsIn(itemDir)
	if err != nil || len(rows) == 0 {
		if raw, rerr := os.ReadFile(filepath.Join(itemDir, "spend.md")); rerr == nil {
			return strings.TrimSpace(string(raw))
		}
		return ""
	}
	var totalMin float64
	var totalTok int64
	var totalAdd, totalRem int
	var b strings.Builder
	b.WriteString("| When | Phase | Model | Min | Tokens | +/- |\n|---|---|---|---|---|---|\n")
	for _, r := range rows {
		totalMin += r.Minutes
		totalAdd += r.Added
		totalRem += r.Removed
		tokStr := "-"
		if r.Tokens != nil {
			totalTok += *r.Tokens
			tokStr = fmt.Sprintf("%d", *r.Tokens)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %.1f | %s | +%d/-%d |\n",
			r.When, r.Phase, r.Model, r.Minutes, tokStr, r.Added, r.Removed)
	}
	fmt.Fprintf(&b, "\nTotal: %.1f min, %d tokens, +%d/-%d lines (%d rows)\n",
		totalMin, totalTok, totalAdd, totalRem, len(rows))
	return strings.TrimSpace(b.String())
}

func countReviewRounds(itemDir string) (design, code int) {
	entries, err := os.ReadDir(itemDir)
	if err != nil {
		return 0, 0
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		nm := e.Name()
		if strings.HasPrefix(nm, "design-review-") {
			design++
		} else if strings.HasPrefix(nm, "final-review-") || strings.HasPrefix(nm, "review-") {
			code++
		}
	}
	return design, code
}

func pickCount(c board.Counts, slice string) float64 {
	switch slice {
	case "feature":
		return c.Feature
	case "defect":
		return c.Defect
	case "chore":
		return c.Chore
	default:
		return c.All
	}
}

func fmtPct(p *float64) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", *p)
}

func fmtSpread(s board.Spread) string {
	if s.N == 0 || s.Mean == nil || s.Median == nil {
		return fmt.Sprintf("n=%d", s.N)
	}
	return fmt.Sprintf("n=%d mean=%.1fd med=%.1fd", s.N, *s.Mean, *s.Median)
}

func readProvenance(itemDir string) string {
	raw, err := os.ReadFile(filepath.Join(itemDir, "provenance.md"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func loadProjectTributaries(repoRoot, projName string) (projects.Project, []query.Tributary, error) {
	reg, err := projects.Load(repoRoot)
	if err != nil {
		return projects.Project{}, nil, err
	}
	var proj projects.Project
	found := false
	for _, p := range reg.Projects {
		if p.Name == projName {
			proj = p
			found = true
			break
		}
	}
	if !found {
		return projects.Project{}, nil, fmt.Errorf("project %q not found in z-nile/projects.toml", projName)
	}
	tribPath := filepath.Join(repoRoot, filepath.FromSlash(proj.Root), "tributaries.toml")
	raw, err := os.ReadFile(tribPath)
	if err != nil {
		return proj, nil, fmt.Errorf("cannot read %s: %w", tribPath, err)
	}
	tribs, err := query.ParseTributaries(string(raw))
	if err != nil {
		return proj, nil, err
	}
	return proj, tribs, nil
}

// CheckExists verifies that the item named by a exists in the tracker or live daemon state.
func CheckExists(ctx context.Context, env guardutil.Env, a Address) error {
	_ = ctx
	stateDir := resolveStateDir(env.RepoRoot, env.Environ)
	switch a.Kind {
	case KindTicket, KindRaft:
		_, _, err := findItem(env.RepoRoot, a.ID)
		return err
	case KindGuess:
		_, dir, err := findItem(env.RepoRoot, a.ID)
		if err != nil {
			return err
		}
		gs, _ := readGuesses(dir)
		for _, g := range gs {
			if g.ID == a.Guess {
				return nil
			}
		}
		return fmt.Errorf("guess %s not found in %s/guesses.md", a.Guess, a.ID)
	case KindTheme:
		_, tribs, err := loadProjectTributaries(env.RepoRoot, a.Project)
		if err != nil {
			return err
		}
		for _, tr := range tribs {
			if tr.Name == a.Theme {
				return nil
			}
		}
		if a.Theme == "unsorted" {
			return nil
		}
		return fmt.Errorf("theme %q not found in %s/tributaries.toml", a.Theme, a.Project)
	case KindWorker:
		snap, err := loadLiveSnap(stateDir)
		if err != nil {
			return fmt.Errorf("worker %s not found: cannot read live snapshot (%v)", a.ID, err)
		}
		for _, w := range snap.Workers {
			if w.ID == a.ID {
				return nil
			}
		}
		return fmt.Errorf("worker %s not found in live snapshot", a.ID)
	case KindQueue:
		_, _, err := findItem(env.RepoRoot, a.ID)
		if err == nil {
			return nil
		}
		return fmt.Errorf("queued item %s not found in tracker or approvals queue", FormatAddress(a))
	case KindStat:
		if a.Measure == "rounds" || a.Measure == "tokens" {
			reg, err := projects.Load(env.RepoRoot)
			if err != nil {
				return err
			}
			for _, p := range reg.Projects {
				if p.Name == a.Slice {
					return nil
				}
			}
			return fmt.Errorf("project %q in %s not found in z-nile/projects.toml", a.Slice, FormatAddress(a))
		}
		return nil
	case KindEvent:
		evs, err := loadLiveEvents(stateDir)
		if err != nil {
			return fmt.Errorf("event %d not found: cannot read live events (%v)", a.Seq, err)
		}
		for _, ev := range evs {
			if ev.Seq == a.Seq {
				return nil
			}
		}
		return fmt.Errorf("event %d not found in live events log", a.Seq)
	default:
		return fmt.Errorf("unsupported address kind %q", a.Kind)
	}
}

// CollectContext gathers real markdown context sections for a using existing single readers.
func CollectContext(ctx context.Context, env guardutil.Env, a Address) ([]ContextSection, error) {
	stateDir := resolveStateDir(env.RepoRoot, env.Environ)
	switch a.Kind {
	case KindTicket:
		return collectTicket(env.RepoRoot, a.ID)
	case KindRaft:
		return collectRaft(env.RepoRoot, a.ID)
	case KindGuess:
		return collectGuess(env.RepoRoot, a.ID, a.Guess)
	case KindTheme:
		return collectTheme(env.RepoRoot, a.Project, a.Theme)
	case KindWorker:
		return collectWorker(stateDir, a.ID)
	case KindQueue:
		return collectQueue(env.RepoRoot, stateDir, a)
	case KindStat:
		return collectStat(ctx, env, a)
	case KindEvent:
		return collectEvent(env.RepoRoot, stateDir, a.Seq)
	default:
		return nil, fmt.Errorf("unsupported address kind %q", a.Kind)
	}
}

func collectTicket(repoRoot, id string) ([]ContextSection, error) {
	it, dir, err := findItem(repoRoot, id)
	if err != nil {
		return nil, err
	}
	docBytes, err := os.ReadFile(it.Doc)
	if err != nil {
		return nil, err
	}
	sections := []ContextSection{
		{Heading: "Document (" + id + ")", Body: string(docBytes)},
	}
	_, guessesRaw := readGuesses(dir)
	if guessesRaw != "" {
		sections = append(sections, ContextSection{Heading: "Guesses", Body: guessesRaw})
	}
	if rev := readReviews(dir); rev != "" {
		sections = append(sections, ContextSection{Heading: "Reviews", Body: rev})
	}
	if sp := readSpend(dir); sp != "" {
		sections = append(sections, ContextSection{Heading: "Cost / Spend", Body: sp})
	}
	if prov := readProvenance(dir); prov != "" {
		sections = append(sections, ContextSection{Heading: "Provenance", Body: prov})
	}
	return sections, nil
}

func collectRaft(repoRoot, id string) ([]ContextSection, error) {
	it, dir, err := findItem(repoRoot, id)
	if err != nil {
		return nil, err
	}
	docBytes, err := os.ReadFile(it.Doc)
	if err != nil {
		return nil, err
	}
	sections := []ContextSection{
		{Heading: "Raft Document (" + id + ")", Body: string(docBytes)},
	}
	if tr, _, err := loadTracker(repoRoot); err == nil {
		if issues, err := tr.All(store.KindIssue); err == nil {
			var lines []string
			for _, iss := range issues {
				raw, rerr := os.ReadFile(absRepoPath(repoRoot, iss.Doc))
				if rerr != nil {
					continue
				}
				fm, ferr := frontmatter.Parse(string(raw))
				if ferr != nil {
					continue
				}
				if r, _ := fm.Get("raft"); r != id {
					continue
				}
				title, _ := fm.Get("title")
				risk, _ := fm.Get("risk")
				lines = append(lines, fmt.Sprintf("- %s (%s, risk=%s): %s", iss.ID, iss.State, risk, title))
			}
			if len(lines) > 0 {
				sections = append(sections, ContextSection{Heading: "Member Tickets", Body: strings.Join(lines, "\n")})
			}
		}
	}
	if rev := readReviews(dir); rev != "" {
		sections = append(sections, ContextSection{Heading: "Raft Reviews", Body: rev})
	}
	if sp := readSpend(dir); sp != "" {
		sections = append(sections, ContextSection{Heading: "Cost / Spend", Body: sp})
	}
	if prov := readProvenance(dir); prov != "" {
		sections = append(sections, ContextSection{Heading: "Provenance", Body: prov})
	}
	return sections, nil
}

func collectGuess(repoRoot, id, guessID string) ([]ContextSection, error) {
	it, dir, err := findItem(repoRoot, id)
	if err != nil {
		return nil, err
	}
	gs, guessesRaw := readGuesses(dir)
	var target *query.Guess
	for i := range gs {
		if gs[i].ID == guessID {
			target = &gs[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("guess %s not found in %s/guesses.md", guessID, id)
	}
	targetBody := fmt.Sprintf("ID: %s\nStep: %s\nWhen: %s\nOpen: %s\nChose: %s\nWhy: %s",
		target.ID, target.Step, target.When, target.Open, target.Chose, target.Why)
	sections := []ContextSection{
		{Heading: "Target Guess " + id + ":" + guessID, Body: targetBody},
	}
	if guessesRaw != "" {
		sections = append(sections, ContextSection{Heading: "All Guesses on " + id, Body: guessesRaw})
	}
	if docBytes, err := os.ReadFile(it.Doc); err == nil {
		sections = append(sections, ContextSection{Heading: "Parent Ticket (" + id + ")", Body: string(docBytes)})
	}
	return sections, nil
}

func collectTheme(repoRoot, projName, themeName string) ([]ContextSection, error) {
	proj, tribs, err := loadProjectTributaries(repoRoot, projName)
	if err != nil {
		return nil, err
	}
	purpose := ""
	for _, tr := range tribs {
		if tr.Name == themeName {
			purpose = tr.Purpose
			break
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Project: %s (%s)\nTheme: %s\nPurpose: %s\n", proj.Name, proj.Root, themeName, purpose)

	var done, inFlight, waiting, notStarted int
	var raftLines, ticketLines []string
	if tr, _, err := loadTracker(repoRoot); err == nil {
		if rafts, err := tr.All(store.KindRaft); err == nil {
			for _, r := range rafts {
				if r.Root != proj.Root {
					continue
				}
				raw, err := os.ReadFile(absRepoPath(repoRoot, r.Doc))
				if err != nil {
					continue
				}
				fm, err := frontmatter.Parse(string(raw))
				if err != nil {
					continue
				}
				tName, _ := fm.Get("tributary")
				if tName == "" {
					tName = "unsorted"
				}
				if tName != themeName {
					continue
				}
				title, _ := fm.Get("title")
				switch r.State {
				case store.StateDone:
					done++
				case store.StateActive:
					inFlight++
				default:
					notStarted++
				}
				raftLines = append(raftLines, fmt.Sprintf("- %s (%s): %s", r.ID, r.State, title))
			}
		}
		if issues, err := tr.All(store.KindIssue); err == nil {
			for _, iss := range issues {
				if iss.Root != proj.Root {
					continue
				}
				raw, err := os.ReadFile(absRepoPath(repoRoot, iss.Doc))
				if err != nil {
					continue
				}
				fm, err := frontmatter.Parse(string(raw))
				if err != nil {
					continue
				}
				tName, _ := fm.Get("tributary")
				if tName == "" {
					tName = "unsorted"
				}
				if tName != themeName {
					continue
				}
				if rv, _ := fm.Get("raft"); rv != "" {
					continue
				}
				title, _ := fm.Get("title")
				design, _ := fm.Get("design")
				switch iss.State {
				case store.StateDone:
					done++
				case store.StateActive:
					inFlight++
				default:
					if design == "ready" {
						waiting++
					} else {
						notStarted++
					}
				}
				ticketLines = append(ticketLines, fmt.Sprintf("- %s (%s, design=%s): %s", iss.ID, iss.State, design, title))
			}
		}
	}
	fmt.Fprintf(&b, "Counts: done=%d in-flight=%d waiting-approval=%d not-started=%d\n", done, inFlight, waiting, notStarted)
	if len(raftLines) > 0 {
		fmt.Fprintf(&b, "\n### Rafts\n%s\n", strings.Join(raftLines, "\n"))
	}
	if len(ticketLines) > 0 {
		fmt.Fprintf(&b, "\n### Raftless Tickets\n%s\n", strings.Join(ticketLines, "\n"))
	}
	return []ContextSection{{Heading: "Theme " + projName + "/" + themeName, Body: strings.TrimSpace(b.String())}}, nil
}

func collectWorker(stateDir, workerID string) ([]ContextSection, error) {
	snap, err := loadLiveSnap(stateDir)
	if err != nil {
		return nil, fmt.Errorf("worker %s not found: cannot read live snapshot (%v)", workerID, err)
	}
	var wk *liveWorker
	for i := range snap.Workers {
		if snap.Workers[i].ID == workerID {
			wk = &snap.Workers[i]
			break
		}
	}
	if wk == nil {
		return nil, fmt.Errorf("worker %s not found in live snapshot", workerID)
	}
	var claims []string
	for _, c := range snap.Claims {
		if c.Worker == workerID {
			claims = append(claims, fmt.Sprintf("- %s (%s) since %.0f", c.Unit, c.Activity, c.Since))
		}
	}
	body := fmt.Sprintf("ID: %s\nCLI: %s\nState: %s\nMode: %s\nAccount: %s\nCan: %s\nClaims:\n%s",
		wk.ID, wk.CLI, wk.State, wk.Mode, wk.Account, strings.Join(wk.Can, ", "), strings.Join(claims, "\n"))
	sections := []ContextSection{{Heading: "Worker " + workerID, Body: body}}
	if evs, err := loadLiveEvents(stateDir); err == nil {
		var mine []string
		for i := len(evs) - 1; i >= 0 && len(mine) < 10; i-- {
			if evs[i].Worker == workerID {
				mine = append(mine, fmt.Sprintf("- seq %d %s unit=%s activity=%s outcome=%s",
					evs[i].Seq, evs[i].Kind, evs[i].Unit, evs[i].Activity, evs[i].Outcome))
			}
		}
		if len(mine) > 0 {
			sections = append(sections, ContextSection{Heading: "Recent Events", Body: strings.Join(mine, "\n")})
		}
	}
	return sections, nil
}

func collectQueue(repoRoot, stateDir string, a Address) ([]ContextSection, error) {
	sections := []ContextSection{
		{Heading: "Queue Entry", Body: fmt.Sprintf("Address: %s\nBase ID: %s\nActivity: %s", FormatAddress(a), a.ID, a.Activity)},
	}
	if it, _, err := findItem(repoRoot, a.ID); err == nil {
		if docBytes, err := os.ReadFile(it.Doc); err == nil {
			sections = append(sections, ContextSection{Heading: "Backing Item (" + a.ID + ")", Body: string(docBytes)})
		}
	}
	if snap, err := loadLiveSnap(stateDir); err == nil {
		var lines []string
		for _, c := range snap.Claims {
			if c.Unit == a.ID {
				lines = append(lines, fmt.Sprintf("- held by %s (%s)", c.Worker, c.Activity))
			}
		}
		if len(lines) > 0 {
			sections = append(sections, ContextSection{Heading: "Live Claims", Body: strings.Join(lines, "\n")})
		}
	}
	return sections, nil
}

func collectStat(ctx context.Context, env guardutil.Env, a Address) ([]ContextSection, error) {
	today := time.Now().UTC().Format("2006-01-02")
	hist := spendutil.HistoryRead(ctx, env.RepoRoot, env.Environ)
	if hist != nil && hist.Today != "" {
		today = hist.Today
	}
	tr, reg, err := loadTracker(env.RepoRoot)
	if err != nil {
		return nil, err
	}
	sliceRoot := ""
	for _, p := range reg.Projects {
		if p.Name == a.Slice {
			sliceRoot = p.Root
			break
		}
	}
	if a.Measure == "rounds" || a.Measure == "tokens" {
		days := 90
		switch a.Range {
		case "30d":
			days = 30
		case "90d":
			days = 90
		case "1y":
			days = 365
		case "all":
			days = 0
		}
		asOf := float64(time.Now().UTC().Unix())
		if a.Measure == "rounds" {
			var landed []board.Landed
			if hist != nil {
				rafts, _ := tr.All(store.KindRaft)
				raftByID := make(map[string]store.Item, len(rafts))
				for _, r := range rafts {
					raftByID[r.ID] = r
				}
				for id, at := range hist.DoneAt {
					if !strings.HasPrefix(id, "R") {
						continue
					}
					r, ok := raftByID[id]
					if !ok || (sliceRoot != "" && r.Root != sliceRoot) {
						continue
					}
					design, code := countReviewRounds(absRepoPath(env.RepoRoot, r.Dir))
					landed = append(landed, board.Landed{At: at, Design: design, Code: code})
				}
			}
			w := board.RoundsByWeek(landed, asOf, days)
			var b strings.Builder
			fmt.Fprintf(&b, "| Week | %s |\n|---|---|\n", a.Measure)
			for i, lbl := range w.Labels {
				total := 0.0
				for _, ser := range w.Series {
					if i < len(ser.Values) && ser.Values[i] != nil {
						total += *ser.Values[i]
					}
				}
				fmt.Fprintf(&b, "| %s | %.0f |\n", lbl, total)
			}
			return []ContextSection{{Heading: "Stat " + FormatAddress(a), Body: b.String()}}, nil
		}
		var rows []board.TokenRow
		items, _ := tr.All(store.KindIssue)
		for _, it := range items {
			if sliceRoot != "" && it.Root != sliceRoot {
				continue
			}
			srows, err := spendutil.RowsIn(absRepoPath(env.RepoRoot, it.Dir))
			if err != nil {
				continue
			}
			for _, row := range srows {
				if at, ok := board.RowInstant(row.When); ok && row.Tokens != nil {
					rows = append(rows, board.TokenRow{At: at, Phase: row.Phase, Tokens: *row.Tokens, Model: row.Model})
				}
			}
		}
		w := board.TokensByWeek(rows, asOf, days)
		var b strings.Builder
		fmt.Fprintf(&b, "| Week | Tokens |\n|---|---|\n")
		for i, lbl := range w.Labels {
			total := 0.0
			for _, ser := range w.Series {
				if i < len(ser.Values) && ser.Values[i] != nil {
					total += *ser.Values[i]
				}
			}
			fmt.Fprintf(&b, "| %s | %.0f |\n", lbl, total)
		}
		return []ContextSection{{Heading: "Stat " + FormatAddress(a), Body: b.String()}}, nil
	}

	var statsItems []board.StatsItem
	var statsSpends []board.StatsSpend
	issues, _ := tr.All(store.KindIssue)
	for _, it := range issues {
		docBytes, err := os.ReadFile(absRepoPath(env.RepoRoot, it.Doc))
		if err != nil {
			continue
		}
		fm, err := frontmatter.Parse(string(docBytes))
		if err != nil {
			continue
		}
		typ, _ := fm.Get("type")
		if typ != "feature" && typ != "defect" && typ != "chore" {
			continue
		}
		opened, _ := fm.Get("created")
		si := board.StatsItem{ID: it.ID, Type: typ, Opened: opened}
		if hist != nil {
			si.Closed = hist.Closed[it.ID]
			si.Spells = hist.Spells[it.ID]
		}
		statsItems = append(statsItems, si)
		if srows, err := spendutil.RowsIn(absRepoPath(env.RepoRoot, it.Dir)); err == nil {
			for _, r := range srows {
				if len(r.When) >= 10 {
					statsSpends = append(statsSpends, board.StatsSpend{
						Type:    typ,
						Day:     r.When[:10],
						Added:   r.Added,
						Removed: r.Removed,
						Minutes: r.Minutes,
					})
				}
			}
		}
	}
	st := board.StatsCompute(statsItems, statsSpends, today, hist != nil)
	var rows []board.StatsRow
	switch a.Range {
	case "month":
		rows = st.Views.Month
	case "quarter":
		rows = st.Views.Quarter
	case "year":
		rows = st.Views.Year
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Measure: %s\nSlice: %s\nRange: %s\nToday: %s\n\n", a.Measure, a.Slice, a.Range, today)
	switch a.Measure {
	case "ratios":
		fmt.Fprintf(&b, "| Bucket | Defect Count %% | Defect Time %% | Chore Count %% | Chore Time %% |\n|---|---|---|---|---|\n")
		for _, r := range rows {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
				r.Bucket.Label, fmtPct(r.Ratios.DefectCount), fmtPct(r.Ratios.DefectTime), fmtPct(r.Ratios.ChoreCount), fmtPct(r.Ratios.ChoreTime))
		}
	case "durations":
		fmt.Fprintf(&b, "| State | %s |\n|---|---|\n", a.Slice)
		states := make([]string, 0, len(st.Durations))
		for k := range st.Durations {
			states = append(states, k)
		}
		slices.Sort(states)
		for _, k := range states {
			bt := st.Durations[k]
			var sp board.Spread
			switch a.Slice {
			case "feature":
				sp = bt.Feature
			case "defect":
				sp = bt.Defect
			case "chore":
				sp = bt.Chore
			default:
				sp = bt.All
			}
			fmt.Fprintf(&b, "| %s | %s |\n", k, fmtSpread(sp))
		}
	default:
		fmt.Fprintf(&b, "| Bucket | Opened | Closed | Net | Minutes | Added | Removed |\n|---|---|---|---|---|---|---|\n")
		for _, r := range rows {
			fmt.Fprintf(&b, "| %s | %.0f | %.0f | %.0f | %.1f | %.0f | %.0f |\n",
				r.Bucket.Label,
				pickCount(r.Opened, a.Slice),
				pickCount(r.Closed, a.Slice),
				pickCount(r.Net, a.Slice),
				pickCount(r.Minutes, a.Slice),
				pickCount(r.Added, a.Slice),
				pickCount(r.Removed, a.Slice))
		}
	}
	return []ContextSection{{Heading: "Stat " + FormatAddress(a), Body: b.String()}}, nil
}

func collectEvent(repoRoot, stateDir string, seq int64) ([]ContextSection, error) {
	evs, err := loadLiveEvents(stateDir)
	if err != nil {
		return nil, fmt.Errorf("event %d not found: cannot read live events (%v)", seq, err)
	}
	var target *liveEvent
	var neighbors []string
	for i := range evs {
		ev := evs[i]
		if ev.Seq == seq {
			target = &evs[i]
		}
		if ev.Seq >= seq-3 && ev.Seq <= seq+3 {
			neighbors = append(neighbors, fmt.Sprintf("- seq %d at=%.0f kind=%s worker=%s cli=%s unit=%s activity=%s outcome=%s",
				ev.Seq, ev.At, ev.Kind, ev.Worker, ev.CLI, ev.Unit, ev.Activity, ev.Outcome))
		}
	}
	if target == nil {
		return nil, fmt.Errorf("event %d not found in live events log", seq)
	}
	body := fmt.Sprintf("Seq: %d\nAt: %.0f\nKind: %s\nWorker: %s\nCLI: %s\nUnit: %s\nActivity: %s\nAction: %s\nStep: %s\nOutcome: %s",
		target.Seq, target.At, target.Kind, target.Worker, target.CLI, target.Unit, target.Activity, target.Action, target.Step, target.Outcome)
	sections := []ContextSection{
		{Heading: fmt.Sprintf("Event %d", seq), Body: body},
		{Heading: "Neighboring Events", Body: strings.Join(neighbors, "\n")},
	}
	if target.Unit != "" {
		if it, _, err := findItem(repoRoot, target.Unit); err == nil {
			if docBytes, err := os.ReadFile(it.Doc); err == nil {
				sections = append(sections, ContextSection{Heading: "Referenced Unit (" + target.Unit + ")", Body: string(docBytes)})
			}
		}
	}
	return sections, nil
}
