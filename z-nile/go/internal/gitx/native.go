package gitx

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Native answers a read-only git query from the repository's own files, in Go, exactly as git would, so no process
// starts: the location queries of rev-parse, a ref's value (loose or packed), the current branch, the worktree list,
// a ref listing and the repository's config and remotes. ok is false whenever it cannot be sure of git's answer (an
// unusual environment, a stand-in git, a bare repository, a reftable, an include, an ambiguous name, an error git
// would word): the caller then runs git. code and err are what a run of git would give (err is an *exec.ExitError for
// a non-zero exit).
func Native(dir string, env []string, args []string) (stdout, stderr string, code int, err error, ok bool) {
	return NativeWithContext(context.Background(), dir, env, args)
}

// NativeWithContext answers a read-only git query using ctx's session canonicalDir and nativeRepo caches when present.
func NativeWithContext(ctx context.Context, dir string, env []string, args []string) (stdout, stderr string, code int, err error, ok bool) {
	if env == nil {
		env = osEnviron()
	}
	vars := lastValues(env)
	if !nativeEnvOK(vars) {
		return "", "", 0, nil, false
	}
	pairs, form := splitConfigPairs(args)
	if form == nil || len(form) == 0 {
		return "", "", 0, nil, false
	}
	for _, p := range pairs {
		if !nativeSafeKey(p) {
			return "", "", 0, nil, false
		}
	}
	gitPath, okGit := readGitCtx(ctx, dir, env, vars, args)
	if !okGit {
		return "", "", 0, nil, false
	}
	if form[0] == "check-ref-format" {
		valid, okForm := checkRefFormat(form[1:])
		if !okForm {
			return "", "", 0, nil, false
		}
		if valid {
			return "", "", 0, nil, true
		}
		if one := exitStatusOne(); one != nil {
			return "", "", 1, one, true
		}
		return "", "", 0, nil, false
	}
	cwd, okDir := sessionCanonicalDir(ctx, dir)
	if !okDir {
		return "", "", 0, nil, false
	}
	ceiling, okCeiling := ceilingOfCtx(ctx, cwd, vars)
	if !okCeiling {
		return "", "", 0, nil, false
	}
	r, release, okRepo := acquireSessionRepo(ctx, cwd, ceiling)
	if !okRepo {
		if diesOutside(form) && noRepository(cwd, ceiling) {
			if exit := exitStatus(128); exit != nil {
				return "", "fatal: not a git repository (or any of the parent directories): .git\n", 128, exit, true
			}
		}
		return "", "", 0, nil, false
	}
	defer release()
	r.git = gitPath
	out, found, okForm := r.answer(form, vars, pairs)
	if !okForm {
		return "", "", 0, nil, false
	}
	if found {
		return out, "", 0, nil, true
	}
	one := exitStatusOne()
	if one == nil {
		return "", "", 0, nil, false
	}
	return out, "", 1, one, true
}

// Ask answers a git query natively (Native) when it can, else through the memo (Recall), else by run: the one way
// RunEnv, cli.GitRun and host's reads ask git a question.
func Ask(dir string, env []string, args []string, run func() (stdout, stderr string, code int, err error)) (stdout, stderr string, code int, err error) {
	if out, errOut, c, e, ok := Native(dir, env, args); ok {
		return out, errOut, c, e
	}
	return Recall(dir, env, args, run)
}

// splitConfigPairs returns the values of the leading -c pairs and the arguments after them (nil when a -c has no value).
func splitConfigPairs(args []string) ([]string, []string) {
	var pairs []string
	i := 0
	for i < len(args) && args[i] == "-c" {
		if i+1 >= len(args) {
			return nil, nil
		}
		pairs = append(pairs, args[i+1])
		i += 2
	}
	return pairs, args[i:]
}

// nativeSafeKeys are the config keys (lowercased, a trailing "." a whole section) a -c pair or GIT_CONFIG_COUNT pair
// may set while Native answers: none of them changes where the repository is, what its refs hold or how a query of
// Native's table answers (a config query with any -c pair is not answered at all).
var nativeSafeKeys = []string{
	"core.fsmonitor", "core.hookspath", "core.editor", "core.pager", "core.quotepath", "gc.", "maintenance.",
	"protocol.", "fetch.", "submodule.recurse", "rerere.", "user.", "color.", "advice.", "credential.", "commit.gpgsign",
	"tag.gpgsign", "init.defaultbranch", "pager.", "http.", "pull.", "push.", "merge.", "rebase.",
}

func nativeSafeKey(pair string) bool {
	key, _, _ := strings.Cut(pair, "=")
	key = strings.ToLower(key)
	for _, k := range nativeSafeKeys {
		if key == k || (strings.HasSuffix(k, ".") && strings.HasPrefix(key, k)) {
			return true
		}
	}
	return false
}

// nativeEnvVars are the GIT_ variables under which git's answers to Native's table depend on nothing but the files
// Native reads (GIT_CONFIG_COUNT's pairs are checked by key).
var nativeEnvVars = map[string]bool{
	"GIT_AUTHOR_NAME": true, "GIT_AUTHOR_EMAIL": true, "GIT_AUTHOR_DATE": true, "GIT_COMMITTER_NAME": true,
	"GIT_COMMITTER_EMAIL": true, "GIT_COMMITTER_DATE": true, "GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_SYSTEM": true,
	"GIT_CONFIG_NOSYSTEM": true, "GIT_CONFIG_COUNT": true, "GIT_TERMINAL_PROMPT": true, "GIT_ASKPASS": true,
	"GIT_EDITOR": true, "GIT_SEQUENCE_EDITOR": true, "GIT_PAGER": true, "GIT_SSH": true, "GIT_SSH_COMMAND": true,
	"GIT_SSH_VARIANT": true, "GIT_OPTIONAL_LOCKS": true, "GIT_CEILING_DIRECTORIES": true, "GIT_PROTOCOL_FROM_USER": true, "GIT_ALLOW_PROTOCOL": true,
	"GIT_MERGE_AUTOEDIT": true, "GIT_ADVICE": true, "GIT_FLUSH": true, "GIT_HTTP_USER_AGENT": true,
	"GIT_NO_REPLACE_OBJECTS": true, "GIT_EXEC_PATH": true, "GIT_ATTR_NOSYSTEM": true, "GIT_LFS_SKIP_SMUDGE": true,
}

func nativeEnvOK(vars map[string]string) bool {
	for k, v := range vars {
		if !strings.HasPrefix(k, "GIT_") {
			continue
		}
		if strings.HasPrefix(k, "GIT_CONFIG_KEY_") {
			if !nativeSafeKey(v) {
				return false
			}
			continue
		}
		if strings.HasPrefix(k, "GIT_CONFIG_VALUE_") {
			continue
		}
		if !nativeEnvVars[k] {
			return false
		}
	}
	return envConfigPairsOK(vars)
}

// nativeGitCache remembers, per path, size and modification time, whether a git program is a real binary.
var nativeGitCache sync.Map

type nativeGitKey struct {
	path  string
	size  int64
	mtime int64
}

// nativeGit is true when gitPath is a compiled program (Mach-O or ELF): a script a test puts on PATH in git's place
// (a recording or refusing stand-in) always runs, so what it records or refuses stays the same.
func nativeGit(gitPath string) bool {
	st, err := os.Stat(gitPath)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	key := nativeGitKey{gitPath, st.Size(), st.ModTime().UnixNano()}
	if v, ok := nativeGitCache.Load(key); ok {
		return v.(bool)
	}
	real := false
	if f, err := os.Open(gitPath); err == nil {
		head := make([]byte, 4)
		if n, _ := f.Read(head); n == 4 {
			switch {
			case bytes.Equal(head, []byte{0x7f, 'E', 'L', 'F'}):
				real = true
			case bytes.Equal(head, []byte{0xcf, 0xfa, 0xed, 0xfe}), bytes.Equal(head, []byte{0xce, 0xfa, 0xed, 0xfe}),
				bytes.Equal(head, []byte{0xca, 0xfe, 0xba, 0xbe}), bytes.Equal(head, []byte{0xfe, 0xed, 0xfa, 0xcf}):
				real = true
			}
		}
		_ = f.Close()
	}
	real = real && !IsXcrunGitShim(gitPath)
	nativeGitCache.Store(key, real)
	return real
}

// readGit is the compiled git whose answer a read of args in dir gets under env: the git on env's PATH when it is one,
// or ZN_REAL_GIT behind the z-nile git wrapper (z-nile/bin/git, first on a dispatched PATH), which runs a command at
// once as ZN_REAL_GIT unless an argument sends it to `zn wrap` (a push word, a -c or --config-env). ok is false for
// any other git (a stand-in a test puts on PATH runs, so what it records or refuses stays the same).
func readGit(dir string, env []string, vars map[string]string, args []string) (string, bool) {
	return readGitCtx(context.Background(), dir, env, vars, args)
}

func readGitCtx(ctx context.Context, dir string, env []string, vars map[string]string, args []string) (string, bool) {
	gitPath, isNative, err := sessionLookGit(ctx, dir, env)
	if err != nil {
		return "", false
	}
	if isNative {
		return gitPath, true
	}
	if !gitWrapper(gitPath) {
		return "", false
	}
	if vars["GIT_WORK_TREE"] != "" {
		return "", false
	}
	for _, a := range args {
		switch {
		case a == "push", a == "send-pack", a == "http-push", a == "receive-pack",
			a == "restore", a == "checkout", a == "reset", a == "clean", a == "apply", a == "switch", a == "checkout-index",
			a == "--work-tree", strings.HasPrefix(a, "--work-tree="),
			strings.HasPrefix(a, "-c"), strings.HasPrefix(a, "--config-env"):
			return "", false
		}
	}
	real := vars["ZN_REAL_GIT"]
	if !filepath.IsAbs(real) || gitWrapper(real) || !nativeGit(real) {
		return "", false
	}
	return real, true
}

// gitWrappers remembers, per path, size and modification time, whether a program is the z-nile git wrapper.
var gitWrappers sync.Map

// gitWrapper is true for the z-nile git wrapper: a script named z-nile/bin/git (in any case, as the wrapper itself
// tells it) that says "(z-nile wrapper)" in its first lines.
func gitWrapper(gitPath string) bool {
	dir, base := filepath.Split(filepath.Clean(gitPath))
	if !strings.EqualFold(base, "git") || !strings.EqualFold(filepath.Base(dir), "bin") ||
		!strings.EqualFold(filepath.Base(filepath.Dir(filepath.Clean(dir))), "z-nile") {
		return false
	}
	st, err := os.Stat(gitPath)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	key := nativeGitKey{gitPath, st.Size(), st.ModTime().UnixNano()}
	if v, ok := gitWrappers.Load(key); ok {
		return v.(bool)
	}
	is := false
	if f, err := os.Open(gitPath); err == nil {
		head := make([]byte, 2048)
		n, _ := io.ReadFull(f, head)
		head = head[:n]
		_ = f.Close()
		is = bytes.HasPrefix(head, []byte("#!")) && bytes.Contains(head, []byte("(z-nile wrapper)"))
	}
	gitWrappers.Store(key, is)
	return is
}

// exitStatuses are real exit statuses, each learned once per process from a shell that exits with it: a native
// answer that fails carries the same *exec.ExitError a run of git exiting so gives.
var exitStatuses sync.Map

type exitOnce struct {
	mu  sync.Mutex
	err *exec.ExitError
}

