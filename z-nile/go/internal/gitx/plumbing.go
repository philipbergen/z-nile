// Package gitx implements index-free git plumbing commits and linked worktree management.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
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

// Run executes git with args in dir and optional stdin, returning stdout, stderr, and any error.
func Run(ctx context.Context, dir string, stdin []byte, args ...string) (stdout, stderr string, err error) {
	cmd := exec.CommandContext(ctx, "git", args...)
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

// HashObject writes content into git's object store as a blob and returns its object ID.
func HashObject(ctx context.Context, dir string, content []byte) (string, error) {
	stdout, stderr, err := Run(ctx, dir, content, "hash-object", "-w", "--stdin")
	if err != nil {
		return "", fmt.Errorf("git hash-object: %s (%w)", strings.TrimSpace(stderr), err)
	}
	oid := strings.TrimSpace(stdout)
	if !isHexOID(oid) {
		return "", fmt.Errorf("git hash-object returned invalid oid %q", oid)
	}
	return oid, nil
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

func parseLSTreeEntry(rec string) (meta, name string, ok bool) {
	tab := strings.IndexByte(rec, '\t')
	if tab <= 0 || tab == len(rec)-1 {
		return "", "", false
	}
	return rec[:tab], rec[tab+1:], true
}

func makeTree(ctx context.Context, dir, baseTreeish string, node *treeNode, prefix string) (string, bool, error) {
	entries := make(map[string]string)
	if baseTreeish != "" {
		stdout, stderr, err := Run(ctx, dir, nil, "ls-tree", "-z", baseTreeish)
		if err != nil {
			return "", false, fmt.Errorf("git ls-tree %s: %s (%w)", baseTreeish, strings.TrimSpace(stderr), err)
		}
		for _, rec := range strings.Split(stdout, "\x00") {
			if rec == "" {
				continue
			}
			meta, name, ok := parseLSTreeEntry(rec)
			if !ok {
				return "", false, fmt.Errorf("cannot parse ls-tree entry at %s: %q", prefix, rec)
			}
			entries[name] = meta
		}
	}

	childNames := make([]string, 0, len(node.children))
	for name := range node.children {
		childNames = append(childNames, name)
	}
	sort.Strings(childNames)

	for _, name := range childNames {
		child := node.children[name]
		switch {
		case child.delete:
			delete(entries, name)
		case child.isFile:
			if existing, ok := entries[name]; ok && strings.HasPrefix(existing, "040000 tree ") {
				return "", false, fmt.Errorf("%s%s is a directory in base tree, cannot replace with file", prefix, name)
			}
			entries[name] = fmt.Sprintf("%s blob %s", child.mode, child.blob)
		default:
			var subBase string
			if existing, ok := entries[name]; ok {
				if !strings.HasPrefix(existing, "040000 tree ") {
					return "", false, fmt.Errorf("%s%s is a file in base tree, not a directory", prefix, name)
				}
				subBase = strings.TrimPrefix(existing, "040000 tree ")
			}
			subSHA, emptied, err := makeTree(ctx, dir, subBase, child, prefix+name+"/")
			if err != nil {
				return "", false, err
			}
			if emptied {
				delete(entries, name)
			} else {
				entries[name] = "040000 tree " + subSHA
			}
		}
	}

	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)

	var buf bytes.Buffer
	for _, name := range names {
		buf.WriteString(entries[name])
		buf.WriteByte('\t')
		buf.WriteString(name)
		buf.WriteByte(0)
	}

	stdout, stderr, err := Run(ctx, dir, buf.Bytes(), "mktree", "-z")
	if err != nil {
		return "", false, fmt.Errorf("git mktree at %s: %s (%w)", prefix, strings.TrimSpace(stderr), err)
	}
	treeSHA := strings.TrimSpace(stdout)
	if !isHexOID(treeSHA) {
		return "", false, fmt.Errorf("git mktree returned invalid oid %q", treeSHA)
	}
	return treeSHA, len(entries) == 0, nil
}

func emptyTreeOID(ctx context.Context, dir string) (string, error) {
	stdout, stderr, err := Run(ctx, dir, []byte{}, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return "", fmt.Errorf("compute empty tree oid: %s (%w)", strings.TrimSpace(stderr), err)
	}
	oid := strings.TrimSpace(stdout)
	if !isHexOID(oid) {
		return "", fmt.Errorf("invalid empty tree oid %q", oid)
	}
	return oid, nil
}

// BuildTree builds a new git tree object from baseTree and changes without touching the index or working tree.
func BuildTree(ctx context.Context, dir, baseTree string, changes []TreeChange) (string, error) {
	root := newTreeNode()
	declared := make(map[string]bool, len(changes))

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
		blob, err := HashObject(ctx, dir, c.Content)
		if err != nil {
			return "", err
		}
		if err := insertNode(root, parts, &treeNode{isFile: true, blob: blob, mode: mode}); err != nil {
			return "", err
		}
	}

	compareBase := baseTree
	if compareBase == "" {
		var err error
		compareBase, err = emptyTreeOID(ctx, dir)
		if err != nil {
			return "", err
		}
	}

	newTree, _, err := makeTree(ctx, dir, baseTree, root, "")
	if err != nil {
		return "", err
	}

	diffOut, diffErr, err := Run(ctx, dir, nil, "diff-tree", "-r", "--no-renames", "-z", "--name-only", compareBase, newTree)
	if err != nil {
		return "", fmt.Errorf("git diff-tree verification: %s (%w)", strings.TrimSpace(diffErr), err)
	}
	for _, p := range strings.Split(diffOut, "\x00") {
		if p != "" && !declared[p] {
			return "", fmt.Errorf("built tree unexpectedly modified undeclared path %q", p)
		}
	}
	return newTree, nil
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

// CommitTree creates a commit object from treeSHA and optional parentSHA using plumbing only.
func CommitTree(ctx context.Context, dir, treeSHA, parentSHA, message, authorName, authorEmail string) (string, error) {
	if !isHexOID(treeSHA) {
		return "", fmt.Errorf("invalid tree sha %q", treeSHA)
	}
	args := make([]string, 0, 10)
	overrides := make(map[string]string)
	if authorName != "" {
		args = append(args, "-c", "user.name="+authorName)
		overrides["GIT_AUTHOR_NAME"] = authorName
		overrides["GIT_COMMITTER_NAME"] = authorName
	}
	if authorEmail != "" {
		args = append(args, "-c", "user.email="+authorEmail)
		overrides["GIT_AUTHOR_EMAIL"] = authorEmail
		overrides["GIT_COMMITTER_EMAIL"] = authorEmail
	}
	args = append(args, "commit-tree", treeSHA)
	if parentSHA != "" {
		args = append(args, "-p", parentSHA)
	}
	args = append(args, "-m", message)

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if len(overrides) > 0 {
		cmd.Env = setEnvVars(os.Environ(), overrides)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git commit-tree: %s (%w)", strings.TrimSpace(errBuf.String()), err)
	}
	sha := strings.TrimSpace(outBuf.String())
	if !isHexOID(sha) {
		return "", fmt.Errorf("git commit-tree returned invalid oid %q", sha)
	}
	return sha, nil
}

// UpdateRef updates git ref to newSHA, optionally requiring current ref value oldSHA for CAS safety.
func UpdateRef(ctx context.Context, dir, ref, newSHA, oldSHA string) error {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return fmt.Errorf("invalid git ref %q", ref)
	}
	if !isHexOID(newSHA) {
		return fmt.Errorf("invalid new ref oid %q", newSHA)
	}
	args := []string{"update-ref", ref, newSHA}
	if oldSHA != "" {
		args = append(args, oldSHA)
	}
	_, stderr, err := Run(ctx, dir, nil, args...)
	if err != nil {
		return fmt.Errorf("git update-ref %s: %s (%w)", ref, strings.TrimSpace(stderr), err)
	}
	return nil
}

