package dispatch

import (
	"testing"

	"znile/internal/modelstep"
)

func TestE5_DesignReviewActiveIdeaFinding(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		".trackers/z-nile/rafts/active/R0010/R0010.md":  "---\nid: R0010\ntype: chore\nslug: r\nissues: [c0100]\nstatus: active-a-b-c\n---\n\n# R0010\n",
		".trackers/z-nile/issues/active/c0100/c0100.md": "---\nid: c0100\ntype: chore\nslug: added-finding\nraft: R0010\nwaits: approval\nfound: R0010 review\nidea: finding\ndesign: draft\nrisk: normal\nstatus: active-a-b-c\n---\n\n# c0100\n\n## Problem\n- p\n",
		".trackers/z-nile/issues/active/c0100/check.sh": "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n",
	})
	tree := r.author("R0010-e5")
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		r.write(req.StateDir+"/review.md", approved)
		return ended("ok", "done", 10)
	}
	r.expect(r.in(tree, nil, "zz-review", "c0100", "--cli", "claude", "--mode", "design"), 0, "design-review-001.md")
}