// exitStatus is an *exec.ExitError for code, made once by a process that exits so and kept; a process that does not
// end within probeTimeout gives nil, and the next call tries again.
func exitStatus(code int) *exec.ExitError {
	v, _ := exitStatuses.LoadOrStore(code, &exitOnce{})
	e := v.(*exitOnce)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err != nil {
		return e.err
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	var cmd *exec.Cmd
	if code == 1 {
		cmd = exec.CommandContext(ctx, "/usr/bin/false")
	} else {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", "exit "+strconv.Itoa(code))
	}
	cmd.Dir = "/"
	cmd.Env = []string{}
	var ee *exec.ExitError
	if err := cmd.Run(); ctx.Err() == nil && errors.As(err, &ee) && ee.ExitCode() == code {
		e.err = ee
	}
	return e.err
}

func exitStatusOne() *exec.ExitError { return exitStatus(1) }

// nativeRepo is a repository found from a folder as git's discovery finds it, in a form git reads without surprise:
// a work tree (never bare), no core.worktree, no include, a files ref store, owned by this user.
type nativeRepo struct {
	cwd, top, gitdir, common string
	git                      string // the git program whose answers Native gives
	linked                   bool
	config                   []cfgEntry // the common config file's entries
	packed                   map[string]string
	packedRead               bool
	packedOK                 bool
	packedStamp              fileStamp // the packed-refs file the cached read was made of
	altRead                  bool
	altOK                    bool
	altStamp                 fileStamp
	replaceRead              bool
	replaceOK                bool
	replaceDirStamp          fileStamp
	replacePackedStamp       fileStamp
	packDirRead              bool
	packDirStamp             fileStamp
	packIdxs                 []string
	packFiles                map[string]*cachedPackIdx
	trees                    map[string][]byte // immutable SHA-1 tree objects by OID (cleared when replace/alternates active)
}

// cachedPackIdx holds an open version-2 pack index handle, optional open pack handle, and parsed fanout table.
type cachedPackIdx struct {
	stamp    fileStamp
	file     *os.File
	packFile *os.File
	fanout   [256]uint32
	total    int64
}

func (pf *cachedPackIdx) close() {
	if pf == nil {
		return
	}
	if pf.file != nil {
		_ = pf.file.Close()
		pf.file = nil
	}
	if pf.packFile != nil {
		_ = pf.packFile.Close()
		pf.packFile = nil
	}
}

func (r *nativeRepo) closeFiles() {
	if r == nil {
		return
	}
	for k, pf := range r.packFiles {
		pf.close()
		delete(r.packFiles, k)
	}
	r.packFiles = nil
	r.trees = nil
}

// zlibPool reuses *zlib.Reader buffers across loose and packed object reads.
var zlibPool sync.Pool

func acquireZlib(src io.Reader) (io.ReadCloser, error) {
	if v := zlibPool.Get(); v != nil {
		zr := v.(io.ReadCloser)
		if err := zr.(zlib.Resetter).Reset(src, nil); err == nil {
			return zr, nil
		}
		_ = zr.Close()
	}
	return zlib.NewReader(src)
}

func releaseZlib(zr io.ReadCloser) {
	if zr != nil {
		zlibPool.Put(zr)
	}
}

// looseBufPool reuses scratch buffers for loose object decompression to avoid io.ReadAll growth churn.
var looseBufPool = sync.Pool{
	New: func() any {
		return new(bytes.Buffer)
	},
}

func acquireLooseBuf() *bytes.Buffer {
	b := looseBufPool.Get().(*bytes.Buffer)
	b.Reset()
	return b
}

func releaseLooseBuf(b *bytes.Buffer) {
	if b != nil && b.Cap() <= 1<<20 {
		looseBufPool.Put(b)
	}
}

// fileStamp tells one version of a file from another: its inode (a rewrite renames a new file in), size and time.
type fileStamp struct {
	exists bool
	ino    uint64
	size   int64
	mtime  int64
}

func lstampOf(path string) (fileStamp, bool) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fileStamp{}, true
	}
	if err != nil {
		return fileStamp{}, false
	}
	st := fileStamp{exists: true, size: info.Size(), mtime: info.ModTime().UnixNano()}
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		st.ino = uint64(sys.Ino)
	}
	return st, true
}

func stampOf(path string) (fileStamp, bool) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fileStamp{}, true
	}
	if err != nil {
		return fileStamp{}, false
	}
	st := fileStamp{exists: true, size: info.Size(), mtime: info.ModTime().UnixNano()}
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		st.ino = uint64(sys.Ino)
	}
	return st, true
}

// openNative discovers the repository holding cwd (canonical); ok is false when git might see it differently.
func openNative(cwd, ceiling string) (*nativeRepo, bool) {
	if hasGitComponent(cwd) {
		return nil, false
	}
	cwdInfo, err := os.Stat(cwd)
	if err != nil {
		return nil, false
	}
	dev := statDev(cwdInfo)
	for cur := cwd; ; {
		info, err := os.Stat(cur)
		if err != nil || statDev(info) != dev {
			return nil, false
		}
		dotGit := filepath.Join(cur, ".git")
		lst, lerr := os.Lstat(dotGit)
		switch {
		case lerr == nil && lst.IsDir():
			return finishNative(cwd, cur, dotGit, "")
		case lerr == nil && lst.Mode().IsRegular():
			content, err := os.ReadFile(dotGit)
			if err != nil {
				return nil, false
			}
			target, ok := parseGitFile(content)
			if !ok {
				return nil, false
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(cur, target)
			}
			return finishNative(cwd, cur, filepath.Clean(target), dotGit)
		case lerr == nil, !errors.Is(lerr, fs.ErrNotExist):
			return nil, false
		}
		if looksBare(cur) {
			return nil, false
		}
		parent := filepath.Dir(cur)
		if parent == cur || (ceiling != "" && !strings.HasPrefix(parent, ceiling+"/")) {
			return nil, false
		}
		cur = parent
	}
}

// noRepository is true when git's discovery from cwd finds nothing and stops for want of a parent or at the ceiling,
// with nothing on the way it might take for a repository: no .git, HEAD, objects or refs in any folder it looks at,
// and no other file system (where git words its error otherwise).
func noRepository(cwd, ceiling string) bool {
	if hasGitComponent(cwd) {
		return false
	}
	cwdInfo, err := os.Stat(cwd)
	if err != nil {
		return false
	}
	dev := statDev(cwdInfo)
	for cur := cwd; ; {
		info, err := os.Stat(cur)
		if err != nil || statDev(info) != dev {
			return false
		}
		for _, name := range []string{".git", "HEAD", "objects", "refs"} {
			if _, err := os.Lstat(filepath.Join(cur, name)); !errors.Is(err, fs.ErrNotExist) {
				return false
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur || (ceiling != "" && !strings.HasPrefix(parent, ceiling+"/")) {
			return true
		}
		cur = parent
	}
}

// diesOutside is true for the forms of Native's table that git refuses outside a repository with "not a git
// repository" (exit 128), before reading anything else: the location and ref queries, the worktree list, the remotes
// and ls-files (config and ls-remote --get-url still answer there).
func diesOutside(form []string) bool {
	for _, a := range form[1:] {
		if a == "-h" || a == "--help" { // git prints the usage before it looks for a repository
			return false
		}
	}
	switch form[0] {
	case "rev-parse":
		names := 0
		for _, a := range form[1:] {
			switch a {
			case "--show-toplevel", "--absolute-git-dir", "--path-format=absolute", "--git-dir", "--git-common-dir",
				"--is-inside-work-tree", "--is-bare-repository", "--show-superproject-working-tree", "--verify", "-q",
				"--quiet", "--abbrev-ref":
			default:
				if strings.HasPrefix(a, "-") || !(a == "HEAD" || plainRefName(a)) {
					return false
				}
				names++
			}
		}
		return len(form) > 1 && names <= 1
	case "symbolic-ref", "show-ref", "for-each-ref", "ls-files", "worktree":
		return true
	case "branch":
		return len(form) == 2 && form[1] == "--show-current"
	case "remote":
		return len(form) == 1 || form[1] == "get-url"
	}
	return false
}

// ceilingOf is git's GIT_CEILING_DIRECTORIES for cwd: the longest listed folder (its real path) that is a proper
// ancestor of cwd, or "" when none is; git never looks at that folder or above it. ok is false for a list git reads
// in a way Native does not (an empty entry, after which entries are not made real).
func ceilingOf(cwd string, vars map[string]string) (string, bool) {
	return ceilingOfCtx(context.Background(), cwd, vars)
}

func ceilingOfCtx(ctx context.Context, cwd string, vars map[string]string) (string, bool) {
	raw, set := vars["GIT_CEILING_DIRECTORIES"]
	if !set || raw == "" {
		return "", true
	}
	best := ""
	for _, entry := range strings.Split(raw, ":") {
		if entry == "" {
			return "", false
		}
		if !filepath.IsAbs(entry) {
			continue
		}
		real, ok := sessionCanonicalDir(ctx, entry)
		if !ok {
			continue
		}
		real = strings.TrimSuffix(real, "/")
		if (real == "" || strings.HasPrefix(cwd, real+"/")) && len(real) >= len(best) {
			best = real
			if real == "" {
				best = "/"
			}
		}
	}
	if best == "/" {
		return "", false
	}
	return best, true
}

// checkRefFormat is `git check-ref-format <name>` (no options): git's refname rules, with at least two components.
func checkRefFormat(args []string) (valid, ok bool) {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return false, false
	}
	name := args[0]
	if name == "" || name == "@" || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") ||
		strings.HasSuffix(name, ".") || strings.Contains(name, "..") || strings.Contains(name, "//") ||
		strings.Contains(name, "@{") || !strings.Contains(name, "/") {
		return false, true
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 0x20 || c == 0x7f || strings.IndexByte(" ~^:?*[\\", c) >= 0 {
			return false, true
		}
	}
	for _, comp := range strings.Split(name, "/") {
		if strings.HasPrefix(comp, ".") || strings.HasSuffix(comp, ".lock") {
			return false, true
		}
	}
	return true, true
}

func hasGitComponent(p string) bool {
	for _, part := range strings.Split(p, string(filepath.Separator)) {
		if part == ".git" {
			return true
		}
	}
	return false
}

func statDev(info fs.FileInfo) uint64 {
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(sys.Dev)
	}
	return 0
}

func statUID(path string) (uint32, bool) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, false
	}
	sys, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return sys.Uid, true
}

func finishNative(cwd, top, gitdir, gitfile string) (*nativeRepo, bool) {
	realGitdir, err := filepath.EvalSymlinks(gitdir)
	if err != nil {
		return nil, false
	}
	common := realGitdir
	linked := false
	if content, err := os.ReadFile(filepath.Join(realGitdir, "commondir")); err == nil {
		rel := strings.TrimRight(string(content), "\r\n")
		if rel == "" || strings.Contains(rel, "\n") {
			return nil, false
		}
		if !filepath.IsAbs(rel) {
			rel = filepath.Join(realGitdir, rel)
		}
		if common, err = filepath.EvalSymlinks(rel); err != nil {
			return nil, false
		}
		linked = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, false
	}
	if !validHead(filepath.Join(realGitdir, "HEAD")) {
		return nil, false
	}
	for _, d := range []string{"objects", "refs"} {
		if st, err := os.Stat(filepath.Join(common, d)); err != nil || !st.IsDir() {
			return nil, false
		}
	}
	uid := uint32(os.Geteuid())
	owned := []string{top, realGitdir, common}
	if gitfile != "" {
		owned = append(owned, gitfile)
	}
	for _, p := range owned {
		if u, ok := statUID(p); !ok || u != uid {
			return nil, false
		}
	}
	content, err := os.ReadFile(filepath.Join(common, "config"))
	if err != nil {
		return nil, false
	}
	entries, err := parseConfigEntries(content)
	if err != nil {
		return nil, false
	}
	for _, e := range entries {
		section, _, _ := strings.Cut(e.name, ".")
		switch {
		case section == "include" || section == "includeif":
			return nil, false
		case e.name == "core.worktree":
			return nil, false
		case e.name == "core.bare":
			if !e.hasValue || !configFalse(e.value) {
				return nil, false
			}
		case e.name == "core.repositoryformatversion":
			if e.value != "0" && e.value != "1" {
				return nil, false
			}
		case section == "extensions":
			switch {
			case e.name == "extensions.objectformat" && (strings.EqualFold(e.value, "sha1") || strings.EqualFold(e.value, "sha256")):
			case e.name == "extensions.worktreeconfig" && e.hasValue && configFalse(e.value):
			case e.name == "extensions.refstorage" && strings.EqualFold(e.value, "files"):
			default:
				return nil, false
			}
		}
	}
	return &nativeRepo{cwd: cwd, top: top, gitdir: realGitdir, common: common, linked: linked, config: entries}, true
}

// validHead is git's validate_headref: a regular file holding "ref: refs/..." or an object name; anything else is no
// git directory to git, which then looks further up (so Native does not answer).
func validHead(path string) bool {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	line, _, _ := strings.Cut(string(content), "\n")
	if t, ok := strings.CutPrefix(line, "ref:"); ok {
		return strings.HasPrefix(strings.TrimLeft(t, " \t"), "refs/")
	}
	return validOID(line)
}

func configFalse(v string) bool {
	switch strings.ToLower(v) {
	case "false", "no", "off", "0":
		return true
	}
	return false
}

