package plumbing

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/escalation"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
)

var escalationArchiveFileRe = regexp.MustCompile(`^escalation-\d{3}\.md$`)

// ReconcileStage reconciles an open stage for id onto fresh origin/main when an escalation
// (block/resolve) updated the item's folder on origin/main behind the stage's BaseSHA.
func ReconcileStage(ctx context.Context, mainRoot string, env []string, id string) error {
	meta, dir, found, err := FindStage(mainRoot, id)
	if err != nil || !found {
		return err
	}
	fresh, err := FreshMain(ctx, mainRoot, env)
	if err != nil || fresh == "" || fresh == meta.BaseSHA {
		return nil
	}
	_, _, err = reconcileEscalationStage(ctx, mainRoot, env, meta, dir, fresh)
	return err
}

func reconcileEscalationStage(ctx context.Context, mainRoot string, env []string, meta StageMeta, dir, fresh string) (StageMeta, bool, error) {
	if fresh == "" || fresh == meta.BaseSHA || meta.ItemDir == "" {
		return meta, false, nil
	}
	notePath := meta.ItemDir + "/" + escalation.FileName
	freshNote, _, err := gitx.RunEnv(ctx, mainRoot, env, nil, "cat-file", "-p", fresh+":"+notePath)
	if err != nil {
		return meta, false, nil
	}
	baseNote, _, baseErr := gitx.RunEnv(ctx, mainRoot, env, nil, "cat-file", "-p", meta.BaseSHA+":"+notePath)
	if baseErr == nil && baseNote == freshNote {
		return meta, false, nil
	}

	// Sync escalation.md, escalation-NNN.md, and provenance.md from fresh into the stage folder.
	entries, err := lsTree(ctx, mainRoot, env, fresh, meta.ItemDir)
	if err != nil {
		return StageMeta{}, false, err
	}
	itemPrefix := meta.ItemDir + "/"
	for p := range entries {
		if !strings.HasPrefix(p, itemPrefix) {
			continue
		}
		rel := strings.TrimPrefix(p, itemPrefix)
		if strings.Contains(rel, "/") {
			continue
		}
		if rel != escalation.FileName && !escalationArchiveFileRe.MatchString(rel) && rel != "provenance.md" {
			continue
		}
		body, _, cerr := gitx.RunEnv(ctx, mainRoot, env, nil, "cat-file", "-p", fresh+":"+p)
		if cerr != nil {
			return StageMeta{}, false, fmt.Errorf("read %s at %s: %w", p, fresh, cerr)
		}
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if mkErr := os.MkdirAll(filepath.Dir(dst), 0o755); mkErr != nil {
			return StageMeta{}, false, mkErr
		}
		if wErr := os.WriteFile(dst, []byte(body), 0o644); wErr != nil {
			return StageMeta{}, false, wErr
		}
	}

	// Reconcile the staged item document with fresh's status:, blocked:, design:, and Problem lines.
	docRel := meta.ItemDir + "/" + meta.ID + ".md"
	docAbs := filepath.Join(dir, filepath.FromSlash(docRel))
	if stagedBytes, rerr := os.ReadFile(docAbs); rerr == nil {
		freshDoc, _, ferr := gitx.RunEnv(ctx, mainRoot, env, nil, "cat-file", "-p", fresh+":"+docRel)
		if ferr == nil {
			updated, uerr := mergeEscalationDoc(string(stagedBytes), freshDoc, freshNote)
			if uerr != nil {
				return StageMeta{}, false, uerr
			}
			if wErr := os.WriteFile(docAbs, []byte(updated), 0o644); wErr != nil {
				return StageMeta{}, false, wErr
			}
		}
	}

	// Advance meta.StageRef and meta.BaseSHA to fresh.
	nextRefTarget := fresh
	if meta.Kind == KindRaft {
		if stageRefSHA, _ := run(ctx, mainRoot, env, "rev-parse", "--verify", "-q", meta.StageRef); stageRefSHA != "" && stageRefSHA != meta.BaseSHA {
			mergedSHA, _, conflicts, merr := MergeOntoMain(ctx, mainRoot, env, meta.BaseSHA, fresh, stageRefSHA, "zn: reconcile stage", "zn", "zn@local")
			if merr != nil {
				return StageMeta{}, false, merr
			}
			if len(conflicts) > 0 {
				return StageMeta{}, false, fmt.Errorf("%s's stage conflicts with origin/main on %s", meta.ID, strings.Join(conflicts, ", "))
			}
			nextRefTarget = mergedSHA
		}
	}
	if err := gitx.UpdateRefEnv(ctx, mainRoot, env, meta.StageRef, nextRefTarget, ""); err != nil {
		return StageMeta{}, false, err
	}
	meta.BaseSHA = fresh
	rawMeta, err := EncodeStageMeta(meta)
	if err != nil {
		return StageMeta{}, false, err
	}
	if err := os.WriteFile(filepath.Join(dir, StageMetaFile), rawMeta, 0o644); err != nil {
		return StageMeta{}, false, err
	}
	return meta, true, nil
}

func mergeEscalationDoc(stagedDoc, freshDoc, freshNote string) (string, error) {
	freshFM, err := frontmatter.Parse(freshDoc)
	if err != nil {
		return stagedDoc, nil
	}
	out := stagedDoc
	if stVal, ok := freshFM.Get("status"); ok && stVal != "" {
		if next, serr := frontmatter.SetField(out, "status", stVal); serr == nil {
			out = next
		}
	}
	out = deleteFrontKey(out, "blocked")
	if parsed, perr := escalation.Parse(freshNote); perr == nil && parsed.Resolution != nil {
		if parsed.Resolution.Decision == "amend-design" || parsed.Resolution.Decision == "split" {
			if next, serr := frontmatter.SetField(out, "design", "draft"); serr == nil {
				out = next
			}
		}
	}
	for _, line := range problemDecisionLines(freshDoc) {
		if !strings.Contains(out, line) {
			if next, ierr := escalation.InsertIntoProblem(out, line); ierr == nil {
				out = next
			}
		}
	}
	return out, nil
}

func deleteFrontKey(doc, key string) string {
	if !strings.HasPrefix(doc, "---\n") {
		return doc
	}
	end := strings.Index(doc[4:], "\n---")
	if end < 0 {
		return doc
	}
	fmLines := strings.Split(doc[4:4+end], "\n")
	prefix := key + ":"
	kept := make([]string, 0, len(fmLines))
	for _, l := range fmLines {
		if strings.HasPrefix(strings.TrimSpace(l), prefix) {
			continue
		}
		kept = append(kept, l)
	}
	return "---\n" + strings.Join(kept, "\n") + doc[4+end:]
}

func problemDecisionLines(doc string) []string {
	lines := strings.Split(strings.TrimSuffix(doc, "\n"), "\n")
	inProblem := false
	fenced := false
	var out []string
	for _, l := range lines {
		if strings.HasPrefix(l, "```") {
			fenced = !fenced
		}
		if fenced {
			continue
		}
		if strings.HasPrefix(l, "## ") {
			inProblem = strings.TrimSpace(l) == "## Problem"
			continue
		}
		if !inProblem {
			continue
		}
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "Decided with the user ") || strings.HasPrefix(trimmed, "Scope decision ") {
			out = append(out, trimmed)
		}
	}
	return out
}
