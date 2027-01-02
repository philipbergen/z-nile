package trackerindex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"

	"znile/internal/explainer"
	"znile/internal/questions"
	"znile/internal/stageproof"
	"znile/internal/trackerfmt"
)

func shortSHA(sha string) string {
	if len(sha) > 10 {
		return sha[:10]
	}
	return sha
}

func weakETag(b []byte) string {
	sum := sha256.Sum256(b)
	return `W/"idx-` + hex.EncodeToString(sum[:16]) + `"`
}

// UnitsJSON returns the pre-encoded /api/units wire payload and ETag from RAM, lazily built once per Snapshot.
func (idx *Index) UnitsJSON(ctx context.Context) (body []byte, etag string, ok bool) {
	snap, _, err := idx.Get(ctx)
	if err != nil || snap == nil {
		return nil, "", false
	}
	ep, found := idx.unitsEncodedFromSnap(snap)
	return ep.Body, ep.ETag, found
}

// UnitsJSONFast returns the pre-encoded /api/units payload via lock-free SWR without acquiring idx.mu.
func (idx *Index) UnitsJSONFast() (body []byte, etag string, state IndexState, ok bool) {
	ep, st, found := idx.UnitsEncodedFast()
	return ep.Body, ep.ETag, st, found
}

// UnitsEncodedFast returns the pre-encoded and pre-gzipped /api/units payload via lock-free SWR without acquiring idx.mu.
func (idx *Index) UnitsEncodedFast() (EncodedPayload, IndexState, bool) {
	snap, state := idx.SnapshotFast()
	if snap == nil {
		return EncodedPayload{}, state, false
	}
	ep, ok := idx.unitsEncodedFromSnap(snap)
	return ep, state, ok
}

func (idx *Index) unitsEncodedFromSnap(snap *Snapshot) (EncodedPayload, bool) {
	snap.unitsOnce.Do(func() {
		body, etag := encodeUnitsView(snap)
		if len(body) > 0 {
			snap.unitsEncoded = preGzip(body, etag)
			idx.viewEncodes.Add(1)
			idx.gzipEncodes.Add(1)
		}
	})
	return snap.unitsEncoded, len(snap.unitsEncoded.Body) > 0
}

// ThemesJSON returns the pre-encoded /api/themes wire payload and ETag from RAM, lazily built once per Snapshot.
func (idx *Index) ThemesJSON(ctx context.Context) (body []byte, etag string, ok bool) {
	snap, _, err := idx.Get(ctx)
	if err != nil || snap == nil {
		return nil, "", false
	}
	ep, found := idx.themesEncodedFromSnap(snap)
	return ep.Body, ep.ETag, found
}

// ThemesJSONFast returns the pre-encoded /api/themes payload via lock-free SWR without acquiring idx.mu.
func (idx *Index) ThemesJSONFast() (body []byte, etag string, state IndexState, ok bool) {
	ep, st, found := idx.ThemesEncodedFast()
	return ep.Body, ep.ETag, st, found
}

// ThemesEncodedFast returns the pre-encoded and pre-gzipped /api/themes payload via lock-free SWR without acquiring idx.mu.
func (idx *Index) ThemesEncodedFast() (EncodedPayload, IndexState, bool) {
	snap, state := idx.SnapshotFast()
	if snap == nil {
		return EncodedPayload{}, state, false
	}
	ep, ok := idx.themesEncodedFromSnap(snap)
	return ep, state, ok
}

func (idx *Index) themesEncodedFromSnap(snap *Snapshot) (EncodedPayload, bool) {
	snap.themesOnce.Do(func() {
		body, etag := encodeThemesView(snap)
		if len(body) > 0 {
			snap.themesEncoded = preGzip(body, etag)
			idx.viewEncodes.Add(1)
			idx.gzipEncodes.Add(1)
		}
	})
	return snap.themesEncoded, len(snap.themesEncoded.Body) > 0
}

// ApprovalsJSON returns the pre-encoded /api/approvals version 2 wire payload and ETag from RAM, lazily built once per Snapshot,
// merging live dispatch questions.md entries on demand when present under RepoRoot.
func (idx *Index) ApprovalsJSON(ctx context.Context) (body []byte, etag string, ok bool) {
	snap, _, err := idx.Get(ctx)
	if err != nil || snap == nil {
		return nil, "", false
	}
	ep, found := idx.approvalsEncodedFromSnap(snap)
	return ep.Body, ep.ETag, found
}

// ApprovalsJSONFast returns the pre-encoded /api/approvals payload via lock-free SWR without acquiring idx.mu.
func (idx *Index) ApprovalsJSONFast() (body []byte, etag string, state IndexState, ok bool) {
	ep, st, found := idx.ApprovalsEncodedFast()
	return ep.Body, ep.ETag, st, found
}

// ApprovalsEncodedFast returns the pre-encoded and pre-gzipped /api/approvals payload via lock-free SWR without acquiring idx.mu.
func (idx *Index) ApprovalsEncodedFast() (EncodedPayload, IndexState, bool) {
	snap, state := idx.SnapshotFast()
	if snap == nil {
		return EncodedPayload{}, state, false
	}
	ep, ok := idx.approvalsEncodedFromSnap(snap)
	return ep, state, ok
}

