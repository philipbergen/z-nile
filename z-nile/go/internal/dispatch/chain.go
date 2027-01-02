package dispatch

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/escalation"
)

// MaxActions is the most actions one chain takes before it stops.
const MaxActions = 30

const (
	// ExitDone is the exit code of a finished item.
	ExitDone = 0
	// ExitFailure is the exit code of a failed step or a refused start.
	ExitFailure = 1
	// ExitUser is the exit code when a person is needed.
	ExitUser = 3
	// ExitGate is the exit code of a pull request that waits at a merge gate.
	ExitGate = 4
	// ExitTripwire is the exit code when main or the main checkout moved in a way the dispatcher did not make.
	ExitTripwire = 5
	// ExitPaused is the exit code when origin/main received an unverified external commit (worktree preserved).
	ExitPaused = 6
	// ExitQuota is the exit code when a frontier review waits because every frontier CLI is out of quota.
	ExitQuota = 7
)

const (
	// ActionKindStep runs a step.
	ActionKindStep = "step"
	// ActionKindMerge merges a pull request.
	ActionKindMerge = "merge"
	// ActionKindStop stops the chain.
	ActionKindStop = "stop"
)

const (
	// StepFollow is the action that goes on with the raft an issue is in.
	StepFollow = "follow"
	// StepFlush marks the stop of a done raft, whose pending rows can now be written.
	StepFlush = "flush"
	// StepMergeCheck names the check after a merge in the run's history.
	StepMergeCheck = "merge-check"
)

const (
	// GatePrep is the gate of a design's pull request.
	GatePrep = "prep"
	// GateRaft is the gate of a rafting pull request.
	GateRaft = "raft"
	// GateRun is the gate of a raft's implementation, its top layer's pull request: a person's to land unless
	// dispatch.auto_merge names it, when the dispatcher lands it with ./zn done <R-id> --match-head <head>.
	GateRun = "run"
)

const (
	// OutcomeOK is the outcome of a step that did its work.
	OutcomeOK = "ok"
	// OutcomeTripwire is the outcome of a run stopped by a tripwire.
	OutcomeTripwire = "tripwire"
	// OutcomeAwaitingApproval is the non-error outcome of a finished raft waiting only for human ./zn approve.
	OutcomeAwaitingApproval = "awaiting-approval"
	// OutcomeAwaitingLand is the non-error outcome of a finished raft waiting only for human ./zn done.
	OutcomeAwaitingLand = "awaiting-land"
	// OutcomePausedMain is the outcome when origin/main received an unverified external commit.
	OutcomePausedMain = "paused-main"
	// OutcomeNetwork is the outcome when origin/main could not be fetched after retries.
	OutcomeNetwork = "network"
)

// IsAwaitingOutcome reports whether outcome is one of the non-error awaiting-human outcomes.
func IsAwaitingOutcome(outcome string) bool {
	return outcome == OutcomeAwaitingApproval || outcome == OutcomeAwaitingLand
}

// AwaitingApprovalDetail formats the operator message for a raft waiting only on human ./zn approve.
func AwaitingApprovalDetail(raftID string, unapproved []string) string {
	ids := make([]string, 0, len(unapproved))
	for _, entry := range unapproved {
		id := strings.TrimSpace(entry)
		if idx := strings.Index(id, " ("); idx >= 0 {
			id = strings.TrimSpace(id[:idx])
		}
		if id != "" {
			ids = append(ids, id)
		}
	}
	return fmt.Sprintf("awaiting human approval for %s: run zn approve %s, then zn done %s", strings.Join(ids, ", "), strings.Join(ids, " "), raftID)
}

// AwaitingLandDetail formats the operator message for a raft waiting only on human ./zn done.
func AwaitingLandDetail(raftID string, pr int) string {
	if pr > 0 {
		return fmt.Sprintf("ready to land (PR #%d): run zn done %s, then zn dispatch %s again", pr, raftID, raftID)
	}
	return fmt.Sprintf("ready to land: run zn done %s, then zn dispatch %s again", raftID, raftID)
}

