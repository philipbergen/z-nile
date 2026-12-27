// Package metrics implements the native Go handler for `./zn metrics`.
package metrics

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/lessons"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/store"
)

var (
	originSpendPathRe = regexp.MustCompile(`/([fdc]\d{4})/spend\.md$`)
)

// Run executes `./zn metrics` and returns its CLI exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	tp := e.TermProfile()
	dst := e.Stdout
	var buf bytes.Buffer
	if tp.Layout {
		e.Stdout = &buf
	}
	if err := run(ctx, e, args); err != nil {
		if tp.Layout && buf.Len() > 0 {
			fmt.Fprint(dst, tp.StyleMetrics(buf.String()))
		}
		return stateutil.WriteErr(e.Stderr, "metrics", err)
	}
	if tp.Layout && buf.Len() > 0 {
		fmt.Fprint(dst, tp.StyleMetrics(buf.String()))
	}
	return 0
}

type metricsRunner struct {
	ctx           context.Context
	e             guardutil.Env
	tr            *store.Tracker
	originChecked bool
	originSpend   map[string][]string
	originBody    map[string]string
	memberCache   map[string][]store.Item
	seenRows      map[string]bool
	cachedRows    map[string][]spendutil.Row
	busSpendReady bool
	busSpend      map[string][]spendutil.Row
}

type retiredRaft struct {
	id  string
	dir string
	doc string
}

type countedIssue struct {
	id      string
	kind    string
	raft    string
	profile string
	added   int
	removed int
	minutes float64
	tokens  int64
	rows    []spendutil.Row
}

func issueWorkProfile(rows []spendutil.Row) string {
	seen := ""
	for _, r := range rows {
		if r.WorkProfile == "" {
			continue
		}
		if seen == "" {
			seen = r.WorkProfile
		} else if seen != r.WorkProfile {
			return "mixed"
		}
	}
	if seen == "" {
		return "none"
	}
	return seen
}

func formatPct(num, den float64) string {
	if den <= 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", num*100.0/den)
}

func orderedProfileKeys(m map[string]bool) []string {
	var mid []string
	for k := range m {
		if k != "none" && k != "mixed" {
			mid = append(mid, k)
		}
	}
	sort.Strings(mid)
	out := make([]string, 0, len(m))
	if m["none"] {
		out = append(out, "none")
	}
	out = append(out, mid...)
	if m["mixed"] {
		out = append(out, "mixed")
	}
	return out
}

func (m *metricsRunner) readBatch(paths []string) {
	if len(paths) == 0 {
		return
	}
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = "origin/main:" + p
	}
	// A failed read keeps the blobs read before it, as the streamed reader always did: a ledger with no origin body is
	// compared as absent.
	got, _ := guardutil.BatchBlobs(m.ctx, m.e.RepoRoot, m.e.Environ, names)
	for i, p := range paths {
		if body, ok := got[names[i]]; ok {
			m.originBody[p] = body
		}
	}
}

func (m *metricsRunner) originBlobs(id string) ([]string, bool) {
	if !m.originChecked {
		m.originChecked = true
		herePhys, err1 := cli.PhysicalDir(m.e.RepoRoot)
		topOut, _, topCode, topErr := cli.GitRun(m.ctx, m.e.RepoRoot, m.e.Environ, "rev-parse", "--show-toplevel")
		if err1 == nil && topErr == nil && topCode == 0 {
			topPhys, err2 := cli.PhysicalDir(strings.TrimSpace(topOut))
			if err2 == nil && herePhys != "" && herePhys == topPhys {
				roots, rerr := stateutil.OriginRoots(m.ctx, m.e.RepoRoot, m.e.Environ)
				if rerr == nil {
					args := make([]string, 0, len(roots)+5)
					args = append(args, "ls-tree", "-r", "--name-only", "origin/main", "--")
					for _, r := range roots {
						args = append(args, r+"/issues")
					}
					listed, _, lCode, lErr := cli.GitRun(m.ctx, m.e.RepoRoot, m.e.Environ, args...)
					if lErr == nil && lCode == 0 {
						m.originSpend = make(map[string][]string)
						all := make([]string, 0)
						for _, p := range strings.Split(listed, "\n") {
							if p == "" {
								continue
							}
							if sm := originSpendPathRe.FindStringSubmatch(p); sm != nil {
								found := sm[1]
								m.originSpend[found] = append(m.originSpend[found], p)
								all = append(all, p)
							}
						}
						m.readBatch(all)
					}
				}
			}
		}
	}
	if m.originSpend == nil {
		return nil, false
	}
	return m.originSpend[id], true
}

func (m *metricsRunner) loadBusSpend() map[string][]spendutil.Row {
	if !m.busSpendReady {
		m.busSpendReady = true
		m.busSpend, _ = spendutil.ReadAllBusSpend(m.ctx, m.e.RepoRoot, m.e.Environ, true)
	}
	return m.busSpend
}

