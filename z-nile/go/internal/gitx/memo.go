package gitx

import (
	"bufio"
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Recall runs a git query through run, or gives the answer an earlier run gave for the same folder, environment and
// arguments while none of the files that answer depends on has changed. Arguments not in the memo's table always run.
func Recall(dir string, env []string, args []string, run func() (stdout, stderr string, code int, err error)) (stdout, stderr string, code int, err error) {
	return RecallWithContext(context.Background(), dir, env, args, run)
}

// RecallWithContext runs a git query through run or the memo, using ctx's session canonicalDir cache when present.
func RecallWithContext(ctx context.Context, dir string, env []string, args []string, run func() (stdout, stderr string, code int, err error)) (stdout, stderr string, code int, err error) {
	q, ok := tableQuery(args)
	if !ok {
		return run()
	}
	if env == nil {
		env = osEnviron()
	}
	vars := lastValues(env)
	for _, k := range memoBlockingEnv {
		if _, set := vars[k]; set {
			return run()
		}
	}
	if !envConfigPairsOK(vars) {
		return run()
	}
	cdir, ok := sessionCanonicalDir(ctx, dir)
	if !ok {
		return run()
	}
	gitPath, lookErr := LookGitInEnv(dir, env)
	if lookErr != nil {
		return run()
	}
	key := memoKey(cdir, env, args, gitPath)
	if a, hit := memo.lookup(key); hit {
		return a.stdout, a.stderr, a.code, a.err
	}
	before, ok := collectDeps(cdir, vars, gitPath, env, q)
	stdout, stderr, code, err = run()
	if !ok || !rememberable(code, err) {
		return stdout, stderr, code, err
	}
	after, same := restat(before)
	if same {
		memo.put(key, &memoEntry{deps: after, answer: answer{stdout, stderr, code, err}})
	}
	return stdout, stderr, code, err
}

// memoBlockingEnv are the variables under which git's answer depends on more than the files R14 names (R13).
var memoBlockingEnv = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS"}

// envConfigPairsOK reads GIT_CONFIG_COUNT's pairs as R12 reads -c pairs: they are part of the key (the environment),
// and a key in the include or includeIf section, a count git would refuse, or a missing key means no memo. (The
// dispatcher's own environment sets two credential.helper pairs, so refusing every count would leave the memo off in
// every dispatched run.)
func envConfigPairsOK(vars map[string]string) bool {
	raw, set := vars["GIT_CONFIG_COUNT"]
	if !set || raw == "" {
		return true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 1000 || strconv.Itoa(n) != raw {
		return false
	}
	for i := 0; i < n; i++ {
		key, ok := vars["GIT_CONFIG_KEY_"+strconv.Itoa(i)]
		if !ok || key == "" {
			return false
		}
		if _, ok := vars["GIT_CONFIG_VALUE_"+strconv.Itoa(i)]; !ok {
			return false
		}
		section, _, _ := strings.Cut(key, ".")
		if strings.EqualFold(section, "include") || strings.EqualFold(section, "includeIf") {
			return false
		}
	}
	return true
}

// memoCapacity is how many answers the memo holds, the least recently used dropped first (G7).
const memoCapacity = 4096

// racyWindow is git's own rule: a file written this recently could change again without its time moving (R15).
const racyWindow = 50 * time.Millisecond

// osEnviron is the process's environment (a seam for nothing but readability).
func osEnviron() []string { return os.Environ() }

// rememberable is R15: a finished run's answer, exit codes included, but never a start failure, a timeout, a cancelled
// context or a process ended by a signal.
func rememberable(code int, err error) bool {
	if err == nil {
		return code >= 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.Exited() && ee.ExitCode() >= 0
	}
	return false
}

// answer is one remembered result.
type answer struct {
	stdout, stderr string
	code           int
	err            error
}

// queryKind is the part of R12's table a query is in.
type queryKind int

const (
	queryLocation queryKind = iota + 1
	queryRemote
	queryConfig
)

// query is one table query: its kind, and for a remotes query the name it reads.
type query struct {
	kind   queryKind
	remote string
}

// locationFlags are the rev-parse flags of R12's location queries.
var locationFlags = map[string]bool{
	"--show-toplevel": true, "--absolute-git-dir": true, "--git-dir": true, "--git-common-dir": true,
	"--is-bare-repository": true, "--is-inside-work-tree": true, "--show-prefix": true, "--show-cdup": true,
}

// tableQuery is R12: whether args are in the memo's table, after any leading -c pairs.
func tableQuery(args []string) (query, bool) {
	i := 0
	for i < len(args) && args[i] == "-c" {
		if i+1 >= len(args) {
			return query{}, false
		}
		key, _, _ := strings.Cut(args[i+1], "=")
		section, _, _ := strings.Cut(key, ".")
		if strings.EqualFold(section, "include") || strings.EqualFold(section, "includeIf") {
			return query{}, false
		}
		i += 2
	}
	rest := args[i:]
	if len(rest) == 0 {
		return query{}, false
	}
	switch rest[0] {
	case "rev-parse":
		return locationQuery(rest[1:])
	case "remote":
		return remoteQuery(rest[1:])
	case "ls-remote":
		if len(rest) == 3 && rest[1] == "--get-url" && rest[2] != "" && !strings.HasPrefix(rest[2], "-") {
			return query{kind: queryRemote, remote: rest[2]}, true
		}
	case "config":
		return configQuery(rest[1:])
	}
	return query{}, false
}

func locationQuery(flags []string) (query, bool) {
	if len(flags) == 3 && flags[0] == "--path-format=absolute" && flags[1] == "--git-path" && flags[2] == "config.worktree" {
		return query{kind: queryLocation}, true
	}
	if len(flags) > 0 && flags[0] == "--path-format=absolute" {
		flags = flags[1:]
	}
	if len(flags) == 0 {
		return query{}, false
	}
	seen := map[string]bool{}
	for _, f := range flags {
		if !locationFlags[f] || seen[f] {
			return query{}, false
		}
		seen[f] = true
	}
	return query{kind: queryLocation}, true
}

func remoteQuery(args []string) (query, bool) {
	if len(args) < 2 || args[0] != "get-url" {
		return query{}, false
	}
	seen := map[string]bool{}
	for _, a := range args[1 : len(args)-1] {
		if (a != "--push" && a != "--all") || seen[a] {
			return query{}, false
		}
		seen[a] = true
	}
	name := args[len(args)-1]
	if name == "" || strings.HasPrefix(name, "-") {
		return query{}, false
	}
	return query{kind: queryRemote, remote: name}, true
}

// configQuery is R12's config reads: each option at most once and exactly one action, in any order (git reads them so,
// and host's own read puts --list before --includes); the action's argument follows it.
func configQuery(args []string) (query, bool) {
	scope, typ, null, action := false, false, false, false
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--local" || a == "--global" || a == "--system" || a == "--worktree":
			if scope {
				return query{}, false
			}
			scope = true
		case a == "--includes" || a == "--show-origin" || a == "--show-scope":
			if seen[a] {
				return query{}, false
			}
			seen[a] = true
		case a == "-z" || a == "--null":
			if null {
				return query{}, false
			}
			null = true
		case strings.HasPrefix(a, "--type=") || a == "--bool" || a == "--int" || a == "--path":
			if typ || a == "--type=" {
				return query{}, false
			}
			typ = true
		case a == "--list" || a == "-l":
			if action {
				return query{}, false
			}
			action = true
		case a == "--get" || a == "--get-all" || a == "--get-regexp":
			if action || i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return query{}, false
			}
			action = true
			i++
		default:
			return query{}, false
		}
	}
	if !action {
		return query{}, false
	}
	return query{kind: queryConfig}, true
}

