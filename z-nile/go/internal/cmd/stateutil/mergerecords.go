package stateutil

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/publish"
)

const handMergeAdvice = "merge by hand: git merge origin/main, resolve every conflict except provenance.md (leave the records to the engine), git add the files, then run ./zn sync again: it finishes that merge, uniting the records"

var unmergedLineRe = regexp.MustCompile(`^\d+ [0-9a-fA-F]+ \d\t(.+)$`)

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

// IsRecordPath reports whether p is an item's provenance.md record path.
func IsRecordPath(p string) bool {
	return recordIDOf(p) != ""
}

func recordIDOf(p string) string {
	id, rel, ok := itemPathWithRetired(p)
	if ok && rel == "provenance.md" {
		return id
	}
	return ""
}

func recordPaths(paths []string) []string {
	out := make([]string, 0)
	for _, p := range paths {
		if recordIDOf(p) != "" {
			out = append(out, p)
		}
	}
	return out
}

func gitLinesIn(ctx context.Context, dir string, env []string, args ...string) []string {
	stdout, _, _, _ := cli.GitRun(ctx, dir, env, args...)
	out := make([]string, 0)
	for _, line := range strings.Split(stdout, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func changedRecordIDs(ctx context.Context, dir string, env []string, base, ours, theirs string) (ids []string, oursChanged, theirsChanged bool) {
	seen := make(map[string]bool)
	for idx, side := range []string{ours, theirs} {
		for _, p := range gitLinesIn(ctx, dir, env, "diff", "--name-only", "--no-renames", base, side) {
			id := recordIDOf(p)
			if id == "" {
				continue
			}
			if idx == 0 {
				oursChanged = true
			} else {
				theirsChanged = true
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids, oursChanged, theirsChanged
}

type plannedRecord struct {
	id     string
	action string
	text   string
	folder string
}

func planRecords(ctx context.Context, dir string, env []string, ids []string, ours, theirs, base string, merged []string, replay bool) ([]plannedRecord, string) {
	trees := []string{ours, theirs, base}
	lists := make(map[string][]string, len(trees))
	for _, tree := range trees {
		if _, exists := lists[tree]; !exists {
			lists[tree] = recordPaths(gitLinesIn(ctx, dir, env, "ls-tree", "-r", "--name-only", tree))
		}
	}
	recordAt := func(tree, id string) (string, bool, string) {
		p, why := ProvenanceLocate(lists[tree], id)
		if why != "" {
			return "", false, why
		}
		if p == "" {
			return "", false, ""
		}
		shown, _, _, _ := cli.GitRun(ctx, dir, env, "show", tree+":"+p)
		return shown, true, ""
	}
	plans := make([]plannedRecord, 0, len(ids))
	for _, id := range ids {
		own, hasOwn, ownWhy := recordAt(ours, id)
		if ownWhy != "" {
			return nil, ownWhy
		}
		their, hasTheir, theirWhy := recordAt(theirs, id)
		if theirWhy != "" {
			return nil, theirWhy
		}
		common, hasCommon, commonWhy := recordAt(base, id)
		if commonWhy != "" {
			return nil, commonWhy
		}
		action, text, problem := ProvenanceSettle(common, hasCommon, own, hasOwn, their, hasTheir, replay)
		if action == "" {
			return nil, fmt.Sprintf("%s: %s", id, problem)
		}
		folder := ""
		if action == "write" {
			suffix := "/" + id + "/" + id + ".md"
			seenFolder := make(map[string]bool)
			for _, p := range merged {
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
						return nil, fmt.Sprintf("%s has its document in two places", id)
					}
					folder = found
				}
			}
			if folder == "" {
				return nil, fmt.Sprintf("%s: the merge has no document for its record (the item was removed or its id changed: ./zn remap after a compaction, a merge by hand after a renumber)", id)
			}
		}
		plans = append(plans, plannedRecord{id: id, action: action, text: text, folder: folder})
	}
	return plans, ""
}

// MergeRef merges ref into dir while uniting provenance.md records by item ID, matching mergerecords.luau:mergeRef.
func MergeRef(ctx context.Context, dir string, env []string, ref string) (ok bool, why string, aborted bool) {
	inProgress := func(name string) bool {
		_, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "-q", "--verify", name)
		return err == nil && code == 0
	}
	targetOut, _, _, _ := cli.GitRun(ctx, dir, env, "rev-parse", "-q", "--verify", ref+"^{commit}")
	target := strings.TrimSpace(targetOut)
	gitDirOut, _, _, _ := cli.GitRun(ctx, dir, env, "rev-parse", "--absolute-git-dir")
	gitDir := strings.TrimSpace(gitDirOut)

	settleAndCommit := func(detail string, ours bool) (bool, string) {
		way := "git add the path to keep it as it is, or git checkout -- it to drop the edit (not git stash: it would discard your merge), then run ./zn sync again"
		outside := "resolve every conflict except provenance.md, git add the files, then run ./zn sync again: it finishes this merge, uniting the records"
		if ours {
			way = "commit or stash them first, then run ./zn sync again"
			outside = handMergeAdvice
		}
		abort := func(reason string) (bool, string) {
			if ours {
				_, _, _, _ = cli.GitRun(ctx, dir, env, "merge", "--abort")
			}
			return false, reason
		}

		unmerged := make(map[string]bool)
		unmergedIDs := make([]string, 0)
		for _, line := range gitLinesIn(ctx, dir, env, "ls-files", "-u") {
			m := unmergedLineRe.FindStringSubmatch(line)
			p := ""
			if m != nil {
				p = m[1]
			}
			id := ""
			if p != "" {
				id = recordIDOf(p)
			}
			if p == "" || id == "" {
				return abort(detail + "\n" + outside)
			}
			unmerged[p] = true
			if !slices.Contains(unmergedIDs, id) {
				unmergedIDs = append(unmergedIDs, id)
			}
		}

		baseOut, _, _, _ := cli.GitRun(ctx, dir, env, "merge-base", "HEAD", "MERGE_HEAD")
		base := strings.TrimSpace(baseOut)
		ids, oursChanged, theirsChanged := changedRecordIDs(ctx, dir, env, base, "HEAD", "MERGE_HEAD")
		for _, id := range unmergedIDs {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}

		if len(ids) > 0 {
			mapAt := func(commit string) string {
				shown, _, code, err := cli.GitRun(ctx, dir, env, "show", commit+":"+guardutil.MapFile)
				if err == nil && code == 0 {
					return shown
				}
				return ""
			}
			if crossing := ProvenanceCompactionProblem(mapAt(base), mapAt("HEAD"), mapAt("MERGE_HEAD"), oursChanged, theirsChanged); crossing != "" {
				return abort(crossing + "\n" + detail)
			}
			index := gitLinesIn(ctx, dir, env, "ls-files")
			plans, problem := planRecords(ctx, dir, env, ids, "HEAD", "MERGE_HEAD", base, index, false)
			if problem != "" {
				return abort(problem + "\n" + detail)
			}
			dirty := func(p string) bool {
				if unmerged[p] {
					return false
				}
				_, _, code, err := cli.GitRun(ctx, dir, env, "ls-files", "--error-unmatch", "--", p)
				if err != nil || code != 0 {
					return guardutil.IsFile(filepath.Join(dir, filepath.FromSlash(p)))
				}
				_, _, dcode, derr := cli.GitRun(ctx, dir, env, "diff", "--quiet", "--", p)
				return derr != nil || dcode != 0
			}

			type writeOp struct {
				dest string
				blob string
			}
			writes := make([]writeOp, 0)
			removals := make([]string, 0)
			indexRecords := recordPaths(index)

			for _, plan := range plans {
				dest := ""
				if plan.action == "write" {
					dest = plan.folder + "/provenance.md"
					blob, herr := gitx.HashObjectEnv(ctx, dir, env, []byte(plan.text))
					if herr != nil {
						return abort("the merge stopped on an error: " + herr.Error())
					}
					curOut, _, curCode, curErr := cli.GitRun(ctx, dir, env, "rev-parse", "-q", "--verify", ":"+dest)
					if !(curErr == nil && curCode == 0 && strings.TrimSpace(curOut) == blob) {
						if dirty(dest) {
							return abort(fmt.Sprintf("%s has uncommitted changes the merge would overwrite: %s\n%s", dest, way, detail))
						}
						writes = append(writes, writeOp{dest: dest, blob: blob})
					}
				}
				if plan.action != "keep" {
					for _, p := range indexRecords {
						if p != dest && recordIDOf(p) == plan.id {
							if dirty(p) {
								return abort(fmt.Sprintf("%s has uncommitted changes the merge would remove: %s\n%s", p, way, detail))
							}
							removals = append(removals, p)
						}
					}
				}
			}

			for _, w := range writes {
				if _, stderr, code, err := cli.GitRun(ctx, dir, env, "update-index", "--add", "--cacheinfo", "100644,"+w.blob+","+w.dest); err != nil || code != 0 {
					return abort("the merge stopped on an error: " + strings.TrimSpace(stderr))
				}
				if _, stderr, code, err := cli.GitRun(ctx, dir, env, "checkout-index", "-f", "--", w.dest); err != nil || code != 0 {
					return abort("the merge stopped on an error: " + strings.TrimSpace(stderr))
				}
			}
			for _, p := range removals {
				if _, stderr, code, err := cli.GitRun(ctx, dir, env, "rm", "-q", "-f", "--ignore-unmatch", "--", p); err != nil || code != 0 {
					return abort("the merge stopped on an error: " + strings.TrimSpace(stderr))
				}
			}
		}

		if len(gitLinesIn(ctx, dir, env, "ls-files", "-u")) > 0 {
			return abort(detail)
		}
		cOut, cErr, cCode, cRunErr := cli.GitRun(ctx, dir, env, "commit", "--no-edit", "-q")
		if cRunErr != nil || cCode != 0 {
			return abort(cErr + cOut)
		}
		return true, ""
	}

	finished := ""
	if inProgress("CHERRY_PICK_HEAD") ||
		inProgress("REVERT_HEAD") ||
		guardutil.IsDir(filepath.Join(gitDir, "rebase-merge")) ||
		guardutil.IsDir(filepath.Join(gitDir, "rebase-apply")) {
		return false, "a cherry-pick, a revert or a rebase is in progress (nothing was aborted): finish or abort it, then run this again", false
	}

	if inProgress("MERGE_HEAD") {
		headOut, _, _, _ := cli.GitRun(ctx, dir, env, "rev-parse", "MERGE_HEAD")
		head := strings.TrimSpace(headOut)
		_, _, ancCode, ancErr := cli.GitRun(ctx, dir, env, "merge-base", "--is-ancestor", head, target)
		if target == "" || ancErr != nil || ancCode != 0 {
			return false, "a merge of another branch is in progress (nothing was aborted): finish it (git merge --continue) or abort it (git merge --abort), then run this again", false
		}
		settled, reason := settleAndCommit("origin/main is being merged by hand: every conflict except provenance.md must be resolved and added first", false)
		if !settled {
			return false, reason, false
		}
		finished = "your merge was finished and committed; "
	}

	mOut, mErr, mCode, mRunErr := cli.GitRun(ctx, dir, env, "merge", "--no-commit", "--no-edit", ref)
	detail := mErr + mOut
	if !inProgress("MERGE_HEAD") {
		if mRunErr == nil && mCode == 0 {
			return true, "", false
		}
		return false, finished + detail, false
	}
	settled, reason := settleAndCommit(detail, true)
	if !settled {
		return false, finished + reason, true
	}
	return true, "", false
}

// SettleRemapRecords gives the tree `git merge-tree` wrote for remap with every item record settled by id over the remapped base,
// HEAD and origin/main, whether or not git reported a conflict there and wherever it paired the files. mergeTree is the command's
// output: the tree, a line per conflicted file, a blank line, messages. It is "" when a conflicted path is no record or a record
// cannot be settled: the merge stops. The tree is built in the index, which is then put back to HEAD; no file changes.
func SettleRemapRecords(ctx context.Context, dir string, env []string, mergeTree, tree, base string) (settled string, err error) {
	unmerged := make(map[string]bool)
	ids, _, _ := changedRecordIDs(ctx, dir, env, base, "HEAD", "origin/main")
	lines := strings.Split(mergeTree, "\n")
	for _, line := range lines[1:] {
		if line == "" {
			break
		}
		m := unmergedLineRe.FindStringSubmatch(line)
		if m == nil || recordIDOf(m[1]) == "" {
			return "", nil
		}
		id := recordIDOf(m[1])
		unmerged[id] = true
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return tree, nil
	}
	merged := gitLinesIn(ctx, dir, env, "ls-tree", "-r", "--name-only", tree)
	plans, problem := planRecords(ctx, dir, env, ids, "HEAD", "origin/main", base, merged, false)
	if problem != "" {
		return "", nil
	}
	for _, plan := range plans {
		if plan.action == "keep" && unmerged[plan.id] {
			return "", nil // git left a conflicted record that neither side changed: not ours to guess
		}
	}
	git := func(args ...string) (string, error) {
		out, stderr, code, err := cli.GitRun(ctx, dir, env, args...)
		if code > 0 {
			return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(stderr))
		}
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(out), nil
	}
	defer func() {
		if _, rerr := git("reset", "--quiet", "HEAD"); rerr != nil && err == nil {
			settled, err = "", rerr
		}
	}()
	if _, err := git("read-tree", tree); err != nil {
		return "", err
	}
	for _, plan := range plans {
		target := ""
		if plan.action == "write" {
			target = plan.folder + "/provenance.md"
			blob, err := gitx.HashObjectEnv(ctx, dir, env, []byte(plan.text))
			if err != nil {
				return "", err
			}
			if _, err := git("update-index", "--add", "--cacheinfo", "100644,"+blob+","+target); err != nil {
				return "", err
			}
		}
		if plan.action == "keep" {
			continue
		}
		for _, p := range recordPaths(merged) {
			if p != target && recordIDOf(p) == plan.id {
				if _, err := git("update-index", "--force-remove", "--", p); err != nil {
					return "", err
				}
			}
		}
	}
	return git("write-tree")
}
