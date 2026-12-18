package stateutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/plumbing"
	"znile/internal/projects"
	"znile/internal/store"
)

// Staged is an item's open stage (f0618): its record, its folder and the main checkout it lies in.
type Staged struct {
	Meta plumbing.StageMeta
	Dir  string
	Main string
}

// StageMain is the main checkout the stages of dir's repository lie in.
func StageMain(ctx context.Context, e guardutil.Env) (string, error) {
	main, err := cli.MainRoot(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return "", EngineErr(err)
	}
	return main, nil
}

// FindStaged is id's open stage: the one ZN_STAGE_DIR names (refused, naming it, when it is another item's), else
// <main>/.cache/plumbing/<id>/ when it holds a record. found is false when id has none.
func FindStaged(ctx context.Context, e guardutil.Env, id string) (Staged, bool, error) {
	if dir := cli.EnvLookup(e.Environ, plumbing.StageDirEnv); dir != "" {
		meta, err := plumbing.StageOf(dir, id)
		if err != nil {
			return Staged{}, false, CLIFail(err.Error())
		}
		main := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Clean(dir))))
		return Staged{Meta: meta, Dir: filepath.Clean(dir), Main: main}, true, nil
	}
	main, err := StageMain(ctx, e)
	if err != nil {
		return Staged{}, false, err
	}
	meta, dir, found, err := plumbing.FindStage(main, id)
	if err != nil {
		return Staged{}, false, CLIFail(err.Error())
	}
	return Staged{Meta: meta, Dir: dir, Main: main}, found, nil
}

// StageView is a read-only tree in which a tracker sees a staged item as it stands: for a capture or a prep, the stage
// itself (it holds the item's own folder); for a raft, a throwaway folder holding the members' folders as
// refs/zn/stage/<R-id> has them and the raft's own folder from the stage's disk. Close removes a throwaway view.
type StageView struct {
	Dir     string
	Tracker *store.Tracker
	temp    bool
}

// Close removes the view when it is a throwaway one.
func (v *StageView) Close() {
	if v != nil && v.temp {
		_ = os.RemoveAll(v.Dir)
	}
}

// OpenStageView builds s's view, with the tracker registry of s's main checkout.
func OpenStageView(ctx context.Context, env []string, s Staged) (*StageView, error) {
	reg, err := projects.Load(s.Main)
	if err != nil {
		return nil, EngineErr(err)
	}
	if s.Meta.Kind != plumbing.KindRaft {
		return &StageView{Dir: s.Dir, Tracker: store.NewTracker(s.Dir, reg)}, nil
	}
	tmp, err := os.MkdirTemp("", "zn-stage-view-")
	if err != nil {
		return nil, EngineErr(err)
	}
	v := &StageView{Dir: tmp, Tracker: store.NewTracker(tmp, reg), temp: true}
	fail := func(err error) (*StageView, error) {
		v.Close()
		return nil, EngineErr(err)
	}
	disk, err := plumbing.ReadStageFiles(s.Dir, s.Meta)
	if err != nil {
		return fail(err)
	}
	docText := string(disk[s.Meta.ItemDir+"/"+s.Meta.ID+".md"].Content)
	members := map[string]bool{}
	for _, mid := range idListOf(cli.LenientFront(docText)["issues"]) {
		members[mid] = true
	}
	listed, _, code, gerr := cli.GitRun(ctx, s.Main, env, "ls-tree", "-r", "--name-only", "--full-tree", s.Meta.StageRef, "--", s.Meta.Root)
	if gerr != nil || code != 0 {
		return fail(fmt.Errorf("git ls-tree %s failed", s.Meta.StageRef))
	}
	var paths []string
	for _, p := range strings.Split(listed, "\n") {
		if p == "" {
			continue
		}
		parts := strings.Split(p, "/")
		for i := 0; i+1 < len(parts); i++ {
			if members[parts[i]] && (i > 0 && parts[i-1] == "issues") {
				paths = append(paths, p)
				break
			}
		}
	}
	blobs, err := gitx.BatchReadEnv(ctx, s.Main, env, s.Meta.StageRef, paths)
	if err != nil {
		return fail(err)
	}
	write := func(rel string, b []byte, mode os.FileMode) error {
		dst := filepath.Join(tmp, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, b, mode)
	}
	for p, b := range blobs {
		if err := write(p, b, 0o644); err != nil {
			return fail(err)
		}
	}
	for rel, fe := range disk {
		mode := os.FileMode(0o644)
		if fe.Mode == "100755" {
			mode = 0o755
		}
		if err := write(rel, fe.Content, mode); err != nil {
			return fail(err)
		}
	}
	return v, nil
}

// idListOf is a frontmatter id list's ids ("[a, b]" or "a, b").
func idListOf(v string) []string {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(v), "["), "]"))
	out := []string{}
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// FolderFilesOnDisk is every file under dir/itemDir, keyed by its path relative to itemDir, as GitFolderFiles keys
// them; a staged folder is ignored by git, so its files are read from disk.
func FolderFilesOnDisk(dir, itemDir string) (map[string]string, error) {
	out := map[string]string{}
	abs := filepath.Join(dir, filepath.FromSlash(itemDir))
	if !guardutil.IsDir(abs) {
		return out, nil
	}
	err := filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, rerr := filepath.Rel(abs, p)
		if rerr != nil {
			return rerr
		}
		if d.Name() == plumbing.CheckStagedFile {
			return nil
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	return out, err
}

// CommitToStage commits changes onto s's stage ref (the raft commands' members and retirements, which live there
// alone) without touching the stage's disk or any working tree.
func CommitToStage(ctx context.Context, env []string, s Staged, changes []gitx.TreeChange, message string) (string, error) {
	if len(changes) == 0 {
		return "", nil
	}
	parent, _, code, gerr := cli.GitRun(ctx, s.Main, env, "rev-parse", "--verify", "-q", s.Meta.StageRef)
	if gerr != nil || code != 0 {
		return "", EngineErr(fmt.Errorf("%s is missing", s.Meta.StageRef))
	}
	sha, err := gitx.PlumbingCommit(ctx, s.Main, changes, gitx.CommitOptions{
		Env:       env,
		Parent:    strings.TrimSpace(parent),
		Message:   message,
		UpdateRef: s.Meta.StageRef,
	})
	if err != nil {
		return "", EngineErr(err)
	}
	return sha, nil
}
