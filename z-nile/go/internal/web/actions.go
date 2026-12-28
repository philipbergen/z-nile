package web

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
)

const (
	maxActionBody = 64 << 10
	maxAnswerText = 16 << 10
	maxReasonText = 4000
	maxTitleText  = 120
)

var (
	reIssueID   = regexp.MustCompile(`^[fdc][0-9]{4}$`)
	reItemID    = regexp.MustCompile(`^[fdcR][0-9]{4}$`)
	reHex64     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reGuessID   = regexp.MustCompile(`^G[0-9]+$`)
	reSlug      = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	reProjectID = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

// ApproveReq is the validated payload of POST /api/approve.
type ApproveReq struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
	Run  string `json:"run,omitempty"`
}

// ApproveResp is the JSON body returned by POST /api/approve on success.
type ApproveResp struct {
	OK      bool   `json:"ok"`
	ID      string `json:"id"`
	Hash    string `json:"hash"`
	Applied bool   `json:"applied"`
	Landed  bool   `json:"landed"`
	Raft    string `json:"raft,omitempty"`
}

// AnswerItem is one answered section inside POST /api/answer.
type AnswerItem struct {
	Key    string `json:"key,omitempty"`
	Choice string `json:"choice,omitempty"`
	Note   string `json:"note,omitempty"`
}

// AnswerReq is the validated payload of POST /api/answer.
type AnswerReq struct {
	ID      string       `json:"id"`
	Hash    string       `json:"hash"`
	Source  string       `json:"source,omitempty"`
	Answers []AnswerItem `json:"answers,omitempty"`
	Answer  string       `json:"answer,omitempty"`
}

// AnswerResp is the JSON body returned by POST /api/answer on success.
type AnswerResp struct {
	OK       bool   `json:"ok"`
	ID       string `json:"id"`
	Source   string `json:"source"`
	NextHint string `json:"nextHint,omitempty"`
}

// ReworkReq is the validated payload of POST /api/rework.
type ReworkReq struct {
	ID     string `json:"id"`
	Stage  string `json:"stage"`
	Reason string `json:"reason"`
	Hash   string `json:"hash"`
	Guess  string `json:"guess,omitempty"`
}

// ReworkResp is the JSON body returned by POST /api/rework on success.
type ReworkResp struct {
	OK    bool   `json:"ok"`
	ID    string `json:"id"`
	Stage string `json:"stage"`
}

// IdeaReq is the validated payload of POST /api/ideas.
type IdeaReq struct {
	Kind      string `json:"kind,omitempty"`
	Type      string `json:"type,omitempty"`
	Slug      string `json:"slug,omitempty"`
	Title     string `json:"title,omitempty"`
	Desc      string `json:"desc"`
	Project   string `json:"project,omitempty"`
	Tributary string `json:"tributary,omitempty"`
}

// IdeaResp is the JSON body returned by POST /api/ideas on success.
type IdeaResp struct {
	OK   bool   `json:"ok"`
	ID   string `json:"id"`
	Path string `json:"path"`
	Idea string `json:"idea,omitempty"`
}

// EditIdeaReq is the validated payload of POST /api/ideas/edit.
type EditIdeaReq struct {
	ID            string  `json:"id"`
	Hash          string  `json:"hash"`
	Title         *string `json:"title,omitempty"`
	Problem       *string `json:"problem,omitempty"`
	Solution      *string `json:"solution,omitempty"`
	NonGoals      *string `json:"nonGoals,omitempty"`
	Tributary     *string `json:"tributary,omitempty"`
	ScopeDecision string  `json:"scopeDecision,omitempty"`
}

// EditIdeaResp is the JSON body returned by POST /api/ideas/edit on success.
type EditIdeaResp struct {
	OK           bool   `json:"ok"`
	ID           string `json:"id"`
	Hash         string `json:"hash"`
	ScopeChanged bool   `json:"scopeChanged"`
	ScopeLine    string `json:"scopeLine,omitempty"`
}

// ChallengeIdeaReq is the validated payload of POST /api/ideas/challenge.
type ChallengeIdeaReq struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
}

// ChallengeIdeaResp is the JSON body returned by POST /api/ideas/challenge on success.
type ChallengeIdeaResp struct {
	OK   bool   `json:"ok"`
	ID   string `json:"id"`
	Hash string `json:"hash"`
	Idea string `json:"idea"`
}

