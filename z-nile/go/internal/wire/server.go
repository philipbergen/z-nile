// Package wire carries requests between znlive clients and the daemon over a Unix socket, one JSON line each way.
package wire

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"znile/internal/live"
	"znile/internal/web"
)

// ioTimeout bounds every read and write of a request and its reply, except a pool-exec's streamed output (a var so a
// test can shorten it).
var ioTimeout = 5 * time.Second

const (
	drainLimit  = 6 * time.Second // how long a stopping daemon waits for in-flight requests
	maxRequest  = 1 << 20
	defaultWait = 540
	maxWait     = 3600
)

// Server answers requests from a Core.
type Server struct {
	Core     *live.Core
	Dir      string // the state directory's real path; a request naming another is refused
	Build    string
	SockPath string
	PID      int
	Started  time.Time
	Repaired int
	Skipped  int
	// Shutdown ends the daemon; the shutdown op calls it after its reply.
	Shutdown func()
	// App starts serving the app on a TCP port (0: any) from the page file, or returns the address it already serves on.
	App func(port int, page string) (addr string, err error)
	// AppReq handles an app request with full request metadata (explicit page, owner flag, owner env), returning the
	// address and an optional freshly minted owner token. When nil, Server falls back to App and OwnerToken.
	AppReq func(live.Request) (addr string, token string, err error)
	// OwnerToken mints or returns the session's in-memory owner setup token for `zn app --owner`.
	OwnerToken func() (string, error)
	// ExtraOpen counts open connections of other kinds (the app's), so they keep the daemon from idling out.
	ExtraOpen func() int
	// PoolExec runs one pooled test command and streams stdout/stderr chunks until completion.
	PoolExec func(ctx context.Context, req live.PoolRequest, onStream func(stream string, data []byte) error) (live.Reply, error)
	// PoolStatus returns the current test worker pool metrics and live worker list.
	PoolStatus func() live.Reply
	// PoolDrain recycles matching idle test workers and returns the count drained.
	PoolDrain func(checkout, kind string) live.Reply
	// PoolChallengeDir, when set, is a folder only the daemon and the user's unjailed processes can write (next to the
	// daemon's socket, never inside a spec jail's .cache or TMPDIR). Before pool-exec or pool-drain runs anything, the
	// daemon names a fresh file there and goes on only once the caller has created it: a write-jailed caller cannot, so
	// it cannot leave its jail by asking the daemon to run a command (final-review-001 F2). The real daemon sets it;
	// empty turns the challenge off (a test's bare server).
	PoolChallengeDir string
	// IndexList serves the hot `index-list` RPC from RAM.
	IndexList func(ctx context.Context, r live.Request) live.Reply
	// IndexStatus serves the hot `index-status` RPC from RAM.
	IndexStatus func(ctx context.Context, r live.Request) live.Reply
	// IndexWork serves the hot `index-work` RPC from RAM.
	IndexWork func(ctx context.Context, r live.Request) live.Reply
	// IndexSnapshot serves the `index-snapshot` diagnostics RPC.
	IndexSnapshot func(ctx context.Context) live.Reply
	// BusSync triggers an immediate bounded state bus synchronization pass.
	BusSync func(ctx context.Context, channel string) live.Reply
	// IndexMeta returns optional index and bus metadata attached to the `status` reply.
	IndexMeta func() (indexInfo map[string]any, busInfo map[string]any)
	// TrainEnqueue joins the merge train and streams the owner's lines with send until the slot ends; ctx ends when the
	// owner hangs up. A refusal is one reply it sends itself. Nil: this daemon has no train.
	TrainEnqueue func(ctx context.Context, r live.Request, send func(any) error) error
	// TrainReport takes an owner's report to its slot.
	TrainReport func(r live.Request) live.Reply
	// TrainStatus is the train's snapshot.
	TrainStatus func(r live.Request) live.Reply
	// TrainCancel ends a raft's slot canceled.
	TrainCancel func(r live.Request) live.Reply

	open  atomic.Int64
	mu    sync.Mutex
	conns map[net.Conn]struct{}
	wg    sync.WaitGroup
}

// Open returns the number of open connections.
func (s *Server) Open() int {
	n := int(s.open.Load())
	if s.ExtraOpen != nil {
		n += s.ExtraOpen()
	}
	return n
}

