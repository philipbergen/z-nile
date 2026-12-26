package audit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/store"
	"znile/internal/taste"
	"znile/internal/trackerfmt"
)

func preSplitDocFromGitAt(ctx context.Context, root string, env []string, roots []string, startRef, id string) (string, bool) {
	var paths []string
	for _, r := range roots {
		for _, st := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
			paths = append(paths, store.DirFor(store.KindIssue, st, id, r)+"/"+id+".md")
		}
	}
	logRef := ""
	if out, _, code, gerr := cli.GitRun(ctx, root, env, "rev-parse", "--verify", "--quiet", startRef+"^{commit}"); gerr == nil && code == 0 {
		logRef = strings.TrimSpace(out)
	}
	if logRef == "" {
		if mr := guardutil.MainRef(ctx, root, env); mr != "" {
			if out, _, code, gerr := cli.GitRun(ctx, root, env, "rev-parse", "--verify", "--quiet", mr+"^{commit}"); gerr == nil && code == 0 {
				logRef = strings.TrimSpace(out)
			}
		}
	}
	if logRef == "" {
		logRef = "HEAD"
	}
	logPaths := make([]string, len(paths))
	for i, p := range paths {
		logPaths[i] = ":(top)" + p
	}
	args := append([]string{"log", "--first-parent", "--format=%H", logRef, "--"}, logPaths...)
	out, _, code, err := cli.GitRun(ctx, root, env, args...)
	if err != nil || code != 0 {
		return "", false
	}
	for _, line := range strings.Split(out, "\n") {
		sha := strings.TrimSpace(line)
		if sha == "" {
			continue
		}
		for _, p := range paths {
			doc, _, sc, serr := cli.GitRun(ctx, root, env, "show", sha+":"+p)
			if serr != nil || sc != 0 {
				continue
			}
			_, hasSplit, perr := trackerfmt.ParseSplit(doc)
			if perr == nil && !hasSplit {
				return doc, true
			}
			break
		}
	}
	return "", false
}

func preSplitDocFromGit(ctx context.Context, root string, env []string, roots []string, id string) (string, bool) {
	var paths []string
	for _, r := range roots {
		for _, st := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
			paths = append(paths, store.DirFor(store.KindIssue, st, id, r)+"/"+id+".md")
		}
	}
	// If the working tree holds Split: and HEAD does not, HEAD is the pre-split baseline.
	for _, p := range paths {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			continue
		}
		_, hasSplit, perr := trackerfmt.ParseSplit(string(raw))
		if perr == nil && hasSplit {
			for _, hp := range paths {
				out, _, code, gerr := cli.GitRun(ctx, root, env, "show", "HEAD:"+hp)
				if gerr == nil && code == 0 {
					if _, headSplit, hperr := trackerfmt.ParseSplit(out); hperr == nil && !headSplit {
						return out, true
					}
					break
				}
			}
			break
		}
	}
	logPaths := make([]string, len(paths))
	for i, p := range paths {
		logPaths[i] = ":(top)" + p
	}
	args := append([]string{"log", "--first-parent", "--format=%H", "--"}, logPaths...)
	out, _, code, err := cli.GitRun(ctx, root, env, args...)
	if err != nil || code != 0 {
		return "", false
	}
	for _, line := range strings.Split(out, "\n") {
		sha := strings.TrimSpace(line)
		if sha == "" {
			continue
		}
		for _, p := range paths {
			doc, _, sc, serr := cli.GitRun(ctx, root, env, "show", sha+":"+p)
			if serr != nil || sc != 0 {
				continue
			}
			_, hasSplit, perr := trackerfmt.ParseSplit(doc)
			if perr == nil && !hasSplit {
				return doc, true
			}
			break
		}
	}
	return "", false
}

