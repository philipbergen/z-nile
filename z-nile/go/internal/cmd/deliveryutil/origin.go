package deliveryutil

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/store"
)

var unmergedRebaseLineRe = regexp.MustCompile(`^\d+ [0-9a-fA-F]+ \d\t(.+)$`)

// Guarded delegates to stateutil.Guarded to check whether dir is protected by z-nile/lib/fence.sh.
func Guarded(ctx context.Context, env guardutil.Env, quiet bool) bool {
	e := env.Normalized()
	return stateutil.Guarded(ctx, e.RepoRoot, e.Environ, e.Stderr, quiet)
}

// Publishing delegates to stateutil.Publishing to report whether origin/main publishing is enabled.
func Publishing(ctx context.Context, env guardutil.Env) bool {
	e := env.Normalized()
	return stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
}

// RefuseStale delegates to stateutil.RefuseStale to refuse when origin/main's compaction map differs from local.
func RefuseStale(ctx context.Context, env guardutil.Env) error {
	e := env.Normalized()
	pub := Publishing(ctx, e)
	return stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, pub)
}

// PublishCommit delegates to stateutil.PublishCommit: publish.Commit with env threaded and a live poke when pushed.
func PublishCommit(ctx context.Context, env guardutil.Env, build publish.BuildFunc, message func() string, opts publish.Options) (publish.Result, error) {
	return stateutil.PublishCommit(ctx, env, build, message, opts)
}

// MoveOnOrigin delegates to stateutil.MoveOnOriginGuarded: whole-directory moves of ids to state to on origin/main,
// check.sh paths rewritten, under the caller's publish guard.
func MoveOnOrigin(
	ctx context.Context,
	env guardutil.Env,
	ids []string,
	to store.State,
	statusVal string,
	message string,
	verify func(id, st string) string,
	whole func(snap publish.Snapshot) string,
	edits map[string]map[string]string,
	guard publish.GuardOptions,
) (publish.Result, error) {
	return stateutil.MoveOnOriginGuarded(ctx, env, ids, to, statusVal, message, verify, whole, edits, guard)
}

// MergeOrigin delegates to stateutil.MergeOrigin to merge origin/main uniting provenance.md records.
func MergeOrigin(ctx context.Context, env guardutil.Env) error {
	e := env.Normalized()
	return stateutil.MergeOrigin(ctx, e.RepoRoot, e.Environ)
}

func itemPathWithRetired(p string) (id, rel string, ok bool) {
	id, rel, _, ok = publish.ItemPath(p)
	if ok {
		return id, rel, true
	}
	if strings.Contains(p, "/rafts/retired/") {
		plain := strings.Replace(p, "/rafts/retired/", "/rafts/", 1)
		id, rel, _, ok = publish.ItemPath(plain)
		if ok {
			return id, rel, true
		}
	}
	return "", "", false
}

func recordIDOfPath(p string) string {
	id, rel, ok := itemPathWithRetired(p)
	if ok && rel == "provenance.md" {
		return id
	}
	return ""
}

func filterRecordPaths(paths []string) []string {
	out := make([]string, 0)
	for _, p := range paths {
		if recordIDOfPath(p) != "" {
			out = append(out, p)
		}
	}
	return out
}

