package d0828_acceptance_test

import (
	"strings"
	"testing"
)

func TestD0828AC3_FinalAndDesignReviewUnchanged(t *testing.T) {
	t.Parallel()

	t.Run("final-review is not authorized by dispatch state.json alone", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		rel := f.writeFinalReview("final-review-001")
		f.writeDispatchState("R0010", "zz-review", "final", "ok", reviewModel)
		f.writeFiledLog("R0010", rel)
		out, errOut, code := f.runCommit("-m", "R0010: final-review-001", "--phase", "code-review", "--model", reviewModel)
		if code == 0 {
			t.Fatalf("expected final-review without measure.tsv row to remain refused, got out=%q err=%q", out, errOut)
		}
		if !strings.Contains(out+errOut, "zz-review R0010 --mode final") {
			t.Fatalf("expected final-review refusal to keep citing '--mode final', got %q", out+errOut)
		}
	})

	t.Run("final-review still succeeds with raft measure.tsv row", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.writeFinalReview("final-review-001")
		f.writeWT(".cache/measure.tsv", f.bufferRow("R0010", "final-review-001", reviewModel))
		if out, errOut, code := f.runCommit("-m", "R0010: final-review-001", "--phase", "code-review", "--model", reviewModel); code != 0 {
			t.Fatalf("expected final-review with raft measure.tsv row to pass, got code=%d out=%q err=%q", code, out, errOut)
		}
	})

	t.Run("design-review-001.md is not routed through code-review guard", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.writeWT(".trackers/z-nile/issues/active/f0010/design-review-001.md", "# Design Review 001\n\nVerdict: approve\n")
		out, errOut, code := f.runCommit("-m", "f0010: design-review-001", "--phase", "build")
		if code != 0 {
			t.Fatalf("expected design-review-001.md not to trigger review guard, got code=%d out=%q err=%q", code, out, errOut)
		}
	})
}