func auditSplits(t Tree, found []query.ScannedItem, readDoc func(relDoc string) (string, map[string]string, bool), add func(level, code, path, msg string)) {
	issuePaths := make(map[string]string)
	issueDocs := make(map[string]string)
	splitPeers := make(map[string][]string)
	splitBad := make(map[string]bool)

	for _, f := range found {
		if f.Kind != "issue" {
			continue
		}
		if _, exists := issuePaths[f.ID]; exists {
			continue
		}
		relDoc := f.Path + "/" + f.ID + ".md"
		txt, _, ok := readDoc(relDoc)
		if !ok {
			continue
		}
		issuePaths[f.ID] = f.Path
		issueDocs[f.ID] = txt
		peers, isSplit, err := trackerfmt.ParseSplit(txt)
		if err != nil {
			add("error", "split", f.Path, fmt.Sprintf("%s.md: invalid Split: line: %s", f.ID, err.Error()))
			splitBad[f.ID] = true
			continue
		}
		if !isSplit {
			continue
		}
		if slices.Contains(peers, f.ID) {
			add("error", "split", f.Path, fmt.Sprintf("%s.md: Split: line references itself (%s)", f.ID, f.ID))
			splitBad[f.ID] = true
			continue
		}
		splitPeers[f.ID] = peers
	}

	seenGroups := make(map[string]bool)
	splitIDs := make([]string, 0, len(splitPeers))
	for id := range splitPeers {
		splitIDs = append(splitIDs, id)
	}
	sort.Strings(splitIDs)

	for _, id := range splitIDs {
		peers := splitPeers[id]
		group := append([]string{id}, peers...)
		sort.Strings(group)

		symmetric := true
		for _, peer := range peers {
			peerPath, exists := issuePaths[peer]
			if !exists {
				add("error", "split", issuePaths[id], fmt.Sprintf("%s.md: Split: references missing issue %s", id, peer))
				symmetric = false
				continue
			}
			if splitBad[peer] {
				symmetric = false
				continue
			}
			otherPeers, ok := splitPeers[peer]
			if !ok {
				add("error", "split", peerPath, fmt.Sprintf("%s.md: Split: asymmetric (%s names %s, but %s has no Split: line)", peer, id, peer, peer))
				symmetric = false
				continue
			}
			want := make([]string, 0, len(group)-1)
			for _, g := range group {
				if g != peer {
					want = append(want, g)
				}
			}
			got := append([]string(nil), otherPeers...)
			sort.Strings(got)
			if !slices.Equal(want, got) {
				add("error", "split", peerPath, fmt.Sprintf("%s.md: Split: asymmetric (expected %s, got %s)", peer, strings.Join(want, ", "), strings.Join(got, ", ")))
				symmetric = false
			}
		}
		if !symmetric {
			continue
		}
		key := strings.Join(group, ",")
		if seenGroups[key] {
			continue
		}
		seenGroups[key] = true

		preDocs := make(map[string]string)
		if t.PreSplitDoc != nil {
			for _, gid := range group {
				if doc, ok := t.PreSplitDoc(gid); ok {
					preDocs[gid] = doc
				}
			}
		}
		if len(preDocs) == 0 {
			add("warning", "split-no-baseline", issuePaths[group[0]], fmt.Sprintf("split group %s: no pre-split document found in git history to check Solution sentences", strings.Join(group, ", ")))
			continue
		}
		curDocs := make(map[string]string, len(group))
		rulingsByID := make(map[string][]string, len(group))
		for _, gid := range group {
			curDocs[gid] = issueDocs[gid]
			docRel := issuePaths[gid] + "/" + gid + ".md"
			for _, r := range taste.ScanDoc(gid, docRel, issueDocs[gid]) {
				if r.Kind == "Scope decision" {
					rulingsByID[gid] = append(rulingsByID[gid], r.Text)
				}
			}
		}
		for _, prob := range trackerfmt.CheckSplitGroup(group, curDocs, preDocs, rulingsByID) {
			add("error", "split", issuePaths[group[0]], prob)
		}
	}
}

func auditMovedGuesses(t Tree, found []query.ScannedItem, add func(level, code, path, msg string)) {
	issuePaths := make(map[string]string)
	for _, f := range found {
		if f.Kind == "issue" {
			if _, exists := issuePaths[f.ID]; !exists {
				issuePaths[f.ID] = f.Path
			}
		}
	}
	parsedByID := make(map[string][]trackerfmt.Guess)
	errByID := make(map[string]string)

	for _, id := range sortedKeys(issuePaths) {
		rel := issuePaths[id] + "/" + trackerfmt.GuessesFile
		if !t.IsFile(rel) {
			continue
		}
		raw, ok := t.ReadFile(rel)
		if !ok {
			errByID[id] = "unreadable " + trackerfmt.GuessesFile
			add("error", "moved-guess", issuePaths[id], fmt.Sprintf("%s: unreadable %s", id, trackerfmt.GuessesFile))
			continue
		}
		gs, err := trackerfmt.ParseGuesses(string(raw))
		if err != nil {
			errByID[id] = err.Error()
			add("error", "moved-guess", issuePaths[id], fmt.Sprintf("%s: %s does not parse: %s", id, trackerfmt.GuessesFile, err.Error()))
			continue
		}
		parsedByID[id] = gs
	}

	for _, id := range sortedKeys(issuePaths) {
		gs, ok := parsedByID[id]
		if !ok {
			continue
		}
		for _, g := range gs {
			if g.MovedTo == "" {
				continue
			}
			target := g.MovedTo
			if target == id {
				add("error", "moved-guess", issuePaths[id], fmt.Sprintf("%s: %s moved to itself (%s)", id, g.ID, target))
				continue
			}
			if _, exists := issuePaths[target]; !exists {
				add("error", "moved-guess", issuePaths[id], fmt.Sprintf("%s: %s moved to missing issue %s", id, g.ID, target))
				continue
			}
			if perr, bad := errByID[target]; bad {
				add("error", "moved-guess", issuePaths[id], fmt.Sprintf("%s: %s moved to %s whose guesses.md does not parse: %s", id, g.ID, target, perr))
				continue
			}
			tgs, hasFile := parsedByID[target]
			if !hasFile {
				add("error", "moved-guess", issuePaths[id], fmt.Sprintf("%s: %s moved to %s, which has no guesses.md matching Open/Chose", id, g.ID, target))
				continue
			}
			matched := false
			for _, tg := range tgs {
				if tg.Open == g.Open && tg.Chose == g.Chose {
					matched = true
					break
				}
			}
			if !matched {
				add("error", "moved-guess", issuePaths[id], fmt.Sprintf("%s: %s moved to %s, which holds no guess matching Open %q and Chose %q", id, g.ID, target, g.Open, g.Chose))
			}
		}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
