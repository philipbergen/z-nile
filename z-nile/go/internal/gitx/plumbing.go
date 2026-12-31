// Package gitx implements index-free git plumbing commits and linked worktree management.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// ZeroOID is the 40-zero SHA-1 object ID used for create-only compare-and-swap ref updates.
const ZeroOID = "0000000000000000000000000000000000000000"

// TreeChange describes one file addition, update, or deletion for BuildTree and PlumbingCommit.
type TreeChange struct {
	Path    string
	Content []byte
	Mode    string
	Delete  bool
}

// CommitOptions configures CommitTree and optional ref updates for PlumbingCommit.
type CommitOptions struct {
	Parent      string
	Message     string
	AuthorName  string
	AuthorEmail string
	UpdateRef   string
	OldRefOID   string
	Env         []string
}

func isHexOID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func validateTreePath(path string) ([]string, error) {
	if path == "" {
		return nil, errors.New("tree change path is empty")
	}
	if strings.HasPrefix(path, "/") || strings.HasSuffix(path, "/") {
		return nil, fmt.Errorf("tree change path must not start or end with '/': %q", path)
	}
	if strings.ContainsAny(path, "\x00\r\n") {
		return nil, fmt.Errorf("tree change path contains invalid control characters: %q", path)
	}
	parts := strings.Split(path, "/")
	for _, seg := range parts {
		if seg == "" || seg == "." || seg == ".." || strings.EqualFold(seg, ".git") {
			return nil, fmt.Errorf("tree change path has forbidden segment %q in %q", seg, path)
		}
	}
	return parts, nil
}

// LookGitInEnv resolves the git executable strictly against env's PATH (falling back to "/usr/bin:/bin") relative to dir.
func LookGitInEnv(dir string, env []string) (string, error) {
	pathVal := "/usr/bin:/bin"
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			pathVal = v
		}
	}
	if pathVal == "" {
		return "", &exec.Error{Name: "git", Err: exec.ErrNotFound}
	}
	for _, seg := range filepath.SplitList(pathVal) {
		base := seg
		if base == "" {
			base = "."
		}
		if !filepath.IsAbs(base) && dir != "" {
			base = filepath.Join(dir, base)
		}
		cand := filepath.Join(base, "git")
		st, err := os.Stat(cand)
		if err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			if abs, absErr := filepath.Abs(cand); absErr == nil {
				return PreferRealGit(abs), nil
			}
			return PreferRealGit(cand), nil
		}
	}
	return "", &exec.Error{Name: "git", Err: exec.ErrNotFound}
}

// RunEnv executes git with args in dir using env (when non-nil) and optional stdin, returning stdout, stderr, and any error.
// A query in Recall's table, given no standard input by a caller whose context is not done, may be answered from the
// memo while the files its answer depends on are unchanged, and a read SessionRead serves from the context's session.
func RunEnv(ctx context.Context, dir string, env []string, stdin []byte, args ...string) (stdout, stderr string, err error) {
	if stdin != nil || ctx.Err() != nil {
		out, errOut, runErr := runEnv(ctx, dir, env, stdin, args...)
		if !IsReadOnlyGitArgs(args) {
			InvalidateSession(ctx)
		}
		return out, errOut, runErr
	}
	if errOut, _, e, ok := FetchAnswerWithContext(ctx, dir, env, args); ok {
		return "", errOut, e // a quiet fetch from a local origin whose outcome is sure (f0643)
	}
	if out, errOut, _, e, ok := NativeWriteWithContext(ctx, dir, env, args); ok {
		return out, errOut, e
	}
	if out, errOut, _, e, ok := NativeWithContext(ctx, dir, env, args); ok {
		return out, errOut, e
	}
	if out, errOut, _, e, ok := ReadAnswer(ctx, dir, env, args); ok {
		return out, errOut, e
	}
	stdout, stderr, _, err = RecallWithContext(ctx, dir, env, args, func() (string, string, int, error) {
		out, errOut, runErr := runEnv(ctx, dir, env, nil, args...)
		if !IsReadOnlyGitArgs(args) {
			InvalidateSession(ctx)
		}
		return out, errOut, execErrorCode(runErr), runErr
	})
	return stdout, stderr, err
}