func (m *metricsRunner) ledgerRows(issue store.Item) ([]spendutil.Row, bool, error) {
	attach := func(rows []spendutil.Row) ([]spendutil.Row, bool, error) {
		absDir := filepath.Join(m.e.RepoRoot, filepath.FromSlash(issue.Dir))
		measured, err := spendutil.ReadMeasured(absDir)
		if err != nil {
			msg := strings.ReplaceAll(err.Error(), filepath.ToSlash(absDir), filepath.ToSlash(issue.Dir))
			return nil, false, stateutil.EngineErr(fmt.Errorf("%s", msg))
		}
		out := make([]spendutil.Row, 0, len(rows)+len(measured))
		out = append(out, rows...)
		out = append(out, measured...)
		lifeCut := spendutil.ItemLifeCut(filepath.Join(m.e.RepoRoot, filepath.FromSlash(issue.Doc)))
		busRows := m.loadBusSpend()[issue.ID]
		return spendutil.UnionRows(out, busRows, lifeCut), true, nil
	}

	relPath := issue.Dir + "/spend.md"
	absPath := filepath.Join(m.e.RepoRoot, filepath.FromSlash(relPath))
	var localRows []spendutil.Row
	localErr := ""
	if !guardutil.IsFile(absPath) {
		localRows = []spendutil.Row{}
	} else {
		raw, rerr := os.ReadFile(absPath)
		if rerr != nil {
			localErr = rerr.Error()
		} else if parsed, perr := spendutil.ParseLedger(string(raw)); perr != nil {
			localErr = perr.Error()
		} else {
			localRows = parsed.Rows
		}
	}

	blobs, hasOrigin := m.originBlobs(issue.ID)
	if !hasOrigin {
		if localErr != "" {
			fmt.Fprintf(m.e.Stderr, "metrics: %s does not parse (%s); skipped\n", relPath, localErr)
			return nil, false, nil
		}
		return attach(localRows)
	}
	if len(blobs) > 1 {
		fmt.Fprintf(m.e.Stderr, "metrics: %s spend.md appears twice on origin/main; skipped\n", issue.ID)
		return nil, false, nil
	}
	var originRows []spendutil.Row
	originErr := ""
	absent := len(blobs) == 0
	if !absent {
		blob := blobs[0]
		body, haveBody := m.originBody[blob]
		if !haveBody {
			shown, _, sCode, sErr := cli.GitRun(m.ctx, m.e.RepoRoot, m.e.Environ, "show", "origin/main:"+blob)
			if sErr != nil || sCode != 0 {
				fmt.Fprintf(m.e.Stderr, "metrics: origin/main:%s could not be read; using the working tree\n", blob)
				absent = true
			} else {
				body = shown
				haveBody = true
			}
		}
		if haveBody {
			if parsed, perr := spendutil.ParseLedger(body); perr != nil {
				originErr = perr.Error()
			} else {
				originRows = parsed.Rows
			}
		}
	}
	if localErr != "" && (absent || originErr != "") {
		fmt.Fprintf(m.e.Stderr, "metrics: %s does not parse (%s); skipped\n", relPath, localErr)
		if originErr != "" {
			fmt.Fprintf(m.e.Stderr, "metrics: origin/main:%s does not parse (%s); skipped\n", blobs[0], originErr)
		}
		return nil, false, nil
	}
	if localErr != "" && originRows != nil {
		fmt.Fprintf(m.e.Stderr, "metrics: %s does not parse (%s); using origin/main\n", relPath, localErr)
		return attach(originRows)
	}
	if originErr != "" {
		fmt.Fprintf(m.e.Stderr, "metrics: origin/main:%s does not parse (%s); using the working tree\n", blobs[0], originErr)
		return attach(localRows)
	}
	if absent || originRows == nil {
		return attach(localRows)
	}
	if spendutil.LedgerExtends(localRows, originRows) || spendutil.LedgerExtends(originRows, localRows) {
		if len(originRows) > len(localRows) {
			return attach(originRows)
		}
		return attach(localRows)
	}
	fmt.Fprintf(m.e.Stderr, "metrics: %s spend.md on origin/main and in the working tree have diverged; skipped\n", issue.ID)
	return nil, false, nil
}

func (m *metricsRunner) rowsOf(issue store.Item) ([]spendutil.Row, bool, error) {
	if m.seenRows[issue.ID] {
		rows, ok := m.cachedRows[issue.ID]
		return rows, ok, nil
	}
	m.seenRows[issue.ID] = true
	rows, ok, err := m.ledgerRows(issue)
	if err != nil {
		return nil, false, err
	}
	if ok {
		m.cachedRows[issue.ID] = rows
	}
	return rows, ok, nil
}