func dispatchQuestionsSig(files []questions.FileEntry) string {
	parts := make([]string, 0, len(files))
	for _, df := range files {
		parts = append(parts, df.ID+"\x00"+df.Source+"\x00"+df.Path+"\x00"+df.Parsed.SHA256)
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

func (idx *Index) approvalsEncodedFromSnap(snap *Snapshot) (EncodedPayload, bool) {
	snap.approvalsOnce.Do(func() {
		body, etag := encodeApprovalsView(snap)
		if len(body) > 0 {
			snap.approvalsEncoded = preGzip(body, etag)
			idx.viewEncodes.Add(1)
			idx.gzipEncodes.Add(1)
		}
	})
	if len(snap.approvalsEncoded.Body) == 0 {
		return EncodedPayload{}, false
	}
	if idx.cfg.RepoRoot != "" {
		if dispatchFiles := questions.DispatchQuestionFiles(idx.cfg.RepoRoot); len(dispatchFiles) > 0 {
			sig := dispatchQuestionsSig(dispatchFiles)
			snap.approvalsDispatchMu.RLock()
			if snap.approvalsDispatchSig == sig && len(snap.approvalsDispatchEncoded.Body) > 0 {
				cached := snap.approvalsDispatchEncoded
				snap.approvalsDispatchMu.RUnlock()
				return cached, true
			}
			snap.approvalsDispatchMu.RUnlock()

			if merged, mtag, mok := mergeDispatchQuestions(snap, snap.approvalsEncoded.Body, dispatchFiles); mok {
				ep := preGzip(merged, mtag)
				snap.approvalsDispatchMu.Lock()
				if snap.approvalsDispatchSig == sig && len(snap.approvalsDispatchEncoded.Body) > 0 {
					cached := snap.approvalsDispatchEncoded
					snap.approvalsDispatchMu.Unlock()
					return cached, true
				}
				snap.approvalsDispatchSig = sig
				snap.approvalsDispatchEncoded = ep
				snap.approvalsDispatchMu.Unlock()
				idx.viewEncodes.Add(1)
				idx.gzipEncodes.Add(1)
				return ep, true
			}
		}
	}
	return snap.approvalsEncoded, true
}

type approvalsWireQuestion struct {
	ID        string              `json:"id"`
	Title     string              `json:"title"`
	Project   string              `json:"project"`
	Tributary string              `json:"tributary,omitempty"`
	Source    string              `json:"source"`
	Path      string              `json:"path"`
	SHA256    string              `json:"sha256"`
	Raw       string              `json:"raw"`
	Sections  []questions.Section `json:"sections"`
	Answered  bool                `json:"answered"`
}

func mergeDispatchQuestions(snap *Snapshot, baseBody []byte, dispatchFiles []questions.FileEntry) ([]byte, string, bool) {
	var env struct {
		State string                     `json:"state"`
		Facts map[string]json.RawMessage `json:"facts"`
	}
	if err := json.Unmarshal(baseBody, &env); err != nil || env.Facts == nil {
		return nil, "", false
	}
	qs := make([]approvalsWireQuestion, 0)
	if rawQ, ok := env.Facts["questions"]; ok && len(rawQ) > 0 {
		if err := json.Unmarshal(rawQ, &qs); err != nil {
			return nil, "", false
		}
	}
	seen := make(map[string]bool, len(qs))
	for _, q := range qs {
		seen[q.ID+"\x00"+q.Source+"\x00"+q.Path] = true
	}
	for _, df := range dispatchFiles {
		k := df.ID + "\x00" + df.Source + "\x00" + df.Path
		if seen[k] {
			continue
		}
		seen[k] = true
		title := df.ID
		project := ""
		tributary := ""
		if it := snap.Items[df.ID]; it != nil {
			if it.Title != "" {
				title = it.Title
			}
			project = it.Project
			tributary = it.Tributary
		}
		secs := df.Parsed.Sections
		if secs == nil {
			secs = []questions.Section{}
		}
		qs = append(qs, approvalsWireQuestion{
			ID:        df.ID,
			Title:     title,
			Project:   project,
			Tributary: tributary,
			Source:    df.Source,
			Path:      df.Path,
			SHA256:    df.Parsed.SHA256,
			Raw:       df.Raw,
			Sections:  secs,
			Answered:  df.Parsed.Answered,
		})
	}
	sort.Slice(qs, func(i, j int) bool {
		if qs[i].ID != qs[j].ID {
			return qs[i].ID < qs[j].ID
		}
		if qs[i].Source != qs[j].Source {
			return qs[i].Source < qs[j].Source
		}
		return qs[i].Path < qs[j].Path
	})
	rawQ, err := json.Marshal(qs)
	if err != nil {
		return nil, "", false
	}
	env.Facts["questions"] = rawQ
	out, err := json.Marshal(env)
	if err != nil {
		return nil, "", false
	}
	return out, weakETag(out), true
}

// BusClaims returns aged and evicted remote-host operational claims for /api/state merging.
func (idx *Index) BusClaims(ctx context.Context) []ClaimView {
	snap := idx.fastBusSnapshot(ctx)
	if snap == nil {
		return nil
	}
	out := make([]ClaimView, 0, len(snap.Claims))
	for _, c := range snap.Claims {
		if c.Source == "live" {
			continue
		}
		out = append(out, ClaimView{
			Unit:     c.Unit,
			Activity: c.Activity,
			Action:   c.Action,
			Step:     c.Step,
			Worker:   c.Worker,
			Since:    c.Since,
		})
	}
	return out
}

// BusWorkers returns aged and evicted remote-host operational workers for /api/state merging.
func (idx *Index) BusWorkers(ctx context.Context) []WorkerView {
	snap := idx.fastBusSnapshot(ctx)
	if snap == nil {
		return nil
	}
	out := make([]WorkerView, 0, len(snap.Workers))
	for _, w := range snap.Workers {
		if w.Host == "" {
			continue
		}
		can := append([]string(nil), w.Can...)
		if can == nil {
			can = []string{}
		}
		wv := WorkerView{
			ID:        w.ID,
			CLI:       w.CLI,
			State:     w.State,
			Mode:      w.Mode,
			Account:   w.Account,
			Started:   w.Started,
			Heard:     w.Heard,
			LostSince: w.LostSince,
			Can:       can,
		}
		if w.Holds != nil {
			wv.Holds = &ClaimView{
				Unit:     w.Holds.Unit,
				Activity: w.Holds.Activity,
				Action:   w.Holds.Action,
				Step:     w.Holds.Step,
				Worker:   w.Holds.Worker,
				Since:    w.Holds.Since,
			}
		}
		out = append(out, wv)
	}
	return out
}

var (
	unitIDShape      = regexp.MustCompile(`^(?:[cfd]|R)[0-9]{4}$`)
	unitStates       = map[string]bool{"backlog": true, "active": true, "done": true, "closed": true, "retired": true, "withdrawn": true}
	unitKinds        = map[string]bool{"ticket": true, "raft": true}
	unitFates        = map[string]bool{"withdrawn": true, "removed": true, "renumbered": true}
	unitRisks        = map[string]bool{"easy": true, "normal": true, "risky": true}
	unitDesignStages = map[string]bool{"draft": true, "reviewed": true, "ready": true}
)

// definedTributaryOf mirrors board/read.go's tributaryOf: empty resolves to
// "earlier-work" (done) or "unsorted" (open), a declared tributary defined in
// the project's tributaries.toml stays as-is, and any undefined/malformed value
// falls back to "unsorted".
func definedTributaryOf(snap *Snapshot, root, declared string, done bool) string {
	if declared == "" {
		return tributaryNameOf("", done)
	}
	for _, tr := range snap.Tributaries[root] {
		if tr.Name == declared {
			return declared
		}
	}
	return tributaryUnsorted
}

func keepUnitIDs(in []string, dropped *int) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if unitIDShape.MatchString(v) {
			out = append(out, v)
		} else {
			*dropped++
		}
	}
	return out
}

