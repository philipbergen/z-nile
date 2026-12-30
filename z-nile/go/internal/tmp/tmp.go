package tmp

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"znile/internal/fsx"
	"znile/internal/proc"
	"znile/internal/projects"
	"znile/internal/scratch"
)

const (
	// NotPlainFolderMsg matches fence.sh's refusal wording for symlink/file .cache or .tmp.
	NotPlainFolderMsg = "is not a plain folder (a symlink or a file); refusing. Stop and report this."
	randAlphabet      = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	lsofTimeout       = 15 * time.Second
)

// Probes supplies OS process inspection hooks so unit tests stay deterministic.
type Probes struct {
	WorkingDirs func() ([]string, error)
	StartOf     func(pid int) (string, error)
}

// RealProbes returns Probes backed by `lsof -a -d cwd -Fn` and `proc.StartID`.
func RealProbes() Probes {
	return Probes{
		WorkingDirs: lsofWorkingDirs,
		StartOf:     proc.StartID,
	}
}

func lsofWorkingDirs() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), lsofTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-Fn")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("lsof failed: %w", err)
	}
	var dirs []string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "n") && len(line) > 1 {
			dirs = append(dirs, line[1:])
		}
	}
	return dirs, nil
}

func ensurePlainDir(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if mkErr := os.Mkdir(dir, 0o755); mkErr != nil && !errors.Is(mkErr, os.ErrExist) {
				return mkErr
			}
			info, err = os.Lstat(dir)
			if err != nil {
				return err
			}
		} else {
			return err
		}
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%s %s", dir, NotPlainFolderMsg)
	}
	return nil
}

