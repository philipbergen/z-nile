package dispatch

import (
	"strings"
	"testing"

	"znile/internal/dispatch"
)

func TestC0250DispatchCLIBehavior(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md":      "---\nid: c0010\ntype: chore\ntitle: blocked item\nslug: blocked-item\nstatus: blocked-a-b-c\nblocked: design-gap\ndesign: draft\n---\n\n# c0010\n\n## Problem\nTest.\n",
		".trackers/z-nile/issues/c0010/escalation.md": "# Escalation: c0010\nItem: c0010\nReason: design-gap\nFrom: preparing\nActor: human:Ada\nWhen: 2026-12-20 03:00\n\n## Question\nWhich path?\n\n## What was tried\nTried A.\n\n## Open findings or error\nMissing B.\n\n## Options\n- retry: retry (recommended)\n\n## Resume\n./zn resolve c0010 retry --answer \"<your answer>\"\n",
	})

	// Chain stops with exit 3 naming resolve.
	got := r.run("c0010")
	r.expect(got, dispatch.ExitUser, "blocked", "./zn resolve c0010")

	// Retry refused while blocked (with or without --answer / --answer-file).
	for _, args := range [][]string{{"retry", "c0010"}, {"retry", "c0010", "--answer", "hi"}, {"retry", "c0010", "--answer-file", "x.md"}} {
		res := r.run(args...)
		if res.code == dispatch.ExitDone || !strings.Contains(res.out+res.err, "./zn resolve c0010") {
			t.Errorf("dispatch %v on blocked item: code=%d out=%q err=%q", args, res.code, res.out, res.err)
		}
	}

	// One-step run on blocked item starts nothing and exits 3.
	one := r.run("z-design", "c0010")
	r.expect(one, dispatch.ExitUser, "blocked", "./zn resolve c0010")
}
