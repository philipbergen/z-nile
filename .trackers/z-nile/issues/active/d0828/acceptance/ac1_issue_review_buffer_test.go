package d0828_acceptance_test

import (
	"strings"
	"testing"
)

func TestD0828AC1_IssueReviewMatchesMeasureBufferByIssueID(t *testing.T) {
	t.Parallel()

	t.Run("accepts issue-ID measure row", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.writeIssueReview("review-003")
		f.writeWT(".cache/measure.tsv", f.bufferRow("f0010", "review-003", reviewModel))
		out, errOut, code := f.runCommit("-m", "f0010: review-003", "--phase", "code-review", "--model", reviewModel)
		if code != 0 {
			t.Fatalf("expected commit of review-003 with issue-ID measure row to succeed, got code=%d out=%q err=%q", code, out, errOut)
		}
	})

	t.Run("refuses raft-ID-only measure row and cites --mode code", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		rel := f.writeIssueReview("review-004")
		f.writeWT(".cache/measure.tsv", f.bufferRow("R0010", "review-004", reviewModel))
		out, errOut, code := f.runCommit("-m", "f0010: review-004", "--phase", "code-review", "--model", reviewModel)
		if code == 0 {
			t.Fatalf("expected raft-ID-only measure row to be refused for %s, got out=%q err=%q", rel, out, errOut)
		}
		combined := out + errOut
		if !strings.Contains(combined, "zz-review f0010 --mode code") {
			t.Fatalf("expected refusal to cite 'zz-review f0010 --mode code', got %q", combined)
		}
	})
}