func physicalDir(dir string) (string, error) {
	if dir == "" {
		return "", errors.New("empty path")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("%s %s", abs, NotPlainFolderMsg)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	return resolved, nil
}

func ancestorFiles(startDir, filename string) ([]Ancestor, error) {
	var out []Ancestor
	cur := filepath.Clean(startDir)
	for {
		p := filepath.Join(cur, filename)
		info, err := os.Lstat(p)
		if err == nil && info.Mode().IsRegular() {
			b, rerr := os.ReadFile(p)
			if rerr != nil {
				return nil, rerr
			}
			out = append(out, Ancestor{Path: p, Text: string(b)})
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return out, nil
}

// Root ensures <dir>/.cache/.tmp exists as a plain directory with its Spotlight marker,
// .git sentinel, and isolation .luaurc (removed if an ancestor .luaurc has an unresettable key).
func Root(dir string) (string, error) {
	base, err := physicalDir(dir)
	if err != nil {
		return "", err
	}
	cache := filepath.Join(base, ".cache")
	if err := ensurePlainDir(cache); err != nil {
		return "", err
	}
	tmpRoot := filepath.Join(cache, ".tmp")
	if err := ensurePlainDir(tmpRoot); err != nil {
		return "", err
	}
	if err := scratch.StampNoIndex(tmpRoot); err != nil {
		return "", err
	}
	if err := fsx.ReplaceFile(filepath.Join(tmpRoot, ".git"), []byte(SentinelContent), 0o644); err != nil {
		return "", err
	}
	luaurcPath := filepath.Join(tmpRoot, ".luaurc")
	anc, err := ancestorFiles(base, ".luaurc")
	if err != nil {
		return "", err
	}
	neutral, nerr := Neutralizer(anc)
	if nerr != nil {
		// Unresettable ancestor key: leave .tmp usable for gates, remove stale isolation file so verify refuses.
		_ = os.Remove(luaurcPath)
		return tmpRoot, nil
	}
	existing, rerr := os.ReadFile(luaurcPath)
	if rerr != nil || string(existing) != neutral {
		if err := fsx.ReplaceFile(luaurcPath, []byte(neutral), 0o644); err != nil {
			return "", err
		}
	}
	return tmpRoot, nil
}

// hasTmpAncestor finds the nearest .cache/.tmp path segment equal to or above p.
func hasTmpAncestor(p string) string {
	clean := filepath.Clean(p)
	parts := strings.Split(clean, string(filepath.Separator))
	for i := len(parts) - 1; i >= 1; i-- {
		if parts[i] == ".tmp" && parts[i-1] == ".cache" {
			prefix := strings.Join(parts[:i+1], string(filepath.Separator))
			if strings.HasPrefix(clean, string(filepath.Separator)) && !strings.HasPrefix(prefix, string(filepath.Separator)) {
				prefix = string(filepath.Separator) + prefix
			}
			return prefix
		}
	}
	return ""
}

// Place chooses where a new temporary tree goes:
// 1. explicit dir -> Root(dir)
// 2. TMPDIR equal to a .../.cache/.tmp -> Root(parent of .cache)
// 3. TMPDIR below a .../.cache/.tmp -> link-checked and used as-is
// 4. znTop (if non-empty) else cwd -> Root(...)
func Place(dir, tmpdir, znTop, cwd string) (string, error) {
	if dir != "" {
		return Root(dir)
	}
	if tmpdir != "" {
		clean := filepath.Clean(tmpdir)
		if anc := hasTmpAncestor(clean); anc != "" {
			if clean == anc {
				return Root(filepath.Dir(filepath.Dir(anc)))
			}
			// Check every path segment below anc down to clean is a plain dir (no symlinks).
			rel, err := filepath.Rel(anc, clean)
			if err != nil {
				return "", err
			}
			cur := anc
			if err := ensurePlainDir(filepath.Dir(cur)); err != nil {
				return "", err
			}
			if err := ensurePlainDir(cur); err != nil {
				return "", err
			}
			for _, seg := range strings.Split(rel, string(filepath.Separator)) {
				if seg == "" || seg == "." {
					continue
				}
				cur = filepath.Join(cur, seg)
				if err := ensurePlainDir(cur); err != nil {
					return "", err
				}
			}
			return cur, nil
		}
	}
	if znTop != "" {
		return Root(znTop)
	}
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	return Root(cwd)
}

func randomSuffix(n int) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteByte(randAlphabet[int(raw[i%len(raw)])%len(randAlphabet)])
	}
	return b.String(), nil
}

// PlaceJailed behaves like Place, except when running inside a jailed spec run (jailed == true) where
// tests/run placed TMPDIR outside .cache/.tmp (for example under ZN_SCRATCH_DIR or testpool's /private/tmp/zp-*)
// and denied writes to .cache/.tmp: in that case, an existing absolute TMPDIR is used directly (d0859).
func PlaceJailed(dir, tmpdir, znTop, cwd string, jailed bool) (string, error) {
	if dir == "" && jailed && tmpdir != "" {
		clean := filepath.Clean(tmpdir)
		if hasTmpAncestor(clean) == "" && filepath.IsAbs(clean) {
			return physicalDir(clean)
		}
	}
	return Place(dir, tmpdir, znTop, cwd)
}

// New creates a fresh exclusive directory <root>/<kind>.<random>, optionally writing .pickman-owner.
func New(dir, kind, ownerPID string, probes Probes) (string, error) {
	if !IsValidKind(kind) {
		return "", fmt.Errorf("invalid kind %q", kind)
	}
	if ownerPID != "" {
		for i := 0; i < len(ownerPID); i++ {
			if ownerPID[i] < '0' || ownerPID[i] > '9' {
				return "", fmt.Errorf("invalid owner pid %q", ownerPID)
			}
		}
	}
	root := dir
	var tree string
	for attempt := 0; attempt < 32; attempt++ {
		suf, err := randomSuffix(6)
		if err != nil {
			return "", err
		}
		candidate := filepath.Join(root, kind+"."+suf)
		if err := os.Mkdir(candidate, 0o755); err == nil {
			tree = candidate
			break
		} else if !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	if tree == "" {
		return "", errors.New("could not create unique temp directory")
	}
	if ownerPID != "" {
		pid, err := strconv.Atoi(ownerPID)
		if err != nil || pid <= 0 {
			_ = os.Remove(tree)
			return "", fmt.Errorf("invalid owner pid %q", ownerPID)
		}
		start := "?"
		if probes.StartOf != nil {
			if s, serr := probes.StartOf(pid); serr == nil && s != "" {
				start = s
			}
		}
		record := fmt.Sprintf("%d\t%s\n", pid, start)
		if err := fsx.ReplaceFile(filepath.Join(tree, OwnerFileName), []byte(record), 0o644); err != nil {
			_ = os.Remove(tree)
			return "", err
		}
	}
	return tree, nil
}

// Verify checks whether tree is isolated from ancestor .luaurc aliases and Rokit tools.
// Returns ("isolated", nil) or ("", error describing why not).
func Verify(tree string) (string, error) {
	if tree == "" {
		return "", errors.New("empty tree path")
	}
	info, err := os.Lstat(tree)
	if err != nil {
		return "", fmt.Errorf("%s: %w", tree, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("%s is not a direct child of a .cache/.tmp folder", tree)
	}
	phys, err := filepath.EvalSymlinks(tree)
	if err != nil {
		return "", err
	}
	tmpRoot, _, ok := SplitDirectChild(phys)
	if !ok {
		return "", fmt.Errorf("%s is not a direct child of a .cache/.tmp folder", tree)
	}
	checkout := filepath.Dir(filepath.Dir(tmpRoot))

	ancLuaurc, err := ancestorFiles(checkout, ".luaurc")
	if err != nil {
		return "", err
	}
	expected, err := Neutralizer(ancLuaurc)
	if err != nil {
		return "", err
	}
	actualBytes, err := os.ReadFile(filepath.Join(tmpRoot, ".luaurc"))
	if err != nil || string(actualBytes) != expected {
		return "", fmt.Errorf("%s/.luaurc is not what the folders above need", tmpRoot)
	}

	ancRokit, err := ancestorFiles(checkout, "rokit.toml")
	if err != nil {
		return "", err
	}
	var ownRokit []Ancestor
	// Only manifests inside tree (never in .tmp itself).
	treeRokit := filepath.Join(phys, "rokit.toml")
	if ri, rerr := os.Lstat(treeRokit); rerr == nil && ri.Mode().IsRegular() {
		if b, berr := os.ReadFile(treeRokit); berr == nil {
			ownRokit = append(ownRokit, Ancestor{Path: treeRokit, Text: string(b)})
		}
	}
	leaks, err := RokitLeaks(ancRokit, ownRokit)
	if err != nil {
		return "", err
	}
	if len(leaks) > 0 {
		return "", fmt.Errorf("rokit.toml above names %s", strings.Join(leaks, ", "))
	}
	return "isolated", nil
}

// HomesOf returns existing project home directories inside checkout.
func HomesOf(checkout string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			seen[p] = true
			out = append(out, p)
		}
	}
	if cfg, err := projects.Load(checkout); err == nil && len(cfg.Projects) > 0 {
		for _, p := range cfg.Projects {
			if p.Home != "" && p.Home != "." {
				add(filepath.Join(checkout, p.Home))
			}
		}
		return out
	}
	// Fallback scan for stand-in fixtures: direct child directories holding .tracker.
	entries, err := os.ReadDir(checkout)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		home := filepath.Join(checkout, e.Name())
		if info, serr := os.Stat(filepath.Join(home, ".tracker")); serr == nil && info.IsDir() {
			add(home)
		}
	}
	return out
}

