package plumbing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"znile/internal/gitx"
	"znile/internal/projects"
)

// run is git in the main checkout, trimmed, with its error naming what failed.
func run(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	out, stderr, err := gitx.RunEnv(ctx, dir, env, nil, args...)
	if err != nil {
		return "", fmt.Errorf("git %s: %s (%w)", strings.Join(args, " "), strings.TrimSpace(stderr), err)
	}
	return strings.TrimSpace(out), nil
}

// FreshMain fetches origin's main into refs/remotes/origin/main (best effort: offline, the last fetched one stands)
// and returns the commit it names.
func FreshMain(ctx context.Context, mainRoot string, env []string) (string, error) {
	_, _ = run(ctx, mainRoot, env, "fetch", "-q", "origin", "+refs/heads/main:refs/remotes/origin/main")
	sha, err := run(ctx, mainRoot, env, "rev-parse", "--verify", "-q", "refs/remotes/origin/main^{commit}")
	if err != nil || sha == "" {
		return "", fmt.Errorf("origin/main cannot be read: fetch it first")
	}
	return sha, nil
}

// lsTree lists every file under the pathspecs at rev: path -> entry (mode and blob id).
func lsTree(ctx context.Context, dir string, env []string, rev string, specs ...string) (map[string]FileEntry, error) {
	args := append([]string{"ls-tree", "-r", "-z", "--full-tree", rev, "--"}, specs...)
	out, stderr, err := gitx.RunEnv(ctx, dir, env, nil, args...)
	if err != nil {
		return nil, fmt.Errorf("git ls-tree %s: %s (%w)", rev, strings.TrimSpace(stderr), err)
	}
	files := map[string]FileEntry{}
	for _, rec := range strings.Split(out, "\x00") {
		if rec == "" {
			continue
		}
		tab := strings.IndexByte(rec, '\t')
		if tab < 0 {
			return nil, fmt.Errorf("git ls-tree: malformed entry %q", rec)
		}
		f := strings.Fields(rec[:tab])
		if len(f) != 3 {
			return nil, fmt.Errorf("git ls-tree: malformed entry %q", rec)
		}
		if f[1] != "blob" {
			continue
		}
		files[rec[tab+1:]] = FileEntry{Mode: f[0], OID: f[2]}
	}
	return files, nil
}

// locate finds id's backlog folder at rev under the registry's roots.
func locate(ctx context.Context, mainRoot string, env []string, rev, id string) (root, itemDir string, err error) {
	reg, err := projects.AtEnv(ctx, mainRoot, env, rev)
	if err != nil {
		return "", "", err
	}
	roots := reg.Roots()
	specs := make([]string, 0, len(roots))
	for _, r := range roots {
		specs = append(specs, ItemDirOf(r, id))
	}
	out, err := run(ctx, mainRoot, env, append([]string{"ls-tree", "-d", "--name-only", "--full-tree", rev, "--"}, specs...)...)
	if err != nil {
		return "", "", err
	}
	for _, line := range strings.Split(out, "\n") {
		for _, r := range roots {
			if line == ItemDirOf(r, id) {
				return r, line, nil
			}
		}
	}
	return "", "", fmt.Errorf("%s is not in the backlog on origin/main", id)
}

// writeLuaurc writes the stage's generated <root>/.luaurc: origin's tracker-root alias file with every relative alias
// made absolute against <main>/<root>, so a staged spec of any project resolves its aliases. Nothing when origin has
// none.
func writeLuaurc(ctx context.Context, mainRoot string, env []string, rev, root, stageDir string) error {
	blobs, err := gitx.BatchReadEnv(ctx, mainRoot, env, rev, []string{root + "/.luaurc"})
	if err != nil {
		return err
	}
	raw, ok := blobs[root+"/.luaurc"]
	if !ok {
		return nil
	}
	text, err := GeneratedLuaurc(raw, filepath.Join(mainRoot, filepath.FromSlash(root)))
	if err != nil {
		return fmt.Errorf("%s/.luaurc: %w", root, err)
	}
	dst := filepath.Join(stageDir, filepath.FromSlash(root), ".luaurc")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, text, 0o644)
}

