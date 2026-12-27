package rebalance

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/tributarydesc"
	"znile/internal/frontmatter"
	"znile/internal/fsx"
	"znile/internal/projects"
	"znile/internal/statebus"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	td "znile/internal/tributarydesc"
)

// Usage is the command-line usage banner for rebalance-tributaries.
const Usage = "usage: ./zn rebalance-tributaries [--project <name>] [--apply]"

type options struct {
	project string
	apply   bool
	help    bool
}

func parseArgs(args []string) (options, error) {
	var opts options
	seenProject := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h":
			opts.help = true
			return opts, nil
		case "--apply":
			opts.apply = true
		case "--project":
			if seenProject {
				return opts, fmt.Errorf("duplicate --project flag\n%s", Usage)
			}
			if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return opts, fmt.Errorf("--project requires a project name\n%s", Usage)
			}
			opts.project = args[i+1]
			seenProject = true
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				return opts, fmt.Errorf("unknown flag %s\n%s", args[i], Usage)
			}
			return opts, fmt.Errorf("unexpected argument %s\n%s", args[i], Usage)
		}
	}
	return opts, nil
}

// Run executes `zn rebalance-tributaries [--project <name>] [--apply]`.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(e.Stderr, err)
		return 1
	}
	if opts.help {
		fmt.Fprintln(e.Stdout, Usage)
		return 0
	}
	if opts.apply {
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "rebalance-tributaries --apply", "", ""); err != nil {
			fmt.Fprintln(e.Stderr, err)
			return 1
		}
	}

	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		fmt.Fprintf(e.Stderr, "rebalance-tributaries: %v\n", err)
		return 1
	}
	flagOpts := map[string][]string{}
	if opts.project != "" {
		flagOpts["--project"] = []string{opts.project}
	}
	onlyRoot, scoped, err := cli.ListedRoot(e.RepoRoot, e.Environ, flagOpts, reg)
	if err != nil {
		fmt.Fprintf(e.Stderr, "rebalance-tributaries: %v\n%s\n", err, Usage)
		return 1
	}

	targets := reg.Projects
	if scoped {
		targets = nil
		for _, p := range reg.Projects {
			if p.Root == onlyRoot {
				targets = append(targets, p)
				break
			}
		}
	}

	bus := statebus.Bus{RepoRoot: e.RepoRoot, Env: e.Environ}
	overlay, _, err := bus.ReadStatusAll(ctx)
	if err != nil {
		fmt.Fprintf(e.Stderr, "rebalance-tributaries: reading local status overlay: %v\n", err)
		return 1
	}
	var originBlobs map[string]string
	if len(overlay) > 0 {
		if _, blobs, _, berr := stateutil.OriginTreeWithBlobs(ctx, e.RepoRoot, e.Environ); berr == nil {
			originBlobs = blobs
		}
	}

	var total Plan
	for _, p := range targets {
		plan, skipProject, err := planOneProject(e.RepoRoot, p, opts.project != "", overlay, originBlobs)
		if err != nil {
			fmt.Fprintf(e.Stderr, "rebalance-tributaries: %v\n", err)
			return 1
		}
		if skipProject {
			continue
		}
		total.Assignments = append(total.Assignments, plan.Assignments...)
		total.Skipped += plan.Skipped
	}

	sort.Slice(total.Assignments, func(i, j int) bool {
		if total.Assignments[i].Root != total.Assignments[j].Root {
			return total.Assignments[i].Root < total.Assignments[j].Root
		}
		return total.Assignments[i].ID < total.Assignments[j].ID
	})

	if len(total.Assignments) == 0 {
		fmt.Fprintln(e.Stdout, FormatSummary(total, opts.apply))
		return 0
	}

	for _, a := range total.Assignments {
		fmt.Fprintln(e.Stdout, FormatLine(a))
	}
	if !opts.apply {
		fmt.Fprintln(e.Stdout, FormatSummary(total, false))
		return 0
	}

	type pendingWrite struct {
		path string
		data []byte
	}
	writes := make([]pendingWrite, 0, len(total.Assignments))
	for _, a := range total.Assignments {
		full := filepath.Join(e.RepoRoot, filepath.FromSlash(a.DocPath))
		raw, err := os.ReadFile(full)
		if err != nil {
			fmt.Fprintf(e.Stderr, "rebalance-tributaries: %s: %v\n", a.DocPath, err)
			return 1
		}
		doc, err := frontmatter.Parse(string(raw))
		if err != nil {
			fmt.Fprintf(e.Stderr, "rebalance-tributaries: %s: %v\n", a.DocPath, err)
			return 1
		}
		if err := doc.Set("tributary", a.To); err != nil {
			fmt.Fprintf(e.Stderr, "rebalance-tributaries: %s: %v\n", a.DocPath, err)
			return 1
		}
		writes = append(writes, pendingWrite{path: full, data: doc.Bytes()})
	}

	for _, w := range writes {
		if err := fsx.ReplaceFile(w.path, w.data, 0o644); err != nil {
			fmt.Fprintf(e.Stderr, "rebalance-tributaries: write %s: %v\n", w.path, err)
			return 1
		}
	}
	tribTargets := make([]td.Target, 0, len(total.Assignments)*2)
	for _, a := range total.Assignments {
		tribTargets = append(tribTargets,
			td.Target{Project: a.Project, Tributary: a.From},
			td.Target{Project: a.Project, Tributary: a.To},
		)
	}
	tributarydesc.TriggerAsync(ctx, e, tribTargets)
	fmt.Fprintln(e.Stdout, FormatSummary(total, true))
	return 0
}

