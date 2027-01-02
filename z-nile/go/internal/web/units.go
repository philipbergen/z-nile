package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"syscall"

	"znile/internal/trackerfmt"
)

// maxUnits is the largest units file the daemon reads (the real one is a few hundred KB).
const maxUnits = 4 << 20

// The units index is written by the engine's board refresh (units.json); these types are the shape the daemon passes on, so a
// field the file holds beyond them is dropped and a file of another shape is reported, not served. The daemon reads no ticket
// file and decides nothing: it validates and serves.
type unitPart struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
	Size    int    `json:"size"` // the part's full size in bytes: Text may be a clip of it
}
type unit struct {
	ID        string       `json:"id"`
	Kind      string       `json:"kind"`
	Title     string       `json:"title"`
	Project   string       `json:"project"`
	State     string       `json:"state"`
	Tributary string       `json:"tributary"`
	Themes    list[string] `json:"themes"`
	Raft      string       `json:"raft"`
	Members   list[string] `json:"members"`
	DependsOn list[string] `json:"depends_on"`
	// only an open unit carries a preview, only a withdrawn stub a day and a subject; each is left out of the answer when empty
	Problem      string         `json:"problem,omitempty"`
	Solution     string         `json:"solution,omitempty"`
	ProblemSize  int            `json:"problem_size,omitempty"`
	SolutionSize int            `json:"solution_size,omitempty"`
	Design       list[unitPart] `json:"design,omitempty"`
	Clipped      bool           `json:"clipped,omitempty"`
	When         string         `json:"when,omitempty"`
	Subject      string         `json:"subject,omitempty"`
	Fate         string         `json:"fate,omitempty"` // a stub: withdrawn, removed or renumbered (To)
	To           string         `json:"to,omitempty"`
	// f0588: the ticket's risk (a raft's: its riskiest member's) and when it entered its current state (UTC epoch seconds); each
	// is left out when the engine does not know it
	Risk           string       `json:"risk,omitempty"`
	Since          *float64     `json:"since,omitempty"`
	DesignStage    string       `json:"design_stage,omitempty"`
	Idea           string       `json:"idea,omitempty"`
	IdeaStage      string       `json:"idea_stage,omitempty"`
	HasQuestions   bool         `json:"has_questions,omitempty"`
	HasOpenHuman   bool         `json:"has_open_human,omitempty"`
	OpenHuman      list[string] `json:"open_human,omitempty"`
	Assignees      list[string] `json:"assignees,omitempty"`
	WorkedBy       list[string] `json:"worked_by,omitempty"`
	DecisionsCount int          `json:"decisions_count,omitempty"`
	DecisionsNone  bool         `json:"decisions_none,omitempty"`
}
type unitFacts struct {
	Version      int        `json:"version"`
	At           float64    `json:"at"`
	Commit       string     `json:"commit"`
	Sig          string     `json:"sig"`
	WithdrawnCut int        `json:"withdrawn_cut"`
	Dropped      int        `json:"dropped"` // units of an unknown kind, state or id shape, left out and counted here
	Units        list[unit] `json:"units"`
}

// unitsView is the whole of /api/units: the facts, or why there are none. It never holds a path.
type unitsView struct {
	State string     `json:"state"` // ok, absent or unreadable
	Why   string     `json:"why,omitempty"`
	Facts *unitFacts `json:"facts"`
}

const unitsAbsentWhy = "No units index has been written yet. It is written when the board is rebuilt (zn sync, or zn board); this page updates by itself."
const unitsRefresh = "run zn board to write it again"

var (
	unitIDShape      = regexp.MustCompile(`^(?:[cfd]|R)[0-9]{4}$`)
	unitStates       = map[string]bool{"backlog": true, "active": true, "done": true, "closed": true, "retired": true, "withdrawn": true}
	unitKinds        = map[string]bool{"ticket": true, "raft": true}
	unitFates        = map[string]bool{"withdrawn": true, "removed": true, "renumbered": true}
	unitRisks        = map[string]bool{"easy": true, "normal": true, "risky": true}
	unitDesignStages = map[string]bool{"draft": true, "reviewed": true, "ready": true}
	// a tributary name as the engine writes it (tributaries.nameOk): lowercase words joined by hyphens
	nameShape = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
)

// keepIDs and keepNames are the second line of defence for every field the page builds an address from: what is not an id or a
// name is dropped and counted.
func keepIDs(in list[string], n *int) list[string] {
	out := make(list[string], 0, len(in))
	for _, v := range in {
		if unitIDShape.MatchString(v) {
			out = append(out, v)
		} else {
			*n++
		}
	}
	return out
}
func keepNames(in list[string], n *int) list[string] {
	out := make(list[string], 0, len(in))
	for _, v := range in {
		if nameShape.MatchString(v) {
			out = append(out, v)
		} else {
			*n++
		}
	}
	return out
}
func keepID(v string, n *int) string {
	if v == "" || unitIDShape.MatchString(v) {
		return v
	}
	*n++
	return ""
}

func unitsUnreadable(why string) unitsView { return unitsView{State: "unreadable", Why: why} }

