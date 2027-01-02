package approve

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"znile/internal/fsx"
	"znile/internal/store"
)

// The files of an approval run, under <main checkout>/.cache/approve/<run>/. Nothing in it records an approval.
const (
	// QueueFile holds what was walked: id, place, contract hash, verdict and parts. Written when the run is made.
	QueueFile = "queue.tsv"
	// BriefFile is what the walkthrough session reads. Written with the queue.
	BriefFile = "brief.md"
	// RulingsFile has one row per ruling, written only by `approve --ruling`.
	RulingsFile = "rulings.tsv"
	// AppliedFile is what `--apply` did with each ruling, so that a later one does not ask twice.
	AppliedFile = "applied.tsv"
)

const (
	queueHead   = "id\tplace\thash\tstate\tparts\twhy"
	rulingsHead = "ticket\tguess\taction\tstage\tnote\tlesson\task\tinto"
	appliedHead = "ticket\tguess\toutcome\twhen"

	runStamp   = "20060102T150405Z"
	isoStamp   = "2006-01-02T15:04:05Z"
	runDraws   = 20
	runMaxDays = 14
)

// QueueRow is one ticket as it was walked.
type QueueRow struct {
	ID    string
	Place string // as printed: origin/main or .worktree/<name>
	Hash  string // the contract hash; "-" when the design has none
	State string // "waits" | "working" | "clear"
	Parts string // name=hash;... of the contract's parts; "-" when none
	Why   string
}

// Ruling is what the owner said of one ticket; a cell that does not apply is "-".
type Ruling struct {
	Ticket string
	Guess  string // G<n>, or "-"
	Action string // "approve" | "change"
	Stage  string // idea | design | code for a change
	Note   string // the owner's words
	Lesson string
	Ask    string
	Into   string
}

// Applied is what `--apply` did with one ruling.
type Applied struct {
	Ticket  string
	Guess   string
	Outcome string // "recorded" | "already-approved" | "reworked"
	When    string
}

// RunRecord is the content of a run's folder.
type RunRecord struct {
	Queue   []QueueRow
	Digest  []DigestRow
	Rulings []Ruling
	Applied []Applied
}

var (
	runRe   = regexp.MustCompile(`^\d{8}T\d{6}Z-[0-9a-fA-F]{4}$`)
	guessRe = regexp.MustCompile(`^G\d+$`)
	breakRe = regexp.MustCompile(`[\t\r\n]+`)

	rulingStages = []string{"idea", "design", "code"}
)

// ValidRun reports whether run has the shape of a run id (YYYYMMDDTHHMMSSZ-xxxx), so that no other text reaches a path.
func ValidRun(run string) bool { return runRe.MatchString(run) }

// ValidTicket reports whether id is an issue's id.
func ValidTicket(id string) bool { return store.IsIssueID(id) }

// ValidGuess reports whether guess is a guess id, or "-" for none.
func ValidGuess(guess string) bool { return guess == "-" || guessRe.MatchString(guess) }

// RunID is the id of a run made at now with the random part n.
func RunID(now time.Time, n uint16) string {
	return fmt.Sprintf("%s-%04x", now.UTC().Format(runStamp), n)
}

// BaseDir is the folder that holds every run of the checkout at root.
func BaseDir(root string) string { return filepath.Join(root, ".cache", "approve") }

// RunDir is the folder of run, "" when run is no run id.
func RunDir(root, run string) string {
	if !ValidRun(run) {
		return ""
	}
	return filepath.Join(BaseDir(root), run)
}

// Cell is text as one cell of a run's table: no tab or line break, never empty.
func Cell(text string) string {
	if flat := strings.TrimSpace(breakRe.ReplaceAllString(text, " ")); flat != "" {
		return flat
	}
	return "-"
}

