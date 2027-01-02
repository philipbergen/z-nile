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
	"strings"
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

type statsFileMemo struct {
	statsPath   string
	statsMtime  int64
	statsSize   int64
	statsValid  bool
	statsCommit string
	statsRaw    json.RawMessage
	statsDigest string

	viewsPath  string
	viewsMtime int64
	viewsSize  int64
	viewsOK    bool
	viewsList  []stats.SavedView
	viewsRaw   []byte
}

type statsResponse struct {
	State string            `json:"state"`
	Why   string            `json:"why,omitempty"`
	Facts *stats.StatsFacts `json:"facts"`
	Views []stats.SavedView `json:"views"`
}

type statsRawResponse struct {
	State string            `json:"state"`
	Why   string            `json:"why,omitempty"`
	Facts json.RawMessage   `json:"facts"`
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

func (h *Handler) readStatsViewsMemo() ([]stats.SavedView, []byte) {
	if h.StatsViewsPath == "" {
		return []stats.SavedView{}, nil
	}
	st, err := os.Lstat(h.StatsViewsPath)
	if err != nil || !st.Mode().IsRegular() {
		return []stats.SavedView{}, nil
	}
	mtime := st.ModTime().UnixNano()
	size := st.Size()
	h.statsMu.Lock()
	if h.statsMemo.viewsOK && h.statsMemo.viewsPath == h.StatsViewsPath && h.statsMemo.viewsMtime == mtime && h.statsMemo.viewsSize == size {
		views := h.statsMemo.viewsList
		raw := h.statsMemo.viewsRaw
		h.statsMu.Unlock()
		return views, raw
	}
	h.statsMu.Unlock()

	views, raw, rerr := h.readStatsViews()
	if rerr != nil {
		return []stats.SavedView{}, nil
	}
	h.statsMu.Lock()
	h.statsMemo.viewsPath = h.StatsViewsPath
	h.statsMemo.viewsMtime = mtime
	h.statsMemo.viewsSize = size
	h.statsMemo.viewsOK = true
	h.statsMemo.viewsList = views
	h.statsMemo.viewsRaw = raw
	h.statsMu.Unlock()
	return views, raw
}

func (h *Handler) readStatsFileMemo() (raw json.RawMessage, commit, digest string, valid bool) {
	if h.StatsPath == "" {
		return nil, "", "", false
	}
	st, err := os.Lstat(h.StatsPath)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxFacts {
		return nil, "", "", false
	}
	mtime := st.ModTime().UnixNano()
	size := st.Size()
	h.statsMu.Lock()
	if h.statsMemo.statsPath == h.StatsPath && h.statsMemo.statsMtime == mtime && h.statsMemo.statsSize == size {
		raw = h.statsMemo.statsRaw
		commit = h.statsMemo.statsCommit
		digest = h.statsMemo.statsDigest
		valid = h.statsMemo.statsValid
		h.statsMu.Unlock()
		return raw, commit, digest, valid
	}
	h.statsMu.Unlock()

	f, err := os.OpenFile(h.StatsPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, "", "", false
	}
	defer f.Close()
	fst, err := f.Stat()
	if err != nil || !fst.Mode().IsRegular() || fst.Size() > maxFacts {
		return nil, "", "", false
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFacts+1))
	if err != nil || len(b) > maxFacts {
		return nil, "", "", false
	}
	var hdr struct {
		Version int    `json:"version"`
		Commit  string `json:"commit"`
	}
	ok := json.Unmarshal(b, &hdr) == nil && hdr.Version == stats.FactsVersion
	var dig string
	var rmsg json.RawMessage
	if ok {
		sum := sha256.Sum256(b)
		dig = hex.EncodeToString(sum[:])
		rmsg = json.RawMessage(b)
	}
	h.statsMu.Lock()
	h.statsMemo.statsPath = h.StatsPath
	h.statsMemo.statsMtime = mtime
	h.statsMemo.statsSize = size
	h.statsMemo.statsValid = ok
	h.statsMemo.statsCommit = strings.TrimSpace(hdr.Commit)
	h.statsMemo.statsRaw = rmsg
	h.statsMemo.statsDigest = dig
	h.statsMu.Unlock()
	return rmsg, strings.TrimSpace(hdr.Commit), dig, ok
}

