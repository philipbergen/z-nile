package query

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/completion"
	"znile/internal/frontmatter"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/workprofile"
)

// Finding describes one review finding ID and lowercased severity from a review markdown file.
type Finding = trackerfmt.Finding

// AnswerChecks supplies repository lookups for validating dropped, added, and legacy deferred review answers.
type AnswerChecks = trackerfmt.AnswerChecks

// JudgedReview supplies the review, refute, and document texts for openlist evaluation.
type JudgedReview = trackerfmt.JudgedReview

// RoundLimits holds the maximum review rounds per stage and risk level.
type RoundLimits = trackerfmt.RoundLimits

// RoundInfo summarizes the latest review round found for an item and review kind.
type RoundInfo = trackerfmt.RoundInfo

// RoundStep describes the next review action computed by the rounds state machine.
type RoundStep = trackerfmt.RoundStep

// GuessedBullet records one unruled Guessed line parsed under "## Open to the human".
type GuessedBullet = trackerfmt.GuessedBullet

var roundKinds = map[string][2]string{
	"design": {"design-review-", "design-refute-"},
	"code":   {"review-", "refute-"},
	"final":  {"final-review-", "final-refute-"},
}

// ParseFindings extracts every ### F<n> [<severity>] finding from review text (defaulting to "unrated").
func ParseFindings(review string) []Finding { return trackerfmt.ParseFindings(review) }

// ParseJudgedFails returns every JC<n> criterion ruled fail in review text.
func ParseJudgedFails(review string) []string { return trackerfmt.ParseJudgedFails(review) }

// AnswerKind classifies the refute line for finding id as "fixed", "refuted", "deferred", "other", or "".
func AnswerKind(refute, id string) string { return trackerfmt.AnswerKind(refute, id) }

// OpenPending returns bullet IDs under "## Open to the human" that have no Ruled (user, YYYY-MM-DD): line.
func OpenPending(doc string) []string { return trackerfmt.OpenPending(doc) }

// OpenGuessed returns Guessed lines attached to unruled bullets under "## Open to the human".
func OpenGuessed(doc string) []GuessedBullet { return trackerfmt.OpenGuessed(doc) }

// OpenGuessedWords returns the raw words after the colon of bullet id's Guessed line.
func OpenGuessedWords(doc, id string) string { return trackerfmt.OpenGuessedWords(doc, id) }

// OpenWaiting returns bullet IDs under "## Open to the human" that have neither a Ruled nor a Guessed line.
func OpenWaiting(doc string) []string { return trackerfmt.OpenWaiting(doc) }

// OpenProblem returns a refusal when review/refute has a finding needing the human that is missing or waiting in doc.
func OpenProblem(review, refute, doc, reviewName string) string {
	return trackerfmt.OpenProblem(review, refute, doc, reviewName)
}

// Unresponded returns a refusal message if any finding in p.Review lacks a valid answer, or "" when responded.
func Unresponded(p JudgedReview) string { return trackerfmt.Unresponded(p) }

// Unanswered returns a refusal message if the review round is not closed (responses + rulings), or "" when closed.
func Unanswered(p JudgedReview) string { return trackerfmt.Unanswered(p) }

// ParseRiskLevel validates a risk frontmatter string, defaulting empty to "normal".
func ParseRiskLevel(value string) (string, error) { return trackerfmt.ParseRiskLevel(value) }

// HighestLevel returns the highest risk level among levels, defaulting to "normal" when empty.
func HighestLevel(levels []string) string { return trackerfmt.HighestLevel(levels) }

// LevelForMembers computes the highest risk level from member risks with a "normal" floor when unreadable > 0.
func LevelForMembers(risks []string, unreadable int) (string, error) {
	return trackerfmt.LevelForMembers(risks, unreadable)
}

// HasDeferred reports whether refute text contains any legacy deferred finding answer.
func HasDeferred(refute string) bool { return trackerfmt.HasDeferred(refute) }

// LatestRound evaluates the highest 3-digit review round of kind present in files, or nil when none exists.
func LatestRound(files map[string]string, kind, doc string, isBacklog func(string) bool) *RoundInfo {
	return trackerfmt.LatestRound(files, kind, doc, isBacklog)
}

