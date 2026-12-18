package plumbing

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"znile/internal/dispatch"
	"znile/internal/gitx"
	"znile/internal/trackerstate"
)

// configNames are git's settings and the files that grant authority: never a stage's to carry (the same list
// trackerstate refuses).
var configNames = map[string]bool{".gitattributes": true, ".gitmodules": true, ".models.toml": true, ".luaurc": true, ".config.luau": true}

// IsConfig says whether path names git's configuration or a file that grants authority.
func IsConfig(p string) bool { return configNames[strings.ToLower(path.Base(p))] }

// FileEntry is one file of a snapshot: its mode and blob id, and its content when it was read from the stage's disk.
type FileEntry struct {
	Mode    string
	OID     string
	Content []byte
}

// CollectDelta is the change from baseFiles to stageFiles: every added, modified or mode-changed file, and every base
// file the stage no longer holds, deleted. It refuses a link, a mode git does not take for a plain file, a path with a
// .git, "..", or a character outside plain ASCII, and git's configuration or a file that grants authority.
func CollectDelta(baseFiles, stageFiles map[string]FileEntry) ([]gitx.TreeChange, error) {
	paths := make([]string, 0, len(stageFiles))
	for p := range stageFiles {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var out []gitx.TreeChange
	for _, p := range paths {
		e := stageFiles[p]
		if why := trackerstate.NotPlain(p); why != "" {
			return nil, fmt.Errorf("%s: a stage holds plain paths only (%s)", p, why)
		}
		if IsConfig(p) {
			return nil, fmt.Errorf("%s: git's configuration or a setting that grants authority is never a stage's to land", p)
		}
		if e.Mode == "120000" {
			return nil, fmt.Errorf("%s: a link is never a stage's to land", p)
		}
		if e.Mode != "100644" && e.Mode != "100755" {
			return nil, fmt.Errorf("%s: mode %s is not a plain file", p, e.Mode)
		}
		if b, ok := baseFiles[p]; ok && b.Mode == e.Mode && e.OID != "" && strings.EqualFold(b.OID, e.OID) {
			continue
		}
		out = append(out, gitx.TreeChange{Path: p, Content: e.Content, Mode: e.Mode})
	}
	gone := make([]string, 0)
	for p := range baseFiles {
		if _, ok := stageFiles[p]; !ok {
			gone = append(gone, p)
		}
	}
	sort.Strings(gone)
	for _, p := range gone {
		out = append(out, gitx.TreeChange{Path: p, Delete: true})
	}
	return out, nil
}

// worktreeAdvice is the refusal's way out for anything a stage may not land.
const worktreeAdvice = "land via worktree and pull request (./zn worktree prep-<slug>), so the doc-pin gates run"

// otherItem finds the item a path lies in: .../issues/<id>/... or .../rafts/<R-id>/...
func otherItem(p string) (string, bool) {
	parts := strings.Split(p, "/")
	for i := 0; i+1 < len(parts); i++ {
		if (parts[i] == "issues" || parts[i] == "rafts") && ValidID(parts[i+1]) {
			return parts[i+1], true
		}
		if (parts[i] == "issues" || parts[i] == "rafts") && i+2 < len(parts) && (parts[i+1] == "active" || parts[i+1] == "done" || parts[i+1] == "retired") && ValidID(parts[i+2]) {
			return parts[i+2], true
		}
	}
	return "", false
}

// ValidatePrepPaths is the path-scope gate of a staged prep: every changed path lies under folder or is a skill
// lesson; config and authority files, another item's files, a skill's SKILL.md or graduated.tsv and any other path
// outside the tracker are refused, naming the path.
func ValidatePrepPaths(id, folder string, paths []string) error {
	for _, p := range paths {
		if why := trackerstate.NotPlain(p); why != "" {
			return fmt.Errorf("%s: not a plain path (%s)", p, why)
		}
		if IsConfig(p) {
			return fmt.Errorf("%s: git's configuration or a setting that grants authority is never a prep's: %s", p, worktreeAdvice)
		}
		if strings.HasPrefix(p, folder+"/") {
			continue
		}
		if dispatch.IsLesson(p) {
			continue
		}
		base := path.Base(p)
		if base == "SKILL.md" || base == "graduated.tsv" {
			return fmt.Errorf("%s: a skill's own text changes only by pull request: %s", p, worktreeAdvice)
		}
		if other, ok := otherItem(p); ok && other != id {
			return fmt.Errorf("%s: another item's file (%s) is never %s's prep's to land: %s", p, other, id, worktreeAdvice)
		}
		return fmt.Errorf("%s is outside the issue's own folder and skill lessons: %s", p, worktreeAdvice)
	}
	return nil
}

// ValidatePrepEntries is the raw-diff entry gate of a staged prep: ValidatePrepPaths over every path, plain modes
// only (100755 only on a .sh), no link, and neither <id>.md nor check.sh deleted.
func ValidatePrepEntries(entries []trackerstate.Entry, roots []string, id, folder string) error {
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		paths = append(paths, e.Path)
	}
	if err := ValidatePrepPaths(id, folder, paths); err != nil {
		return err
	}
	if len(roots) > 0 {
		under := false
		for _, r := range roots {
			under = under || strings.HasPrefix(folder, r+"/")
		}
		if !under {
			return fmt.Errorf("%s is under no project root", folder)
		}
	}
	for _, e := range entries {
		if e.Status == "D" {
			if e.Path == folder+"/"+id+".md" || e.Path == folder+"/check.sh" {
				return fmt.Errorf("%s: a prep never deletes the issue's document or check.sh", e.Path)
			}
			continue
		}
		switch e.NewMode {
		case "120000":
			return fmt.Errorf("%s: a link is never a prep's to land", e.Path)
		case "100644":
		case "100755":
			if !strings.HasSuffix(e.Path, ".sh") {
				return fmt.Errorf("%s: only a .sh file may be executable in a prep", e.Path)
			}
		default:
			return fmt.Errorf("%s: mode %s is not a plain file", e.Path, e.NewMode)
		}
	}
	return nil
}
