package trackerfmt

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ReworkFile is the canonical filename for owner rework records.
const ReworkFile = "rework.md"

// ReworkStages lists the valid stages for a rework.md entry.
var ReworkStages = []string{"idea", "design", "code"}

// ReworkEntry represents one numbered entry parsed from rework.md.
type ReworkEntry struct {
	N        int
	Stage    string
	When     string
	Run      string
	Guess    string
	Rejected string
	Owner    string
	Lesson   string
	Ask      string
	Into     string
}

// NewReworkEntry carries the fields for appending a new entry to rework.md.
type NewReworkEntry struct {
	Stage    string
	When     string
	Run      string
	Guess    string
	Rejected string
	Owner    string
	Lesson   string
	Ask      string
	Into     string
}

// ReworkState summarizes which rework.md entries remain open against an issue's current state.
type ReworkState struct {
	Open        bool
	OpenEntries []ReworkEntry
	OpenEntry   *ReworkEntry
	NeedsIdea   bool
	MaxIdeaN    int
	HasMaxIdeaN bool
	Since       int
	HasSince    bool
	Latest      *ReworkEntry
}

var (
	reworkHeaderLine = "# rework"
	reworkHex64Re    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reworkPatch40Re  = regexp.MustCompile(`^patch [0-9a-f]{40}$`)
	reworkPatchValRe = regexp.MustCompile(`^patch ([0-9a-f]+)$`)
	reworkRunIDRe    = regexp.MustCompile(`^\d{8}T\d{6}Z-[0-9a-fA-F]{4}$`)
	reworkGuessIDRe  = regexp.MustCompile(`^G[1-9]\d*$`)
	reworkIntoIDRe   = regexp.MustCompile(`^[a-z][a-z0-9-]*/[a-z0-9][a-z0-9-]*$`)
	reworkISORe      = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})Z$`)
	reworkHeadingRe  = regexp.MustCompile(`^## W(\d+) \(([^,]+), ([^,)]+)(.*)\)$`)
	reworkWalkRe     = regexp.MustCompile(`^, walkthrough ([^,)]+)$`)
	reworkFieldRe    = regexp.MustCompile(`^- ([a-z]+): (.*)$`)
	reworkKnownKeys  = map[string]bool{
		"guess":    true,
		"rejected": true,
		"owner":    true,
		"lesson":   true,
		"ask":      true,
		"into":     true,
	}
	reworkMonthDays = []int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
)

func isLeapYear(y int) bool {
	return (y%4 == 0 && y%100 != 0) || (y%400 == 0)
}

func daysInMonth(y, mo int) int {
	if mo == 2 && isLeapYear(y) {
		return 29
	}
	if mo >= 1 && mo <= 12 {
		return reworkMonthDays[mo-1]
	}
	return 31
}

// ParseReworkISO parses a YYYY-MM-DDTHH:MM:SSZ timestamp into its calendar parts.
func ParseReworkISO(iso string) (y, mo, d, h, mi, sec int, ok bool) {
	m := reworkISORe.FindStringSubmatch(iso)
	if m == nil {
		return 0, 0, 0, 0, 0, 0, false
	}
	y, _ = strconv.Atoi(m[1])
	mo, _ = strconv.Atoi(m[2])
	d, _ = strconv.Atoi(m[3])
	h, _ = strconv.Atoi(m[4])
	mi, _ = strconv.Atoi(m[5])
	sec, _ = strconv.Atoi(m[6])
	if mo < 1 || mo > 12 || d < 1 || d > daysInMonth(y, mo) || h > 23 || mi > 59 || sec > 59 {
		return 0, 0, 0, 0, 0, 0, false
	}
	return y, mo, d, h, mi, sec, true
}

func checkReworkField(name, value string) string {
	if strings.TrimSpace(value) == "" {
		return name + " is empty"
	}
	if strings.ContainsAny(value, "\r\n") {
		return name + " has a line break"
	}
	return ""
}

