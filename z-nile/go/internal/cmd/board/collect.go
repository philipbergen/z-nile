package board

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"znile/internal/budget"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/ideawork"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/tributaryplan"
)

// collector turns what the reader read into the model, one part at a time.
type collector struct {
	*reader
	facts        checkoutFacts
	history      *spendutil.ParsedHistory // nil without git history
	m            *Model
	raftAt       map[string]int // index by id, into m.Rafts and the reader's rafts alike
	issueAt      map[string]int // index by id, into m.Issues and the reader's issues alike
	units        []DepUnit
	bands        map[string]int
	cyclic       []string
	unblocks     map[string]int
	budgetBroken bool
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func typeOf(value string) string {
	switch value {
	case "feature", "defect", "chore":
		return value
	}
	return ""
}

func statusOf(state, design string) string {
	if state == "done" || state == "active" {
		return state
	}
	if design == "ready" || design == "reviewed" {
		return design
	}
	return "draft"
}

// idsIn returns the words of a frontmatter list like `[f0100, c0090]`, sorted.
func idsIn(value string) []string {
	out := strings.FieldsFunc(value, func(c rune) bool {
		return !('0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z')
	})
	slices.Sort(out)
	return append([]string{}, out...)
}

func (c *collector) doneAt(id string) (at *float64, from string) {
	if c.history != nil {
		if t, ok := c.history.DoneAt[id]; ok {
			return &t, "history"
		}
	}
	return nil, ""
}

func (c *collector) activeAt(id string) *float64 {
	if c.history != nil {
		if t, ok := c.history.ActiveAt[id]; ok {
			return &t
		}
	}
	return nil
}

func (c *collector) sinceOf(id string) *float64 {
	if c.history == nil {
		return nil
	}
	spells := c.history.Spells[id]
	if len(spells) == 0 {
		return nil
	}
	last := spells[len(spells)-1]
	if last.To != "" {
		return nil
	}
	at, ok := spendutil.ParseISOSeconds(last.From)
	if !ok {
		return nil
	}
	return &at
}

func isClaimed(front map[string]string) bool {
	state, ok := cli.ParseStatus(front["status"])
	return ok && state == "preparing"
}

func spendOf(rows []spendutil.Row) Spend {
	out := Spend{Models: []string{}}
	for _, r := range rows {
		out.Minutes += r.Minutes
		if r.Tokens != nil {
			out.Tokens += *r.Tokens
		}
		out.Added += r.Added
		out.Removed += r.Removed
		if r.Model != "" && !slices.Contains(out.Models, r.Model) {
			out.Models = append(out.Models, r.Model)
		}
	}
	slices.Sort(out.Models)
	out.Minutes = math.Floor(float64(out.Minutes*10)+0.5) / 10
	return out
}

func (c *collector) addIssues() {
	for _, i := range c.issues {
		raft := i.front["raft"]
		if _, ok := c.raftAt[raft]; !ok {
			raft = ""
		}
		at, from := c.doneAt(i.id)
		risk, _ := query.ParseRiskLevel(i.front["risk"])
		assignees, _ := trackerfmt.ParseAssignees(i.front["assignees"])
		kind := typeOf(i.front["type"])
		c.m.Issues = append(c.m.Issues, Issue{
			ID:              i.id,
			Kind:            "issue",
			Type:            kind,
			Label:           kind,
			Title:           i.front["title"],
			State:           i.state,
			Design:          i.front["design"],
			Idea:            i.front["idea"],
			Status:          statusOf(i.state, i.front["design"]),
			Stage:           cli.EffectiveStatus(i.front, i.state),
			Blocked:         i.front["blocked"],
			BlockedQuestion: i.blockedQuestion,
			Raft:            raft,
			DependsOn:       idsIn(i.front["depends_on"]),
			InFlight:        i.state == "active",
			Questions:       i.asks,
			Claimed:         isClaimed(i.front),
			Asks:            i.asks,
			OwnLine:         i.front["tributary"],
			Work:            raft == "" && i.state != "done",
			Emergent:        i.front["emergent"] == "true",
			Waiting:         i.front["waits"] == "approval" && i.state != "done" && !fileExists(filepath.Join(c.dir, filepath.FromSlash(i.dir), query.ApprovalFile)),
			Found:           i.front["found"],
			Body:            i.body,
			Project:         i.project,
			DoneAt:          at,
			DoneFrom:        from,
			Risk:            risk,
			Assignees:       assignees,
			Since:           c.sinceOf(i.id),
			Spend:           spendOf(i.spend),
			Dispatch:        c.facts.dispatch[i.id],
		})
	}
}

// labelOf returns the one type of a raft's members, "mix" when they differ, else the raft's own type.
func (c *collector) labelOf(own string, members []string) string {
	label := ""
	for _, id := range members {
		switch t := c.issue(id).Type; {
		case t == "" || t == label:
		case label == "":
			label = t
		default:
			return "mix"
		}
	}
	if label == "" {
		return own
	}
	return label
}

func (c *collector) issue(id string) *Issue { return &c.m.Issues[c.issueAt[id]] }
func (c *collector) raft(id string) *Raft   { return &c.m.Rafts[c.raftAt[id]] }

func (c *collector) addRafts() {
	members := make(map[string][]string)
	for _, i := range c.m.Issues {
		if i.Raft != "" {
			members[i.Raft] = append(members[i.Raft], i.ID)
		}
	}
	for _, r := range c.rafts {
		for _, mid := range idsIn(r.front["issues"]) {
			if _, ok := c.issueAt[mid]; ok && !slices.Contains(members[r.id], mid) {
				members[r.id] = append(members[r.id], mid)
			}
		}
		own := typeOf(r.front["type"])
		stage := cli.EffectiveStatus(r.front, r.state)
		command := ""
		if r.state == "active" {
			command = "/z-code " + r.id
		} else if r.state == "backlog" && r.front["design"] == "ready" && stage == "prepared" {
			command = "/z-ready " + r.id
		}
		at, from := c.doneAt(r.id)
		active := c.activeAt(r.id)
		branch := c.facts.branchOf(r.id, active)
		c.m.Rafts = append(c.m.Rafts, Raft{
			ID:              r.id,
			Kind:            "raft",
			Type:            own,
			Label:           c.labelOf(own, members[r.id]),
			Title:           r.front["title"],
			State:           r.state,
			Design:          r.front["design"],
			Status:          statusOf(r.state, r.front["design"]),
			Stage:           stage,
			Blocked:         r.front["blocked"],
			BlockedQuestion: r.blockedQuestion,
			Single:          r.front["single"] == "true",
			Issues:          members[r.id],
			InFlight:        r.state == "active",
			Questions:       r.asks,
			Claimed:         isClaimed(r.front),
			ActiveAt:        active,
			Work:            r.state != "done" && len(members[r.id]) > 0,
			Command:         command,
			Body:            r.body,
			Project:         r.project,
			Launched:        branch != "",
			Branch:          branch,
			Worktree:        c.facts.worktrees[branch],
			DoneAt:          at,
			DoneFrom:        from,
			Dispatch:        c.facts.dispatch[r.id],
		})
	}
}

// linkRafts sets what each raft depends on through its members: other rafts, and issues in no raft, which block it but are no raft
// dependency.
func (c *collector) linkRafts() {
	loose := make(map[string]map[string]bool) // issue in no raft -> the rafts that depend on it
	for n := range c.m.Rafts {
		r := &c.m.Rafts[n]
		deps, blockers := make(map[string]bool), make(map[string]bool)
		for _, id := range r.Issues {
			for _, dep := range c.issue(id).DependsOn {
				if _, ok := c.issueAt[dep]; !ok {
					continue
				}
				switch target := c.issue(dep); {
				case target.Raft == r.ID:
				case target.Raft != "":
					deps[target.Raft] = true
					if c.raft(target.Raft).Status != "done" {
						blockers[target.Raft] = true
					}
				default:
					if loose[dep] == nil {
						loose[dep] = make(map[string]bool)
					}
					loose[dep][r.ID] = true
					if target.Status != "done" {
						blockers[dep] = true
					}
				}
			}
		}
		r.DependsOn = sortedSet(deps)
		r.BlockedBy = sortedSet(blockers)
		r.TopLevel = len(blockers) == 0
	}
	for _, r := range c.m.Rafts {
		for _, dep := range r.DependsOn {
			target := c.raft(dep)
			target.Dependents = append(target.Dependents, r.ID) // in id order, as the rafts are
		}
	}
	for id, rafts := range loose {
		c.issue(id).Dependents = sortedSet(rafts)
	}
}

// addFlow bands the open units by how many steps they are from workable.
func (c *collector) addFlow() {
	rafts, issues := []RaftNode{}, []IssueNode{}
	for _, r := range c.m.Rafts {
		node := RaftNode{ID: r.ID, Done: r.State == "done", Issues: r.Issues}
		for _, id := range r.Issues {
			node.DependsOn = append(node.DependsOn, c.issue(id).DependsOn...)
		}
		rafts = append(rafts, node)
	}
	for _, i := range c.m.Issues {
		issues = append(issues, IssueNode{ID: i.ID, Raft: i.Raft, Done: i.State == "done", DependsOn: i.DependsOn})
	}
	units := DepUnits(rafts, issues)
	bands, cyclic := DepBands(units)
	if len(cyclic) > 0 {
		c.problem("dependency cycle among: %s", strings.Join(cyclic, ", "))
	}
	unblocks := DepUnblocks(units)
	c.units, c.bands, c.cyclic, c.unblocks = units, bands, cyclic, unblocks
	byBand := make(map[int][]string)
	top := -1
	for _, u := range units {
		band := bands[u.ID]
		if _, ok := c.raftAt[u.ID]; ok {
			r := c.raft(u.ID)
			r.WaitsOn, r.Band, r.Unblocks = u.WaitsOn, &band, unblocks[u.ID]
		} else {
			i := c.issue(u.ID)
			i.WaitsOn, i.Band, i.Unblocks = u.WaitsOn, &band, unblocks[u.ID]
		}
		byBand[band] = append(byBand[band], u.ID)
		top = max(top, band)
	}
	for n := 0; n <= top; n++ {
		if len(byBand[n]) > 0 {
			cands := make([]tributaryplan.Candidate, 0, len(byBand[n]))
			for _, id := range byBand[n] {
				cands = append(cands, tributaryplan.Candidate{ID: id, Band: n, Unblocks: unblocks[id], Eligible: true})
			}
			c.m.Flow.Bands = append(c.m.Flow.Bands, FlowBand{N: n, IDs: tributaryplan.Rank(cands, nil)})
		}
	}
}

func (c *collector) budgetBlocked(themes []string) bool {
	if c.budgetBroken {
		return true
	}
	for _, t := range themes {
		if t == "" {
			t = query.TributaryUnsorted
		}
		if st, ok := c.m.Budgets[t]; ok && st.Blocked {
			return true
		}
	}
	return false
}

// addTributaryFlow computes per-tributary ranked Flow bands and eligible ID lists using tributaryplan.Rank.
// Must run after place() and addBudgets().
func (c *collector) addTributaryFlow() {
	cyclicSet := make(map[string]bool, len(c.cyclic))
	for _, id := range c.cyclic {
		cyclicSet[id] = true
	}
	unitProject := func(id string) (string, bool) {
		if _, ok := c.raftAt[id]; ok {
			return c.raft(id).Project, true
		}
		if _, ok := c.issueAt[id]; ok {
			return c.issue(id).Project, true
		}
		return "", false
	}
	unitThemes := func(id string) []string {
		if _, ok := c.raftAt[id]; ok {
			return c.raft(id).Themes
		}
		if _, ok := c.issueAt[id]; ok {
			return c.issue(id).Themes
		}
		return nil
	}
	unitEligible := func(id string) bool {
		if c.bands[id] != 0 || cyclicSet[id] {
			return false
		}
		if _, ok := c.raftAt[id]; ok {
			r := c.raft(id)
			if !r.Work || r.Asks || len(r.Holders) > 0 || r.Claimed || r.InFlight || r.Stage == "new" {
				return false
			}
			if r.State == "backlog" && c.budgetBlocked(r.Themes) {
				return false
			}
			return true
		}
		if idx, ok := c.issueAt[id]; ok {
			i := c.issue(id)
			if !i.Work || i.Asks || len(i.Holders) > 0 || i.Claimed || i.InFlight {
				return false
			}
			if i.Stage == "new" {
				raw := c.issues[idx]
				if stateutil.IdeaDesignRefusal(raw.rawDoc, raw.ideaReview, raw.hasIdeaReview, i.ID) != "" {
					return false
				}
			}
			if i.State == "backlog" && c.budgetBlocked(i.Themes) {
				return false
			}
			return true
		}
		return false
	}

	tribBands := make(map[string]map[string][]FlowBand)
	tribElig := make(map[string]map[string][]string)

	for _, p := range c.projects {
		tribSet := make(map[string]bool)
		for _, tr := range c.defined[p.Name] {
			if tr.Name != "" && tr.Name != query.TributaryEarlier {
				tribSet[tr.Name] = true
			}
		}
		for trib := range c.plans[p.Name] {
			if trib != "" && trib != query.TributaryEarlier {
				tribSet[trib] = true
			}
		}
		for _, u := range c.units {
			proj, ok := unitProject(u.ID)
			if !ok || proj != p.Name {
				continue
			}
			for _, t := range unitThemes(u.ID) {
				if t != "" && t != query.TributaryEarlier {
					tribSet[t] = true
				}
			}
		}
		if len(tribSet) == 0 {
			continue
		}
		tribs := sortedSet(tribSet)
		pBands := make(map[string][]FlowBand, len(tribs))
		pElig := make(map[string][]string, len(tribs))
		for _, trib := range tribs {
			planIDs := c.plans[p.Name][trib]
			// Eligible list uses the exact same DepClosure union as work.InTributary.
			closureSet := make(map[string]bool)
			ownByBand := make(map[int][]string)
			topBand := -1
			for _, u := range c.units {
				proj, ok := unitProject(u.ID)
				if !ok || proj != p.Name {
					continue
				}
				if !slices.Contains(unitThemes(u.ID), trib) {
					continue
				}
				for _, cid := range DepClosure(c.units, u.ID) {
					closureSet[cid] = true
				}
				isWork := false
				if _, ok := c.raftAt[u.ID]; ok {
					isWork = c.raft(u.ID).Work
				} else if _, ok := c.issueAt[u.ID]; ok {
					isWork = c.issue(u.ID).Work
				}
				if isWork {
					b := c.bands[u.ID]
					ownByBand[b] = append(ownByBand[b], u.ID)
					topBand = max(topBand, b)
				}
			}
			closureIDs := sortedSet(closureSet)
			eligCands := make([]tributaryplan.Candidate, 0, len(closureIDs))
			for _, id := range closureIDs {
				eligCands = append(eligCands, tributaryplan.Candidate{
					ID:       id,
					Band:     c.bands[id],
					Unblocks: c.unblocks[id],
					Eligible: unitEligible(id),
				})
			}
			pElig[trib] = tributaryplan.Rank(eligCands, planIDs)

			bands := []FlowBand{}
			for n := 0; n <= topBand; n++ {
				ids := ownByBand[n]
				if len(ids) == 0 {
					continue
				}
				if n == 0 {
					var elig, inelig []tributaryplan.Candidate
					for _, id := range ids {
						cand := tributaryplan.Candidate{ID: id, Band: 0, Unblocks: c.unblocks[id], Eligible: true}
						if unitEligible(id) {
							elig = append(elig, cand)
						} else {
							inelig = append(inelig, cand)
						}
					}
					ordered := append(tributaryplan.Rank(elig, planIDs), tributaryplan.Rank(inelig, planIDs)...)
					bands = append(bands, FlowBand{N: 0, IDs: ordered})
					continue
				}
				cands := make([]tributaryplan.Candidate, 0, len(ids))
				for _, id := range ids {
					cands = append(cands, tributaryplan.Candidate{ID: id, Band: n, Unblocks: c.unblocks[id], Eligible: true})
				}
				bands = append(bands, FlowBand{N: n, IDs: tributaryplan.Rank(cands, planIDs)})
			}
			pBands[trib] = bands
		}
		tribBands[p.Name] = pBands
		tribElig[p.Name] = pElig
	}
	if len(tribBands) > 0 {
		c.m.Flow.TributaryBands = tribBands
		c.m.Flow.TributaryEligible = tribElig
	}
}

// place sets each unit's tributary and themes, who holds it, whether it waits on the owner, and since when it is claimed. Rafts come
// first, over every project, so that a member of a raft in another project takes its raft's tributary.
func (c *collector) place() {
	held := c.facts.live.Holders()
	for n := range c.m.Issues {
		i := &c.m.Issues[n]
		i.Holders = held[i.ID]
	}
	for n, raw := range c.rafts {
		r := &c.m.Rafts[n]
		r.Tributary = c.tributaryOf(raw)
		r.Asks = raw.asks
		holders := make(map[string]bool)
		for _, label := range held[r.ID] {
			holders[label] = true
		}
		lines := []string{}
		for _, id := range r.Issues {
			member := c.issue(id)
			lines = append(lines, member.OwnLine)
			r.Asks = r.Asks || member.Questions
			for _, label := range member.Holders {
				holders[label] = true
			}
		}
		r.Themes = query.TributaryThemesOf(r.Tributary, lines)
		r.Holders = sortedSet(holders)
		if r.Work && len(r.Holders) == 0 {
			r.ClaimedAt = c.raftClaimedAt(raw, r)
		}
	}
	for n, raw := range c.issues {
		i := &c.m.Issues[n]
		if i.Raft != "" {
			i.Tributary = c.raft(i.Raft).Tributary
		} else {
			i.Tributary = c.tributaryOf(raw)
			if i.Work && i.Claimed && len(i.Holders) == 0 {
				i.ClaimedAt = c.claimedOn(raw)
			}
		}
		i.Themes = []string{i.Tributary}
	}
}

// raftClaimedAt returns the oldest day a raft's own stamp or that of one of its members was written (ISO days sort as text).
func (c *collector) raftClaimedAt(raw rawItem, r *Raft) string {
	days := []string{}
	if r.Claimed {
		days = append(days, c.claimedOn(raw))
	}
	for _, id := range r.Issues {
		if c.issue(id).Claimed {
			days = append(days, c.claimedOn(c.issues[c.issueAt[id]]))
		}
	}
	days = slices.DeleteFunc(days, func(d string) bool { return d == "" })
	if len(days) == 0 {
		return ""
	}
	return slices.Min(days)
}

// countTributaries counts each project's units (a raft, or an issue in no raft) by where they stand. The page has no approval fact, so
// it asks the rule without one; an open raft with no members is no work; a raft counts once in each theme it belongs to.
func (c *collector) countTributaries() {
	for _, p := range c.projects {
		members := []query.TributaryMember{}
		for _, r := range c.m.Rafts {
			if r.Project != p.Name || (r.State != "done" && !r.Work) {
				continue
			}
			standing := query.ClassifyUnit(query.UnitFact{Done: r.State == "done", Active: r.InFlight, Asks: r.Asks, Holders: len(r.Holders)})
			for _, name := range r.Themes {
				members = append(members, query.TributaryMember{Tributary: name, Standing: standing})
			}
		}
		for _, i := range c.m.Issues {
			if i.Project == p.Name && i.Raft == "" {
				members = append(members, query.TributaryMember{
					Tributary: i.Tributary,
					Standing:  query.ClassifyUnit(query.UnitFact{Done: i.State == "done", Active: i.InFlight, Asks: i.Asks, Holders: len(i.Holders)}),
				})
			}
		}
		c.m.Tributaries[p.Name] = query.CountTributaries(c.defined[p.Name], members)
	}
}

func (g *Groups) add(id string, done, ready bool) {
	switch {
	case done:
		g.Done = append(g.Done, id)
	case ready:
		g.Ready = append(g.Ready, id)
	default:
		g.Not = append(g.Not, id)
	}
}

// addViews groups the items by what can be done with them, and gives each open issue its next command.
func (c *collector) addViews() {
	for _, r := range c.m.Rafts {
		c.m.Views.Rafts.add(r.ID, r.State == "done", r.Command != "")
		c.m.Home[r.ID] = r.ID
	}
	for n := range c.m.Issues {
		i := &c.m.Issues[n]
		ready := i.Raft != "" && c.raft(i.Raft).Command != ""
		if i.State != "done" {
			if ready {
				i.Command = c.raft(i.Raft).Command
			} else if i.Raft == "" {
				i.Command = "/z-design " + i.ID
			}
		}
		c.m.Views.Issues.add(i.ID, i.State == "done", ready)
		c.m.Home[i.ID] = i.ID
	}
}

// dateDone dates the done items that history leaves undated (a compaction ended their dated life, or there is no history) by their
// newest spend row, a raft by its members': a field no id change rewrites.
func (c *collector) dateDone() {
	newest := make(map[string]float64)
	for n, raw := range c.issues {
		for _, row := range raw.spend {
			if at, ok := RowInstant(row.When); ok && at > newest[raw.id] {
				newest[raw.id] = at
			}
		}
		i := &c.m.Issues[n]
		if at := newest[raw.id]; at > 0 && i.State == "done" && i.DoneAt == nil {
			i.DoneAt, i.DoneFrom = &at, "spend"
		}
	}
	for n := range c.m.Rafts {
		r := &c.m.Rafts[n]
		if r.State != "done" || r.DoneAt != nil {
			continue
		}
		latest := 0.0
		for _, id := range r.Issues {
			latest = math.Max(latest, newest[id])
		}
		if latest > 0 {
			r.DoneAt, r.DoneFrom = &latest, "spend"
		}
	}
}

func (c *collector) addColumns() error {
	cards := make(map[string]map[string][]ColumnCard)
	for _, p := range c.projects {
		cards[p.Name] = make(map[string][]ColumnCard)
	}
	for n := range c.m.Issues {
		i := &c.m.Issues[n]
		column, err := ColumnOf(i.Stage, i.Raft != "" && c.raft(i.Raft).Launched)
		if err != nil {
			return fmt.Errorf("%s: %w", i.ID, err)
		}
		i.Column, i.Age = column, Age(i.DoneAt, c.facts.asOf)
		cards[i.Project][column] = append(cards[i.Project][column], ColumnCard{ID: i.ID, Raft: i.Raft})
	}
	for _, p := range c.projects {
		c.m.Columns[p.Name] = make(map[string][]ColumnBand)
		for _, column := range boardColumns {
			c.m.Columns[p.Name][column] = BandsOf(cards[p.Name][column])
		}
	}
	return nil
}

// countRounds counts the review rounds of each raft: its folder, its members' and those of the rafts retired into it, followed to the
// raft that kept them.
func (c *collector) countRounds() error {
	files := make(map[string][]string)
	add := func(raft, dir string) error {
		names, err := c.reviewFiles(dir)
		files[raft] = append(files[raft], names...)
		return err
	}
	for _, r := range c.rafts {
		if err := add(r.id, r.dir); err != nil {
			return err
		}
	}
	for n, i := range c.issues {
		if raft := c.m.Issues[n].Raft; raft != "" {
			if err := add(raft, i.dir); err != nil {
				return err
			}
		}
	}
	keeperOf := make(map[string]string)
	for _, r := range c.retired {
		keeperOf[r.id] = r.keeper
	}
	for _, r := range c.retired {
		keeper := r.keeper
		for hops := 0; keeperOf[keeper] != "" && hops < 100; hops++ { // a keeper chain that loops ends here
			keeper = keeperOf[keeper]
		}
		if err := add(keeper, r.dir); err != nil {
			return err
		}
	}
	for n := range c.m.Rafts {
		r := &c.m.Rafts[n]
		r.Rounds.Design, r.Rounds.Code = spendutil.CountReviewRounds(files[r.ID])
	}
	return nil
}

// weeklyChart draws a weekly chart and the caption that names what the picture cannot show by itself: the unit the axis was scaled to,
// and the series when there is only one (the chart draws a legend from two).
func weeklyChart(id, title, rawUnit string, raw Weekly) (svg, caption string) {
	w, unit := Scaled(raw, rawUnit)
	if unit != "rounds" {
		caption = ", " + unit
	}
	if len(w.Series) == 1 {
		caption += ": " + w.Series[0].Label
	}
	return ChartSVG(w.Series, ChartOptions{ID: id, Title: title, Unit: unit, Labels: w.Labels, Kind: "stacked"}), caption
}

func (c *collector) addCharts() {
	for _, p := range c.projects {
		landed, rows := []Landed{}, []TokenRow{}
		for _, r := range c.m.Rafts {
			if r.Project == p.Name && r.State == "done" && r.DoneAt != nil {
				landed = append(landed, Landed{At: *r.DoneAt, Design: r.Rounds.Design, Code: r.Rounds.Code})
			}
		}
		for _, i := range c.issues {
			if i.project != p.Name {
				continue
			}
			for _, row := range i.spend {
				if at, ok := RowInstant(row.When); ok && row.Tokens != nil {
					rows = append(rows, TokenRow{At: at, Phase: row.Phase, Tokens: *row.Tokens, Model: row.Model})
				}
			}
		}
		pc := ProjectCharts{
			Rounds:   map[string]string{},
			Tokens:   map[string]string{},
			Captions: ChartCaptions{Rounds: map[string]string{}, Tokens: map[string]string{}},
		}
		if asOf := c.facts.asOf; asOf != nil {
			for _, r := range chartRanges {
				pc.Rounds[r.Key], pc.Captions.Rounds[r.Key] = weeklyChart(p.Name+"/rounds/"+r.Key,
					"Review rounds by week (rafts landed that week)", "rounds", RoundsByWeek(landed, *asOf, r.Days))
				pc.Tokens[r.Key], pc.Captions.Tokens[r.Key] = weeklyChart(p.Name+"/tokens/"+r.Key,
					"Review tokens by model (design-review and code-review)", "tokens", TokensByWeek(rows, *asOf, r.Days))
			}
		}
		c.m.Charts[p.Name] = pc
	}
}

// addStats computes the statistics as of the day of HEAD's commit, or of the newest dated row when there is no history.
func (c *collector) addStats() {
	items, spends := []StatsItem{}, []StatsSpend{}
	latest := ""
	for _, i := range c.issues {
		kind := typeOf(i.front["type"])
		if kind == "" {
			continue
		}
		item := StatsItem{ID: i.id, Type: kind, Opened: rowDayRe.FindString(i.front["created"])}
		latest = max(latest, item.Opened)
		if c.history != nil {
			item.Closed, item.Spells = c.history.Closed[i.id], c.history.Spells[i.id]
		}
		items = append(items, item)
		for _, row := range i.spend {
			if day := rowDayRe.FindString(row.When); day != "" {
				latest = max(latest, day)
				spends = append(spends, StatsSpend{Type: kind, Day: day, Added: row.Added, Removed: row.Removed, Minutes: row.Minutes})
			}
		}
	}
	today := latest
	if c.history != nil && c.history.Today != "" {
		today = c.history.Today
	}
	c.m.Stats = StatsCompute(items, spends, today, c.history != nil)
}

// collect reads the tracker of the checkout env.RepoRoot into the model of its board, and the documents the model leaves out.
func collect(ctx context.Context, env guardutil.Env) (*Model, []livefacts.Dropped, error) {
	m, dropped, _, err := collectWithSnapshot(ctx, env)
	return m, dropped, err
}

func collectWithSnapshot(ctx context.Context, env guardutil.Env) (*Model, []livefacts.Dropped, *store.Snapshot, error) {
	r := &reader{
		ctx:     ctx,
		dir:     env.RepoRoot,
		env:     env.Environ,
		defined: map[string][]query.Tributary{},
		broken:  map[string]bool{},
		plans:   map[string]map[string][]string{},
	}
	if err := r.read(); err != nil {
		return nil, nil, nil, err
	}
	c := &collector{
		reader:  r,
		facts:   readFacts(ctx, env),
		history: spendutil.HistoryRead(ctx, r.dir, r.env),
		raftAt:  map[string]int{},
		issueAt: map[string]int{},
	}
	c.m = &Model{
		Tributaries: map[string][]query.TributaryRow{},
		Home:        map[string]string{},
		InitialView: "flow",
		Projects:    r.projects,
		Columns:     map[string]map[string][]ColumnBand{},
		Charts:      map[string]ProjectCharts{},
		AsOf:        c.facts.asOf,
		Live:        c.facts.live,
		History:     c.history != nil,
		Windows:     doneWindows,
		Window:      doneWindow,
		Ranges:      chartRanges,
		Range:       defaultRange,
		NoPass:      c.facts.noPass,
		Kzone:       c.facts.kzone,
	}
	for n, raft := range r.rafts {
		c.raftAt[raft.id] = n
	}
	for n, issue := range r.issues {
		c.issueAt[issue.id] = n
	}
	if c.history != nil {
		for _, w := range c.history.Warnings {
			c.problem("history: %s", w)
		}
	}
	c.addIssues()
	c.addRafts()
	c.linkRafts()
	c.addFlow()
	c.place()
	c.countTributaries()
	c.addViews()
	c.dateDone()
	if err := c.addColumns(); err != nil {
		return nil, nil, nil, err
	}
	if err := c.countRounds(); err != nil {
		return nil, nil, nil, err
	}
	c.addCharts()
	c.addStats()
	c.addBudgets()
	c.addTributaryFlow()
	snap := r.snapshot()
	r.allIss = nil
	for i := range r.issues {
		r.issues[i].rawDoc = ""
	}
	entries, problems := readProvenance(ctx, r.dir, r.env, c.provItems(), c.history != nil || spendutil.AtTop(ctx, r.dir, r.env))
	for n := range c.m.Issues {
		c.m.Issues[n].Provenance = entries[c.m.Issues[n].ID]
	}
	for n := range c.m.Rafts {
		c.m.Rafts[n].Provenance = entries[c.m.Rafts[n].ID]
	}
	for _, d := range r.dropped {
		c.m.Closed = append(c.m.Closed, ClosedItem{
			ID:        d.ID,
			Kind:      d.Kind,
			Title:     d.Title,
			Project:   d.Project,
			Tributary: d.Tributary,
			Stage:     "closed",
			Reason:    d.State,
		})
	}
	c.m.Problems = append(r.problems, problems...)
	slices.Sort(c.m.Problems)
	return c.m, r.dropped, snap, nil
}

// addBudgets populates Model.Budgets from origin/main:z-nile/budgets.toml and refs/zn/state/budget.
// When z-nile/budgets.toml is absent, Model.Budgets stays nil so the field is omitted from board JSON.
func (c *collector) addBudgets() {
	cfg, err := budget.ReadOriginConfig(c.ctx, c.dir, c.env, "origin/main")
	if err != nil {
		c.budgetBroken = true
		c.problem("%s", err.Error())
		return
	}
	if !cfg.Present || len(cfg.Tributaries) == 0 {
		return
	}
	rows, lerr := budget.ReadLedger(c.ctx, c.dir, c.env, false)
	if lerr != nil {
		c.budgetBroken = true
		c.problem("budget ledger: %v", lerr)
		return
	}
	now := time.Now().UTC()
	out := make(map[string]budget.Status, len(cfg.Tributaries))
	for name, tc := range cfg.Tributaries {
		st, eerr := budget.Evaluate(tc, rows, now)
		if eerr != nil {
			c.problem("budget %s: %v", name, eerr)
			continue
		}
		out[name] = st
	}
	if len(out) > 0 {
		c.m.Budgets = out
	}
}

// trackerModel returns what the live facts read of the model.
func (m *Model) trackerModel(dropped []livefacts.Dropped) livefacts.TrackerModel {
	out := livefacts.TrackerModel{Dropped: dropped, Live: m.Live != nil}
	for _, p := range m.Projects {
		for _, row := range m.Tributaries[p.Name] {
			if !row.Implicit {
				out.Themes = append(out.Themes, livefacts.ThemeDef{
					Project:   p.Name,
					Name:      row.Name,
					Purpose:   row.Purpose,
					Deadline:  row.Deadline,
					POC:       row.POC,
					Assignees: row.Assignees,
				})
			}
		}
	}
	for _, i := range m.Issues {
		var openHuman []string
		if i.State != "done" {
			openHuman = trackerfmt.OpenPending(i.Body)
		}
		ideaStage := ""
		if i.State == "backlog" {
			ideaStage = string(ideawork.ClassifyIdeaState(i.Stage, i.Design, i.Idea, len(openHuman)))
		}
		out.Issues = append(out.Issues, livefacts.IssueFact{
			ItemFact: livefacts.ItemFact{
				ID: i.ID, Title: i.Title, Body: i.Body, Project: i.Project, State: i.State, Stage: i.Stage,
				Tributary: i.Tributary, Themes: i.Themes, DependsOn: i.DependsOn, Holders: i.Holders,
				Claimed: i.Claimed, ClaimedAt: i.ClaimedAt, Asks: i.Asks, DesignStage: i.Design,
				Idea: i.Idea, IdeaStage: ideaStage,
				OpenHuman: openHuman, InFlight: i.InFlight, Work: i.Work,
			},
			Raft:      i.Raft,
			Risk:      i.Risk,
			Assignees: i.Assignees,
			Since:     i.Since,
			DoneAt:    i.DoneAt,
		})
	}
	for _, r := range m.Rafts {
		var openHuman []string
		if r.State != "done" {
			openHuman = trackerfmt.OpenPending(r.Body)
		}
		out.Rafts = append(out.Rafts, livefacts.RaftItemFact{
			ItemFact: livefacts.ItemFact{
				ID: r.ID, Title: r.Title, Body: r.Body, Project: r.Project, State: r.State, Stage: r.Stage,
				Tributary: r.Tributary, Themes: r.Themes, DependsOn: r.DependsOn, Holders: r.Holders,
				Claimed: r.Claimed, ClaimedAt: r.ClaimedAt, Asks: r.Asks, DesignStage: r.Design,
				OpenHuman: openHuman, InFlight: r.InFlight, Work: r.Work,
			},
			Issues:   r.Issues,
			ActiveAt: r.ActiveAt,
			DoneAt:   r.DoneAt,
		})
	}
	return out
}