// temporary reports an Accept error that a later Accept can get past: out of descriptors or buffers, an aborted
// connection, or a timeout.
func temporary(err error) bool {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	for _, e := range []error{syscall.EMFILE, syscall.ENFILE, syscall.ENOBUFS, syscall.ENOMEM, syscall.ECONNABORTED} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// Serve accepts connections until ctx ends. Then the listener closes first, waits and follows end (they watch ctx),
// and the requests already in flight finish, each bounded by its deadline, before Serve returns.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	s.conns = map[net.Conn]struct{}{}
	stopped := make(chan struct{})
	go func() { // owner: Serve; ends when ctx ends or Serve returns
		select {
		case <-ctx.Done():
		case <-stopped:
		}
		ln.Close()
	}()
	defer close(stopped)
	backoff := time.Duration(0)
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() == nil && temporary(err) {
				if backoff = min(max(backoff*2, 5*time.Millisecond), time.Second); backoff > 0 {
					select {
					case <-time.After(backoff):
					case <-ctx.Done():
					}
				}
				continue
			}
			s.drain()
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		backoff = 0
		s.mu.Lock()
		s.conns[c] = struct{}{}
		s.mu.Unlock()
		s.open.Add(1)
		s.wg.Add(1)
		go func() { // owner: Serve; ends when the connection closes
			defer s.wg.Done()
			defer s.open.Add(-1)
			defer func() { s.mu.Lock(); delete(s.conns, c); s.mu.Unlock() }()
			defer c.Close()
			s.handle(ctx, c)
		}()
	}
}

// drain waits for every handler; one that is still running after drainLimit has its connection closed.
func (s *Server) drain() {
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }() // owner: drain; ends when every handler has
	select {
	case <-done:
		return
	case <-time.After(drainLimit):
	}
	s.mu.Lock()
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	<-done
}

func send(c net.Conn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.SetWriteDeadline(time.Now().Add(ioTimeout))
	_, err = c.Write(append(b, '\n'))
	return err
}

// sendStream writes one line of a pool-exec's streamed output with no write deadline: a reader that pauses (a pager,
// a terminal in scroll-lock) blocks the run as a pipe would, instead of killing it. A client that hangs up still
// cancels the run through the connection's close, and the request's own limit bounds the rest (final-review-001 F5).
func sendStream(c net.Conn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.SetWriteDeadline(time.Time{})
	_, err = c.Write(append(b, '\n'))
	return err
}

// poolChallenge asks the caller to prove it can write outside a spec jail (PoolChallengeDir); it refuses and returns
// false when the caller cannot, hangs up, or takes longer than ioTimeout.
func (s *Server) poolChallenge(ctx context.Context, c net.Conn) bool {
	if s.PoolChallengeDir == "" {
		return true
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		s.refuse(c, "unavailable", "cannot make a challenge: "+err.Error())
		return false
	}
	path := filepath.Join(s.PoolChallengeDir, hex.EncodeToString(nonce[:]))
	if err := send(c, map[string]string{"challenge": path}); err != nil {
		return false
	}
	deadline := time.Now().Add(ioTimeout)
	wait := time.Millisecond
	for {
		if st, err := os.Lstat(path); err == nil {
			_ = os.Remove(path)
			sys, ok := st.Sys().(*syscall.Stat_t)
			if st.Mode().IsRegular() && ok && int(sys.Uid) == os.Getuid() {
				return true
			}
			s.refuse(c, "unavailable", "the challenge file is not a plain file of this user")
			return false
		}
		if time.Now().After(deadline) {
			s.refuse(c, "unavailable", "the caller did not answer the daemon's challenge: a write-jailed process may not run commands through the pool")
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(wait):
		}
		if wait < 20*time.Millisecond {
			wait *= 2
		}
	}
}

func (s *Server) refuse(c net.Conn, word, why string) {
	send(c, live.Reply{"ok": false, "refused": word, "why": why, "seq": s.Core.Seq()})
}

