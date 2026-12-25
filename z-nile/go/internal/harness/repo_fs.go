package harness

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/gitx"
	"znile/internal/projects"
)

// RepoWiringOptions configures PlanRepoWiringFromDisk and ApplyRepoWiring.
type RepoWiringOptions struct {
	Root         string
	TrackHarness bool
	Harnesses    ActiveHarnesses
	HasHarnesses bool
	IsVendored   bool
	LookPath     func(string) (string, error)
	GitTracked   func(rel string) bool
}

// RepoFileWrite describes one harness configuration file to write atomically.
type RepoFileWrite struct {
	RelPath string
	Content string
	Mode    os.FileMode
}

// RepoWiringPlan describes the minimal repo-local harness writes and .git/info/exclude additions.
type RepoWiringPlan struct {
	Writes       []RepoFileWrite
	ExcludeLines []string
	Warnings     []string
}

var hookScriptNames = []string{
	"scripts/hooks/pre-bash.sh",
	"scripts/hooks/pre-edit.sh",
	"scripts/hooks/post-edit.sh",
	"scripts/hooks/post-steps.sh",
	"scripts/hooks/session-end.sh",
}

func checkNoSymlinkFile(path string) (content string, exists bool, err error) {
	parent := filepath.Dir(path)
	if pst, perr := os.Lstat(parent); perr == nil {
		if pst.Mode()&os.ModeSymlink != 0 {
			return "", false, fmt.Errorf("%s is a symbolic link: refusing to write harness config through a link", parent)
		}
		if !pst.IsDir() {
			return "", false, fmt.Errorf("%s is not a directory: refusing to write harness config", parent)
		}
	} else if !os.IsNotExist(perr) {
		return "", false, perr
	}
	st, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return "", false, fmt.Errorf("%s is a symbolic link: refusing to overwrite", path)
	}
	if !st.Mode().IsRegular() {
		return "", false, fmt.Errorf("%s is not a regular file: refusing to overwrite", path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	return string(b), true, nil
}

// resolveExcludePath finds the real info/exclude path for root's git repository (supporting linked worktrees)
// and refuses symlinks on .git, the gitdir, info, and exclude. Returns ("", false, nil) when root is not a git repo.
func resolveExcludePath(root string) (path string, isGit bool, err error) {
	dotGit := filepath.Join(root, ".git")
	st, err := os.Lstat(dotGit)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return "", true, fmt.Errorf("%s is a symbolic link: refusing to update git exclude through a link", dotGit)
	}
	gitDir := dotGit
	if st.Mode().IsRegular() {
		raw, rerr := os.ReadFile(dotGit)
		if rerr != nil {
			return "", true, rerr
		}
		line := strings.TrimSpace(string(raw))
		rest, ok := strings.CutPrefix(line, "gitdir:")
		if !ok {
			return "", true, fmt.Errorf("%s is not a valid gitdir file", dotGit)
		}
		gd := strings.TrimSpace(rest)
		if !filepath.IsAbs(gd) {
			gd = filepath.Join(root, gd)
		}
		gd = filepath.Clean(gd)
		gst, gerr := os.Lstat(gd)
		if gerr != nil {
			return "", true, gerr
		}
		if gst.Mode()&os.ModeSymlink != 0 {
			return "", true, fmt.Errorf("%s is a symbolic link: refusing to update git exclude through a link", gd)
		}
		gitDir = gd
		if commonRaw, cerr := os.ReadFile(filepath.Join(gd, "commondir")); cerr == nil {
			cd := strings.TrimSpace(string(commonRaw))
			if cd != "" {
				if !filepath.IsAbs(cd) {
					cd = filepath.Join(gd, cd)
				}
				cd = filepath.Clean(cd)
				if cst, stErr := os.Lstat(cd); stErr == nil && cst.Mode()&os.ModeSymlink != 0 {
					return "", true, fmt.Errorf("%s is a symbolic link: refusing to update git exclude through a link", cd)
				}
				gitDir = cd
			}
		}
	} else if !st.IsDir() {
		return "", true, fmt.Errorf("%s is neither a directory nor a gitdir file", dotGit)
	}

	infoDir := filepath.Join(gitDir, "info")
	if ist, ierr := os.Lstat(infoDir); ierr == nil {
		if ist.Mode()&os.ModeSymlink != 0 {
			return "", true, fmt.Errorf("%s is a symbolic link: refusing to update git exclude through a link", infoDir)
		}
		if !ist.IsDir() {
			return "", true, fmt.Errorf("%s is not a directory", infoDir)
		}
	} else if !os.IsNotExist(ierr) {
		return "", true, ierr
	}

	excl := filepath.Join(infoDir, "exclude")
	if est, eerr := os.Lstat(excl); eerr == nil {
		if est.Mode()&os.ModeSymlink != 0 {
			return "", true, fmt.Errorf("%s is a symbolic link: refusing to update git exclude through a link", excl)
		}
		if !est.Mode().IsRegular() {
			return "", true, fmt.Errorf("%s is not a regular file", excl)
		}
	} else if !os.IsNotExist(eerr) {
		return "", true, eerr
	}
	return excl, true, nil
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// DiscoverLocalSkillDirs collects repo-local skill directories matching internal/cmd/skills when z-nile/projects.toml
// exists, or "skills" when <root>/skills/<name>/SKILL.md exists, or nil otherwise.
func DiscoverLocalSkillDirs(root string) []string {
	if _, err := os.Stat(filepath.Join(root, projects.File)); err == nil {
		if reg, lerr := projects.Load(root); lerr == nil {
			var dirs []string
			seen := map[string]bool{}
			add := func(rel string) {
				if rel == "" || seen[rel] {
					return
				}
				if isDir(filepath.Join(root, filepath.FromSlash(rel))) {
					seen[rel] = true
					dirs = append(dirs, rel)
				}
			}
			add("z-nile/skills")
			for _, p := range reg.Projects {
				if p.Name == "z-nile" {
					continue
				}
				if p.Home == "." {
					add("skills")
					continue
				}
				folder, ok := projects.FolderOf(p.Root)
				if !ok || folder == "" {
					folder = p.Name
				}
				add(folder + "/skills")
			}
			return dirs
		}
	}
	skillsDir := filepath.Join(root, "skills")
	ents, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil
	}
	for _, ent := range ents {
		if !ent.IsDir() {
			continue
		}
		if _, serr := os.Stat(filepath.Join(skillsDir, ent.Name(), "SKILL.md")); serr == nil {
			return []string{"skills"}
		}
	}
	return nil
}

func cleanGitEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, e := range env {
		k, _, _ := strings.Cut(e, "=")
		switch k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		out = append(out, e)
	}
	return out
}

func gitIsTracked(root, rel string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, err := gitx.RunEnv(ctx, root, cleanGitEnv(os.Environ()), nil, "ls-files", "--error-unmatch", "--", rel)
	return err == nil
}

// PlanRepoWiringFromDisk inspects root, checks symlinks, merges active harness configs, and computes
// minimal file writes and missing .git/info/exclude entries without modifying disk.
func PlanRepoWiringFromDisk(opts RepoWiringOptions) (RepoWiringPlan, error) {
	var plan RepoWiringPlan
	root := opts.Root
	if root == "" {
		return plan, nil
	}

	harnesses := opts.Harnesses
	if !opts.HasHarnesses {
		var modelsText string
		if b, err := os.ReadFile(filepath.Join(root, ".models.toml")); err == nil {
			modelsText = string(b)
		}
		harnesses = DetectHarnesses(root, opts.LookPath, modelsText)
	}

	scriptsPresent := make(map[string]bool, len(hookScriptNames))
	for _, rel := range hookScriptNames {
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil && !st.IsDir() {
			scriptsPresent[rel] = true
		}
	}
	vendored := opts.IsVendored || scriptsPresent["scripts/hooks/pre-bash.sh"]

	var exclPath string
	var isGit bool
	if !opts.TrackHarness {
		var err error
		exclPath, isGit, err = resolveExcludePath(root)
		if err != nil {
			return plan, err
		}
	}

	var managed []string

	if harnesses.Claude {
		rel := ".claude/settings.json"
		existing, _, err := checkNoSymlinkFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return plan, err
		}
		merged, changed, err := MergeClaudeSettingsWithScripts(existing, vendored, scriptsPresent)
		if err != nil {
			return plan, err
		}
		if changed {
			plan.Writes = append(plan.Writes, RepoFileWrite{RelPath: rel, Content: merged, Mode: 0o644})
		}
		managed = append(managed, rel)
	}

	if harnesses.Agy {
		rel := ".agents/hooks.json"
		existing, _, err := checkNoSymlinkFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return plan, err
		}
		merged, changed, err := MergeAgentsHooksWithScripts(existing, vendored, scriptsPresent)
		if err != nil {
			return plan, err
		}
		if changed {
			plan.Writes = append(plan.Writes, RepoFileWrite{RelPath: rel, Content: merged, Mode: 0o644})
		}
		managed = append(managed, rel)

		skillsRel := ".agents/skills.json"
		skillsExisting, skillsExists, err := checkNoSymlinkFile(filepath.Join(root, filepath.FromSlash(skillsRel)))
		if err != nil {
			return plan, err
		}
		localDirs := DiscoverLocalSkillDirs(root)
		if skillsExists || len(localDirs) > 0 {
			sMerged, sChanged, err := MergeAgentsSkills(skillsExisting, localDirs)
			if err != nil {
				return plan, err
			}
			if sChanged {
				plan.Writes = append(plan.Writes, RepoFileWrite{RelPath: skillsRel, Content: sMerged, Mode: 0o644})
			}
			managed = append(managed, skillsRel)
		}
	}

	if harnesses.Cursor {
		rel := ".cursor/hooks.json"
		existing, _, err := checkNoSymlinkFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return plan, err
		}
		merged, changed, err := MergeCursorHooks(existing)
		if err != nil {
			return plan, err
		}
		if changed {
			plan.Writes = append(plan.Writes, RepoFileWrite{RelPath: rel, Content: merged, Mode: 0o644})
		}
		managed = append(managed, rel)
	}

	if !opts.TrackHarness && isGit {
		tracked := opts.GitTracked
		if tracked == nil {
			tracked = func(rel string) bool { return gitIsTracked(root, rel) }
		}
		var wantExcl []string
		for _, rel := range managed {
			if !tracked(rel) {
				wantExcl = append(wantExcl, rel)
			}
		}
		if len(wantExcl) > 0 {
			var existingExcl string
			if b, err := os.ReadFile(exclPath); err == nil {
				existingExcl = string(b)
			}
			plan.ExcludeLines = MissingExcludeLines(existingExcl, wantExcl)
		}
	}
	return plan, nil
}

