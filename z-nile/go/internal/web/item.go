package web

import (
	"encoding/json"
	"net/http"
	"strings"
)

// item answers GET /api/item/<id> from the hot in-memory tracker index. It is strictly read-only, validates the item id
// shape fail-closed, and supports ETag / 304 caching.
func (h *Handler) item(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/item/")
	if !unitIDShape.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	if h.Index == nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"state": "absent",
			"why":   "hot tracker index unavailable",
		})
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
