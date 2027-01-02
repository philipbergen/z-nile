package questions

import (
	"os"
	"path/filepath"
	"sort"
)

// FileEntry holds one discovered questions.md file along with its parsed state.
type FileEntry struct {
	ID     string
	Source string
	Path   string
	Raw    string
	Parsed ParsedDoc
}

func isRegularFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// HasUnansweredFile reports whether path exists as a regular file and is unanswered (fail-closed on read error).
func HasUnansweredFile(path string) bool {
	st, err := os.Stat(path)
	if err != nil {
		return false
	}
	if !st.Mode().IsRegular() {
		return false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	return IsUnanswered(string(raw))
}

func isDispatchSubdir(dir string) bool {
	return isRegularFile(filepath.Join(dir, "state.json")) || isRegularFile(filepath.Join(dir, "questions.md"))
}

// DispatchQuestionFiles discovers top-level and one-level-nested questions.md files under root/.cache/dispatch, sorted by (id, path).
func DispatchQuestionFiles(root string) []FileEntry {
	dispDir := filepath.Join(root, ".cache", "dispatch")
	entries, err := os.ReadDir(dispDir)
	if err != nil {
		return []FileEntry{}
	}
	out := []FileEntry{}
	add := func(id, fullPath string) {
		raw, rerr := os.ReadFile(fullPath)
		if rerr != nil {
			return
		}
		rel := fullPath
		if r, err := filepath.Rel(root, fullPath); err == nil {
			rel = filepath.ToSlash(r)
		}
		text := string(raw)
		out = append(out, FileEntry{
			ID:     id,
			Source: "dispatch",
			Path:   rel,
			Raw:    text,
			Parsed: Parse(text),
		})
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		id := entry.Name()
		dir := filepath.Join(dispDir, id)
		top := filepath.Join(dir, "questions.md")
		if isRegularFile(top) {
			add(id, top)
		}
		subEntries, serr := os.ReadDir(dir)
		if serr != nil {
			continue
		}
		for _, sub := range subEntries {
			if !sub.IsDir() {
				continue
			}
			subDir := filepath.Join(dir, sub.Name())
			if !isDispatchSubdir(subDir) {
				continue
			}
			nested := filepath.Join(subDir, "questions.md")
			if isRegularFile(nested) {
				add(id, nested)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID != out[j].ID {
			return out[i].ID < out[j].ID
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// DispatchQuestionPaths returns sorted existing regular questions.md paths inside itemDispatchDir.
func DispatchQuestionPaths(itemDispatchDir string) []string {
	var out []string
	top := filepath.Join(itemDispatchDir, "questions.md")
	if isRegularFile(top) {
		out = append(out, top)
	}
	entries, err := os.ReadDir(itemDispatchDir)
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		subDir := filepath.Join(itemDispatchDir, entry.Name())
		if !isDispatchSubdir(subDir) {
			continue
		}
		nested := filepath.Join(subDir, "questions.md")
		if isRegularFile(nested) {
			out = append(out, nested)
		}
	}
	sort.Strings(out)
	return out
}

// HasUnansweredDispatch reports whether dir or any one-level-nested dispatch subdir holds an unanswered questions.md.
func HasUnansweredDispatch(dir string) bool {
	for _, p := range DispatchQuestionPaths(dir) {
		if HasUnansweredFile(p) {
			return true
		}
	}
	return false
}
