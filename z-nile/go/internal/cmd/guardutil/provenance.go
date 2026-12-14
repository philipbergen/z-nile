package guardutil

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// ProvenanceEvents lists every allowed event name in a provenance.md table.
var ProvenanceEvents = []string{"approved", "unblocked", "confirmed", "ranked", "rafted", "delivered"}

// ProvenancePublishedEvents lists the provenance events that direct origin/main publishes may append.
var ProvenancePublishedEvents = []string{"unblocked", "confirmed", "ranked"}

// ProvenanceRow holds one parsed four-cell row of a provenance.md record.
type ProvenanceRow struct {
	When   string
	Event  string
	Actor  string
	Detail string
}

var (
	provHeaderRe     = regexp.MustCompile(`^# Provenance: (\S+)$`)
	provRowRe        = regexp.MustCompile(`^\| (\d{4}-\d{2}-\d{2} \d{2}:\d{2}) \| (\S+) \| ([^|]*) \| ([^|]*) \|$`)
	provHumanActorRe = regexp.MustCompile(`^human:\S`)
	provAgentActorRe = regexp.MustCompile(`^agent:[a-z0-9-]+ effort [A-Za-z0-9]+$`)
	provDetailNLRe   = regexp.MustCompile(`[\r\n]+`)
)

func stripProvenanceActorSuffix(value string) string {
	if s, ok := strings.CutSuffix(value, " (from git)"); ok {
		return s
	}
	if s, ok := strings.CutSuffix(value, " (from git, first add)"); ok {
		return s
	}
	return value
}

func isLiveProvenanceForm(value string) bool {
	if strings.ContainsAny(value, "\r\n|") {
		return false
	}
	if provHumanActorRe.MatchString(value) {
		return true
	}
	return provAgentActorRe.MatchString(value)
}

// IsLiveProvenanceActor reports whether value is a recordable live actor (no git suffix and not "unknown").
func IsLiveProvenanceActor(value string) bool {
	return isLiveProvenanceForm(value) && stripProvenanceActorSuffix(value) == value
}

// IsValidProvenanceActor reports whether value matches the stored provenance actor grammar.
func IsValidProvenanceActor(value string) bool {
	base := stripProvenanceActorSuffix(value)
	return base == "unknown" || isLiveProvenanceForm(base)
}

// ParseProvenance validates and parses a provenance.md file strictly according to provenance.luau.
func ParseProvenance(text string) ([]ProvenanceRow, error) {
	if text == "" || !strings.HasSuffix(text, "\n") {
		return nil, fmt.Errorf("record is missing its final newline")
	}
	lines := strings.Split(text[:len(text)-1], "\n")
	for i, line := range lines {
		if strings.ContainsRune(line, '\r') {
			return nil, fmt.Errorf("line %d contains a carriage return", i+1)
		}
	}
	if len(lines) < 1 || !provHeaderRe.MatchString(lines[0]) {
		return nil, fmt.Errorf("line 1 is not `# Provenance: <id>`")
	}
	if len(lines) < 2 || lines[1] != "" {
		return nil, fmt.Errorf("line 2 is not empty")
	}
	if len(lines) < 3 || lines[2] != "| when | event | actor | detail |" {
		return nil, fmt.Errorf("line 3 is not the table header")
	}
	if len(lines) < 4 || lines[3] != "|---|---|---|---|" {
		return nil, fmt.Errorf("line 4 is not the table separator")
	}
	rows := make([]ProvenanceRow, 0, len(lines)-4)
	for i := 4; i < len(lines); i++ {
		line := lines[i]
		m := provRowRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("line %d is not a four-cell row: %s", i+1, line)
		}
		when, event, actor, detail := m[1], m[2], m[3], m[4]
		if !slices.Contains(ProvenanceEvents, event) {
			return nil, fmt.Errorf("line %d: unknown event %s", i+1, event)
		}
		if !IsValidProvenanceActor(actor) {
			return nil, fmt.Errorf("line %d: bad actor %s", i+1, actor)
		}
		rows = append(rows, ProvenanceRow{
			When:   when,
			Event:  event,
			Actor:  actor,
			Detail: detail,
		})
	}
	return rows, nil
}

