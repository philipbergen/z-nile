package land

import (
	"slices"
	"strings"
	"testing"
)

func TestNext(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		facts    Facts
		wantStep Step
		wantWhy  string
	}{
		{
			name:     "pushed succeeds",
			facts:    Facts{Attempt: 1, Max: PushTries, Pushed: true, Answered: false, Moved: false},
			wantStep: StepLanded,
		},
		{
			name:     "contains succeeds even when not pushed and not answered",
			facts:    Facts{Attempt: 10, Max: PushTries, Pushed: false, Contains: true, Answered: false, Moved: true, TrackerWhy: "code"},
			wantStep: StepLanded,
		},
		{
			name:     "no answer stops before unmoved or giveup",
			facts:    Facts{Attempt: 10, Max: PushTries, Pushed: false, Contains: false, Answered: false, Moved: false},
			wantStep: StepNoAnswer,
		},
		{
			name:     "unmoved stops before giveup",
			facts:    Facts{Attempt: 10, Max: PushTries, Pushed: false, Contains: false, Answered: true, Moved: false},
			wantStep: StepUnmoved,
		},
		{
			name:     "attempt at max gives up before regate",
			facts:    Facts{Attempt: 10, Max: PushTries, Pushed: false, Contains: false, Answered: true, Moved: true, TrackerWhy: "code"},
			wantStep: StepGiveUp,
		},
		{
			name:     "non-tracker move regates with tracker reason",
			facts:    Facts{Attempt: 1, Max: PushTries, Answered: true, Moved: true, TrackerWhy: "abc: src/a.go is not tracker state", Touched: []string{"c0001.md"}},
			wantStep: StepRegate,
			wantWhy:  "main moved by more than tracker state: abc: src/a.go is not tracker state",
		},
		{
			name:     "touched capture file regates naming paths",
			facts:    Facts{Attempt: 1, Max: PushTries, Answered: true, Moved: true, Touched: []string{"a.md", "b.md"}},
			wantStep: StepRegate,
			wantWhy:  "main changed this capture's a.md, b.md",
		},
		{
			name:     "disjoint tracker-only move retries without gate",
			facts:    Facts{Attempt: 9, Max: PushTries, Answered: true, Moved: true},
			wantStep: StepAgain,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			step, why := Next(tc.facts)
			if step != tc.wantStep {
				t.Errorf("Next(%+v) step = %q, want %q", tc.facts, step, tc.wantStep)
			}
			if tc.wantWhy == "" {
				if why != "" {
					t.Errorf("Next(%+v) why = %q, want empty", tc.facts, why)
				}
			} else if !strings.Contains(why, tc.wantWhy) {
				t.Errorf("Next(%+v) why = %q, want substring %q", tc.facts, why, tc.wantWhy)
			}
		})
	}
}

func TestTouched(t *testing.T) {
	t.Parallel()
	if got := Touched([]string{"a/b.md", "c/d.md"}, []string{"a/b.md.bak", "c/e.md"}); len(got) != 0 {
		t.Errorf("prefix/disjoint matched: %v", got)
	}
	got := Touched([]string{"b.md", "a.md", "a.md", ""}, []string{"c.md", "b.md", "a.md", "b.md"})
	want := []string{"a.md", "b.md"}
	if !slices.Equal(got, want) {
		t.Errorf("Touched = %v, want %v", got, want)
	}
}

func TestClassifyStart(t *testing.T) {
	t.Parallel()
	if got := ClassifyStart(0, 1); got != StartLand {
		t.Errorf("ClassifyStart(0, 1) = %q, want %q", got, StartLand)
	}
	if got := ClassifyStart(2, 1); got != StartLand {
		t.Errorf("ClassifyStart(2, 1) = %q, want %q", got, StartLand)
	}
	if got := ClassifyStart(1, 0); got != StartAlready {
		t.Errorf("ClassifyStart(1, 0) = %q, want %q", got, StartAlready)
	}
	if got := ClassifyStart(0, 0); got != StartNothing {
		t.Errorf("ClassifyStart(0, 0) = %q, want %q", got, StartNothing)
	}
}