func validateReworkFields(
	stage, when, run string,
	hasGuess bool, guess string,
	hasRejected bool, rejected string,
	hasOwner bool, owner string,
	hasLesson bool, lesson string,
	hasAsk bool, ask string,
	hasInto bool, into string,
) string {
	if !slices.Contains(ReworkStages, stage) {
		return fmt.Sprintf("unknown stage %q (expected idea, design or code)", stage)
	}
	if _, _, _, _, _, _, ok := ParseReworkISO(when); !ok {
		return fmt.Sprintf("invalid UTC timestamp %q", when)
	}
	if run != "" && !reworkRunIDRe.MatchString(run) {
		return fmt.Sprintf("invalid walkthrough run id %q", run)
	}
	if !hasGuess {
		return "missing - guess:"
	}
	if err := checkReworkField("guess", guess); err != "" {
		return err
	}
	if guess != "none" && !reworkGuessIDRe.MatchString(guess) {
		return fmt.Sprintf("invalid guess %q (expected G<n> or none)", guess)
	}
	if !hasRejected {
		return "missing - rejected:"
	}
	if err := checkReworkField("rejected", rejected); err != "" {
		return err
	}
	if stage == "code" {
		if !reworkPatch40Re.MatchString(rejected) {
			return fmt.Sprintf("code rework rejected must be \"patch <40-hex>\", got %q", rejected)
		}
	} else {
		if !reworkHex64Re.MatchString(rejected) {
			return fmt.Sprintf("%s rework rejected must be a 64-hex contract hash, got %q", stage, rejected)
		}
	}
	if !hasOwner {
		return "missing - owner:"
	}
	if err := checkReworkField("owner", owner); err != "" {
		return err
	}
	if hasLesson {
		if err := checkReworkField("lesson", lesson); err != "" {
			return err
		}
	}
	if hasAsk {
		if err := checkReworkField("ask", ask); err != "" {
			return err
		}
	}
	if hasLesson != hasAsk {
		return "lesson and ask must be given together"
	}
	if hasAsk && !strings.Contains(ask, "?") {
		return `ask must be a question containing "?"`
	}
	if hasInto {
		if err := checkReworkField("into", into); err != "" {
			return err
		}
		if !reworkIntoIDRe.MatchString(into) {
			return fmt.Sprintf("invalid into %q (expected <skill>/<slug>)", into)
		}
	}
	return ""
}

// ParseRework validates and parses a rework.md file strictly according to sendback.luau.
func ParseRework(text string) ([]ReworkEntry, error) {
	norm := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(norm, "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 || lines[0] != reworkHeaderLine {
		return nil, fmt.Errorf("the first line must be %q", reworkHeaderLine)
	}
	type draft struct {
		n      int
		stage  string
		when   string
		run    string
		fields map[string]string
	}
	out := make([]ReworkEntry, 0)
	var cur *draft

	finishCur := func() error {
		if cur == nil {
			return nil
		}
		f := cur.fields
		guess, hasGuess := f["guess"]
		rejected, hasRejected := f["rejected"]
		owner, hasOwner := f["owner"]
		lesson, hasLesson := f["lesson"]
		ask, hasAsk := f["ask"]
		into, hasInto := f["into"]
		if msg := validateReworkFields(
			cur.stage, cur.when, cur.run,
			hasGuess, guess,
			hasRejected, rejected,
			hasOwner, owner,
			hasLesson, lesson,
			hasAsk, ask,
			hasInto, into,
		); msg != "" {
			return fmt.Errorf("W%d: %s", cur.n, msg)
		}
		out = append(out, ReworkEntry{
			N:        cur.n,
			Stage:    cur.stage,
			When:     cur.when,
			Run:      cur.run,
			Guess:    guess,
			Rejected: rejected,
			Owner:    owner,
			Lesson:   lesson,
			Ask:      ask,
			Into:     into,
		})
		cur = nil
		return nil
	}

	for i := 1; i < len(lines); i++ {
		line := lines[i]
		lineNo := i + 1
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			if err := finishCur(); err != nil {
				return nil, err
			}
			m := reworkHeadingRe.FindStringSubmatch(line)
			if m == nil {
				return nil, fmt.Errorf("line %d: malformed rework heading %q", lineNo, line)
			}
			nStr, stage, when, rest := m[1], m[2], m[3], m[4]
			expected := len(out) + 1
			if nStr != strconv.Itoa(expected) {
				return nil, fmt.Errorf("line %d: expected W%d, got W%s", lineNo, expected, nStr)
			}
			run := ""
			if rest != "" {
				rm := reworkWalkRe.FindStringSubmatch(rest)
				if rm == nil {
					return nil, fmt.Errorf("line %d: malformed walkthrough suffix %q", lineNo, rest)
				}
				run = rm[1]
			}
			cur = &draft{
				n:      expected,
				stage:  stage,
				when:   when,
				run:    run,
				fields: make(map[string]string),
			}
		} else if strings.HasPrefix(line, "- ") {
			if cur == nil {
				return nil, fmt.Errorf("line %d: field before any rework heading", lineNo)
			}
			m := reworkFieldRe.FindStringSubmatch(line)
			if m == nil {
				return nil, fmt.Errorf("line %d: malformed field %q", lineNo, line)
			}
			key, value := m[1], m[2]
			if !reworkKnownKeys[key] {
				return nil, fmt.Errorf("line %d: unknown key %q", lineNo, key)
			}
			if _, exists := cur.fields[key]; exists {
				return nil, fmt.Errorf("W%d: repeated key %q", cur.n, key)
			}
			if msg := checkReworkField(key, value); msg != "" {
				return nil, fmt.Errorf("W%d: %s", cur.n, msg)
			}
			cur.fields[key] = value
		} else {
			return nil, fmt.Errorf("line %d: unexpected line %q", lineNo, line)
		}
	}
	if err := finishCur(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("rework.md has no entries")
	}
	return out, nil
}

