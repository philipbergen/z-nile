// f0618 AC3: zn approve of an origin/main design records and publishes with no .worktree/.approve-<id>, brings the
// main checkout up so --check sees it at once, keeps an unpublished approval in refs/zn/pending-approve/<id> for
// --publish (which the queue shows), drops a stale pending ref, applies a ruling run with no worktree, and refuses a
// design that is prepared only in a stage, naming `./zn land --prep <id>`.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/porttest, with porttest_helpers_test.go.
package porttest

import (
	"strings"
	"testing"
)

const f18Pending = "refs/zn/pending-approve/c0011"

func TestF0618AC3_ApproveOnMain(t *testing.T) {
	f := f18Fx(t, "approve-main")
	f.engine()
	code, _ := f18Zn(f, step{tty: true, args: []string{"approve", "c0011"}})
	f18Expect(f, code == 0, "zn approve c0011: exit %d", code)
	_, ok := f18Show(f, "main", portItems+"c0011/approval.md")
	f18Expect(f, ok, "origin has no approval of c0011")
	f18NoWorktree(f, "zn approve")
	f18Current(f, "zn approve")
	code, _ = f18Zn(f, one("approve", "c0011", "--check")) // no pull by hand in between
	f18Expect(f, code == 0, "zn approve --check right after the approval: exit %d", code)
}

func TestF0618AC3_ApprovePendingRef(t *testing.T) {
	f := f18Fx(t, "approve-pending")
	f.engine()
	f.git(f.origin, "config", "receive.hideRefs", "refs/heads/main") // origin takes no push to main
	_, said := f18Zn(f, step{tty: true, args: []string{"approve", "c0011"}})
	f18Expect(f, f18Ref(f, f.main, f18Pending) != "", "no %s after an approval that could not publish", f18Pending)
	f18Expect(f, strings.Contains(said, "./zn approve c0011 --publish"), "the failed publish does not name the retry")
	f18NoWorktree(f, "an unpublished approval")

	code, queue := f18Zn(f, one("approve", "--queue"))
	f18Expect(f, code == 0, "zn approve --queue: exit %d", code)
	line := ""
	for _, l := range strings.Split(queue, "\n") {
		if strings.Contains(l, "c0011") {
			line = l
		}
	}
	f18Expect(f, line != "" && !strings.Contains(line, "no approval") && strings.Contains(line, "--publish"), "the queue hides the pending approval: %q", line)

	f.git(f.origin, "config", "--unset", "receive.hideRefs")
	code, _ = f18Zn(f, step{tty: true, args: []string{"approve", "c0011", "--publish"}})
	f18Expect(f, code == 0, "zn approve --publish: exit %d", code)
	_, ok := f18Show(f, "main", portItems+"c0011/approval.md")
	f18Expect(f, ok, "--publish did not publish the approval")
	f18Expect(f, f18Ref(f, f.main, f18Pending) == "", "--publish left %s", f18Pending)
	f18NoWorktree(f, "zn approve --publish")
	code, _ = f18Zn(f, one("approve", "c0011", "--check"))
	f18Expect(f, code == 0, "--check after --publish: exit %d", code)
}

func TestF0618AC3_ApproveStalePendingRef(t *testing.T) {
	f := f18Fx(t, "approve-stale")
	f.engine()
	f18Zn(f, step{tty: true, env: []string{"PICKMAN_PUBLISH=0"}, args: []string{"approve", "c0011"}})
	stale := f18Ref(f, f.main, f18Pending)
	f18Expect(f, stale != "", "PICKMAN_PUBLISH=0 left no %s", f18Pending)
	doc := f.read(f.main + "/" + portItems + "c0011/c0011.md")
	f.elsewhere(map[string]string{portItems + "c0011/c0011.md": strings.Replace(doc, "One small change in", "One smaller change in", 1)})
	f.git(f.main, "pull", "-q", "--ff-only")

	code, said := f18Zn(f, step{tty: true, args: []string{"approve", "c0011", "--publish"}})
	f18Expect(f, code != 0 && strings.Contains(said, "has no recorded approval to publish"), "--publish published an approval of a design that changed since")
	_, ok := f18Show(f, "main", portItems+"c0011/approval.md")
	f18Expect(f, !ok, "a stale approval reached origin")

	code, _ = f18Zn(f, step{tty: true, args: []string{"approve", "c0011"}})
	f18Expect(f, code == 0, "a fresh approval after a stale pending ref: exit %d", code)
	f18Expect(f, f18Ref(f, f.main, f18Pending) == "", "the stale %s is still there", f18Pending)
	approval, ok := f18Show(f, "main", portItems+"c0011/approval.md")
	f18Expect(f, ok && approval != "", "the fresh approval did not publish")
	code, _ = f18Zn(f, one("approve", "c0011", "--check"))
	f18Expect(f, code == 0, "--check of the fresh approval: exit %d", code)
	f18NoWorktree(f, "the fresh approval")
}

func TestF0618AC3_ApproveApply(t *testing.T) {
	f := f18Fx(t, "approve-apply")
	f.engine()
	f18Zn(f, one("approve", "--queue"))
	run := f.approvalRun()
	f18Zn(f, one("approve", "--ruling", run, "c0011", "approve"))
	code, _ := f18Zn(f, step{tty: true, args: []string{"approve", "--apply", run}})
	f18Expect(f, code == 0, "zn approve --apply: exit %d", code)
	_, ok := f18Show(f, "main", portItems+"c0011/approval.md")
	f18Expect(f, ok, "--apply did not publish the approval")
	f18NoWorktree(f, "zn approve --apply")
	f18Current(f, "zn approve --apply")
}

func TestF0618AC3_ApproveStagedPrep(t *testing.T) {
	f := f18Fx(t, "approve-staged")
	f.engine()
	f18IdeaReview(f, "c0010")
	code, _ := f18Zn(f, one("status", "c0010", "preparing"))
	f18Expect(f, code == 0, "zn status c0010 preparing in the main checkout: exit %d", code)
	code, _ = f18Zn(f, one("stage", "c0010", "--kind", "prep"))
	f18Expect(f, code == 0, "zn stage c0010: exit %d", code)
	staged := f.main + "/.cache/plumbing/c0010/" + portItems + "c0010/c0010.md"
	f.write(staged, strings.Replace(f.read(staged), "design: draft", "design: ready", 1))
	code, said := f18Zn(f, step{tty: true, args: []string{"approve", "c0010"}})
	f18Expect(f, code != 0 && strings.Contains(said, "./zn land --prep c0010"), "a design prepared only in its stage was approved, or the refusal does not name ./zn land --prep c0010")
	_, ok := f18Show(f, "main", portItems+"c0010/approval.md")
	f18Expect(f, !ok, "an approval of an unlanded design reached origin")
	f18NoWorktree(f, "the refused approval")
}
