package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"syscall"

	"znile/internal/trackerfmt"
)

// The themes facts are written by the engine's board refresh (themes.json); these types are the shape the daemon passes on,
// so a field the file holds beyond them is dropped and a file of another shape is reported, not served. The daemon reads
// no ticket file and decides nothing: it validates and serves.
type themeCounts struct {
	Done     int `json:"done"`
	Flight   int `json:"flight"`
	Approval int `json:"approval"`
	Owner    int `json:"owner"`
	Open     int `json:"open"`
}
type themeUnit struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Stage  string   `json:"stage"`
	Phase  string   `json:"phase"`
	Holder string   `json:"holder"`
	Since  *float64 `json:"since,omitempty"`
	// claimedAt: the day a stored claim with no live holder was written (phase "claimed"); ids: the unit and its members
	ClaimedAt string       `json:"claimedAt,omitempty"`
	Ids       list[string] `json:"ids"`
}
type themeRow struct {
	ID        string          `json:"id"`
	Project   string          `json:"project"`
	Title     string          `json:"title"`
	Purpose   string          `json:"purpose"`
	Deadline  string          `json:"deadline,omitempty"`
	POC       string          `json:"poc,omitempty"`
	Assignees list[string]    `json:"assignees,omitempty"`
	Counts    themeCounts     `json:"counts"`
	Workers   list[string]    `json:"workers"`
	Units     list[themeUnit] `json:"units"`
}
type themeFacts struct {
	Version        int            `json:"version"`
	At             float64        `json:"at"`
	Live           bool           `json:"live"`
	ApprovalsAt    *float64       `json:"approvalsAt,omitempty"`
	ApprovalsScope string         `json:"approvalsScope"`
	Commit         string         `json:"commit"`
	Themes         list[themeRow] `json:"themes"`
	Dropped        int            `json:"dropped"` // theme rows whose id is no tributary name, left out and counted by the reader
}

// themesView is the whole of /api/themes: the facts, or why there are none. It never holds a path.
type themesView struct {
	State string      `json:"state"` // ok, absent or unreadable
	Why   string      `json:"why,omitempty"`
	Facts *themeFacts `json:"facts"`
}

const themesAbsentWhy = "No theme facts have been written yet. They are written when the board is rebuilt (zn sync, or zn board); this page updates by itself."
const themesRefresh = "run zn board to write them again"

func themesUnreadable(why string) themesView { return themesView{State: "unreadable", Why: why} }

// readThemes reads the facts file: a regular file of its own (never a link), at most maxFacts, version 1, with a themes list.
func (h *Handler) readThemes() (themesView, string) {
	if h.ThemesPath == "" {
		return themesView{State: "absent", Why: themesAbsentWhy}, ""
	}
	if _, err := os.Lstat(h.ThemesPath); os.IsNotExist(err) {
		return themesView{State: "absent", Why: themesAbsentWhy}, ""
	}
	f, err := os.OpenFile(h.ThemesPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return themesUnreadable("the theme facts file cannot be opened (a link or no permission); " + themesRefresh), ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return themesUnreadable("the theme facts are not a regular file; " + themesRefresh), ""
	}
	if st.Size() > maxFacts {
		return themesUnreadable(fmt.Sprintf("the theme facts are over %d MiB; %s", maxFacts>>20, themesRefresh)), ""
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFacts+1))
	if err != nil || len(b) > maxFacts {
		return themesUnreadable("the theme facts cannot be read; " + themesRefresh), ""
	}
	var raw struct {
		Version int              `json:"version"`
		Themes  *json.RawMessage `json:"themes"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return themesUnreadable("the theme facts are not valid JSON; " + themesRefresh), ""
	}
	if raw.Version != 1 {
		return themesUnreadable(fmt.Sprintf("the theme facts are version %d and this daemon reads version 1; update zn and %s", raw.Version, themesRefresh)), ""
	}
	if raw.Themes == nil {
		return themesUnreadable("the theme facts have no themes list; " + themesRefresh), ""
	}
	var fs themeFacts
	if err := json.Unmarshal(b, &fs); err != nil {
		return themesUnreadable("the theme facts have an unexpected shape; " + themesRefresh), ""
	}
	fs.Dropped = 0
	kept := make(list[themeRow], 0, len(fs.Themes))
	for _, th := range fs.Themes {
		if nameShape.MatchString(th.ID) {
			if th.Deadline != "" && trackerfmt.ValidateISODate(th.Deadline) != nil {
				th.Deadline = ""
				fs.Dropped++
			}
			if th.POC != "" {
				if trackerfmt.ValidatePOC(th.POC) != nil {
					th.POC = ""
					fs.Dropped++
				} else {
					th.POC = strings.TrimSpace(th.POC)
				}
			}
			if len(th.Assignees) > 0 {
				keptA, dropA := trackerfmt.SanitizeAssignees(th.Assignees)
				th.Assignees = keptA
				fs.Dropped += dropA
			}
			kept = append(kept, th)
		} else {
			fs.Dropped++
		}
	}
	fs.Themes = kept
	return themesView{State: "ok", Facts: &fs}, tagOf(b)
}

// themes answers GET /api/themes. It reads and reports; nothing here accepts input.
func (h *Handler) themes(w http.ResponseWriter, r *http.Request) {
	if h.Index != nil {
		if gz, ok := h.Index.(GzipIndexProvider); ok {
			resp, state, found := gz.ThemesEncodedFast()
			if state != "" {
				w.Header().Set("X-Zn-Index-State", state)
			}
			if state == "absent" {
				serveFacts(w, r, themesView{State: "absent", Why: themesAbsentWhy}, "")
				return
			}
			if found {
				servePreEncodedGzip(w, r, "application/json", resp)
				return
			}
		} else if fast, ok := h.Index.(FastIndexProvider); ok {
			body, tag, state, found := fast.ThemesJSONFast()
			if state != "" {
				w.Header().Set("X-Zn-Index-State", state)
			}
			if state == "absent" {
				serveFacts(w, r, themesView{State: "absent", Why: themesAbsentWhy}, "")
				return
			}
			if found {
				servePreEncoded(w, r, body, tag)
				return
			}
		} else if body, tag, ok := h.Index.ThemesJSON(r.Context()); ok {
			servePreEncoded(w, r, body, tag)
			return
		}
	}
	view, tag := h.readThemes()
	serveFacts(w, r, view, tag)
}