// ClaimReleaseReq is the validated payload of POST /api/claims/release.
type ClaimReleaseReq struct {
	ID     string `json:"id"`
	Worker string `json:"worker,omitempty"`
	Kind   string `json:"kind,omitempty"`
}

// ClaimReleaseResp is the JSON body returned by POST /api/claims/release on success.
type ClaimReleaseResp struct {
	OK           bool   `json:"ok"`
	ID           string `json:"id"`
	Action       string `json:"action"`
	LiveReleased bool   `json:"live_released,omitempty"`
	Summary      string `json:"summary"`
}

// SpawnWorkerReq is the strict empty payload of POST /api/workers/spawn.
type SpawnWorkerReq struct{}

// SpawnWorkerResp is the JSON body returned by POST /api/workers/spawn on success without leaking PIDs or paths.
type SpawnWorkerResp struct {
	OK       bool   `json:"ok"`
	Launched bool   `json:"launched"`
	Command  string `json:"command"`
}

// RunControlReq is the validated payload of POST /api/run/control.
type RunControlReq struct {
	Action string `json:"action"`
	ID     string `json:"id,omitempty"`
}

// RunControlResp is the JSON body returned by POST /api/run/control on success.
type RunControlResp struct {
	OK      bool   `json:"ok"`
	Action  string `json:"action"`
	ID      string `json:"id,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// ActionRunner executes owner-authenticated repository mutations by delegating to the native Go zn binary.
type ActionRunner interface {
	Approve(ctx context.Context, req ApproveReq) (ApproveResp, int, error)
	Answer(ctx context.Context, req AnswerReq) (AnswerResp, int, error)
	Rework(ctx context.Context, req ReworkReq) (ReworkResp, int, error)
	NewIdea(ctx context.Context, req IdeaReq) (IdeaResp, int, error)
	ReleaseClaim(ctx context.Context, req ClaimReleaseReq) (ClaimReleaseResp, int, error)
	SpawnWorker(ctx context.Context, req SpawnWorkerReq) (SpawnWorkerResp, int, error)
	RunControl(ctx context.Context, req RunControlReq) (RunControlResp, int, error)
	EditIdea(ctx context.Context, req EditIdeaReq) (EditIdeaResp, int, error)
	ChallengeIdea(ctx context.Context, req ChallengeIdeaReq) (ChallengeIdeaResp, int, error)
}

// ClearOwnerToken wipes the in-memory owner token so subsequent owner requests fail with 401.
func (h *Handler) ClearOwnerToken() {
	h.ownerMu.Lock()
	h.ownerToken = ""
	h.ownerMu.Unlock()
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	writeJSONHeaders(w, code, map[string]any{"ok": false, "error": msg})
}

func (h *Handler) checkOwnerPost(w http.ResponseWriter, r *http.Request) bool {
	if !h.allowed(r.Host) {
		writeJSONError(w, http.StatusForbidden, "request Host is not allowed")
		return false
	}
	origin := r.Header.Get("Origin")
	u := strings.ToLower(origin)
	if origin == "" || !strings.HasPrefix(u, "http://") || !h.allowed(strings.TrimPrefix(u, "http://")) {
		writeJSONError(w, http.StatusForbidden, "same-origin Origin header is required")
		return false
	}
	if r.Header.Get("Sec-Fetch-Site") != "same-origin" {
		writeJSONError(w, http.StatusForbidden, "Sec-Fetch-Site must be same-origin")
		return false
	}
	tok := h.currentOwnerToken()
	got := r.Header.Get("X-Zn-Token")
	if len(tok) != 64 || len(got) != 64 || subtle.ConstantTimeCompare([]byte(got), []byte(tok)) != 1 {
		writeJSONError(w, http.StatusUnauthorized, "valid owner token required in X-Zn-Token; run ./zn app --owner in a terminal")
		return false
	}
	return true
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxActionBody)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "request body exceeds 64 KiB")
			return false
		}
		writeJSONError(w, http.StatusBadRequest, "cannot read request body")
		return false
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON: unexpected trailing data")
		return false
	}
	return true
}

func hasBadMultilineControl(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == 0 || c == 0x7f || (c < 0x20 && c != '\n' && c != '\r' && c != '\t') {
			return true
		}
	}
	return false
}

func validateApproveReq(req *ApproveReq) string {
	if !reIssueID.MatchString(req.ID) {
		return "id must be an issue id (f/d/c + 4 digits)"
	}
	if !reHex64.MatchString(req.Hash) {
		return "hash must be a 64-character lowercase hex digest"
	}
	if req.Run != "" {
		if len(req.Run) > 80 || hasControlChar(req.Run) || strings.ContainsAny(req.Run, " \t\r\n") {
			return "run must be a short printable identifier without spaces"
		}
	}
	return ""
}

func validateAnswerReq(req *AnswerReq) string {
	if !reItemID.MatchString(req.ID) {
		return "id must be an issue or raft id (f/d/c/R + 4 digits)"
	}
	if !reHex64.MatchString(req.Hash) {
		return "hash must be a 64-character lowercase hex digest"
	}
	if req.Source != "" && req.Source != "dispatch" && req.Source != "tracker" {
		return "source must be empty, dispatch, or tracker"
	}
	if len(req.Answers) == 0 && strings.TrimSpace(req.Answer) != "" {
		req.Answers = []AnswerItem{{Choice: strings.TrimSpace(req.Answer)}}
	}
	if len(req.Answers) == 0 {
		return "at least one non-empty answer is required"
	}
	total := 0
	anyContent := false
	for i := range req.Answers {
		a := &req.Answers[i]
		if hasControlChar(a.Key) || len(a.Key) > 64 {
			return "answer key must be short printable text"
		}
		if hasBadMultilineControl(a.Choice) || hasBadMultilineControl(a.Note) {
			return "answer contains invalid control characters"
		}
		a.Choice = strings.TrimSpace(a.Choice)
		a.Note = strings.TrimSpace(a.Note)
		if a.Choice != "" || a.Note != "" {
			anyContent = true
		}
		total += len(a.Key) + len(a.Choice) + len(a.Note)
	}
	if !anyContent {
		return "at least one non-empty answer is required"
	}
	if total > maxAnswerText {
		return "answers exceed 16 KiB limit"
	}
	return ""
}

func validateReworkReq(req *ReworkReq) string {
	if !reIssueID.MatchString(req.ID) {
		return "id must be an issue id (f/d/c + 4 digits)"
	}
	switch req.Stage {
	case "idea", "design", "code":
	default:
		return "stage must be idea, design, or code"
	}
	if !reHex64.MatchString(req.Hash) {
		return "hash must be a 64-character lowercase hex digest"
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		return "reason is required"
	}
	if len(req.Reason) > maxReasonText || hasBadMultilineControl(req.Reason) {
		return "reason must be printable text within 4000 bytes"
	}
	if req.Guess != "" && req.Guess != "none" && !reGuessID.MatchString(req.Guess) {
		return "guess must be G<n> or none"
	}
	return ""
}

func normalizeIdeaKind(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "f", "feature":
		return "f", true
	case "d", "defect":
		return "d", true
	case "c", "chore":
		return "c", true
	default:
		return "", false
	}
}

func deriveSlug(title, desc string) string {
	src := strings.TrimSpace(title)
	if src == "" {
		line, _, _ := strings.Cut(strings.TrimSpace(desc), "\n")
		src = line
	}
	var b strings.Builder
	prevDash := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
			prevDash = false
		} else if b.Len() > 0 && !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "idea"
	}
	if s[0] < 'a' || s[0] > 'z' {
		s = "idea-" + s
	}
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "-")
	}
	if s == "" || !reSlug.MatchString(s) {
		return "idea"
	}
	return s
}

func validateIdeaReq(req *IdeaReq) string {
	if req.Kind != "" && req.Type != "" {
		k1, ok1 := normalizeIdeaKind(req.Kind)
		k2, ok2 := normalizeIdeaKind(req.Type)
		if !ok1 || !ok2 || k1 != k2 {
			return "kind and type disagree or are invalid"
		}
		req.Kind = k1
	} else {
		raw := req.Kind
		if raw == "" {
			raw = req.Type
		}
		k, ok := normalizeIdeaKind(raw)
		if !ok {
			return "kind must be feature, defect, or chore"
		}
		req.Kind = k
	}
	req.Desc = strings.TrimSpace(req.Desc)
	if req.Desc == "" {
		return "desc is required"
	}
	if len(req.Desc) > maxReasonText || hasBadMultilineControl(req.Desc) {
		return "desc must be printable text within 4000 bytes"
	}
	req.Title = strings.TrimSpace(req.Title)
	if len(req.Title) > maxTitleText || hasControlChar(req.Title) {
		return "title must be single-line printable text within 120 bytes"
	}
	if req.Project != "" {
		if !reProjectID.MatchString(req.Project) || strings.HasSuffix(req.Project, "-") || strings.Contains(req.Project, "--") {
			return "project must be a valid project identifier"
		}
	}
	req.Tributary = strings.TrimSpace(req.Tributary)
	if req.Tributary != "" && !nameShape.MatchString(req.Tributary) {
		return "tributary must be a valid lowercase identifier"
	}
	if req.Slug != "" {
		if !reSlug.MatchString(req.Slug) || strings.HasSuffix(req.Slug, "-") {
			return "slug must match ^[a-z][a-z0-9-]{0,39}$ without a trailing hyphen"
		}
	} else {
		req.Slug = deriveSlug(req.Title, req.Desc)
	}
	return ""
}

func (h *Handler) findFactTicket(ctx context.Context, id string) (factTicket, bool) {
	var view approvalsView
	if h.Index != nil && !h.QueueExplicit && !h.hasScopedFacts() {
		if body, _, ok := h.Index.ApprovalsJSON(ctx); ok {
			if err := json.Unmarshal(body, &view); err != nil {
				return factTicket{}, false
			}
		}
	}
	if view.State == "" {
		view, _ = h.readFacts()
	}
	if view.State != "ok" || view.Facts == nil {
		return factTicket{}, false
	}
	for _, th := range view.Facts.Themes {
		for _, rf := range th.Rafts {
			for _, tk := range rf.Tickets {
				if tk.ID == id {
					return tk, true
				}
			}
		}
	}
	return factTicket{}, false
}

func (h *Handler) handleApprove(w http.ResponseWriter, r *http.Request) {
	if !h.checkOwnerPost(w, r) {
		return
	}
	var req ApproveReq
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if msg := validateApproveReq(&req); msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if h.Actions == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "owner actions are unavailable in this daemon")
		return
	}
	resp, code, err := h.Actions.Approve(r.Context(), req)
	if err != nil {
		if code == 0 {
			code = http.StatusInternalServerError
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, resp)
}

func (h *Handler) handleAnswer(w http.ResponseWriter, r *http.Request) {
	if !h.checkOwnerPost(w, r) {
		return
	}
	var req AnswerReq
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if msg := validateAnswerReq(&req); msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if h.Actions == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "owner actions are unavailable in this daemon")
		return
	}
	resp, code, err := h.Actions.Answer(r.Context(), req)
	if err != nil {
		if code == 0 {
			code = http.StatusInternalServerError
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, resp)
}

func (h *Handler) handleRework(w http.ResponseWriter, r *http.Request) {
	if !h.checkOwnerPost(w, r) {
		return
	}
	var req ReworkReq
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if msg := validateReworkReq(&req); msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if tk, ok := h.findFactTicket(r.Context(), req.ID); ok && reHex64.MatchString(tk.Hash) && tk.Hash != req.Hash {
		writeJSONError(w, http.StatusConflict, "contract hash mismatch: reload the approval view before sending back")
		return
	}
	if h.Actions == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "owner actions are unavailable in this daemon")
		return
	}
	resp, code, err := h.Actions.Rework(r.Context(), req)
	if err != nil {
		if code == 0 {
			code = http.StatusInternalServerError
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, resp)
}

func (h *Handler) handleIdeas(w http.ResponseWriter, r *http.Request) {
	if !h.checkOwnerPost(w, r) {
		return
	}
	var req IdeaReq
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if msg := validateIdeaReq(&req); msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if h.Actions == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "owner actions are unavailable in this daemon")
		return
	}
	resp, code, err := h.Actions.NewIdea(r.Context(), req)
	if err != nil {
		if code == 0 {
			code = http.StatusInternalServerError
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, resp)
}

func validateClaimReleaseReq(req *ClaimReleaseReq) string {
	if !reItemID.MatchString(req.ID) {
		return "id must be an issue or raft id (f/d/c/R + 4 digits)"
	}
	if req.Worker != "" && (len(req.Worker) > 128 || hasControlChar(req.Worker) || strings.ContainsAny(req.Worker, " \t\r\n")) {
		return "worker must be a short printable identifier without spaces"
	}
	switch req.Kind {
	case "", "live", "preparing", "active":
	default:
		return "kind must be empty, live, preparing, or active"
	}
	return ""
}

func validateSpawnWorkerReq(_ *SpawnWorkerReq) string {
	return ""
}

func validateRunControlReq(req *RunControlReq) string {
	switch req.Action {
	case "start", "stop", "pause", "resume":
	default:
		return "action must be start, stop, pause, or resume"
	}
	if req.ID != "" && !reItemID.MatchString(req.ID) {
		return "id must be empty or an issue or raft id (f/d/c/R + 4 digits)"
	}
	return ""
}

func validateEditIdeaReq(req *EditIdeaReq) string {
	if !reIssueID.MatchString(req.ID) {
		return "id must be an issue id (f/d/c + 4 digits)"
	}
	if !reHex64.MatchString(req.Hash) {
		return "hash must be a 64-character lowercase hex digest"
	}
	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if t == "" || len(t) > maxTitleText || hasControlChar(t) {
			return "title must be single-line printable text within 120 bytes"
		}
		req.Title = &t
	}
	if req.Tributary != nil {
		tr := strings.TrimSpace(*req.Tributary)
		if tr != "" && !nameShape.MatchString(tr) {
			return "tributary must be a valid lowercase identifier"
		}
		req.Tributary = &tr
	}
	for name, ptr := range map[string]*string{"problem": req.Problem, "solution": req.Solution, "nonGoals": req.NonGoals} {
		if ptr == nil {
			continue
		}
		if len(*ptr) > maxAnswerText || hasBadMultilineControl(*ptr) {
			return name + " must be printable text within 16 KiB"
		}
	}
	req.ScopeDecision = strings.TrimSpace(req.ScopeDecision)
	if len(req.ScopeDecision) > 500 || hasControlChar(req.ScopeDecision) {
		return "scopeDecision must be single-line printable text within 500 bytes"
	}
	return ""
}

func validateChallengeIdeaReq(req *ChallengeIdeaReq) string {
	if !reIssueID.MatchString(req.ID) {
		return "id must be an issue id (f/d/c + 4 digits)"
	}
	if !reHex64.MatchString(req.Hash) {
		return "hash must be a 64-character lowercase hex digest"
	}
	return ""
}

func (h *Handler) handleClaimRelease(w http.ResponseWriter, r *http.Request) {
	if !h.checkOwnerPost(w, r) {
		return
	}
	var req ClaimReleaseReq
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if msg := validateClaimReleaseReq(&req); msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if h.Actions == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "owner actions are unavailable in this daemon")
		return
	}
	resp, code, err := h.Actions.ReleaseClaim(r.Context(), req)
	if err != nil {
		if code == 0 {
			code = http.StatusInternalServerError
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, resp)
}

func (h *Handler) handleWorkerSpawn(w http.ResponseWriter, r *http.Request) {
	if !h.checkOwnerPost(w, r) {
		return
	}
	var req SpawnWorkerReq
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if msg := validateSpawnWorkerReq(&req); msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if h.Actions == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "owner actions are unavailable in this daemon")
		return
	}
	resp, code, err := h.Actions.SpawnWorker(r.Context(), req)
	if err != nil {
		if code == 0 {
			code = http.StatusInternalServerError
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, resp)
}

func (h *Handler) handleRunControl(w http.ResponseWriter, r *http.Request) {
	if !h.checkOwnerPost(w, r) {
		return
	}
	var req RunControlReq
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if msg := validateRunControlReq(&req); msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if h.Actions == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "owner actions are unavailable in this daemon")
		return
	}
	resp, code, err := h.Actions.RunControl(r.Context(), req)
	if err != nil {
		if code == 0 {
			code = http.StatusInternalServerError
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, resp)
}

func (h *Handler) handleIdeasEdit(w http.ResponseWriter, r *http.Request) {
	if !h.checkOwnerPost(w, r) {
		return
	}
	var req EditIdeaReq
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if msg := validateEditIdeaReq(&req); msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if h.Actions == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "owner actions are unavailable in this daemon")
		return
	}
	resp, code, err := h.Actions.EditIdea(r.Context(), req)
	if err != nil {
		if code == 0 {
			code = http.StatusInternalServerError
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, resp)
}

func (h *Handler) handleIdeasChallenge(w http.ResponseWriter, r *http.Request) {
	if !h.checkOwnerPost(w, r) {
		return
	}
	var req ChallengeIdeaReq
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if msg := validateChallengeIdeaReq(&req); msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if h.Actions == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "owner actions are unavailable in this daemon")
		return
	}
	resp, code, err := h.Actions.ChallengeIdea(r.Context(), req)
	if err != nil {
		if code == 0 {
			code = http.StatusInternalServerError
		}
		writeJSONError(w, code, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, resp)
}
