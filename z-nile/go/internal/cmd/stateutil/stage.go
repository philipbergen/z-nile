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

// InMain says whether e's checkout is the main checkout of a repository with an origin.
func InMain(ctx context.Context, e guardutil.Env) bool {
	if !cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		return false
	}
	in, err := cli.InMainCheckout(ctx, e.RepoRoot, e.Environ)
	return err == nil && in
}

// FindStaged is id's open stage: the one ZN_STAGE_DIR names (refused, naming it, when it is another item's), else,
// for a command run in the main checkout, <main>/.cache/plumbing/<id>/ when it holds a record. found is false when id
// has none. A worktree's command reads its own checkout, whatever stage the main checkout holds.
func FindStaged(ctx context.Context, e guardutil.Env, id string) (Staged, bool, error) {
	if cli.EnvLookup(e.Environ, plumbing.StageDirEnv) == "" {
		if in, err := cli.InMainCheckout(ctx, e.RepoRoot, e.Environ); err != nil || !in {
			return Staged{}, false, nil
		}
	}
	return FindStagedAnywhere(ctx, e, id)
}

// FindStagedAnywhere is FindStaged from any checkout of the repository: `zn land --capture|--prep|--raft` names the
// stage it lands, so it finds it wherever it runs.
func FindStagedAnywhere(ctx context.Context, e guardutil.Env, id string) (Staged, bool, error) {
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

// OpenStageView builds s's view, with the tracker registry of s's main checkout; a raft's view also holds the
// folders of the items extra names (issues a command is about to fold, a raft it retires) as the stage ref has them.
func OpenStageView(ctx context.Context, env []string, s Staged, extra ...string) (*StageView, error) {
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
	for _, mid := range append(idListOf(cli.LenientFront(docText)["issues"]), extra...) {
		members[mid] = true
	}
	listed, _, code, gerr := cli.GitRun(ctx, s.Main, env, "ls-tree", "-r", "--name-only", "--full-tree", s.Meta.StageRef, "--", s.Meta.Root)
	if gerr != nil || code != 0 {
		return fail(fmt.Errorf("git ls-tree %s failed", s.Meta.StageRef))
	}
	all := strings.Split(listed, "\n")
	for _, x := range extra {
		if !store.IsRaftID(x) {
			continue
		}
		// a raft named beside (recombine's other) brings its members
		for _, p := range all {
			if strings.HasSuffix(p, "/rafts/"+x+"/"+x+".md") {
				if text, _, code, gerr := cli.GitRun(ctx, s.Main, env, "show", s.Meta.StageRef+":"+p); gerr == nil && code == 0 {
					for _, mid := range idListOf(cli.LenientFront(text)["issues"]) {
						members[mid] = true
					}
				}
			}
		}
	}
	var paths []string
	for _, p := range all {
		if p == "" {
			continue
		}
		parts := strings.Split(p, "/")
		for i := 0; i+1 < len(parts); i++ {
			if members[parts[i]] && i > 0 && (parts[i-1] == "issues" || parts[i-1] == "rafts") {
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

// RaftSpace is where a raft command (new raft, fold, unfold, recombine) reads and writes: the raft's worktree, or,
// from the main checkout (f0618), a throwaway view of the raft's stage. Commit ends the command: a git commit in a
// worktree; from a view, the raft's own folder back to the stage's disk and every other change (members' raft: lines
// and records, a retired raft) onto refs/zn/stage/<R-id> alone.
type RaftSpace struct {
	Dir     string
	Tracker *store.Tracker
	Stage   *Staged
	view    *StageView
	before  map[string]string
}

// OpenRaftSpace opens raft's space for what: from the main checkout, its stage (opened when it has none) with the
// items extra names in its view; elsewhere the worktree, under RaftingStart's preconditions.
func OpenRaftSpace(ctx context.Context, e guardutil.Env, what, raft string, extra ...string) (*RaftSpace, error) {
	if !InMain(ctx, e) {
		if err := RaftingStart(ctx, e, what); err != nil {
			return nil, err
		}
		tracker, err := store.OpenTracker(e.RepoRoot)
		if err != nil {
			return nil, EngineErr(err)
		}
		return &RaftSpace{Dir: e.RepoRoot, Tracker: tracker}, nil
	}
	if !Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return nil, CLIFailf("%s needs an origin remote (PICKMAN_PUBLISH=0 disables it)", what)
	}
	if err := RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return nil, err
	}
	main, err := StageMain(ctx, e)
	if err != nil {
		return nil, err
	}
	meta, dir, err := plumbing.EnsureStage(ctx, main, e.Environ, plumbing.KindRaft, raft)
	if err != nil {
		return nil, CLIFail(err.Error())
	}
	st := Staged{Meta: meta, Dir: dir, Main: main}
	view, err := OpenStageView(ctx, e.Environ, st, extra...)
	if err != nil {
		return nil, err
	}
	before, err := snapshot(view.Dir)
	if err != nil {
		view.Close()
		return nil, EngineErr(err)
	}
	return &RaftSpace{Dir: view.Dir, Tracker: view.Tracker, Stage: &st, view: view, before: before}, nil
}

// Close removes a view.
func (r *RaftSpace) Close() { r.view.Close() }

// Add stages rel for the command's commit: git add in a worktree; a view's changes are found at Commit.
func (r *RaftSpace) Add(ctx context.Context, e guardutil.Env, rel string) error {
	if r.Stage != nil {
		return nil
	}
	if _, stderr, code, err := cli.GitRun(ctx, r.Dir, e.Environ, "add", rel); err != nil || code != 0 {
		return EngineErr(fmt.Errorf("git add %s: %s", rel, strings.TrimSpace(stderr)))
	}
	return nil
}

// Record appends an event row to the item's provenance.md, staged as Add stages a file.
func (r *RaftSpace) Record(ctx context.Context, e guardutil.Env, itemDir, id, event, actor, detail string) error {
	if r.Stage == nil {
		return AppendAndStage(ctx, r.Dir, e.Environ, itemDir, id, event, actor, detail)
	}
	return AppendProvenanceEnv(e.Environ, r.Dir, itemDir, id, event, actor, detail)
}

// Move moves a folder (a retired raft): git mv in a worktree, a rename in a view.
func (r *RaftSpace) Move(ctx context.Context, e guardutil.Env, from, to string) error {
	if err := os.MkdirAll(filepath.Dir(filepath.Join(r.Dir, filepath.FromSlash(to))), 0o755); err != nil {
		return EngineErr(err)
	}
	if r.Stage != nil {
		return os.Rename(filepath.Join(r.Dir, filepath.FromSlash(from)), filepath.Join(r.Dir, filepath.FromSlash(to)))
	}
	if _, stderr, code, err := cli.GitRun(ctx, r.Dir, e.Environ, "mv", from, to); err != nil || code != 0 {
		return EngineErr(fmt.Errorf("git mv %s %s: %s", from, to, strings.TrimSpace(stderr)))
	}
	return nil
}

// Commit ends the command with message.
func (r *RaftSpace) Commit(ctx context.Context, e guardutil.Env, message string) error {
	if r.Stage == nil {
		if _, stderr, code, err := cli.GitRun(ctx, r.Dir, e.Environ, "commit", "--quiet", "-m", message); err != nil || code != 0 {
			return EngineErr(fmt.Errorf("git commit: %s", strings.TrimSpace(stderr)))
		}
		return nil
	}
	after, err := snapshot(r.Dir)
	if err != nil {
		return EngineErr(err)
	}
	own := r.Stage.Meta.ItemDir + "/"
	var changes []gitx.TreeChange
	for rel, text := range after {
		if was, had := r.before[rel]; had && was == text {
			continue
		}
		if strings.HasPrefix(rel, own) {
			dst := filepath.Join(r.Stage.Dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return EngineErr(err)
			}
			if err := os.WriteFile(dst, []byte(text), 0o644); err != nil {
				return EngineErr(err)
			}
			continue
		}
		changes = append(changes, gitx.TreeChange{Path: rel, Content: []byte(text), Mode: "100644"})
	}
	for rel := range r.before {
		if _, kept := after[rel]; kept {
			continue
		}
		if strings.HasPrefix(rel, own) {
			if err := os.Remove(filepath.Join(r.Stage.Dir, filepath.FromSlash(rel))); err != nil && !os.IsNotExist(err) {
				return EngineErr(err)
			}
			continue
		}
		changes = append(changes, gitx.TreeChange{Path: rel, Delete: true})
	}
	_, err = CommitToStage(ctx, e.Environ, *r.Stage, changes, message)
	return err
}

// snapshot is every file under dir, by its slash path relative to dir.
func snapshot(dir string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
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