// canonicalDir is R13's folder: "" is the current folder, made absolute with its symbolic links resolved.
func canonicalDir(dir string) (string, bool) {
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", false
		}
		dir = wd
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", false
	}
	return real, true
}

// lastValues maps each variable to its last value, as os/exec passes a variable set twice.
func lastValues(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

// memoKey is R13's key: folder, environment, arguments and the git program.
func memoKey(cdir string, env, args []string, gitPath string) string {
	h := sha256.New()
	for _, part := range []string{cdir, envKey(env), strings.Join(args, "\x00"), gitPath} {
		h.Write([]byte(part))
		h.Write([]byte{0xff})
	}
	return string(h.Sum(nil))
}

// stamp is one dependency's stat tuple (R14), with the SHA-256 of a racy file's content (R15).
type stamp struct {
	exists bool
	typ    fs.FileMode
	size   int64
	mtime  int64
	ino    uint64
	mode   fs.FileMode
	uid    uint32
	racy   bool
	digest [sha256.Size]byte
}

// dep is one file or folder an answer depends on.
type dep struct {
	path   string
	folder bool // compared by exists, type, inode and owner only
	st     stamp
}

// statPath stamps path now; a racy regular file is digested, and content is what was read for it (nil otherwise).
func statPath(path string, folder, wantContent bool) (stamp, []byte) {
	info, err := os.Stat(path)
	if err != nil {
		return stamp{}, nil
	}
	s := stamp{exists: true, typ: info.Mode().Type()}
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		s.ino = uint64(sys.Ino)
		s.uid = sys.Uid
	}
	if folder || info.IsDir() {
		return s, nil
	}
	s.size, s.mtime, s.mode = info.Size(), info.ModTime().UnixNano(), info.Mode()
	if !info.Mode().IsRegular() {
		return s, nil
	}
	racy := time.Since(info.ModTime()) < racyWindow
	if !racy && !wantContent {
		return s, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return stamp{}, nil
	}
	if racy {
		s.racy = true
		s.digest = sha256.Sum256(content)
	}
	return s, content
}

