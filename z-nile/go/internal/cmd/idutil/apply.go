package idutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/projects"
)

// Limit is the longest one of these commands may take: it runs git a few times for every item of the tracker.
const Limit = 30 * time.Minute

// templatesPrefix and evalsPrefix are the folders whose ids are examples or historical records, never rewritten.
const (
	templatesPrefix = "z-nile/templates/"
	evalsPrefix     = "z-nile/evals/"
)

var streamNameRe = regexp.MustCompile(`^stream-(review|refute)-([fdc]\d{4})-(\d{3})\.md$`)

// Git runs git in dir and gives its trimmed output; its error names the command and what git said.
func Git(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	out, stderr, code, err := cli.GitRun(ctx, dir, env, args...)
	if code > 0 {
		return "", stateutil.EngineErr(fmt.Errorf("git %s failed in %s: %s%s", strings.Join(args, " "), dir, stderr, out))
	}
	if err != nil {
		return "", stateutil.EngineErr(fmt.Errorf("git %s failed in %s: %w", strings.Join(args, " "), dir, err))
	}
	return strings.TrimSpace(out), nil
}

// ownWork is every path but .cache: that folder is the engine's scratch, which a checkout ignores, and is nobody's work.
var ownWork = []string{"--", ".", ":(exclude).cache"}

// RefuseDirty refuses what in a working tree with changes, tracked or not.
func RefuseDirty(ctx context.Context, root string, env []string, what string) error {
	changes, err := Git(ctx, root, env, append([]string{"status", "--porcelain"}, ownWork...)...)
	if err != nil {
		return err
	}
	if changes != "" {
		return stateutil.CLIFailf("%s: the working tree is not clean", what)
	}
	return nil
}

// CommitAll commits every change of the working tree.
func CommitAll(ctx context.Context, root string, env []string, subject string) error {
	add := append([]string{"add", "-A"}, ownWork...)
	// git add fails on a pathspec that names an ignored folder, even to leave it out: where .cache is ignored it stays out by itself.
	if _, _, code, err := cli.GitRun(ctx, root, env, "check-ignore", "--quiet", "--", ".cache"); err == nil && code == 0 {
		add = []string{"add", "-A"}
	}
	if _, err := Git(ctx, root, env, add...); err != nil {
		return err
	}
	_, err := Git(ctx, root, env, "commit", "--quiet", "-m", subject)
	return err
}

// Tracked reports whether git tracks the repository path rel.
func Tracked(ctx context.Context, root string, env []string, rel string) bool {
	_, _, code, err := cli.GitRun(ctx, root, env, "ls-files", "--error-unmatch", "--", rel)
	return err == nil && code == 0
}

// Move moves the repository path from to to: through git when it tracks from, else on disk.
func Move(ctx context.Context, root string, env []string, tracked bool, from, to string) error {
	if tracked {
		_, err := Git(ctx, root, env, "mv", from, to)
		return err
	}
	return os.Rename(filepath.Join(root, filepath.FromSlash(from)), filepath.Join(root, filepath.FromSlash(to)))
}

type move struct {
	from, to string
	tracked  bool
}

// moveAll makes every move in two steps, through a name beside its target, so a chain where one item's new name is another's old one
// never lands on a folder that has not moved yet.
func moveAll(ctx context.Context, root string, env []string, moves []move) error {
	for _, m := range moves {
		if err := Move(ctx, root, env, m.tracked, m.from, m.to+".compacting"); err != nil {
			return err
		}
	}
	for _, m := range moves {
		if err := Move(ctx, root, env, m.tracked, m.to+".compacting", m.to); err != nil {
			return err
		}
	}
	return nil
}

