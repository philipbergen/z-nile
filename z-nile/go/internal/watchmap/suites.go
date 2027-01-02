package watchmap

import (
	"fmt"
	"sort"

	"znile/internal/projects"
)

// Suite identifies a test suite: harness (tooling and root files) or game (game homes).
type Suite string

const (
	// SuiteHarness is the tooling and root test suite.
	SuiteHarness Suite = "harness"
	// SuiteGame is the game projects' test suite.
	SuiteGame Suite = "game"
)

// GameHomes returns the sorted project names in the game suite (the same set ForSuite uses).
func GameHomes() []string {
	out := make([]string, 0, len(gameHome))
	for name, ok := range gameHome {
		if ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// SuiteOf returns SuiteGame when project is in the game suite, else SuiteHarness.
func SuiteOf(project string) Suite {
	if gameHome[project] {
		return SuiteGame
	}
	return SuiteHarness
}

// SuiteProjects filters names to those belonging to which ("harness", "game", or "all") in registry order.
func SuiteProjects(names []string, which string) ([]string, error) {
	switch which {
	case "all":
		out := make([]string, len(names))
		copy(out, names)
		return out, nil
	case string(SuiteHarness), string(SuiteGame):
		want := Suite(which)
		out := make([]string, 0, len(names))
		for _, name := range names {
			if SuiteOf(name) == want {
				out = append(out, name)
			}
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unknown suite %q (want harness, game, or all)", which)
	}
}

// ChangedSuites returns the sorted suites touched by changed paths by location.
func ChangedSuites(rules Rules, changed []string) []Suite {
	var hasGame, hasHarness bool
	for _, p := range changed {
		if p == "" || rules.underRoot(p) {
			continue
		}
		if h, ok := rules.homeOf(p); ok && h.Prefix != "" {
			if SuiteOf(h.Name) == SuiteGame {
				hasGame = true
			} else {
				hasHarness = true
			}
		} else if gameHome[topFolder(p)] {
			hasGame = true
		} else {
			hasHarness = true
		}
	}
	var out []Suite
	if hasGame {
		out = append(out, SuiteGame)
	}
	if hasHarness {
		out = append(out, SuiteHarness)
	}
	return out
}

// Crossings returns the sorted paths in paths that spec's suite may not watch (dropped by ForSuite).
func Crossings(spec string, paths []string, reg *projects.Registry) []string {
	kept := map[string]bool{}
	for _, p := range ForSuite(spec, paths, reg) {
		kept[p] = true
	}
	var bad []string
	for _, p := range paths {
		if !kept[p] {
			bad = append(bad, p)
		}
	}
	return Unique(bad)
}
