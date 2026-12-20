// Package mergeready implements `./zn merge-ready [<pr>] [--base <sha>] [--head <sha>] [--main <ref>]`:
// it reports whether a pull request may merge past a main branch that moved, requiring every commit
// main gained since the base to be tracker-only (via trackerstate.CheckEach) and disjoint from the PR.
package mergeready

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"znile/internal/trackerstate"
)

// Options holds the parsed command-line arguments for merge-ready.
type Options struct {
	PR   string
	Base string
	Head string
	Main string
	Help bool
}

// PRView is the subset of `gh pr view --json headRefOid,baseRefName,state` that merge-ready validates.
type PRView struct {
	HeadRefOid  string `json:"headRefOid"`
	BaseRefName string `json:"baseRefName"`
	State       string `json:"state"`
}

// ParseArgs parses merge-ready's positional PR argument and flags.
func ParseArgs(args []string) (Options, error) {
	var opts Options
	seen := map[string]bool{}
	setFlag := func(name string, dst *string, val string) error {
		if seen[name] {
			return fmt.Errorf("duplicate flag %s", name)
		}
		if val == "" {
			return fmt.Errorf("missing value for %s", name)
		}
		seen[name] = true
		*dst = val
		return nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			opts.Help = true
			return opts, nil
		case arg == "--base":
			if i+1 >= len(args) {
				return Options{}, fmt.Errorf("missing value for --base")
			}
			i++
			if err := setFlag("--base", &opts.Base, args[i]); err != nil {
				return Options{}, err
			}
		case strings.HasPrefix(arg, "--base="):
			if err := setFlag("--base", &opts.Base, strings.TrimPrefix(arg, "--base=")); err != nil {
				return Options{}, err
			}
		case arg == "--head":
			if i+1 >= len(args) {
				return Options{}, fmt.Errorf("missing value for --head")
			}
			i++
			if err := setFlag("--head", &opts.Head, args[i]); err != nil {
				return Options{}, err
			}
		case strings.HasPrefix(arg, "--head="):
			if err := setFlag("--head", &opts.Head, strings.TrimPrefix(arg, "--head=")); err != nil {
				return Options{}, err
			}
		case arg == "--main":
			if i+1 >= len(args) {
				return Options{}, fmt.Errorf("missing value for --main")
			}
			i++
			if err := setFlag("--main", &opts.Main, args[i]); err != nil {
				return Options{}, err
			}
		case strings.HasPrefix(arg, "--main="):
			if err := setFlag("--main", &opts.Main, strings.TrimPrefix(arg, "--main=")); err != nil {
				return Options{}, err
			}
		case strings.HasPrefix(arg, "-"):
			return Options{}, fmt.Errorf("unknown flag %s", arg)
		default:
			if opts.PR != "" {
				return Options{}, fmt.Errorf("unexpected extra argument %q", arg)
			}
			opts.PR = arg
		}
	}
	return opts, nil
}

// ParsePRJSON decodes and validates `gh pr view <pr> --json headRefOid,baseRefName,state`.
func ParsePRJSON(raw string) (PRView, error) {
	var pr PRView
	if err := json.Unmarshal([]byte(raw), &pr); err != nil {
		return PRView{}, fmt.Errorf("invalid gh pr view JSON: %w", err)
	}
	if !isHex(pr.HeadRefOid) {
		return PRView{}, fmt.Errorf("invalid or empty headRefOid %q", pr.HeadRefOid)
	}
	if pr.State != "OPEN" {
		return PRView{}, fmt.Errorf("PR state is %s, want OPEN", pr.State)
	}
	if pr.BaseRefName != "main" {
		return PRView{}, fmt.Errorf("PR baseRefName is %s, want main", pr.BaseRefName)
	}
	return pr, nil
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

// Overlap returns sorted, deduplicated lowercased paths that appear in both prEntries and mainEntries.
func Overlap(prEntries, mainEntries []trackerstate.Entry) []string {
	prPaths := make(map[string]bool, len(prEntries))
	for _, e := range prEntries {
		prPaths[strings.ToLower(e.Path)] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, e := range mainEntries {
		key := strings.ToLower(e.Path)
		if prPaths[key] && !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return out
}
