package web

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxBoardBytes  = 16 << 20
	maxTalkNoteLen = 300
	talkBurstWin   = 5 * time.Second
	talkWindow     = 10 * time.Minute
	talkWindowMax  = 6
)

var (
	reTalkTicket = regexp.MustCompile(`^[cfd][0-9]{4}$`)
	reTalkRaft   = regexp.MustCompile(`^R[0-9]{4}$`)
	reTalkGuess  = regexp.MustCompile(`^[cfd][0-9]{4}:G[1-9][0-9]*$`)
	reTalkTheme  = regexp.MustCompile(`^theme:[a-z0-9][a-z0-9-]{0,47}/[a-z0-9][a-z0-9-]{0,47}$`)
	reTalkWorker = regexp.MustCompile(`^worker:[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	reTalkQueue  = regexp.MustCompile(`^queue:[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)
	reTalkStat   = regexp.MustCompile(`^stat:([a-z0-9-]{1,32})/([a-z0-9-]{1,32})/([a-z0-9-]{1,32})$`)
	reTalkEvent  = regexp.MustCompile(`^event:[1-9][0-9]{0,11}$`)
)

var (
	talkStatMeasures = map[string]bool{
		"opened": true, "closed": true, "net": true, "minutes": true,
		"lines": true, "ratios": true, "durations": true,
		"rounds": true, "tokens": true,
	}
	talkStatSlices = map[string]bool{
		"all": true, "feature": true, "defect": true, "chore": true,
	}
	talkStatRanges = map[string]bool{
		"month": true, "quarter": true, "year": true,
	}
	talkChartRanges = map[string]bool{
		"30d": true, "90d": true, "1y": true, "all": true,
	}
	talkCLIs = map[string]bool{
		"claude": true, "grok": true, "agent": true, "kimi": true, "agy": true,
	}
)

// TalkReq is the validated payload of POST /api/talk.
type TalkReq struct {
	Address string `json:"address"`
	Note    string `json:"note,omitempty"`
	CLI     string `json:"cli,omitempty"`
}

// TalkResp is the JSON body returned by POST /api/talk on success.
type TalkResp struct {
	OK      bool   `json:"ok"`
	Address string `json:"address"`
	Command string `json:"command"`
}

// TalkRunner launches a `zn talk <address> --window` session through the daemon bridge.
type TalkRunner interface {
	Talk(ctx context.Context, req TalkReq) (TalkResp, int, error)
}

// TalkLimiter enforces a sliding-window rate limit of at most 1 launch per 5 seconds and 6 launches per 10 minutes.
type TalkLimiter struct {
	mu    sync.Mutex
	now   func() time.Time
	times []time.Time
}

// NewTalkLimiter creates a TalkLimiter using now as its clock (defaulting to time.Now when nil).
func NewTalkLimiter(now func() time.Time) *TalkLimiter {
	if now == nil {
		now = time.Now
	}
	return &TalkLimiter{now: now}
}

// Allow checks whether a talk launch is permitted now and records it if allowed; otherwise it returns the wait duration.
func (l *TalkLimiter) Allow() (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	cutoff := t.Add(-talkWindow)
	kept := l.times[:0]
	for _, ts := range l.times {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	l.times = kept
	if len(l.times) > 0 {
		last := l.times[len(l.times)-1]
		if wait := last.Add(talkBurstWin).Sub(t); wait > 0 {
			return false, wait
		}
	}
	if len(l.times) >= talkWindowMax {
		oldest := l.times[0]
		if wait := oldest.Add(talkWindow).Sub(t); wait > 0 {
			return false, wait
		}
	}
	l.times = append(l.times, t)
	return true, 0
}

func validTalkAddress(raw string) bool {
	if raw == "" || strings.Contains(raw, "..") {
		return false
	}
	switch {
	case reTalkTicket.MatchString(raw), reTalkRaft.MatchString(raw), reTalkGuess.MatchString(raw),
		reTalkTheme.MatchString(raw), reTalkWorker.MatchString(raw), reTalkEvent.MatchString(raw):
		return true
	case reTalkQueue.MatchString(raw):
		rest := strings.TrimPrefix(raw, "queue:")
		base, act, hasAct := strings.Cut(rest, ":")
		return base != "" && (!hasAct || act != "")
	case reTalkStat.MatchString(raw):
		m := reTalkStat.FindStringSubmatch(raw)
		measure, slice, rng := m[1], m[2], m[3]
		if !talkStatMeasures[measure] {
			return false
		}
		if measure == "rounds" || measure == "tokens" {
			return talkChartRanges[rng]
		}
		return talkStatSlices[slice] && talkStatRanges[rng]
	default:
		return false
	}
}

// ValidateTalkReq checks the address, optional note, and optional CLI of a POST /api/talk payload.
func ValidateTalkReq(req *TalkReq) string {
	if !validTalkAddress(req.Address) {
		return "address must be a valid zn talk address (ticket, raft, guess, theme:, worker:, queue:, stat:, or event:)"
	}
	if req.Note != "" {
		if len(req.Note) > maxTalkNoteLen || utf8.RuneCountInString(req.Note) > maxTalkNoteLen {
			return fmt.Sprintf("note must be at most %d characters", maxTalkNoteLen)
		}
		for _, r := range req.Note {
			if r == '\n' || r == '\r' || r == '\t' || r == 0 || !unicode.IsPrint(r) {
				return "note must be a single line of printable characters"
			}
		}
	}
	if req.CLI != "" && !talkCLIs[req.CLI] {
		return "cli must be one of claude, grok, agent, kimi, agy"
	}
	return ""
}

func (h *Handler) talkLimiter() *TalkLimiter {
	h.talkMu.Lock()
	defer h.talkMu.Unlock()
	if h.TalkLimit == nil {
		h.TalkLimit = NewTalkLimiter(nil)
	}
	return h.TalkLimit
}

func (h *Handler) handleTalk(w http.ResponseWriter, r *http.Request) {
	if !h.checkOwnerPost(w, r) {
		return
	}
	var req TalkReq
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if msg := ValidateTalkReq(&req); msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if ok, wait := h.talkLimiter().Allow(); !ok {
		secs := int(math.Ceil(wait.Seconds()))
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeJSONError(w, http.StatusTooManyRequests, fmt.Sprintf("rate limit: wait %ds before opening another talk session", secs))
		return
	}
	if h.Talk == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "talk launcher is unavailable in this daemon")
		return
	}
	resp, code, err := h.Talk.Talk(r.Context(), req)
	if err != nil {
		if code == 0 {
			code = http.StatusInternalServerError
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, resp)
}

func (h *Handler) handleBoard(w http.ResponseWriter, _ *http.Request) {
	if h.BoardPath == "" {
		h.refuse(w, http.StatusNotFound, "local board is not available; run ./zn board in a terminal")
		return
	}
	f, err := os.OpenFile(h.BoardPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		h.refuse(w, http.StatusNotFound, "local board is missing or unreadable; run ./zn board in a terminal")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		h.refuse(w, http.StatusNotFound, "local board is not a regular file; run ./zn board in a terminal")
		return
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && sys.Nlink != 1 {
		h.refuse(w, http.StatusNotFound, "local board must not be hard-linked; run ./zn board in a terminal")
		return
	}
	if st.Size() > maxBoardBytes {
		h.refuse(w, http.StatusNotFound, "local board exceeds 16 MiB limit; run ./zn board in a terminal")
		return
	}
	body, err := io.ReadAll(io.LimitReader(f, maxBoardBytes+1))
	if err != nil || len(body) > maxBoardBytes {
		h.refuse(w, http.StatusNotFound, "local board cannot be read; run ./zn board in a terminal")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(body)
}