// Remove deletes one direct plain-named non-symlink child of root using a physically verified cwd.
func Remove(root, name string) error {
	if !IsPlainName(name) {
		return fmt.Errorf("refusing to remove non-plain name %q", name)
	}
	physRoot, err := physicalDir(root)
	if err != nil {
		return err
	}
	target := filepath.Join(physRoot, name)
	info, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symlink; refusing", target)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return fmt.Errorf("%s is neither a directory nor a regular file; refusing", target)
	}
	cmd := exec.Command("sh", "-c", `cd -P -- "$1" && [ "$(pwd -P)" = "$1" ] && exec rm -rf -- "$2"`, "_", physRoot, name)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("remove %s: %s (%w)", target, strings.TrimSpace(stderr.String()), err)
	}
	return nil
}

// RemoveTree removes one tree made by New (direct child of a .cache/.tmp, not a symlink).
// RemoveTreeIn removes a direct plain child of a .cache/.tmp folder, or (when allowedParent is non-empty,
// for a jailed spec run's TMPDIR) a direct plain child of allowedParent (d0859).
func RemoveTreeIn(tree, allowedParent string) error {
	if tree == "" {
		return errors.New("empty tree path")
	}
	info, err := os.Lstat(tree)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symlink; refusing", tree)
	}
	parent := filepath.Dir(filepath.Clean(tree))
	name := filepath.Base(filepath.Clean(tree))
	physParent, err := physicalDir(parent)
	if err != nil {
		return err
	}
	physTree := filepath.Join(physParent, name)
	if tmpRoot, plainName, ok := SplitDirectChild(physTree); ok {
		return Remove(tmpRoot, plainName)
	}
	if allowedParent != "" && filepath.IsAbs(allowedParent) {
		if physAllowed, aerr := physicalDir(allowedParent); aerr == nil && physParent == physAllowed && IsPlainName(name) {
			return Remove(physParent, name)
		}
	}
	return fmt.Errorf("%s is not a direct child of a .cache/.tmp folder", tree)
}

// RemoveTree removes one direct child of a .cache/.tmp folder.
func RemoveTree(tree string) error {
	return RemoveTreeIn(tree, "")
}

