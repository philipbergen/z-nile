package guardutil

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

func readDocPreferMain(ctx context.Context, dir string, env []string, item store.Item) string {
	if ref := MainRef(ctx, dir, env); ref != "" {
		for _, st := range []store.State{store.StateActive, store.StateBacklog, store.StateDone} {
			rel := store.DirFor(item.Kind, st, item.ID, item.Root) + "/" + item.ID + ".md"
			if out, _, code, err := cli.GitRun(ctx, dir, env, "show", ref+":"+rel); err == nil && code == 0 {
				return out
			}
		}
	}
	if raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc))); err == nil {
		return string(raw)
	}
	return ""
}

func findItemPreferMain(ctx context.Context, dir string, env []string, tracker *store.Tracker, id string) (store.Item, string, bool) {
	if found, err := tracker.Find(id); err == nil && found != nil && found.Kind == store.KindIssue {
		return *found, readDocPreferMain(ctx, dir, env, *found), true
	}
	if ref := MainRef(ctx, dir, env); ref != "" {
		for _, root := range tracker.Roots() {
			for _, st := range []store.State{store.StateActive, store.StateBacklog, store.StateDone} {
				itemDir := store.DirFor(store.KindIssue, st, id, root)
				rel := itemDir + "/" + id + ".md"
				if out, _, code, err := cli.GitRun(ctx, dir, env, "show", ref+":"+rel); err == nil && code == 0 {
					return store.Item{ID: id, Kind: store.KindIssue, State: st, Dir: itemDir, Doc: rel, Root: root}, out, true
				}
			}
		}
	}
	return store.Item{}, "", false
}

// HasNotWorthDoingLesson reports whether lessonID exists under any skill folder and carries tag not-worth-doing.
// HasNotWorthDoingTag reports whether lesson frontmatter text carries tag not-worth-doing.
func HasNotWorthDoingTag(raw string) bool {
	fm := cli.LenientFront(raw)
	tagsRaw := strings.TrimSpace(fm["tags"])
	tagsRaw = strings.TrimPrefix(tagsRaw, "[")
	tagsRaw = strings.TrimSuffix(tagsRaw, "]")
	for _, tok := range strings.Split(tagsRaw, ",") {
		if strings.Trim(strings.TrimSpace(tok), `"'`) == "not-worth-doing" {
			return true
		}
	}
	return false
}

func lessonSkillRoots(reg projects.Registry) []string {
	roots := []string{"z-nile/skills"}
	seen := map[string]bool{"z-nile/skills": true}
	for _, p := range reg.Projects {
		home := p.Home
		if home == "" {
			continue
		}
		cand := home + "/skills"
		if !seen[cand] {
			seen[cand] = true
			roots = append(roots, cand)
		}
	}
	return roots
}

// HasNotWorthDoingLesson reports whether lessonID exists on disk under dir with tag not-worth-doing.
func HasNotWorthDoingLesson(dir string, reg projects.Registry, lessonID string) bool {
	skill, slug, ok := strings.Cut(strings.TrimSpace(lessonID), "/")
	if !ok || skill == "" || slug == "" || strings.Contains(slug, "/") {
		return false
	}
	for _, base := range lessonSkillRoots(reg) {
		abs := filepath.Join(dir, filepath.FromSlash(base), skill, "lessons", slug+".md")
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		if HasNotWorthDoingTag(string(raw)) {
			return true
		}
	}
	return false
}

// HasNotWorthDoingLessonAt reports whether lessonID exists at git ref (falling back to disk under dir) with tag not-worth-doing.
func HasNotWorthDoingLessonAt(ctx context.Context, dir string, env []string, reg projects.Registry, ref, lessonID string) bool {
	skill, slug, ok := strings.Cut(strings.TrimSpace(lessonID), "/")
	if !ok || skill == "" || slug == "" || strings.Contains(slug, "/") {
		return false
	}
	if ref != "" {
		for _, base := range lessonSkillRoots(reg) {
			rel := base + "/" + skill + "/lessons/" + slug + ".md"
			if out, _, code, err := cli.GitRun(ctx, dir, env, "show", ref+":"+rel); err == nil && code == 0 {
				if HasNotWorthDoingTag(out) {
					return true
				}
			}
		}
	}
	return HasNotWorthDoingLesson(dir, reg, lessonID)
}

// AnswerChecksFor returns AnswerChecks scoped to raft/issue item (reading origin/main first for added-member metadata).
func AnswerChecksFor(ctx context.Context, dir string, env []string, tracker *store.Tracker, item store.Item) trackerfmt.AnswerChecks {
	raftID := ""
	targetID := ""
	if item.Kind == store.KindRaft {
		raftID = item.ID
	} else {
		targetID = item.ID
		if _, doc, ok := findItemPreferMain(ctx, dir, env, tracker, item.ID); ok {
			if fm := cli.LenientFront(doc); fm["raft"] != "" {
				raftID = fm["raft"]
			}
		}
	}
	return trackerfmt.AnswerChecks{
		IsBacklog: func(id string) bool {
			found, _, ok := findItemPreferMain(ctx, dir, env, tracker, id)
			return ok && found.Kind == store.KindIssue && found.State == store.StateBacklog
		},
		HasNotWorthDoingLesson: func(id string) bool {
			return HasNotWorthDoingLesson(dir, tracker.Registry, id)
		},
		IsAddedOfRaft: func(id string) bool {
			_, doc, ok := findItemPreferMain(ctx, dir, env, tracker, id)
			if !ok {
				return false
			}
			fm := cli.LenientFront(doc)
			if fm["waits"] == "" && fm["with"] == "" {
				return false
			}
			if raftID != "" && fm["raft"] == raftID {
				return true
			}
			if targetID != "" && fm["with"] == targetID {
				return true
			}
			return false
		},
		IsInFrontOfTarget: func(addedID, target string) bool {
			if target == "" {
				return false
			}
			_, doc, ok := findItemPreferMain(ctx, dir, env, tracker, addedID)
			if !ok {
				return false
			}
			fm := cli.LenientFront(doc)
			if fm["before"] != target {
				return false
			}
			if raftID != "" && fm["raft"] == raftID {
				return true
			}
			return fm["with"] == target
		},
	}
}