// RenderProvenance serializes id and rows into the canonical provenance.md format.
func RenderProvenance(id string, rows []ProvenanceRow) string {
	var b strings.Builder
	b.WriteString("# Provenance: ")
	b.WriteString(id)
	b.WriteString("\n\n| when | event | actor | detail |\n|---|---|---|---|\n")
	for _, r := range rows {
		b.WriteString("| ")
		b.WriteString(r.When)
		b.WriteString(" | ")
		b.WriteString(r.Event)
		b.WriteString(" | ")
		b.WriteString(r.Actor)
		b.WriteString(" | ")
		b.WriteString(r.Detail)
		b.WriteString(" |\n")
	}
	return b.String()
}

func cleanProvenanceDetail(detail string) string {
	piped := strings.ReplaceAll(detail, "|", "/")
	return provDetailNLRe.ReplaceAllString(piped, " ")
}

// RecordProvenance appends one validated row to existing provenance.md text (or starts a new record when hasExisting is false).
func RecordProvenance(existing string, hasExisting bool, id, event, actor, detail, now string) (string, error) {
	if !slices.Contains(ProvenanceEvents, event) {
		return "", fmt.Errorf("unknown event %s", event)
	}
	if !IsLiveProvenanceActor(actor) {
		return "", fmt.Errorf("not a recordable actor: %s", actor)
	}
	var rows []ProvenanceRow
	if hasExisting {
		parsed, err := ParseProvenance(existing)
		if err != nil {
			return "", err
		}
		rows = parsed
	}
	rows = append(rows, ProvenanceRow{
		When:   now,
		Event:  event,
		Actor:  actor,
		Detail: cleanProvenanceDetail(detail),
	})
	return RenderProvenance(id, rows), nil
}

// Front holds the status and raft frontmatter fields of a tracker document at one commit.
type Front struct {
	Status string
	Raft   string
}

// Mark describes whether an item's history was cut at a compaction or ambiguous.
type Mark struct {
	Note string
	Cut  bool
}

// SpendRef holds the minimal spend-row fields used by who to resolve the delivering worker.
type SpendRef struct {
	When  string
	Phase string
	Model string
	Host  string
	CLI   string
}

// Entry represents one merged provenance line (either derived from git or stored in provenance.md).
type Entry struct {
	When   string
	Event  string
	Actor  string
	Detail string
	Source string
	At     *int64
}

// Derived holds the provenance events reconstructed from mainline git history before merging provenance.md.
type Derived struct {
	Idea      *Entry
	Statuses  []Entry
	Unblocked []Entry
	Rafted    *Entry
	Delivered *Entry
	Merged    *Entry
}

var (
	provModelNonAlnumRe  = regexp.MustCompile(`[^a-z0-9]+`)
	provCoAuthorRe       = regexp.MustCompile(`(?i)^co-authored-by:(.*)$`)
	provPersonAngleRe    = regexp.MustCompile(`^\s*(.*?)\s*<([^>]*)>\s*$`)
	provStatusWordRe     = regexp.MustCompile(`^([^-\s]+)`)
	provUnblockSubjectRe = regexp.MustCompile(`^tracker: [fdcR]\d{4} new$`)
	provRaftPartRe       = regexp.MustCompile(`^\s*(raft=\S+)\s*$`)
)

// ModelID normalizes free-form model text into lowercase hyphen-separated tokens.
func ModelID(text string) string {
	dashed := provModelNonAlnumRe.ReplaceAllString(strings.ToLower(text), "-")
	return strings.Trim(dashed, "-")
}

func provStamp(unixSec int64) string {
	return time.Unix(unixSec, 0).UTC().Format("2006-01-02 15:04")
}

func parseTrailerPerson(value string) (name, email string) {
	if m := provPersonAngleRe.FindStringSubmatch(value); m != nil {
		name = strings.TrimSpace(m[1])
		email = strings.ToLower(strings.TrimSpace(m[2]))
		return name, email
	}
	return strings.TrimSpace(value), ""
}

// FromTrailer interprets one Co-Authored-By trailer line as a git-derived agent actor, or "" for non-agents/humans.
func FromTrailer(trailer string, people map[string]bool) string {
	m := provCoAuthorRe.FindStringSubmatch(trailer)
	if m == nil {
		return ""
	}
	name, email := parseTrailerPerson(m[1])
	mid := ModelID(name)
	if name == "" || mid == "" {
		return ""
	}
	if people != nil && email != "" && people[email] {
		return ""
	}
	return fmt.Sprintf("agent:%s effort unknown (from git)", mid)
}

// AgentOf returns the agent actor of the last non-human Co-Authored-By value in values, or "".
func AgentOf(values []string, people map[string]bool) string {
	agent := ""
	for _, value := range values {
		if a := FromTrailer("Co-Authored-By: "+value, people); a != "" {
			agent = a
		}
	}
	return agent
}