// runEnv starts one git process for RunEnv.
func runEnv(ctx context.Context, dir string, env []string, stdin []byte, args ...string) (stdout, stderr string, err error) {
	lookupEnv := env
	if lookupEnv == nil {
		lookupEnv = os.Environ()
	}
	gitPath, lookErr := LookGitInEnv(dir, lookupEnv)
	if lookErr != nil {
		return "", "", lookErr
	}
	cmd := exec.CommandContext(ctx, gitPath, args...)
	if len(cmd.Args) > 0 {
		cmd.Args[0] = "git"
	}
	if env != nil {
		cmd.Env = env
	}
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

// Run executes git with args in dir and optional stdin, returning stdout, stderr, and any error.
func Run(ctx context.Context, dir string, stdin []byte, args ...string) (stdout, stderr string, err error) {
	return RunEnv(ctx, dir, nil, stdin, args...)
}

// HashObjectEnv writes content into git's object store as a blob using env and returns its object ID.
func HashObjectEnv(ctx context.Context, dir string, env []string, content []byte) (string, error) {
	if oids, ok := nativeBlobs(dir, env, [][]byte{content}); ok {
		return oids[0], nil
	}
	stdout, stderr, err := RunEnv(ctx, dir, env, content, "hash-object", "-w", "--stdin")
	if err != nil {
		return "", fmt.Errorf("git hash-object: %s (%w)", strings.TrimSpace(stderr), err)
	}
	oid := strings.TrimSpace(stdout)
	if !isHexOID(oid) {
		return "", fmt.Errorf("git hash-object returned invalid oid %q", oid)
	}
	return oid, nil
}

// HashObject writes content into git's object store as a blob and returns its object ID.
func HashObject(ctx context.Context, dir string, content []byte) (string, error) {
	return HashObjectEnv(ctx, dir, nil, content)
}

type treeNode struct {
	isFile   bool
	delete   bool
	blob     string
	mode     string
	children map[string]*treeNode
}

func newTreeNode() *treeNode {
	return &treeNode{children: make(map[string]*treeNode)}
}

func insertNode(root *treeNode, parts []string, leaf *treeNode) error {
	cur := root
	for i := 0; i < len(parts)-1; i++ {
		seg := parts[i]
		next, ok := cur.children[seg]
		if !ok {
			next = newTreeNode()
			cur.children[seg] = next
		} else if next.isFile || next.delete {
			return fmt.Errorf("conflicting file and directory path at %q", strings.Join(parts[:i+1], "/"))
		}
		cur = next
	}
	last := parts[len(parts)-1]
	if existing, ok := cur.children[last]; ok {
		if len(existing.children) > 0 {
			return fmt.Errorf("conflicting file and directory path at %q", strings.Join(parts, "/"))
		}
		return fmt.Errorf("duplicate tree change path %q", strings.Join(parts, "/"))
	}
	cur.children[last] = leaf
	return nil
}

// treeToWrite is one tree BuildTreeEnv writes: its entries in git's order and the id it predicts for them.
type treeToWrite struct {
	path    string
	entries []treeEntry
	oid     string
}

// collectDirs lists the directory nodes of the change tree, the root ("") first.
func collectDirs(node *treeNode, prefix string, out *[]string) {
	*out = append(*out, prefix)
	names := make([]string, 0, len(node.children))
	for name, child := range node.children {
		if !child.isFile && !child.delete {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		collectDirs(node.children[name], joinTreePath(prefix, name), out)
	}
}

func joinTreePath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "/" + name
}

// assembleTree applies node's changes to the base entries of its directory in memory, bottom-up, appending every
// tree it makes to batch (children before parents) and returning the tree's predicted id, or emptied when nothing is
// left in it.
func assembleTree(node *treeNode, prefix string, base map[string][]treeEntry, hexLen int, batch *[]treeToWrite) (string, bool, error) {
	entries := make(map[string]treeEntry, len(base[prefix])+len(node.children))
	for _, e := range base[prefix] {
		entries[e.Name] = e
	}
	names := make([]string, 0, len(node.children))
	for name := range node.children {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		child := node.children[name]
		path := joinTreePath(prefix, name)
		existing, has := entries[name]
		switch {
		case child.delete:
			delete(entries, name)
		case child.isFile:
			if has && existing.isTree() {
				return "", false, fmt.Errorf("%s is a directory in base tree, cannot replace with file", path)
			}
			entries[name] = treeEntry{Mode: child.mode, Name: name, OID: child.blob}
		default:
			if has && !existing.isTree() {
				return "", false, fmt.Errorf("%s is a file in base tree, not a directory", path)
			}
			sub, emptied, err := assembleTree(child, path, base, hexLen, batch)
			if err != nil {
				return "", false, err
			}
			if emptied {
				delete(entries, name)
			} else {
				entries[name] = treeEntry{Mode: "40000", Name: name, OID: sub}
			}
		}
	}
	if len(entries) == 0 {
		return "", true, nil
	}
	list := make([]treeEntry, 0, len(entries))
	for _, e := range entries {
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool { return treeSortKey(list[i]) < treeSortKey(list[j]) })
	content, err := encodeTreeObject(list)
	if err != nil {
		return "", false, err
	}
	oid := objectID("tree", content, hexLen)
	*batch = append(*batch, treeToWrite{path: prefix, entries: list, oid: oid})
	return oid, false, nil
}

// entryType is the object type a tree entry of mode names.
func entryType(mode string) string {
	switch mode {
	case "40000", "040000":
		return "tree"
	case "160000":
		return "commit"
	}
	return "blob"
}

// writeTrees writes every tree of batch, in order, through ONE git mktree -z --batch, and verifies each id git
// returns is the one predicted.
func writeTrees(ctx context.Context, dir string, env []string, batch []treeToWrite) error {
	if len(batch) == 0 || nativeTrees(dir, env, batch) {
		return nil
	}
	var in bytes.Buffer
	for _, t := range batch {
		for _, e := range t.entries {
			mode := e.Mode
			if mode == "40000" {
				mode = "040000"
			}
			fmt.Fprintf(&in, "%s %s %s\t%s\x00", mode, entryType(e.Mode), e.OID, e.Name)
		}
		in.WriteByte(0)
	}
	stdout, stderr, err := RunEnv(ctx, dir, env, in.Bytes(), "mktree", "-z", "--batch")
	if err != nil {
		return fmt.Errorf("git mktree --batch: %s (%w)", strings.TrimSpace(stderr), err)
	}
	got := strings.Fields(stdout)
	if len(got) != len(batch) {
		return fmt.Errorf("git mktree --batch wrote %d trees, want %d", len(got), len(batch))
	}
	for i, t := range batch {
		if !strings.EqualFold(got[i], t.oid) {
			where := t.path
			if where == "" {
				where = "the root"
			}
			return fmt.Errorf("git mktree wrote %s at %s, predicted %s", got[i], where, t.oid)
		}
	}
	return nil
}

func emptyTreeOID(ctx context.Context, dir string, env []string) (string, error) {
	if _, _, ok := writeRepo(dir, env); ok {
		return emptyTreeSHA1, nil
	}
	stdout, stderr, err := RunEnv(ctx, dir, env, []byte{}, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return "", fmt.Errorf("compute empty tree oid: %s (%w)", strings.TrimSpace(stderr), err)
	}
	oid := strings.TrimSpace(stdout)
	if !isHexOID(oid) {
		return "", fmt.Errorf("invalid empty tree oid %q", oid)
	}
	return oid, nil
}

// BuildTreeEnv builds a new git tree object from baseTree (a tree or commit, "" for none) and changes using env
// without touching the index or working tree, in a fixed number of git processes whatever the number of changes: one
// cat-file --batch for every base tree along the changed paths, one hash-object for the new blobs, one mktree --batch
// for every new tree (ids predicted in Go and verified), and the diff-tree that verifies no undeclared path changed.
func BuildTreeEnv(ctx context.Context, dir string, env []string, baseTree string, changes []TreeChange) (string, error) {
	root := newTreeNode()
	declared := make(map[string]bool, len(changes))
	var contents [][]byte
	var leaves []*treeNode

	for _, c := range changes {
		parts, err := validateTreePath(c.Path)
		if err != nil {
			return "", err
		}
		if declared[c.Path] {
			return "", fmt.Errorf("duplicate tree change path %q", c.Path)
		}
		declared[c.Path] = true

		if c.Delete {
			if err := insertNode(root, parts, &treeNode{delete: true}); err != nil {
				return "", err
			}
			continue
		}
		mode := c.Mode
		if mode == "" {
			mode = "100644"
		}
		if mode != "100644" && mode != "100755" {
			return "", fmt.Errorf("unsupported file mode %q for %q (expected 100644 or 100755)", mode, c.Path)
		}
		leaf := &treeNode{isFile: true, mode: mode}
		if err := insertNode(root, parts, leaf); err != nil {
			return "", err
		}
		contents = append(contents, c.Content)
		leaves = append(leaves, leaf)
	}

	hexLen := 0
	base := map[string][]treeEntry{}
	if baseTree != "" {
		var dirs []string
		collectDirs(root, "", &dirs)
		specs := make([]string, len(dirs))
		for i, d := range dirs {
			if d == "" {
				specs[i] = baseTree + "^{tree}"
			} else {
				specs[i] = baseTree + "^{tree}:" + d
			}
		}
		results, err := catFileBatch(ctx, dir, env, specs)
		if err != nil {
			return "", err
		}
		if len(results) == 0 || results[0].Missing || results[0].Type != "tree" {
			return "", fmt.Errorf("base tree %s cannot be read", baseTree)
		}
		hexLen = len(results[0].OID)
		for i, res := range results {
			if res.Missing || res.Type != "tree" {
				continue
			}
			entries, err := parseTreeObject(res.Content, hexLen)
			if err != nil {
				return "", fmt.Errorf("base tree at %q: %w", dirs[i], err)
			}
			base[dirs[i]] = entries
		}
	}

	oids, err := HashObjectsEnv(ctx, dir, env, contents)
	if err != nil {
		return "", err
	}
	for i, leaf := range leaves {
		leaf.blob = strings.ToLower(oids[i])
		if hexLen == 0 {
			hexLen = len(leaf.blob)
		} else if len(leaf.blob) != hexLen {
			return "", fmt.Errorf("blob id %s does not match the base tree's object format", leaf.blob)
		}
	}
	if hexLen == 0 {
		hexLen = 40
	}

	var batch []treeToWrite
	predicted, emptied, err := assembleTree(root, "", base, hexLen, &batch)
	if err != nil {
		return "", err
	}
	if err := writeTrees(ctx, dir, env, batch); err != nil {
		return "", err
	}
	newTree := predicted
	var emptyTree string
	if emptied || baseTree == "" {
		if emptyTree, err = emptyTreeOID(ctx, dir, env); err != nil {
			return "", err
		}
		if emptied {
			newTree = emptyTree
		}
	}

	compareBase := baseTree
	if compareBase == "" {
		compareBase = emptyTree
	}
	diffOut, ok := nativeTreeDiff(dir, env, compareBase, newTree)
	if !ok {
		var diffErr string
		diffOut, diffErr, err = RunEnv(ctx, dir, env, nil, "diff-tree", "-r", "--no-renames", "-z", "--name-only", compareBase, newTree)
		if err != nil {
			return "", fmt.Errorf("git diff-tree verification: %s (%w)", strings.TrimSpace(diffErr), err)
		}
	}
	for _, p := range strings.Split(diffOut, "\x00") {
		if p != "" && !declared[p] {
			return "", fmt.Errorf("built tree unexpectedly modified undeclared path %q", p)
		}
	}
	return newTree, nil
}

// BuildTree builds a new git tree object from baseTree and changes without touching the index or working tree.
func BuildTree(ctx context.Context, dir, baseTree string, changes []TreeChange) (string, error) {
	return BuildTreeEnv(ctx, dir, nil, baseTree, changes)
}

func setEnvVars(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, entry := range base {
		k := entry
		if eq := strings.IndexByte(entry, '='); eq >= 0 {
			k = entry[:eq]
		}
		if _, drop := overrides[k]; drop {
			continue
		}
		out = append(out, entry)
	}
	keys := make([]string, 0, len(overrides))
	for k := range overrides {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, k+"="+overrides[k])
	}
	return out
}

