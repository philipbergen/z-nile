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
	"time"

	"znile/internal/host"
	"znile/internal/live"
	"znile/internal/setup"
	"znile/internal/web"
)

// appd is the daemon's optional HTTP face (f0437): nothing listens until `serve --http` or the app op asks, and the
// listener serves 127.0.0.1 only. Its address is written to <state>/http for as long as it serves.
type appd struct {
	ctx           context.Context
	core          *live.Core
	dir           string // the state directory's real path
	root          string // the repository of the default state folder; empty for a named (test) folder, where any z-nile/app page may be named
	canonicalRepo string // canonical repository root for owner page validation and engine invocation
	named         bool   // true for a named (test) state folder; false for default <root>/.cache/live
	setupRoot     string // resolved repository root for setup (/api/setup), or empty when unnamed/unset
	appRoot       string // optional extracted app root carrying z-nile/app/{index.html,live.js}
	stderr        io.Writer

	mu     sync.Mutex
	h      *web.Handler
	engine *engineRunner
	addr   string
	wg     sync.WaitGroup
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

func (b daemonSetupBackend) Load() (setup.State, error) {
	ctx, cancel := context.WithTimeout(context.Background(), daemonScanBudget)
	defer cancel()
	return setup.LoadStateContext(ctx, b.root, b.liveDir, b.resolveLookup(ctx), b.lookPath, b.runner)
}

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
	pages := web.Pages{Root: a.root, ExtraRoot: a.appRoot}
	if page != "" {
		// the daemon decides what it serves, whoever asks and however the request was made; a refusal changes nothing
		if _, err := pages.Resolve(page, "index.html"); err != nil {
			return "", "", err
		}
	}
	canonical := a.isCanonicalPage(page)
	if r.Owner && !canonical {
		return "", "", &web.ErrPage{Why: "owner mode requires the canonical checkout app page, not a worktree or custom --page"}
	}
	addr, err := a.ensureLocked(r.Port, page, pages, canonical)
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
	addr, _, err := a.handleApp(live.Request{Port: port, Page: page, ExplicitPage: page != ""})
	return addr, err
}

func (a *appd) ensureLocked(port int, page string, pages web.Pages, canonical bool) (string, error) {
	if a.h != nil {
		if port != 0 && fmt.Sprint(port) != portOf(a.addr) {
			return "", fmt.Errorf("the app already serves on %s; stop the daemon to change its port", a.addr)
		}
		if page != "" {
			a.h.SetPage(page)
		}
		if !canonical {
			a.clearOwnerLocked()
		}
		return a.addr, nil
	}
	// the port of the last app is asked for first, so a tab left open finds its daemon again; only a request for the app
	// reads it, never the start of a daemon
	var ln net.Listener
	var err error
	if port == 0 {
		if last, e := strconv.Atoi(strings.TrimSpace(readFile(filepath.Join(a.dir, "http.last")))); e == nil && last > 0 && last < 65536 {
			ln, err = web.Listen(last)
		}
	}
	if ln == nil {
		if ln, err = web.Listen(port); err != nil {
			return "", fmt.Errorf("cannot listen on 127.0.0.1 port %d: %v", port, err)
		}
	}
	addr := ln.Addr().String()
	if err := writeAtomic(a.dir, "http", addr); err != nil {
		ln.Close()
		return "", fmt.Errorf("cannot write the app address: %v", err)
	}
	writeAtomic(a.dir, "http.last", portOf(addr)) // best effort: only the next request for the app uses it
	sroot := a.setupRoot
	if sroot == "" {
		sroot = a.canonRepo()
	}
	if repo := a.canonRepo(); repo != "" {
		a.engine = newEngineRunner(repo, a.dir, a.named)
	}
	h := &web.Handler{
		Core:       a.core,
		PagePath:   page,
		Addr:       addr,
		Pages:      pages,
		FactsPath:  filepath.Join(a.dir, "approvals.json"),
		ThemesPath: filepath.Join(a.dir, "themes.json"),
		UnitsPath:  filepath.Join(a.dir, "units.json"),
		Setup:      daemonSetupBackend{root: sroot, liveDir: a.dir},
		Actions:    a.engine,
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

// close clears in-memory owner credentials, waits for the listener to end, and removes the address file.
func (a *appd) close() {
	a.mu.Lock()
	a.clearOwnerLocked()
	a.mu.Unlock()
	a.wg.Wait()
	os.Remove(filepath.Join(a.dir, "http"))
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
