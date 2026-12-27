package spendutil

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"znile/internal/cmd/guardutil"
	"znile/internal/store"
)

// WriterPhase maps each review activity to the spend phase of the author whose work it reviews.
var WriterPhase = map[string]string{
	"design-review": "prep",
	"raft-review":   "prep",
	"code-review":   "build",
	"final-review":  "build",
}

// SpendWriters returns the unique models recorded in item's spend rows for phase under cwd, or a refusal reason when none exist.
func SpendWriters(tr *store.Tracker, item store.Item, phase, cwd string) ([]string, string) {
	owners := []store.Item{item}
	if item.Kind == store.KindRaft && (phase == "build" || phase == "prep") {
		m, err := tr.Members(item.ID)
		if err != nil {
			return []string{}, fmt.Sprintf("the spend rows of %s could not be read (%s)", item.ID, err.Error())
		}
		owners = m
	}
	found := make([]string, 0)
	for _, owner := range owners {
		dir := filepath.Join(cwd, filepath.FromSlash(owner.Dir))
		lifeCut := ItemLifeCut(filepath.Join(cwd, filepath.FromSlash(owner.Doc)))
		rows, err := RowsForItem(context.Background(), cwd, nil, owner.ID, dir, lifeCut, false)
		if err != nil {
			return []string{}, fmt.Sprintf("the spend rows of %s could not be read (%s)", item.ID, err.Error())
		}
		for _, r := range rows {
			if r.Phase == phase && r.Model != "" && !slices.Contains(found, r.Model) {
				found = append(found, r.Model)
			}
		}
	}
	if len(found) == 0 {
		return found, fmt.Sprintf("%s has no %s spend row with a model", item.ID, phase)
	}
	return found, ""
}

// Matched returns the first writer model in writers that matches model under guardutil.SameModel, or "".
func Matched(model string, writers []string) string {
	for _, writer := range writers {
		if guardutil.SameModel(model, writer) {
			return writer
		}
	}
	return ""
}

// ReviewRecNote formats the same-model review note for writer matching reviewrec.note.
func ReviewRecNote(writer string) string {
	return fmt.Sprintf("(same-model: reviewed on %s's model, which wrote the text)", writer)
}

// ReviewRecNoteFor returns the same-model note when model matches any spend writer of item in phase under cwd, else "".
func ReviewRecNoteFor(tr *store.Tracker, item store.Item, phase, model, cwd string) string {
	writers, _ := SpendWriters(tr, item, phase, cwd)
	if writer := Matched(model, writers); writer != "" {
		return ReviewRecNote(writer)
	}
	return ""
}