// SettleRebaseStop settles a git rebase stop when every unmerged path is a provenance.md item record.
func SettleRebaseStop(ctx context.Context, env guardutil.Env) (bool, string) {
	e := env.Normalized()
	gitLines := func(args ...string) []string {
		out, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, args...)
		lines := make([]string, 0)
		for _, line := range strings.Split(out, "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
		return lines
	}
	unmergedIDs := make([]string, 0)
	for _, line := range gitLines("ls-files", "-u") {
		m := unmergedRebaseLineRe.FindStringSubmatch(line)
		p := ""
		if m != nil {
			p = m[1]
		}
		id := ""
		if p != "" {
			id = recordIDOfPath(p)
		}
		if p == "" || id == "" {
			shown := p
			if shown == "" {
				shown = line
			}
			return false, fmt.Sprintf("%s is not an item record", shown)
		}
		if !slices.Contains(unmergedIDs, id) {
			unmergedIDs = append(unmergedIDs, id)
		}
	}
	if len(unmergedIDs) == 0 {
		return false, "no conflict is left to settle"
	}
	if _, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "-q", "--verify", "REBASE_HEAD"); err != nil || code != 0 {
		return false, "no REBASE_HEAD in rebase stop"
	}
	if _, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "-q", "--verify", "REBASE_HEAD^"); err != nil || code != 0 {
		return false, "no REBASE_HEAD^ in rebase stop"
	}

	oursChanged, theirsChanged := false, false
	for _, p := range gitLines("diff", "--name-only", "--no-renames", "REBASE_HEAD^", "REBASE_HEAD") {
		if recordIDOfPath(p) != "" {
			oursChanged = true
			break
		}
	}
	for _, p := range gitLines("diff", "--name-only", "--no-renames", "REBASE_HEAD^", "HEAD") {
		if recordIDOfPath(p) != "" {
			theirsChanged = true
			break
		}
	}
	mapAt := func(commit string) string {
		shown, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", commit+":"+guardutil.MapFile)
		if err == nil && code == 0 {
			return shown
		}
		return ""
	}
	if crossing := stateutil.ProvenanceCompactionProblem(mapAt("REBASE_HEAD^"), mapAt("REBASE_HEAD"), mapAt("HEAD"), oursChanged, theirsChanged); crossing != "" {
		return false, crossing
	}

	settleIDs := make([]string, 0)
	for _, p := range gitLines("diff", "--name-only", "--no-renames", "REBASE_HEAD^", "REBASE_HEAD") {
		if id := recordIDOfPath(p); id != "" && !slices.Contains(settleIDs, id) {
			settleIDs = append(settleIDs, id)
		}
	}
	for _, id := range unmergedIDs {
		if !slices.Contains(settleIDs, id) {
			settleIDs = append(settleIDs, id)
		}
	}

	trees := []string{"REBASE_HEAD", "HEAD", "REBASE_HEAD^"}
	lists := make(map[string][]string, len(trees))
	for _, tree := range trees {
		lists[tree] = filterRecordPaths(gitLines("ls-tree", "-r", "--name-only", tree))
	}
	recordAt := func(tree, id string) (string, bool, string) {
		p, why := stateutil.ProvenanceLocate(lists[tree], id)
		if why != "" {
			return "", false, why
		}
		if p == "" {
			return "", false, ""
		}
		shown, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", tree+":"+p)
		return shown, true, ""
	}

	index := gitLines("ls-files")
	type planRec struct {
		id     string
		action string
		text   string
		folder string
	}
	plans := make([]planRec, 0, len(settleIDs))
	for _, id := range settleIDs {
		own, hasOwn, ownWhy := recordAt("REBASE_HEAD", id)
		if ownWhy != "" {
			return false, ownWhy
		}
		their, hasTheir, theirWhy := recordAt("HEAD", id)
		if theirWhy != "" {
			return false, theirWhy
		}
		common, hasCommon, commonWhy := recordAt("REBASE_HEAD^", id)
		if commonWhy != "" {
			return false, commonWhy
		}
		action, text, problem := stateutil.ProvenanceSettle(common, hasCommon, own, hasOwn, their, hasTheir, true)
		if action == "" {
			return false, fmt.Sprintf("%s: %s", id, problem)
		}
		folder := ""
		if action == "write" {
			suffix := "/" + id + "/" + id + ".md"
			seenFolder := make(map[string]bool)
			for _, p := range index {
				if !strings.HasSuffix(p, suffix) {
					continue
				}
				_, rel, ok := itemPathWithRetired(p)
				if !ok || rel != id+".md" {
					continue
				}
				found := p[:len(p)-len("/"+id+".md")]
				if !seenFolder[found] {
					seenFolder[found] = true
					if folder != "" {
						return false, fmt.Sprintf("%s has its document in two places", id)
					}
					folder = found
				}
			}
			if folder == "" {
				return false, fmt.Sprintf("%s: the merge has no document for its record (the item was removed or its id changed: ./zn remap after a compaction, a merge by hand after a renumber)", id)
			}
		}
		plans = append(plans, planRec{id: id, action: action, text: text, folder: folder})
	}

	type writeOp struct {
		dest string
		blob string
	}
	writes := make([]writeOp, 0)
	removals := make([]string, 0)
	seenRemoval := make(map[string]bool)
	allIndexPaths := make([]string, 0)
	seenIndex := make(map[string]bool)
	for _, line := range gitLines("ls-files", "-s") {
		if m := unmergedRebaseLineRe.FindStringSubmatch(line); m != nil && !seenIndex[m[1]] {
			seenIndex[m[1]] = true
			allIndexPaths = append(allIndexPaths, m[1])
		}
	}
	for _, plan := range plans {
		dest := ""
		if plan.action == "write" {
			dest = plan.folder + "/provenance.md"
			blob, herr := gitx.HashObjectEnv(ctx, e.RepoRoot, e.Environ, []byte(plan.text))
			if herr != nil {
				return false, herr.Error()
			}
			writes = append(writes, writeOp{dest: dest, blob: blob})
		}
		if plan.action == "write" || plan.action == "remove" {
			for _, p := range allIndexPaths {
				if p != dest && recordIDOfPath(p) == plan.id && !seenRemoval[p] {
					seenRemoval[p] = true
					removals = append(removals, p)
				}
			}
		}
	}
	for _, p := range removals {
		if _, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rm", "-q", "-f", "--ignore-unmatch", "--", p); err != nil || code != 0 {
			return false, strings.TrimSpace(stderr)
		}
	}
	for _, w := range writes {
		if _, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "update-index", "--add", "--cacheinfo", "100644,"+w.blob+","+w.dest); err != nil || code != 0 {
			return false, strings.TrimSpace(stderr)
		}
		if _, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "checkout-index", "-f", "--", w.dest); err != nil || code != 0 {
			return false, strings.TrimSpace(stderr)
		}
	}
	if len(gitLines("ls-files", "-u")) > 0 {
		return false, "a conflict is left after the records were settled"
	}
	return true, ""
}

// TreeFolderFiles delegates to stateutil.TreeFolderFiles to collect relative-path -> text under dir.
func TreeFolderFiles(snap publish.Snapshot, dir string) map[string]string {
	return stateutil.TreeFolderFiles(snap.Paths, snap.Read, dir)
}

// OriginTree delegates to stateutil.OriginTree to list files under origin/main's registered project roots.
func OriginTree(ctx context.Context, env guardutil.Env) (bool, []string) {
	e := env.Normalized()
	paths, ok := stateutil.OriginTree(ctx, e.RepoRoot, e.Environ)
	return ok, paths
}

// IDsOf delegates to stateutil.IDsOf to extract item IDs of kind from paths.
func IDsOf(paths []string, kind store.Kind) []string {
	return stateutil.IDsOf(paths, kind)
}

// ReserveID delegates to stateutil.ReserveID to allocate the next free ID and optional counter change.
func ReserveID(space string, used []string, read func(string) (string, bool, error), counter string) (int, *publish.Change, error) {
	n, _, ch, err := stateutil.ReserveID(space, used, read, counter)
	return n, ch, err
}