// MoveStreams renames the stream reviews and refutes in folders: each names its issue in its own file name, which no rewrite of
// texts reaches.
func MoveStreams(ctx context.Context, root string, env []string, folders []string, idMap map[string]string) error {
	var moves []move
	for _, dir := range folders {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, e := range entries {
			m := streamNameRe.FindStringSubmatch(e.Name())
			if m == nil || idMap[m[2]] == "" || idMap[m[2]] == m[2] {
				continue
			}
			from := dir + "/" + e.Name()
			to := fmt.Sprintf("%s/stream-%s-%s-%s.md", dir, m[1], idMap[m[2]], m[3])
			moves = append(moves, move{from: from, to: to, tracked: Tracked(ctx, root, env, from)})
		}
	}
	return moveAll(ctx, root, env, moves)
}

// Apply renames every item of found that idMap moves, its document and the promoted spec folder of every project that holds one, then
// rewrites the ids in every tracked text file once. The templates, the counter and the map itself stay as they are.
func Apply(ctx context.Context, root string, env []string, idMap map[string]string, found []query.ScannedItem) error {
	reg, err := projects.Load(root)
	if err != nil {
		return err
	}
	var homes []string
	for _, p := range reg.Projects {
		if p.Home != "." {
			homes = append(homes, p.Home)
		}
	}
	var moves, docs []move
	folders := make([]string, 0, len(found))
	for _, f := range found {
		to, ok := idMap[f.ID]
		if !ok || to == f.ID {
			folders = append(folders, f.Path)
			continue
		}
		dir := path.Dir(f.Path) + "/" + to
		folders = append(folders, dir)
		moves = append(moves, move{from: f.Path, to: dir, tracked: true})
		docs = append(docs, move{from: dir + "/" + f.ID + ".md", to: dir + "/" + to + ".md"})
	}
	for _, acc := range reg.AcceptanceRoots() {
		for _, old := range guardutil.SortedKeys(idMap) {
			if to := idMap[old]; to != old && guardutil.IsDir(filepath.Join(root, filepath.FromSlash(acc), old)) {
				moves = append(moves, move{from: acc + "/" + old, to: acc + "/" + to, tracked: true})
			}
		}
	}
	if err := moveAll(ctx, root, env, moves); err != nil {
		return err
	}
	for _, d := range docs {
		if guardutil.IsFile(filepath.Join(root, filepath.FromSlash(d.from))) {
			if err := Move(ctx, root, env, true, d.from, d.to); err != nil {
				return err
			}
		}
	}
	if err := MoveStreams(ctx, root, env, folders, idMap); err != nil {
		return err
	}
	tracked, err := Git(ctx, root, env, "ls-files", "-z")
	if err != nil {
		return err
	}
	roots := reg.Roots()
	for _, rel := range strings.Split(tracked, "\x00") {
		if rel == "" || rel == guardutil.CounterFile || rel == guardutil.MapFile || strings.HasPrefix(rel, templatesPrefix) || strings.HasPrefix(rel, evalsPrefix) {
			continue
		}
		rewrite := func(text string) string { return RewritePaths(text, idMap, homes) }
		if RewritesIDs(rel, roots, homes) {
			rewrite = func(text string) string { return Rewrite(text, idMap) }
		}
		if err := rewriteFile(filepath.Join(root, filepath.FromSlash(rel)), rewrite); err != nil {
			return err
		}
	}
	return nil
}

// rewriteFile writes file's text as rewrite makes it, when that differs. A file that is gone, a link (its target is another path of
// its own) and a binary stay as they are.
func rewriteFile(file string, rewrite func(string) string) error {
	info, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
		return nil
	}
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return nil
	}
	text := string(raw)
	out := rewrite(text)
	if out == text {
		return nil
	}
	return fsx.ReplaceFile(file, []byte(out), info.Mode().Perm())
}

// RewriteUnder rewrites the id old to to in every .md and .sh file under dir, tracked or not.
func RewriteUnder(dir, old, to string) error {
	idMap := map[string]string{old: to}
	return filepath.WalkDir(dir, func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() || !strings.HasSuffix(file, ".md") && !strings.HasSuffix(file, ".sh") {
			return nil
		}
		return rewriteFile(file, func(text string) string { return Rewrite(text, idMap) })
	})
}