func (s *Server) handle(ctx context.Context, c net.Conn) {
	c.SetReadDeadline(time.Now().Add(ioTimeout))
	line, err := bufio.NewReaderSize(io.LimitReader(c, maxRequest+1), 1<<16).ReadBytes('\n')
	if len(line) > maxRequest {
		s.refuse(c, "usage", "the request is over 1 MB")
		c.SetReadDeadline(time.Now().Add(time.Second))
		io.Copy(io.Discard, io.LimitReader(c, 8<<20)) // let the client finish sending, so it can read the reply
		return
	}
	if err != nil {
		return
	}
	c.SetReadDeadline(time.Time{})
	var r live.Request
	if err := json.Unmarshal(line, &r); err != nil {
		s.refuse(c, "usage", "the request is not JSON")
		return
	}
	if r.Proto != live.Proto {
		s.refuse(c, "proto", "this daemon speaks protocol 1; the client another")
		return
	}
	if r.Dir != s.Dir {
		s.refuse(c, "dir", "this daemon serves "+s.Dir+", not "+r.Dir)
		return
	}
	// a client sends nothing more, so a read returning means it hung up
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	switch r.Op {
	case "train-enqueue":
		go func() { // owner: this handler; ends when the connection closes
			io.Copy(io.Discard, c)
			cancel()
		}()
	case "wait", "events":
		if rep := s.Core.Check(r); rep != nil {
			send(c, rep)
			return
		}
		if r.Op == "events" && r.Worker != "" {
			s.Core.Touch(r.Worker)
		}
		go func() { // owner: this handler; ends when the connection closes
			io.Copy(io.Discard, c)
			cancel()
		}()
	case "pool-exec", "pool-drain":
		go func() { // owner: this handler; ends when the connection closes
			io.Copy(io.Discard, c)
			cancel()
		}()
	}
	switch r.Op {
	case "wait":
		s.wait(cctx, c, r)
	case "events":
		s.events(cctx, c, r)
	case "pool-exec":
		s.poolExec(cctx, c, r)
	case "pool-status":
		if s.PoolStatus == nil {
			s.refuse(c, "unavailable", "this daemon has no test worker pool")
			return
		}
		rep := s.PoolStatus()
		if rep["seq"] == nil {
			rep["seq"] = s.Core.Seq()
		}
		send(c, rep)
	case "pool-drain":
		if s.PoolDrain == nil {
			s.refuse(c, "unavailable", "this daemon has no test worker pool")
			return
		}
		if !s.poolChallenge(cctx, c) {
			return
		}
		checkout, kind := "", r.Kind
		if r.Pool != nil {
			checkout = r.Pool.CheckoutRoot
			if r.Pool.Kind != "" {
				kind = r.Pool.Kind
			}
		}
		rep := s.PoolDrain(checkout, kind)
		if rep["seq"] == nil {
			rep["seq"] = s.Core.Seq()
		}
		send(c, rep)
	case "app":
		if rep := s.Core.Check(r); rep != nil {
			send(c, rep)
			return
		}
		var (
			addr string
			tok  string
			err  error
		)
		if s.AppReq != nil {
			addr, tok, err = s.AppReq(r)
		} else {
			if s.App == nil {
				s.refuse(c, "http", "this daemon cannot serve the app")
				return
			}
			addr, err = s.App(r.Port, r.Page)
			if err == nil && r.Owner {
				if s.OwnerToken == nil {
					s.refuse(c, "http", "this daemon cannot mint owner tokens")
					return
				}
				tok, err = s.OwnerToken()
			}
		}
		if web.IsPage(err) {
			s.refuse(c, "page", err.Error())
			return
		}
		if err != nil {
			s.refuse(c, "http", err.Error())
			return
		}
		url := "http://" + addr + "/"
		rep := live.Reply{"ok": true, "seq": s.Core.Seq(), "addr": addr, "url": url}
		if r.Owner {
			rep["url"] = url + "#t=" + tok
			rep["token"] = tok
		}
		send(c, rep)
	case "index-list":
		if s.IndexList == nil {
			s.refuse(c, "unavailable", "this daemon has no hot tracker index")
			return
		}
		rep := s.IndexList(cctx, r)
		if rep["seq"] == nil {
			rep["seq"] = s.Core.Seq()
		}
		send(c, rep)
	case "index-status":
		if s.IndexStatus == nil {
			s.refuse(c, "unavailable", "this daemon has no hot tracker index")
			return
		}
		rep := s.IndexStatus(cctx, r)
		if rep["seq"] == nil {
			rep["seq"] = s.Core.Seq()
		}
		send(c, rep)
	case "index-work":
		if s.IndexWork == nil {
			s.refuse(c, "unavailable", "this daemon has no hot tracker index")
			return
		}
		rep := s.IndexWork(cctx, r)
		if rep["seq"] == nil {
			rep["seq"] = s.Core.Seq()
		}
		send(c, rep)
	case "index-snapshot":
		if s.IndexSnapshot == nil {
			s.refuse(c, "unavailable", "this daemon has no hot tracker index")
			return
		}
		rep := s.IndexSnapshot(cctx)
		if rep["seq"] == nil {
			rep["seq"] = s.Core.Seq()
		}
		send(c, rep)
	case "bus-sync":
		if s.BusSync == nil {
			s.refuse(c, "unavailable", "this daemon has no operational state bus")
			return
		}
		rep := s.BusSync(cctx, r.Channel)
		if rep["seq"] == nil {
			rep["seq"] = s.Core.Seq()
		}
		send(c, rep)
	case "train-enqueue":
		if s.TrainEnqueue == nil {
			s.refuse(c, "unavailable", "this daemon has no merge train (a named state folder serves one only with --repo-root)")
			return
		}
		_ = s.TrainEnqueue(cctx, r, func(v any) error { return sendStream(c, v) })
	case "train-report", "train-status", "train-cancel":
		fn := map[string]func(live.Request) live.Reply{"train-report": s.TrainReport, "train-status": s.TrainStatus, "train-cancel": s.TrainCancel}[r.Op]
		if fn == nil {
			s.refuse(c, "unavailable", "this daemon has no merge train (a named state folder serves one only with --repo-root)")
			return
		}
		rep := fn(r)
		if rep["seq"] == nil {
			rep["seq"] = s.Core.Seq()
		}
		send(c, rep)
	case "shutdown":
		_ = send(c, live.Reply{"ok": true, "seq": s.Core.Seq()}) // shut down even if nobody hears the answer
		if s.Shutdown != nil {
			s.Shutdown()
		}
	default:
		rep := s.Core.Do(r)
		if r.Op == "status" && rep.OK() {
			rep["pid"], rep["build"], rep["proto"] = s.PID, s.Build, live.Proto
			rep["uptime"] = time.Since(s.Started).Seconds()
			rep["dir"], rep["socket"] = s.Dir, s.SockPath
			rep["repaired"], rep["skipped"] = s.Repaired, s.Skipped
			if s.IndexMeta != nil {
				idxInfo, busInfo := s.IndexMeta()
				if idxInfo != nil {
					rep["index"] = idxInfo
				}
				if busInfo != nil {
					rep["bus"] = busInfo
				}
			}
		}
		if err := send(c, rep); err != nil {
			return // the client went away; the op is done and every op can be repeated
		}
	}
}

