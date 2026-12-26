// Package hooks implements `./zn hooks [--check]` (c0189).
package hooks

import (
	"fmt"
	"strings"
)

const (
	// ConfigKey is the git configuration key that redirects the hooks directory.
	ConfigKey = "core.hooksPath"
	// Name is the hook filename installed under <git-common-dir>/hooks/.
	Name = "reference-transaction"
	// Source is the repository-relative path to the hook template.
	Source = "z-nile/lib/repo-hooks/reference-transaction"
	// Marker identifies a hook managed by `./zn hooks`.
	Marker = "# pickman-repo-hook: reference-transaction"
)

// Redirect is an effective git hooks directory setting that differs from the repository's own folder.
type Redirect struct {
	Scope string
	Path  string
}

// State is the pure input snapshot evaluated by Plan.
type State struct {
	Dest       string
	From       string
	Source     string
	Kind       string
	Installed  string
	Executable bool
	Reviewed   bool
	Redirects  []Redirect
}

// Result is the decision produced by Plan.
type Result struct {
	Action   string
	Problems []string
	Older    bool
}

// IsOurs reports whether text contains Marker as an exact line.
func IsOurs(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if line == Marker {
			return true
		}
	}
	return false
}

// Plan decides what `./zn hooks` should do for state and collects every problem.
func Plan(state State) Result {
	label := "this tree's " + Source
	if state.From == "origin/main" {
		label = "origin/main's " + Source
	}
	if state.Source == "" && state.From == "origin/main" {
		return Result{
			Action: "none",
			Problems: []string{
				fmt.Sprintf("hooks: origin/main has no %s yet, so there is nothing to install or check", Source),
			},
		}
	}
	var problems []string
	refuse := false
	older := false

	if state.Source == "" || !IsOurs(state.Source) {
		problems = append(problems, fmt.Sprintf("hooks: %s is missing or has no %q line, so there is nothing to install", label, Marker))
		refuse = true
	}
	for _, r := range state.Redirects {
		problems = append(problems, fmt.Sprintf("hooks: git reads hooks from %s (%s configuration), so %s would never run; remove that setting from your %s git configuration, or set it to this repository's own hooks folder", r.Path, r.Scope, state.Dest, r.Scope))
		refuse = true
	}

	switch state.Kind {
	case "link":
		problems = append(problems, fmt.Sprintf("hooks: %s is a symbolic link; ./zn hooks replaces only its own regular file: remove the link, then run ./zn hooks", state.Dest))
		refuse = true
	case "other":
		problems = append(problems, fmt.Sprintf("hooks: %s is not a regular file; ./zn hooks replaces only its own regular file: move it aside, then run ./zn hooks", state.Dest))
		refuse = true
	case "absent":
		problems = append(problems, fmt.Sprintf("hooks: %s is missing; run ./zn hooks", state.Dest))
	case "file":
		if state.Installed == "" || !IsOurs(state.Installed) {
			problems = append(problems, fmt.Sprintf("hooks: %s is a hook ./zn hooks does not recognise (no %q line); it never overwrites one: move it aside, then run ./zn hooks", state.Dest, Marker))
			refuse = true
		} else if state.Installed != state.Source {
			if state.Reviewed && state.Executable {
				older = true
				problems = append(problems, fmt.Sprintf("hooks: %s is an older reviewed copy of %s; run ./zn hooks to update", state.Dest, label))
			} else {
				problems = append(problems, fmt.Sprintf("hooks: %s differs from %s; run ./zn hooks", state.Dest, label))
			}
		} else if !state.Executable {
			problems = append(problems, fmt.Sprintf("hooks: %s is not executable, so git skips it; run ./zn hooks", state.Dest))
		}
	default:
		problems = append(problems, fmt.Sprintf("hooks: %s is not a regular file; ./zn hooks replaces only its own regular file: move it aside, then run ./zn hooks", state.Dest))
		refuse = true
	}

	if refuse {
		return Result{Action: "refuse", Problems: problems}
	}
	action := "ok"
	if len(problems) > 0 {
		action = "install"
	}
	return Result{
		Action:   action,
		Problems: problems,
		Older:    older && len(problems) == 1,
	}
}

// BlobIDs extracts non-zero new blob SHAs from `git log --first-parent --format= --raw --no-abbrev` output.
func BlobIDs(raw string) map[string]bool {
	out := make(map[string]bool)
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, ":") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		newSHA := fields[3]
		if len(newSHA) == 0 || isAllZeroHex(newSHA) {
			continue
		}
		if isLowerHex(newSHA) {
			out[newSHA] = true
		}
	}
	return out
}

func isLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func isAllZeroHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return true
}

// Redirects returns the effective redirect from `git config --show-scope --get-all` output, dropping command scope and own.
func Redirects(listed, own string) []Redirect {
	var winner *Redirect
	for _, line := range strings.Split(listed, "\n") {
		scope, path, ok := strings.Cut(line, "\t")
		if !ok || scope == "" || scope == "command" {
			continue
		}
		r := Redirect{Scope: scope, Path: path}
		winner = &r
	}
	if winner != nil && winner.Path != own {
		return []Redirect{*winner}
	}
	return nil
}
