package gitx

import (
	"container/list"
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// sessionNativeCap bounds the number of cached nativeRepo entries kept per session.
const sessionNativeCap = 64

// sessionRepo wraps one cached *nativeRepo with its own mutex and LRU list element.
type sessionRepo struct {
	mu     sync.Mutex
	key    string
	repo   *nativeRepo
	closed bool
	elem   *list.Element
}

func (e *sessionRepo) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	e.closed = true
	if e.repo != nil {
		e.repo.closeFiles()
		e.repo = nil
	}
}

// sessionGit caches one LookGitInEnv lookup and its nativeGit check for a session.
type sessionGit struct {
	path   string
	native bool
}

// session is one command's Readers and cached discovery state, keyed by canonical folder, environment and Args (R17).
type session struct {
	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.Mutex
	ended     bool
	gen       uint64
	readers   map[string]*Reader
	dirs      map[string]string
	gits      map[string]sessionGit
	repos     map[string]*sessionRepo
	repoOrder *list.List
}

type sessionKey struct{}

func sessionFromCtx(ctx context.Context) *session {
	if ctx == nil || ctx.Err() != nil {
		return nil
	}
	s, ok := ctx.Value(sessionKey{}).(*session)
	if !ok {
		return nil
	}
	return s
}

// StartSession returns ctx carrying a session for one command, and the function that ends it: end closes every Reader
// the session made at once and is idempotent. When ctx already carries a session, ctx is returned unchanged with an
// end that does nothing, so a nested command shares its caller's Readers.
func StartSession(ctx context.Context) (context.Context, func()) {
	if _, ok := ctx.Value(sessionKey{}).(*session); ok {
		return ctx, func() {}
	}
	own, cancel := context.WithCancel(ctx)
	s := &session{
		ctx:       own,
		cancel:    cancel,
		readers:   map[string]*Reader{},
		dirs:      map[string]string{},
		gits:      map[string]sessionGit{},
		repos:     map[string]*sessionRepo{},
		repoOrder: list.New(),
	}
	s.ctx = context.WithValue(own, sessionKey{}, s)
	return context.WithValue(ctx, sessionKey{}, s), s.end
}

// pathFromEnv returns the last PATH value in env, defaulting to "/usr/bin:/bin" as LookGitInEnv does.
func pathFromEnv(env []string) string {
	pathVal := "/usr/bin:/bin"
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			pathVal = v
		}
	}
	return pathVal
}

func pathHasRelative(pathVal string) bool {
	if pathVal == "" {
		return false
	}
	for _, seg := range filepath.SplitList(pathVal) {
		if seg == "" || !filepath.IsAbs(seg) {
			return true
		}
	}
	return false
}

// sessionLookGit resolves git via LookGitInEnv and nativeGit, caching successes on ctx's session.
func sessionLookGit(ctx context.Context, dir string, env []string) (gitPath string, isNative bool, err error) {
	s := sessionFromCtx(ctx)
	if s == nil {
		p, e := LookGitInEnv(dir, env)
		if e != nil {
			return "", false, e
		}
		return p, nativeGit(p), nil
	}
	pathVal := pathFromEnv(env)
	var key string
	if !pathHasRelative(pathVal) {
		key = "\x00abs\x00" + pathVal
	} else {
		wd := ""
		if !filepath.IsAbs(dir) {
			w, werr := os.Getwd()
			if werr != nil {
				return "", false, werr
			}
			wd = w
		}
		key = wd + "\x00" + dir + "\x00" + pathVal
	}
	s.mu.Lock()
	if s.ended || s.ctx.Err() != nil {
		s.mu.Unlock()
		p, e := LookGitInEnv(dir, env)
		if e != nil {
			return "", false, e
		}
		return p, nativeGit(p), nil
	}
	if g, ok := s.gits[key]; ok {
		s.mu.Unlock()
		return g.path, g.native, nil
	}
	gen := s.gen
	s.mu.Unlock()

	p, e := LookGitInEnv(dir, env)
	if e != nil {
		return "", false, e
	}
	nat := nativeGit(p)
	s.mu.Lock()
	if !s.ended && s.ctx.Err() == nil && s.gen == gen {
		if s.gits == nil {
			s.gits = map[string]sessionGit{}
		}
		s.gits[key] = sessionGit{path: p, native: nat}
	}
	s.mu.Unlock()
	return p, nat, nil
}