// answer is Native's table. found is false for a "not found" git reports by exit status 1 alone; ok is false when the
// form is not in the table or git's answer is not certain.
// pairs are the leading -c pairs (each of a key nativeSafeKey allows, so none moves the repository or names a remote
// or a URL rewrite): a config query that reads more than the repository's own file sees them last, as git does.
func (r *nativeRepo) answer(form []string, vars map[string]string, pairs []string) (out string, found, ok bool) {
	switch form[0] {
	case "rev-parse":
		return r.revParse(form[1:])
	case "branch":
		if len(form) == 2 && form[1] == "--show-current" {
			return r.showCurrent()
		}
	case "symbolic-ref":
		return r.symbolicRef(form[1:])
	case "worktree":
		if len(form) == 3 && form[1] == "list" && form[2] == "--porcelain" {
			return r.worktreeList()
		}
	case "show-ref":
		return r.showRef(form[1:])
	case "for-each-ref":
		return r.forEachRef(form[1:])
	case "config":
		return r.configQuery(form[1:], vars, pairs)
	case "remote":
		return r.remoteQuery(form[1:], vars)
	case "ls-files":
		return r.lsFiles(form[1:])
	case "ls-tree":
		return r.lsTree(form[1:])
	case "ls-remote":
		if len(form) != 3 || form[1] != "--get-url" {
			return "", false, false
		}
		urls, _, okURL := r.remoteURLs(form[2], false, vars)
		if !okURL {
			return "", false, false
		}
		return urls[0] + "\n", true, true
	}
	return "", false, false
}

// revParse serves the location flags (alone or together), and one ref name with --verify and --quiet, or alone.
func (r *nativeRepo) revParse(args []string) (string, bool, bool) {
	if len(args) == 0 {
		return "", false, false
	}
	if len(args) == 2 && args[0] == "--abbrev-ref" && args[1] == "HEAD" {
		return r.abbrevHead()
	}
	if strings.HasPrefix(args[0], "--") && args[0] != "--verify" && args[0] != "--quiet" {
		return r.location(args)
	}
	verify, quiet := false, false
	var name string
	for _, a := range args {
		switch {
		case a == "--verify" && !verify:
			verify = true
		case (a == "--quiet" || a == "-q") && !quiet:
			quiet = true
		case !strings.HasPrefix(a, "-") && name == "":
			name = a
		default:
			return "", false, false
		}
	}
	if name == "" || (quiet && !verify) {
		return "", false, false
	}
	if base, peel := strings.CutSuffix(name, "^{commit}"); peel && verify {
		return r.peelCommit(base, quiet)
	}
	oid, found, ok := r.dwim(name)
	if !ok {
		return "", false, false
	}
	if found {
		return oid + "\n", true, true
	}
	if verify && quiet {
		return "", false, true
	}
	return "", false, false
}

// peelCommit is `rev-parse --verify [-q] <name>^{commit}`: the commit name names, through any annotated tags; with -q
// a name no ref holds is a silent exit 1. Anything else (an object that is not there, or not a commit) is git's to say.
func (r *nativeRepo) peelCommit(name string, quiet bool) (string, bool, bool) {
	oid, found, ok := r.dwim(name)
	if !ok {
		return "", false, false
	}
	if !found {
		return "", false, quiet
	}
	for depth := 0; depth < 8; depth++ {
		typ, body, okObj := r.object(oid, true)
		switch {
		case !okObj:
			return "", false, false
		case typ == "commit":
			return oid + "\n", true, true
		case typ != "tag":
			return "", false, false
		}
		target, rest, _ := strings.Cut(string(body), "\n")
		next, isObject := strings.CutPrefix(target, "object ")
		if !isObject || !validOID(next) || !strings.HasPrefix(rest, "type ") {
			return "", false, false
		}
		oid = next
	}
	return "", false, false
}

// object reads an object's type (and, with body, its content) from the object store as it lies: a loose object, or a
// whole (not deltified) object in a pack, found through the pack's version-2 index. ok is false for anything else: a
// SHA-256 repository, alternates, replace refs, a deltified or absent object.
func (r *nativeRepo) object(oid string, body bool) (typ string, content []byte, ok bool) {
	typ, _, content, ok = r.objectSized(oid, body)
	return typ, content, ok
}

// objectSized is object with the object's size.
func (r *nativeRepo) objectSized(oid string, body bool) (typ string, size int64, content []byte, ok bool) {
	if r.hashLen() != 40 || !validOID(oid) {
		return "", 0, nil, false
	}
	if oid == emptyTreeSHA1 { // git knows the empty tree without storing it
		return "tree", 0, []byte{}, true
	}
	objects := filepath.Join(r.common, "objects")
	if !r.noAlternates(objects) {
		r.trees = nil
		return "", 0, nil, false
	}
	if !r.noReplaceRefs() {
		r.trees = nil
		return "", 0, nil, false
	}
	if cached, hit := r.trees[oid]; hit {
		if body {
			return "tree", int64(len(cached)), bytes.Clone(cached), true
		}
		return "tree", int64(len(cached)), nil, true
	}
	cacheTree := func(kind string, sz int64, data []byte) {
		if kind == "tree" && data != nil && sz <= 256<<10 {
			if r.trees == nil {
				r.trees = make(map[string][]byte)
			}
			if len(r.trees) < 512 {
				r.trees[oid] = bytes.Clone(data)
			}
		}
	}
	if f, err := os.Open(filepath.Join(objects, oid[:2], oid[2:])); err == nil {
		defer f.Close()
		zr, err := acquireZlib(f)
		if err != nil {
			return "", 0, nil, false
		}
		defer releaseZlib(zr)
		buf := acquireLooseBuf()
		defer releaseLooseBuf(buf)
		if _, err := io.Copy(buf, io.LimitReader(zr, 1<<20)); err != nil {
			return "", 0, nil, false
		}
		header, rest, found := bytes.Cut(buf.Bytes(), []byte{0})
		kind, sizeText, _ := strings.Cut(string(header), " ")
		n, err := strconv.Atoi(sizeText)
		if !found || err != nil || n != len(rest) {
			return "", 0, nil, false
		}
		if !body {
			return kind, int64(len(rest)), nil, true
		}
		out := make([]byte, len(rest))
		copy(out, rest)
		cacheTree(kind, int64(len(out)), out)
		return kind, int64(len(out)), out, true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", 0, nil, false
	}
	want, err := hex.DecodeString(oid)
	if err != nil {
		return "", 0, nil, false
	}
	idxs, ok := r.packIndexes(objects)
	if !ok {
		return "", 0, nil, false
	}
	for _, idx := range idxs {
		pf, okIdx := r.openPackIdx(idx)
		if !okIdx {
			return "", 0, nil, false
		}
		off, found, okOff := packOffsetCached(pf, want)
		if !okOff {
			return "", 0, nil, false
		}
		if found {
			if pf.packFile == nil {
				pfPath := strings.TrimSuffix(idx, ".idx") + ".pack"
				pfObj, oerr := os.Open(pfPath)
				if oerr != nil {
					return "", 0, nil, false
				}
				pf.packFile = pfObj
			}
			typ, sz, content, okObj := packObjectFile(pf.packFile, off, body)
			if okObj && body {
				cacheTree(typ, sz, content)
			}
			return typ, sz, content, okObj
		}
	}
	return "", 0, nil, false
}

// noAlternates returns true when objects/info/alternates does not exist, caching by Lstat fileStamp.
func (r *nativeRepo) noAlternates(objects string) bool {
	altPath := filepath.Join(objects, "info", "alternates")
	st, ok := lstampOf(altPath)
	if !ok {
		return false
	}
	if r.altRead && r.altStamp == st {
		return r.altOK
	}
	r.altRead = true
	r.altStamp = st
	r.altOK = !st.exists
	return r.altOK
}

// noReplaceRefs is true when no refs/replace/ ref (which git reads objects through) exists.
func (r *nativeRepo) noReplaceRefs() bool {
	repDir := filepath.Join(r.common, "refs", "replace")
	dirSt, ok := stampOf(repDir)
	if !ok {
		return false
	}
	packedSt, ok := stampOf(filepath.Join(r.common, "packed-refs"))
	if !ok {
		return false
	}
	if r.replaceRead && r.replaceDirStamp == dirSt && r.replacePackedStamp == packedSt {
		return r.replaceOK
	}
	r.replaceRead = true
	r.replaceDirStamp = dirSt
	r.replacePackedStamp = packedSt
	if ents, err := os.ReadDir(repDir); err == nil && len(ents) > 0 || err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.replaceOK = false
		return false
	}
	packed, ok := r.packedRefs()
	if !ok {
		r.replaceOK = false
		return false
	}
	for name := range packed {
		if strings.HasPrefix(name, "refs/replace/") {
			r.replaceOK = false
			return false
		}
	}
	r.replaceOK = true
	return true
}

// packIndexes returns the cached pack-*.idx listing for objects/pack, re-globbing only when the directory stamp changes.
func (r *nativeRepo) packIndexes(objects string) ([]string, bool) {
	packDir := filepath.Join(objects, "pack")
	st, ok := stampOf(packDir)
	if !ok {
		return nil, false
	}
	if r.packDirRead && r.packDirStamp == st {
		return r.packIdxs, true
	}
	idxs, err := filepath.Glob(filepath.Join(packDir, "pack-*.idx"))
	if err != nil {
		return nil, false
	}
	r.packDirRead = true
	r.packDirStamp = st
	r.packIdxs = idxs
	if len(r.packFiles) > 0 {
		keep := make(map[string]bool, len(idxs))
		for _, idx := range idxs {
			keep[idx] = true
		}
		for k, pf := range r.packFiles {
			if !keep[k] {
				pf.close()
				delete(r.packFiles, k)
			}
		}
	}
	return idxs, true
}

// openPackIdx returns a cached open version-2 pack index handle for idx, re-opening only on fileStamp change.
func (r *nativeRepo) openPackIdx(idx string) (*cachedPackIdx, bool) {
	st, ok := stampOf(idx)
	if !ok || !st.exists {
		if pf, exists := r.packFiles[idx]; exists {
			pf.close()
			delete(r.packFiles, idx)
		}
		return nil, false
	}
	if pf, exists := r.packFiles[idx]; exists && pf.stamp == st {
		return pf, true
	}
	if pf, exists := r.packFiles[idx]; exists {
		pf.close()
		delete(r.packFiles, idx)
	}
	f, err := os.Open(idx)
	if err != nil {
		return nil, false
	}
	head := make([]byte, 8+256*4)
	if _, err := f.ReadAt(head, 0); err != nil || !bytes.Equal(head[:8], []byte{0xff, 't', 'O', 'c', 0, 0, 0, 2}) {
		_ = f.Close()
		return nil, false
	}
	pf := &cachedPackIdx{stamp: st, file: f}
	for i := range 256 {
		pf.fanout[i] = binary.BigEndian.Uint32(head[8+4*i:])
	}
	pf.total = int64(pf.fanout[255])
	if r.packFiles == nil {
		r.packFiles = make(map[string]*cachedPackIdx)
	}
	r.packFiles[idx] = pf
	return pf, true
}

// packOffset finds an object in a version-2 pack index: its offset in the pack, found false when the index lacks it.
func packOffset(idx string, want []byte) (int64, bool, bool) {
	f, err := os.Open(idx)
	if err != nil {
		return 0, false, false
	}
	defer f.Close()
	head := make([]byte, 8+256*4)
	if _, err := f.ReadAt(head, 0); err != nil || !bytes.Equal(head[:8], []byte{0xff, 't', 'O', 'c', 0, 0, 0, 2}) {
		return 0, false, false
	}
	pf := &cachedPackIdx{file: f}
	for i := range 256 {
		pf.fanout[i] = binary.BigEndian.Uint32(head[8+4*i:])
	}
	pf.total = int64(pf.fanout[255])
	return packOffsetCached(pf, want)
}

// packOffsetCached finds an object in an already-open cachedPackIdx.
func packOffsetCached(pf *cachedPackIdx, want []byte) (int64, bool, bool) {
	f := pf.file
	total := pf.total
	lo, hi := int64(0), int64(pf.fanout[int(want[0])])
	if want[0] > 0 {
		lo = int64(pf.fanout[int(want[0])-1])
	}
	var name [20]byte
	for lo < hi {
		mid := (lo + hi) / 2
		if _, err := f.ReadAt(name[:], 8+256*4+mid*20); err != nil {
			return 0, false, false
		}
		switch c := bytes.Compare(name[:], want); {
		case c == 0:
			var word [4]byte
			at := 8 + 256*4 + total*20 + total*4 + mid*4
			if _, err := f.ReadAt(word[:], at); err != nil {
				return 0, false, false
			}
			off := binary.BigEndian.Uint32(word[:])
			if off&0x80000000 == 0 {
				return int64(off), true, true
			}
			var big [8]byte
			if _, err := f.ReadAt(big[:], 8+256*4+total*20+total*8+int64(off&0x7fffffff)*8); err != nil {
				return 0, false, false
			}
			return int64(binary.BigEndian.Uint64(big[:])), true, true
		case c < 0:
			lo = mid + 1
		default:
			hi = mid
		}
	}
	return 0, false, true
}

