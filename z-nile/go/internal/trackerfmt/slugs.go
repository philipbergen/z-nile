package trackerfmt

import (
	"fmt"
	"sort"
	"strings"
)

// Slugged identifies one tracker item document by its kind, slug, id, and folder path.
type Slugged struct {
	Kind string
	Slug string
	ID   string
	Path string
}

// SlugClash describes one slug shared by two or more distinct item ids of the same kind.
type SlugClash struct {
	Kind  string
	Slug  string
	IDs   []string
	Paths []string
}

// SlugOwner returns the first item of kind that holds slug (ordered by ID then Path), or nil when none or slug is empty.
func SlugOwner(items []Slugged, kind, slug string) *Slugged {
	if slug == "" {
		return nil
	}
	var best *Slugged
	for i := range items {
		it := items[i]
		if it.Kind != kind || it.Slug != slug {
			continue
		}
		if best == nil || it.ID < best.ID || (it.ID == best.ID && it.Path < best.Path) {
			cp := it
			best = &cp
		}
	}
	return best
}

// SlugClashes returns every non-empty slug held by two or more distinct IDs of the same kind, sorted by Kind then Slug.
func SlugClashes(items []Slugged) []SlugClash {
	type key struct {
		kind string
		slug string
	}
	groups := make(map[key]map[string]string)
	for _, it := range items {
		if it.Slug == "" {
			continue
		}
		k := key{kind: it.Kind, slug: it.Slug}
		byID := groups[k]
		if byID == nil {
			byID = make(map[string]string)
			groups[k] = byID
		}
		if prev, exists := byID[it.ID]; !exists || it.Path < prev {
			byID[it.ID] = it.Path
		}
	}
	out := make([]SlugClash, 0)
	for k, byID := range groups {
		if len(byID) < 2 {
			continue
		}
		ids := make([]string, 0, len(byID))
		for id := range byID {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		paths := make([]string, len(ids))
		for i, id := range ids {
			paths[i] = byID[id]
		}
		out = append(out, SlugClash{
			Kind:  k.kind,
			Slug:  k.slug,
			IDs:   ids,
			Paths: paths,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Slug < out[j].Slug
	})
	return out
}

// FreeSlug returns base if unused, else the lowest base-<n> (n >= 2) not in taken, or "" for empty base.
func FreeSlug(base string, taken map[string]bool) string {
	if base == "" {
		return ""
	}
	if !taken[base] {
		return base
	}
	for n := 2; n <= len(taken)+2; n++ {
		cand := fmt.Sprintf("%s-%d", base, n)
		if !taken[cand] {
			return cand
		}
	}
	return fmt.Sprintf("%s-%d", base, len(taken)+2)
}

// MatchesSuffixedSlug reports whether slug equals base or <base>-<n> for a canonical ASCII decimal integer n >= 2.
func MatchesSuffixedSlug(slug, base string) bool {
	if base == "" {
		return false
	}
	if slug == base {
		return true
	}
	rest, ok := strings.CutPrefix(slug, base+"-")
	if !ok || rest == "" {
		return false
	}
	if len(rest) == 1 {
		return rest[0] >= '2' && rest[0] <= '9'
	}
	if rest[0] < '1' || rest[0] > '9' {
		return false
	}
	for i := 1; i < len(rest); i++ {
		if rest[i] < '0' || rest[i] > '9' {
			return false
		}
	}
	return true
}
