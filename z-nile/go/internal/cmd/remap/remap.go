// Package remap is `./zn remap`: a branch that was in flight during a compaction takes the new ids and merges origin/main.
package remap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"znile/internal/cmd/audit"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/idutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/store"
	"znile/internal/tmp"
)

// Deps is what remap asks of other packages: nothing.
type Deps struct{}

const remapSubject = "tracker: remap ids"

var treeRe = regexp.MustCompile(`^[0-9a-fA-F]+`)

// Run gives the branch's items the numbers of origin/main's compaction map, and those the map does not know new ones from origin's
// counter, commits that, and merges origin/main.
func Run(ctx context.Context, env guardutil.Env, _ []string, _ Deps) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	ctx, cancel := context.WithTimeout(ctx, idutil.Limit)
	defer cancel()
	if err := run(ctx, e); err != nil {
		return stateutil.WriteErr(e.Stderr, "remap", err)
	}
	return 0
}

func run(ctx context.Context, env guardutil.Env) error {
	root, environ := env.RepoRoot, env.Environ
	git := func(args ...string) (string, error) { return idutil.Git(ctx, root, environ, args...) }
	if err := cli.RefuseInMainCheckout(ctx, root, environ, "remap", "", ""); err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if err := idutil.RefuseDirty(ctx, root, environ, "remap"); err != nil {
		return err
	}
	if _, err := git("fetch", "-q", "origin", "main"); err != nil {
		return err
	}
	theirs, _, code, err := cli.GitRun(ctx, root, environ, "show", "origin/main:"+guardutil.MapFile)
	if err != nil && code < 0 {
		return err
	}
	if code != 0 {
		return stateutil.CLIFailf("remap: origin/main has no %s: nothing was compacted", guardutil.MapFile)
	}
	if mine, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(guardutil.MapFile))); err == nil && string(mine) == theirs {
		return stateutil.CLIFail("remap: this branch already has origin/main's compaction")
	}
	// a remap whose merge conflicted kept its commit but has no map yet: its ids are the new ones, and a second remap would number
	// them again
	fork, err := git("merge-base", "HEAD", "origin/main")
	if err != nil {
		return err
	}
	since, err := git("log", "--format=%s", fork+"..HEAD")
	if err != nil {
		return err
	}
	if slices.Contains(strings.Split(since, "\n"), remapSubject) {
		return stateutil.CLIFail("remap: this branch already ran remap; finish it with git merge origin/main and resolve by hand")
	}
	idMap, ok := guardutil.ParseMap(theirs)
	if !ok {
		return stateutil.CLIFailf("remap: origin/main's %s does not parse", guardutil.MapFile)
	}

	reg, err := projects.Load(root)
	if err != nil {
		return err
	}
	found := query.ScanItems(root, reg)
	if err := numberOwn(ctx, env, idMap, found); err != nil {
		return err
	}
	err = idutil.KeepRecords(ctx, root, environ, idMap, func() error { return idutil.Apply(ctx, root, environ, idMap, found) })
	if err != nil {
		return err
	}
	if problems := audit.RunAudit(ctx, root, environ); audit.CountErrors(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(env.Stderr, audit.Format(p))
		}
		if _, err := git("reset", "--quiet", "--hard", "HEAD"); err != nil {
			return err
		}
		return stateutil.CLIFail("remap: the remapped tree fails the audit (above); nothing was committed")
	}
	if err := idutil.CommitAll(ctx, root, environ, remapSubject); err != nil {
		return err
	}
	if err := merge(ctx, env, idMap); err != nil {
		return err
	}
	var lines []string
	for _, f := range found {
		if idMap[f.ID] != f.ID {
			lines = append(lines, f.ID+" -> "+idMap[f.ID])
		}
	}
	sort.Strings(lines)
	fmt.Fprintln(env.Stdout, strings.Join(lines, "\n"))
	return nil
}

// numberOwn adds to idMap the branch's own items, which origin/main's compaction never saw: in the order of their numbers they take the
// next ones of origin's counter, which one publish raises past the last of them. Only origin's ids count as used: the branch's are in
// the old numbering.
func numberOwn(ctx context.Context, env guardutil.Env, idMap map[string]string, found []query.ScannedItem) error {
	root, environ := env.RepoRoot, env.Environ
	var own []string
	for _, f := range found {
		if idMap[f.ID] == "" && !slices.Contains(own, f.ID) {
			own = append(own, f.ID)
		}
	}
	if len(own) == 0 {
		return nil
	}
	order := idutil.Plan(own)
	slices.SortFunc(own, func(a, b string) int { return strings.Compare(order[a], order[b]) })
	// the numbers follow the counter each build of the publish reads, so a retry gives them again
	number := func(c guardutil.Counter, paths []string) guardutil.Counter {
		used := append(stateutil.IDsOf(paths, store.KindIssue), stateutil.IDsOf(paths, store.KindRaft)...)
		next := map[string]int{"issue": stateutil.NextFreeID("issue", c, used), "raft": stateutil.NextFreeID("raft", c, used)}
		for _, id := range own {
			space, _ := guardutil.SpaceOf(id)
			idMap[id] = store.FormatID(id[:1], next[space])
			next[space]++
		}
		return guardutil.Counter{Issue: next["issue"], Raft: next["raft"]}
	}

	if stateutil.Publishing(ctx, root, environ, env.Stderr) {
		build := func(snap publish.Snapshot) ([]publish.Change, error) {
			text, there, err := snap.Read(snap.Counter)
			if err != nil {
				return nil, err
			}
			c, ok := guardutil.ParseCounter(text)
			if !there || !ok {
				return nil, fmt.Errorf("origin/main has no usable %s", snap.Counter)
			}
			phrase, err := stateutil.CryptoPhrase()
			if err != nil {
				return nil, err
			}
			return []publish.Change{{Path: snap.Counter, Content: stateutil.FormatCounter(number(c, snap.Paths), phrase)}}, nil
		}
		message := func() string { return "tracker: reserve numbers for a remap" }
		if _, err := stateutil.PublishCommit(ctx, env, build, message, publish.Options{Guard: stateutil.GuardOptions(nil), Env: environ}); err != nil {
			return stateutil.CLIFailf("remap: could not reserve numbers on origin/main: %s", err)
		}
		return nil
	}
	paths, _ := stateutil.OriginTree(ctx, root, environ)
	for _, counter := range append([]string{guardutil.CounterFile}, guardutil.LegacyCounters...) {
		text, _, code, err := cli.GitRun(ctx, root, environ, "show", "origin/main:"+counter)
		if err != nil || code != 0 {
			continue
		}
		if c, ok := guardutil.ParseCounter(text); ok {
			number(c, paths)
			return nil
		}
	}
	return stateutil.CLIFailf("remap: origin/main has no usable %s", guardutil.CounterFile)
}

