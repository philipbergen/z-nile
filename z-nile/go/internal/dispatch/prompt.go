package dispatch

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"znile/internal/escalation"
	"znile/internal/handoff"
)

// ClosesDiff pairs one Closes: commit SHA with its git patch text for closing-raft review briefs.
type ClosesDiff struct {
	SHA  string
	Diff string
}

// PromptInput is what a model step's prompt names.
type PromptInput struct {
	Step        string
	ID          string // the item, "" for z-ticket
	Mode        string // zz-review's mode
	SkillPath   string
	Worktree    string
	StateDir    string        // where questions.md and review.md go
	PromptPath  string        // z-run: the raft's readied prompt.md
	Description string        // z-ticket: the user's words
	Project     string        // z-ticket: the project to capture into
	Round       int           // zz-review in design, code, or final mode: the round it files
	MinRound    int           // zz-review in final mode: first round number of this landing (default 1)
	Through     string        // zz-review in final mode: optional --through <issue> landing limit
	Marked      bool          // zz-review in final mode: true when the raft carries layers: reviewed (trace-NNN.md)
	Light       bool          // ignored: the final brief is in every final review's prompt
	Lapsed      string        // a final review: why the raft, readied as light, is not light at its tip
	Staged      bool          // a tracker-only step that works from the main checkout, which Worktree then names (f0618)
	StageDir    string        // a staged step: the item's stage, "" when its command opens one
	Exchange    *ExchangeInfo // optional ordered message exchange for re-runs, captures, and nested steps
	ClosesDiffs []ClosesDiff
}

// the checks of zz-review's Code mode, which every final review applies
var codeChecks = []string{
	"Correctness",
	"Sequestration",
	"Weak tests",
	"Design adherence",
	"Architecture rules",
	"Performance",
	"Judged criteria",
	"Repository safety",
	"Everything in the first round",
	"Lessons",
	"ruling line",
	"Bounded commands",
	"Overrides",
	"Mutants",
	"Avoid list",
	"Taste",
}

// CodeChecks returns the names of the checks every final review applies.
func CodeChecks() []string { return slices.Clone(codeChecks) }

// FinalBrief is what a raft's one adversarial review covers; the worker's action says the same.
func FinalBrief(id string) string {
	return fmt.Sprintf(" This final review is the raft's one adversarial review: no per-layer code review is run. It covers the code as well as the fit to the idea. Read the diff (git diff origin/main...HEAD) and the tests, not only trace.md, apply every check of zz-review's Code checks to it (%s) and record them in final-review-NNN.md. For each ticket with no passing design-review-NNN.md (an easy ticket's short note, or a normal ticket whose designer skipped the review), judge its design with zz-review design mode's checks; and if the ticket needs more than it has, say so with a line in the review: an easy ticket that is not easy, Level: normal or Level: risky; a ticket that needs a design review, Level: risky (in a raft of several tickets name the ticket: Level: <ticket> <level>). A line below the ticket's own level raises nothing, and one at it raises only a ticket that has just a short note. Run it on a model other than the one that built it (zn model final-review --for %s names it). Rounds follow the code maximum of the raft's highest level.",
		strings.Join(codeChecks, ", "), id)
}

