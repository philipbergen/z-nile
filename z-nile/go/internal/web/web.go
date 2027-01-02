// Package web is the live daemon's HTTP face (f0437): the app page, the live state as JSON and a Server-Sent Events
// stream of the daemon's events. It reads a live.Core and changes nothing; the daemon owns the listener's lifetime.
// Only loopback is ever served, and only to a page the daemon itself served (Host and Origin checks, no CORS).
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"znile/internal/kzone"
	"znile/internal/live"
)

// csp is the policy of every answer. The mockup's own inline script and styles are why script-src and style-src keep
// 'unsafe-inline' in this step; the data layer is the external /live.js.
const csp = "default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'unsafe-inline' https://fonts.googleapis.com; " +
	"font-src https://fonts.gstatic.com; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

// DefaultHeartbeat is how often an idle event stream sends a comment, so a dead connection is noticed.
const DefaultHeartbeat = 15 * time.Second

// BusClaim is a read-only projection of a remote operational claim for /api/state merging.
type BusClaim struct {
	Unit     string
	Activity string
	Action   string
	Step     string
	Worker   string
	Since    float64
}

// BusWorker is a read-only projection of a remote operational worker for /api/state merging.
type BusWorker struct {
	ID        string
	CLI       string
	State     string
	Mode      string
	Account   string
	Started   float64
	Heard     float64
	LostSince float64
	Can       []string
	Holds     *BusClaim
}

// IndexProvider supplies pre-encoded hot tracker JSON views and remote operational state from RAM without executing external commands.
type IndexProvider interface {
	UnitsJSON(ctx context.Context) (body []byte, etag string, ok bool)
	ThemesJSON(ctx context.Context) (body []byte, etag string, ok bool)
	ApprovalsJSON(ctx context.Context) (body []byte, etag string, ok bool)
	ItemJSON(ctx context.Context, id string) (body []byte, etag string, ok bool)
	ExplainerHTML(ctx context.Context, id string) (body []byte, etag string, ok bool)
	BusClaims(ctx context.Context) []BusClaim
	BusWorkers(ctx context.Context) []BusWorker
}

// FastIndexProvider is an optional lock-free stale-while-revalidate interface implemented by the hot tracker index.
type FastIndexProvider interface {
	UnitsJSONFast() (body []byte, etag string, state string, ok bool)
	ThemesJSONFast() (body []byte, etag string, state string, ok bool)
	ApprovalsJSONFast() (body []byte, etag string, state string, ok bool)
	ItemJSONFast(id string) (body []byte, etag string, state string, ok bool)
	ExplainerHTMLFast(id string) (body []byte, etag string, state string, ok bool)
	StatsJSONFast() (body []byte, etag string, state string, ok bool)
}

// PreEncodedResponse holds pre-encoded plain and pre-gzipped HTTP response payloads alongside their distinct weak ETags.
type PreEncodedResponse struct {
	Body     []byte
	ETag     string
	GzipBody []byte
	GzipETag string
}

// GzipIndexProvider is an optional lock-free stale-while-revalidate interface supplying pre-gzipped payloads and distinct weak ETags.
type GzipIndexProvider interface {
	UnitsEncodedFast() (PreEncodedResponse, string, bool)
	ThemesEncodedFast() (PreEncodedResponse, string, bool)
	ApprovalsEncodedFast() (PreEncodedResponse, string, bool)
	ItemEncodedFast(id string) (PreEncodedResponse, string, bool)
	ExplainerEncodedFast(id string) (PreEncodedResponse, string, bool)
}

// Handler answers the app's three GET paths from a Core.
type Handler struct {
	Core           *live.Core
	Index          IndexProvider // optional hot in-memory tracker index; nil falls back to disk JSON files
	QueueExplicit  bool          // true only when an explicit scoped approval queue file was passed
	PagePath       string        // the app page, read from disk at each request; empty means none
	Fallback       string        // the page that answers when PagePath cannot be read (the main checkout's); empty means none
	Pages          Pages         // what may be served as the app
	Addr           string        // host:port the listener answers on; the Host and Origin checks are built from it
	Heartbeat      time.Duration // 0 means DefaultHeartbeat
	FactsPath      string        // the approval facts the engine wrote (<state>/approvals.json); empty means none
	ThemesPath     string        // the themes facts the board refresh wrote (<state>/themes.json); empty means none
	UnitsPath      string        // the units index the board refresh wrote (<state>/units.json); empty means none
	QueuePath      string        // the queue facts the board/work refresh wrote (<state>/queue.json); empty means none
	StatsPath      string        // the stats facts (<state>/stats.json); empty means none
	StatsViewsPath string        // the saved stats views (<state>/stats-views.json); empty means none
	DispatchDir    string        // the dispatch state directory for GET /api/trail/<id>
	Setup          SetupBackend  // optional backend answering /api/setup when an owner token is presented
	Actions        ActionRunner  // optional backend answering the audited owner POST routes (f0482)
	Talk           TalkRunner    // optional backend answering POST /api/talk (f0432)
	TalkLimit      *TalkLimiter  // optional sliding-window limiter for POST /api/talk
	BoardPath      string        // local board HTML path (<canonicalRepo>/.cache/board.html) for GET /board
	KzoneFunc      func(context.Context) *kzone.Status

	IdleTimeout  time.Duration // an idle keep-alive connection closes after it; 0 means 60 s
	MaxConns     int           // open connections; 0 means 64
	MaxStreams   int           // open event streams; 0 means 16
	WriteTimeout time.Duration // an event stream's write must finish within it; 0 means 10 s

	mu               sync.RWMutex
	open             atomic.Int64
	streams          atomic.Int64
	ownerMu          sync.RWMutex
	ownerToken       string
	talkMu           sync.Mutex
	statsMu          sync.Mutex
	statsMemo        statsFileMemo
	statsCachedKey   string
	statsCached      PreEncodedResponse
	statsEncodes     atomic.Int64
	statsGzipEncodes atomic.Int64
}