func statsCommitPrefixFromETag(etag string) string {
	s := strings.TrimPrefix(strings.TrimSpace(etag), `W/"idx-`)
	s = strings.TrimPrefix(s, `"idx-`)
	prefix, _, ok := strings.Cut(s, "-")
	if !ok {
		return ""
	}
	return prefix
}

func statsCommitMatches(diskCommit, snapCommit string) bool {
	if diskCommit == "" || snapCommit == "" {
		return false
	}
	return strings.HasPrefix(diskCommit, snapCommit) || strings.HasPrefix(snapCommit, diskCommit)
}

func (h *Handler) statsGet(w http.ResponseWriter, r *http.Request) {
	if fast, ok := h.Index.(FastIndexProvider); ok {
		body, idxTag, state, found := fast.StatsJSONFast()
		if state != "" {
			w.Header().Set("X-Zn-Index-State", state)
		}
		views, viewsRaw := h.readStatsViewsMemo()
		if state == "absent" {
			serveFacts(w, r, statsResponse{
				State: "absent",
				Why:   statsAbsentWhy,
				Facts: nil,
				Views: views,
			}, "")
			return
		}
		if found {
			chosenFacts := json.RawMessage(body)
			chosenDigest := idxTag
			if h.StatsPath != "" {
				snapCommit := statsCommitPrefixFromETag(idxTag)
				if diskRaw, diskCommit, diskDigest, diskOK := h.readStatsFileMemo(); diskOK && statsCommitMatches(diskCommit, snapCommit) {
					chosenFacts = diskRaw
					chosenDigest = diskDigest
				}
			}
			sum := sha256.New()
			sum.Write([]byte(chosenDigest))
			sum.Write([]byte{0})
			sum.Write(viewsRaw)
			plainETag := `W/"stats-` + hex.EncodeToString(sum.Sum(nil))[:24] + `"`

			h.statsMu.Lock()
			if h.statsCachedKey == plainETag && len(h.statsCached.Body) > 0 {
				cached := h.statsCached
				h.statsMu.Unlock()
				servePreEncodedGzip(w, r, "application/json", cached)
				return
			}
			h.statsMu.Unlock()

			plain, err := json.Marshal(statsRawResponse{
				State: "ok",
				Facts: chosenFacts,
				Views: views,
			})
			if err != nil {
				w.Header().Set("Vary", "Accept-Encoding")
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(statsRawResponse{
					State: "ok",
					Facts: chosenFacts,
					Views: views,
				})
				return
			}
			gz, _ := gzipBytes(plain)
			resp := PreEncodedResponse{
				Body:     plain,
				ETag:     plainETag,
				GzipBody: gz,
				GzipETag: gzipWeakETag(plainETag),
			}
			h.statsMu.Lock()
			if h.statsCachedKey == plainETag && len(h.statsCached.Body) > 0 {
				cached := h.statsCached
				h.statsMu.Unlock()
				servePreEncodedGzip(w, r, "application/json", cached)
				return
			}
			h.statsCachedKey = plainETag
			h.statsCached = resp
			h.statsMu.Unlock()
			h.statsEncodes.Add(1)
			if len(gz) > 0 {
				h.statsGzipEncodes.Add(1)
			}
			servePreEncodedGzip(w, r, "application/json", resp)
			return
		}
	}
	resp, etag := h.readStats()
	serveFacts(w, r, resp, etag)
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
	h.statsMu.Lock()
	h.statsMemo.viewsOK = false
	h.statsCachedKey = ""
	h.statsCached = PreEncodedResponse{}
	h.statsMu.Unlock()
	if h.Core != nil {
		h.Core.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "stats-views"})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "views": next})
}