func timeout(r live.Request) time.Duration {
	t := r.Timeout
	if t <= 0 {
		t = defaultWait
	}
	if t > maxWait {
		t = maxWait
	}
	return time.Duration(t * float64(time.Second))
}

// poolTimeout is a pool-exec's limit: the caller's --timeout as it is, or none (0) when it sends none. The caller's own
// limit is the one that matters (its ZN_BOUNDED_DEADLINE), and a run whose caller hangs up is stopped by the hang-up
// (final-review-001 F6).
func poolTimeout(r live.Request) time.Duration {
	if r.Timeout <= 0 {
		return 0
	}
	return time.Duration(r.Timeout * float64(time.Second))
}

func (s *Server) poolExec(ctx context.Context, c net.Conn, r live.Request) {
	if s.PoolExec == nil {
		s.refuse(c, "unavailable", "this daemon has no test worker pool")
		return
	}
	if r.Pool == nil {
		s.refuse(c, "usage", "pool-exec requires a pool payload")
		return
	}
	if !s.poolChallenge(ctx, c) {
		return
	}
	// accepted: from here on the run may have started, so a client that loses the connection knows it must not run
	// the command again as if it never ran (final-review-001 F7)
	if err := send(c, map[string]bool{"accepted": true}); err != nil {
		return
	}
	pctx, cancel := ctx, context.CancelFunc(func() {})
	if d := poolTimeout(r); d > 0 {
		pctx, cancel = context.WithTimeout(ctx, d)
	}
	defer cancel()
	var writeMu sync.Mutex
	rep, err := s.PoolExec(pctx, *r.Pool, func(stream string, data []byte) error {
		if len(data) == 0 {
			return nil
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		return sendStream(c, map[string]string{
			"stream":   stream,
			"data_b64": base64.StdEncoding.EncodeToString(data),
		})
	})
	writeMu.Lock()
	defer writeMu.Unlock()
	if err != nil {
		s.refuse(c, "unavailable", err.Error())
		return
	}
	if rep == nil {
		s.refuse(c, "unavailable", "pool-exec returned no reply")
		return
	}
	if rep["seq"] == nil {
		rep["seq"] = s.Core.Seq()
	}
	_ = send(c, rep)
}

func (s *Server) wait(ctx context.Context, c net.Conn, r live.Request) {
	wctx, cancel := context.WithTimeout(ctx, timeout(r))
	defer cancel()
	send(c, s.Core.Wait(wctx, r.Worker, r.Since))
}

// events sends the events after since, one per line, then {"end":"done"}, or with follow streams until the timeout
// and ends with {"end":"timeout"}.
func (s *Server) events(ctx context.Context, c net.Conn, r live.Request) {
	since := int64(0)
	if r.Since != nil {
		since = *r.Since
	}
	if !r.Follow {
		for _, e := range s.Core.EventsSince(since, r.Kind) {
			if send(c, e) != nil {
				return
			}
		}
		send(c, map[string]string{"end": "done"})
		return
	}
	fctx, cancel := context.WithTimeout(ctx, timeout(r))
	defer cancel()
	for {
		evs, err := s.Core.Next(fctx, since, r.Kind)
		if err != nil {
			send(c, map[string]string{"end": "timeout"})
			return
		}
		for _, e := range evs {
			if send(c, e) != nil {
				return
			}
			since = e.Seq
		}
	}
}
