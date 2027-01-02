package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"syscall"

	"znile/internal/explainer"
	"znile/internal/stageproof"
)

// maxFacts is the largest facts file the daemon reads.
const maxFacts = 8 << 20

// routes is every path the handler answers, the one table ServeHTTP looks in: the audited owner POST routes
// (/api/approve, /api/answer, /api/rework, /api/ideas, /api/ideas/edit, /api/ideas/challenge) plus /api/setup require same-origin headers and an in-memory owner
// token minted by ./zn app --owner (f0482, f0483, f0563); every other route stays GET-only. Adding a route fails approvals_test.go
// until its author has argued it there (Routes lists every path).
var routes = map[string]func(*Handler, http.ResponseWriter, *http.Request){
	"/": func(h *Handler, w http.ResponseWriter, _ *http.Request) {
		h.asset(w, "index.html", "text/html; charset=utf-8")
	},
	"/live.js": func(h *Handler, w http.ResponseWriter, _ *http.Request) {
		h.asset(w, "live.js", "text/javascript; charset=utf-8")
	},
	"/elk.bundled.js": func(h *Handler, w http.ResponseWriter, _ *http.Request) {
		h.asset(w, "elk.bundled.js", "text/javascript; charset=utf-8")
	},
	"/api/state":           func(h *Handler, w http.ResponseWriter, r *http.Request) { h.state(w, r) },
	"/api/events":          func(h *Handler, w http.ResponseWriter, r *http.Request) { h.events(w, r) },
	"/api/approvals":       func(h *Handler, w http.ResponseWriter, r *http.Request) { h.approvals(w, r) },
	"/api/themes":          func(h *Handler, w http.ResponseWriter, r *http.Request) { h.themes(w, r) },
	"/api/units":           func(h *Handler, w http.ResponseWriter, r *http.Request) { h.units(w, r) },
	"/api/queue":           func(h *Handler, w http.ResponseWriter, r *http.Request) { h.queue(w, r) },
	"/api/stats":           func(h *Handler, w http.ResponseWriter, r *http.Request) { h.statsGet(w, r) },
	"/api/stats/views":     func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleStatsViews(w, r) },
	"/api/setup":           func(h *Handler, w http.ResponseWriter, r *http.Request) { h.setup(w, r) },
	"/api/approve":         func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleApprove(w, r) },
	"/api/answer":          func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleAnswer(w, r) },
	"/api/rework":          func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleRework(w, r) },
	"/api/ideas":           func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleIdeas(w, r) },
	"/api/ideas/edit":      func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleIdeasEdit(w, r) },
	"/api/ideas/challenge": func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleIdeasChallenge(w, r) },
	"/api/claims/release":  func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleClaimRelease(w, r) },
	"/api/workers/spawn":   func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleWorkerSpawn(w, r) },
	"/api/run/control":     func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleRunControl(w, r) },
	"/api/talk":            func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleTalk(w, r) },
	"/board":               func(h *Handler, w http.ResponseWriter, r *http.Request) { h.handleBoard(w, r) },
}

// postOnlyRoutes are the audited owner POST routes (f0482, f0563, f0566, f0432).
var postOnlyRoutes = map[string]bool{
	"/api/approve":         true,
	"/api/answer":          true,
	"/api/rework":          true,
	"/api/ideas":           true,
	"/api/ideas/edit":      true,
	"/api/ideas/challenge": true,
	"/api/claims/release":  true,
	"/api/workers/spawn":   true,
	"/api/run/control":     true,
	"/api/talk":            true,
	"/api/stats/views":     true,
}

// Routes lists the paths of routes (plus prefix routes answered by ServeHTTP) in sorted order.
var Routes = func() []string {
	out := []string{"/api/item/", "/api/trail/", "/explainer/"}
	for p := range routes {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}()

// list is a JSON list in the facts file. The engine's encoder (Lune's) cannot tell an empty list from an empty map, so it
// writes an empty list as `{}`: that is read as an empty list, a non-empty object stays an unexpected shape, and an empty
// or missing list is written to the page as `[]`, never `{}` or null.
type list[T any] []T

// UnmarshalJSON decodes either a JSON array or an empty JSON object into list.
func (l *list[T]) UnmarshalJSON(b []byte) error {
	var obj map[string]json.RawMessage
	if json.Unmarshal(b, &obj) == nil && obj != nil { // an object (null decodes to a nil map, not here)
		if len(obj) != 0 {
			return fmt.Errorf("a list was written as a non-empty object")
		}
		*l = list[T]{}
		return nil
	}
	var s []T
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s == nil {
		s = []T{}
	}
	*l = s
	return nil
}

// MarshalJSON encodes list as a JSON array, rendering nil as [].
func (l list[T]) MarshalJSON() ([]byte, error) {
	if l == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]T(l))
}