// sessionCanonicalDir resolves dir to its canonical absolute path, caching successes on ctx's session.
func sessionCanonicalDir(ctx context.Context, dir string) (string, bool) {
	s := sessionFromCtx(ctx)
	if s == nil {
		return canonicalDir(dir)
	}
	var key string
	if filepath.IsAbs(dir) {
		key = "\x00abs\x00" + dir
	} else {
		wd, err := os.Getwd()
		if err != nil {
			return "", false
		}
		key = wd + "\x00" + dir
	}
	s.mu.Lock()
	if s.ended || s.ctx.Err() != nil {
		s.mu.Unlock()
		return canonicalDir(dir)
	}
	if real, ok := s.dirs[key]; ok {
		s.mu.Unlock()
		return real, true
	}
	gen := s.gen
	s.mu.Unlock()

	real, ok := canonicalDir(dir)
	if !ok {
		return "", false
	}
	s.mu.Lock()
	if !s.ended && s.ctx.Err() == nil && s.gen == gen {
		if s.dirs == nil {
			s.dirs = map[string]string{}
		}
		s.dirs[key] = real
	}
	s.mu.Unlock()
	return real, true
}

// acquireSessionRepo returns a *nativeRepo for (cwd, ceiling) and a release function that must be called when done.
// Inside an active session the repo is reused across calls under its own mutex and evicted LRU past sessionNativeCap.
func acquireSessionRepo(ctx context.Context, cwd, ceiling string) (*nativeRepo, func(), bool) {
	s := sessionFromCtx(ctx)
	if s == nil {
		r, ok := openNative(cwd, ceiling)
		if !ok {
			return nil, nil, false
		}
		return r, r.closeFiles, true
	}
	key := cwd + "\x00" + ceiling
	s.mu.Lock()
	if s.ended || s.ctx.Err() != nil {
		s.mu.Unlock()
		r, ok := openNative(cwd, ceiling)
		if !ok {
			return nil, nil, false
		}
		return r, r.closeFiles, true
	}
	if entry, ok := s.repos[key]; ok {
		if entry.elem != nil {
			s.repoOrder.MoveToFront(entry.elem)
		}
		s.mu.Unlock()
		entry.mu.Lock()
		if !entry.closed && entry.repo != nil {
			return entry.repo, entry.mu.Unlock, true
		}
		entry.mu.Unlock()
		// Entry was invalidated/closed concurrently; fall through to open fresh.
		s.mu.Lock()
	}
	gen := s.gen
	s.mu.Unlock()

	r, ok := openNative(cwd, ceiling)
	if !ok {
		return nil, nil, false
	}
	entry := &sessionRepo{key: key, repo: r}
	entry.mu.Lock()

	var evicted []*sessionRepo
	s.mu.Lock()
	if s.ended || s.ctx.Err() != nil || s.gen != gen {
		s.mu.Unlock()
		entry.mu.Unlock()
		return r, r.closeFiles, true
	}
	if s.repos == nil {
		s.repos = map[string]*sessionRepo{}
		s.repoOrder = list.New()
	}
	if old, ok := s.repos[key]; ok {
		if old.elem != nil {
			s.repoOrder.Remove(old.elem)
		}
		evicted = append(evicted, old)
	}
	entry.elem = s.repoOrder.PushFront(entry)
	s.repos[key] = entry
	for s.repoOrder.Len() > sessionNativeCap {
		back := s.repoOrder.Back()
		old := back.Value.(*sessionRepo)
		s.repoOrder.Remove(back)
		delete(s.repos, old.key)
		evicted = append(evicted, old)
	}
	s.mu.Unlock()

	for _, ev := range evicted {
		ev.close()
	}
	return r, entry.mu.Unlock, true
}

