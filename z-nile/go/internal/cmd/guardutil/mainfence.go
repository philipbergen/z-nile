package guardutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/host"
)

const maxSymlinkHops = 40

// SessionFence describes whether the current agent session must be fenced off the main checkout.
type SessionFence struct {
	Fenced     bool
	Dispatched bool
	MainRoot   string
	Worktree   string
	StageDir   string
}

var gitOverrideKeys = map[string]bool{
	"GIT_DIR":                          true,
	"GIT_WORK_TREE":                    true,
	"GIT_COMMON_DIR":                   true,
	"GIT_INDEX_FILE":                   true,
	"GIT_OBJECT_DIRECTORY":             true,
	"GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
	"GIT_DISCOVERY_ACROSS_FILESYSTEM":  true,
	"GIT_CONFIG_PARAMETERS":            true,
}

// cleanGitPlacesEnv strips git override environment variables while preserving GIT_CEILING_DIRECTORIES so physical repo resolution cannot be poisoned.
func cleanGitPlacesEnv(environ []string) []string {
	src := environ
	if src == nil {
		src = os.Environ()
	}
	out := make([]string, 0, len(src))
	for _, kv := range src {
		k, _, ok := strings.Cut(kv, "=")
		if ok && gitOverrideKeys[k] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func splitNonEmpty(p string) []string {
	var out []string
	for _, seg := range strings.Split(p, "/") {
		if seg != "" {
			out = append(out, seg)
		}
	}
	return out
}

// ResolveExistingPrefixStrict resolves path components left-to-right from "/" (matching POSIX namei semantics) without lexically collapsing ".." before symlinks are expanded, failing closed on symlink loops or readlink/lstat errors.
func ResolveExistingPrefixStrict(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	var rem []string
	if filepath.IsAbs(p) {
		rem = splitNonEmpty(p)
	} else {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		rem = append(splitNonEmpty(wd), splitNonEmpty(p)...)
	}
	resolved := "/"
	hops := 0
	for len(rem) > 0 {
		seg := rem[0]
		rem = rem[1:]
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			if resolved != "/" {
				resolved = filepath.Dir(resolved)
			}
			continue
		}
		next := filepath.Join(resolved, seg)
		st, err := os.Lstat(next)
		if err != nil {
			if os.IsNotExist(err) {
				resolved = next
				continue
			}
			return "", fmt.Errorf("lstat %s: %w", next, err)
		}
		if st.Mode()&os.ModeSymlink != 0 {
			hops++
			if hops > maxSymlinkHops {
				return "", fmt.Errorf("too many symlink hops resolving %s", p)
			}
			target, lerr := os.Readlink(next)
			if lerr != nil {
				return "", fmt.Errorf("readlink %s: %w", next, lerr)
			}
			if filepath.IsAbs(target) {
				resolved = "/"
			}
			rem = append(splitNonEmpty(target), rem...)
			continue
		}
		resolved = next
	}
	return resolved, nil
}

// ResolveExistingPrefix cleans p, resolving existing and dangling symlink prefixes best-effort and falling back to the cleaned absolute path on error.
func ResolveExistingPrefix(p string) string {
	if p == "" {
		return ""
	}
	resolved, err := ResolveExistingPrefixStrict(p)
	if err == nil {
		return resolved
	}
	if abs, aerr := filepath.Abs(p); aerr == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(p)
}

func isDirectSeparateGitDir(top, common string) bool {
	dotGit := filepath.Join(top, ".git")
	st, err := os.Lstat(dotGit)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	if _, err := os.Lstat(filepath.Join(common, "commondir")); err == nil {
		return false
	}
	raw, err := os.ReadFile(dotGit)
	if err != nil {
		return false
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), "gitdir:")
	if !ok {
		return false
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(top, target)
	}
	return ResolveExistingPrefix(target) == ResolveExistingPrefix(common)
}

