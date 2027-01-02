package trackerindex

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"znile/internal/decisions"
	"znile/internal/trackerfmt"
)

const itemFileClipCap = 64 * 1024

type wireSection struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
	Size    int    `json:"size"`
}

// ItemJSON returns the full unclipped /api/item/<id> wire payload and weak ETag from RAM.
func (idx *Index) ItemJSON(ctx context.Context, id string) (body []byte, etag string, ok bool) {
	if !unitIDShape.MatchString(id) {
		return nil, "", false
	}
	snap, _, err := idx.Get(ctx)
	if err != nil || snap == nil {
		return nil, "", false
	}
	ep, found := idx.itemEncodedFromSnap(snap, id)
	return ep.Body, ep.ETag, found
}

// ItemJSONFast returns the full unclipped /api/item/<id> payload via lock-free SWR without acquiring idx.mu.
func (idx *Index) ItemJSONFast(id string) (body []byte, etag string, state IndexState, ok bool) {
	ep, st, found := idx.ItemEncodedFast(id)
	return ep.Body, ep.ETag, st, found
}

// ItemEncodedFast returns the pre-encoded and pre-gzipped /api/item/<id> payload via lock-free SWR without acquiring idx.mu.
func (idx *Index) ItemEncodedFast(id string) (EncodedPayload, IndexState, bool) {
	if !unitIDShape.MatchString(id) {
		return EncodedPayload{}, IndexFresh, false
	}
	snap, state := idx.SnapshotFast()
	if snap == nil {
		return EncodedPayload{}, state, false
	}
	ep, ok := idx.itemEncodedFromSnap(snap, id)
	return ep, state, ok
}

func (idx *Index) itemEncodedFromSnap(snap *Snapshot, id string) (EncodedPayload, bool) {
	snap.itemCacheMu.RLock()
	if ep, ok := snap.itemCache[id]; ok {
		snap.itemCacheMu.RUnlock()
		return ep, len(ep.Body) > 0
	}
	snap.itemCacheMu.RUnlock()

	body, tag, ok := encodeItemView(snap, id, snap.Templates)
	if !ok {
		return EncodedPayload{}, false
	}
	ep := preGzip(body, tag)
	snap.itemCacheMu.Lock()
	if snap.itemCache == nil {
		snap.itemCache = make(map[string]EncodedPayload)
	}
	if existing, exists := snap.itemCache[id]; exists {
		snap.itemCacheMu.Unlock()
		return existing, len(existing.Body) > 0
	}
	snap.itemCache[id] = ep
	snap.itemCacheMu.Unlock()
	idx.viewEncodes.Add(1)
	idx.gzipEncodes.Add(1)
	return ep, true
}

// ExplainerHTML returns the committed or worktree explainer.html bytes and weak ETag for an issue id.
func (idx *Index) ExplainerHTML(ctx context.Context, id string) (body []byte, etag string, ok bool) {
	if !isIssueID(id) {
		return nil, "", false
	}
	snap, _, err := idx.Get(ctx)
	if err != nil || snap == nil {
		return nil, "", false
	}
	if ep, found := idx.explainerEncodedFromSnap(snap, id); found {
		return ep.Body, ep.ETag, true
	}
	if it := snap.Items[id]; it != nil && it.DocExists && it.Kind == "issue" && it.ExplainerBlobSHA != "" && it.ExplainerBlobSHA != "wt" {
		if blobs, berr := idx.batchCatFile(ctx, []string{it.ExplainerBlobSHA}); berr == nil {
			if raw, found := blobs[it.ExplainerBlobSHA]; found {
				b := []byte(raw)
				return b, weakETag(b), true
			}
		}
	}
	return nil, "", false
}

// ExplainerHTMLFast returns explainer.html bytes purely from RAM via lock-free SWR (zero idx.mu, zero git calls).
func (idx *Index) ExplainerHTMLFast(id string) (body []byte, etag string, state IndexState, ok bool) {
	ep, st, found := idx.ExplainerEncodedFast(id)
	return ep.Body, ep.ETag, st, found
}

// ExplainerEncodedFast returns pre-gzipped explainer.html bytes purely from RAM via lock-free SWR (zero idx.mu, zero git calls).
func (idx *Index) ExplainerEncodedFast(id string) (EncodedPayload, IndexState, bool) {
	if !isIssueID(id) {
		return EncodedPayload{}, IndexFresh, false
	}
	snap, state := idx.SnapshotFast()
	if snap == nil {
		return EncodedPayload{}, state, false
	}
	ep, ok := idx.explainerEncodedFromSnap(snap, id)
	return ep, state, ok
}