// PlumbingCommit builds a tree, creates a commit, and optionally updates a ref without touching index, working tree, or HEAD.
func PlumbingCommit(ctx context.Context, dir string, changes []TreeChange, opts CommitOptions) (string, error) {
	baseTree := ""
	if opts.Parent != "" {
		stdout, stderr, err := Run(ctx, dir, nil, "rev-parse", "--verify", opts.Parent+"^{tree}")
		if err != nil {
			return "", fmt.Errorf("resolve parent tree %s: %s (%w)", opts.Parent, strings.TrimSpace(stderr), err)
		}
		baseTree = strings.TrimSpace(stdout)
		if !isHexOID(baseTree) {
			return "", fmt.Errorf("invalid parent tree oid %q", baseTree)
		}
	}
	treeSHA, err := BuildTree(ctx, dir, baseTree, changes)
	if err != nil {
		return "", err
	}
	commitSHA, err := CommitTree(ctx, dir, treeSHA, opts.Parent, opts.Message, opts.AuthorName, opts.AuthorEmail)
	if err != nil {
		return "", err
	}
	if opts.UpdateRef != "" {
		if err := UpdateRef(ctx, dir, opts.UpdateRef, commitSHA, opts.OldRefOID); err != nil {
			return "", err
		}
	}
	return commitSHA, nil
}
