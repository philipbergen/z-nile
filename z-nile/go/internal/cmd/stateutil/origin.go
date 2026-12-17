package stateutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/store"
)

// IDsOf extracts item IDs of kind whose <id>.md document appears in paths.
func IDsOf(paths []string, kind store.Kind) []string {
	out := make([]string, 0)
	for _, p := range paths {
		id, rel, _, ok := publish.ItemPath(p)
		if !ok || rel != id+".md" {
			continue
		}
		if kind == store.KindRaft {
			if store.IsRaftID(id) {
				out = append(out, id)
			}
		} else {
			if store.IsIssueID(id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// OriginRegistry loads origin/main's z-nile/projects.toml without fetching.
func OriginRegistry(ctx context.Context, dir string, env []string) (projects.Registry, error) {
	return projects.AtEnv(ctx, dir, env, "origin/main")
}

// OriginRoots returns origin/main's registered project roots without fetching.
func OriginRoots(ctx context.Context, dir string, env []string) ([]string, error) {
	reg, err := OriginRegistry(ctx, dir, env)
	if err != nil {
		return nil, err
	}
	return reg.Roots(), nil
}

// OriginTree lists every file path under origin/main's registered project roots without fetching.
func OriginTree(ctx context.Context, dir string, env []string) ([]string, bool) {
	roots, err := OriginRoots(ctx, dir, env)
	if err != nil {
		return nil, false
	}
	args := make([]string, 0, len(roots)+6)
	args = append(args, "ls-tree", "-r", "--name-only", "--full-tree", "origin/main", "--")
	for _, r := range roots {
		args = append(args, r+"/")
	}
	stdout, _, code, rerr := cli.GitRun(ctx, dir, env, args...)
	if rerr != nil || code != 0 {
		return nil, false
	}
	lines := strings.Split(stdout, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line != "" {
			out = append(out, line)
		}
	}
	return out, true
}

// OriginIDs fetches origin/main quietly when publishing is true and returns all item IDs of kind on origin/main.
func OriginIDs(ctx context.Context, dir string, env []string, kind store.Kind, publishing bool) []string {
	if !publishing {
		return nil
	}
	_, _, _, _ = cli.GitRun(ctx, dir, env, "fetch", "-q", "origin", "+refs/heads/main:refs/remotes/origin/main")
	paths, ok := OriginTree(ctx, dir, env)
	if !ok {
		return nil
	}
	return IDsOf(paths, kind)
}

// OriginMainIDs returns every item ID of kind on origin/main as it is, never fetching, and refuses when origin/main cannot be read:
// unlike OriginIDs (for `new`), renumber must not guess.
func OriginMainIDs(ctx context.Context, dir string, env []string, kind store.Kind) ([]string, error) {
	paths, ok := OriginTree(ctx, dir, env)
	if !ok {
		return nil, CLIFail("cannot read origin/main (run `git fetch origin main`), or pass <new> explicitly")
	}
	return IDsOf(paths, kind), nil
}

// OriginPaths fetches origin/main (redacting stderr in host front-door mode) and returns origin/main's tree paths and roots.
func OriginPaths(ctx context.Context, dir string, env []string) (paths, roots []string, err error) {
	_, stderr, code, rerr := cli.GitRun(ctx, dir, env, "fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main")
	if rerr != nil || code != 0 {
		if cli.EnvLookup(env, "ZN_FRONT_DOOR") == "1" {
			return nil, nil, CLIFailf("fetching the tracker's main failed: %s", publish.RemoteWords(ctx, dir, env, strings.TrimSpace(stderr)))
		}
		return nil, nil, EngineErr(fmt.Errorf("git fetch --quiet origin +refs/heads/main:refs/remotes/origin/main: %s", strings.TrimSpace(stderr)))
	}
	roots, regErr := OriginRoots(ctx, dir, env)
	if regErr != nil {
		return nil, nil, CLIFailf("cannot read origin/main's project roots (%s)", projects.File)
	}
	paths, ok := OriginTree(ctx, dir, env)
	if !ok {
		return nil, nil, CLIFailf("cannot read origin/main's project roots (%s)", projects.File)
	}
	return paths, roots, nil
}

// RefuseStale refuses when origin/main holds a .trackers/compaction.txt that differs from this tree's copy.
func RefuseStale(ctx context.Context, dir string, env []string, publishing bool) error {
	if publishing {
		_, _, _, _ = cli.GitRun(ctx, dir, env, "fetch", "-q", "origin", "+refs/heads/main:refs/remotes/origin/main")
	}
	theirs, _, code, err := cli.GitRun(ctx, dir, env, "show", "origin/main:"+guardutil.MapFile)
	if err != nil || code != 0 {
		return nil
	}
	localPath := filepath.Join(dir, filepath.FromSlash(guardutil.MapFile))
	mineBytes, rerr := os.ReadFile(localPath)
	if rerr != nil || string(mineBytes) != theirs {
		return CLIFail("this tree predates the compaction on origin/main: a branch that changed tracker/ runs ./zn remap; any other merges origin/main")
	}
	return nil
}

// RefuseInWindow refuses when origin/main exists but lacks z-nile/projects.toml (c0114 execution window).
func RefuseInWindow(ctx context.Context, dir string, env []string, what string, publishing bool) error {
	if !cli.HasOrigin(ctx, dir, env) {
		return nil
	}
	_, _, vcode, verr := cli.GitRun(ctx, dir, env, "rev-parse", "--verify", "-q", "origin/main")
	if verr != nil || vcode != 0 {
		return nil
	}
	_, err := projects.AtEnv(ctx, dir, env, "origin/main")
	if err != nil && strings.Contains(err.Error(), "has no "+projects.File) {
		if !publishing {
			return CLIFailf("%s: origin/main as last fetched has no %s: fetch (./zn sync --fetch) if c0114 has landed; otherwise capture from the main checkout until it does, never offline here", what, projects.File)
		}
		return CLIFailf("%s: origin/main has no %s (c0114 has not landed): capture from the main checkout until it does, never offline here", what, projects.File)
	}
	return nil
}

// MergeOrigin merges origin/main into dir uniting provenance records, or is a no-op under ZN_FRONT_DOOR=1.
func MergeOrigin(ctx context.Context, dir string, env []string) error {
	if cli.EnvLookup(env, "ZN_FRONT_DOOR") == "1" {
		return nil
	}
	ok, why, aborted := MergeRef(ctx, dir, env, "origin/main")
	if !ok {
		tag := " (nothing was aborted)"
		if aborted {
			tag = " (merge aborted)"
		}
		return CLIFailf("merging origin/main failed%s; anything this command published is already on origin/main: %s", tag, why)
	}
	return nil
}

// TreeFolderFiles extracts relative-path -> text for all files under dir from a snapshot paths listing and reader.
func TreeFolderFiles(paths []string, read func(string) (string, bool, error), dir string) map[string]string {
	out := make(map[string]string)
	prefix := dir + "/"
	for _, p := range paths {
		if strings.HasPrefix(p, prefix) {
			if text, ok, err := read(p); err == nil && ok {
				out[p[len(prefix):]] = text
			}
		}
	}
	return out
}

// OriginFolderFiles reads every file under itemDir on origin/main into a relative-path -> text map.
func OriginFolderFiles(ctx context.Context, dir string, env []string, itemDir string) (map[string]string, error) {
	out := make(map[string]string)
	stdout, _, code, err := cli.GitRun(ctx, dir, env, "ls-tree", "-r", "--name-only", "origin/main", "--", itemDir+"/")
	if err != nil || code != 0 {
		return nil, CLIFailf("cannot list %s on origin/main to record what was grouped", itemDir)
	}
	prefix := itemDir + "/"
	for _, p := range strings.Split(stdout, "\n") {
		if p == "" {
			continue
		}
		shown, _, scode, serr := cli.GitRun(ctx, dir, env, "show", "origin/main:"+p)
		if serr == nil && scode == 0 && strings.HasPrefix(p, prefix) {
			out[p[len(prefix):]] = shown
		}
	}
	return out, nil
}

// GitFolderFiles reads tracked (and optionally non-ignored untracked) files under itemDir from disk.
func GitFolderFiles(ctx context.Context, dir string, env []string, itemDir string, tracked bool) (map[string]string, error) {
	out := make(map[string]string)
	absItem := filepath.Join(dir, filepath.FromSlash(itemDir))
	if !guardutil.IsDir(absItem) {
		return out, nil
	}
	var args []string
	if tracked {
		args = []string{"ls-files", "-c", "-z", "--", "."}
	} else {
		args = []string{"ls-files", "-co", "--exclude-standard", "-z", "--", "."}
	}
	stdout, stderr, code, err := cli.GitRun(ctx, absItem, env, args...)
	if err != nil || code != 0 {
		return nil, CLIFailf("cannot list %s through git: %s", itemDir, stderr)
	}
	for _, rel := range strings.Split(stdout, "\x00") {
		if rel == "" {
			continue
		}
		full := filepath.Join(absItem, filepath.FromSlash(rel))
		if guardutil.IsFile(full) {
			raw, rerr := os.ReadFile(full)
			if rerr == nil {
				out[rel] = string(raw)
			}
		}
	}
	return out, nil
}
