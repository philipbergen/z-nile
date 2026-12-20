package mergeready

import (
	"slices"
	"strings"
	"testing"

	"znile/internal/trackerstate"
)

func TestParseArgs(t *testing.T) {
	t.Parallel()

	t.Run("defaults", func(t *testing.T) {
		t.Parallel()
		opts, err := ParseArgs(nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if opts.PR != "" || opts.Base != "" || opts.Head != "" || opts.Main != "" || opts.Help {
			t.Fatalf("unexpected opts: %+v", opts)
		}
	})

	t.Run("help flags", func(t *testing.T) {
		t.Parallel()
		for _, args := range [][]string{{"--help"}, {"-h"}, {"42", "--help"}} {
			opts, err := ParseArgs(args)
			if err != nil {
				t.Fatalf("args %v: unexpected error: %v", args, err)
			}
			if !opts.Help {
				t.Fatalf("args %v: expected Help=true", args)
			}
		}
	})

	t.Run("valid options", func(t *testing.T) {
		t.Parallel()
		opts, err := ParseArgs([]string{"42", "--base", "abc", "--head", "def", "--main", "main"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if opts.PR != "42" || opts.Base != "abc" || opts.Head != "def" || opts.Main != "main" {
			t.Fatalf("unexpected opts: %+v", opts)
		}
	})

	t.Run("errors", func(t *testing.T) {
		t.Parallel()
		cases := [][]string{
			{"--bogus"},
			{"--head"},
			{"--base"},
			{"--main"},
			{"--head", "a", "--head", "b"},
			{"--base", "a", "--base", "b"},
			{"--main", "a", "--main", "b"},
			{"1", "2"},
		}
		for _, args := range cases {
			if _, err := ParseArgs(args); err == nil {
				t.Errorf("args %v: expected error, got nil", args)
			}
		}
	})
}

func TestParsePRJSON(t *testing.T) {
	t.Parallel()

	t.Run("valid open PR on main", func(t *testing.T) {
		t.Parallel()
		raw := `{"headRefOid":"0123456789abcdef0123456789abcdef01234567","baseRefName":"main","state":"OPEN"}`
		got, err := ParsePRJSON(raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.HeadRefOid != "0123456789abcdef0123456789abcdef01234567" || got.BaseRefName != "main" || got.State != "OPEN" {
			t.Fatalf("unexpected PRView: %+v", got)
		}
	})

	t.Run("rejects invalid cases", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			raw  string
			want string
		}{
			{"invalid json", "{bad", "json"},
			{"empty head", `{"headRefOid":"","baseRefName":"main","state":"OPEN"}`, "headRefOid"},
			{"non-hex head", `{"headRefOid":"xyz123","baseRefName":"main","state":"OPEN"}`, "headRefOid"},
			{"closed state", `{"headRefOid":"abcdef","baseRefName":"main","state":"CLOSED"}`, "CLOSED"},
			{"merged state", `{"headRefOid":"abcdef","baseRefName":"main","state":"MERGED"}`, "MERGED"},
			{"non-main base", `{"headRefOid":"abcdef","baseRefName":"release","state":"OPEN"}`, "release"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				_, err := ParsePRJSON(tc.raw)
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.want)
				}
				if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
					t.Fatalf("error %q does not contain %q", err.Error(), tc.want)
				}
			})
		}
	})
}

func TestOverlap(t *testing.T) {
	t.Parallel()

	t.Run("disjoint returns nil", func(t *testing.T) {
		t.Parallel()
		pr := []trackerstate.Entry{{Path: "src/app.go"}}
		main := []trackerstate.Entry{{Path: ".trackers/z-nile/issues/c0001/spend.md"}}
		if got := Overlap(pr, main); len(got) != 0 {
			t.Fatalf("expected empty overlap, got %v", got)
		}
	})

	t.Run("case-insensitive deduplicated sorted", func(t *testing.T) {
		t.Parallel()
		pr := []trackerstate.Entry{
			{Path: ".trackers/z-nile/issues/c0001/Notes.md"},
			{Path: ".trackers/next"},
			{Path: ".trackers/next"},
		}
		main := []trackerstate.Entry{
			{Path: ".trackers/z-nile/issues/c0001/notes.md"},
			{Path: ".trackers/next"},
			{Path: ".trackers/z-nile/issues/c0002/spend.md"},
		}
		got := Overlap(pr, main)
		want := []string{".trackers/next", ".trackers/z-nile/issues/c0001/notes.md"}
		if !slices.Equal(got, want) {
			t.Fatalf("Overlap() = %v, want %v", got, want)
		}
	})
}
