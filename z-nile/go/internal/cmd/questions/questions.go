// Package questions implements the read-only `zn questions` CLI command (f0730).
package questions

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/projects"
	"znile/internal/publish"
	qmap "znile/internal/questions"
)

const usage = "usage: zn questions [--help|-h] [--all] [--project <name>]"

type itemMeta struct {
	id          string
	project     string
	title       string
	path        string
	text        string
	staleReason string
}

// Run executes `zn questions [--help|-h] [--all] [--project <name>]`.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	showAll, projectFilter, showHelp, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(env.Stderr, "%s\n%s\n", err.Error(), usage)
		return 2
	}
	if showHelp {
		fmt.Fprintln(env.Stdout, usage)
		return 0
	}

	reg, err := projects.Load(env.RepoRoot)
	if err != nil {
		fmt.Fprintf(env.Stderr, "questions: %v\n", err)
		return 1
	}

	rootToProject := make(map[string]string, len(reg.Projects))
	projectExists := make(map[string]bool, len(reg.Projects))
	for _, p := range reg.Projects {
		rootToProject[p.Root] = p.Name
		projectExists[p.Name] = true
	}
	if projectFilter != "" && !projectExists[projectFilter] {
		fmt.Fprintf(env.Stderr, "questions: unknown project %q\n%s\n", projectFilter, usage)
		return 2
	}

	items, err := scanTrackerDocs(env.RepoRoot, reg, rootToProject)
	if err != nil {
		fmt.Fprintf(env.Stderr, "questions: %v\n", err)
		return 1
	}
	byID := make(map[string]itemMeta, len(items))
	var docs []qmap.RawTrackerDoc
	docSkippedStale := 0
	for _, it := range items {
		byID[it.id] = it
		if projectFilter != "" && it.project != projectFilter {
			continue
		}
		rawDoc := qmap.RawTrackerDoc{
			ItemID:      it.id,
			Project:     it.project,
			Title:       it.title,
			Path:        it.path,
			StaleReason: it.staleReason,
			Text:        it.text,
		}
		if it.staleReason != "" && !showAll {
			if len(qmap.ParseOpenHuman(rawDoc)) > 0 {
				docSkippedStale++
			}
			continue
		}
		docs = append(docs, rawDoc)
	}

	mainRoot := env.RepoRoot
	if resolved, mErr := cli.MainRoot(ctx, env.RepoRoot, env.Environ); mErr == nil && resolved != "" {
		mainRoot = resolved
	}

	dispatchFiles, skippedStale, err := scanDispatchFiles(mainRoot, byID, showAll, projectFilter)
	if err != nil {
		fmt.Fprintf(env.Stderr, "questions: %v\n", err)
		return 1
	}

	m := qmap.Build(dispatchFiles, docs, skippedStale+docSkippedStale)
	fmt.Fprint(env.Stdout, qmap.RenderMarkdown(m))
	return 0
}

func parseArgs(args []string) (showAll bool, project string, showHelp bool, err error) {
	sawProject := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			showHelp = true
		case arg == "--all":
			showAll = true
		case arg == "--project":
			if sawProject {
				return false, "", false, errors.New("questions: --project given more than once")
			}
			if i+1 >= len(args) {
				return false, "", false, errors.New("questions: missing value for --project")
			}
			i++
			project = args[i]
			if project == "" {
				return false, "", false, errors.New("questions: empty value for --project")
			}
			sawProject = true
		case strings.HasPrefix(arg, "--project="):
			if sawProject {
				return false, "", false, errors.New("questions: --project given more than once")
			}
			project = strings.TrimPrefix(arg, "--project=")
			if project == "" {
				return false, "", false, errors.New("questions: empty value for --project")
			}
			sawProject = true
		case strings.HasPrefix(arg, "-"):
			return false, "", false, fmt.Errorf("questions: unknown flag %s", arg)
		default:
			return false, "", false, fmt.Errorf("questions: unexpected argument %q", arg)
		}
	}
	return showAll, project, showHelp, nil
}

func scanTrackerDocs(repoRoot string, reg projects.Registry, rootToProject map[string]string) ([]itemMeta, error) {
	var out []itemMeta
	for _, p := range reg.Projects {
		for _, sub := range []string{"issues", "rafts"} {
			base := filepath.Join(repoRoot, filepath.FromSlash(p.Root), sub)
			err := filepath.WalkDir(base, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					if errors.Is(walkErr, os.ErrNotExist) {
						return nil
					}
					return walkErr
				}
				if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
					return nil
				}
				relFS, err := filepath.Rel(repoRoot, path)
				if err != nil {
					return err
				}
				relSlash := filepath.ToSlash(relFS)
				id, itemRel, root, stale := parseTrackerItemDoc(relSlash)
				if id == "" || itemRel != id+".md" {
					return nil
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				text := string(raw)
				fm := cli.LenientFront(text)
				if stale == "" && stateutil.ClosedDoc(text) {
					stale = "closed"
				}
				if stale == "" && strings.Contains(relSlash, "/rafts/") {
					issues := strings.TrimSpace(fm["issues"])
					if issues == "" || issues == "[]" || issues == "[ ]" {
						stale = "empty-raft"
					}
				}
				proj := rootToProject[root]
				if proj == "" {
					proj = p.Name
				}
				out = append(out, itemMeta{
					id:          id,
					project:     proj,
					title:       fm["title"],
					path:        relSlash,
					text:        text,
					staleReason: stale,
				})
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// parseTrackerItemDoc parses a repo-relative tracker path, recognizing retired/ alongside active/ and done/.
func parseTrackerItemDoc(relSlash string) (id, itemRel, root, staleReason string) {
	if strings.Contains(relSlash, "/done/") {
		staleReason = "done"
	} else if strings.Contains(relSlash, "/retired/") {
		staleReason = "retired"
	}
	// publish.ItemPath strips active/ and done/ but not retired/; normalize retired/ only for parsing.
	probe := strings.Replace(relSlash, "/retired/", "/", 1)
	pid, prel, proot, ok := publish.ItemPath(probe)
	if !ok {
		return "", "", "", ""
	}
	return pid, prel, proot, staleReason
}

func scanDispatchFiles(mainRoot string, byID map[string]itemMeta, showAll bool, projectFilter string) ([]qmap.RawDispatchFile, int, error) {
	dispatchDir := spendutil.DispatchHomeAt(mainRoot)
	entries, err := os.ReadDir(dispatchDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, 0, nil
		}
		return nil, 0, err
	}

	var out []qmap.RawDispatchFile
	skippedStale := 0
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		itemID := ent.Name()
		qPath := filepath.Join(dispatchDir, itemID, "questions.md")
		raw, err := os.ReadFile(qPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, 0, err
		}
		text := string(raw)
		if strings.TrimSpace(text) == "" {
			continue
		}
		meta, hasMeta := byID[itemID]
		if projectFilter != "" && (!hasMeta || meta.project != projectFilter) {
			continue
		}
		staleReason := meta.staleReason
		if !hasMeta {
			staleReason = "missing"
		}
		if staleReason != "" && !showAll {
			skippedStale++
			continue
		}
		relPath := filepath.ToSlash(qPath)
		if rel, rErr := filepath.Rel(mainRoot, qPath); rErr == nil {
			relPath = filepath.ToSlash(rel)
		}
		out = append(out, qmap.RawDispatchFile{
			ItemID:      itemID,
			Project:     meta.project,
			Title:       meta.title,
			Path:        relPath,
			StaleReason: staleReason,
			Text:        text,
		})
	}
	return out, skippedStale, nil
}