// packObjectFile reads the whole object at off from an open pack file: its type and, with body, its content;
// ok is false for a deltified one.
func packObjectFile(f *os.File, off int64, body bool) (string, int64, []byte, bool) {
	var head [16]byte
	n, _ := f.ReadAt(head[:], off)
	if n == 0 {
		return "", 0, nil, false
	}
	c := head[0]
	kind := [...]string{1: "commit", 2: "tree", 3: "blob", 4: "tag"}
	t := int(c>>4) & 7
	if t < 1 || t > 4 {
		return "", 0, nil, false // a delta: git's to resolve
	}
	size, shift, i := int64(c&15), uint(4), 1
	for c&0x80 != 0 {
		if i >= n || shift > 56 {
			return "", 0, nil, false
		}
		c = head[i]
		size |= int64(c&0x7f) << shift
		shift += 7
		i++
	}
	if !body {
		return kind[t], size, nil, true
	}
	if size > 1<<20 {
		return "", 0, nil, false
	}
	zr, err := acquireZlib(io.NewSectionReader(f, off+int64(i), 1<<40))
	if err != nil {
		return "", 0, nil, false
	}
	defer releaseZlib(zr)
	content := make([]byte, size)
	if _, err := io.ReadFull(zr, content); err != nil {
		return "", 0, nil, false
	}
	return kind[t], size, content, true
}

// revObject is the object a Reader revision names, read from the repository's files: a full object name, a ref name
// (HEAD included), either peeled with ^{tree} or ^{commit}, or followed by :<path> (a path from the tree's top, "" for
// the tree itself). missing is true when git's cat-file would say "missing"; ok is false when Native cannot be sure.
func (r *nativeRepo) revObject(rev string) (oid string, missing, ok bool) {
	base, path, hasPath := strings.Cut(rev, ":")
	peel := ""
	if !hasPath {
		if b, cut := strings.CutSuffix(base, "^{tree}"); cut {
			base, peel = b, "tree"
		} else if b, cut := strings.CutSuffix(base, "^{commit}"); cut {
			base, peel = b, "commit"
		}
	}
	switch {
	case len(base) == 40 && isHexOID(base):
		oid = strings.ToLower(base)
	case base == "HEAD" || plainRefName(base):
		o, found, okRef := r.dwim(base)
		if !okRef {
			return "", false, false
		}
		if !found {
			return "", true, true
		}
		oid = o
	default:
		return "", false, false
	}
	if hasPath {
		peel = "tree"
	}
	if peel != "" {
		if oid, ok = r.peelTo(oid, peel); !ok {
			return "", false, false
		}
	}
	if !hasPath || path == "" {
		return oid, false, true
	}
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", false, false
		}
		typ, data, okObj := r.object(oid, true)
		if !okObj || typ != "tree" {
			return "", false, false
		}
		mode, next, found, okTree := rawTreeEntry(data, part)
		if !okTree {
			return "", false, false
		}
		if !found || (i < len(parts)-1 && mode != "40000") {
			return "", true, true
		}
		oid = next
	}
	return oid, false, true
}

// peelTo follows tags, and a commit to its tree, until the object is of type want.
func (r *nativeRepo) peelTo(oid, want string) (string, bool) {
	for depth := 0; depth < 8; depth++ {
		typ, body, ok := r.object(oid, true)
		if !ok {
			return "", false
		}
		if typ == want {
			return oid, true
		}
		first, _, _ := strings.Cut(string(body), "\n")
		switch {
		case typ == "tag":
			next, isObject := strings.CutPrefix(first, "object ")
			if !isObject || !validOID(next) {
				return "", false
			}
			oid = next
		case typ == "commit" && want == "tree":
			next, isTree := strings.CutPrefix(first, "tree ")
			if !isTree || !validOID(next) {
				return "", false
			}
			oid = next
		default:
			return "", false
		}
	}
	return "", false
}

// rawTreeEntry finds name in a SHA-1 tree's raw content: its mode and object name.
func rawTreeEntry(data []byte, name string) (mode, oid string, found, ok bool) {
	for len(data) > 0 {
		sp := bytes.IndexByte(data, ' ')
		nul := bytes.IndexByte(data, 0)
		if sp <= 0 || nul < sp || nul+21 > len(data) {
			return "", "", false, false
		}
		if string(data[sp+1:nul]) == name {
			return string(data[:sp]), hex.EncodeToString(data[nul+1 : nul+21]), true, true
		}
		data = data[nul+21:]
	}
	return "", "", false, true
}

// location is rev-parse's location flags, in the order given.
func (r *nativeRepo) location(args []string) (string, bool, bool) {
	absolute := false
	if args[0] == "--path-format=absolute" {
		absolute = true
		args = args[1:]
	}
	if len(args) == 0 {
		return "", false, false
	}
	seen := map[string]bool{}
	var b strings.Builder
	for _, a := range args {
		if seen[a] {
			return "", false, false
		}
		seen[a] = true
		switch a {
		case "--show-toplevel":
			b.WriteString(r.top + "\n")
		case "--absolute-git-dir":
			b.WriteString(r.gitdir + "\n")
		case "--git-dir":
			if !absolute {
				return "", false, false
			}
			b.WriteString(r.gitdir + "\n")
		case "--git-common-dir":
			if !absolute {
				return "", false, false
			}
			b.WriteString(r.common + "\n")
		case "--is-bare-repository":
			b.WriteString("false\n")
		case "--is-inside-work-tree":
			b.WriteString("true\n")
		case "--is-shallow-repository":
			if _, err := os.Lstat(filepath.Join(r.common, "shallow")); err == nil {
				b.WriteString("true\n")
			} else if errors.Is(err, fs.ErrNotExist) {
				b.WriteString("false\n")
			} else {
				return "", false, false
			}
		case "--show-superproject-working-tree":
			if !noRepoAbove(r.top) {
				return "", false, false
			}
		default:
			return "", false, false
		}
	}
	return b.String(), true, true
}

// noRepoAbove is true when no folder above top holds a repository git's discovery could find (so top is no
// submodule and --show-superproject-working-tree prints nothing).
func noRepoAbove(top string) bool {
	info, err := os.Stat(top)
	if err != nil {
		return false
	}
	dev := statDev(info)
	for cur := filepath.Dir(top); ; {
		st, err := os.Stat(cur)
		if err != nil {
			return false
		}
		if statDev(st) != dev {
			return false
		}
		if _, err := os.Lstat(filepath.Join(cur, ".git")); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
		if looksBare(cur) {
			return false
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return true
		}
		cur = parent
	}
}