// FromCommit returns the git-derived actor of a commit (last non-human trailer agent, else human author).
func FromCommit(author string, trailers []string, people map[string]bool) string {
	if a := AgentOf(trailers, people); a != "" {
		return a
	}
	return fmt.Sprintf("human:%s (from git)", author)
}

func allCommitTrailers(c Commit) []string {
	out := make([]string, 0, len(c.Trailers)+len(c.SideTrailers))
	out = append(out, c.Trailers...)
	out = append(out, c.SideTrailers...)
	return out
}

func commitActorOf(c Commit, people map[string]bool) string {
	author := c.Author
	if author == "" {
		author = "unknown"
	}
	return FromCommit(author, allCommitTrailers(c), people)
}

func isProvRecordPath(p string) bool {
	return strings.HasSuffix(p, "/provenance.md")
}

func provAreaOf(p string) string {
	if strings.Contains(p, "/done/") {
		return "done"
	}
	if strings.Contains(p, "/active/") {
		return "active"
	}
	return "backlog"
}

func provWordOf(status string) string {
	if m := provStatusWordRe.FindStringSubmatch(status); m != nil {
		return m[1]
	}
	return ""
}

// Select derives idea, status changes, unblocked, rafted, delivered, and merged entries from mainline life commits.
func Select(life []Commit, people map[string]bool, fronts map[string]Front, mark Mark) Derived {
	out := Derived{
		Statuses:  make([]Entry, 0),
		Unblocked: make([]Entry, 0),
	}
	records := make(map[string]bool)
	rows := make([]Commit, 0, len(life))
	for _, c := range life {
		if isProvRecordPath(c.Path) {
			records[c.SHA] = true
		} else if c.Doc {
			rows = append(rows, c)
		}
	}
	type stepItem struct {
		c     Commit
		front *Front
		area  string
	}
	steps := make([]stepItem, 0, len(life))
	seen := make(map[string]bool)
	for i := len(life) - 1; i >= 0; i-- {
		c := life[i]
		if c.Doc && !isProvRecordPath(c.Path) && c.Status != "D" && !seen[c.SHA] {
			seen[c.SHA] = true
			var fp *Front
			if f, ok := fronts[c.SHA+":"+c.Path]; ok {
				fc := f
				fp = &fc
			}
			steps = append(steps, stepItem{c: c, front: fp, area: provAreaOf(c.Path)})
		}
	}
	makeEntry := func(c Commit, event, actor, detail string) Entry {
		at := c.Time
		return Entry{
			When:   provStamp(c.Time),
			Event:  event,
			Actor:  actor,
			Detail: detail,
			Source: "git",
			At:     &at,
		}
	}
	capture, isCapture := Capture(rows)
	if mark.Cut && len(steps) > 0 {
		c0 := steps[0].c
		capture, isCapture = &c0, false
	}
	if capture != nil && capture.Author != "" {
		how := "from git, first add"
		if isCapture {
			how = "from git"
		}
		e := makeEntry(*capture, "idea", fmt.Sprintf("human:%s (%s)", capture.Author, how), mark.Note)
		out.Idea = &e
	}
	prevWord := ""
	prevArea := ""
	for _, st := range steps {
		word := ""
		if st.front != nil {
			word = provWordOf(st.front.Status)
		}
		delivery := st.area == "done" && prevArea != "" && prevArea != "done" && out.Delivered == nil
		if delivery {
			raft := ""
			if st.front != nil {
				raft = st.front.Raft
			}
			detail := ""
			if raft != "" {
				detail = "raft=" + raft
			}
			del := makeEntry(st.c, "delivered", commitActorOf(st.c, people), detail)
			out.Delivered = &del
			mergeActor := AgentOf(allCommitTrailers(st.c), people)
			if mergeActor == "" {
				mergeActor = "unknown"
			}
			mrg := makeEntry(st.c, "merged", mergeActor, "")
			out.Merged = &mrg
		} else if word != "" && prevWord != "" && word != prevWord {
			if word == "new" && provUnblockSubjectRe.MatchString(st.c.Subject) {
				if !records[st.c.SHA] {
					out.Unblocked = append(out.Unblocked, makeEntry(st.c, "unblocked", commitActorOf(st.c, people), ""))
				}
			} else {
				out.Statuses = append(out.Statuses, makeEntry(st.c, "status:"+word, commitActorOf(st.c, people), ""))
			}
		}
		if word != "" {
			prevWord = word
		}
		prevArea = st.area
	}
	current := ""
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].front != nil {
			current = steps[i].front.Raft
			break
		}
	}
	if current != "" {
		startIdx := -1
		for i, st := range steps {
			if st.front != nil {
				if st.front.Raft == current {
					if startIdx < 0 {
						startIdx = i
					}
				} else {
					startIdx = -1
				}
			}
		}
		if mark.Cut && startIdx == 0 {
			startIdx = -1
		}
		if startIdx >= 0 {
			r := makeEntry(steps[startIdx].c, "rafted", commitActorOf(steps[startIdx].c, people), "raft="+current)
			out.Rafted = &r
		}
	}
	return out
}

