package idutil

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

var designReviewRe = regexp.MustCompile(`^design-review-\d+\.md$`)

const reworkFile = "rework.md"

// folders gives the folder of each item under root.
func folders(root string, reg projects.Registry) map[string]string {
	out := make(map[string]string)
	for _, f := range query.ScanItems(root, reg) {
		out[f.ID] = f.Path
	}
	return out
}

// contractOf gives the tracked files of the issue id at dir, and the contract and design-rework parts they make: nil when they make none.
func contractOf(ctx context.Context, root string, env []string, reg projects.Registry, id, dir string) (files, parts, designParts map[string]string, err error) {
	if files, err = stateutil.GitFolderFiles(ctx, root, env, dir, true); err != nil {
		return nil, nil, nil, err
	}
	var promoted map[string]string
	if itemRoot, _, ok := projects.RootOf(dir, reg.Roots()); ok {
		if promoted, err = stateutil.GitFolderFiles(ctx, root, env, reg.PromotedDir(itemRoot, id), true); err != nil {
			return nil, nil, nil, err
		}
	}
	parts, perr := query.PartsOf(id, files, promoted)
	if perr != nil {
		return files, nil, nil, nil // no contract, so no record of one to keep
	}
	designParts, _ = query.DesignReworkPartsOf(id, files, promoted)
	return files, parts, designParts, nil
}

type reworkHashes struct{ contract, design string }

type groupedRecord struct{ raft, id, hash string }

type designRecordKeep struct {
	id      string
	oldHash string
	reviews []string
}

func hasDesignReviewFile(absDir string) bool {
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && designReviewRe.MatchString(e.Name()) {
			return true
		}
	}
	return false
}

// KeepRecords runs rewrite, which gives items new ids by idMap and changes nothing else, and records again what hashes the rewritten
// texts: each approval that held, each rework that rejected the contract as it stood, and each `grouped:` entry that matched its
// member, in the raft's document and in the coherence reviews that quote it. A record that did not match before still does not.
func KeepRecords(ctx context.Context, root string, env []string, idMap map[string]string, rewrite func() error) error {
	reg, err := projects.Load(root)
	if err != nil {
		return err
	}
	approved := make(map[string]string)       // issue -> how its approval stood
	reworked := make(map[string]reworkHashes) // issue -> pre-rewrite 3-section and 5-section hashes
	var keptRecords []designRecordKeep
	var kept []groupedRecord
	before := folders(root, reg)
	for _, id := range guardutil.SortedKeys(before) {
		dir := before[id]
		if store.IsIssueID(id) {
			if hasDesignReviewFile(filepath.Join(root, filepath.FromSlash(dir))) {
				wtFiles, werr := stateutil.GitFolderFiles(ctx, root, env, dir, false)
				if werr != nil {
					return werr
				}
				oldRec := stateutil.DesignRecord(id, wtFiles)
				var matching []string
				for name, text := range wtFiles {
					if strings.Contains(name, "/") || !designReviewRe.MatchString(name) {
						continue
					}
					if _, quoted, prob := trackerfmt.RoundLines(text); prob == "" && quoted == oldRec {
						matching = append(matching, name)
					}
				}
				if len(matching) > 0 {
					keptRecords = append(keptRecords, designRecordKeep{id: id, oldHash: oldRec, reviews: matching})
				}
			}
			files, parts, designParts, err := contractOf(ctx, root, env, reg, id, dir)
			if err != nil {
				return err
			}
			if parts == nil {
				continue
			}
			if text, ok := files[query.ApprovalFile]; ok {
				if standing := query.ApprovalStanding(text, parts); standing != query.ApprovalStale {
					approved[id] = standing
				}
			}
			if _, ok := files[reworkFile]; ok {
				dh := ""
				if designParts != nil {
					dh = query.HashContract(designParts)
				}
				reworked[id] = reworkHashes{contract: query.HashContract(parts), design: dh}
			}
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dir), id+".md"))
		if err != nil {
			continue // a raft with no document has no grouped: to keep; the audit names it
		}
		members, _ := stateutil.ParseGrouped(cli.LenientFront(string(raw))["grouped"])
		for _, member := range guardutil.SortedKeys(members) {
			memberDir, ok := before[member]
			if !ok {
				continue
			}
			files, err := stateutil.GitFolderFiles(ctx, root, env, memberDir, true)
			if err != nil {
				return err
			}
			if stateutil.RecordHash(member, files) == members[member] {
				kept = append(kept, groupedRecord{raft: id, id: member, hash: members[member]})
			}
		}
	}

	if err := rewrite(); err != nil {
		return err
	}

	after := folders(root, reg)
	now := func(id string) string {
		if to, ok := idMap[id]; ok {
			return to
		}
		return id
	}
	// rewriteRecord gives the file name of the issue id again, as change makes it from its contract's parts now
	rewriteRecord := func(id, name string, change func(text string, parts, designParts map[string]string) (string, bool)) error {
		dir, ok := after[now(id)]
		if !ok {
			return nil
		}
		_, parts, designParts, err := contractOf(ctx, root, env, reg, now(id), dir)
		if err != nil || parts == nil {
			return err
		}
		return rewriteFile(filepath.Join(root, filepath.FromSlash(dir), name), func(text string) string {
			if out, ok := change(text, parts, designParts); ok {
				return out
			}
			return text
		})
	}
	for _, id := range guardutil.SortedKeys(approved) {
		err := rewriteRecord(id, query.ApprovalFile, func(text string, parts, _ map[string]string) (string, bool) {
			out, err := query.ResealApproval(text, parts, approved[id])
			return out, err == nil
		})
		if err != nil {
			return err
		}
	}
	for _, id := range guardutil.SortedKeys(reworked) {
		err := rewriteRecord(id, reworkFile, func(text string, parts, designParts map[string]string) (string, bool) {
			newDesign := ""
			if designParts != nil {
				newDesign = query.HashContract(designParts)
			}
			return stateutil.ResealRework(text, reworked[id].contract, query.HashContract(parts), reworked[id].design, newDesign)
		})
		if err != nil {
			return err
		}
	}
	for _, k := range keptRecords {
		newID := now(k.id)
		dir := after[newID]
		if dir == "" {
			continue
		}
		wtFiles, werr := stateutil.GitFolderFiles(ctx, root, env, dir, false)
		if werr != nil {
			return werr
		}
		newRec := stateutil.DesignRecord(newID, wtFiles)
		for _, revName := range k.reviews {
			err := rewriteFile(filepath.Join(root, filepath.FromSlash(dir), revName), func(text string) string {
				if out, changed := trackerfmt.RewriteDesignRecord(text, k.oldHash, newRec); changed {
					return out
				}
				return text
			})
			if err != nil {
				return err
			}
		}
	}
	for _, k := range kept {
		raftDir, memberDir := after[now(k.raft)], after[now(k.id)]
		if raftDir == "" || memberDir == "" {
			continue
		}
		files, err := stateutil.GitFolderFiles(ctx, root, env, memberDir, true)
		if err != nil {
			return err
		}
		was := now(k.id) + "@" + k.hash
		is := now(k.id) + "@" + stateutil.RecordHash(now(k.id), files)
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(raftDir)))
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.Name() != now(k.raft)+".md" && !designReviewRe.MatchString(e.Name()) {
				continue
			}
			err := rewriteFile(filepath.Join(root, filepath.FromSlash(raftDir), e.Name()), func(text string) string {
				return strings.ReplaceAll(text, was, is)
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}