func (idx *Index) explainerEncodedFromSnap(snap *Snapshot, id string) (EncodedPayload, bool) {
	snap.explainerCacheMu.RLock()
	if ep, ok := snap.explainerCache[id]; ok {
		snap.explainerCacheMu.RUnlock()
		return ep, len(ep.Body) > 0
	}
	snap.explainerCacheMu.RUnlock()

	body, tag, ok := explainerFromSnap(snap, id)
	if !ok {
		return EncodedPayload{}, false
	}
	ep := preGzip(body, tag)
	snap.explainerCacheMu.Lock()
	if snap.explainerCache == nil {
		snap.explainerCache = make(map[string]EncodedPayload)
	}
	if existing, exists := snap.explainerCache[id]; exists {
		snap.explainerCacheMu.Unlock()
		return existing, len(existing.Body) > 0
	}
	snap.explainerCache[id] = ep
	snap.explainerCacheMu.Unlock()
	idx.gzipEncodes.Add(1)
	return ep, true
}

func explainerFromSnap(snap *Snapshot, id string) ([]byte, string, bool) {
	if it := snap.Items[id]; it != nil && it.DocExists && it.Kind == "issue" && it.ExplainerHTML != "" {
		b := []byte(it.ExplainerHTML)
		return b, weakETag(b), true
	}
	for _, wt := range snap.WorktreeApprovals {
		if wt.ID == id && wt.ExplainerHTML != "" {
			b := []byte(wt.ExplainerHTML)
			return b, weakETag(b), true
		}
	}
	return nil, "", false
}

func isDisplaySpec(name string) bool {
	if name == "" || name == "watch.txt" || strings.HasSuffix(name, "/watch.txt") {
		return false
	}
	return (strings.HasSuffix(name, ".spec.luau") && name != ".spec.luau") ||
		(strings.HasSuffix(name, "_test.go") && name != "_test.go") ||
		(strings.HasSuffix(name, ".test.mjs") && name != ".test.mjs") ||
		(strings.HasSuffix(name, ".node.js") && name != ".node.js")
}

func itemSpecs(it *IndexedItem) map[string]string {
	if len(it.DisplaySpecs) > 0 {
		return it.DisplaySpecs
	}
	return it.AcceptanceSpecs
}