// merge commits the merge of origin/main against the merge base with the same map applied: every path then matches on all three sides,
// and git never has to guess a rename, which it pairs wrongly between documents that read alike.
func merge(ctx context.Context, env guardutil.Env, idMap map[string]string) error {
	root, environ := env.RepoRoot, env.Environ
	git := func(args ...string) (string, error) { return idutil.Git(ctx, root, environ, args...) }
	base, err := remappedBase(ctx, env, idMap)
	if err != nil {
		return stateutil.CLIFailf(
			"remap committed, but the remapped merge base could not be built (%s): git merge origin/main and resolve by hand", err)
	}
	out, _, code, err := cli.GitRun(ctx, root, environ, "merge-tree", "--merge-base="+base, "HEAD", "origin/main")
	if err != nil && code < 0 { // it exits 1 on a conflict, which may be one of records only
		return err
	}
	tree := ""
	if wrote := treeRe.FindString(out); wrote != "" {
		if tree, err = stateutil.SettleRemapRecords(ctx, root, environ, out, wrote, base); err != nil {
			out += err.Error() + "\n"
			tree = ""
		}
	}
	if tree == "" {
		return stateutil.CLIFailf("remap committed, but merging origin/main conflicts: git merge origin/main and resolve "+
			"(a provenance.md both sides appended: keep the common rows, then origin/main's new rows, then yours)\n%s", out)
	}
	commit, err := git("commit-tree", tree, "-p", "HEAD", "-p", "origin/main", "-m", "Merge origin/main after remap")
	if err != nil {
		return err
	}
	_, err = git("merge", "--quiet", "--ff-only", commit)
	return err
}

// remappedBase gives the commit of the merge base of HEAD and origin/main with idMap applied, wrapping the remapped
// tree. It is made in a worktree of its own that is gone afterwards. That stands in a fresh temporary folder, never
// at a fixed name under .cache, where a link could send git elsewhere.
func remappedBase(ctx context.Context, env guardutil.Env, idMap map[string]string) (commit string, err error) {
	root, environ := env.RepoRoot, env.Environ
	fork, err := idutil.Git(ctx, root, environ, "merge-base", "HEAD", "origin/main")
	if err != nil {
		return "", err
	}
	tmpRoot, err := tmp.Place("", cli.EnvLookup(environ, "TMPDIR"), root, root)
	if err != nil {
		return "", err
	}
	dir, err := tmp.New(tmpRoot, "tracker-remap-base", "", tmp.RealProbes())
	if err != nil {
		return "", err
	}
	scratch := filepath.Join(dir, "base")
	defer func() {
		// even when the command was cut off: a worktree left behind stays in the list of the person's repository
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		_, _ = idutil.Git(clean, root, environ, "worktree", "remove", "--force", scratch) // it may never have been added
		rmErr := os.RemoveAll(dir)
		_, pruneErr := idutil.Git(clean, root, environ, "worktree", "prune")
		if left := errors.Join(rmErr, pruneErr); left != nil {
			fmt.Fprintf(env.Stderr, "warning: the scratch worktree %s was not removed (%s)\n", scratch, left)
		}
	}()
	in := func(args ...string) (string, error) { return idutil.Git(ctx, scratch, environ, args...) }
	if _, err := idutil.Git(ctx, root, environ, "worktree", "add", "-q", "--detach", scratch, fork); err != nil {
		return "", err
	}
	reg, err := projects.Load(scratch)
	if err != nil {
		return "", err
	}
	found := query.ScanItems(scratch, reg)
	err = idutil.KeepRecords(ctx, scratch, environ, idMap, func() error { return idutil.Apply(ctx, scratch, environ, idMap, found) })
	if err != nil {
		return "", err
	}
	if _, err := in("add", "-A"); err != nil {
		return "", err
	}
	tree, err := in("write-tree")
	if err != nil {
		return "", err
	}
	// --merge-base takes a commit. write-tree yields the remapped tree; wrapping it keeps a git that
	// rejects a tree there (2.43: "is a tree, not a commit") and one that accepted the tree on the same base.
	return in("commit-tree", tree, "-p", fork, "-m", "remapped merge base")
}
