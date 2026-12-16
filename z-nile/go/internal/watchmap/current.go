package watchmap

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/projects"
	"znile/internal/store"
)

var raftBranch = regexp.MustCompile(`^(R\d{4})-`)

// CurrentSpecs is the acceptance specs of the item the checkout at root is on a branch for, when changed includes a
// source file: the one reader of a branch's own specs, for the selector (cmd/affected) and the proof receipts' keys
// (internal/proofcache), mirroring context.currentSpecs in z-nile/lib/context.luau (R0310 final-review-001 F4). On a
// layer branch it is that ticket's promoted and sequestered specs, and only when one of its watch files names a changed
// path once its watch files exist; on an old raft branch (R####-…) every member's. Paths are root-relative.
func CurrentSpecs(ctx context.Context, root string, environ []string, reg projects.Registry, changed []string) []string {
	if len(SourceOf(changed)) == 0 {
		return nil
	}
	out, _, code, err := runGit(ctx, root, environ, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || code != 0 {
		return nil
	}
	branch := strings.TrimSpace(out)
	tracker := store.NewTracker(root, reg)
	specs := []string{}
	if _, _, issue, ok := store.ParseLayerBranch(branch); ok {
		item, err := tracker.Find(issue)
		if err != nil || item == nil {
			return nil
		}
		dirs := foldersOf(reg, *item)
		any, hit := false, false
		for _, dir := range dirs {
			saw, named := watches(root, dir, changed)
			any, hit = any || saw, hit || named
		}
		if any && !hit {
			return nil
		}
		for _, dir := range dirs {
			specs = append(specs, specsIn(root, dir)...)
		}
		return specs
	}
	m := raftBranch.FindStringSubmatch(branch)
	if m == nil {
		return nil
	}
	if raft, err := tracker.Find(m[1]); err != nil || raft == nil || raft.Kind != store.KindRaft {
		return nil
	}
	members, err := tracker.Members(m[1])
	if err != nil {
		return nil
	}
	for _, item := range members {
		for _, dir := range foldersOf(reg, item) {
			specs = append(specs, specsIn(root, dir)...)
		}
	}
	return specs
}

func foldersOf(reg projects.Registry, item store.Item) []string {
	return []string{reg.PromotedDir(item.Root, item.ID), item.Dir + "/acceptance"}
}

func namesIn(root, dir string) []string {
	entries, err := os.ReadDir(filepath.Join(root, dir))
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if err != nil {
		return nil // no such folder holds no file
	}
	sort.Strings(names)
	return names
}

func specsIn(root, dir string) []string {
	out := []string{}
	for _, name := range namesIn(root, dir) {
		if strings.HasSuffix(name, ".spec.luau") {
			out = append(out, dir+"/"+name)
		}
	}
	return out
}

// watches reports whether dir holds a watch file, and whether one names a changed path.
func watches(root, dir string, changed []string) (any, hit bool) {
	for _, name := range namesIn(root, dir) {
		if !IsWatch(name) {
			continue
		}
		any = true
		raw, err := os.ReadFile(filepath.Join(root, dir, name))
		if err != nil {
			continue
		}
		for _, f := range changed {
			hit = hit || strings.Contains("\n"+string(raw), "\n"+f+"\n")
		}
	}
	return any, hit
}
