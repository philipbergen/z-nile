package land

import (
	"slices"
	"strings"
)

// PushTries is the maximum number of push attempts a single publish makes before giving up.
const PushTries = 10

// Step is the next action after one publish push attempt.
type Step string

const (
	// StepLanded means the commit is on origin/main (pushed or already an ancestor).
	StepLanded Step = "landed"
	// StepNoAnswer means the publish broker timed out without answering.
	StepNoAnswer Step = "no-answer"
	// StepUnmoved means the push failed while origin/main did not move.
	StepUnmoved Step = "unmoved"
	// StepGiveUp means the push lost the race up to the maximum attempt bound.
	StepGiveUp Step = "give-up"
	// StepRegate means main moved by non-tracker changes or touched a capture file, so the gate must rerun.
	StepRegate Step = "regate"
	// StepAgain means main moved only by disjoint tracker state, so the push can retry without rerunning the gate.
	StepAgain Step = "again"
)

// Facts holds the observed outcomes of a single push attempt and post-push checks.
type Facts struct {
	Attempt    int
	Max        int
	Pushed     bool
	Answered   bool
	Moved      bool
	Contains   bool
	TrackerWhy string
	Touched    []string
}

// Next chooses the next publish action from the facts of one push attempt.
func Next(f Facts) (Step, string) {
	if f.Pushed || f.Contains {
		return StepLanded, ""
	}
	if !f.Answered {
		return StepNoAnswer, ""
	}
	if !f.Moved {
		return StepUnmoved, ""
	}
	if f.Attempt >= f.Max {
		return StepGiveUp, ""
	}
	if f.TrackerWhy != "" {
		return StepRegate, "main moved by more than tracker state: " + f.TrackerWhy
	}
	if len(f.Touched) > 0 {
		return StepRegate, "main changed this capture's " + strings.Join(f.Touched, ", ")
	}
	return StepAgain, ""
}

// Touched returns the sorted, deduplicated exact whole-path intersection of own and changed.
func Touched(own, changed []string) []string {
	if len(own) == 0 || len(changed) == 0 {
		return nil
	}
	ownSet := make(map[string]bool, len(own))
	for _, p := range own {
		if p != "" {
			ownSet[p] = true
		}
	}
	seen := make(map[string]bool)
	var out []string
	for _, p := range changed {
		if p != "" && ownSet[p] && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// Start classifies a capture branch after merging origin/main.
type Start string

const (
	// StartLand means the branch still has changes against origin/main to publish.
	StartLand Start = "land"
	// StartAlready means the branch had its own commits whose changes origin/main already holds.
	StartAlready Start = "already"
	// StartNothing means the branch has no commits of its own and no diff against origin/main.
	StartNothing Start = "nothing"
)

// ClassifyStart decides whether a branch should land, is already landed, or has nothing to publish.
func ClassifyStart(own, left int) Start {
	if left > 0 {
		return StartLand
	}
	if own > 0 {
		return StartAlready
	}
	return StartNothing
}