// refNameRe is the ref names Native resolves: plain components, nothing git's revision syntax would read.
var refNameRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*)*$`)

var hexRe = regexp.MustCompile(`^[0-9a-fA-F]+$`)

// plainRefName is a name Native may look up: no revision syntax, no ".." or ".lock", not an object name or prefix.
func plainRefName(name string) bool {
	if !refNameRe.MatchString(name) || strings.Contains(name, "..") || strings.HasSuffix(name, ".lock") ||
		strings.Contains(name, ".lock/") || strings.HasSuffix(name, ".") || strings.Contains(name, "./") {
		return false
	}
	if hexRe.MatchString(name) && len(name) >= 4 {
		return false
	}
	return true
}

// dwimRules are git's ref_rev_parse_rules.
var dwimRules = []string{"%s", "refs/%s", "refs/tags/%s", "refs/heads/%s", "refs/remotes/%s", "refs/remotes/%s/HEAD"}

// rootRef is git's root ref syntax for a one-level name outside refs/: upper case and underscores.
func rootRef(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if !(c >= 'A' && c <= 'Z') && c != '_' {
			return false
		}
	}
	return true
}

// dwim resolves name as `git rev-parse` does through git's rules; ok is false for an ambiguous name, a pseudo ref
// other than HEAD that exists, or anything Native cannot read.
func (r *nativeRepo) dwim(name string) (oid string, found, ok bool) {
	if !plainRefName(name) || name == "@" {
		return "", false, false
	}
	count := 0
	for _, rule := range dwimRules {
		full := strings.Replace(rule, "%s", name, 1)
		if !strings.HasPrefix(full, "refs/") && !rootRef(full) {
			continue
		}
		v, f, okRead := r.resolveRef(full, 0)
		if !okRead {
			return "", false, false
		}
		if !f {
			continue
		}
		if !strings.HasPrefix(full, "refs/") && full != "HEAD" {
			return "", false, false // FETCH_HEAD, MERGE_HEAD and the like: their files have their own forms
		}
		count++
		if count == 1 {
			oid = v
		}
	}
	if count > 1 {
		return "", false, false
	}
	return oid, count == 1, true
}

// refPlace is the folder a ref lives in: per-worktree refs in the git directory, the rest in the common one.
func (r *nativeRepo) refPlace(full string) (string, bool) {
	switch {
	case strings.HasPrefix(full, "main-worktree/"), strings.HasPrefix(full, "worktrees/"):
		return "", false
	case !strings.HasPrefix(full, "refs/"):
		return r.gitdir, true
	case strings.HasPrefix(full, "refs/worktree/"), strings.HasPrefix(full, "refs/bisect/"),
		strings.HasPrefix(full, "refs/rewritten/"):
		return r.gitdir, true
	}
	return r.common, true
}

// readRaw reads one ref's own value: target is set for a symbolic ref. found is false when there is none.
func (r *nativeRepo) readRaw(full string) (oid, target string, found, ok bool) {
	place, ok := r.refPlace(full)
	if !ok {
		return "", "", false, false
	}
	path := filepath.Join(place, filepath.FromSlash(full))
	lst, err := os.Lstat(path)
	switch {
	case err == nil && lst.Mode().IsRegular():
		content, err := os.ReadFile(path)
		if err != nil {
			return "", "", false, false
		}
		s := string(content)
		if t, isSym := strings.CutPrefix(s, "ref:"); isSym {
			t = strings.TrimSpace(t)
			if !strings.HasPrefix(t, "refs/") || !plainRefName(t) || strings.Count(s, "\n") > 1 {
				return "", "", false, false
			}
			return "", t, true, true
		}
		line := strings.TrimRight(s, "\n")
		if strings.Contains(line, "\n") || !validOID(line) {
			return "", "", false, false
		}
		return strings.ToLower(line), "", true, true
	case err == nil && lst.IsDir():
	case err == nil:
		return "", "", false, false
	case !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR):
		return "", "", false, false
	}
	if place != r.common || !strings.HasPrefix(full, "refs/") {
		return "", "", false, true
	}
	packed, okPacked := r.packedRefs()
	if !okPacked {
		return "", "", false, false
	}
	if v, has := packed[full]; has {
		return v, "", true, true
	}
	return "", "", false, true
}

func validOID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && hexRe.MatchString(s)
}

// resolveRef follows symbolic refs to an object name; found is false for a missing ref or a dangling symbolic one.
func (r *nativeRepo) resolveRef(full string, depth int) (string, bool, bool) {
	if depth > 5 {
		return "", false, false
	}
	oid, target, found, ok := r.readRaw(full)
	if !ok || !found {
		return "", false, ok
	}
	if target != "" {
		return r.resolveRef(target, depth+1)
	}
	return oid, true, true
}

type cachedPackedRefs struct {
	stamp  fileStamp
	packed map[string]string
	ok     bool
}

var packedRefsCache sync.Map // packed-refs path -> cachedPackedRefs

// packedRefs reads packed-refs: refname to object name. The read is kept while the file is the one it was made of; a
// file another process rewrote since (a gc's pack-refs) is read again, as git's files backend does.
func (r *nativeRepo) packedRefs() (map[string]string, bool) {
	defer refReadDone(r.common)
	path := filepath.Join(r.common, "packed-refs")
	stamp, okStamp := stampOf(path)
	if !okStamp {
		return nil, false
	}
	if r.packedRead && stamp == r.packedStamp {
		return r.packed, r.packedOK
	}
	if cached, ok := packedRefsCache.Load(path); ok {
		entry := cached.(cachedPackedRefs)
		if entry.stamp == stamp {
			r.packedRead, r.packedOK, r.packedStamp, r.packed = true, entry.ok, stamp, entry.packed
			return r.packed, r.packedOK
		}
	}
	r.packedRead, r.packedOK, r.packedStamp = true, false, stamp
	r.packed = map[string]string{}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		r.packedOK = true
		packedRefsCache.Store(path, cachedPackedRefs{stamp: stamp, packed: r.packed, ok: true})
		return r.packed, true
	}
	if err != nil {
		return nil, false
	}
	for _, line := range strings.Split(string(content), "\n") {
		switch {
		case line == "", strings.HasPrefix(line, "#"), strings.HasPrefix(line, "^"):
			continue
		}
		oid, name, okLine := strings.Cut(line, " ")
		if !okLine || !validOID(oid) || !strings.HasPrefix(name, "refs/") {
			return nil, false
		}
		r.packed[name] = strings.ToLower(oid)
	}
	r.packedOK = true
	packedRefsCache.Store(path, cachedPackedRefs{stamp: stamp, packed: r.packed, ok: true})
	return r.packed, true
}

// headTarget reads HEAD: its symbolic target, or "" when detached; ok is false for anything else.
func (r *nativeRepo) headTarget() (target string, detachedOID string, ok bool) {
	oid, t, found, okRead := r.readRaw("HEAD")
	if !okRead || !found {
		return "", "", false
	}
	return t, oid, true
}

// showCurrent is `git branch --show-current`.
func (r *nativeRepo) showCurrent() (string, bool, bool) {
	target, _, ok := r.headTarget()
	if !ok {
		return "", false, false
	}
	if target == "" {
		return "", true, true
	}
	branch, isBranch := strings.CutPrefix(target, "refs/heads/")
	if !isBranch {
		return "", false, false
	}
	if _, t2, found, okRead := r.readRaw(target); !okRead || (found && t2 != "") {
		return "", false, false
	}
	return branch + "\n", true, true
}

// abbrevHead is `git rev-parse --abbrev-ref HEAD` (strict, as core.warnAmbiguousRefs's default makes it).
func (r *nativeRepo) abbrevHead() (string, bool, bool) {
	target, _, ok := r.headTarget()
	if !ok {
		return "", false, false
	}
	if target == "" {
		return "HEAD\n", true, true
	}
	if _, found, okRes := r.resolveRef(target, 0); !okRes || !found {
		return "", false, false
	}
	short, isBranch := strings.CutPrefix(target, "refs/heads/")
	if !isBranch {
		return "", false, false
	}
	for i, rule := range dwimRules {
		if i == 3 {
			continue
		}
		full := strings.Replace(rule, "%s", short, 1)
		if !strings.HasPrefix(full, "refs/") && !rootRef(full) {
			continue
		}
		_, found, okRes := r.resolveRef(full, 0)
		if !okRes || found {
			return "", false, false
		}
	}
	return short + "\n", true, true
}

// symbolicRef is `git symbolic-ref [-q] [--short] HEAD`.
func (r *nativeRepo) symbolicRef(args []string) (string, bool, bool) {
	quiet, short := false, false
	name := ""
	for _, a := range args {
		switch {
		case (a == "-q" || a == "--quiet") && !quiet:
			quiet = true
		case a == "--short" && !short:
			short = true
		case a == "HEAD" && name == "":
			name = a
		default:
			return "", false, false
		}
	}
	if name == "" {
		return "", false, false
	}
	target, _, ok := r.headTarget()
	if !ok {
		return "", false, false
	}
	if target == "" {
		if quiet {
			return "", false, true
		}
		return "", false, false
	}
	if short {
		b, isBranch := strings.CutPrefix(target, "refs/heads/")
		if !isBranch {
			return "", false, false
		}
		out, _, okAbbrev := r.abbrevHead()
		if !okAbbrev || out != b+"\n" {
			return "", false, false
		}
		return out, true, true
	}
	return target + "\n", true, true
}

// showRef is `git show-ref --verify [-q|--quiet] <refs/...>`.
func (r *nativeRepo) showRef(args []string) (string, bool, bool) {
	verify, quiet := false, false
	var names []string
	for _, a := range args {
		switch {
		case a == "--verify" && !verify:
			verify = true
		case (a == "-q" || a == "--quiet") && !quiet:
			quiet = true
		case strings.HasPrefix(a, "-"):
			return "", false, false
		default:
			names = append(names, a)
		}
	}
	if !verify || len(names) != 1 || !strings.HasPrefix(names[0], "refs/") || !plainRefName(names[0]) {
		return "", false, false
	}
	oid, found, ok := r.resolveRef(names[0], 0)
	if !ok {
		return "", false, false
	}
	if !found {
		if quiet {
			return "", false, true
		}
		return "", false, false
	}
	// git calls a ref whose object the store lacks a bad ref; only one whose object is here (not in an alternate) is
	// answered
	if has, okHas := r.hasObject(oid); !okHas || !has {
		return "", false, false
	}
	if quiet {
		return "", true, true
	}
	return oid + " " + names[0] + "\n", true, true
}

// forEachRef is `git for-each-ref [--format=<f>] <prefix>...` where the format uses only %(refname) and
// %(objectname) and every pattern is a plain prefix in the common ref store.
func (r *nativeRepo) forEachRef(args []string) (string, bool, bool) {
	format := "%(objectname) %(objecttype)\t%(refname)"
	hasFormat := false
	var patterns []string
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--format=") && !hasFormat:
			format, hasFormat = strings.TrimPrefix(a, "--format="), true
		case strings.HasPrefix(a, "-"):
			return "", false, false
		default:
			patterns = append(patterns, a)
		}
	}
	if !hasFormat {
		return "", false, false
	}
	if len(patterns) == 0 {
		if !r.noWorktreeRefs() {
			return "", false, false
		}
		patterns = []string{"refs/"}
	}
	parts, okFmt := parseRefFormat(format)
	if !okFmt {
		return "", false, false
	}
	for _, p := range patterns {
		trimmed := strings.TrimSuffix(p, "/")
		if !strings.HasPrefix(p, "refs/") || !plainRefName(trimmed) {
			return "", false, false
		}
		if place, _ := r.refPlace(trimmed + "/x"); place != r.common {
			return "", false, false
		}
	}
	refs, syms, ok := r.listRefs()
	if !ok {
		return "", false, false
	}
	names := make([]string, 0, len(refs))
	for name := range refs {
		for _, p := range patterns {
			pre := strings.TrimSuffix(p, "/")
			if name == pre || strings.HasPrefix(name, pre+"/") {
				names = append(names, name)
				break
			}
		}
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		for _, part := range parts {
			switch part {
			case "%(refname)":
				b.WriteString(name)
			case "%(objectname)":
				b.WriteString(refs[name])
			case "%(symref)":
				b.WriteString(syms[name])
			case "%00":
				b.WriteByte(0)
			default:
				b.WriteString(part)
			}
		}
		b.WriteByte('\n')
	}
	return b.String(), true, true
}

// parseRefFormat splits a for-each-ref format into literals and the two atoms Native serves.
func parseRefFormat(f string) ([]string, bool) {
	var parts []string
	for f != "" {
		i := strings.Index(f, "%")
		if i < 0 {
			parts = append(parts, f)
			break
		}
		if i > 0 {
			parts = append(parts, f[:i])
		}
		f = f[i:]
		switch {
		case strings.HasPrefix(f, "%(refname)"):
			parts = append(parts, "%(refname)")
			f = f[len("%(refname)"):]
		case strings.HasPrefix(f, "%(objectname)"):
			parts = append(parts, "%(objectname)")
			f = f[len("%(objectname)"):]
		case strings.HasPrefix(f, "%(symref)"):
			parts = append(parts, "%(symref)")
			f = f[len("%(symref)"):]
		case strings.HasPrefix(f, "%00"):
			parts = append(parts, "%00")
			f = f[len("%00"):]
		default:
			return nil, false
		}
	}
	return parts, true
}

// afterRefRead is a test's step, called after listRefs' loose walk and after every read of packed-refs (in
// packedRefs, wherever it is called from), so a step that runs on the first call lands between listRefs' two reads
// whichever comes first (nil outside tests).
var afterRefRead atomic.Pointer[func(common string)]

func refReadDone(common string) {
	if hook := afterRefRead.Load(); hook != nil {
		(*hook)(common)
	}
}

// listRefs is every ref of the common store (loose over packed), resolved, with the target of each symbolic one; ok is
// false on a broken or dangling ref.
func (r *nativeRepo) listRefs() (map[string]string, map[string]string, bool) {
	// the loose refs first and packed-refs after, as git's files backend reads them: a pack-refs writes packed-refs
	// before it removes the loose files, so a ref the walk missed is in the read that follows it
	syms := map[string]string{}
	out := map[string]string{}
	refsDir := filepath.Join(r.common, "refs")
	failed := false
	walkErr := filepath.WalkDir(refsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			failed = true
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(r.common, path)
		name := filepath.ToSlash(rel)
		if d.IsDir() {
			if name == "refs/worktree" || name == "refs/bisect" || name == "refs/rewritten" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !plainRefName(name) {
			failed = true
			return filepath.SkipAll
		}
		oid, target, found, okRaw := r.readRaw(name)
		if !okRaw || !found {
			failed = true
			return filepath.SkipAll
		}
		if target != "" {
			resolved, has, okRes := r.resolveRef(target, 0)
			if !okRes || !has {
				failed = true
				return filepath.SkipAll
			}
			oid = resolved
			syms[name] = target
		}
		out[name] = oid
		return nil
	})
	if walkErr != nil || failed {
		return nil, nil, false
	}
	refReadDone(r.common)
	packed, ok := r.packedRefs()
	if !ok {
		return nil, nil, false
	}
	for k, v := range packed {
		if _, loose := out[k]; !loose {
			out[k] = v
		}
	}
	return out, syms, true
}

// noWorktreeRefs is true when this worktree has no refs of its own (refs/worktree, refs/bisect, refs/rewritten),
// which a listing of every ref would also hold.
func (r *nativeRepo) noWorktreeRefs() bool {
	for _, d := range []string{"refs/worktree", "refs/bisect", "refs/rewritten"} {
		for _, place := range []string{r.gitdir, r.common} {
			if _, err := os.Lstat(filepath.Join(place, filepath.FromSlash(d))); !errors.Is(err, fs.ErrNotExist) {
				return false
			}
		}
	}
	return true
}

// worktreeList is `git worktree list --porcelain`: the main worktree, then each linked one in the order git reads
// the worktrees folder. ok is false for a locked, prunable or unusual worktree.
func (r *nativeRepo) worktreeList() (string, bool, bool) {
	mainTop, isTop := strings.CutSuffix(r.common, "/.git")
	if !isTop {
		return "", false, false
	}
	var b strings.Builder
	if !r.writeWorktree(&b, mainTop, r.common) {
		return "", false, false
	}
	wtDir := filepath.Join(r.common, "worktrees")
	f, err := os.Open(wtDir)
	if errors.Is(err, fs.ErrNotExist) {
		return b.String(), true, true
	}
	if err != nil {
		return "", false, false
	}
	names, err := f.Readdirnames(-1)
	_ = f.Close()
	if err != nil {
		return "", false, false
	}
	type linkedWT struct{ top, dir string }
	var linked []linkedWT
	for _, id := range names {
		dir := filepath.Join(wtDir, id)
		st, err := os.Lstat(dir)
		if err != nil || !st.IsDir() {
			continue
		}
		for _, marker := range []string{"locked", "prunable"} {
			if _, err := os.Lstat(filepath.Join(dir, marker)); !errors.Is(err, fs.ErrNotExist) {
				return "", false, false
			}
		}
		content, err := os.ReadFile(filepath.Join(dir, "gitdir"))
		if err != nil {
			return "", false, false
		}
		path := strings.TrimRight(string(content), " \t\r\n")
		if !filepath.IsAbs(path) || strings.Contains(path, "\n") {
			return "", false, false
		}
		if _, err := os.Stat(path); err != nil {
			return "", false, false
		}
		top, ok := strings.CutSuffix(path, "/.git")
		if !ok {
			return "", false, false
		}
		linked = append(linked, linkedWT{top, dir})
	}
	// git lists the linked worktrees sorted by path (fspathcmp: without case under core.ignorecase).
	exact := append([]linkedWT(nil), linked...)
	sort.SliceStable(exact, func(i, j int) bool { return exact[i].top < exact[j].top })
	folded := append([]linkedWT(nil), linked...)
	sort.SliceStable(folded, func(i, j int) bool { return asciiLower(folded[i].top) < asciiLower(folded[j].top) })
	order := exact
	for i := range exact {
		if exact[i] != folded[i] {
			ignore, known := r.localBool("core.ignorecase")
			if !known {
				return "", false, false
			}
			if ignore {
				order = folded
			}
			break
		}
	}
	for _, wt := range order {
		if !r.writeWorktree(&b, wt.top, wt.dir) {
			return "", false, false
		}
	}
	return b.String(), true, true
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// localBool is the last value of a boolean key in the repository's config; known is false when it is not set there
// or is not a plain boolean.
func (r *nativeRepo) localBool(key string) (value, known bool) {
	for _, e := range r.config {
		if e.name != key {
			continue
		}
		switch {
		case !e.hasValue:
			value, known = true, true
		case configFalse(e.value):
			value, known = false, true
		default:
			switch strings.ToLower(e.value) {
			case "true", "yes", "on", "1":
				value, known = true, true
			default:
				value, known = false, false
			}
		}
	}
	return value, known
}

func (r *nativeRepo) writeWorktree(b *strings.Builder, top, gitdir string) bool {
	content, err := os.ReadFile(filepath.Join(gitdir, "HEAD"))
	if err != nil {
		return false
	}
	s := strings.TrimRight(string(content), "\n")
	if strings.Contains(s, "\n") {
		return false
	}
	b.WriteString("worktree " + top + "\n")
	if t, isSym := strings.CutPrefix(s, "ref: "); isSym {
		if !strings.HasPrefix(t, "refs/heads/") || !plainRefName(t) {
			return false
		}
		oid, found, ok := r.resolveRef(t, 0)
		if !ok {
			return false
		}
		if !found {
			oid = strings.Repeat("0", r.hashLen())
		}
		b.WriteString("HEAD " + oid + "\nbranch " + t + "\n\n")
		return true
	}
	if !validOID(s) {
		return false
	}
	b.WriteString("HEAD " + strings.ToLower(s) + "\ndetached\n\n")
	return true
}

func (r *nativeRepo) hashLen() int {
	for _, e := range r.config {
		if e.name == "extensions.objectformat" && strings.EqualFold(e.value, "sha256") {
			return 64
		}
	}
	return 40
}

// indexEntry is one entry of the index file: its path, mode, object name and stage.
type indexEntry struct {
	path  string
	mode  uint32
	oid   string
	stage int
}

// readIndex reads the work tree's index file (version 2, 3 or 4, SHA-1) as git does; ok is false for anything Native
// does not read the same way: another object format, a split or sparse index, an unmerged path, a damaged file.
func (r *nativeRepo) readIndex() ([]indexEntry, bool) {
	if r.hashLen() != 40 {
		return nil, false
	}
	raw, err := os.ReadFile(filepath.Join(r.gitdir, "index"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true // no index: nothing is staged
	}
	if err != nil || len(raw) < 12+20 || string(raw[:4]) != "DIRC" {
		return nil, false
	}
	body, sum := raw[:len(raw)-20], raw[len(raw)-20:]
	if !bytes.Equal(sum, make([]byte, 20)) { // index.skipHash leaves it zero
		if got := sha1.Sum(body); !bytes.Equal(got[:], sum) {
			return nil, false
		}
	}
	version := binary.BigEndian.Uint32(body[4:8])
	if version < 2 || version > 4 {
		return nil, false
	}
	count := int(binary.BigEndian.Uint32(body[8:12]))
	entries := make([]indexEntry, 0, count)
	at, prev := 12, ""
	for i := 0; i < count; i++ {
		start := at
		if at+62 > len(body) {
			return nil, false
		}
		mode := binary.BigEndian.Uint32(body[at+24 : at+28])
		oid := hex.EncodeToString(body[at+40 : at+60])
		flags := binary.BigEndian.Uint16(body[at+60 : at+62])
		at += 62
		if flags&0x4000 != 0 {
			if version < 3 || at+2 > len(body) {
				return nil, false
			}
			at += 2
		}
		var name string
		if version == 4 {
			strip, n := 0, 0
			for {
				if at >= len(body) || n > 4 {
					return nil, false
				}
				c := body[at]
				at++
				strip = strip<<7 | int(c&0x7f)
				n++
				if c&0x80 == 0 {
					break
				}
				strip++ // git's offset varint: each continuation adds one
			}
			end := bytes.IndexByte(body[at:], 0)
			if strip > len(prev) || end < 0 {
				return nil, false
			}
			name = prev[:len(prev)-strip] + string(body[at:at+end])
			at += end + 1
		} else {
			end := bytes.IndexByte(body[at:], 0)
			if end < 0 {
				return nil, false
			}
			name = string(body[at : at+end])
			at = start + ((at - start + end + 8) &^ 7)
			if at > len(body) {
				return nil, false
			}
		}
		stage := int(flags>>12) & 3
		if stage != 0 || mode&0o170000 == 0o040000 || name == "" {
			return nil, false // an unmerged path, or a sparse index's folder
		}
		if n := int(flags & 0xfff); n != 0xfff && n != len(name) {
			return nil, false
		}
		entries = append(entries, indexEntry{path: name, mode: mode, oid: oid, stage: stage})
		prev = name
	}
	for at+8 <= len(body) { // the extensions: a split index (link) or a sparse one (sdir) reads otherwise
		sig := string(body[at : at+4])
		size := int(binary.BigEndian.Uint32(body[at+4 : at+8]))
		if sig == "link" || sig == "sdir" || size < 0 || at+8+size > len(body) {
			return nil, false
		}
		at += 8 + size
	}
	if at != len(body) {
		return nil, false
	}
	return entries, true
}

// lsFiles is `git ls-files [-z] [-c|--cached] [-s|--stage] [-- <pathspec>...]` at the work tree's top, each pathspec
// "." or a literal path (":(literal)<p>", ":(icase,literal)<p>", or a plain one with no wildcard or magic).
func (r *nativeRepo) lsFiles(args []string) (string, bool, bool) {
	if r.cwd != r.top {
		return "", false, false // below the top git lists and names paths relative to the folder
	}
	nul, stage := false, false
	i := 0
flags:
	for ; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--":
			i++
			break flags
		case a == "-z" && !nul:
			nul = true
		case a == "-c" || a == "--cached":
		case (a == "-s" || a == "--stage") && !stage:
			stage = true
		default:
			return "", false, false
		}
	}
	type spec struct {
		path  string
		icase bool
		all   bool
	}
	var specs []spec
	for _, a := range args[i:] {
		switch {
		case a == ".":
			specs = append(specs, spec{all: true})
		case strings.HasPrefix(a, ":(literal)"):
			specs = append(specs, spec{path: a[len(":(literal)"):]})
		case strings.HasPrefix(a, ":(icase,literal)"):
			specs = append(specs, spec{path: a[len(":(icase,literal)"):], icase: true})
		case a != "" && !strings.HasPrefix(a, ":") && !strings.ContainsAny(a, "*?[\\"):
			specs = append(specs, spec{path: a})
		default:
			return "", false, false
		}
	}
	for _, sp := range specs {
		if !sp.all && (sp.path == "" || strings.HasPrefix(sp.path, "/") || strings.HasSuffix(sp.path, "/") ||
			strings.Contains(sp.path, "//") || slices.Contains(strings.Split(sp.path, "/"), "..") ||
			slices.Contains(strings.Split(sp.path, "/"), ".")) {
			return "", false, false
		}
	}
	entries, ok := r.readIndex()
	if !ok {
		return "", false, false
	}
	fold := func(s string, on bool) string {
		if on {
			return asciiLower(s)
		}
		return s
	}
	var b strings.Builder
	for _, e := range entries {
		if e.mode == 0o160000 { // git refuses a pathspec inside a submodule
			for _, sp := range specs {
				if !sp.all && strings.HasPrefix(fold(sp.path, sp.icase), fold(e.path, sp.icase)+"/") {
					return "", false, false
				}
			}
		}
		match := len(specs) == 0
		for _, sp := range specs {
			p, q := fold(e.path, sp.icase), fold(sp.path, sp.icase)
			if sp.all || p == q || strings.HasPrefix(p, q+"/") {
				match = true
				break
			}
		}
		if !match {
			continue
		}
		if !nul {
			for _, c := range []byte(e.path) {
				if c < 0x20 || c == '"' || c == '\\' || c >= 0x7f {
					return "", false, false // git quotes it
				}
			}
		}
		if stage {
			fmt.Fprintf(&b, "%06o %s %d\t", e.mode, e.oid, e.stage)
		}
		b.WriteString(e.path)
		if nul {
			b.WriteByte(0)
		} else {
			b.WriteByte('\n')
		}
	}
	return b.String(), true, true
}

// lsTree is `git ls-tree -r [--full-tree] [--name-only] [-z] <tree-ish> [--] [<path>...]` over a SHA-1 repository's
// object files: every blob and gitlink below the tree in git's order, with plain paths as prefixes (a path names a file
// or a folder; one ending in "/" only a folder). Anything else (no -r, a pattern, a name git quotes, a tree-ish it
// cannot read) is git's.
func (r *nativeRepo) lsTree(args []string) (string, bool, bool) {
	recurse, full, nameOnly, nul := false, false, false, false
	i := 0
	for ; i < len(args) && strings.HasPrefix(args[i], "-") && args[i] != "--"; i++ {
		switch args[i] {
		case "-r":
			recurse = true
		case "--full-tree":
			full = true
		case "--name-only", "--name-status":
			nameOnly = true
		case "-z":
			nul = true
		default:
			return "", false, false
		}
	}
	if !recurse || i >= len(args) || args[i] == "--" || (!full && r.cwd != r.top) || r.hashLen() != 40 {
		return "", false, false
	}
	rev := args[i]
	var specs []string
	rest := args[i+1:]
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	for _, sp := range rest {
		if sp == "" || sp == "--" || strings.HasPrefix(sp, ":") || strings.HasPrefix(sp, "/") || strings.ContainsAny(sp, "*?[\\") ||
			strings.Contains(sp, "//") {
			return "", false, false
		}
		for _, part := range strings.Split(strings.TrimSuffix(sp, "/"), "/") {
			if part == "." || part == ".." || part == "" {
				return "", false, false
			}
		}
		specs = append(specs, sp)
	}
	oid, missing, ok := r.revObject(rev)
	if !ok || missing {
		return "", false, false
	}
	if oid, ok = r.peelTo(oid, "tree"); !ok {
		return "", false, false
	}
	// wanted says whether the specs take path (a file, or a folder when tree) and whether one reaches below it
	wanted := func(path string, tree bool) (take, below bool) {
		if len(specs) == 0 {
			return true, true
		}
		for _, sp := range specs {
			dirOnly := strings.HasSuffix(sp, "/")
			sp = strings.TrimSuffix(sp, "/")
			switch {
			case path == sp && (tree || !dirOnly), strings.HasPrefix(path, sp+"/"):
				take = true
			case tree && strings.HasPrefix(sp, path+"/"):
				below = true
			}
		}
		return take, take || below
	}
	var b strings.Builder
	var walk func(tree, prefix string, taken bool) bool
	walk = func(tree, prefix string, taken bool) bool {
		entries, okTree := r.treeOf(tree)
		if !okTree {
			return false
		}
		for _, e := range entries {
			path := joinTreePath(prefix, e.Name)
			take, below := taken, taken
			if !taken {
				take, below = wanted(path, e.isTree())
			}
			if e.isTree() {
				if below && !walk(e.OID, path, take) {
					return false
				}
				continue
			}
			if !take {
				continue
			}
			if !nul {
				for _, c := range []byte(path) {
					if c < 0x20 || c == '"' || c == '\\' || c >= 0x7f {
						return false // git quotes it
					}
				}
			}
			if !nameOnly {
				mode, err := strconv.ParseUint(e.Mode, 8, 32)
				if err != nil {
					return false
				}
				fmt.Fprintf(&b, "%06o %s %s\t", mode, entryType(e.Mode), e.OID)
			}
			b.WriteString(path)
			if nul {
				b.WriteByte(0)
			} else {
				b.WriteByte('\n')
			}
		}
		return true
	}
	if !walk(oid, "", false) {
		return "", false, false
	}
	return b.String(), true, true
}

// cfgEntry is one config entry: name is section(.subsection).key with section and key lowercased.
type cfgEntry struct {
	name     string
	value    string
	hasValue bool
}

// parseConfigEntries reads a config file as git does; anything it does not understand is an error.
func parseConfigEntries(content []byte) ([]cfgEntry, error) {
	var out []cfgEntry
	section := ""
	pending := ""
	for _, raw := range strings.Split(string(content), "\n") {
		line := pending + strings.TrimSuffix(raw, "\r")
		pending = ""
		rest := strings.TrimLeft(line, " \t")
		if rest == "" || rest[0] == '#' || rest[0] == ';' {
			continue
		}
		if rest[0] == '[' {
			name, after, err := configHeader(rest)
			if err != nil {
				return nil, err
			}
			section = name
			rest = strings.TrimLeft(after, " \t")
			if rest == "" || rest[0] == '#' || rest[0] == ';' {
				continue
			}
		}
		key, value, hasValue, more, err := configEntry(rest)
		if err != nil {
			return nil, err
		}
		if more {
			pending = line[:len(line)-1]
			continue
		}
		if section == "" || !isAlpha(key[0]) {
			return nil, errNoMemo
		}
		out = append(out, cfgEntry{name: section + "." + strings.ToLower(key), value: value, hasValue: hasValue})
	}
	if pending != "" {
		return nil, errNoMemo
	}
	return out, nil
}

func isAlpha(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// configHeader reads `[name]`, `[name "sub"]` or `[name.sub]` and returns the section's full name (the name, and a
// dotted subsection, lowercased; a quoted subsection as written) and what follows the bracket.
func configHeader(line string) (string, string, error) {
	i := 1
	for i < len(line) && (line[i] == '-' || line[i] == '.' || isAlpha(line[i]) || (line[i] >= '0' && line[i] <= '9')) {
		i++
	}
	name := strings.ToLower(line[1:i])
	if name == "" || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") || strings.Contains(name, "..") {
		return "", "", errNoMemo
	}
	if i < len(line) && line[i] == ']' {
		return name, line[i+1:], nil
	}
	if strings.Contains(name, ".") {
		return "", "", errNoMemo
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || line[i] != '"' {
		return "", "", errNoMemo
	}
	i++
	var sub strings.Builder
	for ; i < len(line) && line[i] != '"'; i++ {
		c := line[i]
		if c == '\\' {
			i++
			if i >= len(line) {
				return "", "", errNoMemo
			}
			c = line[i]
		}
		if c == '\n' || c == 0 {
			return "", "", errNoMemo
		}
		sub.WriteByte(c)
	}
	if i+1 >= len(line) || line[i] != '"' || line[i+1] != ']' {
		return "", "", errNoMemo
	}
	return name + "." + sub.String(), line[i+2:], nil
}

// configFiles are the files git reads for config, in order (system, global, the repository's), each with its
// entries; ok is false when one cannot be read or the system file cannot be named without git.
func (r *nativeRepo) configFiles(vars map[string]string) ([]cfgEntry, bool) {
	var files []string
	if !envTrue(vars["GIT_CONFIG_NOSYSTEM"]) {
		built, okBuilt := gitBuildFiles(r.git)
		if !okBuilt {
			return nil, false
		}
		files = append(files, built.builtin...) // read before the system file, whatever GIT_CONFIG_SYSTEM says
		if v, set := vars["GIT_CONFIG_SYSTEM"]; !set {
			files = append(files, built.system)
		} else if v != "" && v != os.DevNull {
			files = append(files, v)
		}
	}
	if v, set := vars["GIT_CONFIG_GLOBAL"]; set {
		if v != "" && v != os.DevNull {
			if !filepath.IsAbs(v) {
				return nil, false
			}
			files = append(files, v)
		}
	} else {
		home := vars["HOME"]
		if home == "" {
			return nil, false
		}
		xdg := vars["XDG_CONFIG_HOME"]
		if xdg == "" {
			xdg = filepath.Join(home, ".config")
		}
		files = append(files, filepath.Join(xdg, "git", "config"), filepath.Join(home, ".gitconfig"))
	}
	var all []cfgEntry
	for _, f := range files {
		content, err := os.ReadFile(f)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, false
		}
		entries, err := parseConfigEntries(content)
		if err != nil {
			return nil, false
		}
		for _, e := range entries {
			if s, _, _ := strings.Cut(e.name, "."); s == "include" || s == "includeif" {
				return nil, false
			}
		}
		all = append(all, entries...)
	}
	all = append(all, r.config...)
	if n := vars["GIT_CONFIG_COUNT"]; n != "" {
		count, err := strconv.Atoi(n)
		if err != nil || count < 0 {
			return nil, false
		}
		for i := 0; i < count; i++ {
			key, okKey := canonicalConfigKey(vars["GIT_CONFIG_KEY_"+strconv.Itoa(i)])
			if !okKey {
				return nil, false
			}
			all = append(all, cfgEntry{name: key, value: vars["GIT_CONFIG_VALUE_"+strconv.Itoa(i)], hasValue: true})
		}
	}
	return all, true
}

// buildFiles are the config files a git program reads besides the global, local and named ones: builtin, the files
// its build reads first even when GIT_CONFIG_SYSTEM names another (Apple's git reads its share/git-core/gitconfig),
// and system, the system file it reads when GIT_CONFIG_SYSTEM is not set.
type buildFiles struct {
	mu      sync.Mutex
	asked   bool // a probe ran to its end (a slow one is not remembered)
	builtin []string
	system  string
	ok      bool
}

var gitBuildFileSets sync.Map // git program path -> *buildFiles

// gitBuildFiles learns a git program's buildFiles once per process, from two runs of it in an empty folder with an empty
// HOME and no global or system file: `git config --list --show-origin -z` (every file it still reads is a builtin) and
// `git var GIT_CONFIG_SYSTEM`. ok is false when either cannot say.
func gitBuildFiles(gitPath string) (*buildFiles, bool) {
	return gitBuildFilesWithin(gitPath, probeTimeout)
}

// gitBuildFilesWithin is gitBuildFiles with each probe bounded by timeout.
func gitBuildFilesWithin(gitPath string, timeout time.Duration) (*buildFiles, bool) {
	v, _ := gitBuildFileSets.LoadOrStore(gitPath, &buildFiles{})
	b := v.(*buildFiles)
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.asked {
		b.asked = b.learn(gitPath, timeout)
	}
	return b, b.ok
}

// learn runs gitBuildFiles' two probes; it is false when one ran past timeout, so nothing is remembered.
func (b *buildFiles) learn(gitPath string, timeout time.Duration) (finished bool) {
	b.builtin, b.system, b.ok = nil, "", false
	slow := false
	func() {
		tmp, err := os.MkdirTemp("", "zn-gitbuild-")
		if err != nil {
			return
		}
		defer os.RemoveAll(tmp)
		if tmp, err = filepath.EvalSymlinks(tmp); err != nil {
			return
		}
		env := []string{"HOME=" + tmp, "PATH=/usr/bin:/bin", "GIT_CONFIG_SYSTEM=" + os.DevNull, "GIT_CONFIG_GLOBAL=" + os.DevNull,
			"GIT_CEILING_DIRECTORIES=" + filepath.Dir(tmp)}
		ask := func(env []string, args ...string) (string, bool) {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			cmd := exec.CommandContext(ctx, gitPath, args...)
			cmd.Args[0] = "git"
			cmd.Dir, cmd.Env, cmd.WaitDelay = tmp, env, time.Second
			out, err := cmd.Output()
			if ctx.Err() != nil {
				slow = true
				return "", false
			}
			return string(out), err == nil
		}
		list, okList := ask(env, "config", "--list", "--show-origin", "-z")
		if !okList {
			return
		}
		seen := map[string]bool{}
		fields := strings.Split(list, "\x00")
		for i := 0; i+1 < len(fields); i += 2 {
			name, isFile := strings.CutPrefix(fields[i], "file:")
			if !isFile || !filepath.IsAbs(name) {
				return
			}
			if !seen[name] {
				seen[name] = true
				b.builtin = append(b.builtin, name)
			}
		}
		// the system file's name is asked without GIT_CONFIG_SYSTEM, which `git var` would only echo back
		sys, okSys := ask(slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
			return strings.HasPrefix(kv, "GIT_CONFIG_SYSTEM=")
		}), "var", "GIT_CONFIG_SYSTEM")
		sys = strings.TrimSuffix(sys, "\n")
		if !okSys || !filepath.IsAbs(sys) || strings.Contains(sys, "\n") {
			return
		}
		b.system, b.ok = sys, true
	}()
	if slow {
		b.builtin, b.system, b.ok = nil, "", false
	}
	return !slow
}

// configQuery is `git config [--local] [-z] [--bool|--type=bool] (--get <key>|--get-regexp <re>|--list|-l)`.
func (r *nativeRepo) configQuery(args []string, vars map[string]string, pairs []string) (string, bool, bool) {
	local, nul, boolean, origin, includes := false, false, false, false, false
	action, operand := "", ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--local" && !local:
			local = true
		case a == "--show-origin" && !origin:
			origin = true
		case a == "--includes" && !includes:
			includes = true // no file Native reads holds an include
		case (a == "-z" || a == "--null") && !nul:
			nul = true
		case (a == "--bool" || a == "--type=bool") && !boolean:
			boolean = true
		case (a == "--list" || a == "-l") && action == "":
			action = "list"
		case (a == "--get" || a == "--get-regexp") && action == "" && i+1 < len(args):
			action, operand = a, args[i+1]
			i++
		default:
			return "", false, false
		}
	}
	var entries []cfgEntry
	if local {
		entries = r.config
	} else {
		var ok bool
		if entries, ok = r.configFiles(vars); !ok {
			return "", false, false
		}
		for _, p := range pairs {
			k, v, hasValue := strings.Cut(p, "=")
			key, okKey := canonicalConfigKey(k)
			if !okKey {
				return "", false, false
			}
			entries = append(entries, cfgEntry{name: key, value: v, hasValue: hasValue})
		}
	}
	prefix := ""
	if origin {
		if !local || action != "list" || !nul {
			return "", false, false
		}
		name, okName := r.localConfigName()
		if !okName {
			return "", false, false
		}
		prefix = "file:" + name + "\x00"
	}
	switch action {
	case "list":
		if boolean {
			return "", false, false
		}
		var b strings.Builder
		for _, e := range entries {
			b.WriteString(prefix)
			switch {
			case nul && e.hasValue:
				b.WriteString(e.name + "\n" + e.value + "\x00")
			case nul:
				b.WriteString(e.name + "\x00")
			case strings.Contains(e.value, "\n"):
				return "", false, false
			case e.hasValue:
				b.WriteString(e.name + "=" + e.value + "\n")
			default:
				b.WriteString(e.name + "\n")
			}
		}
		return b.String(), true, true
	case "--get":
		key, okKey := canonicalConfigKey(operand)
		if !okKey || nul {
			return "", false, false
		}
		var last *cfgEntry
		for i := range entries {
			if entries[i].name == key {
				last = &entries[i]
			}
		}
		if last == nil {
			return "", false, true
		}
		if !last.hasValue {
			return "", false, false
		}
		v := last.value
		if boolean {
			switch strings.ToLower(v) {
			case "true", "yes", "on", "1":
				v = "true"
			case "false", "no", "off", "0", "":
				v = "false"
			default:
				return "", false, false
			}
		}
		if strings.Contains(v, "\n") {
			return "", false, false
		}
		return v + "\n", true, true
	case "--get-regexp":
		if boolean || nul || !regexp.MustCompile(`^[\^$A-Za-z0-9_.\\()|-]+$`).MatchString(operand) {
			return "", false, false
		}
		re, err := regexp.Compile(operand)
		if err != nil {
			return "", false, false
		}
		var b strings.Builder
		any := false
		for _, e := range entries {
			if !re.MatchString(e.name) {
				continue
			}
			any = true
			if strings.Contains(e.value, "\n") {
				return "", false, false
			}
			if e.hasValue {
				b.WriteString(e.name + " " + e.value + "\n")
			} else {
				b.WriteString(e.name + "\n")
			}
		}
		if !any {
			return "", false, true
		}
		return b.String(), true, true
	}
	return "", false, false
}

// localConfigName is the name git gives the repository's config file in --show-origin: ".git/config" in a main
// worktree whose .git is a folder (git works from the top), else the common folder's config by its full path.
func (r *nativeRepo) localConfigName() (string, bool) {
	if !r.linked {
		if r.gitdir != filepath.Join(r.top, ".git") {
			return "", false
		}
		return ".git/config", true
	}
	return filepath.Join(r.common, "config"), true
}

// canonicalConfigKey lowercases a key's section and name and keeps its subsection; ok is false for a malformed key.
func canonicalConfigKey(key string) (string, bool) {
	first := strings.Index(key, ".")
	last := strings.LastIndex(key, ".")
	if first <= 0 || last == len(key)-1 {
		return "", false
	}
	section, name := key[:first], key[last+1:]
	for i := 0; i < len(section); i++ {
		c := section[i]
		if !(c == '-' || isAlpha(c) || (c >= '0' && c <= '9')) {
			return "", false
		}
	}
	if !isAlpha(name[0]) {
		return "", false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !(c == '-' || isAlpha(c) || (c >= '0' && c <= '9')) {
			return "", false
		}
	}
	if first == last {
		return strings.ToLower(section) + "." + strings.ToLower(name), true
	}
	sub := key[first+1 : last]
	if strings.ContainsAny(sub, "\n\x00") {
		return "", false
	}
	return strings.ToLower(section) + "." + sub + "." + strings.ToLower(name), true
}

// remoteQuery is `git remote` (the names, sorted) and `git remote get-url [--push] <name>`.
func (r *nativeRepo) remoteQuery(args []string, vars map[string]string) (string, bool, bool) {
	entries, ok := r.configFiles(vars)
	if !ok || !r.noLegacyRemotes() {
		return "", false, false
	}
	if len(args) == 0 {
		seen := map[string]bool{}
		var names []string
		for _, e := range entries {
			rest, isRemote := strings.CutPrefix(e.name, "remote.")
			if !isRemote {
				continue
			}
			i := strings.LastIndex(rest, ".")
			if i <= 0 {
				continue
			}
			name := rest[:i]
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		for _, n := range names {
			if !r.remoteHasURL(entries, n) {
				return "", false, false
			}
		}
		sort.Strings(names)
		if len(names) == 0 {
			return "", true, true
		}
		return strings.Join(names, "\n") + "\n", true, true
	}
	push, all := false, false
	if args[0] != "get-url" {
		return "", false, false
	}
	rest := args[1:]
	for len(rest) > 1 {
		switch {
		case rest[0] == "--push" && !push:
			push = true
		case rest[0] == "--all" && !all:
			all = true
		default:
			return "", false, false
		}
		rest = rest[1:]
	}
	if len(rest) != 1 || strings.HasPrefix(rest[0], "-") {
		return "", false, false
	}
	urls, configured, okURL := r.remoteURLs(rest[0], push, vars)
	if !okURL || !configured {
		return "", false, false
	}
	if !all {
		urls = urls[:1]
	}
	return strings.Join(urls, "\n") + "\n", true, true
}

func (r *nativeRepo) remoteHasURL(entries []cfgEntry, name string) bool {
	for _, e := range entries {
		if e.name == "remote."+name+".url" && e.hasValue {
			return true
		}
	}
	return false
}

// noLegacyRemotes is true when no remote is defined in the remotes or branches folders, which git also reads.
func (r *nativeRepo) noLegacyRemotes() bool {
	for _, d := range []string{"remotes", "branches"} {
		ents, err := os.ReadDir(filepath.Join(r.common, d))
		if err == nil && len(ents) > 0 {
			return false
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	return true
}

// remoteURLs are a remote's URLs as git prints them when no url.<base>.insteadOf rewrites them: its push URLs for push
// when it has any, else its URLs; a name no config or remotes file configures is its own URL (configured false). ok
// is false when git might print something else.
func (r *nativeRepo) remoteURLs(name string, push bool, vars map[string]string) (urls []string, configured, ok bool) {
	if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, "\n\x00") {
		return nil, false, false
	}
	entries, okFiles := r.configFiles(vars)
	if !okFiles || !r.noLegacyRemotes() {
		return nil, false, false
	}
	var pushURLs []string
	for _, e := range entries {
		if strings.HasPrefix(e.name, "url.") {
			return nil, false, false
		}
		if !strings.HasPrefix(e.name, "remote."+name+".") || strings.Count(e.name[len("remote."+name+"."):], ".") != 0 {
			continue
		}
		configured = true
		switch e.name {
		case "remote." + name + ".url":
			if !e.hasValue {
				return nil, false, false
			}
			urls = append(urls, e.value)
		case "remote." + name + ".pushurl":
			if !e.hasValue {
				return nil, false, false
			}
			pushURLs = append(pushURLs, e.value)
		}
	}
	if !configured {
		if !plainRefName(name) && !filepath.IsAbs(name) {
			return nil, false, false
		}
		return []string{name}, false, true
	}
	if push && len(pushURLs) > 0 {
		urls = pushURLs
	}
	if len(urls) == 0 {
		return nil, false, false
	}
	for _, u := range urls {
		if u == "" || strings.Contains(u, "\n") {
			return nil, false, false
		}
	}
	return urls, true, true
}

// FetchAnswer answers a quiet fetch from a local origin without a process when git's outcome is sure (f0643): nothing
// (code 0) when it would change no ref, and git's refusal (code 128) when a source named in full is not on the remote,
// which git checks before it changes anything. The fetch is `fetch -q|--quiet [--no-tags] <remote> <refspec>...` from a
// repository on this machine (a path, or a remote whose one URL is a path) owned by this user; it changes no ref when
// every source ref exists there and already has its value at its destination here (the explicit one, and the
// remote-tracking ref the remote's configured refspecs map it to), no tag would be followed, and no prune, mirror, tag
// option, transfer or upload-pack setting is configured. A skipped fetch leaves only FETCH_HEAD unwritten. ok is false
// otherwise, and whenever Native cannot read something: the caller runs git.
func FetchAnswer(dir string, env []string, args []string) (stderr string, code int, err error, ok bool) {
	return FetchAnswerWithContext(context.Background(), dir, env, args)
}

// FetchAnswerWithContext answers a quiet local fetch using ctx's session canonicalDir and nativeRepo caches when present.
func FetchAnswerWithContext(ctx context.Context, dir string, env []string, args []string) (stderr string, code int, err error, ok bool) {
	missing, ok := fetchOutcomeCtx(ctx, dir, env, args)
	switch {
	case !ok:
		return "", 0, nil, false
	case missing != "":
		exit := exitStatus(128)
		if exit == nil {
			return "", 0, nil, false
		}
		return "fatal: couldn't find remote ref " + missing + "\n", 128, exit, true
	}
	return "", 0, nil, true
}

// fetchOutcomeCtx is the fetch's outcome when it is sure: missing names the first source in full the remote lacks, and is
// empty when the fetch would change no ref.
func fetchOutcomeCtx(ctx context.Context, dir string, env []string, args []string) (missing string, ok bool) {
	if env == nil {
		env = osEnviron()
	}
	vars := lastValues(env)
	if !nativeEnvOK(vars) || len(args) < 3 || args[0] != "fetch" {
		return "", false
	}
	quiet, noTags, i := false, false, 1
	for ; i < len(args) && strings.HasPrefix(args[i], "-"); i++ {
		switch args[i] {
		case "-q", "--quiet":
			quiet = true
		case "--no-tags":
			noTags = true
		default:
			return "", false
		}
	}
	if !quiet || i+1 >= len(args) {
		return "", false
	}
	remote, specs := args[i], args[i+1:]
	gitPath, ok := readGitCtx(ctx, dir, env, vars, args)
	if !ok {
		return "", false
	}
	cwd, ok := sessionCanonicalDir(ctx, dir)
	if !ok {
		return "", false
	}
	ceiling, ok := ceilingOfCtx(ctx, cwd, vars)
	if !ok {
		return "", false
	}
	local, release, ok := acquireSessionRepo(ctx, cwd, ceiling)
	if !ok {
		return "", false
	}
	defer release()
	local.git = gitPath
	entries, ok := local.configFiles(vars)
	if !ok {
		return "", false
	}
	named := !filepath.IsAbs(remote)
	var maps [][2]string
	for _, e := range entries {
		switch {
		case strings.HasPrefix(e.name, "fetch.prune"), strings.HasPrefix(e.name, "url."), e.name == "fetch.recursesubmodules",
			e.name == "fetch.writecommitgraph", strings.HasPrefix(e.name, "remote.") && strings.HasSuffix(e.name, ".followremotehead"):
			return "", false
		case strings.HasPrefix(e.name, "transfer."), strings.HasPrefix(e.name, "uploadpack."):
			return "", false // the upload-pack a local fetch starts reads these from every scope too (hideRefs): git runs
		case named && strings.HasPrefix(e.name, "remote."+remote+"."):
			switch e.name[len("remote."+remote+"."):] {
			case "url", "pushurl", "push":
			case "fetch":
				src, dst, okMap := strings.Cut(strings.TrimPrefix(e.value, "+"), ":")
				if !okMap || !e.hasValue || strings.Count(src, "*") != strings.Count(dst, "*") || strings.Count(src, "*") > 1 ||
					strings.Contains(src, "*") && !strings.HasSuffix(src, "/*") || strings.Contains(dst, "*") && !strings.HasSuffix(dst, "/*") {
					return "", false
				}
				maps = append(maps, [2]string{src, dst})
			default:
				return "", false // prune, pruneTags, mirror, tagOpt, uploadpack, a proxy, ...
			}
		}
	}
	url := remote
	if named {
		urls, configured, okURL := local.remoteURLs(remote, false, vars)
		if !okURL || !configured || len(urls) != 1 {
			return "", false
		}
		url = urls[0]
	}
	there, ok := openRemoteRepoCtx(ctx, url)
	if !ok {
		return "", false
	}
	theirs, _, ok := there.listRefs()
	if !ok {
		return "", false
	}
	ours := func(name string) (string, bool) {
		v, found, okRef := local.resolveRef(name, 0)
		return v, okRef && found
	}
	for _, spec := range specs {
		src, dst, _ := strings.Cut(strings.TrimPrefix(spec, "+"), ":")
		if !strings.HasPrefix(src, "refs/") {
			if !plainRefName(src) || strings.Contains(src, "/") {
				return "", false
			}
			if _, has := theirs["refs/"+src]; has {
				return "", false
			}
			if _, has := theirs["refs/tags/"+src]; has {
				return "", false
			}
			src = "refs/heads/" + src
		}
		value, has := theirs[src]
		if !plainRefName(src) {
			return "", false
		}
		if !has {
			if !strings.HasPrefix(spec, "refs/") && !strings.HasPrefix(spec, "+refs/") {
				return "", false // git words a short name its own way
			}
			return src, true // git stops at the first source it cannot find, before any update
		}
		if dst != "" {
			if !strings.HasPrefix(dst, "refs/") || !plainRefName(dst) {
				return "", false
			}
			if v, okOurs := ours(dst); !okOurs || v != value {
				return "", false
			}
		}
		for _, m := range maps {
			mapped := ""
			switch {
			case strings.HasSuffix(m[0], "/*") && strings.HasPrefix(src, strings.TrimSuffix(m[0], "*")):
				mapped = strings.TrimSuffix(m[1], "*") + src[len(m[0])-1:]
			case m[0] == src:
				mapped = m[1]
			}
			if mapped == "" {
				continue
			}
			if v, okOurs := ours(mapped); !okOurs || v != value {
				return "", false
			}
		}
	}
	if !noTags {
		for name, value := range theirs {
			if strings.HasPrefix(name, "refs/tags/") {
				if v, okOurs := ours(name); !okOurs || v != value {
					return "", false // git might follow it
				}
			}
		}
	}
	return "", true
}

// openRemoteRepoCtx opens the repository a fetch from the path url reads, using ctx's session canonicalDir cache
// while keeping the remote repo checks themselves uncached.
func openRemoteRepoCtx(ctx context.Context, url string) (*nativeRepo, bool) {
	dir, ok := sessionCanonicalDir(ctx, url)
	if !ok || hasGitComponent(dir) {
		return nil, false
	}
	gitdir := dir
	if st, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
		if !st.IsDir() {
			return nil, false
		}
		gitdir = filepath.Join(dir, ".git")
	} else if !errors.Is(err, fs.ErrNotExist) || !looksBare(dir) {
		return nil, false
	}
	if _, err := os.Lstat(filepath.Join(gitdir, "commondir")); !errors.Is(err, fs.ErrNotExist) {
		return nil, false
	}
	if uid, okUID := statUID(gitdir); !okUID || uid != uint32(os.Geteuid()) || !validHead(filepath.Join(gitdir, "HEAD")) {
		return nil, false
	}
	content, err := os.ReadFile(filepath.Join(gitdir, "config"))
	if err != nil {
		return nil, false
	}
	entries, err := parseConfigEntries(content)
	if err != nil {
		return nil, false
	}
	for _, e := range entries {
		section, _, _ := strings.Cut(e.name, ".")
		switch {
		case section == "include", section == "includeif", section == "uploadpack", section == "transfer":
			return nil, false
		case section == "extensions" && !(e.name == "extensions.objectformat" && strings.EqualFold(e.value, "sha1")):
			return nil, false
		}
	}
	return &nativeRepo{cwd: gitdir, top: gitdir, gitdir: gitdir, common: gitdir, config: entries}, true
}