// PR is the pull request of the step that holds the item now.
type PR struct {
	Number     int
	State      string
	Draft      bool
	Green      bool
	Mergeable  bool
	Head       string   // the head commit the gate checked: the merge is pinned to it
	Judged     string   // why its head is not this gate's to merge, "" when it is
	JudgedMain string   // the main it was judged against
	ItemIDs    []string // the items it carries, for the comparison after the merge
	Branch     string   // its head branch: a raft's run PR is its top layer's, <R-id>/<n>/<id>
}

// LastStep is the last step's outcome in the run's state.
type LastStep struct {
	Step    string
	Outcome string
}

// Facts is the chain's view of an item, from origin/main, the step's worktree, the pull request and the run's state.
type Facts struct {
	ID            string
	Folder        string // its folder on origin/main
	Root          string // its project's root
	Kind          string // issue, raft or none
	Where         string // backlog, active, done or none
	Status        string // its effective status on origin/main
	Blocked       string // blocked reason on origin/main (or blocking raft's reason)
	BlockedBy     string // blocking raft ID when an issue waits on a blocked raft
	ResolvedBy    string // raft ID whose resolved escalation note applies to this issue
	Design        string
	Raft          string
	OwnClaim      bool   // the preparing claim is the one this checkout's dispatcher made
	LocalRaft     string // the raft its rafting worktree puts it in, "" for none
	PR            *PR
	Questions     bool     // the run's state holds questions.md
	OpenHuman     []string // unruled ids under "## Open to the human" in the step's worktree
	Last          *LastStep
	Uncovered     []string // the findings no lesson names
	AutoMerge     []string // the gates the dispatcher may merge
	Description   string   // the words of `dispatch new`
	Idea          string   // its idea: key on origin/main
	StagedGate    string   // prep or raft: the item stands prepared in a stage that auto_merge leaves to a human (f0618)
	StagedID      string   // the staged item that waits: the issue, or the raft its z-raft made
	ReadyToFinish bool     // active raft with top-layer trace.md, settled approve final review, no unruled OpenHuman, no open rework
	Unapproved    []string // member IDs (or "<id> (<why>)") whose approval does not hold under ./zn done's rules
}

// Action is the next thing the chain does.
type Action struct {
	Kind    string
	Step    string
	Target  string // the item the step runs on
	Gate    string
	PR      int
	Head    string // a merge: the head commit it is pinned to
	Why     string
	Code    int    // a stop: its exit code
	Outcome string // a stop: OutcomeAwaitingApproval or OutcomeAwaitingLand when waiting only on human approve/done
}

