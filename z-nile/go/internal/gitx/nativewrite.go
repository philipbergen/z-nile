package gitx

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The native writer (f0643): the objects and refs gitx's plumbing writes (blobs, trees, commits, one ref) written in Go
// as git writes them, so no process starts. Each one answers ok false whenever it cannot be sure the result is what git
// would make (another object format, a shared repository, a signing or encoding setting, a reflog to append, a hook to
// run, a lock already held, an object it cannot read), and the caller runs git as before.

// writeRepo is the repository dir names under env, for a write: a work tree Native opens, under an environment and a
// git Native reads, in the SHA-1 format, not shared.
func writeRepo(dir string, env []string) (*nativeRepo, map[string]string, bool) {
	return writeRepoCtx(context.Background(), dir, env)
}

func writeRepoCtx(ctx context.Context, dir string, env []string) (*nativeRepo, map[string]string, bool) {
	if env == nil {
		env = osEnviron()
	}
	vars := lastValues(env)
	if !nativeEnvOK(vars) {
		return nil, nil, false
	}
	gitPath, ok := readGit(dir, env, vars, nil)
	if !ok {
		return nil, nil, false
	}
	cwd, ok := sessionCanonicalDir(ctx, dir)
	if !ok {
		return nil, nil, false
	}
	ceiling, ok := ceilingOfCtx(ctx, cwd, vars)
	if !ok {
		return nil, nil, false
	}
	r, ok := openNative(cwd, ceiling)
	if !ok || r.hashLen() != 40 {
		return nil, nil, false
	}
	r.git = gitPath
	entries, ok := r.configFiles(vars)
	if !ok {
		return nil, nil, false
	}
	for _, e := range entries {
		if e.name == "core.sharedrepository" {
			return nil, nil, false
		}
	}
	return r, vars, true
}

// hasObject is true when the object store holds oid, loose or in a pack (deltified or not).
func (r *nativeRepo) hasObject(oid string) (has, ok bool) {
	where, ok := r.objectFile(oid)
	return where != "", ok
}