// sessionOpenNativeMeta returns a fresh *nativeRepo populated with cloned immutable discovery fields from the session
// cache (or newly opened and cached), so Reader keeps its own packFiles/trees and idle lifecycle.
func sessionOpenNativeMeta(ctx context.Context, cwd, ceiling string) (*nativeRepo, bool) {
	r, release, ok := acquireSessionRepo(ctx, cwd, ceiling)
	if !ok {
		return nil, false
	}
	defer release()
	return &nativeRepo{
		cwd:    r.cwd,
		top:    r.top,
		gitdir: r.gitdir,
		common: r.common,
		linked: r.linked,
		config: slices.Clone(r.config),
	}, true
}

// InvalidateSession clears ctx's session canonicalDir and nativeRepo caches and closes evicted pack handles while keeping Readers warm.
func InvalidateSession(ctx context.Context) {
	if ctx == nil {
		return
	}
	s, ok := ctx.Value(sessionKey{}).(*session)
	if !ok {
		return
	}
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.gen++
	s.dirs = map[string]string{}
	s.gits = map[string]sessionGit{}
	evicted := make([]*sessionRepo, 0, len(s.repos))
	for _, entry := range s.repos {
		evicted = append(evicted, entry)
	}
	s.repos = map[string]*sessionRepo{}
	s.repoOrder = list.New()
	s.mu.Unlock()

	for _, entry := range evicted {
		entry.close()
	}
}

// IsReadOnlyGitArgs reports whether args invokes a strictly allowlisted read-only git command after skipping leading -c pairs.
func IsReadOnlyGitArgs(args []string) bool {
	i := 0
	for i < len(args) && args[i] == "-c" {
		if i+1 >= len(args) {
			return false
		}
		k, _, hasEq := strings.Cut(args[i+1], "=")
		if !hasEq || k == "" {
			return false
		}
		i += 2
	}
	rest := args[i:]
	if len(rest) == 0 {
		return false
	}
	switch rest[0] {
	case "rev-parse", "cat-file", "ls-tree", "ls-files", "show", "show-ref", "for-each-ref",
		"check-ref-format", "diff", "diff-tree", "log", "merge-base", "rev-list", "status",
		"grep", "describe", "name-rev", "shortlog", "blame", "ls-remote":
		return true
	case "branch":
		return len(rest) == 2 && rest[1] == "--show-current"
	case "worktree":
		return len(rest) >= 2 && rest[1] == "list"
	case "remote":
		return len(rest) == 1 || (len(rest) == 2 && rest[1] == "-v") || (len(rest) >= 2 && rest[1] == "get-url")
	case "symbolic-ref":
		pos := 0
		for _, a := range rest[1:] {
			switch a {
			case "-q", "--quiet", "--short", "--no-recurse":
			default:
				if strings.HasPrefix(a, "-") {
					return false
				}
				pos++
			}
		}
		return pos == 1
	case "config":
		_, ok := configQuery(rest[1:])
		return ok
	default:
		return false
	}
}

// SessionReader returns the session's Reader for opts' folder, environment and Args, made on first use; nil without a
// session or after its end.
func SessionReader(ctx context.Context, opts ReaderOptions) *Reader {
	s, ok := ctx.Value(sessionKey{}).(*session)
	if !ok || ctx.Err() != nil {
		return nil
	}
	dir, ok := sessionCanonicalDir(ctx, opts.Dir)
	if !ok {
		return nil
	}
	key := dir + "\x00" + envKey(opts.Env) + "\x00" + strings.Join(opts.Args, "\x00")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended || s.ctx.Err() != nil {
		return nil
	}
	if r, ok := s.readers[key]; ok {
		return r
	}
	opts.Files = true // a session's Readers read the repository's files first (G18)
	if opts.Idle <= 0 {
		opts.Idle = sessionIdle
	}
	r := NewReader(s.ctx, opts)
	s.readers[key] = r
	return r
}

// end closes every Reader and cached nativeRepo at once and cancels the session's context; it is idempotent.
func (s *session) end() {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	s.gen++
	readers := make([]*Reader, 0, len(s.readers))
	for _, r := range s.readers {
		readers = append(readers, r)
	}
	repos := make([]*sessionRepo, 0, len(s.repos))
	for _, entry := range s.repos {
		repos = append(repos, entry)
	}
	s.readers = nil
	s.dirs = nil
	s.gits = nil
	s.repos = nil
	s.repoOrder = nil
	s.mu.Unlock()
	for _, entry := range repos {
		entry.close()
	}
	var wg sync.WaitGroup
	for _, r := range readers {
		wg.Add(1)
		go func(r *Reader) {
			defer wg.Done()
			_ = r.Close()
		}(r)
	}
	wg.Wait()
	s.cancel()
}

