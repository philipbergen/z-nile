package trackerindex

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/store"
	"znile/internal/tomlx"
	"znile/internal/trackerfmt"
)

const (
	tributaryUnsorted = "unsorted"
	tributaryEarlier  = "earlier-work"
)

var (
	statusWordRe    = regexp.MustCompile(`^([a-z]+)(?:-[a-z0-9-]+)?$`)
	knownStatuses   = map[string]bool{"new": true, "preparing": true, "prepared": true, "active": true, "done": true, "closed": true, "blocked": true}
	tributaryNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	idTokenRe       = regexp.MustCompile(`[fdcR][0-9]{4}`)
	reviewFileRe    = regexp.MustCompile(`^(.*review.*-\d{3})\.md$`)
	refuteFileRe    = regexp.MustCompile(`^(.*refute.*-\d{3})\.md$`)
)

func isIssueID(id string) bool { return store.IsIssueID(id) }
func isRaftID(id string) bool  { return store.IsRaftID(id) }
func isItemID(id string) bool  { return isIssueID(id) || isRaftID(id) }

func parseStatusBase(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	m := statusWordRe.FindStringSubmatch(s)
	if m == nil || !knownStatuses[m[1]] {
		return "", false
	}
	return m[1], true
}

func effectiveMainStatus(fm map[string]string, where string) string {
	if where == "active" || where == "done" {
		return where
	}
	if where == "retired" {
		return "retired"
	}
	if base, ok := parseStatusBase(fm["status"]); ok {
		if base == "closed" || base == "blocked" {
			return base
		}
		if base == "preparing" || base == "prepared" || base == "new" {
			return base
		}
	}
	if fm["design"] == "ready" {
		return "prepared"
	}
	return "new"
}

func parseTributariesTOML(text string) []TributaryDef {
	doc, err := tomlx.Parse(text)
	if err != nil {
		return nil
	}
	rawList, ok := doc["tributary"].([]any)
	if !ok {
		return nil
	}
	filtered := make([]TributaryDef, 0, len(rawList))
	for _, rawEntry := range rawList {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			continue
		}
		name, ok := entry["name"].(string)
		if !ok || name == "" {
			continue
		}
		tr := TributaryDef{Name: name}
		if p, ok := entry["purpose"].(string); ok {
			tr.Purpose = p
		}
		if rawD, hasD := entry["deadline"]; hasD {
			if d, ok := rawD.(string); ok && trackerfmt.ValidateISODate(d) == nil {
				tr.Deadline = d
			} else {
				tr.Dropped++
			}
		}
		if rawP, hasP := entry["poc"]; hasP {
			if p, ok := rawP.(string); ok && trackerfmt.ValidatePOC(p) == nil {
				tr.POC = strings.TrimSpace(p)
			} else {
				tr.Dropped++
			}
		}
		if rawA, hasA := entry["assignees"]; hasA {
			if aList, ok := rawA.([]any); ok {
				raw := make([]string, 0, len(aList))
				for _, item := range aList {
					if s, okStr := item.(string); okStr {
						raw = append(raw, s)
					} else {
						tr.Dropped++
					}
				}
				kept, dropped := trackerfmt.SanitizeAssignees(raw)
				tr.Dropped += dropped
				if len(kept) > 0 {
					tr.Assignees = kept
				}
			} else {
				tr.Dropped++
			}
		}
		filtered = append(filtered, tr)
	}
	return filtered
}

func parsePreCodeApprovalOff(settingsTOML string) bool {
	inGate := false
	for _, rawLine := range strings.Split(strings.ReplaceAll(settingsTOML, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inGate = line == "[gate]"
			continue
		}
		if !inGate {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if strings.TrimSpace(k) == "pre_code_approval" {
			v = strings.TrimSpace(v)
			if unq, err := strconv.Unquote(v); err == nil {
				v = unq
			}
			return strings.EqualFold(v, "off")
		}
	}
	return false
}

func parseGroupedMap(val string) map[string]string {
	out := map[string]string{}
	trimmed := strings.TrimSpace(val)
	if !strings.HasPrefix(trimmed, "[") || !strings.HasSuffix(trimmed, "]") {
		return out
	}
	inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	if inner == "" {
		return out
	}
	for _, tok := range strings.Split(inner, ",") {
		tok = strings.TrimSpace(tok)
		if id, h, ok := strings.Cut(tok, "="); ok {
			out[strings.TrimSpace(id)] = strings.TrimSpace(h)
		}
	}
	return out
}

func tributaryNameOf(declared string, done bool) string {
	if declared != "" {
		return declared
	}
	if done {
		return tributaryEarlier
	}
	return tributaryUnsorted
}

func tributaryThemesOf(own string, memberLines []string) []string {
	out := make([]string, 0, 1+len(memberLines))
	add := func(s string) {
		if s != "" && s != tributaryUnsorted && s != tributaryEarlier && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	add(own)
	for _, m := range memberLines {
		add(m)
	}
	if len(out) == 0 {
		return []string{own}
	}
	return out
}

func waitingReason(item *IndexedItem, preCodeOff bool, lands bool) (waits bool, why string) {
	if item.Where == "done" || item.Where == "retired" || item.Closed {
		return false, ""
	}
	if item.Kind != "issue" {
		return false, ""
	}
	stage := "designed"
	if item.Design != "ready" {
		stage = "draft"
	} else if item.Built {
		stage = "built"
	}
	mode := item.UnitMode
	if mode == "" {
		resolved, err := trackerfmt.ResolveApprovalMode(item.ApprovalMode, item.Risk, item.Type, preCodeOff)
		if err != nil {
			return true, err.Error()
		}
		mode = resolved
	}
	appState := item.ApprovalState
	switch appState {
	case "":
		appState = "none"
	case "changed":
		if len(item.ApprovalChanged) == 1 && item.ApprovalChanged[0] == "guesses" {
			appState = "guesses"
		} else {
			appState = "stale"
		}
	}
	postOK := item.HasPostCodeApproval
	if !postOK && item.ProvenanceText != "" && item.ApprovalHash != "" {
		postOK = trackerfmt.HasPostCodeApproval(item.ProvenanceText, item.ApprovalHash)
	}
	v := trackerfmt.EvalApprovalWaiting(trackerfmt.ApprovalWaitInput{
		Stage:            stage,
		Mode:             mode,
		Approval:         appState,
		Changed:          item.ApprovalChanged,
		Guesses:          item.GuessesCount,
		Lands:            lands,
		ReworkOpen:       item.ReworkOpen,
		ReworkSince:      item.ReworkSince,
		PostCodeApproved: postOK,
	})
	if v.State == "waits" {
		why := v.Why
		if len(item.ApprovalChanged) > 0 && !strings.Contains(why, item.ApprovalChanged[0]) {
			why += " (changed: " + strings.Join(item.ApprovalChanged, ", ") + ")"
		}
		return true, why
	}
	return false, ""
}