func newestMtime(path string, cutoff time.Time) time.Time {
	info, err := os.Lstat(path)
	if err != nil {
		return time.Now()
	}
	newest := info.ModTime()
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return newest
	}
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if fi, fiErr := d.Info(); fiErr == nil {
			if fi.ModTime().After(newest) {
				newest = fi.ModTime()
			}
		}
		if !newest.Before(cutoff) {
			return filepath.SkipAll
		}
		return nil
	})
	return newest
}

func readOwner(tree string) (pid int, start string, ok bool) {
	for _, fn := range []string{OwnerFileName, AltOwnerFileName} {
		b, err := os.ReadFile(filepath.Join(tree, fn))
		if err != nil {
			continue
		}
		if p, s, parsed := ParseOwner(string(b)); parsed {
			return p, s, true
		}
	}
	return 0, "", false
}

func isOccupied(path string, cwds []string) bool {
	prefix := path + string(filepath.Separator)
	for _, cwd := range cwds {
		if cwd == path || strings.HasPrefix(cwd, prefix) {
			return true
		}
	}
	return false
}

// Sweep inspects <dir>/.cache/.tmp (without creating it if absent) and removes stale plain-named
// directories or regular files. Reports each tree on stderr; returns the removed (or would-remove) paths.
func Sweep(dir string, dryRun bool, probes Probes, stderr io.Writer) ([]string, error) {
	base, err := physicalDir(dir)
	if err != nil {
		return nil, nil
	}
	cache := filepath.Join(base, ".cache")
	if info, lerr := os.Lstat(cache); lerr != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, nil
	}
	tmpRoot := filepath.Join(cache, ".tmp")
	if info, lerr := os.Lstat(tmpRoot); lerr != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, nil
	}

	if probes.WorkingDirs == nil {
		if stderr != nil {
			fmt.Fprintln(stderr, "tmp: cannot tell which trees are in use (no lsof); nothing swept")
		}
		return nil, nil
	}
	cwds, werr := probes.WorkingDirs()
	if werr != nil {
		if stderr != nil {
			fmt.Fprintf(stderr, "tmp: cannot tell which trees are in use (%v); nothing swept\n", werr)
		}
		return nil, nil
	}

	entries, err := os.ReadDir(tmpRoot)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var touched []string
	for _, de := range entries {
		name := de.Name()
		if !IsPlainName(name) {
			continue
		}
		full := filepath.Join(tmpRoot, name)
		info, lerr := os.Lstat(full)
		if lerr != nil {
			continue
		}
		isLink := info.Mode()&os.ModeSymlink != 0
		if isLink || (!info.IsDir() && !info.Mode().IsRegular()) {
			continue
		}
		pid, recStart, hasOwner := readOwner(full)
		ownerStr := ""
		ownerAlive := false
		window := UnownedAge
		if hasOwner {
			ownerStr = strconv.Itoa(pid)
			window = OwnedDeadAge
			if probes.StartOf == nil {
				ownerAlive = true
			} else {
				liveStart, serr := probes.StartOf(pid)
				if errorsIsNoSuch(serr, proc.ErrNoSuchProcess) {
					ownerAlive = false
				} else if serr != nil {
					// Fail closed: cannot tell means alive.
					ownerAlive = true
				} else if recStart == "" || recStart == "?" {
					ownerAlive = true
				} else {
					ownerAlive = liveStart == recStart
				}
			}
		}
		cutoff := now.Add(-window)
		newest := newestMtime(full, cutoff)
		occ := isOccupied(full, cwds)
		entry := Entry{
			Name:       name,
			Link:       isLink,
			Newest:     newest,
			Owner:      ownerStr,
			OwnerAlive: ownerAlive,
		}
		if !IsStale(entry, now, occ) {
			continue
		}
		idleHours := int(math.Floor(now.Sub(newest).Hours()))
		if dryRun {
			if stderr != nil {
				fmt.Fprintf(stderr, "tmp: would remove %s (idle %d h)\n", full, idleHours)
			}
			touched = append(touched, full)
			continue
		}
		if rerr := Remove(tmpRoot, name); rerr != nil {
			if stderr != nil {
				fmt.Fprintf(stderr, "tmp: could not remove %s: %v\n", full, rerr)
			}
			continue
		}
		if stderr != nil {
			fmt.Fprintf(stderr, "tmp: removed %s (idle %d h)\n", full, idleHours)
		}
		touched = append(touched, full)
	}
	return touched, nil
}