func renderTable(head string, rows [][]string) string {
	var b strings.Builder
	b.WriteString(head + "\n")
	for _, row := range rows {
		for n, c := range row {
			if n > 0 {
				b.WriteByte('\t')
			}
			b.WriteString(Cell(c))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func parseTable(text, head, name string) ([][]string, error) {
	lines := strings.Split(text, "\n")
	if lines[0] != head {
		return nil, fmt.Errorf("%s: the first line is not %q", name, strings.ReplaceAll(head, "\t", " "))
	}
	width := strings.Count(head, "\t") + 1
	var out [][]string
	for n, line := range lines[1:] {
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != width {
			return nil, fmt.Errorf("%s: line %d has %d columns, not %d", name, n+2, len(cols), width)
		}
		out = append(out, cols)
	}
	return out, nil
}

// RenderQueue writes rows as queue.tsv.
func RenderQueue(rows []QueueRow) string {
	cells := make([][]string, 0, len(rows))
	for _, r := range rows {
		cells = append(cells, []string{r.ID, r.Place, r.Hash, r.State, r.Parts, r.Why})
	}
	return renderTable(queueHead, cells)
}

// ParseQueue reads queue.tsv.
func ParseQueue(text string) ([]QueueRow, error) {
	rows, err := parseTable(text, queueHead, QueueFile)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(rows))
	out := make([]QueueRow, 0, len(rows))
	for _, c := range rows {
		switch {
		case !ValidTicket(c[0]):
			return nil, fmt.Errorf("%s: %q is not a ticket id", QueueFile, c[0])
		case seen[c[0]]:
			return nil, fmt.Errorf("%s: %s is listed twice", QueueFile, c[0])
		case !slices.Contains([]string{"waits", "working", "clear"}, c[3]):
			return nil, fmt.Errorf("%s: %s has the unknown verdict %q", QueueFile, c[0], c[3])
		}
		seen[c[0]] = true
		out = append(out, QueueRow{ID: c[0], Place: c[1], Hash: c[2], State: c[3], Parts: c[4], Why: c[5]})
	}
	return out, nil
}

// RenderRulings writes list as rulings.tsv.
func RenderRulings(list []Ruling) string {
	cells := make([][]string, 0, len(list))
	for _, r := range list {
		cells = append(cells, []string{r.Ticket, r.Guess, r.Action, r.Stage, r.Note, r.Lesson, r.Ask, r.Into})
	}
	return renderTable(rulingsHead, cells)
}

// ParseRulings reads rulings.tsv.
func ParseRulings(text string) ([]Ruling, error) {
	rows, err := parseTable(text, rulingsHead, RulingsFile)
	if err != nil {
		return nil, err
	}
	out := make([]Ruling, 0, len(rows))
	for _, c := range rows {
		if (c[0] != digestTicket && !ValidTicket(c[0]) && !store.IsRaftID(c[0])) || !ValidGuess(c[1]) {
			return nil, fmt.Errorf(`%s: "%s %s" is not a ticket and a guess`, RulingsFile, c[0], c[1])
		}
		if c[2] != "approve" && c[2] != "change" {
			return nil, fmt.Errorf("%s: %s has the unknown action %q", RulingsFile, c[0], c[2])
		}
		out = append(out, Ruling{Ticket: c[0], Guess: c[1], Action: c[2], Stage: c[3], Note: c[4], Lesson: c[5], Ask: c[6], Into: c[7]})
	}
	return out, nil
}

// RenderApplied writes list as applied.tsv.
func RenderApplied(list []Applied) string {
	cells := make([][]string, 0, len(list))
	for _, a := range list {
		cells = append(cells, []string{a.Ticket, a.Guess, a.Outcome, a.When})
	}
	return renderTable(appliedHead, cells)
}

// ParseApplied reads applied.tsv.
func ParseApplied(text string) ([]Applied, error) {
	rows, err := parseTable(text, appliedHead, AppliedFile)
	if err != nil {
		return nil, err
	}
	out := make([]Applied, 0, len(rows))
	for _, c := range rows {
		if (c[0] != digestTicket && !ValidTicket(c[0]) && !store.IsRaftID(c[0])) || !ValidGuess(c[1]) || !slices.Contains([]string{"recorded", "already-approved", "reworked"}, c[2]) {
			return nil, fmt.Errorf(`%s: "%s %s %s" is not a ticket, a guess and an outcome`, AppliedFile, c[0], c[1], c[2])
		}
		out = append(out, Applied{Ticket: c[0], Guess: c[1], Outcome: c[2], When: c[3]})
	}
	return out, nil
}

// RulingRefusal is why r may not be added to a run with this queue and these rulings, "" when it may.
func RulingRefusal(queue []QueueRow, rulings []Ruling, r Ruling) string {
	return RulingRefusalWithUnits(queue, rulings, r, nil)
}

// RulingRefusalWithUnits validates r including raft-level approve rulings and cross-level conflicts using unitOf.
func RulingRefusalWithUnits(queue []QueueRow, rulings []Ruling, r Ruling, unitOf map[string]string) string {
	return RulingRefusalWithDigest(queue, rulings, r, unitOf, nil)
}

// RulingRefusalWithDigest validates r including digest and raft rulings and bidirectional overlap conflicts.
func RulingRefusalWithDigest(queue []QueueRow, rulings []Ruling, r Ruling, unitOf map[string]string, digest []DigestRow) string {
	inDigest := func(id string) bool {
		return slices.ContainsFunc(digest, func(d DigestRow) bool { return d.ID == id })
	}
	digestHasMember := func(raftID string) string {
		for _, d := range digest {
			if unitOf[d.ID] == raftID {
				return d.ID
			}
		}
		return ""
	}
	if r.Ticket == digestTicket {
		if len(digest) == 0 {
			return "this run has no low-risk digest to approve"
		}
		if r.Action != "approve" {
			return fmt.Sprintf("a digest ruling must be approve, not %s (file change rulings on individual tickets)", r.Action)
		}
		if !ValidGuess(r.Guess) {
			return r.Guess + " is not a guess id (G<n>) or none"
		}
		if r.Guess != "-" || r.Stage != "-" {
			return "an approval of digest takes no guess and no stage"
		}
		for _, old := range rulings {
			if old.Ticket == digestTicket {
				return "digest already has a ruling in this run"
			}
			if inDigest(old.Ticket) {
				return fmt.Sprintf("%s already has a ruling that conflicts with digest approve", old.Ticket)
			}
			if store.IsRaftID(old.Ticket) {
				if mid := digestHasMember(old.Ticket); mid != "" {
					return fmt.Sprintf("%s already has a raft ruling (%s) overlapping digest member %s", old.Ticket, old.Ticket, mid)
				}
			}
		}
		return ""
	}
	if store.IsRaftID(r.Ticket) {
		if unitOf == nil {
			return r.Ticket + " is not a ticket id"
		}
		if r.Action != "approve" {
			return fmt.Sprintf("a raft ruling on %s must be approve, not %s (file change rulings on individual members)", r.Ticket, r.Action)
		}
		if !ValidGuess(r.Guess) {
			return r.Guess + " is not a guess id (G<n>) or none"
		}
		if r.Guess != "-" || r.Stage != "-" {
			return fmt.Sprintf("an approval of %s takes no guess and no stage", r.Ticket)
		}
		waitingMembers := 0
		for _, q := range queue {
			if unitOf[q.ID] == r.Ticket && q.State == "waits" {
				waitingMembers++
			}
		}
		if waitingMembers == 0 {
			return fmt.Sprintf("%s has no waiting member in this run's queue", r.Ticket)
		}
		for _, old := range rulings {
			if old.Ticket == r.Ticket {
				return fmt.Sprintf("%s already has a ruling in this run", r.Ticket)
			}
			if old.Ticket == digestTicket {
				if mid := digestHasMember(r.Ticket); mid != "" {
					return fmt.Sprintf("digest already has a ruling overlapping %s member %s", r.Ticket, mid)
				}
			}
			if unitOf[old.Ticket] == r.Ticket {
				return fmt.Sprintf("%s already has a member ruling (%s) that conflicts with %s approve", r.Ticket, old.Ticket, r.Ticket)
			}
		}
		return ""
	}
	if !ValidTicket(r.Ticket) {
		return r.Ticket + " is not a ticket id"
	}
	at := slices.IndexFunc(queue, func(q QueueRow) bool { return q.ID == r.Ticket })
	if at < 0 {
		return r.Ticket + " is not in this run's queue: zn approve --queue lists what was walked"
	}
	if queue[at].State != "waits" {
		return fmt.Sprintf("%s does not wait for approval in this run (%s): there is nothing to rule on", r.Ticket, queue[at].State)
	}
	if r.Action != "approve" && r.Action != "change" {
		return fmt.Sprintf("the ruling on %s must be approve or change", r.Ticket)
	}
	if !ValidGuess(r.Guess) {
		return r.Guess + " is not a guess id (G<n>) or none"
	}
	if r.Action == "approve" {
		if r.Guess != "-" || r.Stage != "-" {
			return fmt.Sprintf("an approval of %s takes no guess and no stage", r.Ticket)
		}
	} else {
		switch {
		case !slices.Contains(rulingStages, r.Stage):
			return fmt.Sprintf("the change to %s needs --stage idea, design or code", r.Ticket)
		case r.Note == "-":
			return fmt.Sprintf("the change to %s needs --note with the owner's own words", r.Ticket)
		case (r.Lesson == "-") != (r.Ask == "-"):
			return fmt.Sprintf("the change to %s needs --lesson and --ask together", r.Ticket)
		case r.Ask != "-" && !strings.Contains(r.Ask, "?"):
			return fmt.Sprintf(`the ask of the change to %s must be a question (it has no "?")`, r.Ticket)
		}
	}
	if u := unitOf[r.Ticket]; u != "" {
		for _, old := range rulings {
			if old.Ticket == u {
				return fmt.Sprintf("%s already has a raft ruling (%s) that conflicts with %s %s", r.Ticket, u, r.Ticket, r.Action)
			}
		}
	}
	if inDigest(r.Ticket) {
		for _, old := range rulings {
			if old.Ticket == digestTicket {
				return fmt.Sprintf("digest already has a ruling that conflicts with %s %s", r.Ticket, r.Action)
			}
		}
	}
	for _, old := range rulings {
		if old.Ticket != r.Ticket {
			continue
		}
		if old.Guess == r.Guess && old.Action == r.Action {
			guess := ""
			if r.Guess != "-" {
				guess = r.Guess + " "
			}
			return fmt.Sprintf("%s %salready has a ruling in this run", r.Ticket, guess)
		}
		if old.Action == "approve" || r.Action == "approve" {
			return fmt.Sprintf("%s already has a ruling that conflicts with %s: approve and change exclude each other", r.Ticket, r.Action)
		}
	}
	return ""
}

// BriefEntry is one ticket as the brief tells it, read from the place its approval records.
type BriefEntry struct {
	ID                    string
	Title                 string
	Unit                  string
	State                 string
	Why                   string
	Stage                 string
	Doc                   string
	Place                 string
	Rev                   string // the revision of Place
	Hash                  string
	Problem               string
	Solution              string
	Mode                  string   // resolved/collapsed approval mode for raft checkpoint summaries
	Guesses               []string // every guess in full
	RuledLessons          []string // matching ruled lessons for the ticket's guesses
	Places                []string // lines of the document that mark a guess
	Mockup                string   // path to mockup/index.html when present
	AcceptanceAdaptations []string // summary lines when acceptance/ adaptations or audit lines exist
	Layer                 string   // the layer branch when built
	PR                    string
	Rework                []string
	ApprovalLessons       []string
}

func briefList(b *strings.Builder, label string, items []string) {
	if len(items) == 0 {
		fmt.Fprintf(b, "- %s none\n", label)
		return
	}
	fmt.Fprintf(b, "- %s:\n", label)
	for _, line := range items {
		fmt.Fprintf(b, "  - %s\n", line)
	}
}

func briefText(b *strings.Builder, label, text string) {
	if text == "" {
		text = "(none written)"
	}
	fmt.Fprintf(b, "- %s:\n  %s\n", label, strings.ReplaceAll(text, "\n", "\n  "))
}

// RenderBrief is brief.md: each waiting ticket in queue order with the text its approval will record. notes are problems met reading
// the scope, drafts the count of tickets still being designed.
func RenderBrief(run, scope string, entries []BriefEntry, notes []string, drafts int) string {
	return RenderBriefWithDigest(run, scope, entries, notes, drafts, nil)
}

// RenderBriefWithDigest renders brief.md, adding a low-risk digest section when digest is non-empty.
func RenderBriefWithDigest(run, scope string, entries []BriefEntry, notes []string, drafts int, digest []DigestRow) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Approval run %s\n\n", run)
	fmt.Fprintf(&b, "Scope: %s. Explain from this brief: it holds the text of each ticket as it will be approved, and its revision. Open other files only for extra context, and say so when they differ from the brief. Read it once, then walk the owner through the tickets in this order (work that others build on comes first).\n", scope)
	fmt.Fprintf(&b, "Write each ruling with `zn approve --ruling %s <ticket> approve` or `... change --stage idea|design|code ...`; never record anything else.\n\n", run)
	for _, note := range notes {
		fmt.Fprintf(&b, "Note: %s\n\n", note)
	}
	if len(digest) > 0 {
		fmt.Fprintf(&b, "## Low-risk digest (%d)\n\n", len(digest))
		fmt.Fprintf(&b, "One ruling approves all covered tickets: `zn approve --ruling %s digest approve`\n\n", run)
		for _, d := range digest {
			fmt.Fprintf(&b, "- %s %s [rule=%s, contract=%.12s]\n", d.ID, d.Title, d.Rule, d.Hash)
		}
		b.WriteByte('\n')
	}
	var waits []BriefEntry
	var working []string
	for _, e := range entries {
		if e.State == "waits" {
			waits = append(waits, e)
		} else {
			working = append(working, fmt.Sprintf("%s: %s (%s)", e.ID, e.Title, e.Why))
		}
	}
	fmt.Fprintf(&b, "## Waiting for the owner (%d)\n", len(waits))
	if cp := raftCheckpointLines(run, entries); len(cp) > 0 {
		b.WriteByte('\n')
		for _, line := range cp {
			fmt.Fprintf(&b, "%s\n", line)
		}
	}
	for n, e := range waits {
		fmt.Fprintf(&b, "\n### %d. %s: %s\n", n+1, e.ID, e.Title)
		fmt.Fprintf(&b, "- stage: %s; waits because: %s\n", e.Stage, e.Why)
		fmt.Fprintf(&b, "- belongs to: %s; read from: %s at %s; document: %s; contract: %s\n", e.Unit, e.Place, e.Rev, e.Doc, e.Hash)
		if e.Layer != "" {
			pr := ""
			if e.PR != "" {
				pr = ", pull request " + e.PR
			}
			fmt.Fprintf(&b, "- built on layer: %s%s\n", e.Layer, pr)
		}
		if e.Mockup != "" {
			fmt.Fprintf(&b, "- mockup: %s\n", e.Mockup)
		}
		briefText(&b, "Problem", e.Problem)
		briefText(&b, "Solution", e.Solution)
		briefList(&b, fmt.Sprintf("guesses (%d), in full", len(e.Guesses)), e.Guesses)
		if len(e.RuledLessons) > 0 {
			briefList(&b, "related ruled lessons", e.RuledLessons)
		}
		briefList(&b, "where the design marks a guess", e.Places)
		if len(e.AcceptanceAdaptations) > 0 {
			briefList(&b, "acceptance adaptations and review audit", e.AcceptanceAdaptations)
		}
		if len(e.Rework) > 0 {
			briefList(&b, "rework history", e.Rework)
		}
		if len(e.ApprovalLessons) > 0 {
			briefList(&b, "approval & rejection lessons", e.ApprovalLessons)
		}
	}
	fmt.Fprintf(&b, "\n## Still being worked (%d)\n", len(working)+drafts)
	if drafts > 0 {
		fmt.Fprintf(&b, "- %d tickets are still being designed\n", drafts)
	}
	for _, line := range working {
		fmt.Fprintf(&b, "- %s\n", line)
	}
	if len(working) == 0 && drafts == 0 {
		b.WriteString("none\n")
	}
	return b.String()
}

// Mode is the collapsed raft approval mode carried in BriefEntry for checkpoint summaries.
func raftCheckpointLines(run string, entries []BriefEntry) []string {
	type grp struct {
		ids   []string
		mode  string
		built bool
	}
	var order []string
	groups := make(map[string]*grp)
	for _, e := range entries {
		if e.State != "waits" || !store.IsRaftID(e.Unit) {
			continue
		}
		g := groups[e.Unit]
		if g == nil {
			g = &grp{built: true, mode: e.Mode}
			groups[e.Unit] = g
			order = append(order, e.Unit)
		}
		g.ids = append(g.ids, e.ID)
		if e.Stage != "built" {
			g.built = false
		}
		if g.mode == "" {
			g.mode = e.Mode
		}
	}
	var lines []string
	for _, rid := range order {
		g := groups[rid]
		if len(g.ids) < 2 {
			continue
		}
		stage := "pre-code"
		if g.built {
			stage = "pre-land"
		}
		mode := g.mode
		if mode == "" {
			mode = "pre-code"
		}
		lines = append(lines, fmt.Sprintf("raft checkpoint %s: mode=%s, stage=%s, members=%s (1 ruling: zn approve --ruling %s %s approve)",
			rid, mode, stage, strings.Join(g.ids, ","), run, rid))
	}
	return lines
}

// Stale reports whether run was made more than days before now.
func Stale(run string, now time.Time, days int) bool {
	if !ValidRun(run) {
		return false
	}
	at, err := time.Parse(runStamp, run[:len(runStamp)])
	return err == nil && now.Sub(at) > time.Duration(days)*24*time.Hour
}

func (a Applied) answers(r Ruling) bool { return a.Ticket == r.Ticket && a.Guess == r.Guess }

// Unapplied reports whether a ruling of the run has not been applied yet, so that the run is kept.
func Unapplied(r RunRecord) bool {
	return slices.ContainsFunc(r.Rulings, func(ruling Ruling) bool {
		return !slices.ContainsFunc(r.Applied, func(a Applied) bool { return a.answers(ruling) })
	})
}

// NewRun draws the id of a run that has no folder yet.
func NewRun(root string, now time.Time) (string, error) {
	for range runDraws {
		var raw [2]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return "", err
		}
		run := RunID(now, uint16(raw[0])<<8|uint16(raw[1]))
		if _, err := os.Lstat(RunDir(root, run)); errors.Is(err, fs.ErrNotExist) {
			return run, nil
		}
	}
	return "", errors.New("could not draw a free run id")
}