// AppendExcludeLines merges lines into root's resolved gitdir info/exclude atomically, refusing symlinks.
// Returns (false, nil) when root is not a git repo or no lines are missing.
func AppendExcludeLines(root string, lines []string) (bool, error) {
	if len(lines) == 0 {
		return false, nil
	}
	exclPath, isGit, err := resolveExcludePath(root)
	if err != nil {
		return false, err
	}
	if !isGit {
		return false, nil
	}
	var existing string
	if b, err := os.ReadFile(exclPath); err == nil {
		existing = string(b)
	} else if !os.IsNotExist(err) {
		return false, err
	}
	missing := MissingExcludeLines(existing, lines)
	if len(missing) == 0 {
		return false, nil
	}
	next := existing
	if next != "" && !strings.HasSuffix(next, "\n") {
		next += "\n"
	}
	next += strings.Join(missing, "\n") + "\n"
	if err := writeAtomic(exclPath, []byte(next), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// ApplyRepoWiring plans and applies repo-local harness configuration and default .git/info/exclude entries atomically.
func ApplyRepoWiring(opts RepoWiringOptions) (steps []string, warnings []string, err error) {
	plan, err := PlanRepoWiringFromDisk(opts)
	if err != nil {
		return nil, nil, err
	}
	for _, w := range plan.Writes {
		dest := filepath.Join(opts.Root, filepath.FromSlash(w.RelPath))
		if err := writeAtomic(dest, []byte(w.Content), w.Mode); err != nil {
			return steps, plan.Warnings, err
		}
		steps = append(steps, "wired "+w.RelPath)
	}
	if len(plan.ExcludeLines) > 0 {
		wrote, err := AppendExcludeLines(opts.Root, plan.ExcludeLines)
		if err != nil {
			return steps, plan.Warnings, err
		}
		if wrote {
			steps = append(steps, "updated .git/info/exclude")
		}
	}
	return steps, plan.Warnings, nil
}
