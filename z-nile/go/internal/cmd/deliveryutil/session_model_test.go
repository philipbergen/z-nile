package deliveryutil

import (
	"reflect"
	"testing"
)

func TestAddedReviewTargets(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		porcelain string
		want      []ReviewTarget
		wantStem  string
		wantIssue string
	}{
		{
			name:      "untracked active issue review",
			porcelain: "?? .trackers/z-nile/issues/active/f0010/review-003.md\n",
			want: []ReviewTarget{
				{Stem: "review-003", IssueID: "f0010", Path: ".trackers/z-nile/issues/active/f0010/review-003.md"},
			},
			wantStem:  "review-003",
			wantIssue: "f0010",
		},
		{
			name:      "added backlog issue review without active segment",
			porcelain: "A  .trackers/z-nile/issues/d0828/review-001.md\n",
			want: []ReviewTarget{
				{Stem: "review-001", IssueID: "d0828", Path: ".trackers/z-nile/issues/d0828/review-001.md"},
			},
			wantStem:  "review-001",
			wantIssue: "d0828",
		},
		{
			name:      "AM chore issue review",
			porcelain: "AM issues/active/c0123/review-002.md\n",
			want: []ReviewTarget{
				{Stem: "review-002", IssueID: "c0123", Path: "issues/active/c0123/review-002.md"},
			},
			wantStem:  "review-002",
			wantIssue: "c0123",
		},
		{
			name:      "done issue review never sets IssueID",
			porcelain: "A  .trackers/z-nile/issues/done/f0010/review-001.md\n",
			want: []ReviewTarget{
				{Stem: "review-001", IssueID: "", Path: ".trackers/z-nile/issues/done/f0010/review-001.md"},
			},
			wantStem:  "review-001",
			wantIssue: "",
		},
		{
			name:      "final review leaves IssueID empty",
			porcelain: "?? .trackers/z-nile/rafts/active/R0010/final-review-001.md\n",
			want: []ReviewTarget{
				{Stem: "final-review-001", IssueID: "", Path: ".trackers/z-nile/rafts/active/R0010/final-review-001.md"},
			},
			wantStem:  "final-review-001",
			wantIssue: "",
		},
		{
			name:      "design review is ignored",
			porcelain: "?? .trackers/z-nile/issues/active/f0010/design-review-001.md\n",
			want:      nil,
			wantStem:  "",
			wantIssue: "",
		},
		{
			name:      "rename-in uses destination path",
			porcelain: "R  draft.md -> .trackers/z-nile/issues/active/f0010/review-004.md\n",
			want: []ReviewTarget{
				{Stem: "review-004", IssueID: "f0010", Path: ".trackers/z-nile/issues/active/f0010/review-004.md"},
			},
			wantStem:  "review-004",
			wantIssue: "f0010",
		},
		{
			name:      "rename-out is ignored",
			porcelain: "R  .trackers/z-nile/issues/active/f0010/review-004.md -> notes/old.md\n",
			want:      nil,
			wantStem:  "",
			wantIssue: "",
		},
		{
			name:      "copy-in uses quoted destination path",
			porcelain: "C  \"src draft.md\" -> \".trackers/z-nile/issues/active/f0010/review-005.md\"\n",
			want: []ReviewTarget{
				{Stem: "review-005", IssueID: "f0010", Path: ".trackers/z-nile/issues/active/f0010/review-005.md"},
			},
			wantStem:  "review-005",
			wantIssue: "f0010",
		},
		{
			name:      "modified and deleted lines are ignored",
			porcelain: " M .trackers/z-nile/issues/active/f0010/review-001.md\nM  .trackers/z-nile/rafts/active/R0010/final-review-001.md\nD  .trackers/z-nile/issues/active/f0010/review-002.md\n D .trackers/z-nile/issues/active/f0010/review-003.md\n",
			want:      nil,
			wantStem:  "",
			wantIssue: "",
		},
		{
			name:      "staged add in second status column",
			porcelain: " A .trackers/z-nile/issues/active/f0010/review-006.md\n",
			want: []ReviewTarget{
				{Stem: "review-006", IssueID: "f0010", Path: ".trackers/z-nile/issues/active/f0010/review-006.md"},
			},
			wantStem:  "review-006",
			wantIssue: "f0010",
		},
		{
			name:      "multiple added review files returned in order",
			porcelain: "?? .trackers/z-nile/issues/active/f0010/review-001.md\nA  .trackers/z-nile/rafts/active/R0010/final-review-001.md\n",
			want: []ReviewTarget{
				{Stem: "review-001", IssueID: "f0010", Path: ".trackers/z-nile/issues/active/f0010/review-001.md"},
				{Stem: "final-review-001", IssueID: "", Path: ".trackers/z-nile/rafts/active/R0010/final-review-001.md"},
			},
			wantStem:  "review-001",
			wantIssue: "f0010",
		},
		{
			name:      "quoted plain add path",
			porcelain: "A  \".trackers/z-nile/issues/active/f0010/review-007.md\"\n",
			want: []ReviewTarget{
				{Stem: "review-007", IssueID: "f0010", Path: ".trackers/z-nile/issues/active/f0010/review-007.md"},
			},
			wantStem:  "review-007",
			wantIssue: "f0010",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := AddedReviewTargets(tc.porcelain)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("AddedReviewTargets(%q) = %#v, want %#v", tc.porcelain, got, tc.want)
			}
			gotStem, gotIssue := AddedReviewTarget(tc.porcelain)
			if gotStem != tc.wantStem || gotIssue != tc.wantIssue {
				t.Fatalf("AddedReviewTarget(%q) = (%q, %q), want (%q, %q)", tc.porcelain, gotStem, gotIssue, tc.wantStem, tc.wantIssue)
			}
			if gotOnly := AddedReview(tc.porcelain); gotOnly != tc.wantStem {
				t.Fatalf("AddedReview(%q) = %q, want %q", tc.porcelain, gotOnly, tc.wantStem)
			}
		})
	}
}
