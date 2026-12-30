package gitx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// ReaderOptions says how a Reader runs git: exactly as one read of the same caller would, one process per read.
type ReaderOptions struct {
	Dir     string        // the folder git runs in (cmd.Dir); "" for the current folder
	Env     []string      // the process environment; nil means os.Environ(). git is found on its PATH (LookGitInEnv)
	Args    []string      // global options placed before "cat-file" (for example host's read pins); never a subcommand
	Timeout time.Duration // the bound of one request; 0 means 30 s
	Idle    time.Duration // the batch process ends after this long without a request; 0 means 2 s
	// Files lets the Reader answer from the repository's own files first, when Native can be sure of cat-file's answer
	// (f0643 G18), starting no process for those reads; false sends every read to cat-file. Sessions, the pool and
	// host's Readers set it.
	Files bool
}

// Object is one object as git stores it.
type Object struct {
	OID  string
	Type string // "blob", "tree", "commit" or "tag"
	Data []byte // the raw content, as `git cat-file <type> <oid>` prints it
}

// TreeEntry is one entry of a tree, as `git ls-tree -z` prints it.
type TreeEntry struct {
	Mode, Type, OID string
	Path            string // the entry's name; for Walk, its slash path from the tree's top
}

// Reader serves reads of one repository through one long-lived `git cat-file --batch-command` process. It is safe for
// concurrent use; requests run one at a time.
type Reader struct {
	ctx  context.Context
	opts ReaderOptions

	starts atomic.Int64

	mu                sync.Mutex
	closed            bool
	fallback          bool // the first batch process could not serve its first request: one process per read (R9)
	batches           int  // batch processes started
	hexLen            int  // the repository's object name width, 0 until a header says it
	proc              *batchProc
	idle              *time.Timer
	idleGen           uint64
	nativeRepo        *nativeRepo
	nativeConfigStamp fileStamp
	nativeHeadStamp   fileStamp
	nativeCommonStamp fileStamp
	nativeTried       bool
}

// batchProc is one running `git cat-file --batch-command`.
type batchProc struct {
	cmd      *exec.Cmd
	cancel   context.CancelFunc
	stdin    io.WriteCloser
	out      *bufio.Reader
	stderr   *tailBuffer
	answered bool
	timedOut atomic.Bool
}

// tailBuffer keeps the last 4 KiB written to it; it drains a process's standard error.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

const tailMax = 4 << 10

// Write keeps the last tailMax bytes written and always takes all of p, so a chatty git never blocks on its pipe.
func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > tailMax {
		b.buf = append([]byte(nil), b.buf[len(b.buf)-tailMax:]...)
	}
	return len(p), nil
}

// firstLine is the first non-empty line of what was kept.
func (b *tailBuffer) firstLine() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, line := range strings.Split(string(b.buf), "\n") {
		if s := strings.TrimSpace(line); s != "" {
			return s
		}
	}
	return ""
}

// errNotServed marks a first batch process that ended before it answered its first request (R9).
var errNotServed = errors.New("the batch process ended before it answered")

// NewReader returns a Reader that starts nothing until its first request (R1). ctx bounds every process it starts.
func NewReader(ctx context.Context, opts ReaderOptions) *Reader {
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.Idle <= 0 {
		opts.Idle = 2 * time.Second
	}
	return &Reader{ctx: ctx, opts: opts}
}

// Starts is how many git processes this Reader has started.
func (r *Reader) Starts() int { return int(r.starts.Load()) }

// emptyTreeSHA1 is git's empty tree in a SHA-1 repository; a SHA-256 repository answers it missing (R3).
const emptyTreeSHA1 = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// checkRev applies R2: whether rev names nothing, or why it is refused.
func checkRev(rev string) (none bool, refuse error) {
	if strings.ContainsAny(rev, "\r\n\x00") {
		return false, fmt.Errorf("gitx: reader: revision %q holds a newline or NUL", rev)
	}
	if strings.HasPrefix(rev, ":") {
		return false, fmt.Errorf("gitx: reader: revision %q reads the index", rev)
	}
	if rev == "" || strings.HasPrefix(rev, "-") {
		return true, nil
	}
	return false, nil
}

// isFullHex says whether s is all hexadecimal digits, 40 or 64 of them.
func isFullHex(s string) bool { return isHexOID(s) }