// CommitTreeEnv creates a commit object from treeSHA and optional parentSHA using plumbing and env.
func CommitTreeEnv(ctx context.Context, dir string, env []string, treeSHA, parentSHA, message, authorName, authorEmail string) (string, error) {
	var parents []string
	if parentSHA != "" {
		parents = []string{parentSHA}
	}
	// `commit-tree -m` ends the message with one newline; the message goes in on stdin here, so it is given that newline
	if !strings.HasSuffix(message, "\n") {
		message += "\n"
	}
	who := CommitIdentity{AuthorName: authorName, AuthorEmail: authorEmail, CommitterName: authorName, CommitterEmail: authorEmail}
	return CommitTreeParentsEnv(ctx, dir, env, treeSHA, parents, message, who)
}

// CommitTree creates a commit object from treeSHA and optional parentSHA using plumbing only.
func CommitTree(ctx context.Context, dir, treeSHA, parentSHA, message, authorName, authorEmail string) (string, error) {
	return CommitTreeEnv(ctx, dir, nil, treeSHA, parentSHA, message, authorName, authorEmail)
}

// UpdateRefEnv updates git ref to newSHA using env, optionally requiring current ref value oldSHA for CAS safety.
func UpdateRefEnv(ctx context.Context, dir string, env []string, ref, newSHA, oldSHA string) error {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return fmt.Errorf("invalid git ref %q", ref)
	}
	if !isHexOID(newSHA) {
		return fmt.Errorf("invalid new ref oid %q", newSHA)
	}
	if nativeUpdateRef(dir, env, ref, newSHA, oldSHA) {
		return nil
	}
	args := []string{"update-ref", ref, newSHA}
	if oldSHA != "" {
		args = append(args, oldSHA)
	}
	_, stderr, err := RunEnv(ctx, dir, env, nil, args...)
	if err != nil {
		return fmt.Errorf("git update-ref %s: %s (%w)", ref, strings.TrimSpace(stderr), err)
	}
	return nil
}

