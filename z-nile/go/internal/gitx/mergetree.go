package gitx

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
)

// MergeTreeFloor is the refusal when git is too old for git merge-tree --write-tree (Git 2.38).
const MergeTreeFloor = "git >= 2.38 required for git merge-tree --write-tree; see SETUP.md"

// MergeTreeResult is what a three-way merge made in the object database alone: the merged tree, and whether it
// conflicted and on which paths.
type MergeTreeResult struct {
	TreeOID   string
	Conflict  bool
	Conflicts []string
	Messages  string
}

// ParseMergeTreeOutput is the one reader of `git merge-tree --write-tree --name-only -z` output: exit 0 with a
// leading tree id is a clean merge; exit 1 with a tree id is a conflict naming the NUL-separated paths up to the empty
// entry; a stderr naming an unknown write-tree or merge-base option is MergeTreeFloor; anything else is an error.
func ParseMergeTreeOutput(out []byte, exitCode int, stderr string) (MergeTreeResult, error) {
	if strings.Contains(stderr, "unknown option") && (strings.Contains(stderr, "write-tree") || strings.Contains(stderr, "merge-base")) {
		return MergeTreeResult{}, fmt.Errorf("%s", MergeTreeFloor)
	}
	if exitCode != 0 && exitCode != 1 {
		return MergeTreeResult{}, fmt.Errorf("git merge-tree exited %d: %s", exitCode, strings.TrimSpace(stderr))
	}
	parts := bytes.Split(out, []byte{0})
	if len(parts) == 0 || !isHexOID(string(parts[0])) {
		return MergeTreeResult{}, fmt.Errorf("git merge-tree wrote no tree id: %q", firstLine(out))
	}
	res := MergeTreeResult{TreeOID: strings.ToLower(string(parts[0]))}
	if exitCode == 0 {
		return res, nil
	}
	res.Conflict = true
	rest := parts[1:]
	i := 0
	for ; i < len(rest) && len(rest[i]) > 0; i++ {
		res.Conflicts = append(res.Conflicts, string(rest[i]))
	}
	if i < len(rest) {
		res.Messages = string(bytes.Join(rest[i+1:], []byte{0}))
	}
	if len(res.Conflicts) == 0 {
		res.Conflicts = []string{"(no path named)"}
	}
	return res, nil
}

func firstLine(b []byte) string {
	s := string(b)
	if i := strings.IndexAny(s, "\n\x00"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

func runMergeTree(ctx context.Context, dir string, env []string, args ...string) (MergeTreeResult, error) {
	for _, a := range args {
		if a == "" || strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") {
			return MergeTreeResult{}, fmt.Errorf("invalid merge-tree argument %q", a)
		}
	}
	full := append([]string{"merge-tree", "--write-tree", "--name-only", "-z"}, args...)
	stdout, stderr, err := RunEnv(ctx, dir, env, nil, full...)
	code := execErrorCode(err)
	if err != nil && code < 0 {
		return MergeTreeResult{}, fmt.Errorf("git merge-tree: %w", err)
	}
	return ParseMergeTreeOutput([]byte(stdout), code, stderr)
}

// MergeTreeEnv merges theirs into ours (two commits) in the object database alone, with no working tree, index or
// HEAD change: `git merge-tree --write-tree --name-only -z <ours> <theirs>`. A conflict is a result, not an error.
func MergeTreeEnv(ctx context.Context, dir string, env []string, ours, theirs string) (MergeTreeResult, error) {
	if strings.HasPrefix(ours, "-") || strings.HasPrefix(theirs, "-") || ours == "" || theirs == "" {
		return MergeTreeResult{}, fmt.Errorf("invalid merge-tree commits %q %q", ours, theirs)
	}
	return runMergeTree(ctx, dir, env, ours, theirs)
}

// MergeTreeWithBaseEnv merges theirs (a commit built on base) onto ours in the object database alone:
// `git merge-tree --write-tree --merge-base=<base> --name-only -z <ours> <theirs>`. A conflict is a result, not an
// error; a missing commit, an unexpected exit or an old git is an error.
func MergeTreeWithBaseEnv(ctx context.Context, dir string, env []string, base, ours, theirs string) (MergeTreeResult, error) {
	if base == "" || strings.HasPrefix(base, "-") || strings.HasPrefix(ours, "-") || strings.HasPrefix(theirs, "-") || ours == "" || theirs == "" {
		return MergeTreeResult{}, fmt.Errorf("invalid merge-tree commits %q %q %q", base, ours, theirs)
	}
	return runMergeTree(ctx, dir, env, "--merge-base="+base, ours, theirs)
}

// CommitTreeParentsEnv creates a commit object from treeSHA with zero or more parents, touching no index, working
// tree or HEAD.
func CommitTreeParentsEnv(ctx context.Context, dir string, env []string, treeSHA string, parents []string, message, authorName, authorEmail string) (string, error) {
	switch len(parents) {
	case 0:
		return CommitTreeEnv(ctx, dir, env, treeSHA, "", message, authorName, authorEmail)
	case 1:
		return CommitTreeEnv(ctx, dir, env, treeSHA, parents[0], message, authorName, authorEmail)
	}
	if !isHexOID(treeSHA) {
		return "", fmt.Errorf("invalid tree sha %q", treeSHA)
	}
	args := []string{}
	overrides := map[string]string{}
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
	for _, p := range parents {
		if p == "" || strings.HasPrefix(p, "-") {
			return "", fmt.Errorf("invalid parent %q", p)
		}
		args = append(args, "-p", p)
	}
	args = append(args, "-m", message)
	runEnv := env
	if len(overrides) > 0 {
		base := env
		if base == nil {
			base = os.Environ()
		}
		runEnv = setEnvVars(base, overrides)
	}
	stdout, stderr, err := RunEnv(ctx, dir, runEnv, nil, args...)
	if err != nil {
		return "", fmt.Errorf("git commit-tree: %s (%w)", strings.TrimSpace(stderr), err)
	}
	sha := strings.TrimSpace(stdout)
	if !isHexOID(sha) {
		return "", fmt.Errorf("git commit-tree returned invalid oid %q", sha)
	}
	return sha, nil
}
