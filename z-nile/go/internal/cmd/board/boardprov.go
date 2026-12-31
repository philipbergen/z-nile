package board

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/who"
	"znile/internal/projects"
	"znile/internal/workprofile"
)

// ProvEntry is one provenance entry of an item, the same `./zn who` prints for it.
type ProvEntry struct {
	When   string `json:"when"`
	Event  string `json:"event"`
	Actor  string `json:"actor"`
	Detail string `json:"detail"`
	Source string `json:"source"`
	At     *int64 `json:"at"`
}

// provItem is an item whose provenance is read: dir is its folder under the checkout, spend its ledger rows (a raft has none: its
// roll-up names no worker).
type provItem struct {
	id    string
	raft  bool
	dir   string
	spend []stateutil.SpendRef
}

// mainline is what the history of a checkout says of the items, read once for all of them.
type mainline struct {
	lives  map[string][]guardutil.Commit
	marks  map[string]stateutil.Mark
	people map[string]bool
	fronts map[string]stateutil.Front
}

// renamedIDs are the ids the maps of a compaction commit renamed; ok is false when one could not be read.
type renamedIDs struct {
	names map[string]bool
	ok    bool
}

// readMainline reads the life of every item from one first-parent log, as `who` reads the life of one.
func readMainline(ctx context.Context, dir string, env []string, items []provItem) (*mainline, error) {
	out := &mainline{lives: map[string][]guardutil.Commit{}, marks: map[string]stateutil.Mark{}}
	head := who.Head(ctx, dir, env)
	reg, err := projects.AtEnv(ctx, dir, env, head)
	if err != nil {
		return out, nil // a history with no registry holds no item to read
	}
	roots := reg.AllRoots()
	folders := []string{}
	for _, r := range roots {
		folders = append(folders, r+"/issues", r+"/rafts")
	}
	dirs := []string{}
	for _, item := range items {
		kind := "issues"
		if item.raft {
			kind = "rafts"
		}
		dirs = append(dirs, guardutil.Dirs(kind, item.id, roots)...)
	}
	log, stderr, code, err := cli.GitRun(ctx, dir, env, guardutil.LogArgs(head, folders, true)...)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("git log failed (%d): %s", code, strings.TrimSpace(stderr))
	}
	commits := guardutil.ParseLog(log, dirs, who.Want)
	if err := who.SideTrailers(ctx, dir, env, commits, true); err != nil {
		return nil, err
	}
	cuts, cutFiles := guardutil.CutFiles(ctx, dir, env, head)
	docSpecSet := make(map[string]bool, len(commits))
	specs := []string{}
	for _, c := range commits {
		if key := c.SHA + ":" + c.Path; c.Doc && c.Status != "D" && path.Base(c.Path) != "provenance.md" {
			docSpecSet[key] = true
			specs = append(specs, key)
		}
	}
	cutSpecSet := make(map[string]bool, len(cutFiles))
	for sha, maps := range cutFiles {
		for _, m := range maps {
			key := sha + ":" + m
			cutSpecSet[key] = true
			specs = append(specs, key)
		}
	}
	slices.Sort(specs)
	cutBlobs := make(map[string]string, len(cutSpecSet))
	allFronts := make(map[string]stateutil.Front, len(docSpecSet))
	if err := guardutil.StreamBlobs(ctx, dir, env, slices.Compact(specs), func(spec string, data []byte) {
		if cutSpecSet[spec] {
			cutBlobs[spec] = string(data)
		}
		if docSpecSet[spec] {
			allFronts[spec] = who.FrontOfBytes(data)
		}
	}); err != nil {
		return nil, err
	}
	renamed := make(map[string]renamedIDs, len(cutFiles))
	for sha, maps := range cutFiles {
		texts := []string{}
		for _, m := range maps {
			if body, ok := cutBlobs[sha+":"+m]; ok {
				texts = append(texts, body)
			}
		}
		r := renamedIDs{}
		if len(maps) > 0 && len(texts) == len(maps) {
			r.names, r.ok = guardutil.Renamed(texts)
		}
		renamed[sha] = r
	}
	byID := make(map[string][]guardutil.Commit)
	for _, c := range commits {
		id := path.Base(path.Dir(c.Path))
		byID[id] = append(byID[id], c)
	}
	fronts := make(map[string]stateutil.Front)
	for _, item := range items {
		life, notes := guardutil.LifeOf(byID[item.id], item.id, cuts, who.Want, func(sha string) bool {
			r, ok := renamed[sha]
			return ok && guardutil.Resets(r.names, r.ok, item.id)
		})
		if len(life) > 0 {
			out.lives[item.id] = life
			out.marks[item.id] = who.Mark(notes, guardutil.Ambiguous(life))
			for _, c := range life {
				key := c.SHA + ":" + c.Path
				if fm, ok := allFronts[key]; ok {
					fronts[key] = fm
				}
			}
		}
	}
	out.fronts = fronts
	out.people = who.People(ctx, dir, env, head)
	return out, nil
}

// readProvenance returns the entries of every item that has any, by id, and what could not be read. dir is the checkout; withHistory
// is false for a tree with no git of its own, where only the stored rows count. An item whose provenance.md does not parse has no
// entries and is named in problems.
func readProvenance(ctx context.Context, dir string, env []string, items []provItem, withHistory bool) (entries map[string][]ProvEntry, problems []string) {
	read := &mainline{}
	if withHistory {
		got, err := readMainline(ctx, dir, env, items)
		if err != nil {
			problems = append(problems, fmt.Sprintf("board provenance git read failed: %s", err))
		} else {
			read = got
		}
	}
	entries = make(map[string][]ProvEntry)
	for _, item := range items {
		rel := item.dir + "/provenance.md"
		var rows []stateutil.ProvenanceRow
		if file := filepath.Join(dir, filepath.FromSlash(rel)); guardutil.IsFile(file) {
			raw, err := os.ReadFile(file)
			if err == nil {
				rows, err = stateutil.ParseProvenance(string(raw))
			}
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s does not parse: %s", rel, err))
				continue
			}
		}
		for _, e := range who.Entries(read.lives[item.id], read.people, rows, item.spend, read.fronts, read.marks[item.id]) {
			entries[item.id] = append(entries[item.id], ProvEntry{When: e.When, Event: e.Event, Actor: e.Actor, Detail: workprofile.StripProvenanceProfile(e.Detail), Source: e.Source, At: e.At})
		}
	}
	return entries, problems
}