// The facts file is written by the engine (`./zn approve <scope> --queue`); these types are the shape the daemon passes on,
// so a field the file holds beyond them is dropped and a file of another shape is reported, not served.
type factIdea struct {
	Problem  string `json:"problem"`
	Solution string `json:"solution"`
}
type factPart struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
}
type factGuess struct {
	ID    string `json:"id"`
	Step  string `json:"step"`
	When  string `json:"when"`
	Open  string `json:"open"`
	Chose string `json:"chose"`
	Why   string `json:"why"`
}
type factReview struct {
	Name    string `json:"name"`
	Verdict string `json:"verdict"`
}
type factCost struct {
	Tokens  float64 `json:"tokens,omitempty"`
	Minutes float64 `json:"minutes,omitempty"`
}
type factLinks struct {
	PR     string `json:"pr,omitempty"`
	Branch string `json:"branch,omitempty"`
}
type factFenced struct {
	Heading string `json:"heading"`
	Lines   int    `json:"lines"` // lines after that heading that are outside what the owner approves
}
type factTicket struct {
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Hash      string           `json:"hash"`
	State     string           `json:"state,omitempty"`
	Why       string           `json:"why"`
	Place     string           `json:"place"`
	Idea      factIdea         `json:"idea"`
	Design    list[factPart]   `json:"design"`
	Extra     list[factPart]   `json:"extra"`    // Acceptance criteria and Test plan, whole (f0437 step 6)
	Comments  int              `json:"comments"` // template comments the engine dropped
	Fenced    list[factFenced] `json:"fenced"`   // sections the contract ends at a heading inside a code block (review F6)
	Guesses   list[factGuess]  `json:"guesses"`
	Reviews   list[factReview] `json:"reviews"`
	Cost      *factCost        `json:"cost,omitempty"`
	Links     factLinks        `json:"links"`
	Explainer *explainer.View  `json:"explainer,omitempty"`
}
type factRaft struct {
	ID      string                   `json:"id"`
	Title   string                   `json:"title"`
	Single  bool                     `json:"single"`
	Themes  list[string]             `json:"themes"`
	Staged  *stageproof.StagedStatus `json:"staged,omitempty"`
	Tickets list[factTicket]         `json:"tickets"`
}
type factTheme struct {
	ID      string         `json:"id"`
	Project string         `json:"project"`
	Title   string         `json:"title"`
	Purpose string         `json:"purpose"`
	Rafts   list[factRaft] `json:"rafts"`
}
type factQuestionOption struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Cost  string `json:"cost"`
}
type factQuestionSection struct {
	Key     string                   `json:"key"`
	Heading string                   `json:"heading"`
	Prompt  string                   `json:"prompt"`
	Options list[factQuestionOption] `json:"options"`
	Answer  string                   `json:"answer,omitempty"`
}
type factQuestion struct {
	ID        string                    `json:"id"`
	Title     string                    `json:"title"`
	Project   string                    `json:"project"`
	Tributary string                    `json:"tributary"`
	Source    string                    `json:"source"`
	Path      string                    `json:"path"`
	SHA256    string                    `json:"sha256"`
	Raw       string                    `json:"raw"`
	Sections  list[factQuestionSection] `json:"sections"`
	Answered  bool                      `json:"answered"`
}
type facts struct {
	Version   int                `json:"version"`
	At        float64            `json:"at"`
	Run       string             `json:"run"`
	Scope     string             `json:"scope"`
	Themes    list[factTheme]    `json:"themes"`
	Questions list[factQuestion] `json:"questions"`
	Projects  list[string]       `json:"projects"`
}

// approvalsView is the whole of /api/approvals: the facts, or why there are none. It never holds a path.
type approvalsView struct {
	State string `json:"state"` // ok, absent or unreadable
	Why   string `json:"why,omitempty"`
	Facts *facts `json:"facts"`
}

const absentWhy = "No approval facts have been written yet. Run zn approve --queue in a terminal; this page updates by itself."

func unreadable(why string) approvalsView { return approvalsView{State: "unreadable", Why: why} }