func (m *metricsRunner) members(raftID string) ([]store.Item, error) {
	if m.memberCache == nil {
		built := make(map[string][]store.Item)
		allIssues, err := m.tr.All(store.KindIssue)
		if err != nil {
			return nil, stateutil.EngineErr(err)
		}
		for _, issue := range allIssues {
			fm, ferr := m.tr.ReadFront(issue.Doc)
			if ferr != nil {
				return nil, stateutil.EngineErr(ferr)
			}
			if rid, _ := fm.Get("raft"); rid != "" {
				built[rid] = append(built[rid], issue)
			}
		}
		m.memberCache = built
	}
	return m.memberCache[raftID], nil
}

func (m *metricsRunner) dirPaths(relDir string) []string {
	abs := filepath.Join(m.e.RepoRoot, filepath.FromSlash(relDir))
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, ent := range entries {
		out = append(out, relDir+"/"+ent.Name())
	}
	return out
}

func (m *metricsRunner) designRoundsIn(relDir string) int {
	d, _ := spendutil.CountReviewRounds(m.dirPaths(relDir))
	return d
}

func (m *metricsRunner) codeRoundsIn(relDir string) int {
	_, c := spendutil.CountReviewRounds(m.dirPaths(relDir))
	return c
}

func (m *metricsRunner) raftDesignRounds(raft store.Item) (int, error) {
	n := m.designRoundsIn(raft.Dir)
	ms, err := m.members(raft.ID)
	if err != nil {
		return 0, err
	}
	for _, mem := range ms {
		n += m.designRoundsIn(mem.Dir)
	}
	return n, nil
}