// LatestRoundWith evaluates the highest 3-digit review round of kind using full AnswerChecks and targetID.
func LatestRoundWith(files map[string]string, kind, doc, targetID string, checks AnswerChecks) *RoundInfo {
	return trackerfmt.LatestRoundWith(files, kind, doc, targetID, checks)
}

// VerdictOf returns the word of a review's Verdict line, "" when it has none.
func VerdictOf(review string) string { return trackerfmt.VerdictOf(review) }

// VerdictApproves reports whether a review's Verdict word approves: exactly "approve", as legacy Luau compares it.
func VerdictApproves(verdict string) bool { return trackerfmt.VerdictPasses(verdict) }

// NextRoundStep computes the next review step from the latest round and maximum allowed rounds.
func NextRoundStep(latest *RoundInfo, max int) RoundStep {
	return trackerfmt.NextRoundStep(latest, max)
}

// FormatRoundLine renders the one-line status string printed by ./zn rounds.
func FormatRoundLine(id, kind string, step RoundStep, latest *RoundInfo) string {
	prefixes := roundKinds[kind]
	reviewPrefix, refutePrefix := prefixes[0], prefixes[1]
	num := fmt.Sprintf("%03d", step.Number)
	ofMax := fmt.Sprintf(" of at most %d", step.Max)

	if step.Kind == "file" && kind == "code" {
		if latest == nil {
			return fmt.Sprintf("%s code: no per-layer code review was filed (none is since c0458: the final review is the one review, zn rounds %s --kind final)", id, id)
		}
		return fmt.Sprintf("%s code: round %d answered, history only (no further per-layer round is filed since c0458: zn rounds %s --kind final)", id, latest.Number, id)
	}
	if step.Kind == "file" {
		if latest == nil {
			return fmt.Sprintf("%s %s: no review yet; run %s review round %d%s", id, kind, kind, step.Number, ofMax)
		}
		return fmt.Sprintf("%s %s: round %d answered; run %s review round %d%s", id, kind, latest.Number, kind, step.Number, ofMax)
	}
	if step.Kind == "answer" {
		return fmt.Sprintf("%s %s: answer %s%s.md in %s%s.md (every finding gets a line)", id, kind, reviewPrefix, num, refutePrefix, num)
	}
	if step.Kind == "malformed" || step.Kind == "rule" {
		return fmt.Sprintf("%s %s: %s", id, kind, step.Reason)
	}
	if step.AtMaximum > 0 {
		stage := "build"
		if kind == "design" {
			stage = "design"
		}
		return fmt.Sprintf("%s %s: %s%s.md settled at the maximum (round %d of %d) with %d serious findings answered: record it as a guess (zn guess %s --step %s) so the owner sees it at approval", id, kind, reviewPrefix, num, step.Number, step.Max, step.AtMaximum, id, stage)
	}
	return fmt.Sprintf("%s %s: settled at round %d", id, kind, step.Number)
}

// ParseModelsRounds parses a .models.toml file and returns its validated [rounds] leaf overrides.
func ParseModelsRounds(text, path string) (map[string]int, error) {
	return guardutil.ParseRounds(text, path)
}

// WalkModelsRoundsAt walks .models.toml layers from repo root down to dir and merges [rounds] overrides onto defaults.
func WalkModelsRoundsAt(dir string, read func(rel string) (string, bool)) (RoundLimits, error) {
	limits, err := guardutil.WalkRoundsAt(dir, read)
	if err != nil {
		return RoundLimits{}, err
	}
	return RoundLimits{
		Idea:   limits.Idea,
		Design: limits.Design,
		Code:   limits.Code,
	}, nil
}