// StatsCacheStats returns the cumulative /api/stats JSON encode and gzip compression counts.
func (h *Handler) StatsCacheStats() (encodes, gzips int64) {
	return h.statsEncodes.Load(), h.statsGzipEncodes.Load()
}

// SetPage changes the page file the next request reads.
func (h *Handler) SetPage(path string) {
	h.mu.Lock()
	h.PagePath = path
	h.mu.Unlock()
}

// Open returns the number of requests being answered (an event stream counts until it ends).
func (h *Handler) Open() int { return int(h.open.Load()) }

// Listen opens a TCP listener on 127.0.0.1 only, on the port (0 picks a free one).
func Listen(port int) (net.Listener, error) {
	if port < 0 || port > 65535 {
		return nil, fmt.Errorf("port %d is not between 0 and 65535", port)
	}
	return net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

// Serve answers on ln until ctx ends, then closes the listener, ends every event stream and waits a moment for the
// rest. It sets Addr from the listener when Addr is empty.
func (h *Handler) Serve(ctx context.Context, ln net.Listener) error {
	if h.Addr == "" {
		h.Addr = ln.Addr().String()
	}
	idle := h.IdleTimeout
	if idle <= 0 {
		idle = 60 * time.Second
	}
	conns := h.MaxConns
	if conns <= 0 {
		conns = 64
	}
	ln = limitListener(ln, conns)
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: idle, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	done, fin := make(chan struct{}), make(chan struct{})
	go func() { // owner: Serve; ends when ctx ends or Serve returns, and Serve waits for it
		defer close(fin)
		select {
		case <-ctx.Done():
		case <-done:
		}
		sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if srv.Shutdown(sctx) != nil {
			srv.Close()
		}
	}()
	err := srv.Serve(ln)
	close(done)
	<-fin // every handler has ended (the context ended the event streams) before the daemon goes on
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// allowed reports whether a Host header names this listener.
func (h *Handler) allowed(host string) bool {
	_, port, err := net.SplitHostPort(h.Addr)
	if err != nil {
		return false
	}
	host = strings.ToLower(host)
	return host == "127.0.0.1:"+port || host == "localhost:"+port
}

func (h *Handler) refuse(w http.ResponseWriter, code int, why string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, why, code)
}

// ServeHTTP checks the request is a same-origin GET, then routes it.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.open.Add(1)
	defer h.open.Add(-1)
	hd := w.Header()
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("X-Frame-Options", "DENY")
	hd.Set("Content-Security-Policy", csp)
	if postOnlyRoutes[r.URL.Path] { // includes /api/ideas, /api/ideas/edit, /api/ideas/challenge
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			h.refuse(w, http.StatusMethodNotAllowed, "this route accepts POST only")
			return
		}
	} else if r.URL.Path != "/api/setup" && r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		h.refuse(w, http.StatusMethodNotAllowed, "this route answers GET only")
		return
	}
	if !h.allowed(r.Host) {
		h.refuse(w, http.StatusForbidden, "the app answers only to Host 127.0.0.1:PORT or localhost:PORT of its own port")
		return
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
		h.refuse(w, http.StatusForbidden, "the app answers only to a page it served itself (Sec-Fetch-Site "+site+")")
		return
	}
	if o := r.Header.Get("Origin"); o != "" {
		u := strings.ToLower(o)
		if !strings.HasPrefix(u, "http://") || !h.allowed(strings.TrimPrefix(u, "http://")) {
			h.refuse(w, http.StatusForbidden, "the app answers only to a page it served itself (Origin "+o+" is not it)")
			return
		}
	}
	if serve, ok := routes[r.URL.Path]; ok {
		serve(h, w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/item/") {
		h.item(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/explainer/") {
		h.explainer(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/trail/") {
		h.trail(w, r)
		return
	}
	http.NotFound(w, r)
}

// asset answers with an app file: the page (index.html) or a file beside it (live.js), from the page the daemon was told
// to serve, else from the fallback. A refusal says which rule failed, never where the file is.
func (h *Handler) asset(w http.ResponseWriter, name, ctype string) {
	h.mu.RLock()
	bases := []string{h.PagePath, h.Fallback}
	h.mu.RUnlock()
	// the page and its script come from one base folder: a base whose live.js is missing or refused is skipped whole, so a
	// worktree's page never runs the main checkout's script
	for _, base := range bases {
		if base == "" {
			continue
		}
		script := filepath.Join(filepath.Dir(base), "live.js")
		if _, err := h.Pages.Resolve(script, "live.js"); err != nil {
			continue
		}
		p := base
		if name != "index.html" {
			p = filepath.Join(filepath.Dir(base), name)
		}
		if b, err := h.Pages.Read(p, name); err == nil {
			w.Header().Set("Content-Type", ctype)
			w.Write(b)
			return
		}
	}
	h.refuse(w, http.StatusNotFound, "the app page is not available")
}

// holds is what a worker holds right now.
type holds struct {
	Unit     string  `json:"unit"`
	Activity string  `json:"activity"`
	Action   string  `json:"action,omitempty"`
	Step     string  `json:"step,omitempty"`
	Since    float64 `json:"since"`
}

// workerView is one worker as the page shows it: no host name, pid or session.
type workerView struct {
	ID        string   `json:"id"`
	CLI       string   `json:"cli"`
	State     string   `json:"state"` // idle, working or lost
	Mode      string   `json:"mode"`
	Account   string   `json:"account,omitempty"` // the owner's label for this terminal's AI account, when it set one
	Started   float64  `json:"started"`
	Heard     float64  `json:"heard"`
	LostSince float64  `json:"lost_since,omitempty"`
	Stop      bool     `json:"stop,omitempty"`
	Can       []string `json:"can"`
	Holds     *holds   `json:"holds"`
}

// claimView is one claim as the page shows it: the unit, the activity, who holds it, since when, and silence state.
type claimView struct {
	Unit      string  `json:"unit"`
	Activity  string  `json:"activity"`
	Step      string  `json:"step,omitempty"`
	Worker    string  `json:"worker"`
	Since     float64 `json:"since"`
	Silent    bool    `json:"silent,omitempty"`
	LostSince float64 `json:"lost_since,omitempty"`
}

// eventView is one event as the feed shows it; the host, the pid, the reason and the reference stay in the daemon.
type eventView struct {
	Seq      int64   `json:"seq"`
	At       float64 `json:"at"`
	Kind     string  `json:"kind"`
	Worker   string  `json:"worker,omitempty"`
	CLI      string  `json:"cli,omitempty"`
	Unit     string  `json:"unit,omitempty"`
	Activity string  `json:"activity,omitempty"`
	Action   string  `json:"action,omitempty"`
	Step     string  `json:"step,omitempty"`
	Outcome  string  `json:"outcome,omitempty"`
}

// stateView is the whole of /api/state.
type stateView struct {
	Seq         int64         `json:"seq"`
	Now         float64       `json:"now"`
	Paused      bool          `json:"paused,omitempty"`
	PausedUnits []string      `json:"paused_units,omitempty"`
	Workers     []workerView  `json:"workers"`
	Claims      []claimView   `json:"claims"`
	Kzone       *kzone.Status `json:"kzone,omitempty"`
}

func (h *Handler) state(w http.ResponseWriter, r *http.Request) {
	snap := h.Core.Snapshot()
	by := map[string]*live.Claim{}
	workerByID := map[string]*live.Worker{}
	seenClaims := map[string]bool{}
	seenWorkers := map[string]bool{}
	v := stateView{
		Seq:         snap.Seq,
		Now:         float64(time.Now().UnixMilli()) / 1000,
		Paused:      snap.Paused,
		PausedUnits: snap.PausedUnits,
		Workers:     []workerView{},
		Claims:      []claimView{},
	}
	for _, wk := range snap.Workers {
		workerByID[wk.ID] = wk
	}
	for _, c := range snap.Claims {
		by[c.Worker] = c
		seenClaims[c.Unit+"\x00"+c.Activity+"\x00"+c.Worker] = true
		cv := claimView{Unit: c.Unit, Activity: c.Activity, Step: c.Step, Worker: c.Worker, Since: c.Since}
		if wk := workerByID[c.Worker]; wk != nil && wk.State == "lost" {
			cv.Silent = true
			cv.LostSince = wk.LostSince
		}
		v.Claims = append(v.Claims, cv)
	}
	for _, wk := range snap.Workers {
		seenWorkers[wk.ID] = true
		wv := workerView{ID: wk.ID, CLI: wk.CLI, State: wk.State, Mode: wk.Mode, Account: wk.Account, Started: wk.Started,
			Heard: wk.Heard, LostSince: wk.LostSince, Stop: wk.Stop, Can: wk.Can}
		if wv.Can == nil {
			wv.Can = []string{}
		}
		if c := by[wk.ID]; c != nil {
			wv.Holds = &holds{Unit: c.Unit, Activity: c.Activity, Action: c.Action, Step: c.Step, Since: c.Since}
		}
		v.Workers = append(v.Workers, wv)
	}
	if h.Index != nil {
		ctx := r.Context()
		for _, bc := range h.Index.BusClaims(ctx) {
			k := bc.Unit + "\x00" + bc.Activity + "\x00" + bc.Worker
			if seenClaims[k] {
				continue
			}
			seenClaims[k] = true
			v.Claims = append(v.Claims, claimView{Unit: bc.Unit, Activity: bc.Activity, Step: bc.Step, Worker: bc.Worker, Since: bc.Since})
		}
		for _, bw := range h.Index.BusWorkers(ctx) {
			if seenWorkers[bw.ID] {
				continue
			}
			seenWorkers[bw.ID] = true
			can := bw.Can
			if can == nil {
				can = []string{}
			}
			wv := workerView{ID: bw.ID, CLI: bw.CLI, State: bw.State, Mode: bw.Mode, Account: bw.Account, Started: bw.Started,
				Heard: bw.Heard, LostSince: bw.LostSince, Can: can}
			if bw.Holds != nil {
				wv.Holds = &holds{Unit: bw.Holds.Unit, Activity: bw.Holds.Activity, Action: bw.Holds.Action, Step: bw.Holds.Step, Since: bw.Holds.Since}
			}
			v.Workers = append(v.Workers, wv)
		}
	}
	if h.KzoneFunc != nil {
		v.Kzone = h.KzoneFunc(r.Context())
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// helloEvent is the first SSE message sent on /api/events so tabs learn the daemon's build ID.
type helloEvent struct {
	Kind  string `json:"kind"`
	Seq   int64  `json:"seq"`
	Build string `json:"build"`
}

// events streams one message per daemon event after the connection opened, woken by the Core's own notification (the one
// `wait` and `events --follow` use), with a comment every heartbeat while nothing happens. The first message, kind
// "hello", carries the seq the stream starts after. At most MaxStreams streams are open; every write must finish within
// WriteTimeout, so a reader that stops reading is dropped (a server-wide write timeout would end the healthy streams too).
func (h *Handler) events(w http.ResponseWriter, r *http.Request) {
	limit := h.MaxStreams
	if limit <= 0 {
		limit = 16
	}
	if h.streams.Add(1) > int64(limit) {
		h.streams.Add(-1)
		h.refuse(w, http.StatusServiceUnavailable, fmt.Sprintf("too many event streams are open (the limit of %d); close another tab", limit))
		return
	}
	defer h.streams.Add(-1)
	fl, ok := w.(http.Flusher)
	if !ok {
		h.refuse(w, http.StatusInternalServerError, "this connection cannot stream")
		return
	}
	wt := h.WriteTimeout
	if wt <= 0 {
		wt = 10 * time.Second
	}
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	since := h.Core.Seq()
	rc.SetWriteDeadline(time.Now().Add(wt))
	helloBytes, err := json.Marshal(helloEvent{Kind: "hello", Seq: since, Build: BuildID})
	if err != nil {
		return
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", helloBytes); err != nil {
		return
	}
	fl.Flush()
	hb := h.Heartbeat
	if hb <= 0 {
		hb = DefaultHeartbeat
	}
	for {
		ctx, cancel := context.WithTimeout(r.Context(), hb)
		evs, err := h.Core.Next(ctx, since, "")
		cancel()
		if err != nil {
			if r.Context().Err() != nil {
				return
			}
			rc.SetWriteDeadline(time.Now().Add(wt))
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
			rc.SetWriteDeadline(time.Time{})
			continue
		}
		rc.SetWriteDeadline(time.Now().Add(wt))
		for _, e := range evs {
			b, err := json.Marshal(eventView{Seq: e.Seq, At: e.At, Kind: e.Kind, Worker: e.Worker, CLI: e.CLI, Unit: e.Unit,
				Activity: e.Activity, Action: e.Action, Step: e.Step, Outcome: e.Outcome})
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return
			}
			since = e.Seq
		}
		fl.Flush()
		rc.SetWriteDeadline(time.Time{})
	}
}
