package guardutil

import (
	"fmt"
	"strings"
)

func entryFamilyOf(e Setting) string {
	if e.Family != "" {
		return e.Family
	}
	return IdentityOf(entryID(e)).Family
}

// MatchesPrefer reports whether modelID (with optional explicit catalog family) matches prefer.
// When prefer specifies an effort or -fast suffix, only a case-insensitive exact ID match succeeds;
// otherwise an exact ID match or a case-insensitive family match succeeds.
func MatchesPrefer(modelID, family, prefer string) bool {
	if modelID == "" || prefer == "" {
		return false
	}
	if strings.EqualFold(modelID, prefer) {
		return true
	}
	pIdent := IdentityOf(prefer)
	if pIdent.Effort != "" || pIdent.Fast {
		return false
	}
	fam := family
	if fam == "" {
		fam = IdentityOf(modelID).Family
	}
	return strings.EqualFold(fam, pIdent.Family)
}

// PreferOrder stably reorders entries so entries matching prefer move to the front without mutating
// the input slice or altering, adding, or dropping any entry.
func PreferOrder(entries []Setting, prefer string) []Setting {
	out := make([]Setting, len(entries))
	copy(out, entries)
	if prefer == "" || len(entries) <= 1 {
		return out
	}
	pIdent := IdentityOf(prefer)
	exactOnly := pIdent.Effort != "" || pIdent.Fast
	exact := make([]Setting, 0, len(entries))
	family := make([]Setting, 0, len(entries))
	rest := make([]Setting, 0, len(entries))
	for _, e := range entries {
		id := entryID(e)
		switch {
		case strings.EqualFold(id, prefer):
			exact = append(exact, e)
		case !exactOnly && strings.EqualFold(entryFamilyOf(e), pIdent.Family):
			family = append(family, e)
		default:
			rest = append(rest, e)
		}
	}
	n := copy(out, exact)
	n += copy(out[n:], family)
	copy(out[n:], rest)
	return out
}

// ResolveActivityPreferred resolves activity at level on cliName for turn after stably reordering
// the resolved level list by prefer. Empty prefer matches ResolveActivityAt strictly.
func ResolveActivityPreferred(layers []ModelsLayer, cliName, activity, level, author, session string, turn int, prefer string) (*Spec, string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, "", err
	}
	lvl, prob := checkedLevel(level)
	if lvl == "" {
		return nil, prob, nil
	}
	var authors []string
	if author != "" {
		authors = []string{author}
	}
	return resolveAtPrefer(cfg, layers, cliName, activity, lvl, authors, session, turn, prefer)
}

// ResolveReviewPreferred resolves a review activity for turn after stably reordering the resolved
// level list by prefer, preserving cross-family author skipping and SameAsAuthor marking.
func ResolveReviewPreferred(layers []ModelsLayer, cliName, activity, level string, authors []string, session string, turn int, prefer string) (*Spec, string, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, "", err
	}
	lvl, prob := checkedLevel(level)
	if lvl == "" {
		return nil, prob, nil
	}
	return resolveAtPrefer(cfg, layers, cliName, activity, lvl, authors, session, turn, prefer)
}

// WaitingPreferred formats WaitingAt for turn using prefer-reordered picks for multi-model session CLIs.
func WaitingPreferred(layers []ModelsLayer, activity, level string, turn int, prefer string) (string, error) {
	lvl := level
	if lvl == "" {
		lvl = "normal"
	}
	cfg, err := Config(layers)
	if err != nil {
		return "", err
	}
	deliv, err := Deliverers(layers, activity, lvl)
	if err != nil {
		return "", err
	}
	who := make([]string, 0, len(deliv))
	for _, cliName := range deliv {
		var sp *Spec
		if !cfg.Legacy {
			sp, _, _ = resolveAtPrefer(cfg, layers, cliName, activity, lvl, nil, "", turn, prefer)
		}
		if sp != nil && !HasSubagents(cliName) && !Delegated(cliName, activity) && len(modelsIn(cfg, layers, cliName)) > 1 {
			who = append(who, fmt.Sprintf("%s running %s", cliName, sp.Model))
		} else {
			who = append(who, cliName)
		}
	}
	need, err := Need(layers, activity, lvl)
	if err != nil {
		return "", err
	}
	whoStr := "none"
	if len(who) > 0 {
		whoStr = strings.Join(who, ", ")
	}
	return fmt.Sprintf("%s/%s (%s: %s)", activity, lvl, need, whoStr), nil
}
