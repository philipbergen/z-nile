package deliveryutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/dispatch"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

var fullSHARe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// CommitRef pairs a resolved commit SHA with its subject line.
type CommitRef struct {
	SHA     string
	Subject string
}

// ResolveCommit resolves rev to a full 40-hex lowercase commit SHA, returning an error if unknown or ambiguous.
func ResolveCommit(ctx context.Context, repoRoot string, env []string, rev string) (string, error) {
	rev = strings.TrimSpace(rev)
	if rev == "" {
		return "", fmt.Errorf("empty commit revision")
	}
	out, stderr, code, err := cli.GitRun(ctx, repoRoot, env, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil || code != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = "commit not found or ambiguous"
		}
		return "", fmt.Errorf("cannot resolve commit %q: %s", rev, msg)
	}
	sha := strings.ToLower(strings.TrimSpace(out))
	if !fullSHARe.MatchString(sha) {
		return "", fmt.Errorf("resolved commit %q is not a 40-hex SHA: %q", rev, sha)
	}
	return sha, nil
}

// IsAncestorOf reports whether commitSHA is reachable from ref (e.g. "origin/main").
func IsAncestorOf(ctx context.Context, repoRoot string, env []string, commitSHA, ref string) (bool, error) {
	_, stderr, code, err := cli.GitRun(ctx, repoRoot, env, "merge-base", "--is-ancestor", commitSHA, ref)
	if err != nil {
		if code == 1 {
			return false, nil
		}
		return false, fmt.Errorf("merge-base --is-ancestor %s %s: %s (%w)", commitSHA, ref, strings.TrimSpace(stderr), err)
	}
	if code == 0 {
		return true, nil
	}
	if code == 1 {
		return false, nil
	}
	return false, fmt.Errorf("merge-base --is-ancestor %s %s exited %d: %s", commitSHA, ref, code, strings.TrimSpace(stderr))
}

// CommitChangedPaths returns sorted unique file paths changed by commitSHA relative to its first parent.
func CommitChangedPaths(ctx context.Context, repoRoot string, env []string, commitSHA string) ([]string, error) {
	out, stderr, code, err := cli.GitRun(ctx, repoRoot, env, "diff-tree", "--no-commit-id", "--name-only", "-r", "-m", "--first-parent", "--root", commitSHA)
	if err != nil || code != 0 {
		return nil, fmt.Errorf("diff-tree %s exited %d: %s", commitSHA, code, strings.TrimSpace(stderr))
	}
	seen := make(map[string]bool)
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		p := strings.TrimSpace(line)
		if p != "" && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// CommitPatch returns the patch text of commitSHA relative to its first parent (including merge and root commits).
func CommitPatch(ctx context.Context, repoRoot string, env []string, commitSHA string) (string, error) {
	out, stderr, code, err := cli.GitRun(ctx, repoRoot, env, "show", "--patch", "--no-color", "-m", "--first-parent", "--root", commitSHA)
	if err != nil || code != 0 {
		return "", fmt.Errorf("git show %s exited %d: %s", commitSHA, code, strings.TrimSpace(stderr))
	}
	return out, nil
}

// MemberCommitsOnRef finds all commits on ref whose subject begins with any memberID followed by ':' or ' '.
func MemberCommitsOnRef(ctx context.Context, repoRoot string, env []string, ref string, memberIDs []string) ([]CommitRef, error) {
	if len(memberIDs) == 0 {
		return nil, nil
	}
	args := []string{"log", "--format=%H%x09%s"}
	for _, id := range memberIDs {
		if id != "" {
			args = append(args, "--grep="+id)
		}
	}
	args = append(args, ref)
	out, stderr, code, err := cli.GitRun(ctx, repoRoot, env, args...)
	if err != nil || code != 0 {
		return nil, fmt.Errorf("git log %s exited %d: %s", ref, code, strings.TrimSpace(stderr))
	}
	var refs []CommitRef
	seen := make(map[string]bool)
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		sha, subj, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		sha = strings.ToLower(strings.TrimSpace(sha))
		if seen[sha] {
			continue
		}
		if _, matched := trackerfmt.SubjectMatchesMember(subj, memberIDs); matched {
			seen[sha] = true
			refs = append(refs, CommitRef{SHA: sha, Subject: subj})
		}
	}
	return refs, nil
}