// ResolveGitTop resolves dir's git worktree top level and main checkout root without being poisoned by exported git override env vars.
func ResolveGitTop(dir string, environ []string, gitFn func(dir string, env []string, args ...string) (string, error)) (top, mainRoot string) {
	if dir == "" {
		return "", ""
	}
	cleaned := cleanGitPlacesEnv(environ)
	switch foundTop, foundCommon, place := host.LocalGitPlaces(dir, cleaned); place {
	case host.PlaceFound:
		top = ResolveExistingPrefix(foundTop)
		if filepath.Base(foundCommon) == ".git" {
			mainRoot = ResolveExistingPrefix(filepath.Dir(foundCommon))
		} else if foundTop != "" && isDirectSeparateGitDir(foundTop, foundCommon) {
			mainRoot = top
		}
		return top, mainRoot
	case host.PlaceNone:
		return "", ""
	default:
		if gitFn == nil {
			return "", ""
		}
		out, err := gitFn(dir, cleaned, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir")
		if err != nil || strings.TrimSpace(out) == "" {
			return "", ""
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 3 {
			return "", ""
		}
		rTop := filepath.Clean(strings.TrimSpace(lines[0]))
		rGitDir := filepath.Clean(strings.TrimSpace(lines[1]))
		rCommon := filepath.Clean(strings.TrimSpace(lines[2]))
		top = ResolveExistingPrefix(rTop)
		if filepath.Base(rCommon) == ".git" {
			mainRoot = ResolveExistingPrefix(filepath.Dir(rCommon))
		} else if rTop != "" && ResolveExistingPrefix(rGitDir) == ResolveExistingPrefix(rCommon) {
			mainRoot = top
		}
		return top, mainRoot
	}
}

func dispatchMainRoot(environ []string) string {
	if home := cli.EnvLookup(environ, "ZN_DISPATCH_HOME"); home != "" {
		clean := filepath.Clean(home)
		if strings.HasSuffix(clean, "/.cache/dispatch") {
			return ResolveExistingPrefix(strings.TrimSuffix(clean, "/.cache/dispatch"))
		}
	}
	if dd := cli.EnvLookup(environ, "ZN_DISPATCH_DIR"); dd != "" {
		if idx := strings.Index(dd, "/.cache/dispatch/"); idx >= 0 {
			return ResolveExistingPrefix(dd[:idx])
		}
	}
	return ""
}

// ResolveSessionFence determines whether this session is fenced off the main checkout, prioritizing authoritative session anchors over cwd.
func ResolveSessionFence(environ []string, cwd string, gitFn func(dir string, env []string, args ...string) (string, error)) SessionFence {
	startDir := cwd
	if startDir == "" {
		if wd, err := os.Getwd(); err == nil {
			startDir = wd
		}
	}
	dirTop, dirMain := ResolveGitTop(startDir, environ, gitFn)
	checkoutTop, checkoutMain := ResolveGitTop(cli.EnvLookup(environ, "ZN_CHECKOUT"), environ, gitFn)
	launcherTop, launcherMain := ResolveGitTop(cli.EnvLookup(environ, "ZN_LAUNCHER_TOP"), environ, gitFn)

	dispatched := cli.EnvLookup(environ, "ZN_DISPATCH") != "" || cli.EnvLookup(environ, "ZN_DISPATCH_DIR") != ""

	mainRoot := ResolveExistingPrefix(cli.EnvLookup(environ, "ZN_STAGE_ROOT"))
	if mainRoot == "" {
		mainRoot = dispatchMainRoot(environ)
	}
	if mainRoot == "" {
		mainRoot = checkoutMain
	}
	if mainRoot == "" {
		mainRoot = launcherMain
	}
	if mainRoot == "" {
		mainRoot = dirMain
	}

	isLinked := func(top, main string) bool {
		return top != "" && main != "" &&
			mainRoot != "" &&
			ResolveExistingPrefix(main) == mainRoot &&
			ResolveExistingPrefix(top) != ResolveExistingPrefix(main)
	}
	inLinkedWorktree := false
	worktree := ""
	switch {
	case isLinked(checkoutTop, checkoutMain):
		inLinkedWorktree, worktree = true, checkoutTop
	case isLinked(launcherTop, launcherMain):
		inLinkedWorktree, worktree = true, launcherTop
	case isLinked(dirTop, dirMain):
		inLinkedWorktree, worktree = true, dirTop
	}

	stageDir := ""
	if sd := cli.EnvLookup(environ, "ZN_STAGE_DIR"); sd != "" {
		stageDir = ResolveExistingPrefix(sd)
	}
	return SessionFence{
		Fenced:     dispatched || inLinkedWorktree,
		Dispatched: dispatched,
		MainRoot:   mainRoot,
		Worktree:   worktree,
		StageDir:   stageDir,
	}
}
