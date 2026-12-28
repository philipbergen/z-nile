package d0828_acceptance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestD0828AC2_IssueReviewUsesIssueDispatchStateFailClosed(t *testing.T) {
	t.Parallel()

	t.Run("accepts matching issue state.json and filed.log without measure.tsv", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		rel := f.writeIssueReview("review-003")
		f.writeDispatchState("f0010", "zz-review", "code", "ok", reviewModel)
		f.writeFiledLog("f0010", rel)
		if out, errOut, code := f.runCommit("-m", "f0010: review-003", "--phase", "code-review", "--model", reviewModel); code != 0 {
			t.Fatalf("expected matching issue dispatch state to pass, got code=%d out=%q err=%q", code, out, errOut)
		}
	})

	cases := []struct {
		name   string
		review string
		setup  func(*fixture, string)
		args   []string
		wants  []string
	}{
		{
			name:   "wrong model flag",
			review: "review-003",
			setup: func(f *fixture, rel string) {
				f.writeDispatchState("f0010", "zz-review", "code", "ok", reviewModel)
				f.writeFiledLog("f0010", rel)
			},
			args:  []string{"-m", "f0010: review-003", "--phase", "code-review", "--model", wrongModel},
			wants: []string{"the dispatcher recorded review-003 on " + reviewModel},
		},
		{
			name:   "wrong phase build",
			review: "review-003",
			setup: func(f *fixture, rel string) {
				f.writeDispatchState("f0010", "zz-review", "code", "ok", reviewModel)
				f.writeFiledLog("f0010", rel)
			},
			args:  []string{"-m", "f0010: review-003", "--phase", "build", "--model", reviewModel},
			wants: []string{"a code review's file", "--phase code-review --model " + reviewModel},
		},
		{
			name:   "non-ok outcome",
			review: "review-003",
			setup: func(f *fixture, rel string) {
				f.writeDispatchState("f0010", "zz-review", "code", "failed", reviewModel)
				f.writeFiledLog("f0010", rel)
			},
			args:  []string{"-m", "f0010: review-003", "--phase", "code-review", "--model", reviewModel},
			wants: []string{"no dispatched review recorded review-003"},
		},
		{
			name:   "wrong reviewMode",
			review: "review-003",
			setup: func(f *fixture, rel string) {
				f.writeDispatchState("f0010", "zz-review", "design", "ok", reviewModel)
				f.writeFiledLog("f0010", rel)
			},
			args:  []string{"-m", "f0010: review-003", "--phase", "code-review", "--model", reviewModel},
			wants: []string{"no dispatched review recorded review-003"},
		},
		{
			name:   "non-review step in state.json",
			review: "review-003",
			setup: func(f *fixture, rel string) {
				f.writeDispatchState("f0010", "z-design", "code", "ok", reviewModel)
				f.writeFiledLog("f0010", rel)
			},
			args:  []string{"-m", "f0010: review-003", "--phase", "code-review", "--model", reviewModel},
			wants: []string{"no dispatched review recorded review-003"},
		},
		{
			name:   "mismatched state.json id",
			review: "review-003",
			setup: func(f *fixture, rel string) {
				f.writeMain(".cache/dispatch/f0010/state.json", `{"step":"zz-review","reviewMode":"code","outcome":"ok","model":"`+reviewModel+`","id":"f9999"}`+"\n")
				f.writeFiledLog("f0010", rel)
			},
			args:  []string{"-m", "f0010: review-003", "--phase", "code-review", "--model", reviewModel},
			wants: []string{"no dispatched review recorded review-003"},
		},
		{
			name:   "filed.log names a different review stem",
			review: "review-003",
			setup: func(f *fixture, _ string) {
				f.writeDispatchState("f0010", "zz-review", "code", "ok", reviewModel)
				f.writeFiledLog("f0010", ".trackers/z-nile/issues/active/f0010/review-002.md")
			},
			args:  []string{"-m", "f0010: review-003", "--phase", "code-review", "--model", reviewModel},
			wants: []string{"no dispatched review recorded review-003"},
		},
		{
			name:   "multi-round filed.log refuses earlier round",
			review: "review-002",
			setup: func(f *fixture, rel string) {
				f.writeDispatchState("f0010", "zz-review", "code", "ok", reviewModel)
				f.writeFiledLogLines("f0010", rel, ".trackers/z-nile/issues/active/f0010/review-003.md")
			},
			args:  []string{"-m", "f0010: review-002", "--phase", "code-review", "--model", reviewModel},
			wants: []string{"no dispatched review recorded review-002"},
		},
		{
			name:   "raft dispatch state does not authorize issue review",
			review: "review-003",
			setup: func(f *fixture, rel string) {
				f.writeDispatchState("R0010", "zz-review", "code", "ok", reviewModel)
				f.writeFiledLog("R0010", rel)
			},
			args:  []string{"-m", "f0010: review-003", "--phase", "code-review", "--model", reviewModel},
			wants: []string{"no dispatched review recorded review-003"},
		},
		{
			name:   "symlinked state.json is refused",
			review: "review-003",
			setup: func(f *fixture, rel string) {
				realState := filepath.Join(f.tmp, "real-state.json")
				f.writeAbs(realState, `{"step":"zz-review","reviewMode":"code","outcome":"ok","model":"`+reviewModel+`","id":"f0010"}`+"\n")
				dir := filepath.Join(f.main, ".cache", "dispatch", "f0010")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					f.t.Fatal(err)
				}
				if err := os.Symlink(realState, filepath.Join(dir, "state.json")); err != nil {
					f.t.Fatal(err)
				}
				f.writeFiledLog("f0010", rel)
			},
			args:  []string{"-m", "f0010: review-003", "--phase", "code-review", "--model", reviewModel},
			wants: []string{"no dispatched review recorded review-003"},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run("refuses "+tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			rel := f.writeIssueReview(tc.review)
			tc.setup(f, rel)
			out, errOut, code := f.runCommit(tc.args...)
			if code == 0 {
				t.Fatalf("expected refusal for %s, got code=0 out=%q err=%q", tc.name, out, errOut)
			}
			combined := out + errOut
			for _, want := range tc.wants {
				if !strings.Contains(combined, want) {
					t.Fatalf("refusal for %s did not contain %q, got code=%d %q", tc.name, want, code, combined)
				}
			}
		})
	}
}
