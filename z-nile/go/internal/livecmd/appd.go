package livecmd

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"znile/internal/host"
	"znile/internal/kzone"
	"znile/internal/live"
	"znile/internal/setup"
	"znile/internal/web"
)

// appd is the daemon's optional HTTP face (f0437): nothing listens until `serve --http` or the app op asks, and the
// listener serves 127.0.0.1 only. Its address is written to <state>/http for as long as it serves.
type appd struct {
	ctx           context.Context
	core          *live.Core
	index         web.IndexProvider
	queueExplicit bool
	dir           string // the state directory's real path
	root          string // the repository of the default state folder; empty for a named (test) folder, where any z-nile/app page may be named
	canonicalRepo string // canonical repository root for owner page validation and engine invocation
	named         bool   // true for a named (test) state folder; false for the default state directory
	setupRoot     string // resolved repository root for setup (/api/setup), or empty when unnamed/unset
	appRoot       string // optional extracted app root carrying z-nile/app/{index.html,live.js}
	stderr        io.Writer

	mu           sync.Mutex
	h            *web.Handler
	engine       *engineRunner
	addr         string
	inheritedLn  net.Listener
	lnDupFD      int
	page         string
	explicitPage bool
	wg           sync.WaitGroup
	kzone        *kzoneCache
}

type kzoneCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	now     func() time.Time
	read    func(context.Context) kzone.Status
	fetched bool
	at      time.Time
	status  kzone.Status
}

func newKzoneCache(ttl time.Duration, now func() time.Time, read func(context.Context) kzone.Status) *kzoneCache {
	if now == nil {
		now = time.Now
	}
	return &kzoneCache{ttl: ttl, now: now, read: read}
}

func (c *kzoneCache) get(ctx context.Context) *kzone.Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.now()
	if !c.fetched || t.Sub(c.at) >= c.ttl {
		if ctx.Err() != nil {
			if !c.fetched || !c.status.Available {
				return nil
			}
			cp := c.status
			return &cp
		}
		st := c.read(ctx)
		if ctx.Err() != nil {
			if !c.fetched || !c.status.Available {
				return nil
			}
			cp := c.status
			return &cp
		}
		c.status = st
		c.at = t
		c.fetched = true
	}
	if !c.status.Available {
		return nil
	}
	cp := c.status
	return &cp
}

func (a *appd) kzoneStatus(ctx context.Context) *kzone.Status {
	a.mu.Lock()
	if a.kzone == nil {
		repo := a.canonRepo()
		a.kzone = newKzoneCache(5*time.Second, time.Now, func(rctx context.Context) kzone.Status {
			return kzone.Read(rctx, os.Environ(), repo)
		})
	}
	c := a.kzone
	a.mu.Unlock()
	rctx := a.ctx
	if rctx == nil {
		rctx = ctx
	}
	return c.get(rctx)
}

type daemonSetupBackend struct {
	root     string
	liveDir  string
	lookup   host.Lookup
	lookPath func(string) (string, error)
	runner   setup.CLIRunner
}

const daemonScanBudget = 3500 * time.Millisecond

func (b daemonSetupBackend) resolveLookup(ctx context.Context) host.Lookup {
	if b.lookup != nil {
		return b.lookup
	}
	return setup.GHLookup(ctx, nil)
}

// Load reads the current setup state for the daemon's repository root.
func (b daemonSetupBackend) Load() (setup.State, error) {
	ctx, cancel := context.WithTimeout(context.Background(), daemonScanBudget)
	defer cancel()
	return setup.LoadStateContext(ctx, b.root, b.liveDir, b.resolveLookup(ctx), b.lookPath, b.runner)
}

