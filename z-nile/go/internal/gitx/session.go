package gitx

import (
	"container/list"
	"context"
	"os"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// session is one command's Readers, keyed by canonical folder, environment and Args (R17).
type session struct {
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	ended   bool
	readers map[string]*Reader
}

type sessionKey struct{}

// StartSession returns ctx carrying a session for one command, and the function that ends it: end closes every Reader
// the session made at once and is idempotent. When ctx already carries a session, ctx is returned unchanged with an
// end that does nothing, so a nested command shares its caller's Readers.
func StartSession(ctx context.Context) (context.Context, func()) {
	if _, ok := ctx.Value(sessionKey{}).(*session); ok {
		return ctx, func() {}
	}
	own, cancel := context.WithCancel(ctx)
	s := &session{ctx: own, cancel: cancel, readers: map[string]*Reader{}}
	return context.WithValue(ctx, sessionKey{}, s), s.end
}

// SessionReader returns the session's Reader for opts' folder, environment and Args, made on first use; nil without a
// session or after its end.
func SessionReader(ctx context.Context, opts ReaderOptions) *Reader {
	s, ok := ctx.Value(sessionKey{}).(*session)
	if !ok || ctx.Err() != nil {
		return nil
	}
	dir, ok := canonicalDir(opts.Dir)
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

// end closes every Reader at once and cancels the session's context; it is idempotent.
func (s *session) end() {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	readers := make([]*Reader, 0, len(s.readers))
	for _, r := range s.readers {
		readers = append(readers, r)
	}
	s.readers = nil
	s.mu.Unlock()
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
