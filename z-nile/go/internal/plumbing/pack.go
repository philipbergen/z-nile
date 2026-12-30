package plumbing

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"znile/internal/dispatch"
	"znile/internal/gitx"
)

// stageOwned says whether rel (repository-relative) is one of the stage's own files, which are never packed: its
// record, the transient staged check and the generated tracker-root .luaurc.
func stageOwned(meta StageMeta, rel string) bool {
	return rel == StageMetaFile || rel == meta.ItemDir+"/"+CheckStagedFile || rel == meta.Root+"/.luaurc"
}

// ReadStageFiles walks the stage and returns every file on its disk (but the stage's own), refusing a link or any
// other file that is not a plain one, naming it.
func ReadStageFiles(stageDir string, meta StageMeta) (map[string]FileEntry, error) {
	files := map[string]FileEntry{}
	err := filepath.WalkDir(stageDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == stageDir {
			return nil
		}
		rel, err := filepath.Rel(stageDir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: a link is never a stage's to publish", rel)
		}
		if d.IsDir() {
			if strings.EqualFold(d.Name(), ".git") {
				return fmt.Errorf("%s: a stage never holds a .git", rel)
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s: not a plain file", rel)
		}
		if stageOwned(meta, rel) {
			return nil
		}
		content, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		mode := "100644"
		if info.Mode().Perm()&0o111 != 0 {
			mode = "100755"
		}
		files[rel] = FileEntry{Mode: mode, Content: content}
		return nil
	})
	return files, err
}

type packed struct {
	commit  string
	changed []string
}

// packCommit builds the stage's commit: for a capture or a prep, its files on disk over the base's tree; for a raft,
// the raft's own folder (and lessons) from disk over refs/zn/stage/<R-id>'s tree, where the members' updates live.
func packCommit(ctx context.Context, mainRoot string, env []string, stageDir string, meta StageMeta, message, authorName, authorEmail string, updateRef bool) (packed, error) {
	disk, err := ReadStageFiles(stageDir, meta)
	if err != nil {
		return packed{}, err
	}
	parent := meta.BaseSHA
	if meta.Kind == KindRaft {
		for p := range disk {
			if !strings.HasPrefix(p, meta.ItemDir+"/") && !dispatch.IsLesson(p) {
				return packed{}, fmt.Errorf("%s: a raft's stage holds only %s's own folder and skill lessons; a member changes through the raft commands", p, meta.ID)
			}
		}
		if sha, _ := run(ctx, mainRoot, env, "rev-parse", "-q", "--verify", meta.StageRef+"^{commit}"); sha != "" {
			parent = sha
		}
	}
	hexLen := len(meta.BaseSHA)
	specs := []string{meta.ItemDir}
	outside := make([]string, 0)
	for p, e := range disk {
		e.OID = gitx.BlobID(e.Content, hexLen)
		disk[p] = e
		if !strings.HasPrefix(p, meta.ItemDir+"/") {
			outside = append(outside, p)
		}
	}
	sort.Strings(outside)
	base, err := lsTree(ctx, mainRoot, env, parent, append(specs, outside...)...)
	if err != nil {
		return packed{}, err
	}
	// a base file outside the item's folder that is not on disk is not the stage's: only the folder's absences delete
	for p := range base {
		if !strings.HasPrefix(p, meta.ItemDir+"/") {
			if _, ok := disk[p]; !ok {
				delete(base, p)
			}
		}
	}
	changes, err := CollectDelta(base, disk)
	if err != nil {
		return packed{}, err
	}
	tree, err := gitx.BuildTreeEnv(ctx, mainRoot, env, parent, changes)
	if err != nil {
		return packed{}, err
	}
	commit, err := gitx.CommitTreeEnv(ctx, mainRoot, env, tree, parent, message, authorName, authorEmail)
	if err != nil {
		return packed{}, err
	}
	if updateRef {
		if err := gitx.UpdateRefEnv(ctx, mainRoot, env, meta.StageRef, commit, ""); err != nil {
			return packed{}, err
		}
	}
	changed := make([]string, 0, len(changes))
	for _, c := range changes {
		changed = append(changed, c.Path)
	}
	return packed{commit: commit, changed: changed}, nil
}

// PackStageCommit commits what the stage in stageDir holds onto its ref, refs/zn/stage/<id>, with no worktree and no
// change to the main checkout, and returns the commit, the base it was cut from and the paths it changed. A capture
// or prep builds on the base's tree; a raft on its stage ref's (section 2 of f0618), and a raft stage holding any
// file outside the raft's folder and lessons is refused, naming it.
func PackStageCommit(ctx context.Context, mainRoot string, env []string, stageDir string, message, authorName, authorEmail string) (commitSHA, baseSHA string, changed []string, err error) {
	meta, err := LoadStage(stageDir)
	if err != nil {
		return "", "", nil, err
	}
	p, err := packCommit(ctx, mainRoot, env, stageDir, meta, message, authorName, authorEmail, true)
	if err != nil {
		return "", "", nil, err
	}
	return p.commit, meta.BaseSHA, p.changed, nil
}

// MergeOntoMain lands stageSHA (built on baseSHA) onto mainSHA as ONE commit whose only parent is mainSHA: its tree
// is the stage's when main has not moved, and otherwise the three-way merge git merge-tree --write-tree
// --merge-base=<base> makes with no working tree. A conflict returns its paths and commits nothing.
func MergeOntoMain(ctx context.Context, mainRoot string, env []string, baseSHA, mainSHA, stageSHA, message, authorName, authorEmail string) (mergedCommitSHA, mergedTreeSHA string, conflicts []string, err error) {
	var tree string
	if baseSHA == mainSHA {
		tree, err = run(ctx, mainRoot, env, "rev-parse", "--verify", stageSHA+"^{tree}")
		if err != nil {
			return "", "", nil, err
		}
	} else {
		res, err := gitx.MergeTreeWithBaseEnv(ctx, mainRoot, env, baseSHA, mainSHA, stageSHA)
		if err != nil {
			return "", "", nil, err
		}
		if res.Conflict {
			return "", "", res.Conflicts, nil
		}
		tree = res.TreeOID
	}
	commit, err := gitx.CommitTreeEnv(ctx, mainRoot, env, tree, mainSHA, message, authorName, authorEmail)
	if err != nil {
		return "", "", nil, err
	}
	return commit, tree, nil, nil
}