// UpdateRef updates git ref to newSHA, optionally requiring current ref value oldSHA for CAS safety.
func UpdateRef(ctx context.Context, dir, ref, newSHA, oldSHA string) error {
	return UpdateRefEnv(ctx, dir, nil, ref, newSHA, oldSHA)
}

// PlumbingCommit builds a tree, creates a commit, and optionally updates a ref without touching index, working tree, or HEAD.
func PlumbingCommit(ctx context.Context, dir string, changes []TreeChange, opts CommitOptions) (string, error) {
	baseTree := ""
	if opts.Parent != "" {
		stdout, stderr, err := RunEnv(ctx, dir, opts.Env, nil, "rev-parse", "--verify", opts.Parent+"^{tree}")
		if err != nil {
			return "", fmt.Errorf("resolve parent tree %s: %s (%w)", opts.Parent, strings.TrimSpace(stderr), err)
		}
		baseTree = strings.TrimSpace(stdout)
		if !isHexOID(baseTree) {
			return "", fmt.Errorf("invalid parent tree oid %q", baseTree)
		}
	}
	treeSHA, err := BuildTreeEnv(ctx, dir, opts.Env, baseTree, changes)
	if err != nil {
		return "", err
	}
	commitSHA, err := CommitTreeEnv(ctx, dir, opts.Env, treeSHA, opts.Parent, opts.Message, opts.AuthorName, opts.AuthorEmail)
	if err != nil {
		return "", err
	}
	if opts.UpdateRef != "" {
		if err := UpdateRefEnv(ctx, dir, opts.Env, opts.UpdateRef, commitSHA, opts.OldRefOID); err != nil {
			return "", err
		}
	}
	return commitSHA, nil
}