// ItemRiskLevel resolves an issue's or raft's risk level from disk, enforcing the normal floor on unreadable raft members.
func ItemRiskLevel(dir string, tracker *store.Tracker, item *store.Item) (string, error) {
	docPath := filepath.Join(dir, filepath.FromSlash(item.Doc))
	risks := make([]string, 0)
	unreadable := 0
	owners := []string{item.ID}
	if item.Kind == store.KindRaft {
		if isFile(docPath) {
			raw, err := os.ReadFile(docPath)
			if err != nil {
				return "", err
			}
			owners = frontmatter.IDList(cli.LenientFront(string(raw))["issues"])
		} else {
			owners = nil
			unreadable++
		}
	}
	for _, owner := range owners {
		var own *store.Item
		if owner == item.ID {
			own = item
		} else {
			found, err := tracker.Find(owner)
			if err != nil {
				return "", err
			}
			own = found
		}
		if own != nil {
			ownDoc := filepath.Join(dir, filepath.FromSlash(own.Doc))
			if isFile(ownDoc) {
				raw, err := os.ReadFile(ownDoc)
				if err != nil {
					return "", err
				}
				risk := cli.LenientFront(string(raw))["risk"]
				if _, err := ParseRiskLevel(risk); err != nil {
					return "", fmt.Errorf("%s: %s", owner, err.Error())
				}
				risks = append(risks, risk)
				continue
			}
		}
		unreadable++
	}
	return LevelForMembers(risks, unreadable)
}

// AnswerChecksFor builds AnswerChecks for item from disk/origin/main.
func AnswerChecksFor(dir string, tracker *store.Tracker, item *store.Item) AnswerChecks {
	return guardutil.AnswerChecksFor(context.Background(), dir, nil, tracker, *item)
}

// DesignMinRound returns the first design-review round number of item's current reopen epoch on mainRef.
// It returns 1 when item has no design reviews on mainRef or has no reopen event.
// When mainRef has design: ready with committed reviews that quote no Design record: line, it rebases once past mainRef's reviews.
func DesignMinRound(ctx context.Context, dir string, env []string, mainRef string, item *store.Item) int {
	if item == nil || item.Kind != store.KindIssue || mainRef == "" {
		return 1
	}
	mainRounds := guardutil.Rounds(ctx, dir, env, mainRef, item.Dir, "design-review-")
	if len(mainRounds) == 0 {
		return 1
	}
	originDoc, _, code, err := cli.GitRun(ctx, dir, env, "show", mainRef+":"+item.Doc)
	if err != nil || code != 0 {
		return 1
	}
	if cli.LenientFront(originDoc)["design"] == "ready" {
		mainReviews := make(map[string]string, len(mainRounds))
		for _, n := range mainRounds {
			name := fmt.Sprintf("design-review-%03d.md", n)
			text, _, rcode, rerr := cli.GitRun(ctx, dir, env, "show", mainRef+":"+item.Dir+"/"+name)
			if rerr != nil || rcode != 0 {
				return 1
			}
			mainReviews[name] = text
		}
		if !trackerfmt.HasAnyDesignRecordQuote(mainReviews) {
			return completion.NextRound(mainRounds, nil)
		}
		return 1
	}

	minRound := 1
	reworkRel := item.Dir + "/" + trackerfmt.ReworkFile
	if rwText, _, rcode, rerr := cli.GitRun(ctx, dir, env, "show", mainRef+":"+reworkRel); rerr == nil && rcode == 0 {
		if entries, perr := trackerfmt.ParseRework(rwText); perr == nil {
			if maxN, ok := trackerfmt.MaxDesignN(entries); ok {
				marker := "## W" + strconv.Itoa(maxN) + " (design,"
				if shaOut, _, scode, serr := cli.GitRun(ctx, dir, env, "log", "-n", "1", "--format=%H", "-S", marker, mainRef, "--", reworkRel); serr == nil && scode == 0 {
					if rwSHA := strings.TrimSpace(shaOut); rwSHA != "" {
						atRework := guardutil.Rounds(ctx, dir, env, rwSHA, item.Dir, "design-review-")
						minRound = max(minRound, completion.NextRound(atRework, nil))
					}
				}
			}
		}
	}

	if logOut, _, lcode, lerr := cli.GitRun(ctx, dir, env, "log", "--first-parent", "--format=%H", mainRef, "--", item.Doc); lerr == nil && lcode == 0 {
		var history []trackerfmt.DocDesignCommit
		for _, line := range strings.Split(strings.TrimSpace(logOut), "\n") {
			sha := strings.TrimSpace(line)
			if sha == "" {
				continue
			}
			docText, _, dcode, derr := cli.GitRun(ctx, dir, env, "show", sha+":"+item.Doc)
			if derr != nil || dcode != 0 {
				break
			}
			history = append(history, trackerfmt.DocDesignCommit{
				SHA:    sha,
				Design: cli.LenientFront(docText)["design"],
			})
			if n := len(history); n >= 2 && history[n-2].Design == "draft" && history[n-1].Design == "ready" {
				break
			}
		}
		if reopenSHA := trackerfmt.ReadyToDraftCommit(history); reopenSHA != "" {
			atReopen := guardutil.Rounds(ctx, dir, env, reopenSHA, item.Dir, "design-review-")
			minRound = max(minRound, completion.NextRound(atReopen, nil))
		}
	}
	return minRound
}

