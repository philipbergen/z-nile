// Package commit implements the native Go `./zn commit` command.
package commit

import (
	"context"
	"fmt"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/store"
)

const usageCommit = "usage: commit -m <msg> [--issue <id>]... [--phase build|code-review|deliver] [--model <id>]"

// Run executes `./zn commit` and returns its exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := runCommit(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "commit", err)
	}
	return 0
}

func runCommit(ctx context.Context, e guardutil.Env, args []string) error {
	_, opts := cli.ParseFlags(args, nil)
	msgList := opts["-m"]
	message := ""
	if len(msgList) > 0 {
		message = msgList[0]
	}
	if message == "" {
		return stateutil.CLIFail(usageCommit)
	}
	phase := "build"
	if pList := opts["--phase"]; len(pList) > 0 {
		phase = pList[0]
		switch phase {
		case "capture", "prep", "design-review":
			return stateutil.CLIFailf("%s is recorded with ./zn spend", phase)
		case "build", "code-review", "deliver":
		default:
			return stateutil.CLIFail("commit --phase is build, code-review or deliver")
		}
	}
	if len(opts["--tokens"]) > 0 || len(opts["--time"]) > 0 {
		fmt.Fprintln(e.Stderr, "commit: --time and --tokens are ignored; cost is measured")
	}
	modelName, err := deliveryutil.ModelOption("commit", opts)
	if err != nil {
		return err
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raft, err := stateutil.CurrentRaft(ctx, e.RepoRoot, e.Environ, tracker)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	// Every read below raises like legacy sh.git: a read git cannot give is never an empty branch or a clean tree.
	if raft == nil {
		branch, berr := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
		if berr != nil {
			return berr
		}
		return stateutil.CLIFailf("not on an active raft's branch (%s): run it in the raft's worktree (./zn worktree <R-id>)", branch)
	}

	// Lifecycle model guard before anything is staged.
	branch, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
	if err != nil {
		return err
	}
	parsedLayer, isLayer := guardutil.ParseLayer(branch)
	onLayer := isLayer && parsedLayer.Raft == raft.ID
	porcelain, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return err
	}
	reviewFile := deliveryutil.AddedReview(porcelain)
	addsReview := reviewFile != ""
	key := "commit-" + phase
	if addsReview {
		key = "commit-final-review"
	}
	targetID := raft.ID
	if onLayer && !addsReview {
		targetID = parsedLayer.Issue
	}
	refusal, err := model.Guard(ctx, e, key, targetID, &model.GuardExtra{
		Review: reviewFile,
		Flag:   modelName,
		Raft:   raft.ID,
		Phase:  phase,
	})
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if refusal != "" {
		return stateutil.CLIFail(refusal)
	}

	if phase == "code-review" && modelName != "" {
		if same := deliveryutil.ReviewNoteFor(e.RepoRoot, tracker, *raft, "build", modelName); same != "" {
			message = message + " " + same
		}
	}
	envMap := guardutil.EnvMap(e.Environ)
	if declared := deliveryutil.DeclaredNote(modelName, envMap); declared != "" {
		message = message + " " + declared
	}
	if !addsReview {
		if said := deliveryutil.SessionNote(modelName, envMap); said != "" {
			message = message + " " + said
		}
	}
	_, err = deliveryutil.RecordAndCommit(ctx, e, tracker, deliveryutil.RecordCommitInput{
		Raft:     *raft,
		Message:  message,
		IssueIDs: opts["--issue"],
		Phase:    phase,
		Model:    modelName,
	})
	return err
}
