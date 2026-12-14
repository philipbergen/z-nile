package query

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/projects"
	"znile/internal/store"
)

// ScannedItem describes one tracker item folder discovered by a plain directory scan.
type ScannedItem struct {
	ID   string
	Path string
	Kind string
}

// ItemProblem describes one audit ITEM_CODES problem reported by list.
type ItemProblem struct {
	Level   string
	Code    string
	Path    string
	Message string
}

var (
	listStates    = []string{"backlog", "active", "done", "closed", "retired"}
	issueTokenRe  = regexp.MustCompile(`[A-Za-z0-9_-]+`)
	scanKinds     = []struct{ dir, space string }{{"issues", "issue"}, {"rafts", "raft"}}
	scanStateDirs = []string{"", "active/", "done/", "retired/"}
)

func spaceOfID(id string) string {
	if store.IsRaftID(id) {
		return "raft"
	}
	if store.IsIssueID(id) {
		return "issue"
	}
	return ""
}

func stateOfPath(path string) string {
	if strings.Contains(path, "/active/") {
		return "active"
	}
	if strings.Contains(path, "/done/") {
		return "done"
	}
	return "backlog"
}

// ScanItems scans every registered project root for issue and raft folders, sorted by repo-relative Path.
func ScanItems(dir string, reg projects.Registry) []ScannedItem {
	out := make([]ScannedItem, 0)
	for _, root := range reg.Roots() {
		for _, kind := range scanKinds {
			for _, st := range scanStateDirs {
				rel := root + "/" + kind.dir + "/" + st
				abs := filepath.Join(dir, filepath.FromSlash(rel))
				if !isDir(abs) {
					continue
				}
				entries, err := os.ReadDir(abs)
				if err != nil {
					continue
				}
				for _, e := range entries {
					name := e.Name()
					if spaceOfID(name) != "" && isDir(filepath.Join(abs, name)) {
						out = append(out, ScannedItem{
							ID:   name,
							Path: rel + name,
							Kind: kind.space,
						})
					}
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

// CheckItemCodes checks scanned items for audit.ITEM_CODES errors (no-slug, legacy-name, no-document, duplicate).
func CheckItemCodes(dir string, found []ScannedItem) []ItemProblem {
	problems := make([]ItemProblem, 0)
	byID := make(map[string][]string)
	byIDOrder := make([]string, 0)

	for _, f := range found {
		key := f.Kind + ":" + f.ID
		if _, exists := byID[key]; !exists {
			byIDOrder = append(byIDOrder, key)
		}
		byID[key] = append(byID[key], f.Path)

		abs := filepath.Join(dir, filepath.FromSlash(f.Path))
		doc := filepath.Join(abs, f.ID+".md")
		if isFile(doc) {
			raw, err := os.ReadFile(doc)
			var fm map[string]string
			if err == nil {
				fm = cli.LenientFront(string(raw))
			}
			if fm["slug"] == "" {
				problems = append(problems, ItemProblem{
					Level:   "error",
					Code:    "no-slug",
					Path:    f.Path,
					Message: fmt.Sprintf("%s.md has no slug:", f.ID),
				})
			}
		} else {
			legacy := ""
			if entries, err := os.ReadDir(abs); err == nil {
				prefix := f.ID + "-"
				for _, e := range entries {
					name := e.Name()
					if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".md") && len(name) > len(prefix)+len(".md") {
						legacy = name
					}
				}
			}
			if legacy != "" {
				problems = append(problems, ItemProblem{
					Level:   "error",
					Code:    "legacy-name",
					Path:    f.Path,
					Message: fmt.Sprintf("%s uses the legacy name; run tracker.sh migrate", legacy),
				})
			} else {
				problems = append(problems, ItemProblem{
					Level:   "error",
					Code:    "no-document",
					Path:    f.Path,
					Message: fmt.Sprintf("no %s.md", f.ID),
				})
			}
		}
	}

	for _, key := range byIDOrder {
		paths := byID[key]
		if len(paths) > 1 {
			for _, p := range paths {
				others := make([]string, 0, len(paths)-1)
				for _, q := range paths {
					if q != p {
						others = append(others, q)
					}
				}
				problems = append(problems, ItemProblem{
					Level:   "error",
					Code:    "duplicate",
					Path:    p,
					Message: "the same id is also at " + strings.Join(others, ", "),
				})
			}
		}
	}

	sort.Slice(problems, func(i, j int) bool {
		if problems[i].Path != problems[j].Path {
			return problems[i].Path < problems[j].Path
		}
		return problems[i].Code < problems[j].Code
	})
	return problems
}

// RunList lists tracker rafts and issues with optional state, tributary, and project filters and audits item codes.
func RunList(_ context.Context, pos []string, flagOpts map[string][]string, opts Options) error {
	opts = opts.normalized()
	reg, err := projects.Load(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	only, hasOnly, err := cli.ListedRoot(opts.Dir, opts.Env, flagOpts, reg)
	if err != nil {
		return cliFail(err.Error())
	}

	fullFound := ScanItems(opts.Dir, reg)

	stateWord := ""
	tributary := ""
	if len(pos) > 0 {
		known, err := ListTributaries(opts.Dir, reg, only)
		if err != nil {
			return cliFail(err.Error())
		}
		for _, word := range pos {
			if slices.Contains(listStates, word) && stateWord == "" {
				stateWord = word
			} else if slices.Contains(known, word) && tributary == "" {
				tributary = word
			} else {
				return cliFail(fmt.Sprintf(
					"list: %s is not a state or a tributary here, or repeats one; states: backlog, active, done, closed, retired; tributaries: %s",
					word,
					strings.Join(known, ", "),
				))
			}
		}
	}

	raftIDs := make(map[string]bool)
	for _, f := range fullFound {
		if f.Kind == "raft" && !strings.Contains(f.Path+"/", "/rafts/retired/") {
			raftIDs[f.ID] = true
		}
	}

	found := make([]ScannedItem, 0, len(fullFound))
	if hasOnly {
		prefix := only + "/"
		for _, f := range fullFound {
			if strings.HasPrefix(f.Path, prefix) {
				found = append(found, f)
			}
		}
	} else {
		found = append(found, fullFound...)
	}

	sort.Slice(found, func(i, j int) bool {
		if found[i].ID == found[j].ID {
			return found[i].Path < found[j].Path
		}
		return found[i].ID < found[j].ID
	})

	lineOf := make(map[string]string)
	for _, f := range found {
		if f.Kind != "issue" {
			continue
		}
		doc := filepath.Join(opts.Dir, filepath.FromSlash(f.Path), f.ID+".md")
		if isFile(doc) {
			if raw, rerr := os.ReadFile(doc); rerr == nil {
				lineOf[f.ID] = cli.LenientFront(string(raw))["tributary"]
			}
		}
	}

	for _, kind := range []string{"raft", "issue"} {
		for _, f := range found {
			doc := filepath.Join(opts.Dir, filepath.FromSlash(f.Path), f.ID+".md")
			if f.Kind != kind || spaceOfID(f.ID) != kind || !isFile(doc) {
				continue
			}
			state := stateOfPath(f.Path + "/")
			if strings.Contains(f.Path+"/", "/rafts/retired/") {
				state = "retired"
			}
			raw, rerr := os.ReadFile(doc)
			if rerr != nil {
				return engineErr(rerr)
			}
			fm := cli.LenientFront(string(raw))
			if kind == "issue" && state == "backlog" && cli.IsClosed(fm) {
				state = "closed"
			}
			show := state != "closed"
			if stateWord != "" {
				show = state == stateWord
			}
			if show && tributary != "" {
				var unit bool
				if kind == "raft" {
					unit = state != "retired"
				} else {
					unit = state != "closed" && !raftIDs[fm["raft"]]
				}
				own := TributaryNameOf(fm["tributary"], state == "done")
				names := []string{own}
				if kind == "raft" {
					members := issueTokenRe.FindAllString(fm["issues"], -1)
					lines := make([]string, 0, len(members))
					for _, m := range members {
						lines = append(lines, lineOf[m])
					}
					names = TributaryThemesOf(own, lines)
				}
				show = unit && slices.Contains(names, tributary)
			}
			if show {
				ftype := "?"
				if kind == "issue" {
					if t, ok := store.TypeForPrefix(f.ID[:1]); ok {
						ftype = t
					}
				} else if fm["type"] != "" {
					ftype = fm["type"]
				}
				label := fm["title"]
				if label == "" {
					label = fm["slug"]
				}
				suffix := ""
				if state == "closed" {
					suffix = fmt.Sprintf("  (won't do: %s)", cli.CloseReason(fm))
				}
				fmt.Fprintf(opts.Stdout, "%-6s %-8s %-8s %-7s %s%s\n", f.ID, state, ftype, fm["raft"], label, suffix)
			}
		}
	}

	probs := CheckItemCodes(opts.Dir, fullFound)
	if len(probs) > 0 {
		absPaths := cli.EnvLookup(opts.Env, "ZN_ABSOLUTE_PATHS") == "1"
		for _, p := range probs {
			pPath := p.Path
			if absPaths {
				pPath = cli.CallerPath(opts.Dir, opts.Env, p.Path)
			}
			fmt.Fprintf(opts.Stderr, "%s %s %s: %s\n", p.Level, p.Code, pPath, p.Message)
		}
		return silentFailError{}
	}

	// Shared 4-digit issue number warnings computed directly from fullFound (lenient frontmatter).
	seenIssue := make(map[string]bool)
	issueIDs := make([]string, 0)
	for _, f := range fullFound {
		if f.Kind != "issue" || !store.IsIssueID(f.ID) || strings.Contains(f.Path+"/", "/retired/") {
			continue
		}
		if seenIssue[f.ID] {
			continue
		}
		doc := filepath.Join(opts.Dir, filepath.FromSlash(f.Path), f.ID+".md")
		if isFile(doc) {
			seenIssue[f.ID] = true
			issueIDs = append(issueIDs, f.ID)
		}
	}
	sort.Strings(issueIDs)
	byNumber := make(map[string][]string)
	for _, id := range issueIDs {
		num := id[1:]
		byNumber[num] = append(byNumber[num], id)
	}
	shared := make([]string, 0)
	for num, ids := range byNumber {
		if len(ids) > 1 {
			shared = append(shared, num)
		}
	}
	sort.Strings(shared)
	for _, num := range shared {
		fmt.Fprintf(opts.Stderr, "warning: number %s is used by %s\n", num, strings.Join(byNumber[num], ", "))
	}
	return nil
}