// RenderRework renders a slice of ReworkEntry values into canonical rework.md markdown.
func RenderRework(entries []ReworkEntry) string {
	var b strings.Builder
	b.WriteString(reworkHeaderLine)
	b.WriteByte('\n')
	for _, e := range entries {
		b.WriteByte('\n')
		runPart := ""
		if e.Run != "" {
			runPart = ", walkthrough " + e.Run
		}
		fmt.Fprintf(&b, "## W%d (%s, %s%s)\n", e.N, e.Stage, e.When, runPart)
		fmt.Fprintf(&b, "- guess: %s\n", e.Guess)
		fmt.Fprintf(&b, "- rejected: %s\n", e.Rejected)
		fmt.Fprintf(&b, "- owner: %s\n", e.Owner)
		if e.Lesson != "" {
			fmt.Fprintf(&b, "- lesson: %s\n", e.Lesson)
		}
		if e.Ask != "" {
			fmt.Fprintf(&b, "- ask: %s\n", e.Ask)
		}
		if e.Into != "" {
			fmt.Fprintf(&b, "- into: %s\n", e.Into)
		}
	}
	return b.String()
}

// AppendRework validates and appends one new entry to existing rework.md text.
func AppendRework(existing string, item NewReworkEntry) (string, int, error) {
	entries := make([]ReworkEntry, 0)
	if existing != "" {
		parsed, err := ParseRework(existing)
		if err != nil {
			return "", 0, fmt.Errorf("%s does not parse: %s", ReworkFile, err.Error())
		}
		entries = parsed
	}
	if msg := validateReworkFields(
		item.Stage, item.When, item.Run,
		item.Guess != "", item.Guess,
		item.Rejected != "", item.Rejected,
		item.Owner != "", item.Owner,
		item.Lesson != "", item.Lesson,
		item.Ask != "", item.Ask,
		item.Into != "", item.Into,
	); msg != "" {
		return "", 0, fmt.Errorf("%s", msg)
	}
	n := len(entries) + 1
	entries = append(entries, ReworkEntry{
		N:        n,
		Stage:    item.Stage,
		When:     item.When,
		Run:      item.Run,
		Guess:    item.Guess,
		Rejected: item.Rejected,
		Owner:    item.Owner,
		Lesson:   item.Lesson,
		Ask:      item.Ask,
		Into:     item.Into,
	})
	return RenderRework(entries), n, nil
}

// MaxIdeaN returns the highest W number among idea-stage rework entries.
func MaxIdeaN(entries []ReworkEntry) (int, bool) {
	best := 0
	found := false
	for _, e := range entries {
		if e.Stage == "idea" && (!found || e.N > best) {
			best = e.N
			found = true
		}
	}
	return best, found
}

// MaxDesignN returns the highest W number among design-stage rework entries.
func MaxDesignN(entries []ReworkEntry) (int, bool) {
	best := 0
	found := false
	for _, e := range entries {
		if e.Stage == "design" && (!found || e.N > best) {
			best = e.N
			found = true
		}
	}
	return best, found
}

// NextISO steps a YYYY-MM-DDTHH:MM:SSZ UTC timestamp forward by one second.
func NextISO(iso string) string {
	y, mo, d, h, mi, sec, ok := ParseReworkISO(iso)
	if !ok {
		return iso
	}
	sec++
	if sec >= 60 {
		sec = 0
		mi++
		if mi >= 60 {
			mi = 0
			h++
			if h >= 24 {
				h = 0
				d++
				if d > daysInMonth(y, mo) {
					d = 1
					mo++
					if mo > 12 {
						mo = 1
						y++
					}
				}
			}
		}
	}
	return fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02dZ", y, mo, d, h, mi, sec)
}

