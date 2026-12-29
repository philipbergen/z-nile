package stats

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var savedViewNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._/-]{0,63}$`)

// ValidateView checks a saved view's name, enum fields, optional date bounds, and raft exclusion rule.
func ValidateView(v SavedView) error {
	if !savedViewNameRe.MatchString(v.Name) {
		return fmt.Errorf("invalid saved view name %q: must match %s", v.Name, savedViewNameRe.String())
	}
	if isRaftTerm(v.Name) {
		return fmt.Errorf("%s", RaftRefusal)
	}
	q := Query{
		Measure:    v.Measure,
		DivideBy:   v.DivideBy,
		Slice:      v.Slice,
		TimeBucket: v.TimeBucket,
		Range:      v.Range,
		From:       v.From,
		To:         v.To,
	}
	if err := validateQuery(&q); err != nil {
		return err
	}
	if v.From != "" || v.To != "" {
		if _, _, _, err := rangeBounds(0, q.Range, v.From, v.To); err != nil {
			return err
		}
	}
	return nil
}

// ParseViews parses a version-1 stats-views.json document into validated, sorted SavedView entries.
func ParseViews(raw []byte) ([]SavedView, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return []SavedView{}, nil
	}
	var doc SavedViewsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("stats-views.json is not valid JSON: %w", err)
	}
	if doc.Version != ViewsVersion {
		return nil, fmt.Errorf("stats-views.json version %d is not supported (expected %d)", doc.Version, ViewsVersion)
	}
	if len(doc.Views) > MaxSavedViews {
		return nil, fmt.Errorf("stats-views.json exceeds maximum of %d saved views", MaxSavedViews)
	}
	out := make([]SavedView, 0, len(doc.Views))
	for _, v := range doc.Views {
		if err := ValidateView(v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	sortViews(out)
	return out, nil
}

// RenderViews encodes SavedView entries into a deterministic, sorted version-1 stats-views.json payload.
func RenderViews(views []SavedView) ([]byte, error) {
	if len(views) > MaxSavedViews {
		return nil, fmt.Errorf("cannot store more than %d saved views", MaxSavedViews)
	}
	cp := make([]SavedView, len(views))
	copy(cp, views)
	for _, v := range cp {
		if err := ValidateView(v); err != nil {
			return nil, err
		}
	}
	sortViews(cp)
	doc := SavedViewsDoc{Version: ViewsVersion, Views: cp}
	if doc.Views == nil {
		doc.Views = []SavedView{}
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// UpsertView validates v and inserts or replaces the view matching v.Name case-insensitively.
func UpsertView(views []SavedView, v SavedView) ([]SavedView, error) {
	if err := ValidateView(v); err != nil {
		return nil, err
	}
	lower := strings.ToLower(v.Name)
	out := make([]SavedView, 0, len(views)+1)
	replaced := false
	for _, cur := range views {
		if strings.ToLower(cur.Name) == lower {
			out = append(out, v)
			replaced = true
		} else {
			out = append(out, cur)
		}
	}
	if !replaced {
		if len(out) >= MaxSavedViews {
			return nil, fmt.Errorf("cannot store more than %d saved views", MaxSavedViews)
		}
		out = append(out, v)
	}
	sortViews(out)
	return out, nil
}

// DeleteView removes the view matching name case-insensitively, returning an error when absent.
func DeleteView(views []SavedView, name string) ([]SavedView, error) {
	lower := strings.ToLower(strings.TrimSpace(name))
	out := make([]SavedView, 0, len(views))
	removed := false
	for _, cur := range views {
		if strings.ToLower(cur.Name) == lower {
			removed = true
			continue
		}
		out = append(out, cur)
	}
	if !removed {
		return nil, fmt.Errorf("saved view %q not found", name)
	}
	sortViews(out)
	return out, nil
}

func sortViews(views []SavedView) {
	sort.Slice(views, func(i, j int) bool {
		li := strings.ToLower(views[i].Name)
		lj := strings.ToLower(views[j].Name)
		if li != lj {
			return li < lj
		}
		return views[i].Name < views[j].Name
	})
}
