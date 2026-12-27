package query

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
	"znile/internal/trackerfmt"
)

// Tributary constants name the tributaries definition file and the two implicit tributaries.
const (
	TributariesFile   = "tributaries.toml"
	TributaryUnsorted = "unsorted"
	TributaryEarlier  = "earlier-work"
)

// Tributary describes one named tributary definition from tributaries.toml.
type Tributary struct {
	Name      string
	Purpose   string
	Deadline  string
	POC       string
	Assignees []string
}

// ParseTributaries parses a project root's tributaries.toml text and validates its schema.
func ParseTributaries(text string) ([]Tributary, error) {
	doc, err := guardutil.ParseTOML(text)
	if err != nil {
		first := err.Error()
		if nl := strings.IndexByte(first, '\n'); nl >= 0 {
			first = first[:nl]
		}
		return nil, fmt.Errorf("%s is not valid TOML: %s", TributariesFile, first)
	}
	keys := sortedMapKeys(doc)
	for _, k := range keys {
		if k != "tributary" {
			return nil, fmt.Errorf("%s: unknown key %s", TributariesFile, k)
		}
	}
	rawList, exists := doc["tributary"]
	if !exists {
		return []Tributary{}, nil
	}
	list, ok := rawList.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: tributary must be a list of [[tributary]] tables", TributariesFile)
	}
	out := make([]Tributary, 0, len(list))
	for i, rawEntry := range list {
		idx := i + 1
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: tributary %d is not a table", TributariesFile, idx)
		}
		ekeys := sortedMapKeys(entry)
		for _, k := range ekeys {
			if k == "units" {
				return nil, fmt.Errorf("%s: tributary %d has a units key: membership is the unit's own tributary: line, not a list here", TributariesFile, idx)
			}
			if k != "name" && k != "purpose" && k != "deadline" && k != "poc" && k != "assignees" {
				return nil, fmt.Errorf("%s: tributary %d has an unknown key %s", TributariesFile, idx, k)
			}
		}
		nameVal, hasName := entry["name"]
		name, okName := nameVal.(string)
		if !hasName || !okName {
			return nil, fmt.Errorf("%s: tributary %d needs a name (a string)", TributariesFile, idx)
		}
		purpose := ""
		if pVal, hasPurpose := entry["purpose"]; hasPurpose {
			pStr, okPurpose := pVal.(string)
			if !okPurpose {
				return nil, fmt.Errorf("%s: tributary %s has a purpose that is not a string", TributariesFile, name)
			}
			purpose = pStr
		}
		deadline := ""
		if dVal, hasDeadline := entry["deadline"]; hasDeadline {
			dStr, okDeadline := dVal.(string)
			if !okDeadline {
				return nil, fmt.Errorf("%s: tributary %s has a deadline that is not a string", TributariesFile, name)
			}
			if err := trackerfmt.ValidateISODate(dStr); err != nil {
				return nil, fmt.Errorf("%s: tributary %s has an invalid deadline: %s", TributariesFile, name, err.Error())
			}
			deadline = dStr
		}
		poc := ""
		if pVal, hasPOC := entry["poc"]; hasPOC {
			pStr, okPOC := pVal.(string)
			if !okPOC {
				return nil, fmt.Errorf("%s: tributary %s has a poc that is not a string", TributariesFile, name)
			}
			if err := trackerfmt.ValidatePOC(pStr); err != nil {
				return nil, fmt.Errorf("%s: tributary %s has an invalid poc: %s", TributariesFile, name, err.Error())
			}
			poc = strings.TrimSpace(pStr)
		}
		var assignees []string
		if aVal, hasAssignees := entry["assignees"]; hasAssignees {
			aList, okList := aVal.([]any)
			if !okList {
				return nil, fmt.Errorf("%s: tributary %s has assignees that is not a list", TributariesFile, name)
			}
			raw := make([]string, 0, len(aList))
			for _, item := range aList {
				s, okStr := item.(string)
				if !okStr {
					return nil, fmt.Errorf("%s: tributary %s has assignees with a non-string entry", TributariesFile, name)
				}
				raw = append(raw, s)
			}
			validated, err := trackerfmt.ValidateAssignees(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: tributary %s has invalid assignees: %s", TributariesFile, name, err.Error())
			}
			assignees = validated
		}
		out = append(out, Tributary{
			Name:      name,
			Purpose:   purpose,
			Deadline:  deadline,
			POC:       poc,
			Assignees: assignees,
		})
	}
	return out, nil
}

// TributaryNameOf returns declared when non-empty, else "earlier-work" when done or "unsorted" when open.
func TributaryNameOf(declared string, done bool) string {
	if declared != "" {
		return declared
	}
	if done {
		return TributaryEarlier
	}
	return TributaryUnsorted
}

// TributaryThemesOf returns the deduplicated non-implicit tributary names for a raft from own and memberLines.
func TributaryThemesOf(own string, memberLines []string) []string {
	all := make([]string, 0, 1+len(memberLines))
	all = append(all, own)
	all = append(all, memberLines...)
	out := make([]string, 0, len(all))
	for _, line := range all {
		if line != "" && line != TributaryUnsorted && line != TributaryEarlier && !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return []string{own}
	}
	return out
}

// ListTributaries returns the defined tributary names for onlyRoot (or all registry roots) plus unsorted and earlier-work.
func ListTributaries(dir string, reg projects.Registry, onlyRoot string) ([]string, error) {
	roots := reg.Roots()
	if onlyRoot != "" {
		roots = []string{onlyRoot}
	}
	names := make([]string, 0)
	for _, root := range roots {
		relPath := root + "/" + TributariesFile
		fullPath := filepath.Join(dir, filepath.FromSlash(relPath))
		if isFile(fullPath) {
			raw, err := os.ReadFile(fullPath)
			if err != nil {
				return nil, fmt.Errorf("list: %s: %w", relPath, err)
			}
			list, err := ParseTributaries(string(raw))
			if err != nil {
				return nil, fmt.Errorf("list: %s: %s", relPath, err.Error())
			}
			for _, tr := range list {
				if !slices.Contains(names, tr.Name) {
					names = append(names, tr.Name)
				}
			}
		}
	}
	names = append(names, TributaryUnsorted, TributaryEarlier)
	return names, nil
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