// AfterISO returns a UTC timestamp strictly greater than floor when floor is non-empty.
func AfterISO(now, floor string) string {
	if floor == "" || now > floor {
		return now
	}
	return NextISO(floor)
}

// EntryOpen reports whether one rework entry remains open against the item's design, 3-section contract hash, 5-section design-rework hash, and layer state.
func EntryOpen(entry ReworkEntry, designReady bool, contractHash string, hasContractHash bool, designHash string, hasDesignHash bool, layerState, finishPatchID string) bool {
	if entry.Stage == "idea" {
		return (!designReady) || (!hasContractHash) || (contractHash == entry.Rejected)
	}
	if entry.Stage == "design" {
		return (!designReady) || (!hasDesignHash) || (designHash == entry.Rejected)
	}
	if entry.Stage == "code" {
		if layerState == "backlog" {
			return false
		}
		if layerState == "unfinished" {
			return true
		}
		m := reworkPatchValRe.FindStringSubmatch(entry.Rejected)
		if m == nil || finishPatchID == "" {
			return true
		}
		return finishPatchID == m[1]
	}
	return false
}

// LastApprovalWhen returns the UTC timestamp of the newest approval.md row, or "" when absent or unparseable.
func LastApprovalWhen(approvalText string) string {
	if approvalText == "" {
		return ""
	}
	rows, err := ParseApproval(approvalText)
	if err != nil || len(rows) == 0 {
		return ""
	}
	return rows[len(rows)-1].When
}

// EvalReworkState evaluates all rework.md entries against current design, 3-section contract hash, 5-section design-rework hash, layer state, and latest approval.
func EvalReworkState(entries []ReworkEntry, designReady bool, contractHash string, hasContractHash bool, designHash string, hasDesignHash bool, layerState, finishPatchID, lastApprovalWhen string) ReworkState {
	openEntries := make([]ReworkEntry, 0)
	needsIdea := false
	maxIdea, hasMaxIdea := MaxIdeaN(entries)
	var latest *ReworkEntry
	for i := range entries {
		e := entries[i]
		if e.Stage == "code" && layerState == "backlog" {
			continue
		}
		newer := lastApprovalWhen == "" || e.When > lastApprovalWhen
		if newer {
			cp := e
			latest = &cp
		}
		isOpen := false
		if e.Stage == "code" {
			if layerState == "finished" {
				isOpen = EntryOpen(e, designReady, contractHash, hasContractHash, designHash, hasDesignHash, layerState, finishPatchID)
			} else if layerState == "unfinished" && newer {
				isOpen = true
			}
		} else {
			if newer {
				isOpen = EntryOpen(e, designReady, contractHash, hasContractHash, designHash, hasDesignHash, layerState, finishPatchID)
			} else if e.Stage == "idea" && hasContractHash && contractHash == e.Rejected {
				isOpen = true
			} else if e.Stage == "design" && hasDesignHash && designHash == e.Rejected {
				isOpen = true
			}
		}
		if isOpen {
			openEntries = append(openEntries, e)
			if e.Stage == "idea" {
				needsIdea = true
			}
		}
	}
	isOpen := len(openEntries) > 0
	var openEntry *ReworkEntry
	if isOpen {
		cp := openEntries[len(openEntries)-1]
		openEntry = &cp
	}
	since := 0
	hasSince := false
	if !isOpen && latest != nil {
		since = latest.N
		hasSince = true
	}
	return ReworkState{
		Open:        isOpen,
		OpenEntries: openEntries,
		OpenEntry:   openEntry,
		NeedsIdea:   needsIdea,
		MaxIdeaN:    maxIdea,
		HasMaxIdeaN: hasMaxIdea,
		Since:       since,
		HasSince:    hasSince,
		Latest:      latest,
	}
}

// FormatReworkSummary formats one rework entry for user-facing refusal or status output.
func FormatReworkSummary(entry ReworkEntry) string {
	runPart := ""
	if entry.Run != "" {
		runPart = ", walkthrough " + entry.Run
	}
	return fmt.Sprintf("W%d (%s, %s%s, guess %s): %s", entry.N, entry.Stage, entry.When, runPart, entry.Guess, entry.Owner)
}

// FormatReworkOpenList formats all open rework entries separated by "; ".
func FormatReworkOpenList(entries []ReworkEntry) string {
	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		parts = append(parts, FormatReworkSummary(e))
	}
	return strings.Join(parts, "; ")
}