// objectFile is the file that holds oid: its loose object or the pack it is in ("" when there is none).
func (r *nativeRepo) objectFile(oid string) (string, bool) {
	if !validOID(oid) {
		return "", false
	}
	objects := filepath.Join(r.common, "objects")
	if _, err := os.Lstat(filepath.Join(objects, "info", "alternates")); !errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	loose := filepath.Join(objects, oid[:2], oid[2:])
	if _, err := os.Stat(loose); err == nil {
		return loose, true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	want, err := hex.DecodeString(oid)
	if err != nil {
		return "", false
	}
	idxs, err := filepath.Glob(filepath.Join(objects, "pack", "pack-*.idx"))
	if err != nil {
		return "", false
	}
	for _, idx := range idxs {
		_, found, okIdx := packOffset(idx, want)
		if !okIdx {
			return "", false
		}
		if found {
			return strings.TrimSuffix(idx, ".idx") + ".pack", true
		}
	}
	return "", true
}

// writeObject writes one object of typ as a loose object (zlib, under objects/<2>/<38>, made read-only and moved into
// place as git does) and returns its name; an object already in the store is not written again.
func (r *nativeRepo) writeObject(typ string, content []byte) (string, bool) {
	var raw bytes.Buffer
	raw.WriteString(typ + " " + strconv.Itoa(len(content)) + "\x00")
	raw.Write(content)
	sum := sha1.Sum(raw.Bytes())
	oid := hex.EncodeToString(sum[:])
	where, ok := r.objectFile(oid)
	if !ok {
		return "", false
	}
	if where != "" { // git freshens the file that holds an object it would have written, so gc keeps it
		now := time.Now()
		if os.Chtimes(where, now, now) != nil {
			return "", false
		}
		return oid, true
	}
	dir := filepath.Join(r.common, "objects", oid[:2])
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return "", false
	}
	tmp, err := os.CreateTemp(dir, "tmp_obj_")
	if err != nil {
		return "", false
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	zw := zlib.NewWriter(tmp)
	_, werr := zw.Write(raw.Bytes())
	cerr := zw.Close()
	if werr != nil || cerr != nil || tmp.Chmod(0o444) != nil || tmp.Close() != nil {
		_ = tmp.Close()
		return "", false
	}
	final := filepath.Join(dir, oid[2:])
	if err := os.Link(tmpName, final); err != nil && !errors.Is(err, fs.ErrExist) {
		if err := os.Rename(tmpName, final); err != nil {
			return "", false
		}
	}
	return oid, true
}

// nativeBlobs writes contents as blobs, as git hash-object -w does with no filters.
func nativeBlobs(dir string, env []string, contents [][]byte) ([]string, bool) {
	r, _, ok := writeRepo(dir, env)
	if !ok {
		return nil, false
	}
	defer r.closeFiles()
	oids := make([]string, len(contents))
	for i, c := range contents {
		if oids[i], ok = r.writeObject("blob", c); !ok {
			return nil, false
		}
	}
	return oids, true
}

// nativeTrees writes every tree of batch, as git mktree does, and checks each name is the one predicted.
func nativeTrees(dir string, env []string, batch []treeToWrite) bool {
	r, _, ok := writeRepo(dir, env)
	if !ok {
		return false
	}
	defer r.closeFiles()
	for _, t := range batch {
		for _, e := range t.entries {
			if e.Mode == "160000" {
				continue // a gitlink's commit need not be here
			}
			if typ, _, okObj := r.object(e.OID, false); !okObj || typ != entryType(e.Mode) {
				return false // mktree refuses a missing object or one of another type
			}
		}
		content, err := encodeTreeObject(t.entries)
		if err != nil {
			return false
		}
		oid, okWrite := r.writeObject("tree", content)
		if !okWrite || oid != strings.ToLower(t.oid) {
			return false
		}
	}
	return true
}

// nativeTreeDiff is `git diff-tree -r --no-renames -z --name-only <a> <b>` of two trees: the file paths that differ.
func nativeTreeDiff(dir string, env []string, a, b string) (string, bool) {
	r, _, ok := writeRepo(dir, env)
	if !ok {
		return "", false
	}
	defer r.closeFiles()
	var out strings.Builder
	if !r.diffTrees(a, b, "", &out) {
		return "", false
	}
	return out.String(), true
}

// treeOf is the entries of tree oid (a commit or tag names its tree) in git's order; the empty tree has none.
func (r *nativeRepo) treeOf(oid string) ([]treeEntry, bool) {
	if oid == "" || oid == emptyTreeSHA1 {
		return nil, true
	}
	if !validOID(oid) {
		return nil, false
	}
	oid, ok := r.peelTo(strings.ToLower(oid), "tree")
	if !ok {
		return nil, false
	}
	typ, data, ok := r.object(oid, true)
	if !ok || typ != "tree" {
		return nil, false
	}
	entries, err := parseTreeObject(data, 40)
	return entries, err == nil
}

// diffTrees writes the paths under prefix that differ between trees a and b ("" for none), in git's order: entries
// pair by name and kind (a tree "x" and a file "x" are two entries, as diff-tree -r reports them).
func (r *nativeRepo) diffTrees(a, b, prefix string, out *strings.Builder) bool {
	if a == b {
		return true
	}
	ea, okA := r.treeOf(a)
	eb, okB := r.treeOf(b)
	if !okA || !okB {
		return false
	}
	ma, mb := map[string]treeEntry{}, map[string]treeEntry{}
	var keys []string
	for _, e := range ea {
		ma[treeSortKey(e)] = e
		keys = append(keys, treeSortKey(e))
	}
	for _, e := range eb {
		if _, both := ma[treeSortKey(e)]; !both {
			keys = append(keys, treeSortKey(e))
		}
		mb[treeSortKey(e)] = e
	}
	sort.Strings(keys)
	for _, k := range keys {
		x, inA := ma[k]
		y, inB := mb[k]
		e := x
		if !inA {
			e = y
		}
		path := joinTreePath(prefix, e.Name)
		switch {
		case e.isTree():
			if !r.diffTrees(x.OID, y.OID, path, out) { // a side without it has OID "", the empty tree
				return false
			}
		case !inA || !inB || x.OID != y.OID || x.Mode != y.Mode:
			out.WriteString(path + "\x00")
		}
	}
	return true
}

// identCrud is git's crud: what it strips from the ends of a name or email.
func identCrud(c byte) bool { return c <= 32 || strings.IndexByte(".,:;<>\"\\'", c) >= 0 }

// cleanIdent is true for a name or email git keeps as it is: not empty, no crud at its ends, no '<', '>' or newline.
func cleanIdent(s string) bool {
	return s != "" && !identCrud(s[0]) && !identCrud(s[len(s)-1]) && !strings.ContainsAny(s, "<>\n")
}

// identDate is a commit date as git writes it: GIT_*_DATE in git's raw form ("@<unix> <+hhmm>", or "<unix> <+hhmm>"
// with nine or ten digits, which git reads as seconds too), or now in this process's time zone when the variable is
// unset and the git process would see the same TZ. Any other form git parses its own way, so it is left to git.
func identDate(set string, vars map[string]string) (string, bool) {
	if set == "" {
		if vars["TZ"] != os.Getenv("TZ") {
			return "", false
		}
		now := time.Now()
		return strconv.FormatInt(now.Unix(), 10) + " " + now.Format("-0700"), true
	}
	raw := strings.HasPrefix(set, "@")
	secs, zone, ok := strings.Cut(strings.TrimPrefix(set, "@"), " ")
	if !ok || len(zone) != 5 || (zone[0] != '+' && zone[0] != '-') || !raw && (len(secs) < 9 || len(secs) > 10) {
		return "", false
	}
	if n, err := strconv.ParseInt(secs, 10, 64); err != nil || n < 0 || n > 1<<40 || strconv.FormatInt(n, 10) != secs {
		return "", false
	}
	for _, c := range zone[1:] {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	if zone[1:3] > "23" || zone[3:5] > "59" || zone == "-0000" { // git writes -0000 as +0000
		return "", false
	}
	return secs + " " + zone, true
}

// nativeCommit writes the commit git commit-tree makes of tree, parents and message under env with who's overrides.
func nativeCommit(dir string, env []string, tree string, parents []string, message string, who CommitIdentity) (string, bool) {
	r, vars, ok := writeRepo(dir, env)
	if !ok {
		return "", false
	}
	defer r.closeFiles()
	entries, ok := r.configFiles(vars)
	if !ok {
		return "", false
	}
	cfg := map[string]string{}
	for _, e := range entries {
		switch {
		case e.name == "commit.gpgsign", e.name == "i18n.commitencoding", e.name == "user.useconfigonly", strings.HasPrefix(e.name, "gpg."):
			return "", false
		}
		cfg[e.name] = e.value
	}
	pick := func(over, envName string, keys ...string) string {
		if over != "" {
			return over
		}
		if v, set := vars[envName]; set {
			return v
		}
		for _, k := range keys {
			if v, set := cfg[k]; set {
				return v
			}
		}
		return ""
	}
	aName := pick(who.AuthorName, "GIT_AUTHOR_NAME", "author.name", "user.name")
	aEmail := pick(who.AuthorEmail, "GIT_AUTHOR_EMAIL", "author.email", "user.email")
	cName := pick(who.CommitterName, "GIT_COMMITTER_NAME", "committer.name", "user.name")
	cEmail := pick(who.CommitterEmail, "GIT_COMMITTER_EMAIL", "committer.email", "user.email")
	for _, s := range []string{aName, aEmail, cName, cEmail} {
		if !cleanIdent(s) {
			return "", false // git would strip, fall back to the system's name, or refuse
		}
	}
	aDate, okA := identDate(pick(who.AuthorDate, "GIT_AUTHOR_DATE"), vars)
	cDate, okC := identDate(pick(who.CommitterDate, "GIT_COMMITTER_DATE"), vars)
	if !okA || !okC {
		return "", false
	}
	tree = strings.ToLower(tree) // git writes object names in lower case
	if typ, _, okT := r.object(tree, false); !okT || typ != "tree" {
		return "", false
	}
	var b strings.Builder
	fmt.Fprintf(&b, "tree %s\n", tree)
	seen := make(map[string]bool, len(parents))
	for _, p := range parents {
		p = strings.ToLower(p)
		if seen[p] {
			return "", false // git drops a parent named twice and says so: git writes it
		}
		seen[p] = true
		if typ, _, okP := r.object(p, false); !okP || typ != "commit" {
			return "", false
		}
		fmt.Fprintf(&b, "parent %s\n", p)
	}
	fmt.Fprintf(&b, "author %s <%s> %s\ncommitter %s <%s> %s\n\n%s", aName, aEmail, aDate, cName, cEmail, cDate, message)
	return r.writeObject("commit", []byte(b.String()))
}

// nativeUpdateRef is `git update-ref <ref> <new> [<old>]` for a ref under refs/ that git keeps no reflog for and no
// hook watches: the loose ref written under its lock, after checking the old value; ok is false (and nothing is
// changed) whenever git might do otherwise or say something.
func nativeUpdateRef(dir string, env []string, ref, newOID, oldOID string) bool {
	return nativeUpdateRefCtx(context.Background(), dir, env, ref, newOID, oldOID)
}

func nativeUpdateRefCtx(ctx context.Context, dir string, env []string, ref, newOID, oldOID string) bool {
	r, vars, ok := writeRepoCtx(ctx, dir, env)
	if !ok {
		return false
	}
	defer r.closeFiles()
	if !validOID(newOID) || newOID == ZeroOID || !r.refWritable(vars, ref) {
		return false
	}
	if has, okHas := r.hasObject(newOID); !okHas || !has {
		return false
	}
	packed, ok := r.packedRefs()
	if !ok {
		return false
	}
	for name := range packed {
		if strings.HasPrefix(name, ref+"/") || strings.HasPrefix(ref, name+"/") {
			return false
		}
	}
	path := filepath.Join(r.common, filepath.FromSlash(ref))
	for p := filepath.Dir(path); p != r.common && p != filepath.Dir(p); p = filepath.Dir(p) {
		if st, err := os.Lstat(p); err == nil && !st.IsDir() {
			return false
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	if st, err := os.Lstat(path); err == nil && !st.Mode().IsRegular() || err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return false
	}
	lockPath := path + ".lock"
	lock, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return false
	}
	committed := false
	defer func() {
		if !committed {
			_ = lock.Close()
			_ = os.Remove(lockPath)
		}
	}()
	r.packedRead = false // read again under the lock
	cur, target, _, okRaw := r.readRaw(ref)
	if !okRaw || target != "" {
		return false
	}
	switch {
	case oldOID == "":
	case oldOID == ZeroOID:
		if cur != "" {
			return false
		}
	case !strings.EqualFold(oldOID, cur):
		return false
	}
	if _, err := lock.WriteString(newOID + "\n"); err != nil || lock.Sync() != nil || lock.Close() != nil {
		return false
	}
	if err := os.Rename(lockPath, path); err != nil {
		return false
	}
	committed = true
	return true
}

// refWritable is true for a ref under refs/ that git writes as a loose file alone: no reflog kept or there, no
// reference-transaction hook, no lock timeout to wait out.
func (r *nativeRepo) refWritable(vars map[string]string, ref string) bool {
	if !strings.HasPrefix(ref, "refs/") || !plainRefName(ref) {
		return false
	}
	for _, p := range []string{"refs/heads/", "refs/remotes/", "refs/notes/", "refs/worktree/", "refs/bisect/", "refs/rewritten/"} {
		if strings.HasPrefix(ref, p) {
			return false // logged by default, or the worktree's own
		}
	}
	entries, ok := r.configFiles(vars)
	if !ok {
		return false
	}
	hooks := filepath.Join(r.common, "hooks")
	for _, e := range entries {
		switch e.name {
		case "core.logallrefupdates":
			if strings.EqualFold(e.value, "always") {
				return false
			}
		case "core.hookspath":
			hooks = e.value
		case "core.preciousobjects", "core.filesreflocktimeout", "core.packedrefstimeout":
			return false
		}
	}
	if hooks != os.DevNull {
		if !filepath.IsAbs(hooks) {
			return false
		}
		if _, err := os.Lstat(filepath.Join(hooks, "reference-transaction")); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	if _, err := os.Lstat(filepath.Join(r.common, "logs", filepath.FromSlash(ref))); !errors.Is(err, fs.ErrNotExist) {
		return false // git appends to a reflog that is there
	}
	return true
}

// nativeDeleteRefs is `git update-ref -d <ref> [<old>]` (one ref, old optional) or update-ref --stdin's delete lines
// (several, in one transaction): each ref a loose file only (not packed, no reflog), locked, checked, removed, and the
// folders it leaves empty below refs/<first>/ removed as git removes them. ok is false, with nothing changed, whenever
// git might do otherwise (a packed or missing ref, a symbolic one, a lock held, an old value that does not match).
func nativeDeleteRefs(dir string, env []string, refs []string, oldOID string) bool {
	return nativeDeleteRefsCtx(context.Background(), dir, env, refs, oldOID)
}

func nativeDeleteRefsCtx(ctx context.Context, dir string, env []string, refs []string, oldOID string) bool {
	if len(refs) == 0 || oldOID != "" && (len(refs) != 1 || !validOID(oldOID) || oldOID == ZeroOID) {
		return false
	}
	r, vars, ok := writeRepoCtx(ctx, dir, env)
	if !ok {
		return false
	}
	defer r.closeFiles()
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref] || !r.refWritable(vars, ref) {
			return false
		}
		seen[ref] = true
	}
	var locks []string
	defer func() {
		for _, l := range locks {
			_ = os.Remove(l)
		}
	}()
	paths := make([]string, len(refs))
	for i, ref := range refs {
		paths[i] = filepath.Join(r.common, filepath.FromSlash(ref))
		if st, err := os.Lstat(paths[i]); err != nil || !st.Mode().IsRegular() {
			return false
		}
		lock, err := os.OpenFile(paths[i]+".lock", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if err != nil {
			return false
		}
		locks = append(locks, paths[i]+".lock")
		if lock.Close() != nil {
			return false
		}
	}
	// packed-refs.lock for the whole check and removal, as git's delete transaction takes it: a pack-refs that read a
	// ref before the removal cannot write it back into packed-refs after; one that holds the lock leaves it to git
	packedLock := filepath.Join(r.common, "packed-refs.lock")
	pl, err := os.OpenFile(packedLock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return false
	}
	locks = append(locks, packedLock)
	if pl.Close() != nil {
		return false
	}
	r.packedRead = false // read again under the locks
	packed, ok := r.packedRefs()
	if !ok {
		return false
	}
	for _, ref := range refs {
		if _, has := packed[ref]; has {
			return false // git rewrites packed-refs too
		}
		cur, target, found, okRaw := r.readRaw(ref)
		if !okRaw || !found || target != "" || oldOID != "" && !strings.EqualFold(cur, oldOID) {
			return false
		}
	}
	for _, p := range paths {
		if os.Remove(p) != nil {
			return false
		}
	}
	_ = os.Remove(packedLock)
	for i, ref := range refs {
		_ = os.Remove(locks[i])
		parts := strings.Split(ref, "/")
		for n := len(parts) - 1; n > 2; n-- { // git keeps refs/<first>/
			if os.Remove(filepath.Join(r.common, filepath.FromSlash(strings.Join(parts[:n], "/")))) != nil {
				break
			}
		}
	}
	locks = nil
	return true
}

// NativeWrite makes the ref writes `git update-ref <ref> <new> [<old>]` and `git update-ref -d <ref> [<old>]` (a full
// ref name, full object names) in Go when it can be sure of git's result, which prints nothing; ok is false otherwise.
func NativeWrite(dir string, env []string, args []string) (stdout, stderr string, code int, err error, ok bool) {
	return NativeWriteWithContext(context.Background(), dir, env, args)
}

// NativeWriteWithContext performs a native ref write using ctx's session canonicalDir cache and invalidates the session on success.
func NativeWriteWithContext(ctx context.Context, dir string, env []string, args []string) (stdout, stderr string, code int, err error, ok bool) {
	if len(args) < 3 || len(args) > 4 || args[0] != "update-ref" {
		return "", "", 0, nil, false
	}
	if args[1] == "-d" {
		old := ""
		if len(args) == 4 {
			old = args[3]
		}
		if nativeDeleteRefsCtx(ctx, dir, env, args[2:3], old) {
			InvalidateSession(ctx)
			return "", "", 0, nil, true
		}
		return "", "", 0, nil, false
	}
	old := ""
	if len(args) == 4 {
		old = args[3]
	}
	if !validOID(args[2]) || old != "" && !validOID(old) {
		return "", "", 0, nil, false
	}
	if nativeUpdateRefCtx(ctx, dir, env, args[1], strings.ToLower(args[2]), strings.ToLower(old)) {
		InvalidateSession(ctx)
		return "", "", 0, nil, true
	}
	return "", "", 0, nil, false
}

// DeleteRefs deletes refs in one transaction, as `git update-ref --stdin` given a delete line for each does, in Go when
// it can be sure of git's result; ok is false (nothing changed) otherwise, and the caller runs git.
func DeleteRefs(dir string, env []string, refs []string) bool {
	return nativeDeleteRefs(dir, env, refs, "")
}
