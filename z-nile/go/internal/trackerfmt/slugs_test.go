package trackerfmt

import (
	"reflect"
	"testing"
)

func TestSlugOwner(t *testing.T) {
	t.Parallel()
	items := []Slugged{
		{Kind: "issue", Slug: "alpha", ID: "c0020", Path: ".trackers/pickman/issues/c0020"},
		{Kind: "issue", Slug: "alpha", ID: "c0010", Path: ".trackers/z-nile/issues/done/c0010"},
		{Kind: "raft", Slug: "beta", ID: "R0005", Path: ".trackers/z-nile/rafts/retired/R0005"},
		{Kind: "issue", Slug: "", ID: "c0030", Path: ".trackers/z-nile/issues/c0030"},
	}

	if got := SlugOwner(items, "issue", ""); got != nil {
		t.Fatalf("empty slug should have no owner, got %+v", got)
	}
	if got := SlugOwner(items, "issue", "beta"); got != nil {
		t.Fatalf("raft slug must not own issue lookup, got %+v", got)
	}
	if got := SlugOwner(items, "raft", "alpha"); got != nil {
		t.Fatalf("issue slug must not own raft lookup, got %+v", got)
	}
	owner := SlugOwner(items, "issue", "alpha")
	if owner == nil || owner.ID != "c0010" || owner.Path != ".trackers/z-nile/issues/done/c0010" {
		t.Fatalf("SlugOwner(issue, alpha) = %+v, want c0010", owner)
	}
	rOwner := SlugOwner(items, "raft", "beta")
	if rOwner == nil || rOwner.ID != "R0005" {
		t.Fatalf("SlugOwner(raft, beta) = %+v, want R0005", rOwner)
	}
}

func TestSlugClashes(t *testing.T) {
	t.Parallel()
	items := []Slugged{
		// Empty slug ignored.
		{Kind: "issue", Slug: "", ID: "c0001", Path: "p1"},
		{Kind: "issue", Slug: "", ID: "c0002", Path: "p2"},
		// Same ID in two folders is NOT a slug clash.
		{Kind: "issue", Slug: "same-id", ID: "c0010", Path: ".trackers/z-nile/issues/c0010"},
		{Kind: "issue", Slug: "same-id", ID: "c0010", Path: ".trackers/z-nile/issues/done/c0010"},
		// Cross-kind share is NOT a slug clash.
		{Kind: "issue", Slug: "shared", ID: "c0020", Path: ".trackers/z-nile/issues/c0020"},
		{Kind: "raft", Slug: "shared", ID: "R0020", Path: ".trackers/z-nile/rafts/R0020"},
		// Real raft clash (unsorted input + duplicate copy of R0010).
		{Kind: "raft", Slug: "dup-raft", ID: "R0011", Path: ".trackers/z-nile/rafts/retired/R0011"},
		{Kind: "raft", Slug: "dup-raft", ID: "R0010", Path: ".trackers/z-nile/rafts/done/R0010"},
		{Kind: "raft", Slug: "dup-raft", ID: "R0010", Path: ".trackers/z-nile/rafts/R0010"},
		// Real issue clashes (unsorted slugs and IDs).
		{Kind: "issue", Slug: "z-slug", ID: "c0051", Path: ".trackers/pickman/issues/c0051"},
		{Kind: "issue", Slug: "z-slug", ID: "c0050", Path: ".trackers/z-nile/issues/c0050"},
		{Kind: "issue", Slug: "a-slug", ID: "c0041", Path: ".trackers/pickman/issues/c0041"},
		{Kind: "issue", Slug: "a-slug", ID: "c0040", Path: ".trackers/z-nile/issues/c0040"},
	}

	got := SlugClashes(items)
	want := []SlugClash{
		{
			Kind:  "issue",
			Slug:  "a-slug",
			IDs:   []string{"c0040", "c0041"},
			Paths: []string{".trackers/z-nile/issues/c0040", ".trackers/pickman/issues/c0041"},
		},
		{
			Kind:  "issue",
			Slug:  "z-slug",
			IDs:   []string{"c0050", "c0051"},
			Paths: []string{".trackers/z-nile/issues/c0050", ".trackers/pickman/issues/c0051"},
		},
		{
			Kind:  "raft",
			Slug:  "dup-raft",
			IDs:   []string{"R0010", "R0011"},
			Paths: []string{".trackers/z-nile/rafts/R0010", ".trackers/z-nile/rafts/retired/R0011"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SlugClashes =\n%+v\nwant:\n%+v", got, want)
	}
}

func TestFreeSlug(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		base  string
		taken map[string]bool
		want  string
	}{
		{"empty base", "", map[string]bool{"": true}, ""},
		{"nil map", "foo", nil, "foo"},
		{"base free", "foo", map[string]bool{"bar": true}, "foo"},
		{"base taken", "foo", map[string]bool{"foo": true}, "foo-2"},
		{"gap at 2", "foo", map[string]bool{"foo": true, "foo-3": true}, "foo-2"},
		{"sequential taken", "foo", map[string]bool{"foo": true, "foo-2": true, "foo-3": true}, "foo-4"},
	}
	for _, tc := range cases {
		if got := FreeSlug(tc.base, tc.taken); got != tc.want {
			t.Errorf("%s: FreeSlug(%q, %v) = %q, want %q", tc.name, tc.base, tc.taken, got, tc.want)
		}
	}
}

func TestMatchesSuffixedSlug(t *testing.T) {
	t.Parallel()
	cases := []struct {
		slug, base string
		want       bool
	}{
		{"", "", false},
		{"foo", "", false},
		{"foo", "foo", true},
		{"foo-2", "foo", true},
		{"foo-9", "foo", true},
		{"foo-10", "foo", true},
		{"foo-99999999999999999999999", "foo", true},
		{"foo-0", "foo", false},
		{"foo-1", "foo", false},
		{"foo-02", "foo", false},
		{"foo-00", "foo", false},
		{"foo-010", "foo", false},
		{"foo-", "foo", false},
		{"foo-abc", "foo", false},
		{"foo-2-extra", "foo", false},
		{"foo2", "foo", false},
		{"other-2", "foo", false},
		{"foo-2 ", "foo", false},
	}
	for _, tc := range cases {
		if got := MatchesSuffixedSlug(tc.slug, tc.base); got != tc.want {
			t.Errorf("MatchesSuffixedSlug(%q, %q) = %v, want %v", tc.slug, tc.base, got, tc.want)
		}
	}
}