// readUnits reads the index: a regular file of its own (never a link), at most maxUnits, version 1, with a units list. The second
// result is the entity tag of the bytes read ("" when there is no index to tag).
func (h *Handler) readUnits() (unitsView, string) {
	if h.UnitsPath == "" {
		return unitsView{State: "absent", Why: unitsAbsentWhy}, ""
	}
	if _, err := os.Lstat(h.UnitsPath); os.IsNotExist(err) {
		return unitsView{State: "absent", Why: unitsAbsentWhy}, ""
	}
	f, err := os.OpenFile(h.UnitsPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return unitsUnreadable("the units index cannot be opened (a link or no permission); " + unitsRefresh), ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return unitsUnreadable("the units index is not a regular file; " + unitsRefresh), ""
	}
	if st.Size() > maxUnits {
		return unitsUnreadable(fmt.Sprintf("the units index is over %d MiB; %s", maxUnits>>20, unitsRefresh)), ""
	}
	b, err := io.ReadAll(io.LimitReader(f, maxUnits+1))
	if err != nil || len(b) > maxUnits {
		return unitsUnreadable("the units index cannot be read; " + unitsRefresh), ""
	}
	var raw struct {
		Version int              `json:"version"`
		Units   *json.RawMessage `json:"units"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return unitsUnreadable("the units index is not valid JSON; " + unitsRefresh), ""
	}
	if raw.Version != 1 {
		return unitsUnreadable(fmt.Sprintf("the units index is version %d and this daemon reads version 1; update zn and %s", raw.Version, unitsRefresh)), ""
	}
	if raw.Units == nil {
		return unitsUnreadable("the units index has no units list; " + unitsRefresh), ""
	}
	var fs unitFacts
	if err := json.Unmarshal(b, &fs); err != nil {
		return unitsUnreadable("the units index has an unexpected shape; " + unitsRefresh), ""
	}
	fs.Dropped = 0 // the count is the reader's own: a number in the file hides nothing
	kept := make(list[unit], 0, len(fs.Units))
	for _, u := range fs.Units {
		if !(unitKinds[u.Kind] && unitStates[u.State] && unitIDShape.MatchString(u.ID)) {
			fs.Dropped++
			continue
		}
		u.Members, u.DependsOn = keepIDs(u.Members, &fs.Dropped), keepIDs(u.DependsOn, &fs.Dropped)
		u.Raft, u.To = keepID(u.Raft, &fs.Dropped), keepID(u.To, &fs.Dropped)
		u.Themes = keepNames(u.Themes, &fs.Dropped)
		if u.Tributary != "" && !nameShape.MatchString(u.Tributary) {
			u.Tributary = ""
			fs.Dropped++
		}
		if u.Fate != "" && !unitFates[u.Fate] {
			u.Fate = ""
			fs.Dropped++
		}
		if u.Risk != "" && !unitRisks[u.Risk] {
			u.Risk = ""
			fs.Dropped++
		}
		if u.DesignStage != "" && !unitDesignStages[u.DesignStage] {
			u.DesignStage = ""
			fs.Dropped++
		}
		if len(u.OpenHuman) > 10 {
			u.OpenHuman = u.OpenHuman[:10]
		}
		if u.Since != nil && *u.Since < 0 {
			u.Since = nil
			fs.Dropped++
		}
		if len(u.Assignees) > 0 {
			keptA, dropA := trackerfmt.SanitizeAssignees(u.Assignees)
			u.Assignees = keptA
			fs.Dropped += dropA
		}
		if len(u.WorkedBy) > 0 {
			keptW, dropW := trackerfmt.SanitizeAssignees(u.WorkedBy)
			u.WorkedBy = keptW
			fs.Dropped += dropW
		}
		if u.DecisionsCount < 0 {
			u.DecisionsCount = 0
			fs.Dropped++
		}
		kept = append(kept, u)
	}
	fs.Units = kept
	return unitsView{State: "ok", Facts: &fs}, tagOf(b)
}

// units answers GET /api/units. It reads and reports; nothing here accepts input. A page that holds the tag of the bytes it has is
// told "not modified" and nothing is sent again.
func (h *Handler) units(w http.ResponseWriter, r *http.Request) {
	if h.Index != nil {
		if gz, ok := h.Index.(GzipIndexProvider); ok {
			resp, state, found := gz.UnitsEncodedFast()
			if state != "" {
				w.Header().Set("X-Zn-Index-State", state)
			}
			if state == "absent" {
				serveFacts(w, r, unitsView{State: "absent", Why: unitsAbsentWhy}, "")
				return
			}
			if found {
				servePreEncodedGzip(w, r, "application/json", resp)
				return
			}
		} else if fast, ok := h.Index.(FastIndexProvider); ok {
			body, tag, state, found := fast.UnitsJSONFast()
			if state != "" {
				w.Header().Set("X-Zn-Index-State", state)
			}
			if state == "absent" {
				serveFacts(w, r, unitsView{State: "absent", Why: unitsAbsentWhy}, "")
				return
			}
			if found {
				servePreEncoded(w, r, body, tag)
				return
			}
		} else if body, tag, ok := h.Index.UnitsJSON(r.Context()); ok {
			servePreEncoded(w, r, body, tag)
			return
		}
	}
	view, tag := h.readUnits()
	serveFacts(w, r, view, tag)
}
