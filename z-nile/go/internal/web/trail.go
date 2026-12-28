package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	maxTrailBytes = 64 << 10
	maxTrailLines = 200
)

// TrailView is the JSON envelope returned by GET /api/trail/<id> without exposing filesystem paths.
type TrailView struct {
	State   string   `json:"state"` // ok, absent or unreadable
	ID      string   `json:"id"`
	Running bool     `json:"running"`
	Lines   []string `json:"lines"`
	At      int64    `json:"at"`
	Why     string   `json:"why,omitempty"`
}

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

func tailLines(raw []byte) []string {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return []string{}
	}
	parts := strings.Split(text, "\n")
	if len(parts) > maxTrailLines {
		parts = parts[len(parts)-maxTrailLines:]
	}
	return parts
}

func (h *Handler) isTrailRunning(id string) bool {
	if h.Core != nil {
		snap := h.Core.Snapshot()
		for _, cl := range snap.Claims {
			if cl.Unit == id {
				return true
			}
		}
	}
	if h.DispatchDir == "" {
		return false
	}
	statePath := filepath.Join(h.DispatchDir, id, "state.json")
	f, err := os.OpenFile(statePath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxQueueBytes {
		return false
	}
	b, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil {
		return false
	}
	var s struct {
		Outcome string `json:"outcome"`
	}
	if json.Unmarshal(b, &s) != nil {
		return false
	}
	return s.Outcome == "running"
}

// trail answers GET /api/trail/<id> with bounded tailing, O_NOFOLLOW|O_NONBLOCK, ETag/304, and zero path leaks.
func (h *Handler) trail(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/trail/")
	if !reItemID.MatchString(id) {
		writeJSONError(w, http.StatusBadRequest, "id must be an issue or raft id (f/d/c/R + 4 digits)")
		return
	}
	if h.DispatchDir == "" {
		serveFacts(w, r, TrailView{State: "absent", ID: id, Lines: []string{}}, "")
		return
	}
	logPath := filepath.Join(h.DispatchDir, id, "trail.log")
	if _, err := os.Lstat(logPath); os.IsNotExist(err) {
		serveFacts(w, r, TrailView{State: "absent", ID: id, Running: h.isTrailRunning(id), Lines: []string{}}, "")
		return
	}
	f, err := os.OpenFile(logPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		serveFacts(w, r, TrailView{State: "unreadable", ID: id, Lines: []string{}, Why: "trail log cannot be opened (a link or no permission)"}, "")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		serveFacts(w, r, TrailView{State: "unreadable", ID: id, Lines: []string{}, Why: "trail log is not a regular file"}, "")
		return
	}
	size := st.Size()
	if size > maxTrailBytes {
		if _, err := f.Seek(size-maxTrailBytes, io.SeekStart); err != nil {
			serveFacts(w, r, TrailView{State: "unreadable", ID: id, Lines: []string{}, Why: "trail log could not be read"}, "")
			return
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, maxTrailBytes))
	if err != nil {
		serveFacts(w, r, TrailView{State: "unreadable", ID: id, Lines: []string{}, Why: "trail log could not be read"}, "")
		return
	}
	// If we sought into the middle of a file, drop the leading partial line.
	if size > maxTrailBytes {
		if nl := bytes.IndexByte(b, '\n'); nl >= 0 {
			b = b[nl+1:]
		}
	}
	view := TrailView{
		State:   "ok",
		ID:      id,
		Running: h.isTrailRunning(id),
		Lines:   tailLines(b),
		At:      st.ModTime().Unix(),
	}
	raw, _ := json.Marshal(view)
	serveFacts(w, r, view, tagOf(raw))
}
