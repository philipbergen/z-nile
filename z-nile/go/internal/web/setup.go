package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"znile/internal/setup"
)

const maxSetupBody = 64 << 10

// SetupBackend provides current setup state loading and persisting for /api/setup.
type SetupBackend interface {
	Load() (setup.State, error)
	Save(upd setup.Update) (setup.State, error)
}

// IssueOwnerToken mints a fresh 64-hex-char owner setup token in memory, replacing any prior token.
func (h *Handler) IssueOwnerToken() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(buf[:])
	h.ownerMu.Lock()
	h.ownerToken = tok
	h.ownerMu.Unlock()
	return tok, nil
}

func (h *Handler) currentOwnerToken() string {
	h.ownerMu.RLock()
	tok := h.ownerToken
	h.ownerMu.RUnlock()
	return tok
}

func (h *Handler) setup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		h.refuse(w, http.StatusMethodNotAllowed, "the setup route accepts GET and POST only")
		return
	}
	if r.Method == http.MethodPost {
		origin := r.Header.Get("Origin")
		u := strings.ToLower(origin)
		if !strings.HasPrefix(u, "http://") || !h.allowed(strings.TrimPrefix(u, "http://")) {
			h.refuse(w, http.StatusForbidden, "setup mutations require a same-origin Origin header")
			return
		}
		if r.Header.Get("Sec-Fetch-Site") != "same-origin" {
			h.refuse(w, http.StatusForbidden, "setup mutations require same-origin Sec-Fetch-Site")
			return
		}
	}
	tok := h.currentOwnerToken()
	got := r.Header.Get("X-Zn-Token")
	if len(tok) != 64 || len(got) != 64 || subtle.ConstantTimeCompare([]byte(got), []byte(tok)) != 1 {
		h.refuse(w, http.StatusUnauthorized, "valid owner token required in X-Zn-Token")
		return
	}
	if h.Setup == nil {
		h.refuse(w, http.StatusServiceUnavailable, "setup backend is unavailable in this daemon")
		return
	}
	if r.Method == http.MethodGet {
		st, err := h.Setup.Load()
		if err != nil {
			h.refuse(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSONHeaders(w, http.StatusOK, st)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxSetupBody)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			h.refuse(w, http.StatusRequestEntityTooLarge, "setup request body exceeds 64 KiB")
			return
		}
		h.refuse(w, http.StatusBadRequest, "cannot read setup request body")
		return
	}
	var upd setup.Update
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&upd); err != nil {
		h.refuse(w, http.StatusBadRequest, "invalid setup JSON: "+err.Error())
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		h.refuse(w, http.StatusBadRequest, "invalid setup JSON: unexpected trailing data")
		return
	}
	st, err := h.Setup.Save(upd)
	if err != nil {
		h.refuse(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSONHeaders(w, http.StatusOK, st)
}

func writeJSONHeaders(w http.ResponseWriter, code int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_, _ = w.Write(b)
}
