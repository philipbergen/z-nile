package spendutil

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/store"
)

var (
	reviewPhaseByActivity = map[string]string{
		"design-review": "design-review",
		"raft-review":   "design-review",
		"final-review":  "code-review",
		"code-review":   "code-review",
	}
	itemPrefixRe       = regexp.MustCompile(`^(R[0-9]+|[fdc][0-9]+):?\s+(.*)$`)
	tracePrefixRe      = regexp.MustCompile(`(?i)^trace(?:\s+and|\s*,)\s+(.*)$`)
	designReviewStemRe = regexp.MustCompile(`^design-review-([0-9]+)(.*)$`)
	finalReviewStemRe  = regexp.MustCompile(`^final-review-([0-9]+)(.*)$`)
	codeReviewStemRe   = regexp.MustCompile(`^review-([0-9]+)(.*)$`)
	fixTailRe          = regexp.MustCompile(`(?i)^(?:fix|fixes|fixed|f[0-9]+)(?:\b|[^A-Za-z0-9])`)
)

func validReviewTail(tail string) bool {
	if tail == "" {
		return true
	}
	switch tail[0] {
	case ',', ';', '(':
		return true
	case ' ', '\t':
		rest := strings.TrimSpace(tail)
		if rest == "" {
			return true
		}
		return !fixTailRe.MatchString(rest)
	default:
		return false
	}
}

func parseCompletedReviewRound(subject, activity, raftID string) (int, bool) {
	s := strings.TrimSpace(subject)
	if s == "" || strings.Contains(strings.ToLower(s), "refute") {
		return 0, false
	}
	prefixID := ""
	if m := itemPrefixRe.FindStringSubmatch(s); m != nil {
		prefixID = m[1]
		s = strings.TrimSpace(m[2])
	}
	switch activity {
	case "design-review":
		if strings.HasPrefix(prefixID, "R") {
			return 0, false
		}
		m := designReviewStemRe.FindStringSubmatch(s)
		if m == nil || !validReviewTail(m[2]) {
			return 0, false
		}
		n, err := strconv.Atoi(m[1])
		return n, err == nil && n >= 1
	case "raft-review":
		if !strings.HasPrefix(prefixID, "R") {
			return 0, false
		}
		if raftID != "" && prefixID != raftID {
			return 0, false
		}
		m := designReviewStemRe.FindStringSubmatch(s)
		if m == nil || !validReviewTail(m[2]) {
			return 0, false
		}
		n, err := strconv.Atoi(m[1])
		return n, err == nil && n >= 1
	case "final-review":
		if raftID != "" && strings.HasPrefix(prefixID, "R") && prefixID != raftID {
			return 0, false
		}
		if m := tracePrefixRe.FindStringSubmatch(s); m != nil {
			s = strings.TrimSpace(m[1])
		}
		m := finalReviewStemRe.FindStringSubmatch(s)
		if m == nil || !validReviewTail(m[2]) {
			return 0, false
		}
		n, err := strconv.Atoi(m[1])
		return n, err == nil && n >= 1
	case "code-review":
		m := codeReviewStemRe.FindStringSubmatch(s)
		if m == nil || !validReviewTail(m[2]) {
			return 0, false
		}
		n, err := strconv.Atoi(m[1])
		return n, err == nil && n >= 1
	default:
		return 0, false
	}
}

// CompletedReviewModels returns deduplicated model IDs from rows recording completed reviews for activity with round >= minRound, excluding refutes and aborted attempts.
func CompletedReviewModels(rows []Row, activity, raftID string, minRound int) []string {
	wantPhase := reviewPhaseByActivity[activity]
	if wantPhase == "" {
		return nil
	}
	if minRound < 1 {
		minRound = 1
	}
	var out []string
	for _, r := range rows {
		if r.Phase != wantPhase || r.Model == "" {
			continue
		}
		round, ok := parseCompletedReviewRound(r.Subject, activity, raftID)
		if !ok || round < minRound {
			continue
		}
		if !slices.Contains(out, r.Model) {
			out = append(out, r.Model)
		}
	}
	return out
}

// PriorReviewers returns the deduplicated model ID(s) of the highest completed review round matching activity for item (and its members when item is a raft).
func PriorReviewers(tr *store.Tracker, item store.Item, activity, cwd string) []string {
	wantPhase := reviewPhaseByActivity[activity]
	if wantPhase == "" {
		return nil
	}
	owners := []store.Item{item}
	raftID := ""
	if item.Kind == store.KindRaft {
		raftID = item.ID
		if m, err := tr.Members(item.ID); err == nil && len(m) > 0 {
			owners = append(owners, m...)
		}
	}
	bestRound := 0
	var models []string
	for _, owner := range owners {
		dir := filepath.Join(cwd, filepath.FromSlash(owner.Dir))
		lifeCut := ItemLifeCut(filepath.Join(cwd, filepath.FromSlash(owner.Doc)))
		rows, err := RowsForItem(context.Background(), cwd, nil, owner.ID, dir, lifeCut, false)
		if err != nil {
			continue
		}
		for _, r := range rows {
			if r.Phase != wantPhase || r.Model == "" {
				continue
			}
			round, ok := parseCompletedReviewRound(r.Subject, activity, raftID)
			if !ok {
				continue
			}
			if round > bestRound {
				bestRound = round
				models = []string{r.Model}
			} else if round == bestRound && !slices.Contains(models, r.Model) {
				models = append(models, r.Model)
			}
		}
	}
	if bestRound == 0 {
		return nil
	}
	return models
}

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

// ReviewRecNoteFor returns the same-model note when model matches any spend writer of item in phase under cwd (using [families] when configured), else "".
func ReviewRecNoteFor(tr *store.Tracker, item store.Item, phase, model, cwd string) string {
	writers, _ := SpendWriters(tr, item, phase, cwd)
	var families map[string][]string
	ref := guardutil.MainRef(context.Background(), cwd, nil)
	if layers, err := guardutil.WalkLayersAt(item.Dir, func(rel string) (string, bool) {
		out, _, code, gerr := cli.GitRun(context.Background(), cwd, nil, "show", ref+":"+rel)
		return out, gerr == nil && code == 0
	}, nil); err == nil && len(layers) > 0 {
		families = guardutil.FamiliesOf(layers)
	}
	for _, writer := range writers {
		if guardutil.SameFamily(model, writer, families) || guardutil.SameModel(model, writer) {
			return ReviewRecNote(writer)
		}
	}
	return ""
}