func encodeItemView(snap *Snapshot, id string, templates map[string]bool) ([]byte, string, bool) {
	it := snap.Items[id]
	if it == nil || !it.DocExists {
		return nil, "", false
	}
	type wireFile struct {
		Name string `json:"name"`
		Text string `json:"text"`
		Size int    `json:"size"`
	}
	type wireReview struct {
		Name    string `json:"name"`
		Verdict string `json:"verdict,omitempty"`
		Text    string `json:"text"`
		Size    int    `json:"size"`
	}
	type wireApproval struct {
		State    string   `json:"state"`
		Why      string   `json:"why,omitempty"`
		Hash     string   `json:"hash,omitempty"`
		LastWhen string   `json:"last_when,omitempty"`
		Changed  []string `json:"changed"`
		Raw      string   `json:"raw,omitempty"`
	}
	type wireRework struct {
		N        int    `json:"n"`
		Stage    string `json:"stage,omitempty"`
		When     string `json:"when,omitempty"`
		Guess    string `json:"guess,omitempty"`
		Owner    string `json:"owner,omitempty"`
		Rejected string `json:"rejected,omitempty"`
	}
	type wireDecisions struct {
		None    bool              `json:"none"`
		Entries []decisions.Entry `json:"entries"`
		Errors  []string          `json:"errors,omitempty"`
	}
	type wireMember struct {
		ID            string         `json:"id"`
		Title         string         `json:"title"`
		State         string         `json:"state"`
		Risk          string         `json:"risk,omitempty"`
		Assignees     []string       `json:"assignees,omitempty"`
		WorkedBy      []string       `json:"worked_by,omitempty"`
		Decisions     *wireDecisions `json:"decisions,omitempty"`
		DesignStage   string         `json:"design_stage,omitempty"`
		Problem       string         `json:"problem,omitempty"`
		Solution      string         `json:"solution,omitempty"`
		Design        []wireSection  `json:"design"`
		Extra         []wireSection  `json:"extra"`
		HasCheckSh    bool           `json:"has_check_sh"`
		CheckSh       string         `json:"check_sh,omitempty"`
		SpecCount     int            `json:"spec_count"`
		ApprovalState string         `json:"approval_state,omitempty"`
		ApprovalWhy   string         `json:"approval_why,omitempty"`
		HasExplainer  bool           `json:"has_explainer,omitempty"`
	}
	type wireItem struct {
		ID           string         `json:"id"`
		Kind         string         `json:"kind"`
		Title        string         `json:"title"`
		Project      string         `json:"project"`
		State        string         `json:"state"`
		Status       string         `json:"status,omitempty"`
		Tributary    string         `json:"tributary"`
		Raft         string         `json:"raft,omitempty"`
		Members      []string       `json:"members"`
		DependsOn    []string       `json:"depends_on"`
		Risk         string         `json:"risk,omitempty"`
		Assignees    []string       `json:"assignees,omitempty"`
		WorkedBy     []string       `json:"worked_by,omitempty"`
		Decisions    *wireDecisions `json:"decisions,omitempty"`
		DesignStage  string         `json:"design_stage,omitempty"`
		Idea         string         `json:"idea,omitempty"`
		IdeaStage    string         `json:"idea_stage,omitempty"`
		Captured     bool           `json:"captured,omitempty"`
		DocHash      string         `json:"doc_hash,omitempty"`
		Created      string         `json:"created,omitempty"`
		Since        *float64       `json:"since,omitempty"`
		Problem      string         `json:"problem,omitempty"`
		NonGoals     string         `json:"non_goals,omitempty"`
		Solution     string         `json:"solution,omitempty"`
		Theme        string         `json:"theme,omitempty"`
		Design       []wireSection  `json:"design"`
		Extra        []wireSection  `json:"extra"`
		DocSections  []wireSection  `json:"doc_sections,omitempty"`
		HasExplainer bool           `json:"has_explainer,omitempty"`
		CheckSh      string         `json:"check_sh,omitempty"`
		Specs        []wireFile     `json:"specs"`
		Guesses      []GuessFact    `json:"guesses"`
		Reviews      []wireReview   `json:"reviews"`
		Refutes      []wireFile     `json:"refutes"`
		OpenHuman    []string       `json:"open_human"`
		Approval     *wireApproval  `json:"approval,omitempty"`
		Rework       []wireRework   `json:"rework"`
		Cost         *CostFact      `json:"cost,omitempty"`
		Links        LinksFact      `json:"links"`
		MemberItems  []wireMember   `json:"member_items,omitempty"`
	}
	type wireEnv struct {
		State string   `json:"state"`
		Item  wireItem `json:"item"`
	}

	sectionsOf := func(src *IndexedItem) (prob, sol string, design, extra []wireSection) {
		prob, sol = src.Problem, src.Solution
		design = make([]wireSection, 0, len(src.DesignParts))
		for _, dp := range src.DesignParts {
			design = append(design, wireSection{Heading: dp.Heading, Text: dp.Text, Size: dp.Size})
		}
		extra = make([]wireSection, 0, len(src.ExtraParts))
		for _, ep := range src.ExtraParts {
			extra = append(extra, wireSection{Heading: ep.Heading, Text: ep.Text, Size: ep.Size})
		}
		// Done/retired items do not pre-split DocText during snapshot build; parse on demand for the reader.
		if prob == "" && sol == "" && len(design) == 0 && len(extra) == 0 && src.DocText != "" {
			sec := trackerfmt.Sections(src.DocText, nil)
			prob = sec.Problem
			sol = sec.Solution
			for _, dp := range sec.Design {
				design = append(design, wireSection{Heading: dp.Heading, Text: dp.Text, Size: len(dp.Text)})
			}
			if sec.Acceptance != "" {
				extra = append(extra, wireSection{Heading: "Acceptance criteria", Text: sec.Acceptance, Size: len(sec.Acceptance)})
			}
			if sec.TestPlan != "" {
				extra = append(extra, wireSection{Heading: "Test plan", Text: sec.TestPlan, Size: len(sec.TestPlan)})
			}
		}
		return prob, sol, design, extra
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
	trib := definedTributaryOf(snap, it.Root, it.Tributary, it.Where == "done")
	risk := it.Risk
	if it.Kind != "raft" {
		risk, _ = trackerfmt.ParseRiskLevel(it.Risk)
	}
	prob, sol, design, extra := sectionsOf(it)
	nonGoals := extractSection(it.DocText, "Non-goals")
	theme := ""
	if it.Kind == "raft" {
		theme = extractSection(it.DocText, "Theme")
	}
	docSections := extractAllDocSections(it.DocText, templates)

	specMap := itemSpecs(it)
	specNames := make([]string, 0, len(specMap))
	for k := range specMap {
		specNames = append(specNames, k)
	}
	sort.Strings(specNames)
	specs := make([]wireFile, 0, len(specNames))
	for _, k := range specNames {
		body := specMap[k]
		specs = append(specs, wireFile{Name: k, Text: trackerfmt.ClipAt(body, itemFileClipCap), Size: len(body)})
	}

	verdictByName := make(map[string]string, len(it.Reviews))
	for _, r := range it.Reviews {
		verdictByName[r.Name] = r.Verdict
	}
	revNames := make([]string, 0, len(it.ReviewFiles))
	refNames := make([]string, 0, len(it.ReviewFiles))
	for k := range it.ReviewFiles {
		if refuteFileRe.MatchString(k) {
			refNames = append(refNames, k)
		} else {
			revNames = append(revNames, k)
		}
	}
	sort.Strings(revNames)
	sort.Strings(refNames)
	reviews := make([]wireReview, 0, len(revNames))
	for _, k := range revNames {
		body := it.ReviewFiles[k]
		stem := strings.TrimSuffix(k, ".md")
		reviews = append(reviews, wireReview{Name: k, Verdict: verdictByName[stem], Text: body, Size: len(body)})
	}
	if len(reviews) == 0 && it.HasIdeaReview && it.IdeaReviewText != "" {
		reviews = append(reviews, wireReview{Name: "idea-review-001.md", Verdict: trackerfmt.VerdictOf(it.IdeaReviewText), Text: it.IdeaReviewText, Size: len(it.IdeaReviewText)})
	}
	refutes := make([]wireFile, 0, len(refNames))
	for _, k := range refNames {
		body := it.ReviewFiles[k]
		refutes = append(refutes, wireFile{Name: k, Text: body, Size: len(body)})
	}

	guesses := make([]GuessFact, 0, len(it.Guesses))
	guesses = append(guesses, it.Guesses...)

	openHuman := make([]string, 0, len(it.OpenHuman))
	openHuman = append(openHuman, it.OpenHuman...)

	rework := make([]wireRework, 0, len(it.ReworkEntries))
	for _, rw := range it.ReworkEntries {
		rework = append(rework, wireRework{
			N:        rw.N,
			Stage:    rw.Stage,
			When:     rw.When,
			Guess:    rw.Guess,
			Owner:    rw.Owner,
			Rejected: rw.Rejected,
		})
	}

	var approval *wireApproval
	if it.Kind == "issue" && (it.ApprovalState != "" || it.HasApproval || it.ApprovalWhy != "") {
		ch := make([]string, 0, len(it.ApprovalChanged))
		ch = append(ch, it.ApprovalChanged...)
		approval = &wireApproval{
			State:    it.ApprovalState,
			Why:      it.ApprovalWhy,
			Hash:     it.ApprovalHash,
			LastWhen: it.LastApprovalWhen,
			Changed:  ch,
			Raw:      it.ApprovalText,
		}
	}

	members := make([]string, 0, len(it.Issues))
	members = append(members, it.Issues...)
	deps := make([]string, 0, len(it.DependsOn))
	deps = append(deps, it.DependsOn...)

	decisionsOf := func(src *IndexedItem) *wireDecisions {
		if src == nil || (src.Decisions == nil && len(src.DecisionsErrs) == 0) {
			return nil
		}
		if len(src.DecisionsErrs) > 0 {
			return &wireDecisions{
				None:    false,
				Entries: []decisions.Entry{},
				Errors:  slices.Clone(src.DecisionsErrs),
			}
		}
		entries := make([]decisions.Entry, 0, len(src.Decisions.Entries))
		entries = append(entries, src.Decisions.Entries...)
		return &wireDecisions{
			None:    src.Decisions.None,
			Entries: entries,
		}
	}

	var memberItems []wireMember
	if it.Kind == "raft" && len(it.Issues) > 0 {
		memberItems = make([]wireMember, 0, len(it.Issues))
		for _, mid := range it.Issues {
			mi := snap.Items[mid]
			if mi == nil || !mi.DocExists {
				continue
			}
			mProb, mSol, mDes, mExt := sectionsOf(mi)
			mRisk, _ := trackerfmt.ParseRiskLevel(mi.Risk)
			mState := mi.Where
			if mState == "backlog" && mi.Closed {
				mState = "closed"
			}
			mTitle := mi.Title
			if mTitle == "" {
				mTitle = mi.Slug
			}
			memberItems = append(memberItems, wireMember{
				ID:            mi.ID,
				Title:         mTitle,
				State:         mState,
				Risk:          mRisk,
				Assignees:     mi.Assignees,
				WorkedBy:      slices.Clone(mi.WorkedBy),
				Decisions:     decisionsOf(mi),
				DesignStage:   mi.Design,
				Problem:       mProb,
				Solution:      mSol,
				Design:        mDes,
				Extra:         mExt,
				HasCheckSh:    mi.HasCheckSh,
				CheckSh:       mi.CheckShText,
				SpecCount:     len(itemSpecs(mi)),
				ApprovalState: mi.ApprovalState,
				ApprovalWhy:   mi.ApprovalWhy,
				HasExplainer:  mi.Kind == "issue" && mi.HasExplainer,
			})
		}
	}

	wi := wireItem{
		ID:           it.ID,
		Kind:         kind,
		Title:        title,
		Project:      it.Project,
		State:        state,
		Status:       it.EffectiveStatus,
		Tributary:    trib,
		Raft:         it.Raft,
		Members:      members,
		DependsOn:    deps,
		Risk:         risk,
		Assignees:    it.Assignees,
		WorkedBy:     slices.Clone(it.WorkedBy),
		Decisions:    decisionsOf(it),
		DesignStage:  it.Design,
		Idea:         it.Idea,
		IdeaStage:    it.IdeaStage,
		Captured:     it.Captured,
		DocHash:      it.DocHash,
		Created:      it.Created,
		Since:        it.Since,
		Problem:      prob,
		NonGoals:     nonGoals,
		Solution:     sol,
		Theme:        theme,
		Design:       design,
		Extra:        extra,
		DocSections:  docSections,
		HasExplainer: it.Kind == "issue" && it.HasExplainer,
		CheckSh:      it.CheckShText,
		Specs:        specs,
		Guesses:      guesses,
		Reviews:      reviews,
		Refutes:      refutes,
		OpenHuman:    openHuman,
		Approval:     approval,
		Rework:       rework,
		Cost:         it.Cost,
		Links:        it.Links,
		MemberItems:  memberItems,
	}
	b, err := json.Marshal(wireEnv{State: "ok", Item: wi})
	if err != nil {
		return nil, "", false
	}
	return b, weakETag(b), true
}

// extractAllDocSections splits every top-level "## <heading>" section in document order,
// ignoring headings inside fenced code blocks, dropping template comments, omitting empty
// sections, and applying no truncation cap.
func extractAllDocSections(doc string, templates map[string]bool) []wireSection {
	if doc == "" {
		return nil
	}
	norm := strings.ReplaceAll(doc, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	start := 0
	if len(lines) > 0 && lines[0] == "---" {
		for i := 1; i < len(lines); i++ {
			if lines[i] == "---" {
				start = i + 1
				break
			}
		}
	}
	bodyLines := lines[start:]
	inFence, _ := trackerfmt.CodeMap(bodyLines)

	var out []wireSection
	curHeading := ""
	var curBody []string
	flush := func() {
		if curHeading == "" {
			curBody = nil
			return
		}
		raw := strings.Join(curBody, "\n")
		if templates != nil {
			raw, _ = trackerfmt.DropTemplates(raw, templates)
		}
		text := strings.TrimSpace(raw)
		if text != "" {
			out = append(out, wireSection{
				Heading: curHeading,
				Text:    text,
				Size:    len(text),
			})
		}
		curHeading = ""
		curBody = nil
	}
	for i, line := range bodyLines {
		if !inFence[i] && strings.HasPrefix(line, "## ") {
			flush()
			curHeading = strings.TrimSpace(strings.TrimPrefix(line, "## "))
			continue
		}
		if curHeading != "" {
			curBody = append(curBody, line)
		}
	}
	flush()
	return out
}

func extractSection(doc, heading string) string {
	if doc == "" || heading == "" {
		return ""
	}
	hay := "\n" + strings.ReplaceAll(doc, "\r\n", "\n")
	marker := "\n## " + heading + "\n"
	idx := strings.Index(hay, marker)
	if idx < 0 {
		return ""
	}
	rest := hay[idx+len(marker):]
	if nxt := strings.Index(rest, "\n## "); nxt >= 0 {
		rest = rest[:nxt]
	}
	return strings.TrimSpace(rest)
}