// Save applies a setup update for the daemon's repository root and returns the refreshed state.
func (b daemonSetupBackend) Save(upd setup.Update) (setup.State, error) {
	if b.root == "" {
		return setup.State{}, fmt.Errorf("cannot save setup without a repository root")
	}
	ctx, cancel := context.WithTimeout(context.Background(), daemonScanBudget)
	defer cancel()
	lookup := b.resolveLookup(ctx)
	cur, err := setup.LoadStateContext(ctx, b.root, b.liveDir, lookup, b.lookPath, b.runner)
	if err != nil {
		return setup.State{}, err
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), daemonScanBudget)
	defer cancel2()
	next, _, err := setup.ApplyContext(ctx2, b.root, b.liveDir, cur, upd, b.resolveLookup(ctx2))
	return next, err
}

// open returns the number of requests and event streams being answered.
func (a *appd) open() int {
	a.mu.Lock()
	h := a.h
	a.mu.Unlock()
	if h == nil {
		return 0
	}
	return h.Open()
}

func (a *appd) canonRepo() string {
	if a.canonicalRepo != "" {
		return a.canonicalRepo
	}
	return a.root
}

func (a *appd) isCanonicalPage(page string) bool {
	if page == "" {
		return true
	}
	rp, err := filepath.EvalSymlinks(page)
	if err != nil {
		return false
	}
	if repo := a.canonRepo(); repo != "" {
		if cr, err := filepath.EvalSymlinks(filepath.Join(repo, "z-nile", "app", "index.html")); err == nil && cr == rp {
			return true
		}
	}
	if a.appRoot != "" {
		if ar, err := filepath.EvalSymlinks(filepath.Join(a.appRoot, "z-nile", "app", "index.html")); err == nil && ar == rp {
			return true
		}
	}
	return false
}

func (a *appd) clearOwnerLocked() {
	if a.h != nil {
		a.h.ClearOwnerToken()
	}
	if a.engine != nil {
		a.engine.clearOwnerEnv()
	}
}

func (a *appd) pages() web.Pages {
	root := a.root
	if a.named {
		root = ""
	}
	return web.Pages{Root: root, ExtraRoot: a.appRoot}
}

// handleApp processes a full wire app request, enforcing canonical-page rules for owner mode, clearing the owner token
// on non-canonical swaps, preserving host-repo fallback across AppRoot refreshes, and minting an in-memory token for --owner.
func (a *appd) handleApp(r live.Request) (string, string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	page := r.Page
	if !r.ExplicitPage && a.appRoot != "" {
		// In a host repository (no in-repo z-nile/app/index.html), preserve this daemon's own extracted Fallback across
		// newer zn payload refreshes instead of rejecting a refreshed AppRoot path as a custom --page.
		repo := a.canonRepo()
		hasRepoPage := false
		if repo != "" {
			if st, err := os.Stat(filepath.Join(repo, "z-nile", "app", "index.html")); err == nil && st.Mode().IsRegular() {
				hasRepoPage = true
			}
		}
		if !hasRepoPage {
			fb := filepath.Join(a.appRoot, "z-nile", "app", "index.html")
			if st, err := os.Stat(fb); err == nil && st.Mode().IsRegular() {
				page = fb
			}
		}
	}
	pages := a.pages()
	if page != "" {
		// the daemon decides what it serves, whoever asks and however the request was made; a refusal changes nothing
		if _, err := pages.Resolve(page, "index.html"); err != nil {
			return "", "", err
		}
	}
	canonical := a.isCanonicalPage(page)
	if r.Owner && !canonical {
		if a.canonRepo() == "" {
			return "", "", &web.ErrPage{Why: "owner mode requires a daemon attached to the canonical repository root (no canonical repo attached; run zn live shutdown to restart)"}
		}
		return "", "", &web.ErrPage{Why: ownerCanonicalPageRefusal}
	}
	addr, err := a.ensureLocked(r.Port, page, pages, canonical, r.ExplicitPage)
	if err != nil {
		return "", "", err
	}
	if !r.Owner {
		return addr, "", nil
	}
	tok, err := a.h.IssueOwnerToken()
	if err != nil {
		return "", "", err
	}
	if a.engine != nil {
		a.engine.setOwnerEnv(r.OwnerHome, r.OwnerPath, r.OwnerEnv)
	}
	return addr, tok, nil
}

