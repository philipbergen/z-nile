package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"syscall"

	"znile/internal/fsx"
	"znile/internal/live"
	"znile/internal/stats"
)

const (
	maxStatsViewsBytes = 256 << 10
	maxStatsPostBytes  = 64 << 10
	statsAbsentWhy     = "No stats facts have been written yet. Run ./zn stats --refresh in a terminal; this pane updates by itself."
)

type statsResponse struct {
	State string            `json:"state"`
	Why   string            `json:"why,omitempty"`
	Facts *stats.StatsFacts `json:"facts"`
	Views []stats.SavedView `json:"views"`
}

func (h *Handler) readStatsViews() ([]stats.SavedView, []byte, error) {
	if h.StatsViewsPath == "" {
		return []stats.SavedView{}, nil, nil
	}
	if _, err := os.Lstat(h.StatsViewsPath); os.IsNotExist(err) {
		return []stats.SavedView{}, nil, nil
	} else if err != nil {
		return nil, nil, fmt.Errorf("the saved views file cannot be inspected")
	}
	f, err := os.OpenFile(h.StatsViewsPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("the saved views file cannot be opened (a link or no permission)")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("the saved views file is not a regular file")
	}
	if st.Size() > maxStatsViewsBytes {
		return nil, nil, fmt.Errorf("the saved views file is over %d KiB", maxStatsViewsBytes>>10)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxStatsViewsBytes+1))
	if err != nil || len(b) > maxStatsViewsBytes {
		return nil, nil, fmt.Errorf("the saved views file cannot be read")
	}
	views, err := stats.ParseViews(b)
	if err != nil {
		return nil, nil, err
	}
	return views, b, nil
}

func (h *Handler) readStats() (statsResponse, string) {
	views, viewsRaw, viewsErr := h.readStatsViews()
	if viewsErr != nil {
		views = []stats.SavedView{}
	}
	if h.StatsPath == "" {
		return statsResponse{State: "absent", Why: statsAbsentWhy, Views: views}, ""
	}
	if _, err := os.Lstat(h.StatsPath); os.IsNotExist(err) {
		return statsResponse{State: "absent", Why: statsAbsentWhy, Views: views}, ""
	} else if err != nil {
		return statsResponse{State: "unreadable", Why: "the stats facts cannot be inspected; run ./zn stats --refresh again", Views: views}, ""
	}
	f, err := os.OpenFile(h.StatsPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return statsResponse{State: "unreadable", Why: "the stats facts cannot be opened (a link or no permission); run ./zn stats --refresh again", Views: views}, ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return statsResponse{State: "unreadable", Why: "the stats facts are not a regular file; run ./zn stats --refresh again", Views: views}, ""
	}
	if st.Size() > maxFacts {
		return statsResponse{State: "unreadable", Why: fmt.Sprintf("the stats facts are over %d MiB; run ./zn stats --refresh again", maxFacts>>20), Views: views}, ""
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFacts+1))
	if err != nil || len(b) > maxFacts {
		return statsResponse{State: "unreadable", Why: "the stats facts cannot be read; run ./zn stats --refresh again", Views: views}, ""
	}
	var facts stats.StatsFacts
	if err := json.Unmarshal(b, &facts); err != nil {
		return statsResponse{State: "unreadable", Why: "the stats facts are not valid JSON; run ./zn stats --refresh again", Views: views}, ""
	}
	if facts.Version != stats.FactsVersion {
		return statsResponse{State: "unreadable", Why: fmt.Sprintf("the stats facts are version %d and this daemon reads version %d; run ./zn stats --refresh again", facts.Version, stats.FactsVersion), Views: views}, ""
	}
	if facts.Steps == nil {
		facts.Steps = []stats.StepRow{}
	}
	if facts.Tickets == nil {
		facts.Tickets = []stats.TicketLifecycle{}
	}
	sum := sha256.New()
	sum.Write(b)
	sum.Write([]byte{0})
	sum.Write(viewsRaw)
	etag := `"` + hex.EncodeToString(sum.Sum(nil))[:24] + `"`
	return statsResponse{State: "ok", Facts: &facts, Views: views}, etag
}

func (h *Handler) statsGet(w http.ResponseWriter, r *http.Request) {
	resp, etag := h.readStats()
	if etag != "" {
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

type statsViewsRequest struct {
	Action string           `json:"action"`
	Name   string           `json:"name,omitempty"`
	View   *stats.SavedView `json:"view,omitempty"`
}

func (h *Handler) handleStatsViews(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") == "" {
		h.refuse(w, http.StatusForbidden, "POST /api/stats/views requires a same-origin Origin header")
		return
	}
	if r.Header.Get("Sec-Fetch-Site") != "same-origin" {
		h.refuse(w, http.StatusForbidden, "POST /api/stats/views requires Sec-Fetch-Site: same-origin")
		return
	}
	if h.StatsViewsPath == "" {
		h.refuse(w, http.StatusServiceUnavailable, "saved views storage is not configured")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxStatsPostBytes+1))
	if err != nil {
		h.refuse(w, http.StatusBadRequest, "could not read request body")
		return
	}
	if len(body) > maxStatsPostBytes {
		h.refuse(w, http.StatusRequestEntityTooLarge, "request body exceeds 64 KiB")
		return
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	var req statsViewsRequest
	if err := dec.Decode(&req); err != nil {
		h.refuse(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		h.refuse(w, http.StatusBadRequest, "invalid JSON payload: trailing data")
		return
	}
	if info, lerr := os.Lstat(h.StatsViewsPath); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		h.refuse(w, http.StatusBadRequest, "refusing symlinked saved views file")
		return
	}
	cur, _, rerr := h.readStatsViews()
	if rerr != nil {
		cur = []stats.SavedView{}
	}
	var next []stats.SavedView
	switch req.Action {
	case "save":
		if req.View == nil {
			h.refuse(w, http.StatusBadRequest, "save action requires view")
			return
		}
		var uerr error
		next, uerr = stats.UpsertView(cur, *req.View)
		if uerr != nil {
			h.refuse(w, http.StatusBadRequest, uerr.Error())
			return
		}
	case "delete":
		name := req.Name
		if name == "" && req.View != nil {
			name = req.View.Name
		}
		var derr error
		next, derr = stats.DeleteView(cur, name)
		if derr != nil {
			h.refuse(w, http.StatusBadRequest, derr.Error())
			return
		}
	default:
		h.refuse(w, http.StatusBadRequest, fmt.Sprintf("unknown action %q (use save or delete)", req.Action))
		return
	}
	encoded, err := stats.RenderViews(next)
	if err != nil {
		h.refuse(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.MkdirAll(filepath.Dir(h.StatsViewsPath), 0o755); err != nil {
		h.refuse(w, http.StatusInternalServerError, "could not create saved views directory")
		return
	}
	if err := fsx.ReplaceFile(h.StatsViewsPath, encoded, 0o644); err != nil {
		h.refuse(w, http.StatusInternalServerError, "could not persist saved views")
		return
	}
	if h.Core != nil {
		h.Core.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "stats-views"})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "views": next})
}