// GeneratedLuaurc is a tracker root's .luaurc with every relative alias resolved against rootDir (absolute); every
// other key is kept as it is.
func GeneratedLuaurc(raw []byte, rootDir string) ([]byte, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if a, ok := doc["aliases"]; ok {
		var aliases map[string]string
		if err := json.Unmarshal(a, &aliases); err != nil {
			return nil, fmt.Errorf("aliases: %w", err)
		}
		for k, v := range aliases {
			if !filepath.IsAbs(v) {
				aliases[k] = filepath.Clean(filepath.Join(rootDir, filepath.FromSlash(v)))
			}
		}
		b, err := json.Marshal(aliases)
		if err != nil {
			return nil, err
		}
		doc["aliases"] = b
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// extract writes every file of rev under itemDir into stageDir at its repository-relative path.
func extract(ctx context.Context, mainRoot string, env []string, rev, itemDir, stageDir string) error {
	files, err := lsTree(ctx, mainRoot, env, rev, itemDir)
	if err != nil {
		return err
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	blobs, err := gitx.BatchReadEnv(ctx, mainRoot, env, rev, paths)
	if err != nil {
		return err
	}
	for _, p := range paths {
		dst, err := ResolveStagePath(stageDir, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if files[p].Mode == "100755" {
			mode = 0o755
		}
		if err := os.WriteFile(dst, blobs[p], mode); err != nil {
			return err
		}
		if err := os.Chmod(dst, mode); err != nil {
			return err
		}
	}
	return nil
}

// OpenStage cuts id's stage from origin's main: it extracts ONLY id's backlog folder into
// <main>/.cache/plumbing/<id>/, writes the stage's record and generated .luaurc, and sets refs/zn/stage/<id> to the
// base. It creates no worktree and touches no tracked file. A stage already open is refused.
func OpenStage(ctx context.Context, mainRoot string, env []string, kind Kind, id string) (StageMeta, string, error) {
	if !ValidKind(kind) {
		return StageMeta{}, "", fmt.Errorf("stage kind %q is not capture, prep or raft", kind)
	}
	if !ValidID(id) {
		return StageMeta{}, "", fmt.Errorf("%q is not an issue or raft id", id)
	}
	if (kind == KindRaft) != strings.HasPrefix(id, "R") {
		return StageMeta{}, "", fmt.Errorf("a %s stage is not for %s", kind, id)
	}
	if m, dir, found, err := FindStage(mainRoot, id); err != nil {
		return StageMeta{}, "", err
	} else if found {
		return m, dir, fmt.Errorf("%s already has a %s stage at %s: reuse it, or zn stage drop %s", id, m.Kind, dir, id)
	}
	base, err := FreshMain(ctx, mainRoot, env)
	if err != nil {
		return StageMeta{}, "", err
	}
	root, itemDir, err := locate(ctx, mainRoot, env, base, id)
	if err != nil {
		return StageMeta{}, "", err
	}
	meta := StageMeta{Version: 1, Kind: kind, ID: id, BaseSHA: base, Root: root, ItemDir: itemDir, StageRef: StageRefPrefix + id,
		CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	raw, err := EncodeStageMeta(meta)
	if err != nil {
		return StageMeta{}, "", err
	}
	dir := StageDirOf(mainRoot, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return StageMeta{}, "", err
	}
	fail := func(err error) (StageMeta, string, error) {
		_ = os.RemoveAll(dir)
		return StageMeta{}, "", err
	}
	if err := extract(ctx, mainRoot, env, base, itemDir, dir); err != nil {
		return fail(err)
	}
	if err := writeLuaurc(ctx, mainRoot, env, base, root, dir); err != nil {
		return fail(err)
	}
	if err := gitx.UpdateRefEnv(ctx, mainRoot, env, meta.StageRef, base, ""); err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(dir, StageMetaFile), raw, 0o644); err != nil {
		return fail(err)
	}
	return meta, dir, nil
}

// EnsureStage reuses id's open stage without touching a file staged in it (drafts, reviews, guesses, rulings), and
// cuts one when there is none. When origin's main moved since the stage's base, it verifies the stage still merges
// onto it cleanly, and rewrites the generated .luaurc when origin's changed.
func EnsureStage(ctx context.Context, mainRoot string, env []string, kind Kind, id string) (StageMeta, string, error) {
	meta, dir, found, err := FindStage(mainRoot, id)
	if err != nil {
		return StageMeta{}, "", err
	}
	if !found {
		return OpenStage(ctx, mainRoot, env, kind, id)
	}
	if meta.Kind != kind && !(meta.Kind == KindCapture && kind == KindPrep) {
		return StageMeta{}, "", fmt.Errorf("%s has a %s stage open, not a %s one: publish it, or zn stage drop %s", id, meta.Kind, kind, id)
	}
	if meta.Kind != kind {
		// a capture's stage goes on as the design's: the same folder, now landed as a prep
		meta.Kind = kind
		raw, err := EncodeStageMeta(meta)
		if err != nil {
			return StageMeta{}, "", err
		}
		if err := os.WriteFile(filepath.Join(dir, StageMetaFile), raw, 0o644); err != nil {
			return StageMeta{}, "", err
		}
	}
	fresh, err := FreshMain(ctx, mainRoot, env)
	if err != nil {
		return meta, dir, nil // offline: the stage stands as it is
	}
	if fresh == meta.BaseSHA {
		return meta, dir, nil
	}
	if reconciled, did, rerr := reconcileEscalationStage(ctx, mainRoot, env, meta, dir, fresh); rerr != nil {
		return StageMeta{}, "", rerr
	} else if did {
		meta = reconciled
	}
	if err := writeLuaurc(ctx, mainRoot, env, fresh, meta.Root, dir); err != nil {
		return StageMeta{}, "", err
	}
	if fresh == meta.BaseSHA {
		return meta, dir, nil
	}
	stageSHA, err := packCommit(ctx, mainRoot, env, dir, meta, "zn: stage check", "", "", false)
	if err != nil {
		return StageMeta{}, "", err
	}
	res, err := gitx.MergeTreeWithBaseEnv(ctx, mainRoot, env, meta.BaseSHA, fresh, stageSHA.commit)
	if err != nil {
		return StageMeta{}, "", err
	}
	if res.Conflict {
		return StageMeta{}, "", fmt.Errorf("%s's stage no longer merges onto origin/main: merge-tree conflict on %s", id, strings.Join(res.Conflicts, ", "))
	}
	return meta, dir, nil
}

// DropStage removes id's stage folder and its ref.
func DropStage(ctx context.Context, mainRoot string, env []string, id string) error {
	if !ValidID(id) {
		return fmt.Errorf("%q is not an issue or raft id", id)
	}
	if err := os.RemoveAll(StageDirOf(mainRoot, id)); err != nil {
		return err
	}
	if sha, _ := run(ctx, mainRoot, env, "rev-parse", "-q", "--verify", StageRefPrefix+id); sha != "" {
		if _, err := run(ctx, mainRoot, env, "update-ref", "-d", StageRefPrefix+id); err != nil {
			return err
		}
	}
	return nil
}