func provRaftPart(detail string) string {
	for _, part := range strings.Split(detail, ";") {
		if m := provRaftPartRe.FindStringSubmatch(part); m != nil {
			return m[1]
		}
	}
	return ""
}

func provHasStored(rows []ProvenanceRow, event string, entry Entry) bool {
	want := provRaftPart(entry.Detail)
	for _, r := range rows {
		if r.Event == event && (want == "" || provRaftPart(r.Detail) == want) {
			return true
		}
	}
	return false
}

func provWithWorker(detail, worker string) string {
	if worker == "" {
		return detail
	}
	if detail == "" {
		return "worker=" + worker
	}
	return detail + "; worker=" + worker
}

// Merge unites git-derived entries and stored provenance.md rows oldest first, applying record precedence and worker detail.
func Merge(derived Derived, rows []ProvenanceRow, worker string) []Entry {
	type rankedEntry struct {
		entry Entry
		rank  int
	}
	list := make([]rankedEntry, 0, len(rows)+len(derived.Statuses)+len(derived.Unblocked)+4)
	addDerived := func(e *Entry) {
		if e != nil {
			list = append(list, rankedEntry{entry: *e, rank: len(list) + 1})
		}
	}
	addDerived(derived.Idea)
	for i := range derived.Statuses {
		addDerived(&derived.Statuses[i])
	}
	for i := range derived.Unblocked {
		addDerived(&derived.Unblocked[i])
	}
	if derived.Rafted != nil && !provHasStored(rows, "rafted", *derived.Rafted) {
		addDerived(derived.Rafted)
	}
	if derived.Delivered != nil && !provHasStored(rows, "delivered", *derived.Delivered) {
		addDerived(derived.Delivered)
	}
	addDerived(derived.Merged)
	for i, r := range rows {
		list = append(list, rankedEntry{
			entry: Entry{
				When:   r.When,
				Event:  r.Event,
				Actor:  r.Actor,
				Detail: r.Detail,
				Source: "record",
			},
			rank: i + 1,
		})
	}
	for i := range list {
		if list[i].entry.Event == "delivered" {
			list[i].entry.Detail = provWithWorker(list[i].entry.Detail, worker)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i].entry, list[j].entry
		if a.When != b.When {
			return a.When < b.When
		}
		if a.Source != b.Source {
			return a.Source == "git"
		}
		if a.At != nil && b.At != nil && *a.At != *b.At {
			return *a.At < *b.At
		}
		return list[i].rank < list[j].rank
	})
	out := make([]Entry, len(list))
	for i, item := range list {
		out[i] = item.entry
	}
	return out
}

// WorkerRow picks the newest deliver spend row with a model, else the newest build spend row with a model.
func WorkerRow(rows []SpendRef) *SpendRef {
	for _, phase := range []string{"deliver", "build"} {
		var best *SpendRef
		for i := range rows {
			r := rows[i]
			if r.Phase == phase && r.Model != "" {
				if best == nil || r.When >= best.When {
					rc := r
					best = &rc
				}
			}
		}
		if best != nil {
			return best
		}
	}
	return nil
}

// WorkerOf formats host/cli/model from row for the non-empty parts, or "" when none exist.
func WorkerOf(row *SpendRef) string {
	if row == nil {
		return ""
	}
	parts := make([]string, 0, 3)
	for _, part := range []string{row.Host, row.CLI, row.Model} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

// FormatLine formats one `./zn who` output line: `<when>  <event>  <actor>[  <detail>]  (<source>)`.
func FormatLine(e Entry) string {
	parts := []string{e.When, e.Event, e.Actor}
	if e.Detail != "" {
		parts = append(parts, e.Detail)
	}
	parts = append(parts, fmt.Sprintf("(%s)", e.Source))
	return strings.Join(parts, "  ")
}
