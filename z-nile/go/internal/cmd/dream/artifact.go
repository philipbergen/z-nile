package dream

import (
	"context"
	"fmt"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	rules "znile/internal/dream"
	"znile/internal/gitx"
)

func (r *run) dreamLogCheckedOutWorktree() string {
	out, code := r.git("worktree", "list", "--porcelain")
	if code != 0 {
		return ""
	}
	curWT := ""
	for _, line := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			curWT = strings.TrimSpace(p)
		} else if strings.TrimSpace(line) == "branch "+rules.DreamLogRef {
			return curWT
		}
	}
	return ""
}

func (r *run) commitArtifact(date, since, redactedReport string, metrics rules.RunMetrics) (string, error) {
	if wt := r.dreamLogCheckedOutWorktree(); wt != "" {
		return "", fmt.Errorf("%s is checked out in worktree %s", rules.DreamLogRef, wt)
	}
	oldOID := ""
	if out, code := r.git("rev-parse", "--verify", "--quiet", rules.DreamLogRef+"^{commit}"); code == 0 {
		oldOID = strings.TrimSpace(out)
	}
	reportPath := rules.DreamArtifactDir + "/" + date + ".md"
	prevReport, prevSpend := "", ""
	if oldOID != "" {
		if out, code := r.git("show", oldOID+":"+reportPath); code == 0 {
			prevReport = out
		}
		if out, code := r.git("show", oldOID+":"+rules.DreamSpendPath); code == 0 {
			prevSpend = out
		}
	}
	metrics.Added, metrics.Removed = rules.DiffLines(prevReport, redactedReport)
	newSpend, err := rules.AppendSpendTSV(prevSpend, metrics)
	if err != nil {
		return "", err
	}
	changes := []gitx.TreeChange{
		{Path: reportPath, Content: []byte(redactedReport), Mode: "100644"},
		{Path: rules.DreamSpendPath, Content: []byte(newSpend), Mode: "100644"},
	}
	treeSHA, err := gitx.BuildTreeEnv(r.ctx, r.root, r.environ, oldOID, changes)
	if err != nil {
		return "", fmt.Errorf("build dream-log tree: %w", err)
	}
	var parents []string
	if oldOID != "" {
		parents = []string{oldOID}
	}
	msg := fmt.Sprintf("dream: %s (%s)\n", date, since)
	newOID, err := gitx.CommitTreeParentsEnv(r.ctx, r.root, r.environ, treeSHA, parents, msg, gitx.CommitIdentity{})
	if err != nil {
		return "", fmt.Errorf("commit dream-log tree: %w", err)
	}
	expectedOld := oldOID
	if expectedOld == "" {
		expectedOld = gitx.ZeroOID
	}
	if _, errOut, code, runErr := cli.GitRun(r.ctx, r.root, r.environ, "update-ref", rules.DreamLogRef, newOID, expectedOld); code != 0 {
		detail := strings.TrimSpace(errOut)
		if detail == "" && runErr != nil {
			detail = runErr.Error()
		}
		return "", fmt.Errorf("update %s: %s", rules.DreamLogRef, detail)
	}
	shortSHA := newOID
	if len(shortSHA) > 10 {
		shortSHA = shortSHA[:10]
	}
	r.pushDreamLog()
	return shortSHA, nil
}

func (r *run) pushDreamLog() {
	if !cli.HasOrigin(r.ctx, r.root, r.environ) {
		return
	}
	if envGet(r.environ, "PICKMAN_PUBLISH") == "0" || envGet(r.environ, "ZN_DREAM_PUSH") == "0" {
		return
	}
	pushCtx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()
	_, errOut, code, err := cli.GitRun(pushCtx, r.root, r.environ, "push", "origin", rules.DreamLogRef+":"+rules.DreamLogRef)
	if code != 0 {
		detail := strings.TrimSpace(errOut)
		if detail == "" && err != nil {
			detail = err.Error()
		}
		if r.stderr != nil {
			fmt.Fprintf(r.stderr, "dream: warning: could not push dream-log: %s\n", detail)
		}
	}
}
