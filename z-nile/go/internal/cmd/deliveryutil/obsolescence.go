package deliveryutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/frontmatter"
	"znile/internal/obsolescence"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// RunObsolescenceSweep scans open backlog tickets across all registered roots against baseSHA..bindSHA without modifying any file.
func RunObsolescenceSweep(ctx context.Context, env guardutil.Env, tracker *store.Tracker, raft store.Item, bindIDs []string, baseSHA, bindSHA string) (obsolescence.Report, error) {
	e := env.Normalized()
	var changes []obsolescence.ChangedFile
	if baseSHA != "" && bindSHA != "" {
		raw, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "diff-tree", "-r", "--name-status", "-M", "--no-commit-id", baseSHA, bindSHA)
		if err != nil || code != 0 {
			return obsolescence.Report{}, GitFailure([]string{"diff-tree", "-r", "--name-status", "-M", "--no-commit-id", baseSHA, bindSHA}, code, raw, stderr, err)
		}
		changes = obsolescence.ParseDiffTree(raw)
	}

	landedTitles := make(map[string]string, len(bindIDs))
	landedSupersede := make(map[string][]string, len(bindIDs))
	for _, id := range bindIDs {
		item, err := tracker.Find(id)
		if err != nil || item == nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(item.Doc)))
		if err != nil {
			continue
		}
		doc := string(raw)
		fm := cli.LenientFront(doc)
		title := strings.TrimSpace(fm["title"])
		if title == "" {
			title = item.Slug
		}
		landedTitles[id] = title
		if sups := obsolescence.ParseSupersedes(doc); len(sups) > 0 {
			landedSupersede[id] = sups
		}
	}

	homes := make([]string, 0, len(tracker.Registry.Projects))
	for _, p := range tracker.Registry.Projects {
		if p.Home != "" && p.Home != "." {
			homes = append(homes, p.Home)
		}
	}

	var tickets []obsolescence.BacklogTicket
	for _, root := range tracker.Roots() {
		home := "."
		if p, ok := tracker.Registry.ProjectOf(root); ok && p.Home != "" {
			home = p.Home
		}
		issuesDir := filepath.Join(e.RepoRoot, filepath.FromSlash(root), "issues")
		entries, err := os.ReadDir(issuesDir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			id := ent.Name()
			if id == "active" || id == "done" {
				continue
			}
			docPath := filepath.Join(issuesDir, id, id+".md")
			raw, err := os.ReadFile(docPath)
			if err != nil {
				continue
			}
			doc := string(raw)
			fm := cli.LenientFront(doc)
			status := strings.TrimSpace(fm["status"])
			if strings.HasPrefix(status, "closed") {
				continue
			}
			title := strings.TrimSpace(fm["title"])
			if title == "" {
				title = strings.TrimSpace(fm["slug"])
			}
			var touched []string
			if rawTouched := trackerfmt.TouchedModules(doc); len(rawTouched) > 0 {
				touched = Owned(home, rawTouched, homes)
			}
			tickets = append(tickets, obsolescence.BacklogTicket{
				ID:        id,
				Title:     title,
				Slug:      strings.TrimSpace(fm["slug"]),
				Status:    status,
				State:     "backlog",
				DependsOn: frontmatter.IDList(fm["depends_on"]),
				Touched:   touched,
				Body:      doc,
			})
		}
	}

	var treePrefixes map[string]bool
	var treeLoaded bool
	var treeFailed bool
	var treeHasPrefix func(prefix string) bool
	if bindSHA != "" {
		treeHasPrefix = func(prefix string) bool {
			if !treeLoaded {
				treeLoaded = true
				treePrefixes = make(map[string]bool)
				out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-tree", "-r", "--name-only", "-z", bindSHA)
				if err != nil || code != 0 {
					treeFailed = true
					return true // fail safe: do not falsely claim a directory is gone when ls-tree fails
				}
				for _, rel := range strings.Split(out, "\x00") {
					if rel == "" {
						continue
					}
					dir := rel
					for {
						idx := strings.LastIndexByte(dir, '/')
						if idx <= 0 {
							break
						}
						dir = dir[:idx]
						treePrefixes[dir+"/"] = true
					}
				}
			}
			if treeFailed {
				return true
			}
			return treePrefixes[prefix]
		}
	}

	sortedIDs := append([]string(nil), bindIDs...)
	sort.Strings(sortedIDs)
	return obsolescence.Scan(obsolescence.Input{
		RaftID:          raft.ID,
		LandedIDs:       sortedIDs,
		LandedTitles:    landedTitles,
		LandedSupersede: landedSupersede,
		Changes:         changes,
		TreeHasPrefix:   treeHasPrefix,
		Tickets:         tickets,
	}), nil
}

// UpdateObsolescencePR idempotently merges section into the PR description for layerName on GitHub, warning to stderr on any failure.
func UpdateObsolescencePR(ctx context.Context, env guardutil.Env, layerName, section string) {
	e := env.Normalized()
	if strings.TrimSpace(section) == "" || strings.TrimSpace(layerName) == "" {
		return
	}
	if !cli.HasOrigin(ctx, e.RepoRoot, e.Environ) || !OnGitHub(ctx, e.RepoRoot, e.Environ) {
		return
	}
	out, stderr, code, err := CaptureCommand(ctx, e.RepoRoot, e.Environ,
		"gh", "pr", "list", "--head", layerName, "--state", "all", "--json", "number", "-q", ".[0].number")
	if err != nil || code != 0 {
		fmt.Fprintf(e.Stderr, "warning: obsolescence sweep could not look up PR for %s: %s\n", layerName, ghErrText(stderr, out, err))
		return
	}
	num := strings.TrimSpace(out)
	if num == "" || num == "null" {
		return
	}
	existing, stderr, code, err := CaptureCommand(ctx, e.RepoRoot, e.Environ,
		"gh", "pr", "view", num, "--json", "body", "-q", ".body")
	if err != nil || code != 0 {
		fmt.Fprintf(e.Stderr, "warning: obsolescence sweep could not read PR #%s body: %s\n", num, ghErrText(stderr, existing, err))
		return
	}
	merged := obsolescence.MergePRSection(existing, section)
	cmd, cerr := stateutilCommandWithStdin(ctx, e, "gh", []string{"pr", "edit", num, "--body-file", "-"}, merged)
	if cerr != nil {
		fmt.Fprintf(e.Stderr, "warning: obsolescence sweep could not update PR #%s body: %v\n", num, cerr)
		return
	}
	if editOut, editErr := cmd.CombinedOutput(); editErr != nil {
		fmt.Fprintf(e.Stderr, "warning: obsolescence sweep could not update PR #%s body: %s\n", num, ghErrText(string(editOut), "", editErr))
	}
}

func ghErrText(stderr, stdout string, err error) string {
	if s := strings.TrimSpace(stderr); s != "" {
		return s
	}
	if s := strings.TrimSpace(stdout); s != "" {
		return s
	}
	if err != nil {
		return err.Error()
	}
	return "unknown error"
}