func keepUnitNames(in []string, dropped *int) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if tributaryNameRe.MatchString(v) {
			out = append(out, v)
		} else {
			*dropped++
		}
	}
	return out
}

func keepUnitID(v string, dropped *int) string {
	if v == "" || unitIDShape.MatchString(v) {
		return v
	}
	*dropped++
	return ""
}

func encodeUnitsView(snap *Snapshot) ([]byte, string) {
	type wirePart struct {
		Heading string `json:"heading"`
		Text    string `json:"text"`
		Size    int    `json:"size"`
	}
	type wireUnit struct {
		ID             string     `json:"id"`
		Kind           string     `json:"kind"`
		Title          string     `json:"title"`
		Project        string     `json:"project"`
		State          string     `json:"state"`
		Tributary      string     `json:"tributary"`
		Themes         []string   `json:"themes"`
		Raft           string     `json:"raft"`
		Members        []string   `json:"members"`
		DependsOn      []string   `json:"depends_on"`
		Problem        string     `json:"problem,omitempty"`
		Solution       string     `json:"solution,omitempty"`
		ProblemSize    int        `json:"problem_size,omitempty"`
		SolutionSize   int        `json:"solution_size,omitempty"`
		Design         []wirePart `json:"design,omitempty"`
		Clipped        bool       `json:"clipped,omitempty"`
		When           string     `json:"when,omitempty"`
		Subject        string     `json:"subject,omitempty"`
		Fate           string     `json:"fate,omitempty"`
		To             string     `json:"to,omitempty"`
		Risk           string     `json:"risk,omitempty"`
		Since          *float64   `json:"since,omitempty"`
		DesignStage    string     `json:"design_stage,omitempty"`
		Idea           string     `json:"idea,omitempty"`
		IdeaStage      string     `json:"idea_stage,omitempty"`
		HasQuestions   bool       `json:"has_questions,omitempty"`
		HasOpenHuman   bool       `json:"has_open_human,omitempty"`
		OpenHuman      []string   `json:"open_human,omitempty"`
		Assignees      []string   `json:"assignees,omitempty"`
		WorkedBy       []string   `json:"worked_by,omitempty"`
		DecisionsCount int        `json:"decisions_count,omitempty"`
		DecisionsNone  bool       `json:"decisions_none,omitempty"`
		HasExplainer   bool       `json:"has_explainer,omitempty"`
	}
	type wireUnitsFacts struct {
		Version      int        `json:"version"`
		At           float64    `json:"at"`
		Commit       string     `json:"commit"`
		Sig          string     `json:"sig"`
		WithdrawnCut int        `json:"withdrawn_cut"`
		Dropped      int        `json:"dropped"`
		Units        []wireUnit `json:"units"`
	}
	type wireUnitsEnv struct {
		State string         `json:"state"`
		Facts wireUnitsFacts `json:"facts"`
	}

	rawUnits := make([]wireUnit, 0, len(snap.ItemIDs)+len(snap.Withdrawn))
	for _, id := range snap.ItemIDs {
		it := snap.Items[id]
		if it == nil || !it.DocExists {
			continue
		}
		kind := "ticket"
		if it.Kind == "raft" {
			kind = "raft"
		}
		state := it.Where
		if it.Kind == "issue" && state == "backlog" && it.Closed {
			state = "closed"
		}
		title := it.Title
		if title == "" {
			title = it.Slug
		}
		title = trackerfmt.ClipAt(title, trackerfmt.UnitsTitleCap)
		trib := definedTributaryOf(snap, it.Root, it.Tributary, it.Where == "done")
		themes := append([]string(nil), it.Themes...)
		if themes == nil {
			themes = []string{}
		}
		raft := ""
		if it.Kind != "raft" && it.Raft != "" {
			if rf := snap.Items[it.Raft]; rf != nil && rf.Kind == "raft" && rf.DocExists {
				raft = it.Raft
			}
		}
		risk := it.Risk
		if it.Kind != "raft" {
			risk, _ = trackerfmt.ParseRiskLevel(it.Risk)
		}
		members := make([]string, 0, len(it.Issues))
		members = append(members, it.Issues...)
		deps := make([]string, 0, len(it.DependsOn))
		deps = append(deps, it.DependsOn...)

		wu := wireUnit{
			ID:           it.ID,
			Kind:         kind,
			Title:        title,
			Project:      it.Project,
			State:        state,
			Tributary:    trib,
			Themes:       themes,
			Raft:         raft,
			Members:      members,
			DependsOn:    deps,
			Risk:         risk,
			Since:        it.Since,
			HasExplainer: it.Kind == "issue" && it.HasExplainer,
		}
		if it.Kind == "issue" && len(it.Assignees) > 0 {
			wu.Assignees = slices.Clone(it.Assignees)
		}
		if it.Kind == "issue" {
			if len(it.WorkedBy) > 0 {
				wu.WorkedBy = slices.Clone(it.WorkedBy)
			}
			if len(it.DecisionsErrs) > 0 {
				wu.DecisionsCount = len(it.DecisionsErrs)
			} else if it.Decisions != nil {
				if it.Decisions.None {
					wu.DecisionsNone = true
				} else if len(it.Decisions.Entries) > 0 {
					wu.DecisionsCount = len(it.Decisions.Entries)
				}
			}
		}
		if state == "backlog" || state == "active" {
			wu.Problem = it.Preview.Problem
			wu.Solution = it.Preview.Solution
			wu.ProblemSize = it.Preview.ProblemSize
			wu.SolutionSize = it.Preview.SolutionSize
			wu.Clipped = it.Preview.Clipped
			if unitDesignStages[it.Design] {
				wu.DesignStage = it.Design
			}
			if it.Kind == "issue" && state == "backlog" {
				wu.Idea = it.Idea
				wu.IdeaStage = it.IdeaStage
			}
			wu.HasQuestions = it.HasQuestions
			if len(it.OpenHuman) > 0 {
				n := len(it.OpenHuman)
				if n > 10 {
					n = 10
				}
				oh := make([]string, 0, n)
				for _, s := range it.OpenHuman[:n] {
					s = strings.TrimSpace(s)
					if s != "" {
						oh = append(oh, trackerfmt.ClipAt(s, trackerfmt.UnitsTitleCap))
					}
				}
				if len(oh) > 0 {
					wu.HasOpenHuman = true
					wu.OpenHuman = oh
				}
			}
			if len(it.Preview.Design) > 0 {
				dparts := make([]wirePart, 0, len(it.Preview.Design))
				for _, dp := range it.Preview.Design {
					dparts = append(dparts, wirePart{Heading: dp.Heading, Text: dp.Text, Size: dp.Size})
				}
				wu.Design = dparts
			}
		}
		rawUnits = append(rawUnits, wu)
	}
	for _, wd := range snap.Withdrawn {
		rawUnits = append(rawUnits, wireUnit{
			ID:        wd.ID,
			Kind:      wd.Kind,
			Title:     wd.Title,
			Project:   wd.Project,
			State:     "withdrawn",
			Tributary: wd.Tributary,
			Themes:    []string{},
			Members:   []string{},
			DependsOn: []string{},
			When:      wd.When,
			Subject:   wd.Subject,
			Fate:      wd.Fate,
			To:        wd.To,
		})
	}
	sort.Slice(rawUnits, func(i, j int) bool { return rawUnits[i].ID < rawUnits[j].ID })

	// Apply web/units.go's exact second-line-of-defense shape sanitization and Dropped count.
	dropped := 0
	units := make([]wireUnit, 0, len(rawUnits))
	for _, u := range rawUnits {
		if !(unitKinds[u.Kind] && unitStates[u.State] && unitIDShape.MatchString(u.ID)) {
			dropped++
			continue
		}
		u.Members = keepUnitIDs(u.Members, &dropped)
		u.DependsOn = keepUnitIDs(u.DependsOn, &dropped)
		u.Raft = keepUnitID(u.Raft, &dropped)
		u.To = keepUnitID(u.To, &dropped)
		u.Themes = keepUnitNames(u.Themes, &dropped)
		if u.Tributary != "" && !tributaryNameRe.MatchString(u.Tributary) {
			u.Tributary = ""
			dropped++
		}
		if u.Fate != "" && !unitFates[u.Fate] {
			u.Fate = ""
			dropped++
		}
		if u.Risk != "" && !unitRisks[u.Risk] {
			u.Risk = ""
			dropped++
		}
		if u.DesignStage != "" && !unitDesignStages[u.DesignStage] {
			u.DesignStage = ""
			dropped++
		}
		if u.Since != nil && *u.Since < 0 {
			u.Since = nil
			dropped++
		}
		if len(u.Assignees) > 0 {
			keptA, dropA := trackerfmt.SanitizeAssignees(u.Assignees)
			u.Assignees = keptA
			dropped += dropA
		}
		if len(u.WorkedBy) > 0 {
			keptW, dropW := trackerfmt.SanitizeAssignees(u.WorkedBy)
			u.WorkedBy = keptW
			dropped += dropW
		}
		if u.DecisionsCount < 0 {
			u.DecisionsCount = 0
			dropped++
		}
		units = append(units, u)
	}

	env := wireUnitsEnv{
		State: "ok",
		Facts: wireUnitsFacts{
			Version:      1,
			At:           snap.BuiltAt,
			Commit:       shortSHA(snap.Key.MainCommitSHA),
			Sig:          shortSHA(snap.Key.TrackerTreeSHA),
			WithdrawnCut: snap.WithdrawnCut,
			Dropped:      dropped,
			Units:        units,
		},
	}
	b, err := json.Marshal(env)
	if err != nil {
		return nil, ""
	}
	return b, weakETag(b)
}