// Resolve names the object rev names, as `git rev-parse --verify --quiet <rev>` would; ok is false when it names none.
func (r *Reader) Resolve(rev string) (oid string, ok bool, err error) {
	if none, refuse := checkRev(rev); refuse != nil || none {
		return "", false, refuse
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if isFullHex(rev) {
		width, err := r.widthLocked()
		if err != nil {
			return "", false, err
		}
		if len(rev) != width {
			return "", false, nil
		}
		return strings.ToLower(rev), true, nil
	}
	h, err := r.infoLocked(rev)
	if err != nil || h.missing {
		return "", false, err
	}
	return h.oid, true, nil
}

// Info says whether the object rev names is in the repository, with its oid, type and size, as `git cat-file -e`,
// `-t` and `-s` would; ok is false when it is not.
func (r *Reader) Info(rev string) (oid, typ string, size int64, ok bool, err error) {
	if none, refuse := checkRev(rev); refuse != nil || none {
		return "", "", 0, false, refuse
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	h, err := r.infoLocked(rev)
	if err != nil || h.missing {
		return "", "", 0, false, err
	}
	return h.oid, h.typ, h.size, true, nil
}

// Read returns the object rev names; ok is false when it names none.
func (r *Reader) Read(rev string) (obj Object, ok bool, err error) {
	if none, refuse := checkRev(rev); refuse != nil || none {
		return Object{}, false, refuse
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.readLocked(rev)
}

// Tree lists the tree treeish names (a commit or tag is peeled to its tree), as `git ls-tree -z <treeish>`.
func (r *Reader) Tree(treeish string) (entries []TreeEntry, ok bool, err error) {
	if none, refuse := checkRev(treeish); refuse != nil || none {
		return nil, false, refuse
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tree, ok, err := r.peelTreeLocked(treeish)
	if err != nil || !ok {
		return nil, false, err
	}
	raw, err := r.parseTree(tree)
	if err != nil {
		return nil, false, err
	}
	for _, e := range raw {
		entries = append(entries, lsTreeEntry(e, e.Name))
	}
	return entries, true, nil
}

// Walk lists the tree recursively, as `git ls-tree -r -z <treeish>`: blobs, links and gitlinks with their full paths.
func (r *Reader) Walk(treeish string) (entries []TreeEntry, ok bool, err error) {
	if none, refuse := checkRev(treeish); refuse != nil || none {
		return nil, false, refuse
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tree, ok, err := r.peelTreeLocked(treeish)
	if err != nil || !ok {
		return nil, false, err
	}
	var walk func(obj Object, prefix string) error
	walk = func(obj Object, prefix string) error {
		raw, err := r.parseTree(obj)
		if err != nil {
			return err
		}
		for _, e := range raw {
			path := joinTreePath(prefix, e.Name)
			if !e.isTree() {
				entries = append(entries, lsTreeEntry(e, path))
				continue
			}
			sub, ok, err := r.readLocked(e.OID)
			if err != nil {
				return err
			}
			if !ok || sub.Type != "tree" {
				return fmt.Errorf("gitx: git cat-file --batch-command: tree %s names %s, which is not a tree it holds", obj.OID, e.OID)
			}
			if err := walk(sub, path); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(tree, ""); err != nil {
		return nil, false, err
	}
	return entries, true, nil
}

// Close ends the batch process; it is idempotent, and a request after it is an error.
func (r *Reader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	r.stopIdleLocked()
	if r.nativeRepo != nil {
		r.nativeRepo.closeFiles()
		r.nativeRepo = nil
	}
	r.nativeTried = false
	if r.proc != nil {
		p := r.proc
		r.proc = nil
		p.end()
	}
	return nil
}

// lsTreeEntry prints a stored tree entry as ls-tree does: a six-digit mode and a type that follows it.
func lsTreeEntry(e treeEntry, path string) TreeEntry {
	mode := e.Mode
	for len(mode) < 6 {
		mode = "0" + mode
	}
	typ := "blob"
	switch {
	case e.isTree():
		typ = "tree"
	case mode == "160000":
		typ = "commit"
	}
	return TreeEntry{Mode: mode, Type: typ, OID: e.OID, Path: path}
}

// parseTree reads a tree object's entries; the hash width comes from its own oid.
func (r *Reader) parseTree(obj Object) ([]treeEntry, error) {
	raw, err := parseTreeObject(obj.Data, len(obj.OID))
	if err != nil {
		return nil, fmt.Errorf("gitx: git cat-file --batch-command: tree %s: %w", obj.OID, err)
	}
	return raw, nil
}

// peelTreeLocked reads the tree treeish names: a tree as it is, a commit or a tag peeled by its oid (so a
// `<rev>:<path>` treeish is never read as a longer path); ok is false when it names none or no tree.
func (r *Reader) peelTreeLocked(treeish string) (Object, bool, error) {
	obj, ok, err := r.readLocked(treeish)
	if err != nil || !ok {
		return Object{}, false, err
	}
	switch obj.Type {
	case "tree":
		return obj, true, nil
	case "commit", "tag":
		tree, ok, err := r.readLocked(obj.OID + "^{tree}")
		if err != nil || !ok || tree.Type != "tree" {
			return Object{}, false, err
		}
		return tree, true, nil
	}
	return Object{}, false, nil
}

// header is one answer line of cat-file.
type header struct {
	oid, typ string
	size     int64
	missing  bool
}

// parseHeader reads `<oid> <type> <size>` or `<rev> missing` / `<rev> ambiguous`.
func parseHeader(rev, line string) (header, error) {
	if line == rev+" missing" || line == rev+" ambiguous" {
		return header{missing: true}, nil
	}
	f := strings.Fields(line)
	if len(f) != 3 || !isHexOID(f[0]) {
		return header{}, fmt.Errorf("malformed header %q", line)
	}
	size, err := strconv.ParseInt(f[2], 10, 64)
	if err != nil || size < 0 {
		return header{}, fmt.Errorf("malformed header %q", line)
	}
	return header{oid: strings.ToLower(f[0]), typ: f[1], size: size}, nil
}

// widthLocked is the repository's object name width, learned from the first header or from one probe of the empty tree.
func (r *Reader) widthLocked() (int, error) {
	if r.hexLen != 0 {
		return r.hexLen, nil
	}
	h, err := r.infoLocked(emptyTreeSHA1)
	if err != nil {
		return 0, err
	}
	if h.missing {
		r.hexLen = 64
	}
	return r.hexLen, nil
}

func (r *Reader) learn(h header) {
	if r.hexLen == 0 && !h.missing {
		r.hexLen = len(h.oid)
	}
}

func (r *Reader) infoLocked(rev string) (header, error) {
	h, _, err := r.requestLocked("info", rev)
	if err == nil {
		r.learn(h)
	}
	return h, err
}

func (r *Reader) readLocked(rev string) (Object, bool, error) {
	h, data, err := r.requestLocked("contents", rev)
	if err != nil || h.missing {
		return Object{}, false, err
	}
	r.learn(h)
	return Object{OID: h.oid, Type: h.typ, Data: data}, true, nil
}

// nativeRepoLocked returns the retained *nativeRepo when its config, HEAD, and commondir stamps still match,
// re-opening on invalidation and failing closed (closing pack index handles) on any stamp error or mismatch.
func (r *Reader) nativeRepoLocked() *nativeRepo {
	invalidated := false
	if r.nativeRepo != nil {
		cfgSt, cfgOK := stampOf(filepath.Join(r.nativeRepo.common, "config"))
		headSt, headOK := stampOf(filepath.Join(r.nativeRepo.gitdir, "HEAD"))
		commonSt, commonOK := stampOf(filepath.Join(r.nativeRepo.gitdir, "commondir"))
		if cfgOK && headOK && commonOK &&
			cfgSt == r.nativeConfigStamp &&
			headSt == r.nativeHeadStamp &&
			commonSt == r.nativeCommonStamp {
			return r.nativeRepo
		}
		InvalidateSession(r.ctx)
		invalidated = true
		r.nativeRepo.closeFiles()
		r.nativeRepo = nil
		r.nativeTried = false
	}
	if r.nativeTried {
		return nil
	}
	r.nativeTried = true
	env := r.opts.Env
	if env == nil {
		env = osEnviron()
	}
	vars := lastValues(env)
	if !nativeEnvOK(vars) {
		return nil
	}
	pairs, rest := splitConfigPairs(r.opts.Args)
	if len(rest) != 0 || len(r.opts.Args) > 0 && pairs == nil {
		return nil
	}
	for _, p := range pairs {
		if !nativeSafeKey(p) {
			return nil
		}
	}
	if _, ok := readGit(r.opts.Dir, env, vars, r.opts.Args); !ok {
		return nil
	}
	cwd, ok := sessionCanonicalDir(r.ctx, r.opts.Dir)
	if !ok {
		return nil
	}
	ceiling, ok := ceilingOfCtx(r.ctx, cwd, vars)
	if !ok {
		return nil
	}
	var repo *nativeRepo
	if invalidated {
		repo, ok = openNative(cwd, ceiling)
	} else {
		repo, ok = sessionOpenNativeMeta(r.ctx, cwd, ceiling)
	}
	if !ok {
		return nil
	}
	cfgSt, cfgOK := stampOf(filepath.Join(repo.common, "config"))
	headSt, headOK := stampOf(filepath.Join(repo.gitdir, "HEAD"))
	commonSt, commonOK := stampOf(filepath.Join(repo.gitdir, "commondir"))
	if !cfgOK || !headOK || !commonOK {
		repo.closeFiles()
		return nil
	}
	r.nativeRepo = repo
	r.nativeConfigStamp = cfgSt
	r.nativeHeadStamp = headSt
	r.nativeCommonStamp = commonSt
	return repo
}

// nativeLocked answers a request from the repository's own object files when Native can be sure of cat-file's answer
// (f0643) and its options allow it (Files): a real git under an environment Native reads, no -c pair it does not know, a work tree Native opens, and an
// object that lies whole (loose, or undeltified in a pack). ok is false otherwise, and the batch process answers.
func (r *Reader) nativeLocked(mode, rev string) (header, []byte, bool) {
	if !r.opts.Files {
		return header{}, nil, false
	}
	repo := r.nativeRepoLocked()
	if repo == nil {
		return header{}, nil, false
	}
	oid, missing, ok := repo.revObject(rev)
	if !ok {
		return header{}, nil, false
	}
	if missing {
		return header{missing: true}, nil, true
	}
	typ, size, data, ok := repo.objectSized(oid, mode == "contents")
	if !ok {
		return header{}, nil, false
	}
	return header{oid: oid, typ: typ, size: size}, data, true
}

// batchErr is the error shape of R8.
func batchErr(mode, what string, stderr string) error {
	if stderr != "" {
		return fmt.Errorf("gitx: git cat-file %s: %s: %s", mode, what, stderr)
	}
	return fmt.Errorf("gitx: git cat-file %s: %s", mode, what)
}

// requestLocked sends one request (mode "info" or "contents") and reads its answer.
func (r *Reader) requestLocked(mode, rev string) (header, []byte, error) {
	if r.closed {
		return header{}, nil, errors.New("gitx: git cat-file --batch-command: the reader is closed")
	}
	if err := r.ctx.Err(); err != nil {
		r.dropLocked()
		return header{}, nil, fmt.Errorf("gitx: git cat-file --batch-command: %w", err)
	}
	if h, data, ok := r.nativeLocked(mode, rev); ok {
		r.stopIdleLocked()
		r.armIdleLocked()
		return h, data, nil
	}
	r.stopIdleLocked()
	defer r.armIdleLocked()
	if r.fallback {
		return r.perCall(mode, rev)
	}
	if r.proc == nil {
		p, err := r.startLocked()
		if err != nil {
			return header{}, nil, err
		}
		r.proc = p
	}
	p := r.proc
	h, data, err := p.request(r.opts.Timeout, mode, rev)
	if err == nil {
		p.answered = true
		return h, data, nil
	}
	r.proc = nil
	first := !p.answered && r.batches == 1
	p.end()
	if errors.Is(err, errNotServed) && first && !p.timedOut.Load() && r.ctx.Err() == nil {
		r.fallback = true
		return r.perCall(mode, rev)
	}
	if ctxErr := r.ctx.Err(); ctxErr != nil {
		return header{}, nil, fmt.Errorf("gitx: git cat-file --batch-command: %w", ctxErr)
	}
	what := err.Error()
	if p.timedOut.Load() {
		what = fmt.Sprintf("no answer within %s", r.opts.Timeout)
	} else if ee := p.cmd.ProcessState; ee != nil && errors.Is(err, errNotServed) {
		what = ee.String()
	}
	return header{}, nil, batchErr("--batch-command", what, p.stderr.firstLine())
}

// dropLocked ends a process its context already ended and releases cached nativeRepo handles.
func (r *Reader) dropLocked() {
	r.stopIdleLocked()
	if r.proc != nil {
		p := r.proc
		r.proc = nil
		p.end()
	}
	if r.nativeRepo != nil {
		repo := r.nativeRepo
		r.nativeRepo = nil
		r.nativeTried = false
		repo.closeFiles()
	}
}

// gitCommand is the command git <Args...> <args...> as the Reader's caller would run it.
func (r *Reader) gitCommand(ctx context.Context, args ...string) (*exec.Cmd, error) {
	lookupEnv := r.opts.Env
	if lookupEnv == nil {
		lookupEnv = os.Environ()
	}
	gitPath, err := LookGitInEnv(r.opts.Dir, lookupEnv)
	if err != nil {
		return nil, fmt.Errorf("gitx: git cat-file: %w", err)
	}
	full := append(append([]string{}, r.opts.Args...), args...)
	if real, ok := readGit(r.opts.Dir, lookupEnv, lastValues(lookupEnv), full); ok {
		gitPath = real // the z-nile git wrapper runs this as ZN_REAL_GIT at once (readGit)
	}
	cmd := exec.CommandContext(ctx, gitPath, full...)
	cmd.Args[0] = "git"
	cmd.Dir = r.opts.Dir
	if r.opts.Env != nil {
		cmd.Env = r.opts.Env
	}
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}

// startLocked starts one batch process (R1).
func (r *Reader) startLocked() (*batchProc, error) {
	ctx, cancel := context.WithCancel(r.ctx)
	cmd, err := r.gitCommand(ctx, "cat-file", "--batch-command")
	if err != nil {
		cancel()
		return nil, err
	}
	p := &batchProc{cmd: cmd, cancel: cancel, stderr: &tailBuffer{}}
	cmd.Stderr = p.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, batchErr("--batch-command", err.Error(), "")
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, batchErr("--batch-command", err.Error(), "")
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, batchErr("--batch-command", err.Error(), "")
	}
	r.starts.Add(1)
	r.batches++
	p.stdin = stdin
	p.out = bufio.NewReaderSize(stdout, 64<<10)
	return p, nil
}

// request writes one line and reads its answer, bounded by timeout (R8).
func (p *batchProc) request(timeout time.Duration, mode, rev string) (header, []byte, error) {
	timer := time.AfterFunc(timeout, func() {
		p.timedOut.Store(true)
		p.cancel()
	})
	defer timer.Stop()
	if _, err := io.WriteString(p.stdin, mode+" "+rev+"\n"); err != nil {
		return header{}, nil, errNotServed
	}
	line, err := p.out.ReadString('\n')
	if err != nil {
		return header{}, nil, errNotServed
	}
	h, err := parseHeader(rev, strings.TrimSuffix(line, "\n"))
	if err != nil {
		return header{}, nil, err
	}
	if mode != "contents" || h.missing {
		return h, nil, nil
	}
	data := make([]byte, h.size)
	if _, err := io.ReadFull(p.out, data); err != nil {
		return header{}, nil, fmt.Errorf("short object %s: %v", h.oid, err)
	}
	if nl, err := p.out.ReadByte(); err != nil || nl != '\n' {
		return header{}, nil, fmt.Errorf("object %s is not newline-terminated", h.oid)
	}
	return h, data, nil
}

// end closes the process's input, gives it 2 s to finish, then cancels it, and waits (R10).
func (p *batchProc) end() {
	_ = p.stdin.Close()
	done := make(chan struct{})
	go func() {
		_ = p.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		p.cancel()
		<-done
	}
	p.cancel()
}

// stopIdleLocked disarms the idle timer.
func (r *Reader) stopIdleLocked() {
	r.idleGen++
	if r.idle != nil {
		r.idle.Stop()
		r.idle = nil
	}
}

// armIdleLocked ends the batch process and releases cached nativeRepo handles after Idle without a request (R10).
func (r *Reader) armIdleLocked() {
	if (r.proc == nil && r.nativeRepo == nil) || r.closed {
		return
	}
	gen := r.idleGen
	r.idle = time.AfterFunc(r.opts.Idle, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if gen != r.idleGen || (r.proc == nil && r.nativeRepo == nil) {
			return
		}
		p := r.proc
		r.proc = nil
		repo := r.nativeRepo
		r.nativeRepo = nil
		r.nativeTried = false
		r.idle = nil
		if p != nil {
			p.end()
		}
		if repo != nil {
			repo.closeFiles()
		}
	})
}

// perCall serves one request with one process of git's older batch modes (R9).
func (r *Reader) perCall(mode, rev string) (header, []byte, error) {
	flag := "--batch-check"
	if mode == "contents" {
		flag = "--batch"
	}
	ctx, cancel := context.WithTimeout(r.ctx, r.opts.Timeout)
	defer cancel()
	cmd, err := r.gitCommand(ctx, "cat-file", flag)
	if err != nil {
		return header{}, nil, err
	}
	cmd.Stdin = strings.NewReader(rev + "\n")
	var out bytes.Buffer
	errb := &tailBuffer{}
	cmd.Stdout, cmd.Stderr = &out, errb
	r.starts.Add(1)
	if err := cmd.Run(); err != nil {
		if ctxErr := r.ctx.Err(); ctxErr != nil {
			return header{}, nil, fmt.Errorf("gitx: git cat-file %s: %w", flag, ctxErr)
		}
		return header{}, nil, batchErr(flag, err.Error(), errb.firstLine())
	}
	br := bufio.NewReader(&out)
	line, err := br.ReadString('\n')
	if err != nil {
		return header{}, nil, batchErr(flag, "no answer", errb.firstLine())
	}
	h, err := parseHeader(rev, strings.TrimSuffix(line, "\n"))
	if err != nil {
		return header{}, nil, batchErr(flag, err.Error(), "")
	}
	if mode != "contents" || h.missing {
		return h, nil, nil
	}
	data := make([]byte, h.size)
	if _, err := io.ReadFull(br, data); err != nil {
		return header{}, nil, batchErr(flag, fmt.Sprintf("short object %s", h.oid), "")
	}
	return h, data, nil
}

// SessionRead answers one of R22's per-call reads through the Reader of ctx's session for dir, env and the leading -c
// pairs of args (the process's pooled Reader when ctx carries no session, PoolReader), when the Reader can and the
// answer is a success: `show <rev>:<path>` of a blob, `cat-file -e|-t|-s
// <rev>`, `ls-tree -z [-r] [--full-tree] [--name-only] <treeish> [--]` (without --full-tree only at a work tree's top,
// where git limits the listing to nothing), and `rev-parse [--verify] [-q|--quiet] <rev>`. ok is false for anything
// else, a revision that names nothing, reads the index or a reflog, and any Reader error: the caller then runs git
// itself, so every failure keeps git's own text and exit status (R21).
func SessionRead(ctx context.Context, dir string, env []string, args []string) (stdout string, ok bool) {
	var pairs []string
	i := 0
	for i+1 < len(args) && args[i] == "-c" {
		pairs = append(pairs, args[i], args[i+1])
		i += 2
	}
	form := args[i:]
	if len(form) < 2 {
		return "", false
	}
	read, ok := sessionForm(dir, form)
	if !ok {
		return "", false
	}
	timeout := 30 * time.Second
	if deadline, has := ctx.Deadline(); has {
		if left := time.Until(deadline); left > 0 && left < timeout {
			timeout = left
		}
	}
	r := ReaderFor(ctx, ReaderOptions{Dir: dir, Env: env, Args: pairs, Timeout: timeout})
	if r == nil {
		return "", false
	}
	return read(r)
}

// servedRev is a revision SessionRead may send: no option, no index entry, no reflog (git may warn about its age).
func servedRev(rev string) bool {
	return rev != "" && !strings.HasPrefix(rev, "-") && !strings.HasPrefix(rev, ":") && !strings.Contains(rev, "@{") &&
		!strings.ContainsAny(rev, "\r\n\x00")
}

// sessionForm recognises one of SessionRead's forms and returns how a Reader answers it.
func sessionForm(dir string, form []string) (func(*Reader) (string, bool), bool) {
	last := form[len(form)-1]
	switch form[0] {
	case "show":
		if len(form) != 2 || !servedRev(last) || strings.Index(last, ":") <= 0 {
			return nil, false
		}
		return func(r *Reader) (string, bool) {
			obj, ok, err := r.Read(last)
			if err != nil || !ok || obj.Type != "blob" {
				return "", false
			}
			return string(obj.Data), true
		}, true
	case "cat-file":
		if len(form) != 3 || !servedRev(last) || (form[1] != "-e" && form[1] != "-t" && form[1] != "-s") {
			return nil, false
		}
		flag := form[1]
		return func(r *Reader) (string, bool) {
			_, typ, size, ok, err := r.Info(last)
			if err != nil || !ok {
				return "", false
			}
			switch flag {
			case "-t":
				return typ + "\n", true
			case "-s":
				return strconv.FormatInt(size, 10) + "\n", true
			}
			return "", true
		}, true
	case "rev-parse":
		verify, quiet := false, false
		for _, f := range form[1 : len(form)-1] {
			switch {
			case f == "--verify" && !verify:
				verify = true
			case (f == "-q" || f == "--quiet") && !quiet:
				quiet = true
			default:
				return nil, false
			}
		}
		if !servedRev(last) {
			return nil, false
		}
		return func(r *Reader) (string, bool) {
			oid, ok, err := r.Resolve(last)
			if err != nil || !ok {
				return "", false
			}
			return oid + "\n", true
		}, true
	case "ls-tree":
		return lsTreeForm(dir, form)
	}
	return nil, false
}

// lsTreeForm is `ls-tree -z [-r] [--full-tree] [--name-only] <treeish> [--]`.
func lsTreeForm(dir string, form []string) (func(*Reader) (string, bool), bool) {
	rest := form[1:]
	if len(rest) > 0 && rest[len(rest)-1] == "--" {
		rest = rest[:len(rest)-1]
	}
	if len(rest) < 2 {
		return nil, false
	}
	treeish := rest[len(rest)-1]
	seen := map[string]bool{}
	for _, f := range rest[:len(rest)-1] {
		if (f != "-z" && f != "-r" && f != "--full-tree" && f != "--name-only") || seen[f] {
			return nil, false
		}
		seen[f] = true
	}
	if !seen["-z"] || !servedRev(treeish) {
		return nil, false
	}
	if !seen["--full-tree"] {
		// Without --full-tree git lists only the part under the folder it runs in: served only at a work tree's top.
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
			return nil, false
		}
	}
	return func(r *Reader) (string, bool) {
		var entries []TreeEntry
		var ok bool
		var err error
		if seen["-r"] {
			entries, ok, err = r.Walk(treeish)
		} else {
			entries, ok, err = r.Tree(treeish)
		}
		if err != nil || !ok {
			return "", false
		}
		var b strings.Builder
		for _, e := range entries {
			if !seen["--name-only"] {
				b.WriteString(e.Mode + " " + e.Type + " " + e.OID + "\t")
			}
			b.WriteString(e.Path)
			b.WriteByte(0)
		}
		return b.String(), true
	}, true
}

// ReadAnswer answers one of SessionRead's forms through ctx's Reader (its session's, else the process's pooled one)
// as a fresh git would, a miss included: `show <rev>:<path>` and `cat-file -e <rev>:<path>` of a path the commit or
// tree does not hold (git's "path '<p>' does not exist in '<rev>'" or "exists on disk, but not in", exit 128), of a
// revision no ref names ("invalid object name '<rev>'.", exit 128), `cat-file -e` of an absent object (exit 1, or
// "Not a valid object name" for a ref name), and `rev-parse --verify -q|--quiet` of a revision that names nothing
// (exit 1, silent). A miss is served only from the top of a work tree (where git reads <path> as it is written), and
// only for a plain ref name or a full object name; anything else is ok false and the caller runs git.
func ReadAnswer(ctx context.Context, dir string, env []string, args []string) (stdout, stderr string, code int, err error, ok bool) {
	if out, served := SessionRead(ctx, dir, env, args); served {
		return out, "", 0, nil, true
	}
	pairs, form := splitConfigPairs(args)
	if len(form) < 2 {
		return "", "", 0, nil, false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var miss func(r *Reader, top string) (string, int, bool)
	switch {
	case form[0] == "show" && len(form) == 2:
		miss = pathMissCtx(ctx, form[1])
	case form[0] == "cat-file" && len(form) == 3 && form[1] == "-e":
		if strings.Contains(form[2], ":") {
			miss = pathMissCtx(ctx, form[2])
		} else {
			miss = objectMissCtx(ctx, form[2])
		}
	case form[0] == "rev-parse":
		miss = quietMiss(form[1:])
	}
	if miss == nil {
		return "", "", 0, nil, false
	}
	top, isTop := workTreeTopCtx(ctx, dir)
	if !isTop {
		return "", "", 0, nil, false
	}
	r := ReaderFor(ctx, ReaderOptions{Dir: dir, Env: env, Args: pairs})
	if r == nil {
		return "", "", 0, nil, false
	}
	said, c, served := miss(r, top)
	if !served {
		return "", "", 0, nil, false
	}
	exit := exitStatus(c)
	if exit == nil {
		return "", "", 0, nil, false
	}
	return "", said, c, exit, true
}

// workTreeTopCtx is dir made canonical (via ctx's session cache when present) when it is the top of a work tree.
func workTreeTopCtx(ctx context.Context, dir string) (string, bool) {
	cdir, ok := sessionCanonicalDir(ctx, dir)
	if !ok {
		return "", false
	}
	if _, err := os.Lstat(filepath.Join(cdir, ".git")); err != nil {
		return "", false
	}
	return cdir, true
}

// plainRev is a revision a miss may name: a plain ref name or a full object name.
func plainRev(rev string) bool { return plainRefName(rev) || isFullHex(rev) }

// pathMissCtx answers `<rev>:<path>` naming nothing: the path's miss when rev names an object (or is a full object
// name), the revision's when rev is a ref name that names nothing.
func pathMissCtx(ctx context.Context, spec string) func(r *Reader, top string) (string, int, bool) {
	rev, path, _ := strings.Cut(spec, ":")
	if rev == "" || !plainRev(rev) || path == "" || strings.HasPrefix(path, "/") || strings.HasPrefix(path, "./") ||
		strings.HasPrefix(path, "../") || strings.HasSuffix(path, "/") || strings.Contains(path, "//") ||
		strings.ContainsAny(path, "\r\n\x00") || path == "." || path == ".." ||
		strings.ContainsAny(path, "*?[\\") { // a path git may read as a pathspec (`show main:a*b` exits 0): git answers
		return nil
	}
	return func(r *Reader, top string) (string, int, bool) {
		if _, _, _, has, err := r.Info(spec); err != nil || has {
			return "", 0, false // an error, or it exists after all: git answers
		}
		_, _, _, revHas, err := r.Info(rev)
		if err != nil {
			return "", 0, false
		}
		if !revHas && !isFullHex(rev) {
			if amb, okAmb := refAmbiguousCtx(ctx, top, rev); !okAmb || amb {
				return "", 0, false
			}
			return "fatal: invalid object name '" + rev + "'.\n", 128, true
		}
		_, lerr := os.Lstat(filepath.Join(top, filepath.FromSlash(path)))
		switch {
		case lerr == nil:
			return "fatal: path '" + path + "' exists on disk, but not in '" + rev + "'\n", 128, true
		case errors.Is(lerr, fs.ErrNotExist), errors.Is(lerr, syscall.ENOTDIR):
			return "fatal: path '" + path + "' does not exist in '" + rev + "'\n", 128, true
		}
		return "", 0, false
	}
}

// objectMissCtx answers `cat-file -e <rev>` of an absent object: exit 1 for a full object name, git's "Not a valid
// object name" for a ref name that names nothing.
func objectMissCtx(ctx context.Context, rev string) func(r *Reader, top string) (string, int, bool) {
	if !plainRev(rev) {
		return nil
	}
	return func(r *Reader, top string) (string, int, bool) {
		if _, _, _, has, err := r.Info(rev); err != nil || has {
			return "", 0, false
		}
		if isFullHex(rev) {
			return "", 1, true
		}
		if amb, okAmb := refAmbiguousCtx(ctx, top, rev); !okAmb || amb {
			return "", 0, false
		}
		return "fatal: Not a valid object name " + rev + "\n", 128, true
	}
}

// quietMiss answers `rev-parse --verify -q|--quiet <rev>` of a plain revision, or of <rev>:<path>, that names
// nothing: exit 1 and nothing printed.
func quietMiss(args []string) func(r *Reader, top string) (string, int, bool) {
	verify, quiet := false, false
	rev := ""
	for _, a := range args {
		switch {
		case a == "--verify" && !verify:
			verify = true
		case (a == "-q" || a == "--quiet") && !quiet:
			quiet = true
		case !strings.HasPrefix(a, "-") && rev == "":
			rev = a
		default:
			return nil
		}
	}
	if !verify || !quiet || rev == "" {
		return nil
	}
	base, path, hasPath := strings.Cut(rev, ":")
	bare := base
	if !hasPath {
		for _, peel := range []string{"^{commit}", "^{tree}", "^{}"} {
			bare = strings.TrimSuffix(bare, peel)
		}
	}
	if !plainRev(bare) || (hasPath && (path == "" || strings.ContainsAny(path, "\r\n\x00"))) {
		return nil
	}
	return func(r *Reader, top string) (string, int, bool) {
		if _, _, _, has, err := r.Info(rev); err != nil || has {
			return "", 0, false
		}
		if bare != base {
			// a peel that fails on an object that exists may say why: only a missing object is silent for sure
			if _, _, _, bareHas, err := r.Info(bare); err != nil || bareHas {
				return "", 0, false
			}
		}
		if hasPath {
			if _, _, _, baseHas, err := r.Info(base); err != nil || !baseHas {
				return "", 0, false
			}
		}
		return "", 1, true
	}
}

// refAmbiguousCtx says whether name could name more than one ref (git's message then differs); ok is false when the
// refs cannot be read.
func refAmbiguousCtx(ctx context.Context, top, name string) (ambiguous, ok bool) {
	r, release, okRepo := acquireSessionRepo(ctx, top, "")
	if !okRepo {
		return false, false
	}
	defer release()
	_, found, okDwim := r.dwim(name)
	if !okDwim {
		return false, false
	}
	return found, true
}
