package tributarydesc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/query"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	td "znile/internal/tributarydesc"
)

// collectProject reads tributaries.toml and all issues/rafts for one project.
// When explicit is false and tributaries.toml is missing or empty, skip is true.
// When scoped is false and onlyTrib is absent from this project, skip is true so other projects are still checked.
func collectProject(repoRoot string, p projects.Project, explicit, scoped bool, onlyTrib string) ([]td.TributaryInput, bool, error) {
	tribRel := p.Root + "/" + query.TributariesFile
	tribPath := filepath.Join(repoRoot, filepath.FromSlash(tribRel))
	raw, err := os.ReadFile(tribPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if explicit {
				return nil, false, fmt.Errorf("%s is missing", tribRel)
			}
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("%s: %w", tribRel, err)
	}
	defined, err := query.ParseTributaries(string(raw))
	if err != nil {
		return nil, false, fmt.Errorf("%s: %v", tribRel, err)
	}
	if probs := query.CheckTributaries(defined); len(probs) > 0 {
		return nil, false, fmt.Errorf("%s: %s", tribRel, strings.Join(probs, "; "))
	}
	if len(defined) == 0 {
		if explicit {
			return nil, false, fmt.Errorf("%s defines no tributaries", tribRel)
		}
		return nil, true, nil
	}

	selected := make([]query.Tributary, 0, len(defined))
	for _, t := range defined {
		if onlyTrib != "" && t.Name != onlyTrib {
			continue
		}
		if err := td.ValidateName(t.Name); err != nil {
			return nil, false, fmt.Errorf("%s: tributary %q: %v", tribRel, t.Name, err)
		}
		selected = append(selected, t)
	}
	if onlyTrib != "" && len(selected) == 0 {
		if scoped {
			return nil, false, fmt.Errorf("tributary %q is not defined in %s", onlyTrib, tribRel)
		}
		return nil, true, nil
	}

	byName := make(map[string]*td.TributaryInput, len(selected))
	ordered := make([]*td.TributaryInput, 0, len(selected))
	for _, t := range selected {
		in := &td.TributaryInput{
			Project: p.Name,
			Root:    p.Root,
			Name:    t.Name,
			Purpose: t.Purpose,
		}
		byName[t.Name] = in
		ordered = append(ordered, in)
	}

	if err := scanItems(repoRoot, p.Root, "issues", "issue", store.IsIssueID, byName); err != nil {
		return nil, false, err
	}
	if err := scanItems(repoRoot, p.Root, "rafts", "raft", store.IsRaftID, byName); err != nil {
		return nil, false, err
	}

	out := make([]td.TributaryInput, 0, len(ordered))
	for _, in := range ordered {
		out = append(out, *in)
	}
	return out, false, nil
}

func scanItems(repoRoot, rootRel, subdir, kind string, matchID func(string) bool, byName map[string]*td.TributaryInput) error {
	folders := []struct {
		bucket string
		rel    string
	}{
		{"backlog", ""},
		{"active", "active"},
		{"done", "done"},
	}
	base := filepath.Join(repoRoot, filepath.FromSlash(rootRel), subdir)
	for _, f := range folders {
		dir := base
		if f.rel != "" {
			dir = filepath.Join(base, f.rel)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return fmt.Errorf("scan %s: %w", dir, err)
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			id := ent.Name()
			if !matchID(id) {
				continue
			}
			itemDir := filepath.Join(dir, id)
			docPath := filepath.Join(itemDir, id+".md")
			raw, err := os.ReadFile(docPath)
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				return fmt.Errorf("read %s: %w", docPath, err)
			}
			text := string(raw)
			fields := cli.LenientFront(text)
			trib := strings.TrimSpace(fields["tributary"])
			target, ok := byName[trib]
			if !ok {
				continue
			}

			status := td.NormalizeStatus(cli.EffectiveStatus(fields, f.bucket))
			if fields["wont_do"] != "" || status == "closed" {
				target.Counts.Closed++
				continue
			}

			summary := firstNonEmptyLine(trackerfmt.ContractSection(text, "Solution"))
			if summary == "" {
				summary = firstNonEmptyLine(trackerfmt.ContractSection(text, "Problem"))
			}
			choices := extractChoices(itemDir, text)

			item := td.TicketSummary{
				ID:        id,
				Kind:      kind,
				Title:     strings.TrimSpace(fields["title"]),
				Status:    status,
				Bucket:    f.bucket,
				Raft:      strings.TrimSpace(fields["raft"]),
				DependsOn: frontmatter.IDList(fields["depends_on"]),
				Summary:   summary,
				Choices:   choices,
			}

			switch f.bucket {
			case "done":
				target.Counts.Done++
				target.Done = append(target.Done, item)
			case "active":
				target.Counts.Active++
				target.Active = append(target.Active, item)
			default:
				target.Counts.Backlog++
				target.Backlog = append(target.Backlog, item)
			}
		}
	}
	return nil
}

func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "<!--") {
			continue
		}
		return t
	}
	return ""
}

func extractChoices(itemDir, docText string) []string {
	var out []string
	if raw, err := os.ReadFile(filepath.Join(itemDir, "guesses.md")); err == nil {
		if guesses, perr := trackerfmt.ParseGuesses(string(raw)); perr == nil {
			for _, g := range guesses {
				line := strings.TrimSpace(g.ID + ": " + g.Chose)
				if line != ":" && line != "" {
					out = append(out, line)
				}
			}
		}
	}
	for _, line := range strings.Split(docText, "\n") {
		t := strings.TrimSpace(line)
		if strings.Contains(t, "Decided with the user") || strings.Contains(t, "Scope decision") {
			out = append(out, t)
		}
	}
	return out
}
