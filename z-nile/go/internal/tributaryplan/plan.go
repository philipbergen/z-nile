// Package tributaryplan owns the TOML schema, validation, formatting, mutations, and shared ranking for tributary plans.
package tributaryplan

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"znile/internal/store"
	"znile/internal/tomlx"
)

// PlansDir is the directory inside each tracker root that stores per-tributary plan TOML files.
const PlansDir = "plans"

// Plan is the parsed contents of one <root>/plans/<tributary>.toml file.
type Plan struct {
	Order []string
}

var (
	tributaryNameRe   = regexp.MustCompile(`^(?:[a-z]|[a-z][a-z0-9-]*[a-z0-9])$`)
	tributaryReserved = map[string]bool{
		"backlog":      true,
		"active":       true,
		"done":         true,
		"closed":       true,
		"retired":      true,
		"unsorted":     true,
		"earlier-work": true,
		"all":          true,
	}
)

// ValidTributaryName enforces lowercase hyphenated tributary names with no double hyphens and no reserved words.
func ValidTributaryName(name string) error {
	if name == "" {
		return fmt.Errorf("tributary name is empty")
	}
	if tributaryReserved[name] {
		return fmt.Errorf("tributary %s uses a reserved word (backlog, active, done, closed, retired, unsorted, earlier-work, all)", name)
	}
	if !tributaryNameRe.MatchString(name) || strings.Contains(name, "--") {
		return fmt.Errorf("tributary %s: a name is lowercase words joined by single hyphens", name)
	}
	return nil
}

// PlanRelPath returns <root>/plans/<tributary>.toml after validating root and tributary.
func PlanRelPath(root, tributary string) (string, error) {
	if root == "" || strings.HasPrefix(root, "/") || strings.HasSuffix(root, "/") || strings.Contains(root, "\\") {
		return "", fmt.Errorf("invalid tracker root %q", root)
	}
	for _, seg := range strings.Split(root, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("invalid tracker root %q", root)
		}
	}
	if err := ValidTributaryName(tributary); err != nil {
		return "", err
	}
	return root + "/" + PlansDir + "/" + tributary + ".toml", nil
}

// ParsePlanPath matches an exact <root>/plans/<tributary>.toml path under one of roots with no traversal or extra segments.
func ParsePlanPath(path string, roots []string) (root, tributary string, ok bool) {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "\\") || strings.Contains(path, "..") {
		return "", "", false
	}
	for _, r := range roots {
		if r == "" {
			continue
		}
		prefix := r + "/" + PlansDir + "/"
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		file := path[len(prefix):]
		if strings.Contains(file, "/") || !strings.HasSuffix(file, ".toml") {
			return "", "", false
		}
		name := strings.TrimSuffix(file, ".toml")
		if err := ValidTributaryName(name); err != nil {
			return "", "", false
		}
		return r, name, true
	}
	return "", "", false
}

// ValidID reports whether id is a valid tracker issue or raft ID ([fdcR]\d{4}).
func ValidID(id string) bool {
	return store.IsIssueID(id) || store.IsRaftID(id)
}

// Parse parses a tributary plan TOML document strictly, rejecting CRLF, unknown keys, missing order, non-strings, invalid IDs, and duplicates.
func Parse(text string) (Plan, error) {
	if strings.Contains(text, "\r") {
		return Plan{}, fmt.Errorf("plan file contains CRLF line endings; use LF only")
	}
	doc, err := tomlx.Parse(text)
	if err != nil {
		first := err.Error()
		if nl := strings.IndexByte(first, '\n'); nl >= 0 {
			first = first[:nl]
		}
		return Plan{}, fmt.Errorf("invalid TOML: %s", first)
	}
	keys := make([]string, 0, len(doc))
	for k := range doc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k != "order" {
			return Plan{}, fmt.Errorf("unknown key %q (only \"order\" is allowed)", k)
		}
	}
	rawOrder, exists := doc["order"]
	if !exists {
		return Plan{}, fmt.Errorf("missing required key \"order\"")
	}
	list, ok := rawOrder.([]any)
	if !ok {
		return Plan{}, fmt.Errorf("key \"order\" must be an array of tracker ID strings")
	}
	order := make([]string, 0, len(list))
	seen := make(map[string]int, len(list))
	for i, item := range list {
		pos := i + 1
		id, ok := item.(string)
		if !ok {
			return Plan{}, fmt.Errorf("order entry at position %d must be a string, got %T", pos, item)
		}
		if !ValidID(id) {
			return Plan{}, fmt.Errorf("order entry %q at position %d is not a valid tracker ID ([fdcR]NNNN)", id, pos)
		}
		if prev, dup := seen[id]; dup {
			return Plan{}, fmt.Errorf("order has duplicate id %s at positions %d and %d", id, prev, pos)
		}
		seen[id] = pos
		order = append(order, id)
	}
	return Plan{Order: order}, nil
}

// Format emits canonical LF-only TOML for tributary with order.
func Format(tributary string, order []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Tributary plan for %q (managed by ./zn plan).\n", tributary)
	if len(order) == 0 {
		b.WriteString("order = []\n")
		return b.String()
	}
	b.WriteString("order = [\n")
	for _, id := range order {
		fmt.Fprintf(&b, "  %q,\n", id)
	}
	b.WriteString("]\n")
	return b.String()
}