func planOneProject(repoRoot string, p projects.Project, explicit bool, overlay map[string]statebus.StatusRecord, originBlobs map[string]string) (Plan, bool, error) {
	tribRel := p.Root + "/" + query.TributariesFile
	tribPath := filepath.Join(repoRoot, filepath.FromSlash(tribRel))
	raw, err := os.ReadFile(tribPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if explicit {
				return Plan{}, false, fmt.Errorf("%s is missing", tribRel)
			}
			return Plan{}, true, nil
		}
		return Plan{}, false, fmt.Errorf("%s: %w", tribRel, err)
	}
	defined, err := query.ParseTributaries(string(raw))
	if err != nil {
		return Plan{}, false, fmt.Errorf("%s: %v", tribRel, err)
	}
	if probs := query.CheckTributaries(defined); len(probs) > 0 {
		return Plan{}, false, fmt.Errorf("%s: %s", tribRel, strings.Join(probs, "; "))
	}

	rafts, liveRafts, liveMembers, err := scanKind(repoRoot, p, "rafts", store.IsRaftID, overlay, originBlobs, nil, nil)
	if err != nil {
		return Plan{}, false, err
	}
	issues, _, _, err := scanKind(repoRoot, p, "issues", store.IsIssueID, overlay, originBlobs, liveRafts, liveMembers)
	if err != nil {
		return Plan{}, false, err
	}

	plan, err := PlanProject(ProjectInput{
		Name:      p.Name,
		Root:      p.Root,
		Defined:   defined,
		Tickets:   issues,
		RaftUnits: rafts,
	})
	return plan, false, err
}

func scanKind(
	repoRoot string,
	p projects.Project,
	subdir string,
	matchID func(string) bool,
	overlay map[string]statebus.StatusRecord,
	originBlobs map[string]string,
	liveRafts map[string]bool,
	liveMembers map[string]bool,
) ([]Ticket, map[string]bool, map[string]bool, error) {
	var out []Ticket
	live := make(map[string]bool)
	members := make(map[string]bool)
	folders := []struct {
		state string
		rel   string
	}{
		{"backlog", ""},
		{"active", "active"},
		{"done", "done"},
		{"retired", "retired"},
	}
	base := filepath.Join(repoRoot, filepath.FromSlash(p.Root), subdir)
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
			return nil, nil, nil, fmt.Errorf("scan %s: %w", dir, err)
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			id := ent.Name()
			if !matchID(id) {
				continue
			}
			docRel := p.Root + "/" + subdir
			if f.rel != "" {
				docRel += "/" + f.rel
			}
			docRel += "/" + id + "/" + id + ".md"
			docFull := filepath.Join(repoRoot, filepath.FromSlash(docRel))
			raw, err := os.ReadFile(docFull)
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				return nil, nil, nil, fmt.Errorf("read %s: %w", docRel, err)
			}
			text := string(raw)
			fields := cli.LenientFront(text)
			status, _, _ := stateutil.EffectiveStatusOverlayFor(fields, f.state, originBlobs[docRel], overlay, id)
			if fields["wont_do"] != "" {
				status = "closed"
			}
			raft := fields["raft"]
			if subdir == "rafts" && f.state != "retired" && f.state != "done" && status != "closed" {
				live[id] = true
				for _, mid := range frontmatter.IDList(fields["issues"]) {
					members[mid] = true
				}
			}
			out = append(out, Ticket{
				ID:          id,
				Root:        p.Root,
				Project:     p.Name,
				DocPath:     docRel,
				FolderState: f.state,
				Status:      status,
				Raft:        raft,
				Cohort:      fields["cohort"],
				DependsOn:   frontmatter.IDList(fields["depends_on"]),
				Tributary:   fields["tributary"],
				Pinned:      fields["tributary_pinned"] == "true",
				HasLiveRaft: (liveRafts != nil && liveRafts[raft]) || (liveMembers != nil && liveMembers[id]),
				Title:       fields["title"],
				Slug:        fields["slug"],
				Problem:     trackerfmt.ContractSection(text, "Problem"),
				Solution:    trackerfmt.ContractSection(text, "Solution"),
			})
		}
	}
	return out, live, members, nil
}