// sameMeta compares the stat part of two stamps (a folder by exists, type, inode and owner).
func sameMeta(a, b stamp, folder bool) bool {
	if a.exists != b.exists || a.typ != b.typ || a.ino != b.ino || a.uid != b.uid {
		return false
	}
	if folder {
		return true
	}
	return a.size == b.size && a.mtime == b.mtime && a.mode == b.mode
}

// digestOf is the SHA-256 of path's content, ok false when it cannot be read.
func digestOf(path string) ([sha256.Size]byte, bool) {
	content, err := os.ReadFile(path)
	if err != nil {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256(content), true
}

// restat stamps deps again: same is true when every tuple is equal, a racy file's digest included.
func restat(deps []dep) ([]dep, bool) {
	out := make([]dep, len(deps))
	same := true
	for i, d := range deps {
		cur, _ := statPath(d.path, d.folder, false)
		if same && !sameMeta(d.st, cur, d.folder) {
			same = false
		}
		if same && (d.st.racy || cur.racy) {
			if !cur.racy {
				dg, ok := digestOf(d.path)
				cur.digest = dg
				cur.racy = true // keep the digest until a hit finds it settled
				if !ok {
					same = false
				}
			}
			if d.st.racy && cur.digest != d.st.digest {
				same = false
			}
		}
		out[i] = dep{path: d.path, folder: d.folder, st: cur}
	}
	return out, same
}

// depSet collects the dependencies of one answer, each path once.
type depSet struct {
	deps []dep
	seen map[string]bool
}

// add stamps a file or folder the answer depends on, reading nothing but a racy file's content.
func (s *depSet) add(path string, folder bool) stamp {
	st, _ := s.stamp(path, folder, false)
	return st
}

// read stamps a file the memo also parses and returns its content (nil when it is not a readable regular file).
func (s *depSet) read(path string) (stamp, []byte) {
	return s.stamp(path, false, true)
}

func (s *depSet) stamp(path string, folder, wantContent bool) (stamp, []byte) {
	st, content := statPath(path, folder, wantContent)
	if !s.seen[path] {
		s.seen[path] = true
		s.deps = append(s.deps, dep{path: path, folder: folder, st: st})
	}
	return st, content
}

// errNoMemo means git's answer depends on something the memo cannot name, so it is not remembered.
var errNoMemo = errors.New("not remembered")

// collectDeps is R14: the files and folders the answer of q in cdir depends on; ok is false when it cannot tell.
func collectDeps(cdir string, vars map[string]string, gitPath string, env []string, q query) ([]dep, bool) {
	s := &depSet{seen: map[string]bool{}}
	s.add(gitPath, false)
	gitdir, common, err := discover(s, cdir)
	if err != nil {
		return nil, false
	}
	var configs []string
	if gitdir != "" {
		s.add(filepath.Join(gitdir, "HEAD"), false)
		configs = append(configs, filepath.Join(common, "config"), filepath.Join(gitdir, "config.worktree"))
		if q.kind == queryRemote {
			s.add(filepath.Join(common, "remotes", q.remote), false)
			s.add(filepath.Join(common, "branches", q.remote), false)
		}
	}
	global, err := globalConfigs(vars, gitPath, env, cdir)
	if err != nil {
		return nil, false
	}
	system, err := systemConfig(vars, gitPath, env)
	if err != nil {
		return nil, false
	}
	configs = append(configs, global...)
	configs = append(configs, system...)
	for _, c := range configs {
		if err := addConfig(s, c, vars, 0); err != nil {
			return nil, false
		}
	}
	return s.deps, true
}

// discover walks from cdir up to "/" as git's discovery does, recording every folder's .git, HEAD, objects and refs, and
// returns the git directory and common directory it finds ("" when none). It stops at the first .git; a folder that
// looks bare, a .git that is a link or neither a folder nor a file, or a .git file it cannot read is errNoMemo.
func discover(s *depSet, cdir string) (gitdir, common string, err error) {
	for cur := cdir; ; {
		if filepath.Base(cur) == ".git" {
			return "", "", errNoMemo
		}
		s.add(cur, true)
		dotGit := filepath.Join(cur, ".git")
		s.add(filepath.Join(cur, "HEAD"), false)
		s.add(filepath.Join(cur, "objects"), true)
		s.add(filepath.Join(cur, "refs"), true)
		lst, lerr := os.Lstat(dotGit)
		switch {
		case lerr == nil && lst.Mode()&fs.ModeSymlink != 0:
			return "", "", errNoMemo
		case lerr == nil && lst.IsDir():
			s.add(dotGit, true)
			return repoDirs(s, dotGit)
		case lerr == nil && lst.Mode().IsRegular():
			_, content := s.read(dotGit)
			target, ok := parseGitFile(content)
			if !ok {
				return "", "", errNoMemo
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(cur, target)
			}
			s.add(target, true)
			return repoDirs(s, filepath.Clean(target))
		case lerr == nil:
			return "", "", errNoMemo
		case !errors.Is(lerr, fs.ErrNotExist):
			return "", "", errNoMemo
		}
		s.add(dotGit, false)
		if looksBare(cur) {
			return "", "", errNoMemo
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", "", nil
		}
		cur = parent
	}
}

// looksBare is a folder git could take for a bare repository: a HEAD beside objects or refs.
func looksBare(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "HEAD")); err != nil {
		return false
	}
	for _, name := range []string{"objects", "refs"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// parseGitFile reads a .git file's "gitdir: <path>" line.
func parseGitFile(content []byte) (string, bool) {
	line := strings.TrimRight(string(content), "\r\n")
	if strings.Contains(line, "\n") {
		return "", false
	}
	target, ok := strings.CutPrefix(line, "gitdir: ")
	if !ok || target == "" {
		return "", false
	}
	return target, true
}

// repoDirs records a git directory's commondir and gitdir files and its common directory's objects and refs, and
// returns both directories; a git directory git would not accept is errNoMemo.
func repoDirs(s *depSet, gitdir string) (string, string, error) {
	common := gitdir
	_, content := s.read(filepath.Join(gitdir, "commondir"))
	s.add(filepath.Join(gitdir, "gitdir"), false)
	if content != nil {
		rel := strings.TrimRight(string(content), "\r\n")
		if rel == "" || strings.Contains(rel, "\n") {
			return "", "", errNoMemo
		}
		if filepath.IsAbs(rel) {
			common = filepath.Clean(rel)
		} else {
			common = filepath.Join(gitdir, rel)
		}
		s.add(common, true)
	}
	head := s.add(filepath.Join(gitdir, "HEAD"), false)
	objects := s.add(filepath.Join(common, "objects"), true)
	refs := s.add(filepath.Join(common, "refs"), true)
	if !head.exists || !objects.exists || !refs.exists {
		return "", "", errNoMemo
	}
	return gitdir, common, nil
}

// includeDepth is git's limit on nested includes.
const includeDepth = 10

// addConfig records a config file and, recursively, every file its include.path and includeIf.<cond>.path name, with
// every condition taken as true.
func addConfig(s *depSet, path string, vars map[string]string, depth int) error {
	if path == "" || path == os.DevNull {
		return nil
	}
	if depth > includeDepth {
		return errNoMemo
	}
	st, content := s.read(path)
	if !st.exists || content == nil {
		return nil
	}
	includes, err := configIncludes(content)
	if err != nil {
		return errNoMemo
	}
	for _, inc := range includes {
		target, err := includeTarget(inc, path, vars)
		if err != nil {
			return err
		}
		if err := addConfig(s, target, vars, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// includeTarget resolves an include path as git does: "~/" against HOME, relative to the including file's folder.
func includeTarget(inc, from string, vars map[string]string) (string, error) {
	switch {
	case inc == os.DevNull:
		return "", nil
	case strings.HasPrefix(inc, "~/"):
		home := vars["HOME"]
		if home == "" {
			return "", errNoMemo
		}
		return filepath.Join(home, inc[2:]), nil
	case strings.HasPrefix(inc, "~"), strings.HasPrefix(inc, "%("):
		return "", errNoMemo
	case filepath.IsAbs(inc):
		return inc, nil
	}
	return filepath.Join(filepath.Dir(from), inc), nil
}

// configIncludes parses a git config file and returns the values of include.path and includeIf.<cond>.path, in order.
// Anything it does not understand is an error.
func configIncludes(content []byte) ([]string, error) {
	var out []string
	section := ""
	lines := bufio.NewScanner(bytes.NewReader(content))
	lines.Buffer(make([]byte, 64<<10), 4<<20)
	var pending string
	for lines.Scan() {
		line := pending + lines.Text()
		pending = ""
		rest := strings.TrimLeft(line, " \t")
		if rest == "" || rest[0] == '#' || rest[0] == ';' {
			continue
		}
		if rest[0] == '[' {
			name, after, err := configSection(rest)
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
		if section == "" {
			return nil, fmt.Errorf("config: a key outside a section")
		}
		if (section == "include" || section == "includeif") && strings.EqualFold(key, "path") {
			if !hasValue {
				return nil, fmt.Errorf("config: include path with no value")
			}
			if value != "" {
				out = append(out, value)
			}
		}
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	if pending != "" {
		return nil, fmt.Errorf("config: a continued line at the end")
	}
	return out, nil
}

// configSection reads a section header line ("[name]", `[name "sub"]`, "[name.sub]") through configHeader, the one
// reader of a header, and returns the lowercased section name (before any subsection) and what follows the bracket.
func configSection(line string) (string, string, error) {
	name, after, err := configHeader(line)
	if err != nil {
		return "", "", err
	}
	section, _, _ := strings.Cut(name, ".")
	return section, after, nil
}

// configEntry reads "key", "key = value": the value unquoted and unescaped as git reads it. more is true when the line
// ends in a backslash outside quotes (the value continues on the next line).
func configEntry(line string) (key, value string, hasValue, more bool, err error) {
	i := 0
	for i < len(line) && (line[i] == '-' || (line[i] >= 'a' && line[i] <= 'z') || (line[i] >= 'A' && line[i] <= 'Z') || (line[i] >= '0' && line[i] <= '9')) {
		i++
	}
	key = line[:i]
	if key == "" {
		return "", "", false, false, fmt.Errorf("config: bad key in %q", line)
	}
	rest := strings.TrimLeft(line[i:], " \t")
	if rest == "" || rest[0] == '#' || rest[0] == ';' {
		return key, "", false, false, nil
	}
	if rest[0] != '=' {
		return "", "", false, false, fmt.Errorf("config: bad key in %q", line)
	}
	rest = strings.TrimLeft(rest[1:], " \t")
	var b strings.Builder
	inQuote := false
	trailing := 0 // unquoted spaces not yet known to be inside the value
	for j := 0; j < len(rest); j++ {
		c := rest[j]
		switch {
		case c == '\\':
			if j+1 == len(rest) {
				if inQuote {
					return "", "", false, false, fmt.Errorf("config: a quoted value continued")
				}
				return key, "", true, true, nil
			}
			j++
			switch rest[j] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'b':
				b.WriteByte('\b')
			case '\\', '"':
				b.WriteByte(rest[j])
			default:
				return "", "", false, false, fmt.Errorf("config: bad escape in %q", line)
			}
			trailing = 0
		case c == '"':
			inQuote = !inQuote
			trailing = 0
		case !inQuote && (c == '#' || c == ';'):
			j = len(rest)
		case !inQuote && (c == ' ' || c == '\t'):
			b.WriteByte(c)
			trailing++
		default:
			b.WriteByte(c)
			trailing = 0
		}
	}
	if inQuote {
		return "", "", false, false, fmt.Errorf("config: unterminated quote in %q", line)
	}
	v := b.String()
	return key, v[:len(v)-trailing], true, false, nil
}

// globalConfigs are the global files git reads under vars (R14).
func globalConfigs(vars map[string]string, gitPath string, env []string, cdir string) ([]string, error) {
	if v, set := vars["GIT_CONFIG_GLOBAL"]; set {
		if v == "" || v == os.DevNull {
			return nil, nil
		}
		if !filepath.IsAbs(v) {
			v = filepath.Join(cdir, v)
		}
		return []string{v}, nil
	}
	return gitVar(gitPath, env, vars, "GIT_CONFIG_GLOBAL")
}

// systemConfig is the system file git reads under vars (R14).
func systemConfig(vars map[string]string, gitPath string, env []string) ([]string, error) {
	if envTrue(vars["GIT_CONFIG_NOSYSTEM"]) {
		return nil, nil
	}
	if v, set := vars["GIT_CONFIG_SYSTEM"]; set {
		if v == "" || v == os.DevNull {
			return nil, nil
		}
		return []string{v}, nil
	}
	return gitVar(gitPath, env, vars, "GIT_CONFIG_SYSTEM")
}

// envTrue is git's reading of a boolean variable.
func envTrue(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "false", "no", "off", "0":
		return false
	}
	return true
}

// gitVars is what `git var` said, learned once per process for each git program, HOME, XDG_CONFIG_HOME and variable.
var gitVars sync.Map

type gitVarAnswer struct {
	files []string
	err   error
}

// gitVar lists the files `git var <name>` names, one a line; a git that cannot answer is errNoMemo.
func gitVar(gitPath string, env []string, vars map[string]string, name string) ([]string, error) {
	return gitVarWithin(gitPath, env, vars, name, probeTimeout)
}

// gitVarWithin is gitVar with its probe bounded by timeout.
func gitVarWithin(gitPath string, env []string, vars map[string]string, name string, timeout time.Duration) ([]string, error) {
	if files, ok := knownGitVar(gitPath, vars, name); ok {
		return files, nil
	}
	key := gitPath + "\x00" + vars["HOME"] + "\x00" + vars["XDG_CONFIG_HOME"] + "\x00" + name
	if a, ok := gitVars.Load(key); ok {
		ans := a.(gitVarAnswer)
		return ans.files, ans.err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, gitPath, "var", name)
	cmd.Args[0] = "git"
	cmd.Dir = os.TempDir()
	cmd.Env = env
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, errNoMemo // too slow to say: not remembered, so the next call asks again
	}
	ans := gitVarAnswer{err: errNoMemo}
	if err == nil {
		ans.err = nil
		for _, line := range strings.Split(string(out), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				ans.files = append(ans.files, line)
			}
		}
	}
	gitVars.Store(key, ans)
	return ans.files, ans.err
}

// knownGitVar is what `git var <name>` would say, without asking, for a compiled git (f0643): its system file is its
// build's (gitBuildFiles, learned once per program whatever HOME is), and its global files are
// $XDG_CONFIG_HOME/git/config (XDG_CONFIG_HOME defaulting to $HOME/.config) and $HOME/.gitconfig.
func knownGitVar(gitPath string, vars map[string]string, name string) ([]string, bool) {
	if !nativeGit(gitPath) {
		real := vars["ZN_REAL_GIT"]
		if !gitWrapper(gitPath) || !filepath.IsAbs(real) || gitWrapper(real) || !nativeGit(real) {
			return nil, false // a stand-in git is asked
		}
		gitPath = real // `git var` through the z-nile git wrapper is ZN_REAL_GIT's
	}
	switch name {
	case "GIT_CONFIG_SYSTEM":
		if b, ok := gitBuildFiles(gitPath); ok {
			return []string{b.system}, true
		}
	case "GIT_CONFIG_GLOBAL":
		home, xdg := vars["HOME"], vars["XDG_CONFIG_HOME"]
		if home == "" || !filepath.IsAbs(home) || filepath.Clean(home) != home {
			return nil, false
		}
		if xdg == "" {
			xdg = filepath.Join(home, ".config")
		} else if !filepath.IsAbs(xdg) || filepath.Clean(xdg) != xdg {
			return nil, false
		}
		return []string{filepath.Join(xdg, "git", "config"), filepath.Join(home, ".gitconfig")}, true
	}
	return nil, false
}

// memoEntry is one remembered answer and what it depends on.
type memoEntry struct {
	mu     sync.Mutex
	key    string
	deps   []dep
	answer answer
	elem   *list.Element
}

// fresh re-stamps every dependency (R15): equal tuples, and an equal digest for each racy file, which becomes stat-only
// once it is found settled.
func (e *memoEntry) fresh() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := range e.deps {
		d := &e.deps[i]
		cur, _ := statPath(d.path, d.folder, false)
		if !sameMeta(d.st, cur, d.folder) {
			return false
		}
		if !d.st.racy {
			continue
		}
		dg := cur.digest
		if !cur.racy {
			var ok bool
			if dg, ok = digestOf(d.path); !ok {
				return false
			}
		}
		if dg != d.st.digest {
			return false
		}
		if !cur.racy {
			d.st.racy = false
		}
	}
	return true
}

// memoTable is the process-wide memo: at most memoCapacity answers, least recently used dropped first.
type memoTable struct {
	mu      sync.Mutex
	entries map[string]*memoEntry
	order   *list.List
}

var memo = &memoTable{entries: map[string]*memoEntry{}, order: list.New()}

// lookup gives the remembered answer for key when it is still fresh; a stale one is dropped.
func (m *memoTable) lookup(key string) (answer, bool) {
	m.mu.Lock()
	e, ok := m.entries[key]
	if ok {
		m.order.MoveToFront(e.elem)
	}
	m.mu.Unlock()
	if !ok {
		return answer{}, false
	}
	if e.fresh() {
		return e.answer, true
	}
	m.mu.Lock()
	if cur, ok := m.entries[key]; ok && cur == e {
		m.order.Remove(e.elem)
		delete(m.entries, key)
	}
	m.mu.Unlock()
	return answer{}, false
}

// put remembers e under key, dropping the least recently used beyond the capacity.
func (m *memoTable) put(key string, e *memoEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.entries[key]; ok {
		m.order.Remove(old.elem)
	}
	e.key = key
	e.elem = m.order.PushFront(e)
	m.entries[key] = e
	for m.order.Len() > memoCapacity {
		last := m.order.Back()
		old := last.Value.(*memoEntry)
		m.order.Remove(last)
		delete(m.entries, old.key)
	}
}