// readFacts reads the facts file: a regular file of its own (never a link), at most maxFacts, version 1 or 2 (1 was made by an older engine and its texts are clipped), with a themes list.
func (h *Handler) readFacts() (approvalsView, string) {
	if h.FactsPath == "" {
		return approvalsView{State: "absent", Why: absentWhy}, ""
	}
	if _, err := os.Lstat(h.FactsPath); os.IsNotExist(err) {
		return approvalsView{State: "absent", Why: absentWhy}, ""
	}
	f, err := os.OpenFile(h.FactsPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return unreadable("the approval facts file cannot be opened (a link or no permission); run zn approve --queue again"), ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return unreadable("the approval facts are not a regular file; run zn approve --queue again"), ""
	}
	if st.Size() > maxFacts {
		return unreadable(fmt.Sprintf("the approval facts are over %d MiB; run zn approve --queue again", maxFacts>>20)), ""
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFacts+1))
	if err != nil || len(b) > maxFacts {
		return unreadable("the approval facts cannot be read; run zn approve --queue again"), ""
	}
	var raw struct {
		Version int              `json:"version"`
		Themes  *json.RawMessage `json:"themes"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return unreadable("the approval facts are not valid JSON; run zn approve --queue again"), ""
	}
	if raw.Version != 1 && raw.Version != 2 {
		return unreadable(fmt.Sprintf("the approval facts are version %d and this daemon reads versions 1 and 2; update zn (and restart this daemon) and run zn approve --queue again", raw.Version)), ""
	}
	if raw.Themes == nil {
		return unreadable("the approval facts have no themes list; run zn approve --queue again"), ""
	}
	var fs facts
	if err := json.Unmarshal(b, &fs); err != nil {
		return unreadable("the approval facts have an unexpected shape; run zn approve --queue again"), ""
	}
	for ti := range fs.Themes {
		for ri := range fs.Themes[ti].Rafts {
			for ki := range fs.Themes[ti].Rafts[ri].Tickets {
				tk := &fs.Themes[ti].Rafts[ri].Tickets[ki]
				if tk.Explainer == nil || !tk.Explainer.Valid {
					continue
				}
				cleanBefore, bErr := explainer.SanitizeSVG(tk.Explainer.BeforeSVG)
				cleanAfter, aErr := explainer.SanitizeSVG(tk.Explainer.AfterSVG)
				if bErr != nil || aErr != nil {
					tk.Explainer = &explainer.View{
						Valid:    false,
						Problems: []string{"explainer SVG rejected by daemon sanitizer"},
					}
					continue
				}
				tk.Explainer.BeforeSVG = cleanBefore
				tk.Explainer.AfterSVG = cleanAfter
			}
		}
	}
	return approvalsView{State: "ok", Facts: &fs}, tagOf(b)
}

type scopedFactsCache struct {
	mu      sync.Mutex
	path    string
	mtimeNs int64
	size    int64
	scoped  bool
}

var scopedCache scopedFactsCache

// hasScopedFacts reports whether h.FactsPath exists on disk and carries a non-empty scope
// (written by `./zn approve <scope> --queue`), cached by file mtime+size so warm unscoped
// /api/approvals hits do one stat and zero JSON parses.
func (h *Handler) hasScopedFacts() bool {
	if h.FactsPath == "" {
		return false
	}
	st, err := os.Lstat(h.FactsPath)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > maxFacts {
		return false
	}
	mtimeNs := st.ModTime().UnixNano()
	size := st.Size()
	scopedCache.mu.Lock()
	if scopedCache.path == h.FactsPath && scopedCache.mtimeNs == mtimeNs && scopedCache.size == size {
		res := scopedCache.scoped
		scopedCache.mu.Unlock()
		return res
	}
	scopedCache.mu.Unlock()

	view, _ := h.readFacts()
	scoped := view.State == "ok" && view.Facts != nil && view.Facts.Scope != ""

	scopedCache.mu.Lock()
	scopedCache.path = h.FactsPath
	scopedCache.mtimeNs = mtimeNs
	scopedCache.size = size
	scopedCache.scoped = scoped
	scopedCache.mu.Unlock()
	return scoped
}

// approvals answers GET /api/approvals. It reads and reports; nothing here accepts input.
func (h *Handler) approvals(w http.ResponseWriter, r *http.Request) {
	if h.Index != nil && !h.QueueExplicit && !h.hasScopedFacts() {
		if gz, ok := h.Index.(GzipIndexProvider); ok {
			resp, state, found := gz.ApprovalsEncodedFast()
			if state != "" {
				w.Header().Set("X-Zn-Index-State", state)
			}
			if state == "absent" {
				serveFacts(w, r, approvalsView{State: "absent", Why: absentWhy}, "")
				return
			}
			if found {
				servePreEncodedGzip(w, r, "application/json", resp)
				return
			}
		} else if fast, ok := h.Index.(FastIndexProvider); ok {
			body, tag, state, found := fast.ApprovalsJSONFast()
			if state != "" {
				w.Header().Set("X-Zn-Index-State", state)
			}
			if state == "absent" {
				serveFacts(w, r, approvalsView{State: "absent", Why: absentWhy}, "")
				return
			}
			if found {
				servePreEncoded(w, r, body, tag)
				return
			}
		} else if body, tag, ok := h.Index.ApprovalsJSON(r.Context()); ok {
			servePreEncoded(w, r, body, tag)
			return
		}
	}
	view, tag := h.readFacts()
	serveFacts(w, r, view, tag)
}

// WaitingItem is one item waiting for the owner (an approval or a blocking question).
type WaitingItem struct {
	Key   string
	ID    string
	Title string
	What  string
}

func hasControlChar(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// CollectWaiting reads approvalsPath and themesPath and returns unique waiting items in order.
func CollectWaiting(approvalsPath, themesPath string) []WaitingItem {
	return CollectWaitingWithIndex(context.Background(), nil, approvalsPath, themesPath)
}

// CollectWaitingWithIndex reads waiting items from idx when available, falling back to approvalsPath and themesPath on disk.
func CollectWaitingWithIndex(ctx context.Context, idx IndexProvider, approvalsPath, themesPath string) []WaitingItem {
	var out []WaitingItem
	seen := map[string]bool{}
	var apView approvalsView
	if idx != nil {
		if body, _, ok := idx.ApprovalsJSON(ctx); ok {
			_ = json.Unmarshal(body, &apView)
		}
	}
	var diskView approvalsView
	if approvalsPath != "" {
		diskView, _ = (&Handler{FactsPath: approvalsPath}).readFacts()
	}
	if apView.State != "ok" || apView.Facts == nil {
		apView = diskView
	} else if diskView.State == "ok" && diskView.Facts != nil && len(diskView.Facts.Questions) > 0 {
		// Merge dispatch/disk questions that git-pure trackerindex cannot see.
		have := map[string]bool{}
		for _, q := range apView.Facts.Questions {
			have[q.ID+":"+q.Source+":"+q.Path] = true
		}
		for _, q := range diskView.Facts.Questions {
			k := q.ID + ":" + q.Source + ":" + q.Path
			if !have[k] {
				apView.Facts.Questions = append(apView.Facts.Questions, q)
				have[k] = true
			}
		}
	}
	if apView.State == "ok" && apView.Facts != nil {
		for _, th := range apView.Facts.Themes {
			for _, rf := range th.Rafts {
				for _, tk := range rf.Tickets {
					if tk.ID == "" || hasControlChar(tk.ID) {
						continue
					}
					hash := tk.Hash
					if hash == "" {
						hash = "-"
					} else if hasControlChar(hash) {
						continue
					}
					key := tk.ID + ":" + hash
					if seen[key] {
						continue
					}
					seen[key] = true
					what := tk.Why
					if what == "" {
						what = "waiting for approval"
					}
					out = append(out, WaitingItem{Key: key, ID: tk.ID, Title: tk.Title, What: what})
				}
			}
		}
		for _, q := range apView.Facts.Questions {
			if q.Answered || q.ID == "" || hasControlChar(q.ID) {
				continue
			}
			key := q.ID + ":question"
			if seen[key] {
				continue
			}
			seen[key] = true
			title := q.Title
			if title == "" {
				title = q.ID
			}
			out = append(out, WaitingItem{Key: key, ID: q.ID, Title: title, What: "waiting on you (questions.md)"})
		}
	}
	var thView themesView
	if idx != nil {
		if body, _, ok := idx.ThemesJSON(ctx); ok {
			_ = json.Unmarshal(body, &thView)
		}
	}
	if thView.State != "ok" || thView.Facts == nil {
		thView, _ = (&Handler{ThemesPath: themesPath}).readThemes()
	}
	if thView.State == "ok" && thView.Facts != nil {
		for _, th := range thView.Facts.Themes {
			for _, u := range th.Units {
				if u.Phase != "owner" || u.ID == "" || hasControlChar(u.ID) {
					continue
				}
				key := u.ID + ":question"
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, WaitingItem{Key: key, ID: u.ID, Title: u.Title, What: "waiting on you (questions.md)"})
			}
		}
	}
	return out
}