// ReadRaftDocForClosing reads a raft's document from origin/main (or main) if present, else from the worktree.
func ReadRaftDocForClosing(ctx context.Context, repoRoot string, env []string, raft store.Item) (string, bool) {
	candidates := []string{raft.Doc}
	for _, st := range []store.State{store.StateActive, store.StateBacklog, store.StateDone} {
		p := store.DirFor(store.KindRaft, st, raft.ID, raft.Root) + "/" + raft.ID + ".md"
		if p != raft.Doc {
			candidates = append(candidates, p)
		}
	}
	for _, ref := range []string{"origin/main", "main"} {
		for _, p := range candidates {
			out, _, code, err := cli.GitRun(ctx, repoRoot, env, "show", ref+":"+p)
			if err == nil && code == 0 {
				return out, true
			}
		}
	}
	if raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(raft.Doc))); err == nil {
		return string(raw), true
	}
	return "", false
}

// ValidateClosingRaft checks that every Closes: commit is on ref and no source-changing member commit on ref is omitted.
func ValidateClosingRaft(ctx context.Context, repoRoot string, env []string, raftID, raftDoc string, memberIDs []string, ref string, isSource func(string) bool) error {
	commits, isClosing, err := trackerfmt.ParseCloses(raftDoc)
	if err != nil {
		return fmt.Errorf("%s: invalid Closes: line: %w", raftID, err)
	}
	if !isClosing {
		return nil
	}
	covered := make(map[string]bool, len(commits))
	for _, c := range commits {
		full, rerr := ResolveCommit(ctx, repoRoot, env, c)
		if rerr != nil {
			return fmt.Errorf("%s: Closes: commit %s could not be resolved: %w", raftID, c, rerr)
		}
		ok, aerr := IsAncestorOf(ctx, repoRoot, env, full, ref)
		if aerr != nil {
			return fmt.Errorf("%s: Closes: commit %s reachability check failed: %w", raftID, c, aerr)
		}
		if !ok {
			return fmt.Errorf("%s: Closes: commit %s is not on %s", raftID, c, ref)
		}
		covered[full] = true
	}
	memberCommits, merr := MemberCommitsOnRef(ctx, repoRoot, env, ref, memberIDs)
	if merr != nil {
		return fmt.Errorf("%s: failed to scan %s for member commits: %w", raftID, ref, merr)
	}
	var missing []string
	for _, cr := range memberCommits {
		if covered[cr.SHA] {
			continue
		}
		paths, perr := CommitChangedPaths(ctx, repoRoot, env, cr.SHA)
		if perr != nil {
			return fmt.Errorf("%s: failed to inspect commit %s: %w", raftID, cr.SHA, perr)
		}
		hasSrc := false
		for _, p := range paths {
			if isSource(p) {
				hasSrc = true
				break
			}
		}
		if !hasSrc {
			continue
		}
		mid, _ := trackerfmt.SubjectMatchesMember(cr.Subject, memberIDs)
		short := cr.SHA
		if len(short) > 12 {
			short = short[:12]
		}
		missing = append(missing, fmt.Sprintf("%s %s (%s)", mid, short, cr.Subject))
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s: Closes: omits source-changing member commit(s) on %s: %s", raftID, ref, strings.Join(missing, "; "))
	}
	return nil
}

// LoadClosesDiffs parses Closes: from raftDocText, resolves each SHA, and loads its patch text.
func LoadClosesDiffs(ctx context.Context, repoRoot string, env []string, raftDocText string) ([]dispatch.ClosesDiff, bool, error) {
	commits, isClosing, err := trackerfmt.ParseCloses(raftDocText)
	if err != nil {
		return nil, true, err
	}
	if !isClosing {
		return nil, false, nil
	}
	diffs := make([]dispatch.ClosesDiff, 0, len(commits))
	for _, c := range commits {
		sha, rerr := ResolveCommit(ctx, repoRoot, env, c)
		if rerr != nil {
			return nil, true, rerr
		}
		patch, perr := CommitPatch(ctx, repoRoot, env, sha)
		if perr != nil {
			return nil, true, perr
		}
		diffs = append(diffs, dispatch.ClosesDiff{SHA: sha, Diff: patch})
	}
	return diffs, true, nil
}