// ErrMergeConflict says git merge-tree found conflicting paths.
var ErrMergeConflict = errors.New("git merge-tree conflict")

// MergeTreeWriteTreeEnv merges ours and theirs over mergeBase (three commit ids) in the object database only, read by
// the one merge-tree reader (MergeTreeWithBaseEnv): a conflict returns the tree, the conflicted paths and
// ErrMergeConflict; any other failure is another error.
func MergeTreeWriteTreeEnv(ctx context.Context, dir string, env []string, mergeBase, ours, theirs string) (MergeTreeResult, error) {
	for _, oid := range []string{mergeBase, ours, theirs} {
		if !isHexOID(oid) {
			return MergeTreeResult{}, fmt.Errorf("invalid commit sha %q", oid)
		}
	}
	res, err := MergeTreeWithBaseEnv(ctx, dir, env, mergeBase, ours, theirs)
	if err == nil && res.Conflict {
		return res, ErrMergeConflict
	}
	return res, err
}

// CommitIdentity is a commit's author and committer, with their raw dates ("<unix> <+hhmm>").
type CommitIdentity struct{ AuthorName, AuthorEmail, AuthorDate, CommitterName, CommitterEmail, CommitterDate string }

// CommitMeta is a commit object read back: its tree, parents, identity and message bytes.
type CommitMeta struct {
	Tree     string
	Parents  []string
	Identity CommitIdentity
	Message  string
}

