package tmp

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

func dirSizeAndNewest(path string) (int64, time.Time) {
	var total int64
	var newest time.Time
	info, err := os.Lstat(path)
	if err != nil {
		return 0, time.Now()
	}
	newest = info.ModTime()
	if !info.IsDir() {
		return info.Size(), newest
	}
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		fi, fiErr := d.Info()
		if fiErr != nil {
			return nil
		}
		if fi.ModTime().After(newest) {
			newest = fi.ModTime()
		}
		if !fi.IsDir() {
			total += fi.Size()
		}
		return nil
	})
	return total, newest
}

func isRepoTree(path string) bool {
	if _, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
		return true
	}
	if _, err := os.Lstat(filepath.Join(path, "repo", ".git")); err == nil {
		return true
	}
	return false
}

// Leftovers lists legacy temp trees in base (or os.TempDir when empty), removing only names
// explicitly passed in remove that match IsLeftoverName and are not in use.
func Leftovers(remove []string, base string, probes Probes) ([]Leftover, error) {
	if base == "" {
		base = os.TempDir()
	}
	physBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		physBase = filepath.Clean(base)
	}
	entries, err := os.ReadDir(physBase)
	if err != nil {
		return nil, fmt.Errorf("leftovers %s: %w", physBase, err)
	}
	var cwds []string
	lsofOK := false
	if probes.WorkingDirs != nil {
		if c, werr := probes.WorkingDirs(); werr == nil {
			cwds = c
			lsofOK = true
		}
	}
	now := time.Now()
	var out []Leftover
	for _, de := range entries {
		name := de.Name()
		if !IsLeftoverName(name) {
			continue
		}
		full := filepath.Join(physBase, name)
		info, lerr := os.Lstat(full)
		if lerr != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		size, newest := dirSizeAndNewest(full)
		inUse := ""
		if !lsofOK {
			inUse = "IN USE?"
		} else if isOccupied(full, cwds) {
			inUse = "IN USE"
		}
		item := Leftover{
			Name:      name,
			Path:      full,
			Size:      size,
			IdleHours: now.Sub(newest).Hours(),
			IsRepo:    isRepoTree(full),
			InUse:     inUse,
		}
		if slices.Contains(remove, name) && inUse == "" {
			if rerr := Remove(physBase, name); rerr == nil {
				item.Removed = true
			}
		}
		out = append(out, item)
	}
	return out, nil
}