func encodeThemesView(snap *Snapshot) ([]byte, string) {
	type wireCounts struct {
		Done     int `json:"done"`
		Flight   int `json:"flight"`
		Approval int `json:"approval"`
		Owner    int `json:"owner"`
		Open     int `json:"open"`
	}
	type wireThemeUnit struct {
		ID        string   `json:"id"`
		Title     string   `json:"title"`
		Stage     string   `json:"stage"`
		Phase     string   `json:"phase"`
		Holder    string   `json:"holder"`
		Since     *float64 `json:"since,omitempty"`
		ClaimedAt string   `json:"claimedAt,omitempty"`
		IDs       []string `json:"ids"`
	}
	type wireThemeRow struct {
		ID        string          `json:"id"`
		Project   string          `json:"project"`
		Title     string          `json:"title"`
		Purpose   string          `json:"purpose"`
		Deadline  string          `json:"deadline,omitempty"`
		POC       string          `json:"poc,omitempty"`
		Assignees []string        `json:"assignees,omitempty"`
		Counts    wireCounts      `json:"counts"`
		Workers   []string        `json:"workers"`
		Units     []wireThemeUnit `json:"units"`
	}
	type wireThemesFacts struct {
		Version        int            `json:"version"`
		At             float64        `json:"at"`
		Live           bool           `json:"live"`
		ApprovalsAt    *float64       `json:"approvalsAt,omitempty"`
		ApprovalsScope string         `json:"approvalsScope"`
		Commit         string         `json:"commit"`
		Themes         []wireThemeRow `json:"themes"`
		Dropped        int            `json:"dropped"`
	}
	type wireThemesEnv struct {
		State string          `json:"state"`
		Facts wireThemesFacts `json:"facts"`
	}

	type themeAcc struct {
		row     wireThemeRow
		workers map[string]bool
	}
	accMap := make(map[string]*themeAcc)
	accOrder := make([]string, 0)
	ensureTheme := func(project, id, purpose string) *themeAcc {
		if !tributaryNameRe.MatchString(id) {
			id = tributaryUnsorted
		}
		k := project + "\x00" + id
		if a, ok := accMap[k]; ok {
			return a
		}
		a := &themeAcc{
			row: wireThemeRow{
				ID:      id,
				Project: project,
				Title:   id,
				Purpose: purpose,
				Workers: []string{},
				Units:   []wireThemeUnit{},
			},
			workers: map[string]bool{},
		}
		accMap[k] = a
		accOrder = append(accOrder, k)
		return a
	}

	dropped := 0
	seenOwner := map[string]bool{}
	for _, p := range snap.Projects {
		for _, tr := range snap.Tributaries[p.Root] {
			dropped += tr.Dropped
			a := ensureTheme(p.Name, tr.Name, tr.Purpose)
			if !tributaryNameRe.MatchString(tr.Name) {
				continue
			}
			tk := p.Name + "\x00" + tr.Name
			if seenOwner[tk] {
				continue
			}
			seenOwner[tk] = true
			if tr.Deadline != "" {
				if trackerfmt.ValidateISODate(tr.Deadline) == nil {
					a.row.Deadline = tr.Deadline
				} else {
					dropped++
				}
			}
			if tr.POC != "" {
				if trackerfmt.ValidatePOC(tr.POC) == nil {
					a.row.POC = strings.TrimSpace(tr.POC)
				} else {
					dropped++
				}
			}
			if len(tr.Assignees) > 0 {
				keptA, droppedA := trackerfmt.SanitizeAssignees(tr.Assignees)
				dropped += droppedA
				a.row.Assignees = keptA
			}
		}
	}

	// Build set of non-retired rafts to distinguish standalone tickets from raft members.
	liveRafts := make(map[string]bool)
	for _, id := range snap.ItemIDs {
		it := snap.Items[id]
		if it != nil && it.Kind == "raft" && it.Where != "retired" {
			liveRafts[id] = true
		}
	}

	// Count units per theme.
	for _, id := range snap.ItemIDs {
		it := snap.Items[id]
		if it == nil || !it.DocExists || it.Where == "retired" || it.Closed {
			continue
		}
		if it.Kind == "issue" && liveRafts[it.Raft] {
			continue
		}
		unitIDs := []string{it.ID}
		if it.Kind == "raft" {
			unitIDs = append(unitIDs, it.Issues...)
		}

		// Determine unit phase and holder.
		phase := "open"
		stage := "design"
		holder := ""
		var since *float64
		if it.Where == "done" {
			phase = "done"
			stage = "landed"
		} else if it.HasQuestions || it.HasOpenHuman {
			phase = "owner"
		} else if it.Claim != nil {
			phase = "flight"
			holder = it.Claim.Worker
			sc := it.Claim.Since
			since = &sc
			if it.Claim.Activity != "" {
				stage = it.Claim.Activity
			}
		} else if it.Where == "active" {
			phase = "flight"
			stage = "code"
		} else if it.Kind == "issue" && it.ApprovalWhy != "" {
			phase = "approval"
			stage = "approval"
		} else if it.EffectiveStatus == "preparing" {
			phase = "claimed"
		} else if it.Design == "ready" {
			stage = "ready"
		}

		themes := it.Themes
		if len(themes) == 0 {
			themes = []string{tributaryNameOf(it.Tributary, it.Where == "done")}
		}
		for _, th := range themes {
			a := ensureTheme(it.Project, th, "")
			switch phase {
			case "done":
				a.row.Counts.Done++
			case "flight":
				a.row.Counts.Flight++
			case "approval":
				a.row.Counts.Approval++
			case "owner":
				a.row.Counts.Owner++
			default:
				a.row.Counts.Open++
			}
			if holder != "" && !a.workers[holder] {
				a.workers[holder] = true
				a.row.Workers = append(a.row.Workers, holder)
			}
			if phase == "flight" || phase == "owner" || phase == "claimed" {
				a.row.Units = append(a.row.Units, wireThemeUnit{
					ID:     it.ID,
					Title:  it.Title,
					Stage:  stage,
					Phase:  phase,
					Holder: holder,
					Since:  since,
					IDs:    unitIDs,
				})
			}
		}
	}

	rows := make([]wireThemeRow, 0, len(accOrder))
	for _, k := range accOrder {
		a := accMap[k]
		sort.Strings(a.row.Workers)
		rows = append(rows, a.row)
	}
	at := snap.BuiltAt
	env := wireThemesEnv{
		State: "ok",
		Facts: wireThemesFacts{
			Version:        1,
			At:             at,
			Live:           true,
			ApprovalsAt:    &at,
			ApprovalsScope: "",
			Commit:         shortSHA(snap.Key.MainCommitSHA),
			Themes:         rows,
			Dropped:        dropped,
		},
	}
	b, err := json.Marshal(env)
	if err != nil {
		return nil, ""
	}
	return b, weakETag(b)
}