var (
	lessonPath     = regexp.MustCompile(`^[^/]+/skills/[^/]+/lessons/[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
	lessonNotePath = regexp.MustCompile(`^[^/]+/skills/[^/]+/lessons/[a-z0-9]+(?:-[a-z0-9]+)*/\d{4}-\d{2}-\d{2}-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
	reviewSteps    = []string{"z-design", "z-raft", "z-run", review}
)

// IsLesson says whether path is a skill's lesson or note file, which a prep or raft landing may carry.
func IsLesson(path string) bool {
	return lessonPath.MatchString(path) || lessonNotePath.MatchString(path)
}

// PRMergedFrom says whether GitHub's list of pull requests names one merged into main whose merge commit is sha.
func PRMergedFrom(text, sha string) bool {
	var list []any
	if json.Unmarshal([]byte(text), &list) != nil {
		return false
	}
	return slices.ContainsFunc(list, func(item any) bool {
		pr, _ := item.(map[string]any)
		base, _ := pr["base"].(map[string]any)
		_, merged := pr["merged_at"].(string)
		return merged && pr["merge_commit_sha"] == sha && base["ref"] == "main"
	})
}

// PRMergedPullsEndpoint lists the pull requests closed into main last: GitHub's index from a commit to its pull request lags right after a
// merge.
const PRMergedPullsEndpoint = "repos/{owner}/{repo}/pulls?state=closed&base=main&sort=updated&direction=desc&per_page=20"

// CheckPRMerged says whether GitHub confirms sha as the merge of a pull request into main. fetch returns an endpoint's answer, false when it
// failed; a commit nothing confirms is not one.
func CheckPRMerged(sha string, fetch func(endpoint string) (string, bool)) bool {
	if sha == "" {
		return false
	}
	for _, endpoint := range []string{"repos/{owner}/{repo}/commits/" + sha + "/pulls", PRMergedPullsEndpoint} {
		if body, ok := fetch(endpoint); ok && PRMergedFrom(body, sha) {
			return true
		}
	}
	return false
}

func stop(code int, format string, args ...any) Action {
	return Action{Kind: ActionKindStop, Code: code, Why: fmt.Sprintf(format, args...)}
}

func run(step, target string) Action { return Action{Kind: ActionKindStep, Step: step, Target: target} }

func gate(f Facts, name string, pr PR) Action {
	switch pr.State {
	case "CLOSED":
		return stop(ExitFailure, "the %s PR #%d was closed without merging", name, pr.Number)
	case "MERGED":
		return stop(ExitFailure, "the %s PR #%d merged but origin/main does not show it: zn sync", name, pr.Number)
	}
	the := fmt.Sprintf("the %s PR #%d", name, pr.Number)
	why, outcome := "", ""
	switch {
	case name == GateRun && !slices.Contains(f.AutoMerge, name):
		why = fmt.Sprintf("ready to land: the run PR #%d is a human's to land (auto_merge does not name run): zn done %s, then zn dispatch %s again", pr.Number, f.ID, f.ID)
		outcome = OutcomeAwaitingLand
	case !slices.Contains(f.AutoMerge, name):
		why = the + " waits for a merge (dispatch.auto_merge leaves it to a human)"
	case pr.Draft && name != GateRun: // a layer's pull request stays a draft: zn done lands the raft, never GitHub
		why = the + " is a draft"
	case !pr.Green:
		why = the + " waits for green CI"
	case !pr.Mergeable:
		why = the + " is not mergeable"
	case pr.Judged != "":
		why = the + " waits for a human: " + pr.Judged
	case pr.Head == "":
		why = the + " waits for a human: its head commit is unknown"
	default:
		return Action{Kind: ActionKindMerge, Gate: name, PR: pr.Number, Target: f.ID, Head: pr.Head}
	}
	return Action{Kind: ActionKindStop, Code: ExitGate, Gate: name, PR: pr.Number, Why: why, Outcome: outcome}
}

// Next returns the next thing the chain does for an item. Stops come first: questions.md, a failed step, a review step that left an
// unharvested finding, a step that ended ok and moved nothing. Then its state decides.
func Next(f Facts) Action {
	if a, stopped := stopFirst(f); stopped {
		return a
	}
	if f.Last != nil && f.Last.Outcome == OutcomeOK {
		if why := movedNothing(f, f.Last.Step); why != "" {
			return stop(ExitFailure, "%s", why)
		}
	}
	switch f.Kind {
	case "none":
		if f.Description != "" {
			return run("z-ticket", "")
		}
		return stop(ExitFailure, "%s is not on origin/main", f.ID)
	case "issue":
		return nextIssue(f)
	}
	return nextRaft(f)
}

func stopFirst(f Facts) (a Action, stopped bool) {
	id := f.ID
	if id == "" {
		id = "new"
	}
	if f.Blocked != "" {
		if f.BlockedBy != "" {
			return stop(ExitUser, "%s waits on %s, which is blocked (%s): ./zn resolve %s <decision>", id, f.BlockedBy, f.Blocked, f.BlockedBy), true
		}
		return stop(ExitUser, "%s is blocked (%s): ./zn resolve %s <decision>", id, f.Blocked, id), true
	}
	if f.Questions {
		return stop(ExitUser, "needs the user: answer questions.md, then zn dispatch retry %s", id), true
	}
	if len(f.OpenHuman) > 0 {
		return stop(ExitUser, "needs the user: %[1]s has %[2]s under ## Open to the human with no ruling; rule on each in the document, then zn dispatch retry %[1]s", id, strings.Join(f.OpenHuman, ", ")), true
	}
	if f.StagedGate != "" && (f.Last == nil || (f.Last.Outcome != OutcomeTripwire && f.Last.Outcome != OutcomePausedMain && f.Last.Outcome != OutcomeNetwork)) {
		if f.StagedGate == GateRaft {
			return stop(ExitGate, "%[1]s is prepared in its stage and auto_merge leaves raft to a human: run zn publish --raft %[1]s", f.StagedID), true
		}
		return stop(ExitGate, "%[1]s is prepared in its stage and auto_merge leaves prep to a human: run zn publish --prep %[1]s, then zn approve %[1]s", f.StagedID), true
	}
	if f.Last == nil {
		return Action{}, false
	}
	switch last := *f.Last; {
	case last.Outcome == OutcomeTripwire && last.Step == StepMergeCheck:
		return stop(ExitTripwire, "a gate merge did not land on the main it was judged against (state.json names it): look at main, then run zn dispatch retry %s: nothing else clears it", id), true
	case last.Outcome == OutcomeTripwire:
		return stop(ExitTripwire, "%s tripped the wire: main or the main checkout moved in a way the dispatcher did not make (state.json names it); a human looks first, then runs zn dispatch retry %s: nothing else clears it", last.Step, id), true
	case last.Outcome == OutcomePausedMain:
		return stop(ExitPaused, "%s paused because origin/main received an unverified external commit (state.json names it); worktree preserved; run zn dispatch retry %s once main is checked", last.Step, id), true
	case last.Outcome == OutcomeNetwork:
		return stop(ExitFailure, "%s stopped on a transient network error (state.json names it); rerun zn dispatch %s once the network is back", last.Step, id), true
	case last.Outcome != OutcomeOK && !IsAwaitingOutcome(last.Outcome):
		return stop(ExitFailure, "%s ended %s: zn dispatch retry %s", last.Step, last.Outcome, id), true
	case slices.Contains(reviewSteps, last.Step) && len(f.Uncovered) > 0:
		return stop(ExitFailure, "%s left unharvested findings (%s): harvest them before the chain goes on", last.Step, strings.Join(f.Uncovered, "; ")), true
	}
	return Action{}, false
}

// movedNothing says why a step that ended ok did not move the item, "" when it did: the chain stops instead of running it again.
func movedNothing(f Facts, done string) string {
	issue, raft := f.Kind == "issue", f.Kind == "raft"
	switch {
	case done == "z-design" && issue && f.Status == "new":
		return fmt.Sprintf("z-design ended but %s is still new on origin/main: it claimed nothing", f.ID)
	case done == "z-design" && issue && f.Status == "preparing" && f.PR == nil:
		return fmt.Sprintf("z-design ended without opening %s's prep PR", f.ID)
	case done == "z-ready" && raft && f.Where == "backlog":
		return fmt.Sprintf("z-ready ended but %s is not active on origin/main", f.ID)
	case done == "z-ready" && issue && f.Raft == "":
		return fmt.Sprintf("z-ready ended but %s has no raft on origin/main", f.ID)
	case done == "z-run" && raft && f.Where == "active" && (f.PR == nil || f.PR.State != "OPEN") && !(f.ReadyToFinish && (len(f.Unapproved) > 0 || !slices.Contains(f.AutoMerge, GateRun))):
		return fmt.Sprintf("z-code ended but %s's top layer has no open pull request", f.ID)
	}
	return ""
}

func nextIssue(f Facts) Action {
	switch {
	case f.Where == "done":
		return stop(ExitDone, "%s is done", f.ID)
	case f.Status == "closed":
		return stop(ExitDone, "%s is closed (won't do): nothing to run", f.ID)
	case f.Raft != "" && (f.Where == "active" || f.Status == "prepared"):
		return run(StepFollow, f.Raft)
	case f.Status == "new" && f.Idea == "unchallenged" && f.Last != nil && f.Last.Step == "z-ticket":
		return stop(ExitDone, "%[1]s is captured; its idea is not challenged yet, so z-design waits: zn idea %[1]s, then zn dispatch %[1]s", f.ID)
	case f.Status == "new" && f.Idea == "unchallenged":
		return stop(ExitFailure, "%[1]s's idea is not challenged yet, so z-design cannot claim it: zn idea %[1]s first", f.ID)
	case f.Status == "new" || f.Status == "preparing" && f.OwnClaim:
		if f.PR != nil {
			return gate(f, GatePrep, *f.PR)
		}
		return run("z-design", f.ID)
	case f.Status == "preparing":
		return stop(ExitFailure, "%s is being prepared by another terminal", f.ID)
	case f.Status != "prepared" || f.Design != "ready":
		return stop(ExitFailure, "%s is %s with design: %s: nothing to run", f.ID, f.Status, f.Design)
	case f.PR != nil:
		return gate(f, GateRaft, *f.PR)
	case f.LocalRaft == "" && (f.Last == nil || f.Last.Step != "raft-plan"):
		return run("raft-plan", f.ID)
	case f.LocalRaft == "":
		return run("z-ready", f.ID)
	case f.Last == nil || f.Last.Step != "z-raft":
		return run("z-raft", f.LocalRaft)
	}
	return stop(ExitFailure, "%s is rafted but its rafting PR is not open", f.LocalRaft)
}

func prNum(pr *PR) int {
	if pr == nil {
		return 0
	}
	return pr.Number
}

func nextRaft(f Facts) Action {
	switch {
	case f.Where == "done":
		a := stop(ExitDone, "%s is done", f.ID)
		a.Step = StepFlush
		return a
	case f.Where == "backlog" && f.Status == "prepared":
		return run("z-ready", f.ID)
	case f.Where == "backlog":
		return stop(ExitFailure, "%s is %s in the backlog: z-raft prepares it first", f.ID, f.Status)
	case f.Where == "active" && f.ReadyToFinish && len(f.Unapproved) > 0:
		return Action{
			Kind:    ActionKindStop,
			Code:    ExitGate,
			Gate:    GateRun,
			PR:      prNum(f.PR),
			Outcome: OutcomeAwaitingApproval,
			Why:     AwaitingApprovalDetail(f.ID, f.Unapproved),
		}
	case f.PR != nil && f.PR.State == "OPEN" && (!f.PR.Draft || ranCode(f)):
		// the run PR is the top layer's, which stays a draft: once z-code ended ok, its draft state does not gate it
		return gate(f, GateRun, *f.PR)
	case f.Where == "active" && f.ReadyToFinish && !slices.Contains(f.AutoMerge, GateRun):
		return Action{
			Kind:    ActionKindStop,
			Code:    ExitGate,
			Gate:    GateRun,
			PR:      prNum(f.PR),
			Outcome: OutcomeAwaitingLand,
			Why:     AwaitingLandDetail(f.ID, prNum(f.PR)),
		}
	}
	return run("z-run", f.ID)
}

// ranCode says whether the chain's last step is z-run (the skill z-code) ended ok or awaiting human approve/land.
func ranCode(f Facts) bool {
	return f.Last != nil && f.Last.Step == "z-run" && (f.Last.Outcome == OutcomeOK || IsAwaitingOutcome(f.Last.Outcome))
}

// BlockCommand formats the exact ./zn block invocation for an issue or an active raft layer.
func BlockCommand(id, raft, reason string) string {
	if raft != "" {
		return fmt.Sprintf("./zn block %s %s --layer %s", raft, reason, id)
	}
	return fmt.Sprintf("./zn block %s %s", id, reason)
}

// NestedStop returns the escalation instruction for a nested step that cannot ask the user directly.
func NestedStop(id, raft string) string {
	if raft != "" {
		return fmt.Sprintf("only the step that started it can ask: write %s in %s's folder and run ./zn block %s <reason> --layer %s", escalation.FileName, raft, raft, id)
	}
	return fmt.Sprintf("only the step that started it can ask: write %s in %s's folder and run ./zn block %s <reason>", escalation.FileName, id, id)
}

// ResumeStep returns the step name that resumes work on f after a block is resolved.
func ResumeStep(f Facts) string {
	if f.Kind == "raft" {
		return "z-run"
	}
	if f.BlockedBy != "" || f.ResolvedBy != "" {
		return "z-raft"
	}
	return "z-design"
}