// Prune removes the runs older than days with nothing left to apply, never one it cannot read.
func Prune(root string, now time.Time, days int) error {
	entries, err := os.ReadDir(BaseDir(root))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !Stale(e.Name(), now, days) {
			continue
		}
		if found, err := ReadRun(root, e.Name()); err == nil && !Unapplied(*found) {
			if err := os.RemoveAll(RunDir(root, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// WriteRun makes the folder of a new run: its queue, its brief and empty tables of rulings.
func WriteRun(root, run string, queue []QueueRow, brief string) error {
	dir := RunDir(root, run)
	if dir == "" {
		return fmt.Errorf("%s is not a run id", run)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range [][2]string{{QueueFile, RenderQueue(queue)}, {BriefFile, brief}, {RulingsFile, RenderRulings(nil)}, {AppliedFile, RenderApplied(nil)}} {
		if err := fsx.ReplaceFile(filepath.Join(dir, f[0]), []byte(f[1]), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ReadRun reads a run's folder. A table that is not there reads as empty; a run without a queue was not made by the command.
func ReadRun(root, run string) (*RunRecord, error) {
	dir := RunDir(root, run)
	if dir == "" {
		return nil, fmt.Errorf("%s is not a run id (YYYYMMDDTHHMMSSZ-xxxx)", run)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("no run %s: zn approve <scope> --queue makes one", run)
	}
	read := func(name, absent string) (string, error) {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			return absent, nil
		}
		return string(raw), err
	}
	text, err := read(QueueFile, "")
	if err != nil {
		return nil, err
	}
	if text == "" {
		return nil, fmt.Errorf("%s has no %s: a run is made by zn approve <scope> --queue, never by hand", run, QueueFile)
	}
	out := &RunRecord{}
	if out.Queue, err = ParseQueue(text); err != nil {
		return nil, err
	}
	if text, err = read(DigestFile, ""); err != nil {
		return nil, err
	}
	if text != "" {
		if out.Digest, err = ParseDigest(text); err != nil {
			return nil, err
		}
	}
	if text, err = read(RulingsFile, rulingsHead+"\n"); err != nil {
		return nil, err
	}
	if out.Rulings, err = ParseRulings(text); err != nil {
		return nil, err
	}
	if text, err = read(AppliedFile, appliedHead+"\n"); err != nil {
		return nil, err
	}
	if out.Applied, err = ParseApplied(text); err != nil {
		return nil, err
	}
	return out, nil
}

// AddRuling writes one row in the run's rulings, or returns why it may not. It is the only write `--ruling` makes.
func AddRuling(root, runID string, r Ruling) string {
	return AddRulingWithUnits(root, runID, r, nil)
}

// AddRulingWithUnits validates r against unitOf before appending to rulings.tsv.
func AddRulingWithUnits(root, runID string, r Ruling, unitOf map[string]string) string {
	return AddRulingWithDigest(root, runID, r, unitOf)
}

// AddRulingWithDigest validates r against unitOf and digest.tsv before appending to rulings.tsv.
func AddRulingWithDigest(root, runID string, r Ruling, unitOf map[string]string) string {
	found, err := ReadRun(root, runID)
	if err != nil {
		return err.Error()
	}
	if refused := RulingRefusalWithDigest(found.Queue, found.Rulings, r, unitOf, found.Digest); refused != "" {
		return refused
	}
	text := RenderRulings(append(found.Rulings, r))
	if err := fsx.ReplaceFile(filepath.Join(RunDir(root, runID), RulingsFile), []byte(text), 0o644); err != nil {
		return err.Error()
	}
	return ""
}

// AddApplied writes one row in the run's applied rulings.
func AddApplied(root, run string, row Applied) error {
	found, err := ReadRun(root, run)
	if err != nil {
		return err
	}
	text := RenderApplied(append(found.Applied, row))
	return fsx.ReplaceFile(filepath.Join(RunDir(root, run), AppliedFile), []byte(text), 0o644)
}

// runTime is when a run was made, as the owner reads it.
func runTime(run string) string {
	at, err := time.Parse(runStamp, run[:len(runStamp)])
	if err != nil {
		return strconv.Quote(run)
	}
	return at.Format("2006-01-02 15:04:05Z")
}