// ensure starts serving when it does not yet and returns the address. A running app keeps its port; asking for another
// one is refused, and a new page path replaces the page it reads.
func (a *appd) ensure(port int, page string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	pages := a.pages()
	if page != "" {
		// the daemon decides what it serves, whoever asks and however the request was made; a refusal changes nothing
		if _, err := pages.Resolve(page, "index.html"); err != nil {
			return "", err
		}
	}
	return a.ensureLocked(port, page, pages, a.isCanonicalPage(page), page != "")
}

func (a *appd) ensureLocked(port int, page string, pages web.Pages, canonical, explicitPage bool) (string, error) {
	if a.h != nil {
		if port != 0 && fmt.Sprint(port) != portOf(a.addr) {
			return "", fmt.Errorf("the app already serves on %s; stop the daemon to change its port", a.addr)
		}
		if page != "" {
			if !canonical {
				a.clearOwnerLocked()
			}
			a.page = page
			a.explicitPage = explicitPage
			a.h.SetPage(page)
		}
		return a.addr, nil
	}
	// the port of the last app is asked for first, so a tab left open finds its daemon again; only a request for the app
	// reads it, never the start of a daemon
	var ln net.Listener
	var err error
	if a.inheritedLn != nil {
		cand := a.inheritedLn
		a.inheritedLn = nil
		if tcpLn, ok := cand.(*net.TCPListener); ok {
			if addr, ok := tcpLn.Addr().(*net.TCPAddr); ok && addr.IP.Equal(net.IPv4(127, 0, 0, 1)) && addr.Port > 0 && (port == 0 || addr.Port == port) {
				ln = tcpLn
			} else {
				_ = cand.Close()
			}
		} else {
			_ = cand.Close()
		}
	}
	if ln == nil && port == 0 {
		if last, e := strconv.Atoi(strings.TrimSpace(readFile(filepath.Join(a.dir, "http.last")))); e == nil && last > 0 && last < 65536 {
			ln, err = web.Listen(last)
		}
	}
	if ln == nil {
		if ln, err = web.Listen(port); err != nil {
			return "", fmt.Errorf("cannot listen on 127.0.0.1 port %d: %v", port, err)
		}
	}
	dupFD := -1
	if d, derr := dupListenerFD(ln); derr == nil && d >= 3 {
		dupFD = d
	}
	addr := ln.Addr().String()
	if err := writeAtomic(a.dir, "http", addr); err != nil {
		if dupFD >= 3 {
			_ = syscall.Close(dupFD)
		}
		ln.Close()
		return "", fmt.Errorf("cannot write the app address: %v", err)
	}
	a.lnDupFD = dupFD
	a.page = page
	a.explicitPage = explicitPage
	writeAtomic(a.dir, "http.last", portOf(addr)) // best effort: only the next request for the app uses it
	sroot := a.setupRoot
	if sroot == "" {
		sroot = a.canonRepo()
	}
	if a.engine == nil {
		a.engine = newEngineRunner(a.canonRepo(), a.dir, a.named, a.core)
	}
	var dispatchDir string
	if repo := a.canonRepo(); repo != "" {
		dispatchDir = filepath.Join(repo, ".cache", "dispatch")
	}
	h := &web.Handler{
		Core:           a.core,
		Index:          a.index,
		QueueExplicit:  a.queueExplicit,
		PagePath:       page,
		Addr:           addr,
		Pages:          pages,
		FactsPath:      filepath.Join(a.dir, "approvals.json"),
		ThemesPath:     filepath.Join(a.dir, "themes.json"),
		UnitsPath:      filepath.Join(a.dir, "units.json"),
		QueuePath:      filepath.Join(a.dir, "queue.json"),
		StatsPath:      filepath.Join(a.dir, "stats.json"),
		StatsViewsPath: filepath.Join(a.dir, "stats-views.json"),
		DispatchDir:    dispatchDir,
		Setup:          daemonSetupBackend{root: sroot, liveDir: a.dir},
		Actions:        a.engine,
		Talk:           a.engine,
		KzoneFunc:      a.kzoneStatus,
	}
	if repo := a.canonRepo(); repo != "" {
		h.BoardPath = filepath.Join(repo, ".cache", "board.html")
	}
	if a.root != "" {
		fb := filepath.Join(a.root, "z-nile", "app", "index.html")
		if _, statErr := os.Stat(fb); statErr != nil && a.appRoot != "" {
			fb = filepath.Join(a.appRoot, "z-nile", "app", "index.html")
		}
		h.Fallback = fb
	} else if a.appRoot != "" {
		h.Fallback = filepath.Join(a.appRoot, "z-nile", "app", "index.html")
	}
	a.h, a.addr = h, addr
	a.wg.Add(1)
	go func() { // owner: appd; ends when the daemon's context ends
		defer a.wg.Done()
		if err := h.Serve(a.ctx, ln); err != nil {
			fmt.Fprintf(a.stderr, "znlive serve: the app stopped: %v\n", err)
		}
	}()
	fmt.Fprintf(a.stderr, "znlive serve: the app is on http://%s/\n", addr)
	return addr, nil
}