func encodeApprovalsView(snap *Snapshot) ([]byte, string) {
	type wireIdea struct {
		Problem  string `json:"problem"`
		Solution string `json:"solution"`
	}
	type wirePart struct {
		Heading string `json:"heading"`
		Text    string `json:"text"`
	}
	type wireTicket struct {
		ID        string          `json:"id"`
		Title     string          `json:"title"`
		Hash      string          `json:"hash"`
		Why       string          `json:"why"`
		Place     string          `json:"place"`
		Idea      wireIdea        `json:"idea"`
		Design    []wirePart      `json:"design"`
		Extra     []wirePart      `json:"extra"`
		Comments  int             `json:"comments"`
		Fenced    []FencedPart    `json:"fenced"`
		Guesses   []GuessFact     `json:"guesses"`
		Reviews   []ReviewFact    `json:"reviews"`
		Cost      *CostFact       `json:"cost,omitempty"`
		Links     LinksFact       `json:"links"`
		Explainer *explainer.View `json:"explainer,omitempty"`
	}
	type wireRaft struct {
		ID      string                   `json:"id"`
		Title   string                   `json:"title"`
		Single  bool                     `json:"single"`
		Themes  []string                 `json:"themes"`
		Staged  *stageproof.StagedStatus `json:"staged,omitempty"`
		Tickets []wireTicket             `json:"tickets"`
	}
	type wireTheme struct {
		ID      string     `json:"id"`
		Project string     `json:"project"`
		Title   string     `json:"title"`
		Purpose string     `json:"purpose"`
		Rafts   []wireRaft `json:"rafts"`
	}
	type wireFacts struct {
		Version   int                     `json:"version"`
		At        float64                 `json:"at"`
		Run       string                  `json:"run"`
		Scope     string                  `json:"scope"`
		Projects  []string                `json:"projects"`
		Themes    []wireTheme             `json:"themes"`
		Questions []approvalsWireQuestion `json:"questions"`
	}
	type wireEnv struct {
		State string    `json:"state"`
		Facts wireFacts `json:"facts"`
	}

	toWireParts := func(in []SectionPart) []wirePart {
		out := make([]wirePart, 0, len(in))
		for _, p := range in {
			out = append(out, wirePart{Heading: p.Heading, Text: p.Text})
		}
		return out
	}

	purposeOf := func(proj, trib string) string {
		for _, p := range snap.Projects {
			if p.Name == proj {
				for _, td := range snap.Tributaries[p.Root] {
					if td.Name == trib {
						return td.Purpose
					}
				}
			}
		}
		return ""
	}

	type raftAcc struct {
		raft wireRaft
	}
	type themeAcc struct {
		theme     wireTheme
		raftMap   map[string]*raftAcc
		raftOrder []string
	}
	themeMap := make(map[string]*themeAcc)
	themeOrder := make([]string, 0)

	addTicket := func(project, raftID, raftTitle string, single bool, themes []string, staged *stageproof.StagedStatus, tk wireTicket) {
		if len(themes) == 0 {
			themes = []string{tributaryUnsorted}
		}
		for _, th := range themes {
			if !tributaryNameRe.MatchString(th) {
				th = tributaryUnsorted
			}
			tkey := project + "\x00" + th
			ta := themeMap[tkey]
			if ta == nil {
				ta = &themeAcc{
					theme: wireTheme{
						ID:      th,
						Project: project,
						Title:   th,
						Purpose: purposeOf(project, th),
						Rafts:   []wireRaft{},
					},
					raftMap: map[string]*raftAcc{},
				}
				themeMap[tkey] = ta
				themeOrder = append(themeOrder, tkey)
			}
			ra := ta.raftMap[raftID]
			if ra == nil {
				rThemes := append([]string(nil), themes...)
				if rThemes == nil {
					rThemes = []string{}
				}
				ra = &raftAcc{
					raft: wireRaft{
						ID:      raftID,
						Title:   raftTitle,
						Single:  single,
						Themes:  rThemes,
						Staged:  staged,
						Tickets: []wireTicket{},
					},
				}
				ta.raftMap[raftID] = ra
				ta.raftOrder = append(ta.raftOrder, raftID)
			} else if ra.raft.Staged == nil && staged != nil {
				ra.raft.Staged = staged
			}
			ra.raft.Tickets = append(ra.raft.Tickets, tk)
		}
	}

	// Track IDs covered by worktree waiting overrides so they replace origin/main copies.
	wtCovered := make(map[string]bool, len(snap.WorktreeApprovals))
	for _, wt := range snap.WorktreeApprovals {
		wtCovered[wt.ID] = true
		fenced := append([]FencedPart(nil), wt.Fenced...)
		if fenced == nil {
			fenced = []FencedPart{}
		}
		guesses := append([]GuessFact(nil), wt.Guesses...)
		if guesses == nil {
			guesses = []GuessFact{}
		}
		reviews := append([]ReviewFact(nil), wt.Reviews...)
		if reviews == nil {
			reviews = []ReviewFact{}
		}
		addTicket(wt.Project, wt.Raft, wt.RaftTitle, wt.Single, wt.Themes, wt.Staged, wireTicket{
			ID:        wt.ID,
			Title:     wt.Title,
			Hash:      wt.Hash,
			Why:       wt.Why,
			Place:     wt.Place,
			Idea:      wireIdea{Problem: wt.Problem, Solution: wt.Solution},
			Design:    toWireParts(wt.Design),
			Extra:     toWireParts(wt.Extra),
			Comments:  wt.Comments,
			Fenced:    fenced,
			Guesses:   guesses,
			Reviews:   reviews,
			Cost:      wt.Cost,
			Links:     wt.Links,
			Explainer: wt.Explainer,
		})
	}

	// Add waiting tickets from origin/main.
	for _, id := range snap.ItemIDs {
		if wtCovered[id] {
			continue
		}
		it := snap.Items[id]
		if it == nil || it.Kind != "issue" || !it.DocExists {
			continue
		}
		lands := false
		if it.Raft != "" {
			if rh, ok := snap.ReadyHolders[it.Raft]; ok {
				lands = rh.Lands
			}
		}
		waits, why := waitingReason(it, snap.PreCodeApprovalOff, lands)
		if !waits {
			continue
		}
		raftID := it.Raft
		raftTitle := it.Title
		single := true
		themes := it.Themes
		if raftID != "" {
			single = false
			if rItem := snap.Items[raftID]; rItem != nil {
				raftTitle = rItem.Title
				single = rItem.Single
				if len(rItem.Themes) > 0 {
					themes = rItem.Themes
				}
			}
		} else {
			raftID = it.ID
		}
		fenced := append([]FencedPart(nil), it.Fenced...)
		if fenced == nil {
			fenced = []FencedPart{}
		}
		guesses := append([]GuessFact(nil), it.Guesses...)
		if guesses == nil {
			guesses = []GuessFact{}
		}
		reviews := append([]ReviewFact(nil), it.Reviews...)
		if reviews == nil {
			reviews = []ReviewFact{}
		}
		hash := it.ApprovalHash
		if hash == "" {
			hash = "-"
		}
		addTicket(it.Project, raftID, raftTitle, single, themes, nil, wireTicket{
			ID:        it.ID,
			Title:     it.Title,
			Hash:      hash,
			Why:       why,
			Place:     "origin/main",
			Idea:      wireIdea{Problem: it.Problem, Solution: it.Solution},
			Design:    toWireParts(it.DesignParts),
			Extra:     toWireParts(it.ExtraParts),
			Comments:  it.Comments,
			Fenced:    fenced,
			Guesses:   guesses,
			Reviews:   reviews,
			Cost:      it.Cost,
			Links:     it.Links,
			Explainer: it.Explainer,
		})
	}

	// Sort themes by project registry order + tributary definition order.
	projRank := map[string]int{}
	tribRank := map[string]int{}
	for i, p := range snap.Projects {
		projRank[p.Name] = i
		for j, td := range snap.Tributaries[p.Root] {
			tribRank[p.Name+"\x00"+td.Name] = j
		}
	}
	slices.SortFunc(themeOrder, func(a, b string) int {
		pa, ta, _ := strings.Cut(a, "\x00")
		pb, tb, _ := strings.Cut(b, "\x00")
		if projRank[pa] != projRank[pb] {
			return projRank[pa] - projRank[pb]
		}
		ra, oka := tribRank[a]
		rb, okb := tribRank[b]
		if oka && okb && ra != rb {
			return ra - rb
		}
		if oka != okb {
			if oka {
				return -1
			}
			return 1
		}
		return strings.Compare(ta, tb)
	})

	themesOut := make([]wireTheme, 0, len(themeOrder))
	for _, tk := range themeOrder {
		ta := themeMap[tk]
		raftsOut := make([]wireRaft, 0, len(ta.raftOrder))
		for _, rid := range ta.raftOrder {
			raftsOut = append(raftsOut, ta.raftMap[rid].raft)
		}
		ta.theme.Rafts = raftsOut
		themesOut = append(themesOut, ta.theme)
	}

	projsOut := make([]string, 0, len(snap.Projects))
	for _, p := range snap.Projects {
		projsOut = append(projsOut, p.Name)
	}
	questionsOut := make([]approvalsWireQuestion, 0)
	for _, it := range snap.Items {
		if it.Where == "done" || it.Closed || !it.HasQuestionsFile {
			continue
		}
		parsed := questions.Parse(it.QuestionsText)
		secs := parsed.Sections
		if secs == nil {
			secs = []questions.Section{}
		}
		title := it.Title
		if title == "" {
			title = it.ID
		}
		questionsOut = append(questionsOut, approvalsWireQuestion{
			ID:        it.ID,
			Title:     title,
			Project:   it.Project,
			Tributary: it.Tributary,
			Source:    "tracker",
			Path:      it.Dir + "/questions.md",
			SHA256:    parsed.SHA256,
			Raw:       it.QuestionsText,
			Sections:  secs,
			Answered:  parsed.Answered,
		})
	}
	sort.Slice(questionsOut, func(i, j int) bool {
		if questionsOut[i].ID != questionsOut[j].ID {
			return questionsOut[i].ID < questionsOut[j].ID
		}
		if questionsOut[i].Source != questionsOut[j].Source {
			return questionsOut[i].Source < questionsOut[j].Source
		}
		return questionsOut[i].Path < questionsOut[j].Path
	})

	env := wireEnv{
		State: "ok",
		Facts: wireFacts{
			Version:   2,
			At:        snap.BuiltAt,
			Run:       "",
			Scope:     "",
			Projects:  projsOut,
			Themes:    themesOut,
			Questions: questionsOut,
		},
	}
	b, err := json.Marshal(env)
	if err != nil {
		return nil, ""
	}
	return b, weakETag(b)
}