// parseIdent splits a "Name <email> <unix> <+hhmm>" header value.
func parseIdent(v string) (name, email, date string) {
	lt, gt := strings.Index(v, "<"), strings.LastIndex(v, ">")
	if lt < 0 || gt < lt {
		return strings.TrimSpace(v), "", ""
	}
	return strings.TrimSpace(v[:lt]), v[lt+1 : gt], strings.TrimSpace(v[gt+1:])
}

// ReadCommit reads a commit object with git cat-file.
func ReadCommit(ctx context.Context, dir string, env []string, sha string) (CommitMeta, error) {
	if !isHexOID(sha) {
		return CommitMeta{}, fmt.Errorf("invalid commit sha %q", sha)
	}
	stdout, stderr, err := RunEnv(ctx, dir, env, nil, "cat-file", "commit", sha)
	if err != nil {
		return CommitMeta{}, fmt.Errorf("git cat-file commit %s: %s (%w)", sha, strings.TrimSpace(stderr), err)
	}
	head, msg, _ := strings.Cut(stdout, "\n\n")
	var m CommitMeta
	m.Message = msg
	for _, line := range strings.Split(head, "\n") {
		key, val, _ := strings.Cut(line, " ")
		switch key {
		case "tree":
			m.Tree = val
		case "parent":
			m.Parents = append(m.Parents, val)
		case "author":
			m.Identity.AuthorName, m.Identity.AuthorEmail, m.Identity.AuthorDate = parseIdent(val)
		case "committer":
			m.Identity.CommitterName, m.Identity.CommitterEmail, m.Identity.CommitterDate = parseIdent(val)
		}
	}
	if !isHexOID(m.Tree) {
		return CommitMeta{}, fmt.Errorf("%s is not a commit with a tree", sha)
	}
	return m, nil
}

// CommitTreeParentsEnv writes a commit of tree with the given parents, message and identity, and returns its id.
func CommitTreeParentsEnv(ctx context.Context, dir string, env []string, tree string, parents []string, message string, who CommitIdentity) (string, error) {
	if !isHexOID(tree) {
		return "", fmt.Errorf("invalid tree sha %q", tree)
	}
	args := []string{"commit-tree", tree}
	for _, p := range parents {
		if !isHexOID(p) {
			return "", fmt.Errorf("invalid parent sha %q", p)
		}
		args = append(args, "-p", p)
	}
	if sha, ok := nativeCommit(dir, env, tree, parents, message, who); ok {
		return sha, nil
	}
	overrides := map[string]string{}
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": who.AuthorName, "GIT_AUTHOR_EMAIL": who.AuthorEmail,
		"GIT_AUTHOR_DATE": who.AuthorDate, "GIT_COMMITTER_NAME": who.CommitterName, "GIT_COMMITTER_EMAIL": who.CommitterEmail,
		"GIT_COMMITTER_DATE": who.CommitterDate} {
		if v != "" {
			overrides[k] = v
		}
	}
	runEnv := env
	if len(overrides) > 0 {
		base := env
		if base == nil {
			base = os.Environ()
		}
		runEnv = setEnvVars(base, overrides)
	}
	stdout, stderr, err := RunEnv(ctx, dir, runEnv, []byte(message), args...)
	if err != nil {
		return "", fmt.Errorf("git commit-tree: %s (%w)", strings.TrimSpace(stderr), err)
	}
	sha := strings.TrimSpace(stdout)
	if !isHexOID(sha) {
		return "", fmt.Errorf("git commit-tree returned invalid oid %q", sha)
	}
	return sha, nil
}

// LsRemoteRef reads one ref of a remote without changing anything locally.
func LsRemoteRef(ctx context.Context, dir string, env []string, remote, ref string) (string, error) {
	stdout, stderr, err := RunEnv(ctx, dir, env, nil, "ls-remote", "--", remote, ref)
	if err != nil {
		return "", fmt.Errorf("git ls-remote %s %s: %s (%w)", remote, ref, strings.TrimSpace(stderr), err)
	}
	for _, line := range strings.Split(stdout, "\n") {
		sha, name, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if ok && name == ref && isHexOID(sha) {
			return sha, nil
		}
	}
	return "", fmt.Errorf("git ls-remote %s: no %s", remote, ref)
}