// StepFor returns the step that item's reviews of a kind stand at, and the latest round, with the item's files read under dir. limitsOf gives
// the rounds allowed in the item's folder. A bad risk: is an error.
func StepFor(dir string, tracker *store.Tracker, item *store.Item, kind string, limitsOf func(itemDir string) (RoundLimits, error)) (RoundStep, *RoundInfo, error) {
	return StepForSince(dir, tracker, item, kind, 1, limitsOf)
}

// StepForSince evaluates StepFor considering only rounds >= minRound and rebasing the round cap to start at minRound (F2).
func StepForSince(dir string, tracker *store.Tracker, item *store.Item, kind string, minRound int, limitsOf func(itemDir string) (RoundLimits, error)) (RoundStep, *RoundInfo, error) {
	return StepForSinceWith(dir, tracker, item, kind, minRound, limitsOf, nil)
}

// StepForSinceWith evaluates StepForSince and, for a settled design round at exact cap N,
// grants one bounded verification round N+1 when all findings are fixed and verifyReady returns true.
func StepForSinceWith(dir string, tracker *store.Tracker, item *store.Item, kind string, minRound int, limitsOf func(itemDir string) (RoundLimits, error), verifyReady func() bool) (RoundStep, *RoundInfo, error) {
	if minRound < 1 {
		minRound = 1
	}
	level, err := ItemRiskLevel(dir, tracker, item)
	if err != nil {
		return RoundStep{}, nil, err
	}
	limits, err := limitsOf(item.Dir)
	if err != nil {
		return RoundStep{}, nil, err
	}
	most := limits.Code[level]
	if kind == "design" {
		most = limits.Design[level]
	}
	doc := ""
	if raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc))); err == nil {
		doc = string(raw)
	}
	files := make(map[string]string)
	for _, prefix := range roundKinds[kind] {
		for name, text := range FilesWith(filepath.Join(dir, filepath.FromSlash(item.Dir)), prefix) {
			if minRound > 1 {
				if digits, md := strings.CutSuffix(strings.TrimPrefix(name, prefix), ".md"); md {
					if n, nerr := strconv.Atoi(digits); nerr == nil && n < minRound {
						continue
					}
				}
			}
			files[name] = text
		}
	}
	checks := AnswerChecksFor(dir, tracker, item)
	latest := LatestRoundWith(files, kind, doc, item.ID, checks)
	cap := most + (minRound - 1)
	step := NextRoundStep(latest, cap)
	if latest == nil && step.Number < minRound {
		step.Number = minRound
	}
	if kind == "design" && step.Kind == "settled" && latest != nil && verifyReady != nil {
		reviewText := files[latest.File]
		refuteText := files[fmt.Sprintf("design-refute-%03d.md", latest.Number)]
		if trackerfmt.EligibleCapVerification(latest, cap, reviewText, refuteText, doc) && verifyReady() {
			step = RoundStep{Kind: "file", Number: cap + 1, Max: cap + 1}
		}
	}
	return step, latest, nil
}

// FilesWith returns the files of dir whose names start with prefix, name -> text.
func FilesWith(dir, prefix string) map[string]string {
	out := make(map[string]string)
	entries, _ := os.ReadDir(dir) // no folder, no files
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if !strings.HasPrefix(e.Name(), prefix) || !isFile(path) {
			continue
		}
		if raw, err := os.ReadFile(path); err == nil {
			out[e.Name()] = string(raw)
		}
	}
	return out
}

