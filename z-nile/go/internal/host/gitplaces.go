package host

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LocalGitPlaces resolves the repository top-level directory and common git directory for dir using pure filesystem
// checks, returning ok false on non-repositories or any anomaly so callers can fall back fail-closed to git rev-parse.
func LocalGitPlaces(dir string) (top, common string, ok bool) {
	return LocalGitPlacesWithEnv(dir, os.Environ())
}

// LocalGitPlacesWithEnv resolves the repository top-level directory and common git directory for dir using pure
// filesystem checks while honoring GIT_CEILING_DIRECTORIES from env, failing closed (ok false) on anomalies.
func LocalGitPlacesWithEnv(dir string, env []string) (top, common string, ok bool) {
	if dir == "" {
		return "", "", false
	}
	real, err := resolve(dir)
	if err != nil {
		return "", "", false
	}
	st, err := os.Stat(real)
	if err != nil || !st.IsDir() {
		return "", "", false
	}
	ceilings, okCeil := parseGitCeilings(env)
	if !okCeil {
		return "", "", false
	}
	for p := real; ; {
		if filepath.Base(p) == ".git" {
			return "", "", false
		}
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
		p = parent
	}
	for cur := real; ; {
		if cur != real && ceilings[cur] {
			return "", "", false
		}
		dotGit := filepath.Join(cur, ".git")
		lst, lerr := os.Lstat(dotGit)
		if lerr == nil {
			if lst.Mode()&fs.ModeSymlink != 0 {
				return "", "", false
			}
			if lst.IsDir() {
				if !isValidHEAD(filepath.Join(dotGit, "HEAD")) ||
					!isPlainDir(filepath.Join(dotGit, "objects")) ||
					!configHasNoCoreOverride(filepath.Join(dotGit, "config"), true) {
					return "", "", false
				}
				return cur, dotGit, true
			}
			if lst.Mode().IsRegular() {
				return resolveGitFile(cur, dotGit)
			}
			return "", "", false
		}
		if !errors.Is(lerr, fs.ErrNotExist) {
			return "", "", false
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", "", false
		}
		cur = parent
	}
}

func parseGitCeilings(env []string) (map[string]bool, bool) {
	raw := ""
	for _, kv := range env {
		if v, found := strings.CutPrefix(kv, "GIT_CEILING_DIRECTORIES="); found {
			raw = v
			break
		}
	}
	if raw == "" {
		return nil, true
	}
	parts := strings.Split(raw, string(os.PathListSeparator))
	out := make(map[string]bool, len(parts))
	for _, part := range parts {
		if part == "" || !filepath.IsAbs(part) {
			return nil, false
		}
		if r, err := resolve(part); err == nil {
			out[r] = true
		} else {
			out[filepath.Clean(part)] = true
		}
	}
	return out, true
}

func resolveGitFile(cur, dotGit string) (string, string, bool) {
	b, ok := readRegularCapped(dotGit, 4<<10)
	if !ok {
		return "", "", false
	}
	line := strings.TrimRight(string(b), "\r\n")
	if strings.ContainsAny(line, "\r\n") {
		return "", "", false
	}
	target, found := strings.CutPrefix(line, "gitdir:")
	if !found {
		return "", "", false
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return "", "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(cur, target)
	}
	gitDir, err := resolve(target)
	if err != nil || !isPlainDir(gitDir) {
		return "", "", false
	}
	if !isValidHEAD(filepath.Join(gitDir, "HEAD")) {
		return "", "", false
	}
	commonDir := gitDir
	commonPath := filepath.Join(gitDir, "commondir")
	cst, cerr := os.Lstat(commonPath)
	if cerr == nil {
		if cst.Mode()&fs.ModeSymlink != 0 || !cst.Mode().IsRegular() {
			return "", "", false
		}
		cb, cok := readRegularCapped(commonPath, 4<<10)
		if !cok {
			return "", "", false
		}
		cval := strings.TrimSpace(string(cb))
		if cval == "" || strings.ContainsAny(cval, "\r\n") {
			return "", "", false
		}
		if !filepath.IsAbs(cval) {
			cval = filepath.Join(gitDir, cval)
		}
		rCommon, rerr := resolve(cval)
		if rerr != nil {
			return "", "", false
		}
		commonDir = rCommon
	} else if !errors.Is(cerr, fs.ErrNotExist) {
		return "", "", false
	}
	if !isPlainDir(filepath.Join(commonDir, "objects")) ||
		!configHasNoCoreOverride(filepath.Join(commonDir, "config"), false) {
		return "", "", false
	}
	return cur, commonDir, true
}

func isPlainDir(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&fs.ModeSymlink == 0 && st.IsDir()
}

func isValidHEAD(p string) bool {
	b, ok := readRegularCapped(p, 4<<10)
	if !ok {
		return false
	}
	s := strings.TrimSpace(string(b))
	if s == "" || strings.ContainsAny(s, "\r\n") {
		return false
	}
	if ref, found := strings.CutPrefix(s, "ref:"); found {
		return strings.TrimSpace(ref) != ""
	}
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// configHasNoCoreOverride checks a local git config file for [core] bare = true (when checkBare is true) or
// [core] worktree = ... settings, returning false if present or if the file is unreadable/symlinked.
func configHasNoCoreOverride(p string, checkBare bool) bool {
	st, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil || st.Mode()&fs.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return false
	}
	b, ok := readRegularCapped(p, 1<<20)
	if !ok {
		return false
	}
	inCore := false
	for _, rawLine := range bytes.Split(b, []byte("\n")) {
		line := strings.TrimSpace(string(rawLine))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			end := strings.IndexByte(line, ']')
			if end < 0 {
				return false
			}
			header := strings.TrimSpace(line[1:end])
			inCore = strings.EqualFold(header, "core")
			continue
		}
		if !inCore {
			continue
		}
		key, val, hasEq := strings.Cut(line, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		if !hasEq {
			if checkBare && key == "bare" {
				return false
			}
			continue
		}
		if idx := strings.IndexAny(val, "#;"); idx >= 0 {
			val = val[:idx]
		}
		val = strings.ToLower(strings.TrimSpace(val))
		if key == "worktree" {
			return false
		}
		if checkBare && key == "bare" && (val == "true" || val == "yes" || val == "on" || val == "1") {
			return false
		}
	}
	return true
}

// hasTrackerOrGitAncestor reports whether real or any ancestor directory is a .git directory or holds a .git or
// .trackers entry, so Locate falls back to git rev-parse for all f0428 security refusals.
func hasTrackerOrGitAncestor(real string) bool {
	for p := real; ; {
		if filepath.Base(p) == ".git" || exists(filepath.Join(p, ".git")) || exists(filepath.Join(p, trackerFolder)) {
			return true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return false
		}
		p = parent
	}
}
