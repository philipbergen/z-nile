package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type preflightedRoot struct {
	root        SkillRoot
	existing    *SkillManifest
	onDisk      map[string]map[string][]byte
	presentDirs map[string]bool
	staleTemps  []string
}

func readSkillManifest(path string) (*SkillManifest, error) {
	st, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%s is a symbolic link: refusing to read or overwrite", path)
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file: refusing to overwrite", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m SkillManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	if m.Version != ManifestVersion {
		return nil, fmt.Errorf("%s has unsupported version %d (expected %d): refusing to guess ownership", path, m.Version, ManifestVersion)
	}
	if m.Skills == nil {
		return nil, fmt.Errorf("%s is missing skills map: refusing to guess ownership", path)
	}
	for name := range m.Skills {
		if !validSkillFolderName(name) {
			return nil, fmt.Errorf("%s contains invalid skill folder name %q: refusing to manage skills", path, name)
		}
	}
	return &m, nil
}

func preflightRoot(r SkillRoot, want SkillSet, fenceAllow func(path string) bool) (preflightedRoot, error) {
	pref := preflightedRoot{
		root:        r,
		onDisk:      make(map[string]map[string][]byte),
		presentDirs: make(map[string]bool),
	}
	if fenceAllow != nil && !fenceAllow(r.Dir) {
		return pref, fmt.Errorf("%s is outside the allowed test fence: refusing to write", r.Dir)
	}
	parent := filepath.Dir(r.Dir)
	if pst, err := os.Lstat(parent); err == nil {
		if pst.Mode()&os.ModeSymlink != 0 {
			return pref, fmt.Errorf("%s is a symbolic link: refusing to write skills through a link", parent)
		}
		if !pst.IsDir() {
			return pref, fmt.Errorf("%s is not a directory: refusing to write skills", parent)
		}
	} else if !os.IsNotExist(err) {
		return pref, err
	}

	rst, err := os.Lstat(r.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return pref, nil
		}
		return pref, err
	}
	if rst.Mode()&os.ModeSymlink != 0 {
		return pref, fmt.Errorf("%s is a symbolic link: refusing to write skills through a link", r.Dir)
	}
	if !rst.IsDir() {
		return pref, fmt.Errorf("%s is not a directory: refusing to write skills", r.Dir)
	}

	m, err := readSkillManifest(filepath.Join(r.Dir, ManifestFileName))
	if err != nil {
		return pref, err
	}
	pref.existing = m

	entries, err := os.ReadDir(r.Dir)
	if err != nil {
		return pref, err
	}
	for _, ent := range entries {
		name := ent.Name()
		if name == ManifestFileName {
			continue
		}
		entryPath := filepath.Join(r.Dir, name)
		if isTempSwapName(name) {
			pref.staleTemps = append(pref.staleTemps, entryPath)
			continue
		}
		isOwned := false
		if pref.existing != nil {
			_, isOwned = pref.existing.Skills[name]
		}
		isWanted := want.BySkill[name] != nil
		if !isOwned && !isWanted {
			continue
		}
		st, err := os.Lstat(entryPath)
		if err != nil {
			return pref, err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return pref, fmt.Errorf("%s is a symbolic link: refusing to manage skills through a link", entryPath)
		}
		if !st.IsDir() {
			// Record non-dir collisions so we never overwrite a user's file sharing a skill name.
			pref.presentDirs[name] = true
			continue
		}
		pref.presentDirs[name] = true
		if !isOwned || !isWanted {
			continue
		}
		diskFiles := make(map[string][]byte)
		walkErr := filepath.WalkDir(entryPath, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("%s is a symbolic link: refusing to read skill through a link", p)
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			rel, rerr := filepath.Rel(entryPath, p)
			if rerr != nil {
				return rerr
			}
			b, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			diskFiles[filepath.ToSlash(rel)] = b
			return nil
		})
		if walkErr != nil {
			return pref, walkErr
		}
		pref.onDisk[name] = diskFiles
	}
	return pref, nil
}