// snapshot returns the minimal HTTP state and duplicated listener FD to carry across syscall.Exec.
func (a *appd) snapshot() (appState, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.h == nil {
		return appState{}, -1
	}
	portInt, _ := strconv.Atoi(portOf(a.addr))
	pageForExec := a.page
	if a.appRoot != "" && !a.explicitPage && pageForExec != "" && isPathUnder(pageForExec, a.appRoot) {
		pageForExec = ""
	}
	if pageForExec != "" && (a.root != "" || a.appRoot != "") {
		if _, err := a.pages().Resolve(pageForExec, "index.html"); err != nil {
			pageForExec = ""
		}
	}
	fd := a.lnDupFD
	if fd < 3 {
		fd = -1
	}
	return appState{Serving: true, Port: portInt, Page: pageForExec}, fd
}

func isPathUnder(p, base string) bool {
	if rel, err := filepath.Rel(base, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return true
	}
	rp, err1 := filepath.EvalSymlinks(p)
	rb, err2 := filepath.EvalSymlinks(base)
	if err1 == nil && err2 == nil {
		if rel, err := filepath.Rel(rb, rp); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// closeKeep waits for the listener to end, clears owner state, and removes the address file unless keepHTTPFile is true.
func (a *appd) closeKeep(keepHTTPFile bool) {
	a.wg.Wait()
	a.mu.Lock()
	a.clearOwnerLocked()
	a.mu.Unlock()
	if !keepHTTPFile {
		os.Remove(filepath.Join(a.dir, "http"))
	}
}

// close waits for the listener to end (the daemon's context has ended), clears owner state, and removes the address file.
func (a *appd) close() {
	a.closeKeep(false)
}

// closeInherited closes any unadopted inherited HTTP listener.
func (a *appd) closeInherited() {
	a.mu.Lock()
	ln := a.inheritedLn
	a.inheritedLn = nil
	a.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
}

// closeDupFD closes the duplicated listener FD if open.
func (a *appd) closeDupFD() {
	a.mu.Lock()
	fd := a.lnDupFD
	a.lnDupFD = -1
	a.mu.Unlock()
	if fd >= 3 {
		_ = syscall.Close(fd)
	}
}

// ownerToken mints or returns the session's in-memory owner setup token from the running HTTP handler.
func (a *appd) ownerToken() (string, error) {
	a.mu.Lock()
	h := a.h
	a.mu.Unlock()
	if h == nil {
		return "", fmt.Errorf("app HTTP handler is not running")
	}
	return h.IssueOwnerToken()
}

func readFile(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

func portOf(addr string) string {
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return addr[i+1:]
		}
	}
	return ""
}