// ClosingBrief renders closing-raft instructions and fenced diffs for code-review and final-review briefs.
func ClosingBrief(diffs []ClosesDiff) string {
	if len(diffs) == 0 {
		return ""
	}
	shas := make([]string, 0, len(diffs))
	for _, d := range diffs {
		shas = append(shas, d.SHA)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\nThis is a closing raft covering already-merged commits on origin/main. Read every diff below and record a top-level `Read: %s` line in your review listing every Closes: commit you read.\n", strings.Join(shas, ", "))
	for _, d := range diffs {
		fence := fenceFor(d.Diff)
		fmt.Fprintf(&b, "\n### Merged commit %s\n%sdiff\n%s", d.SHA, fence, d.Diff)
		if !strings.HasSuffix(d.Diff, "\n") {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%s\n", fence)
	}
	return b.String()
}

func fenceFor(text string) string {
	maxRun := 0
	cur := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '`' {
			cur++
			if cur > maxRun {
				maxRun = cur
			}
		} else {
			cur = 0
		}
	}
	n := max(4, maxRun+1)
	return strings.Repeat("`", n)
}

// LapsedNote tells the final review of a raft readied as light what the light rule measured at its tip.
func LapsedNote(why string) string {
	return fmt.Sprintf(" This raft was readied as light (zn ready <issue> on an easy ticket) and is not light at its tip: %s. Judge whether its ticket is still easy, and raise it with a Level line if it is not.", why)
}

// LaterRule is what a review round after the first reads and may raise.
func LaterRule(prevReview, prevRefute string) string {
	return fmt.Sprintf("Round 1 reviewed everything: this round only checks the answers. Read %s and %s; check that each fix is real and broke nothing in the lines it touched, accept or re-raise each refutation, and raise a new finding only for a defect in those changes or one round 1 could not have seen. Also re-check any acceptance/ diff against origin/main and restate unfenced `Acceptance audit:` lines for every adapted file in this round's review.", prevReview, prevRefute)
}

// task is the prompt's sentence for the step itself. It names the skill's file, which every CLI reads itself, and pastes nothing of it.
func task(in PromptInput) string {
	check := fmt.Sprintf("Before you end, run `zn lessons --check-review %s/review.md` and fix every problem it names.", in.StateDir)
	switch {
	case in.Step == "z-ticket":
		into := ""
		if in.Project != "" {
			into = fmt.Sprintf(" in the %s project", in.Project)
		}
		return fmt.Sprintf("Read `%s` and follow it to capture this as one issue%s: \"%s\".", in.SkillPath, into, in.Description)
	case in.Step == "z-run":
		path := in.PromptPath
		if path == "" {
			if in.StateDir != "" {
				path = filepath.Join(in.StateDir, "prompt.md")
			} else {
				path = fmt.Sprintf("zn prompt %s", in.ID)
			}
		}
		return fmt.Sprintf("Read `%s` and follow it for %s: its input is the raft's prompt, `%s`; read the whole file first.", in.SkillPath, in.ID, path)
	case in.Step == review && in.Mode == "final":
		lapsed := ""
		if in.Lapsed != "" {
			lapsed = LapsedNote(in.Lapsed)
		}
		throughFlag := ""
		if in.Through != "" {
			throughFlag = " --through " + in.Through
		}
		traceOut := "trace.md"
		if in.Marked {
			traceOut = "trace-NNN.md"
		}
		return fmt.Sprintf("Read `%[1]s` and act as the clean adversarial reviewer of %[2]s in final mode. The skeleton is from `zn trace %[2]s%[7]s`. Fill it at `%[3]s/trace.md`, then verify with `zn trace %[2]s%[7]s --check --file %[3]s/trace.md`: a stale line names a commit that came after the table. Write your review to `%[3]s/review.md` and nothing else: the dispatcher numbers both and moves them into place as `final-review-NNN.md` and `%[8]s`.%[4]s%[5]s %[6]s%[9]s",
			in.SkillPath, in.ID, in.StateDir, FinalBrief(in.ID), lapsed, check, throughFlag, traceOut, ClosingBrief(in.ClosesDiffs))
	case in.Step == review && in.Mode == "code":
		return fmt.Sprintf("Read `%[1]s` and act as the clean adversarial reviewer of %[2]s in code mode (per-layer review of a risk: risky layer). Include `Verdict:` and `Inputs: <commit sha>` lines and do NOT write `Commit:` or `Patch:` lines (the dispatcher stamps them). Write your review to `%[3]s/review.md` and nothing else: the dispatcher numbers and stamps it into `%[2]s`'s folder as `review-NNN.md`. %[4]s%[5]s",
			in.SkillPath, in.ID, in.StateDir, check, ClosingBrief(in.ClosesDiffs))
	case in.Step == review:
		mode := in.Mode
		if mode == "" {
			mode = "design"
		}
		return fmt.Sprintf("Read `%s` and act as the clean adversarial reviewer of %s in %s mode. Write your review to `%s/review.md` and nothing else: the dispatcher numbers it and moves it into place as that mode's file (`design-review-NNN.md`). %s",
			in.SkillPath, in.ID, mode, in.StateDir, check)
	}
	return fmt.Sprintf("Read `%s` and follow it for %s.", in.SkillPath, in.ID)
}

// Prompt returns the prompt of a model step.
func Prompt(in PromptInput) string {
	what := task(in)
	if in.Step == "z-run" { // f0627: the raft's step reads the last worker's handoff and leaves its own
		what += " " + handoff.ReadFirst + " " + handoff.WriteAtStop
	}
	if in.Step == review && in.Mode != "raft" {
		minR := max(1, in.MinRound)
		if in.Round > minR {
			kind := "design"
			if in.Mode == "final" {
				kind = "final"
			}
			previous := func(file string) string { return fmt.Sprintf("%s-%s-%03d.md", kind, file, in.Round-1) }
			what += fmt.Sprintf(" This is round %d, not round 1. %s", in.Round-(minR-1), LaterRule(previous("review"), previous("refute")))
		}
	}
	item := ""
	if in.ID != "" {
		item = " for " + in.ID
	}
	lines := []string{
		fmt.Sprintf("You are running the z-nile step %s%s, headless and unattended, under zn dispatch.", in.Step, item),
	}
	if para := exchangeParagraph(in.Exchange); para != "" {
		lines = append(lines, para)
	}
	var stopLine string
	if in.Step == "z-ticket" {
		stopLine = fmt.Sprintf("Nobody will answer a question. Missing credentials, `REPOSITORY CHANGED` tripwires, and red `main` stop immediately. Before any other block, enumerate 2 to 3 concrete alternatives with plain-English trade-offs and a recommendation; proceed autonomously if one satisfies the contract without cutting scope. When a decision still needs the user (a scope change, a missing credential), write `%s/questions.md`, one `## Q<n>` heading per question with the options and what each costs (including those 2 to 3 concrete alternatives, plain-English trade-offs, and your recommendation for non-credential, non-tripwire blocks), and stop. Word each question and option as the `## Choice prompts` section of `z-nile/skills/zz-rules/SKILL.md` says. A review that leaves a refutation or an unclosed high is not a guess: write `## Open to the human` in the item's document, one bullet per finding (`- F2: <finding>. Answer: <your answer>. Decision: <what the human must decide>`; for a review after round 1 of its kind, name its file: `- final-review-002 F2: ...`), do not rule on it yourself, and stop.", in.StateDir)
	} else {
		layerHint := ""
		if in.Step == "z-run" {
			layerHint = " (with `--layer <issue>` for a raft)"
		}
		stopLine = fmt.Sprintf("Nobody will answer a question. Missing credentials, `REPOSITORY CHANGED` tripwires, and red `main` stop immediately. Before any other block, enumerate 2 to 3 concrete alternatives with plain-English trade-offs and a recommendation; proceed autonomously if one satisfies the contract without cutting scope. When a decision still needs the user (a scope change, a missing credential, a design gap, review rounds exhausted, or a repeated red gate), write `%s` in the item's folder with `Stage:` (`design|implementation|verification|merge`, plus `Avoidable:` and `Avoidable reason:` for `design`, and `Check cost:` when asking about a required check's cost) and run `./zn block %s <reason> --stage <stage>`%s, and stop. Word each question and option as the `## Choice prompts` section of `z-nile/skills/zz-rules/SKILL.md` says. Under `zn dispatch` do not run `./zn done`: when a raft is fully built, green, and its final review is approved and only human `zn approve` or `zn done` remains, end the step cleanly with a `Ready to merge` comment so the dispatcher records `outcome: \"awaiting-approval\"` or `outcome: \"awaiting-land\"`. A review that leaves a refutation or an unclosed high is not a guess: write `## Open to the human` in the item's document, one bullet per finding (`- F2: <finding>. Answer: <your answer>. Decision: <what the human must decide>`; for a review after round 1 of its kind, name its file: `- final-review-002 F2: ...`), do not rule on it yourself, and stop.", escalation.FileName, in.ID, layerHint)
	}
	lines = append(lines,
		what,
		"Search with `zn lessons <terms>` when you are about to do something a lesson might cover.",
		where(in),
		stopLine,
		"Never merge a pull request and never push to main yourself: the dispatcher merges at its gates, and `git` and `gh` refuse.",
		"Do not pass --time or --tokens. The dispatcher records this session's wall, CPU, tokens and model.",
	)
	return strings.Join(lines, "\n") + "\n"
}

func exchangeParagraph(ex *ExchangeInfo) string {
	if ex == nil {
		return ""
	}
	var parts []string
	if len(ex.Files) > 0 {
		_, firstKind, _ := ParseExchangeName(ex.Files[0])
		_, lastKind, _ := ParseExchangeName(ex.Files[len(ex.Files)-1])
		switch {
		case len(ex.Files) == 1 && firstKind == "ask":
			parts = append(parts, fmt.Sprintf("The user's own request, word for word, is in `%s/%s`. No step has asked the user anything yet.", ex.Dir, ex.Files[0]))
		case ex.AskStep != "" && ex.AskStep == ex.LastStep:
			tail := "the last file is the user's reply; do not ask again what it settles."
			switch {
			case lastKind == "question":
				tail = "the last file is your question and it has no reply."
			case ex.ReplyKind == "no-reply" || ex.ReplyKind == "withdrawn":
				tail = "the last file records no reply; your question stands unanswered."
			case ex.ReplyKind == "unknown-reply":
				tail = "the reply is unknown; read the answer in the question file."
			}
			parts = append(parts, fmt.Sprintf("This is a re-run; the messages exchanged with the user so far are in `%s` (%s); %s", ex.Dir, strings.Join(ex.Files, ", "), tail))
		default:
			parts = append(parts, fmt.Sprintf("Earlier steps of this run have already exchanged messages with the user in `%s` (%s). They settle those steps' questions, not yours: an approval there is not an answer to a question you must ask the user.", ex.Dir, strings.Join(ex.Files, ", ")))
		}
	}
	if ex.Parent != nil && len(ex.Parent.Files) > 0 {
		_, firstKind, _ := ParseExchangeName(ex.Parent.Files[0])
		if len(ex.Parent.Files) == 1 && firstKind == "ask" {
			parts = append(parts, fmt.Sprintf("The run that started this step keeps the user's own request in `%s/%s`. No step of that run has asked the user anything yet. You only read it.", ex.Parent.Dir, ex.Parent.Files[0]))
		} else {
			parts = append(parts, fmt.Sprintf("The run that started this step has exchanged messages with the user in `%s` (%s); an answer there may settle a question you asked before. You only read it.", ex.Parent.Dir, strings.Join(ex.Parent.Files, ", ")))
		}
	}
	return strings.Join(parts, " ")
}

// where is the line that says where a step works: its worktree, or for a tracker-only step (f0618) the main checkout,
// which it reads and never edits, and the stage that holds the only files it writes.
func where(in PromptInput) string {
	if !in.Staged {
		return fmt.Sprintf("Work only in `%s`: it is your working directory. Never edit the main checkout.", in.Worktree)
	}
	if in.Step == review {
		return fmt.Sprintf("Run `zn` in `%s`: it is your working directory, the main checkout, which you read and never edit. The item you review is in its stage, `%s` (`$ZN_STAGE_DIR`); write only your review, where this prompt says.", in.Worktree, in.StageDir)
	}
	land := "`zn publish --prep " + in.ID + "`"
	switch {
	case in.Step == "z-ticket":
		land = "`zn publish --capture <id>`"
	case in.Step == "z-raft" || strings.HasPrefix(in.ID, "R"):
		land = "`zn publish --raft <R-id>`"
	}
	stage := "the stage its command opens under `.cache/plumbing/<id>/` (`zn idea <id>` or `zn stage <id>` for an issue, `zn new raft` prints a raft's)"
	if in.StageDir != "" {
		stage = fmt.Sprintf("its stage, `%s` (`$ZN_STAGE_DIR`)", in.StageDir)
	}
	return fmt.Sprintf("Run `zn` in `%s`: it is your working directory, the main checkout, which you read and never edit. The item's files are in %s, the only folder you write; publish it with %s, which goes through the run's broker.", in.Worktree, stage, land)
}