// envKey is an environment as os/exec passes it (nil is the process's own, a variable set twice counts as its last
// value), in one canonical order.
func envKey(env []string) string {
	if env == nil {
		env = osEnviron()
	}
	last := make(map[string]string, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		last[k] = kv
	}
	list := make([]string, 0, len(last))
	for _, kv := range last {
		list = append(list, kv)
	}
	sort.Strings(list)
	return strings.Join(list, "\x00")
}

// sessionIdle is how long a session's Reader keeps its git without a request (G28): the session's end closes it, so
// the timer only frees a long session's process; it outlasts the slowest pause between two reads of one command (a
// fetch and a push under a loaded suite took more than the Reader's 2 s default), so one command reads through one
// process.
const sessionIdle = 30 * time.Second

// probeTimeout bounds each run of the git program the native reader makes to learn about the program itself (`git
// var`, its build's own config files) and of the programs that give it exit statuses: a probe that runs past it is
// "cannot say" and is asked again on the next call (final-review-001 F6).
const probeTimeout = 10 * time.Second

// poolIdle is how long a pooled Reader's git lives without a request: long enough to serve one command's or one
// test's burst of reads, short enough that no idle child outlives it by much.
const poolIdle = 300 * time.Millisecond

// poolCapacity is how many pooled Readers the process keeps; the least recently used is closed first.
const poolCapacity = 64

// readerPool is the process's Readers for reads made outside any session (R17's key), each made with the process's
// own context and ended by its idle timer (R10).
type readerPool struct {
	mu      sync.Mutex
	readers map[string]*poolEntry
	order   *list.List
}

type poolEntry struct {
	key    string
	reader *Reader
	ino    uint64
	elem   *list.Element
}

var pool = &readerPool{readers: map[string]*poolEntry{}, order: list.New()}

// PoolReader returns the process's shared Reader for opts' folder, environment and Args, made on first use; nil when
// git is not a compiled program (a stand-in a test puts on PATH keeps one process per read) or the folder cannot be
// named. A folder removed and made again under the same name gets a new Reader.
func PoolReader(opts ReaderOptions) *Reader {
	env := opts.Env
	if env == nil {
		env = osEnviron()
	}
	gitPath, okGit := readGit(opts.Dir, env, lastValues(env), opts.Args)
	if !okGit {
		return nil
	}
	dir, ok := canonicalDir(opts.Dir)
	if !ok {
		return nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil
	}
	var ino uint64
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		ino = uint64(sys.Ino)
	}
	key := dir + "\x00" + envKey(opts.Env) + "\x00" + strings.Join(opts.Args, "\x00") + "\x00" + gitPath
	pool.mu.Lock()
	defer pool.mu.Unlock()
	if e, ok := pool.readers[key]; ok {
		if e.ino == ino {
			pool.order.MoveToFront(e.elem)
			return e.reader
		}
		pool.order.Remove(e.elem)
		delete(pool.readers, key)
		go e.reader.Close()
	}
	o := opts
	o.Idle = poolIdle
	o.Timeout = 30 * time.Second
	o.Files = true // the pool's Readers read the repository's files first (G18)
	e := &poolEntry{key: key, reader: NewReader(context.Background(), o), ino: ino}
	e.elem = pool.order.PushFront(e)
	pool.readers[key] = e
	for pool.order.Len() > poolCapacity {
		last := pool.order.Back()
		old := last.Value.(*poolEntry)
		pool.order.Remove(last)
		delete(pool.readers, old.key)
		go old.reader.Close()
	}
	return e.reader
}

// ReaderFor is the session's Reader when ctx carries a session, else the process's pooled one (nil when neither can
// serve).
func ReaderFor(ctx context.Context, opts ReaderOptions) *Reader {
	if _, ok := ctx.Value(sessionKey{}).(*session); ok {
		return SessionReader(ctx, opts)
	}
	if ctx.Err() != nil {
		return nil
	}
	return PoolReader(opts)
}