// ApplyUserSkills preflights all six user-level skill roots before writing anything, then installs/refreshes
// embedded z-nile skills non-destructively and updates .zn-skills.json only when changed.
func ApplyUserSkills(home string, files map[string][]byte, znileCommit string, fenceAllow func(path string) bool) (steps []string, warnings []string, err error) {
	if home == "" || !filepath.IsAbs(home) {
		return nil, nil, errors.New("HOME is unset or not absolute; cannot install user-level skills")
	}
	want, err := BuildSkillSet(files)
	if err != nil {
		return nil, nil, err
	}
	roots := UserSkillRoots(home)
	prefs := make([]preflightedRoot, 0, len(roots))
	for _, r := range roots {
		pref, perr := preflightRoot(r, want, fenceAllow)
		if perr != nil {
			return nil, nil, perr
		}
		prefs = append(prefs, pref)
	}

	for _, pref := range prefs {
		plan := PlanSkillSync(pref.existing, pref.onDisk, pref.presentDirs, want, znileCommit)
		for _, name := range plan.WarnUnowned {
			warnings = append(warnings, fmt.Sprintf("%s already exists and is not owned by z-nile: leaving it untouched", filepath.Join(pref.root.Dir, name)))
		}
		if len(plan.Install) == 0 && len(plan.Remove) == 0 && !plan.WriteManifest && len(pref.staleTemps) == 0 {
			continue
		}
		if err := os.MkdirAll(pref.root.Dir, 0o755); err != nil {
			return steps, warnings, err
		}
		for _, tmpPath := range pref.staleTemps {
			_ = os.RemoveAll(tmpPath)
		}
		for _, name := range plan.Install {
			if !validSkillFolderName(name) {
				return steps, warnings, fmt.Errorf("invalid skill folder name %q: refusing to install", name)
			}
			if err := installSkillDirAtomic(pref.root.Dir, name, want.BySkill[name]); err != nil {
				return steps, warnings, err
			}
			steps = append(steps, "installed "+filepath.Join(pref.root.Dir, name))
		}
		for _, name := range plan.Remove {
			if !validSkillFolderName(name) {
				return steps, warnings, fmt.Errorf("invalid skill folder name %q: refusing to remove", name)
			}
			dest := filepath.Join(pref.root.Dir, name)
			if st, serr := os.Lstat(dest); serr == nil {
				if st.Mode()&os.ModeSymlink != 0 {
					return steps, warnings, fmt.Errorf("%s is a symbolic link: refusing to remove", dest)
				}
				if err := os.RemoveAll(dest); err != nil {
					return steps, warnings, err
				}
				steps = append(steps, "removed retired "+dest)
			}
		}
		if plan.WriteManifest {
			raw, merr := json.MarshalIndent(plan.Manifest, "", "  ")
			if merr != nil {
				return steps, warnings, merr
			}
			dest := filepath.Join(pref.root.Dir, ManifestFileName)
			if err := writeAtomic(dest, append(raw, '\n'), 0o644); err != nil {
				return steps, warnings, err
			}
			steps = append(steps, "updated "+dest)
		}
	}
	return steps, warnings, nil
}

func installSkillDirAtomic(rootDir, skillName string, files map[string][]byte) error {
	stage, err := os.MkdirTemp(rootDir, ".zn-tmp-"+skillName+"-*")
	if err != nil {
		return err
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stage)
		}
	}()
	for rel, data := range files {
		dst := filepath.Join(stage, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	dest := filepath.Join(rootDir, skillName)
	var oldDir string
	if st, err := os.Lstat(dest); err == nil {
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symbolic link: refusing to overwrite", dest)
		}
		oldParent, merr := os.MkdirTemp(rootDir, ".zn-old-"+skillName+"-*")
		if merr != nil {
			return merr
		}
		oldDir = filepath.Join(oldParent, skillName)
		if err := os.Rename(dest, oldDir); err != nil {
			_ = os.RemoveAll(oldParent)
			return err
		}
		if err := os.Rename(stage, dest); err != nil {
			_ = os.Rename(oldDir, dest)
			_ = os.RemoveAll(oldParent)
			return err
		}
		cleanupStage = false
		_ = os.RemoveAll(oldParent)
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(stage, dest); err != nil {
		return err
	}
	cleanupStage = false
	return nil
}

// UserSkillsCurrent performs a fast read-only check that all six user-level skill roots have a valid
// .zn-skills.json matching znileCommit and every listed skill directory still contains SKILL.md.
func UserSkillsCurrent(home, znileCommit string) bool {
	if home == "" || !filepath.IsAbs(home) || strings.TrimSpace(znileCommit) == "" {
		return false
	}
	for _, r := range UserSkillRoots(home) {
		parent := filepath.Dir(r.Dir)
		if pst, err := os.Lstat(parent); err != nil || pst.Mode()&os.ModeSymlink != 0 || !pst.IsDir() {
			return false
		}
		if rst, err := os.Lstat(r.Dir); err != nil || rst.Mode()&os.ModeSymlink != 0 || !rst.IsDir() {
			return false
		}
		m, err := readSkillManifest(filepath.Join(r.Dir, ManifestFileName))
		if err != nil || m == nil {
			return false
		}
		if m.Version != ManifestVersion || m.SkillsID == "" || !commitMatches(m.ZnileCommit, znileCommit) || len(m.Skills) == 0 {
			return false
		}
		for skillName := range m.Skills {
			skillDir := filepath.Join(r.Dir, skillName)
			if st, err := os.Lstat(skillDir); err != nil || st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
				return false
			}
			skillMD := filepath.Join(skillDir, "SKILL.md")
			if st, err := os.Lstat(skillMD); err != nil || st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
				return false
			}
		}
	}
	return true
}

func writeAtomic(dest string, content []byte, mode os.FileMode) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if st, err := os.Lstat(dest); err == nil {
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symbolic link: refusing to overwrite", dest)
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file: refusing to overwrite", dest)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".zn-harness-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	_, werr := tmp.Write(content)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmpPath, mode)); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