func (m *metricsRunner) retiredRafts() []retiredRaft {
	out := make([]retiredRaft, 0)
	for _, root := range m.tr.Registry.Roots() {
		baseRel := root + "/rafts/" + stateutil.RetiredFolder
		baseAbs := filepath.Join(m.e.RepoRoot, filepath.FromSlash(baseRel))
		if !guardutil.IsDir(baseAbs) {
			continue
		}
		entries, err := os.ReadDir(baseAbs)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			name := ent.Name()
			docRel := baseRel + "/" + name + "/" + name + ".md"
			if store.IsRaftID(name) && guardutil.IsFile(filepath.Join(m.e.RepoRoot, filepath.FromSlash(docRel))) {
				out = append(out, retiredRaft{
					id:  name,
					dir: baseRel + "/" + name,
					doc: docRel,
				})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

func (m *metricsRunner) addedAt(paths []string) (int64, bool) {
	args := append([]string{"log", "--diff-filter=A", "--format=%ct", "--"}, paths...)
	out, _, code, err := cli.GitRun(m.ctx, m.e.RepoRoot, m.e.Environ, args...)
	if err != nil || code != 0 {
		return 0, false
	}
	var first int64
	found := false
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		if n, perr := strconv.ParseInt(strings.TrimSpace(line), 10, 64); perr == nil {
			if !found || n < first {
				first = n
				found = true
			}
		}
	}
	return first, found
}

func (m *metricsRunner) approvalSummary(item store.Item) string {
	path := filepath.Join(m.e.RepoRoot, filepath.FromSlash(item.Dir), query.ApprovalFile)
	if !guardutil.IsFile(path) {
		return fmt.Sprintf("Approvals for %s: 0 (re-approvals 0).", item.ID)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Sprintf("Approvals for %s: unreadable (%s).", item.ID, err.Error())
	}
	rows, perr := query.ParseApproval(string(raw))
	if perr != nil {
		return fmt.Sprintf("Approvals for %s: unreadable (%s).", item.ID, perr.Error())
	}
	reapp := 0
	if len(rows) > 0 {
		reapp = len(rows) - 1
	}
	return fmt.Sprintf("Approvals for %s: %d (re-approvals %d).", item.ID, len(rows), reapp)
}

func (m *metricsRunner) formatOf(relFirst string) string {
	abs := filepath.Join(m.e.RepoRoot, filepath.FromSlash(relFirst))
	if !guardutil.IsFile(abs) {
		return "none"
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return "none"
	}
	if strings.Contains("\n"+string(raw), "\nConsequences:") {
		return "second-order"
	}
	return "classic"
}

func showSeconds(n float64, open bool) string {
	if open && n == 0 {
		return "unmeasured"
	}
	return fmt.Sprintf("%.3f", n)
}

func showTokens(n int64, open bool) string {
	if open && n == 0 {
		return "unmeasured"
	}
	return strconv.FormatInt(n, 10)
}

func metricsTenths(n float64) int64 {
	return int64(math.Floor(n*10 + 0.5))
}

func (m *metricsRunner) printLessons() (lessons.Tree, error) {
	tree, err := lessons.LoadTree(m.e.RepoRoot)
	if err != nil {
		return lessons.Tree{}, stateutil.EngineErr(err)
	}
	all := make([]lessons.Lesson, 0, len(tree.Lessons))
	for _, id := range guardutil.SortedKeys(tree.Lessons) {
		if l, _ := lessons.Parse(id, tree.Lessons[id]); l != nil {
			all = append(all, *l)
		}
	}
	fmt.Fprintln(m.e.Stdout, "\nFindings per lesson tag (harvested review findings; a finding counts once per tag).")
	fmt.Fprintln(m.e.Stdout, "| tag | findings | items |\n|---|---|---|")
	for _, c := range lessons.TagCounts(all, tree.Items) {
		fmt.Fprintf(m.e.Stdout, "| %s | %d | %d |\n", c.Tag, c.Findings, c.Items)
	}
	raftRounds := make([]lessons.RaftRounds, 0)
	allRafts, err := m.tr.All(store.KindRaft)
	if err != nil {
		return lessons.Tree{}, stateutil.EngineErr(err)
	}
	for _, raft := range allRafts {
		n, rerr := m.raftDesignRounds(raft)
		if rerr != nil {
			return lessons.Tree{}, rerr
		}
		if n > 0 {
			var start *int
			if fm, ferr := m.tr.ReadFront(raft.Doc); ferr == nil {
				if created, _ := fm.Get("created"); created != "" {
					if d, ok := lessons.Day(created); ok {
						dc := d
						start = &dc
					}
				}
			}
			raftRounds = append(raftRounds, lessons.RaftRounds{ID: raft.ID, Rounds: n, Start: start})
		}
	}
	for _, r := range m.retiredRafts() {
		n := m.designRoundsIn(r.dir)
		if n > 0 {
			var start *int
			if fm, ferr := m.tr.ReadFront(r.doc); ferr == nil {
				if created, _ := fm.Get("created"); created != "" {
					if d, ok := lessons.Day(created); ok {
						dc := d
						start = &dc
					}
				}
			}
			raftRounds = append(raftRounds, lessons.RaftRounds{ID: r.id, Rounds: n, Start: start})
		}
	}
	var cutoff *int
	if added, ok := m.addedAt([]string{"scripts/tracker/lessons.luau", "z-nile/engine/lessons.luau"}); ok {
		localDay := time.Unix(added, 0).Format("2006-01-02")
		if d, dok := lessons.Day(localDay); dok {
			dc := d
			cutoff = &dc
		}
	}
	before, after := lessons.RoundsSplit(raftRounds, cutoff)
	fmt.Fprintln(m.e.Stdout, "\nDesign rounds before and after lessons (a raft's created day against the day scripts/tracker/lessons.luau was added).")
	fmt.Fprintln(m.e.Stdout, "| | rafts | design rounds | rounds/raft |\n|---|---|---|---|")
	fmt.Fprintf(m.e.Stdout, "| before | %d | %d | %.1f |\n", before.Rafts, before.Rounds, before.Mean)
	fmt.Fprintf(m.e.Stdout, "| after | %d | %d | %.1f |\n", after.Rafts, after.Rounds, after.Mean)
	return tree, nil
}

func run(ctx context.Context, e guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, nil)
	includeActive := len(opts["--include-active"]) > 0
	tr, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	m := &metricsRunner{
		ctx:        ctx,
		e:          e,
		tr:         tr,
		originBody: make(map[string]string),
		seenRows:   make(map[string]bool),
		cachedRows: make(map[string][]spendutil.Row),
	}

	allIssues, err := tr.All(store.KindIssue)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	allRafts, err := tr.All(store.KindRaft)
	if err != nil {
		return stateutil.EngineErr(err)
	}

	type typeBucket struct {
		added   int
		minutes float64
		count   int
	}
	rows := make([]countedIssue, 0)
	byType := make(map[string]*typeBucket)
	for _, issue := range allIssues {
		if issue.State != store.StateDone && !(issue.State == store.StateActive && includeActive) {
			continue
		}
		parsed, ok, rerr := m.rowsOf(issue)
		if rerr != nil {
			return rerr
		}
		if !ok {
			continue
		}
		t := spendutil.SumLedger(parsed)
		cost := spendutil.CostLedger(parsed)
		ty, terr := tr.TypeOf(issue)
		if terr != nil {
			return stateutil.EngineErr(terr)
		}
		raftVal := ""
		if fm, ferr := tr.ReadFront(issue.Doc); ferr == nil {
			raftVal, _ = fm.Get("raft")
		}
		prof := issueWorkProfile(parsed)
		rows = append(rows, countedIssue{
			id:      issue.ID,
			kind:    ty,
			raft:    raftVal,
			profile: prof,
			added:   t.Added,
			removed: t.Removed,
			minutes: cost.Reported,
			tokens:  cost.Tokens,
			rows:    parsed,
		})
		if prof == "none" {
			b := byType[ty]
			if b == nil {
				b = &typeBucket{}
				byType[ty] = b
			}
			b.added += t.Added
			b.minutes += cost.Reported
			b.count++
		}
	}

	fmt.Fprintln(e.Stdout, "\nCost per issue (done, plus active with --include-active). Reported is typed minutes; wall, cpu, ai and test are measured seconds.")
	fmt.Fprintln(e.Stdout, "| issue | type | raft | +lines | -lines | reported | wall | cpu | tokens | ai | test | n |\n|---|---|---|---|---|---|---|---|---|---|---|---|")
	for _, r := range rows {
		cost := spendutil.CostLedger(r.rows)
		fmt.Fprintf(e.Stdout, "| %s | %s | %s | %d | %d | %.1f | %s | %s | %s | %s | %s | %d |\n",
			r.id, r.kind, r.raft, r.added, r.removed, cost.Reported,
			showSeconds(cost.Wall, false), showSeconds(cost.CPU, false),
			showTokens(cost.Tokens, cost.TokensOpen), showSeconds(cost.AI, cost.AIOpen),
			showSeconds(cost.Test, false), cost.N,
		)
	}

	fmt.Fprintln(e.Stdout, "\nTotals by type (reported minutes).")
	fmt.Fprintln(e.Stdout, "| type | issues | +lines | reported | minutes/issue |\n|---|---|---|---|---|")
	for _, ty := range []string{"feature", "defect", "chore"} {
		b := byType[ty]
		if b == nil {
			b = &typeBucket{}
		}
		per := 0.0
		if b.count > 0 {
			per = b.minutes / float64(b.count)
		}
		fmt.Fprintf(e.Stdout, "| %s | %d | %d | %.1f | %.1f |\n", ty, b.count, b.added, b.minutes, per)
	}

	costByProfile := make(map[string][]spendutil.Row)
	costProfileKeys := make(map[string]bool)
	for _, r := range rows {
		for _, sr := range r.rows {
			p := sr.WorkProfile
			if p == "" {
				p = "none"
			}
			costByProfile[p] = append(costByProfile[p], sr)
			costProfileKeys[p] = true
		}
	}
	fmt.Fprintln(e.Stdout, "\nCost by work profile (row-level; unprofiled rows are none).")
	fmt.Fprintln(e.Stdout, "| work profile | rows | +lines | reported | wall | cpu | tokens | ai | test |\n|---|---|---|---|---|---|---|---|---|")
	for _, p := range orderedProfileKeys(costProfileKeys) {
		gRows := costByProfile[p]
		t := spendutil.SumLedger(gRows)
		c := spendutil.CostLedger(gRows)
		fmt.Fprintf(e.Stdout, "| %s | %d | %d | %.1f | %s | %s | %s | %s | %s |\n",
			p, c.N, t.Added, c.Reported,
			showSeconds(c.Wall, false), showSeconds(c.CPU, false),
			showTokens(c.Tokens, c.TokensOpen), showSeconds(c.AI, c.AIOpen),
			showSeconds(c.Test, false),
		)
	}

	phaseMin := make(map[string]map[string]int64)
	phaseTok := make(map[string]int64)
	initPhase := func(p string) {
		phaseMin[p] = map[string]int64{"feature": 0, "defect": 0, "chore": 0}
		phaseTok[p] = 0
	}
	for _, p := range spendutil.Phases {
		initPhase(p)
	}
	for _, p := range spendutil.ExtraPhases {
		initPhase(p)
	}
	unlisted := make([]string, 0)
	for _, r := range rows {
		for _, row := range r.rows {
			th := metricsTenths(row.Minutes)
			if _, ok := phaseMin[row.Phase]; !ok {
				initPhase(row.Phase)
				unlisted = append(unlisted, row.Phase)
			}
			phaseMin[row.Phase][r.kind] += th
			if row.Tokens != nil {
				phaseTok[row.Phase] += *row.Tokens
			}
		}
	}
	fmt.Fprintln(e.Stdout, "\nSpend by phase (agent-minutes).")
	fmt.Fprintln(e.Stdout, "| phase | feature | defect | chore | all | tokens |\n|---|---|---|---|---|---|")
	phaseOrder := make([]string, 0, len(spendutil.Phases)+len(spendutil.ExtraPhases)+len(unlisted))
	phaseOrder = append(phaseOrder, spendutil.Phases...)
	phaseOrder = append(phaseOrder, spendutil.ExtraPhases...)
	sort.Strings(unlisted)
	phaseOrder = append(phaseOrder, unlisted...)
	for _, p := range phaseOrder {
		pm := phaseMin[p]
		all := pm["feature"] + pm["defect"] + pm["chore"]
		if !slices.Contains(spendutil.Phases, p) && all == 0 && phaseTok[p] == 0 {
			continue
		}
		fmt.Fprintf(e.Stdout, "| %s | %.1f | %.1f | %.1f | %.1f | %d |\n",
			p, float64(pm["feature"])/10.0, float64(pm["defect"])/10.0, float64(pm["chore"])/10.0, float64(all)/10.0, phaseTok[p])
	}

	fmt.Fprintln(e.Stdout, "\nSpend per raft by phase (rafts with at least one counted issue).")
	fmt.Fprintln(e.Stdout, "| raft | type | capture | prep | design-review | build | code-review | deliver | all | tokens |\n|---|---|---|---|---|---|---|---|---|---|")
	byRaft := make(map[string][]countedIssue)
	raftIDs := make([]string, 0)
	for _, r := range rows {
		if r.raft != "" {
			if _, ok := byRaft[r.raft]; !ok {
				raftIDs = append(raftIDs, r.raft)
			}
			byRaft[r.raft] = append(byRaft[r.raft], r)
		}
	}
	sort.Strings(raftIDs)
	for _, rid := range raftIDs {
		ty := "?"
		if raft, ferr := tr.Find(rid); ferr == nil && raft != nil {
			if rty, terr := tr.TypeOf(*raft); terr == nil {
				ty = rty
			}
		}
		tenthsByPhase := make(map[string]int64)
		var tokens, allTenths int64
		for _, r := range byRaft[rid] {
			for _, row := range r.rows {
				n := metricsTenths(row.Minutes)
				tenthsByPhase[row.Phase] += n
				allTenths += n
				if row.Tokens != nil {
					tokens += *row.Tokens
				}
			}
		}
		fmt.Fprintf(e.Stdout, "| %s | %s | %.1f | %.1f | %.1f | %.1f | %.1f | %.1f | %.1f | %d |\n",
			rid, ty,
			float64(tenthsByPhase["capture"])/10.0,
			float64(tenthsByPhase["prep"])/10.0,
			float64(tenthsByPhase["design-review"])/10.0,
			float64(tenthsByPhase["build"])/10.0,
			float64(tenthsByPhase["code-review"])/10.0,
			float64(tenthsByPhase["deliver"])/10.0,
			float64(allTenths)/10.0,
			tokens,
		)
	}

	fmt.Fprintln(e.Stdout, "\nDesign-review cost per round (every raft with a design-review file, members in any state).")
	fmt.Fprintln(e.Stdout, "| raft | design rounds | design-review minutes | minutes/round | tokens/round |\n|---|---|---|---|---|")
	for _, raft := range allRafts {
		rounds, rerr := m.raftDesignRounds(raft)
		if rerr != nil {
			return rerr
		}
		if rounds == 0 {
			continue
		}
		var th, tokens int64
		ms, merr := m.members(raft.ID)
		if merr != nil {
			return merr
		}
		for _, issue := range ms {
			parsed, ok, lerr := m.rowsOf(issue)
			if lerr != nil {
				return lerr
			}
			if !ok {
				continue
			}
			for _, row := range parsed {
				if row.Phase == "design-review" {
					th += metricsTenths(row.Minutes)
					if row.Tokens != nil {
						tokens += *row.Tokens
					}
				}
			}
		}
		mins := float64(th) / 10.0
		tokPerRound := int64(math.Floor(float64(tokens)/float64(rounds) + 0.5))
		fmt.Fprintf(e.Stdout, "| %s | %d | %.1f | %.1f | %d |\n", raft.ID, rounds, mins, mins/float64(rounds), tokPerRound)
	}
	for _, r := range m.retiredRafts() {
		rounds := m.designRoundsIn(r.dir)
		if rounds > 0 {
			fmt.Fprintf(e.Stdout, "| %s | %d | %.1f | %.1f | %d |\n", r.id, rounds, 0.0, 0.0, 0)
		}
	}

	fmt.Fprintln(e.Stdout, "\nMeasured per raft (sums of its counted issues).")
	fmt.Fprintln(e.Stdout, "| raft | reported | wall | cpu | tokens | ai | test | n |\n|---|---|---|---|---|---|---|---|")
	for _, rid := range raftIDs {
		all := make([]spendutil.Row, 0)
		for _, r := range byRaft[rid] {
			all = append(all, r.rows...)
		}
		cost := spendutil.CostLedger(all)
		fmt.Fprintf(e.Stdout, "| %s | %.1f | %s | %s | %s | %s | %s | %d |\n",
			rid, cost.Reported,
			showSeconds(cost.Wall, false), showSeconds(cost.CPU, false),
			showTokens(cost.Tokens, cost.TokensOpen), showSeconds(cost.AI, cost.AIOpen),
			showSeconds(cost.Test, false), cost.N,
		)
	}

	if len(pos) > 0 && pos[0] != "" {
		targetID := pos[0]
		item, ferr := tr.Find(targetID)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		var stageParsed []spendutil.Row
		hasStage := false
		if item != nil && item.Kind == store.KindIssue {
			parsed, ok, lerr := m.rowsOf(*item)
			if lerr != nil {
				return lerr
			}
			if ok {
				stageParsed = parsed
			} else {
				stageParsed = []spendutil.Row{}
			}
			hasStage = true
		} else if item != nil && item.Kind == store.KindRaft {
			stageRows := make([]spendutil.Row, 0)
			ms, merr := m.members(item.ID)
			if merr != nil {
				return merr
			}
			for _, member := range ms {
				part, ok, lerr := m.rowsOf(member)
				if lerr != nil {
					return lerr
				}
				if ok {
					stageRows = append(stageRows, part...)
				}
			}
			stageParsed = stageRows
			hasStage = true
		}
		if hasStage {
			fmt.Fprintf(e.Stdout, "\nStages for %s.\n", targetID)
			fmt.Fprintln(e.Stdout, "| stage | reported | wall | cpu | tokens | ai | test | n |\n|---|---|---|---|---|---|---|---|")
			stageOrder := make([]string, 0, len(spendutil.Phases)+len(spendutil.ExtraPhases))
			stageOrder = append(stageOrder, spendutil.Phases...)
			stageOrder = append(stageOrder, spendutil.ExtraPhases...)
			unlistedStages := make([]string, 0)
			for _, row := range stageParsed {
				if !slices.Contains(stageOrder, row.Phase) && !slices.Contains(unlistedStages, row.Phase) {
					unlistedStages = append(unlistedStages, row.Phase)
				}
			}
			sort.Strings(unlistedStages)
			stageOrder = append(stageOrder, unlistedStages...)
			for _, p := range stageOrder {
				group := make([]spendutil.Row, 0)
				for _, row := range stageParsed {
					if row.Phase == p {
						group = append(group, row)
					}
				}
				if len(group) == 0 {
					continue
				}
				cost := spendutil.CostLedger(group)
				fmt.Fprintf(e.Stdout, "| %s | %.1f | %s | %s | %s | %s | %s | %d |\n",
					p, cost.Reported,
					showSeconds(cost.Wall, false), showSeconds(cost.CPU, false),
					showTokens(cost.Tokens, cost.TokensOpen), showSeconds(cost.AI, cost.AIOpen),
					showSeconds(cost.Test, false), cost.N,
				)
			}
		}
		if item != nil && item.Kind == store.KindIssue {
			fmt.Fprintln(e.Stdout, m.approvalSummary(*item))
		} else if item != nil && item.Kind == store.KindRaft {
			ms, merr := tr.Members(item.ID)
			if merr != nil {
				return stateutil.EngineErr(merr)
			}
			for _, member := range ms {
				fmt.Fprintln(e.Stdout, m.approvalSummary(member))
			}
		}
	}

	fmt.Fprintln(e.Stdout, "\nReview rounds per raft (design-review-NNN.md and review-NNN.md files).")
	fmt.Fprintln(e.Stdout, "| raft | design rounds | code rounds | format |\n|---|---|---|---|")
	type roundRow struct {
		id   string
		line string
	}
	roundRows := make([]roundRow, 0, len(allRafts))
	for _, raft := range allRafts {
		first := raft.Dir + "/design-review-001.md"
		if !guardutil.IsFile(filepath.Join(e.RepoRoot, filepath.FromSlash(first))) {
			ms, merr := m.members(raft.ID)
			if merr != nil {
				return merr
			}
			for _, mem := range ms {
				cand := mem.Dir + "/design-review-001.md"
				if guardutil.IsFile(filepath.Join(e.RepoRoot, filepath.FromSlash(cand))) {
					first = cand
					break
				}
			}
		}
		dr, rerr := m.raftDesignRounds(raft)
		if rerr != nil {
			return rerr
		}
		roundRows = append(roundRows, roundRow{
			id:   raft.ID,
			line: fmt.Sprintf("| %s | %d | %d | %s |", raft.ID, dr, m.codeRoundsIn(raft.Dir), m.formatOf(first)),
		})
	}
	for _, r := range m.retiredRafts() {
		roundRows = append(roundRows, roundRow{
			id:   r.id,
			line: fmt.Sprintf("| %s | %d | %d | %s |", r.id, m.designRoundsIn(r.dir), m.codeRoundsIn(r.dir), m.formatOf(r.dir+"/design-review-001.md")),
		})
	}
	sort.Slice(roundRows, func(i, j int) bool { return roundRows[i].id < roundRows[j].id })
	for _, rr := range roundRows {
		fmt.Fprintln(e.Stdout, rr.line)
	}

	fmt.Fprintln(e.Stdout, "\nDesign rounds per issue (design-review-NNN.md in the issue's own folder, from z-design; c0116).")
	fmt.Fprintln(e.Stdout, "| issue | raft | design rounds |\n|---|---|---|")
	for _, issue := range allIssues {
		n := m.designRoundsIn(issue.Dir)
		if n > 0 {
			raftVal := ""
			if fm, ferr := tr.ReadFront(issue.Doc); ferr == nil {
				raftVal, _ = fm.Get("raft")
			}
			fmt.Fprintf(e.Stdout, "| %s | %s | %d |\n", issue.ID, raftVal, n)
		}
	}

	fmt.Fprintln(e.Stdout, "\nSize estimates (z-design's size: against the changed lines counted, for counted issues with one).")
	fmt.Fprintln(e.Stdout, "| issue | size | changed lines | ratio |\n|---|---|---|---|")
	for _, r := range rows {
		issue, ferr := tr.Find(r.id)
		if ferr != nil || issue == nil {
			continue
		}
		fm, rerr := tr.ReadFront(issue.Doc)
		if rerr != nil {
			continue
		}
		sizeVal, _ := fm.Get("size")
		if size, ok := stateutil.ParseSize(sizeVal); ok {
			changed := r.added + r.removed
			fmt.Fprintf(e.Stdout, "| %s | %d | %d | %.2f |\n", r.id, size, changed, float64(changed)/float64(size))
		}
	}

	lessonTree, err := m.printLessons()
	if err != nil {
		return err
	}

	m.printEscapes(lessonTree, includeActive)

	fmt.Fprintln(e.Stdout, "")
	defects := make([]spendutil.Defect, 0)
	reworkRows := make([]spendutil.ReworkRow, 0, len(rows))
	for _, r := range rows {
		if r.profile == "none" {
			reworkRows = append(reworkRows, spendutil.ReworkRow{ID: r.id, Type: r.kind, Added: r.added, Minutes: r.minutes})
		}
		if r.kind == "defect" {
			issue, _ := tr.Find(r.id)
			var front map[string]string
			docText := ""
			if issue != nil {
				if raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Doc))); rerr == nil {
					docText = string(raw)
					front = cli.LenientFront(docText)
				}
			}
			if front == nil {
				front = map[string]string{}
			}
			defects = append(defects, spendutil.Defect{
				ID:      r.id,
				Created: front["created"],
				Fixes:   spendutil.FixesOf(front),
				Ruled:   issue != nil && spendutil.IsRuled(front, docText),
			})
		}
	}
	doneDayRoot := cli.EnvLookup(e.Environ, "ZN_TOP")
	if doneDayRoot == "" {
		doneDayRoot = e.RepoRoot
	}
	doneDay := spendutil.HistoryDoneDays(ctx, doneDayRoot, e.Environ)
	verdicts := spendutil.ClassifyRework(defects, doneDay, func(id string) bool {
		fixed, _ := tr.Find(id)
		return fixed != nil && fixed.State == store.StateDone
	})
	for _, line := range spendutil.ReworkLines(reworkRows, verdicts, doneDay != nil) {
		fmt.Fprintln(e.Stdout, line)
	}

	classOf := make(map[string]spendutil.ReworkVerdict, len(verdicts))
	for _, v := range verdicts {
		classOf[v.ID] = v
	}
	type rwProfBucket struct {
		featCount int
		featAdded int
		featMin   float64
		shipCount int
		shipAdded int
		shipMin   float64
	}
	rwByProf := make(map[string]*rwProfBucket)
	rwProfKeys := make(map[string]bool)
	for _, r := range rows {
		b := rwByProf[r.profile]
		if b == nil {
			b = &rwProfBucket{}
			rwByProf[r.profile] = b
			rwProfKeys[r.profile] = true
		}
		if r.kind == "feature" {
			b.featCount++
			b.featAdded += r.added
			b.featMin += r.minutes
		} else if r.kind == "defect" {
			class := "unrecorded"
			if v, ok := classOf[r.id]; ok {
				class = v.Class
			}
			if class != "ruled" && class != "open" {
				b.shipCount++
				b.shipAdded += r.added
				b.shipMin += r.minutes
			}
		}
	}
	fmt.Fprintln(e.Stdout, "\nRework by work profile (issue-level; issues with multiple profiles are mixed).")
	fmt.Fprintln(e.Stdout, "| work profile | features | shipped defects | by lines | by issues | by agent time |\n|---|---|---|---|---|---|")
	for _, p := range orderedProfileKeys(rwProfKeys) {
		b := rwByProf[p]
		fmt.Fprintf(e.Stdout, "| %s | %d | %d | %s | %s | %s |\n",
			p, b.featCount, b.shipCount,
			formatPct(float64(b.shipAdded), float64(b.shipAdded+b.featAdded)),
			formatPct(float64(b.shipCount), float64(b.shipCount+b.featCount)),
			formatPct(b.shipMin, b.shipMin+b.featMin),
		)
	}

	if err := m.printSections(allIssues); err != nil {
		return err
	}

	if mainRoot, merr := cli.MainRoot(ctx, e.RepoRoot, e.Environ); merr == nil && mainRoot != "" {
		unrecorded := spendutil.PendingReport(spendutil.DispatchHomeAt(mainRoot), "")
		if len(unrecorded) > 0 {
			fmt.Fprintln(e.Stdout, "\nUnrecorded dispatcher spend (this machine only, not yet on a ledger and in no total above; `zn dispatch status <id>` says what becomes of each).")
			for _, line := range unrecorded {
				fmt.Fprintf(e.Stdout, "  %s\n", line)
			}
		}
	}
	return nil
}
