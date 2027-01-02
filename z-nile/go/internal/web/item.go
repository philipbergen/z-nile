package web

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

const explainerCSP = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

var issueIDShape = regexp.MustCompile(`^[cfd][0-9]{4}$`)

// item answers GET /api/item/<id> from the hot in-memory tracker index. It is strictly read-only, validates the item id
// shape fail-closed, and supports ETag / 304 caching.
func (h *Handler) item(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/item/")
	if !unitIDShape.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Vary", "Accept-Encoding")
	if h.Index == nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"state": "absent",
			"why":   "hot tracker index unavailable",
		})
		return
	}
	if gz, ok := h.Index.(GzipIndexProvider); ok {
		resp, state, found := gz.ItemEncodedFast(id)
		if state != "" {
			w.Header().Set("X-Zn-Index-State", state)
		}
		if state == "absent" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"state": "absent",
				"why":   "tracker index warming",
			})
			return
		}
		if !found {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"state": "missing",
				"why":   "item not found",
			})
			return
		}
		servePreEncodedGzip(w, r, "application/json", resp)
		return
	}
	if fast, ok := h.Index.(FastIndexProvider); ok {
		body, tag, state, found := fast.ItemJSONFast(id)
		if state != "" {
			w.Header().Set("X-Zn-Index-State", state)
		}
		if state == "absent" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"state": "absent",
				"why":   "tracker index warming",
			})
			return
		}
		if !found {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"state": "missing",
				"why":   "item not found",
			})
			return
		}
		servePreEncoded(w, r, body, tag)
		return
	}
	body, tag, ok := h.Index.ItemJSON(r.Context(), id)
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"state": "missing",
			"why":   "item not found",
		})
		return
	}
	servePreEncoded(w, r, body, tag)
}

// explainer answers GET /explainer/<id> with a ticket's committed or worktree explainer.html under a strict no-script CSP.
func (h *Handler) explainer(w http.ResponseWriter, r *http.Request) {
	hd := w.Header()
	hd.Set("Content-Security-Policy", explainerCSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("X-Frame-Options", "DENY")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("Cache-Control", "no-store")
	hd.Set("Vary", "Accept-Encoding")
	id := strings.TrimPrefix(r.URL.Path, "/explainer/")
	if !issueIDShape.MatchString(id) || h.Index == nil {
		http.NotFound(w, r)
		return
	}
	if gz, isGz := h.Index.(GzipIndexProvider); isGz {
		resp, state, ok := gz.ExplainerEncodedFast(id)
		if state != "" {
			hd.Set("X-Zn-Index-State", state)
		}
		if state == "absent" {
			hd.Set("Retry-After", "1")
			hd.Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("tracker index warming; retry shortly\n"))
			return
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		servePreEncodedGzip(w, r, "text/html; charset=utf-8", resp)
		return
	}
	var body []byte
	var tag string
	var ok bool
	if fast, isFast := h.Index.(FastIndexProvider); isFast {
		var state string
		body, tag, state, ok = fast.ExplainerHTMLFast(id)
		if state != "" {
			hd.Set("X-Zn-Index-State", state)
		}
		if state == "absent" {
			hd.Set("Retry-After", "1")
			hd.Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("tracker index warming; retry shortly\n"))
			return
		}
	} else {
		body, tag, ok = h.Index.ExplainerHTML(r.Context(), id)
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	servePreEncodedWithType(w, r, "text/html; charset=utf-8", body, tag)
}