// RunRounds prints the current review-round status line for an issue or raft using origin/main .models.toml limits.
func RunRounds(ctx context.Context, pos []string, flagOpts map[string][]string, opts Options) error {
	opts = opts.normalized()
	if len(pos) == 0 {
		return engineErr(errors.New("usage: rounds <issue-or-raft-id> [--kind design|code|final]"))
	}
	id := pos[0]
	tracker, err := store.OpenTracker(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	item, err := tracker.Get(id)
	if err != nil {
		return engineErr(err)
	}
	kind := "design"
	if item.Kind == store.KindRaft {
		kind = "final"
	}
	if vals, ok := flagOpts["--kind"]; ok && len(vals) > 0 && vals[0] != "" {
		kind = vals[0]
	} else if ok && len(vals) > 0 && vals[0] == "" {
		kind = ""
	}
	if _, validKind := roundKinds[kind]; !validKind {
		return engineErr(fmt.Errorf("rounds: --kind is design, code or final, not %s", kind))
	}

	var prof *workprofile.Profile
	if p, perr := workprofile.FromEnv(ctx, opts.Dir, opts.Env); perr != nil {
		return engineErr(perr)
	} else {
		prof = p
	}
	itemRoot := opts.Dir
	itemTracker := tracker
	if kind == "design" && item.Kind == store.KindIssue && opts.ResolveStaged != nil {
		if stageDir, stagedItem, serr := opts.ResolveStaged(ctx, id, tracker); serr != nil {
			return engineErr(serr)
		} else if stageDir != "" && stagedItem != nil {
			itemRoot = stageDir
			itemTracker = store.NewTracker(stageDir, tracker.Registry)
			item = stagedItem
		}
	}
	minRound := 1
	if kind == "design" && item.Kind == store.KindIssue {
		minRound = DesignMinRound(ctx, opts.Dir, opts.Env, "origin/main", item)
	}
	var verifyReady func() bool
	if kind == "design" && item.Kind == store.KindIssue && opts.VerifyDesignReady != nil {
		verifyReady = func() bool {
			return opts.VerifyDesignReady(ctx, itemRoot, itemTracker, item)
		}
	}
	step, latest, err := StepForSinceWith(itemRoot, itemTracker, item, kind, minRound, func(itemDir string) (RoundLimits, error) {
		limits, lerr := WalkModelsRoundsAt(itemDir, func(rel string) (string, bool) {
			out, _, code, rerr := cli.GitRun(ctx, opts.Dir, opts.Env, "show", "origin/main:"+rel)
			return out, rerr == nil && code == 0
		})
		if lerr != nil || prof == nil {
			return limits, lerr
		}
		n := prof.ReviewRounds
		return RoundLimits{
			Idea:   n,
			Design: map[string]int{"easy": n, "normal": n, "risky": n},
			Code:   map[string]int{"easy": n, "normal": n, "risky": n},
		}, nil
	}, verifyReady)
	if err != nil {
		return engineErr(err)
	}
	line := strings.TrimRight(FormatRoundLine(id, kind, step, latest), " \t\r\n")
	if kind == "code" && item.Kind == store.KindIssue && item.State == store.StateActive && step.Kind == "file" {
		if raw, rerr := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(item.Doc))); rerr == nil {
			fm := cli.LenientFront(string(raw))
			if fm["risk"] == "risky" && fm["raft"] != "" {
				if raftItem, ferr := tracker.Find(fm["raft"]); ferr == nil && raftItem != nil {
					if rRaw, rrErr := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(raftItem.Doc))); rrErr == nil && cli.LenientFront(string(rRaw))["layers"] == "reviewed" {
						if latest == nil {
							line = fmt.Sprintf("%s code: no per-layer review yet; run code review round 1 of at most %d", id, step.Max)
						} else {
							line = fmt.Sprintf("%s code: round %d answered; run code review round %d of at most %d", id, latest.Number, step.Number, step.Max)
						}
					}
				}
			}
		}
	}
	fmt.Fprintln(opts.Stdout, line)
	return nil
}
