package watchmap

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	exemptID = regexp.MustCompile(`^[cfd]\d{4,}$`)
	itemID   = regexp.MustCompile(`^[cfd]\d+$`)
)

// ParseExempt reads the list of items exempt from the zero-assertion check: one sorted id per line, with blank and `#`
// lines between. ok is false for a malformed, unsorted, duplicate or empty list.
func ParseExempt(text string) (list map[string]bool, ok bool) {
	list = map[string]bool{}
	prev := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if t := strings.TrimSpace(line); t == "" || t[0] == '#' {
			continue
		}
		if !exemptID.MatchString(line) || line <= prev {
			return nil, false
		}
		list[line] = true
		prev = line
	}
	return list, len(list) > 0
}

// VacuousItemOf is the item a spec path belongs to: the first id after `.trackers/` (or `.tracker/`), or the folder
// right under `tests/acceptance/`.
func VacuousItemOf(path string) (string, bool) {
	segs := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
	for i, seg := range segs {
		if seg == ".trackers" || seg == ".tracker" {
			for _, s := range segs[i+1:] {
				if itemID.MatchString(s) {
					return s, true
				}
			}
			return "", false
		}
		if seg == "acceptance" && i > 0 && segs[i-1] == "tests" {
			if i+1 < len(segs) && itemID.MatchString(segs[i+1]) {
				return segs[i+1], true
			}
			return "", false
		}
	}
	return "", false
}

// VacuousIsExempt reports whether a spec path belongs to an item on the list.
func VacuousIsExempt(list map[string]bool, path string) bool {
	id, ok := VacuousItemOf(path)
	return ok && list[id]
}

// VacuousInCache reports whether root lies in a .cache folder: a fixture copy of the repository.
func VacuousInCache(root string) bool {
	for _, seg := range strings.Split(root, "/") {
		if seg == ".cache" {
			return true
		}
	}
	return false
}

// VacuousInherited is the item a nested run inherits from its parent: only inside a measured run, and only a listed one.
func VacuousInherited(val, measured string, list map[string]bool) (string, bool) {
	if measured != "1" || val == "" || !list[val] {
		return "", false
	}
	return val, true
}

// VacuousGateNeeded reports whether a changed path is a spec or lies under a tests folder.
func VacuousGateNeeded(changed []string) bool {
	for _, p := range changed {
		if strings.HasSuffix(p, specSuffix) || strings.HasPrefix(p, "tests/") || strings.Contains(p, "/tests/") {
			return true
		}
	}
	return false
}

// VacuousMessage is the failure of a case that passed with no assertion.
func VacuousMessage(file, caseName string) string {
	return fmt.Sprintf("case made no assertion (call t.expect(...).toX() or t.assert(...)): %s :: %s", file, caseName)
}
