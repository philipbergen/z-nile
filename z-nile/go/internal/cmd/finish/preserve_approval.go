package finish

import (
	"context"
	"path"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
)

type preservedApproval struct {
	relPath string
	message string
}

// findPreservableApproval checks whether base..saved contains a "tracker: approve " commit
// touching <issueDir>/approval.md whose approval is still valid for the files under
// <issueDir>/acceptance/ (excluding watch.txt, which finish regenerates).
// Returns ok=false when no such commit exists, approval.md was modified after that commit,
// or any non-watch.txt file under acceptance/ changed after that commit.
func findPreservableApproval(ctx context.Context, repoRoot string, environ []string, base, saved, issueDir string) (preservedApproval, bool) {
	relDir := strings.TrimSuffix(strings.TrimPrefix(issueDir, "./"), "/")
	approvalRel := path.Join(relDir, "approval.md")
	acceptanceRel := path.Join(relDir, "acceptance")
	watchRel := path.Join(acceptanceRel, "watch.txt")

	logOut, err := deliveryutil.Git(ctx, repoRoot, environ, "log", "--format=%H%x00%s", base+".."+saved, "--", approvalRel)
	if err != nil || strings.TrimSpace(logOut) == "" {
		return preservedApproval{}, false
	}

	approveSHA := ""
	for _, line := range strings.Split(strings.TrimSpace(logOut), "\n") {
		sha, subj, ok := strings.Cut(line, "\x00")
		if !ok || sha == "" {
			continue
		}
		if strings.HasPrefix(subj, "tracker: approve ") {
			approveSHA = sha
			break
		}
	}
	if approveSHA == "" {
		return preservedApproval{}, false
	}

	// Refuse to replay if approval.md itself was edited after the approval commit.
	if appDiff, err := deliveryutil.Git(ctx, repoRoot, environ, "diff", "--name-only", approveSHA, saved, "--", approvalRel); err != nil || strings.TrimSpace(appDiff) != "" {
		return preservedApproval{}, false
	}

	// Refuse to replay if any acceptance/ file other than watch.txt changed after the approval commit.
	accDiff, err := deliveryutil.Git(ctx, repoRoot, environ, "diff", "--name-only", approveSHA, saved, "--", acceptanceRel)
	if err != nil {
		return preservedApproval{}, false
	}
	for _, f := range strings.Split(strings.TrimSpace(accDiff), "\n") {
		f = strings.TrimSpace(f)
		if f == "" || f == watchRel {
			continue
		}
		return preservedApproval{}, false
	}

	msgOut, err := deliveryutil.Git(ctx, repoRoot, environ, "log", "-1", "--format=%B", approveSHA)
	if err != nil || strings.TrimSpace(msgOut) == "" {
		return preservedApproval{}, false
	}

	return preservedApproval{
		relPath: approvalRel,
		message: strings.TrimSpace(msgOut),
	}, true
}

// unstageApprovalForBase resets approvalRel in the index to base (or removes it from the index
// when it did not exist at base) so the squashed layer commit does not swallow approval.md.
func unstageApprovalForBase(ctx context.Context, repoRoot string, environ []string, base, approvalRel string) error {
	_, _, catCode, catErr := cli.GitRun(ctx, repoRoot, environ, "cat-file", "-e", base+":"+approvalRel)
	if catErr == nil && catCode == 0 {
		if out, errOut, code, err := cli.GitRun(ctx, repoRoot, environ, "reset", "--quiet", base, "--", approvalRel); err != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"reset", "--quiet", base, "--", approvalRel}, code, out, errOut, err)
		}
		return nil
	}
	if out, errOut, code, err := cli.GitRun(ctx, repoRoot, environ, "rm", "--cached", "--quiet", "--ignore-unmatch", "--", approvalRel); err != nil || code != 0 {
		return deliveryutil.GitFailure([]string{"rm", "--cached", "--quiet", "--ignore-unmatch", "--", approvalRel}, code, out, errOut, err)
	}
	return nil
}

// replayPreservedApproval writes content back to approvalRel and commits it as a separate
// trailing commit with its original "tracker: approve ..." message.
func replayPreservedApproval(ctx context.Context, repoRoot string, environ []string, p preservedApproval) error {
	if out, errOut, code, err := cli.GitRun(ctx, repoRoot, environ, "add", "--", p.relPath); err != nil || code != 0 {
		return deliveryutil.GitFailure([]string{"add", "--", p.relPath}, code, out, errOut, err)
	}
	if out, errOut, code, err := cli.GitRun(ctx, repoRoot, environ, "commit", "--quiet", "-m", p.message, "--", p.relPath); err != nil || code != 0 {
		return deliveryutil.GitFailure([]string{"commit", "--quiet", "-m", p.message, "--", p.relPath}, code, out, errOut, err)
	}
	return nil
}
