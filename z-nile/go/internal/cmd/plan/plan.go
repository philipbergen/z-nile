// Package plan implements `./zn plan` for managing per-tributary delivery order files (<root>/plans/<tributary>.toml).
package plan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/tributaryplan"
)

const usage = `usage: ./zn plan show <tributary> [--project <name>] [--json]
       ./zn plan set <tributary> [<id>...] [--project <name>] [--local]
       ./zn plan add <tributary> <id> [--before <other> | --after <other>] [--project <name>] [--local]
       ./zn plan remove <tributary> <id> [--project <name>] [--local]
       ./zn plan move <tributary> <id> --before <other> | --after <other> | --top | --bottom [--project <name>] [--local]
       ./zn plan check [<tributary>] [--project <name>]`

// Run executes `./zn plan`.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	if err := run(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "plan", err)
	}
	return 0
}

type parsedFlags struct {
	pos     []string
	project string
	jsonOut bool
	local   bool
	before  string
	after   string
	top     bool
	bottom  bool
	help    bool
}

func parseArgs(args []string) (parsedFlags, error) {
	var f parsedFlags
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--help" || a == "-h":
			f.help = true
		case a == "--json":
			f.jsonOut = true
		case a == "--local":
			f.local = true
		case a == "--top":
			f.top = true
		case a == "--bottom":
			f.bottom = true
		case a == "--project":
			if i+1 >= len(args) {
				return f, stateutil.CLIFail("--project requires a value")
			}
			i++
			f.project = args[i]
		case strings.HasPrefix(a, "--project="):
			f.project = strings.TrimPrefix(a, "--project=")
		case a == "--before":
			if i+1 >= len(args) {
				return f, stateutil.CLIFail("--before requires an ID")
			}
			i++
			f.before = args[i]
		case strings.HasPrefix(a, "--before="):
			f.before = strings.TrimPrefix(a, "--before=")
		case a == "--after":
			if i+1 >= len(args) {
				return f, stateutil.CLIFail("--after requires an ID")
			}
			i++
			f.after = args[i]
		case strings.HasPrefix(a, "--after="):
			f.after = strings.TrimPrefix(a, "--after=")
		case strings.HasPrefix(a, "-"):
			return f, stateutil.CLIFailf("unknown flag %s\n%s", a, usage)
		default:
			f.pos = append(f.pos, a)
		}
	}
	return f, nil
}

func run(ctx context.Context, e guardutil.Env, args []string) error {
	f, err := parseArgs(args)
	if err != nil {
		return err
	}
	if f.help || (len(f.pos) == 1 && f.pos[0] == "help") {
		fmt.Fprintln(e.Stdout, usage)
		return nil
	}
	if len(f.pos) == 0 {
		return stateutil.CLIFail(usage)
	}
	verb := f.pos[0]
	switch verb {
	case "show":
		return runShow(e, f)
	case "check":
		return runCheck(e, f)
	case "set", "add", "remove", "move":
		return runMutate(ctx, e, verb, f)
	default:
		return stateutil.CLIFailf("unknown subcommand %q\n%s", verb, usage)
	}
}

func loadDefinedTributariesFromDisk(repoRoot, root string) ([]query.Tributary, error) {
	rel := root + "/" + query.TributariesFile
	abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
	raw, err := os.ReadFile(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	list, err := query.ParseTributaries(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	return list, nil
}

func hasTributary(list []query.Tributary, name string) bool {
	for _, tr := range list {
		if tr.Name == name {
			return true
		}
	}
	return false
}

func resolveProjectForTributary(e guardutil.Env, reg projects.Registry, projectFlag, tributary string) (projects.Project, error) {
	if err := tributaryplan.ValidTributaryName(tributary); err != nil {
		return projects.Project{}, err
	}
	if projectFlag != "" {
		p, ok := reg.Named(projectFlag)
		if !ok {
			return projects.Project{}, fmt.Errorf("unknown project %q", projectFlag)
		}
		return p, nil
	}
	if here := cli.HereDir(e.RepoRoot, e.Environ); here != "" {
		if p, ok := reg.InDir(here); ok && p.Root != "" {
			return p, nil
		}
	}
	var matches []projects.Project
	for _, p := range reg.Projects {
		list, err := loadDefinedTributariesFromDisk(e.RepoRoot, p.Root)
		if err != nil {
			return projects.Project{}, err
		}
		if hasTributary(list, tributary) {
			matches = append(matches, p)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		names := make([]string, 0, len(matches))
		for _, m := range matches {
			names = append(names, m.Name)
		}
		sort.Strings(names)
		return projects.Project{}, fmt.Errorf("tributary %q is defined in multiple projects (%s); pass --project <name>", tributary, strings.Join(names, ", "))
	}
	return projects.Project{}, fmt.Errorf("tributary %q is not defined in any project's %s", tributary, query.TributariesFile)
}

func resolveProjectsForCheck(e guardutil.Env, reg projects.Registry, projectFlag, tributary string) ([]projects.Project, error) {
	if tributary != "" {
		p, err := resolveProjectForTributary(e, reg, projectFlag, tributary)
		if err != nil {
			return nil, err
		}
		return []projects.Project{p}, nil
	}
	if projectFlag != "" {
		p, ok := reg.Named(projectFlag)
		if !ok {
			return nil, fmt.Errorf("unknown project %q", projectFlag)
		}
		return []projects.Project{p}, nil
	}
	if here := cli.HereDir(e.RepoRoot, e.Environ); here != "" {
		if p, ok := reg.InDir(here); ok && p.Root != "" {
			return []projects.Project{p}, nil
		}
	}
	return reg.Projects, nil
}

func readPlanFromDisk(repoRoot, relPath string) (tributaryplan.Plan, bool, error) {
	abs := filepath.Join(repoRoot, filepath.FromSlash(relPath))
	raw, err := os.ReadFile(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return tributaryplan.Plan{Order: []string{}}, false, nil
	}
	if err != nil {
		return tributaryplan.Plan{}, false, fmt.Errorf("%s: %w", relPath, err)
	}
	p, err := tributaryplan.Parse(string(raw))
	if err != nil {
		return tributaryplan.Plan{}, true, fmt.Errorf("%s: %w", relPath, err)
	}
	return p, true, nil
}

// collectDiskTrackerIDs returns all tracker IDs present under issues/{,active/,done/} and rafts/{,active/,done/} across all roots (excluding retired/).
func collectDiskTrackerIDs(repoRoot string, reg projects.Registry) map[string]bool {
	ids := make(map[string]bool)
	for _, it := range query.ScanItems(repoRoot, reg) {
		if strings.Contains(it.Path, "/retired/") {
			continue
		}
		ids[it.ID] = true
	}
	return ids
}

// collectSnapshotTrackerIDs returns all tracker IDs present under issues/{,active/,done/} and rafts/{,active/,done/} in snap.
func collectSnapshotTrackerIDs(snap publish.Snapshot) map[string]bool {
	ids := make(map[string]bool)
	for _, p := range snap.Paths {
		if strings.Contains(p, "/retired/") {
			continue
		}
		id, rel, root, ok := publish.ItemPath(p)
		if !ok || rel != id+".md" || !slices.Contains(snap.Roots, root) {
			continue
		}
		ids[id] = true
	}
	return ids
}

func runShow(e guardutil.Env, f parsedFlags) error {
	if len(f.pos) != 2 || f.local || f.before != "" || f.after != "" || f.top || f.bottom {
		return stateutil.CLIFail(usage)
	}
	trib := f.pos[1]
	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		return err
	}
	proj, err := resolveProjectForTributary(e, reg, f.project, trib)
	if err != nil {
		return err
	}
	list, err := loadDefinedTributariesFromDisk(e.RepoRoot, proj.Root)
	if err != nil {
		return err
	}
	if !hasTributary(list, trib) {
		return fmt.Errorf("tributary %s is not defined in %s/%s", trib, proj.Root, query.TributariesFile)
	}
	relPath, err := tributaryplan.PlanRelPath(proj.Root, trib)
	if err != nil {
		return err
	}
	p, _, err := readPlanFromDisk(e.RepoRoot, relPath)
	if err != nil {
		return err
	}
	if f.jsonOut {
		payload := struct {
			Project   string   `json:"project"`
			Tributary string   `json:"tributary"`
			Path      string   `json:"path"`
			Order     []string `json:"order"`
		}{
			Project:   proj.Name,
			Tributary: trib,
			Path:      relPath,
			Order:     p.Order,
		}
		if payload.Order == nil {
			payload.Order = []string{}
		}
		raw, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(e.Stdout, string(raw))
		return nil
	}
	for _, id := range p.Order {
		fmt.Fprintln(e.Stdout, id)
	}
	return nil
}

func runCheck(e guardutil.Env, f parsedFlags) error {
	if len(f.pos) > 2 || f.local || f.jsonOut || f.before != "" || f.after != "" || f.top || f.bottom {
		return stateutil.CLIFail(usage)
	}
	tribArg := ""
	if len(f.pos) == 2 {
		tribArg = f.pos[1]
	}
	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		return err
	}
	projs, err := resolveProjectsForCheck(e, reg, f.project, tribArg)
	if err != nil {
		return err
	}
	trackerIDs := collectDiskTrackerIDs(e.RepoRoot, reg)
	roots := reg.Roots()
	var problems []string
	for _, proj := range projs {
		list, err := loadDefinedTributariesFromDisk(e.RepoRoot, proj.Root)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		if tribArg != "" {
			if !hasTributary(list, tribArg) {
				problems = append(problems, fmt.Sprintf("%s/%s/%s.toml: tributary %s is not defined in %s", proj.Root, tributaryplan.PlansDir, tribArg, tribArg, query.TributariesFile))
				continue
			}
			relPath, err := tributaryplan.PlanRelPath(proj.Root, tribArg)
			if err != nil {
				problems = append(problems, err.Error())
				continue
			}
			problems = append(problems, checkOnePlanFile(e.RepoRoot, relPath, tribArg, list, trackerIDs, true)...)
			continue
		}
		plansDir := filepath.Join(e.RepoRoot, filepath.FromSlash(proj.Root), tributaryplan.PlansDir)
		entries, err := os.ReadDir(plansDir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s/%s: %v", proj.Root, tributaryplan.PlansDir, err))
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".toml") {
				continue
			}
			relPath := proj.Root + "/" + tributaryplan.PlansDir + "/" + ent.Name()
			_, trib, ok := tributaryplan.ParsePlanPath(relPath, roots)
			if !ok {
				problems = append(problems, fmt.Sprintf("%s: invalid plan filename (expected <tributary>.toml with lowercase hyphenated non-reserved name)", relPath))
				continue
			}
			problems = append(problems, checkOnePlanFile(e.RepoRoot, relPath, trib, list, trackerIDs, false)...)
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

func checkOnePlanFile(repoRoot, relPath, trib string, defined []query.Tributary, trackerIDs map[string]bool, missingOK bool) []string {
	var probs []string
	if !hasTributary(defined, trib) {
		probs = append(probs, fmt.Sprintf("%s: tributary %s is not defined in %s", relPath, trib, query.TributariesFile))
	}
	p, exists, err := readPlanFromDisk(repoRoot, relPath)
	if err != nil {
		probs = append(probs, err.Error())
		return probs
	}
	if !exists && missingOK {
		return probs
	}
	for _, id := range p.Order {
		if !trackerIDs[id] {
			probs = append(probs, fmt.Sprintf("%s: id %s does not exist in the tracker", relPath, id))
		}
	}
	return probs
}

func validateMutationArgs(verb string, f parsedFlags) (trib string, ids []string, err error) {
	if f.jsonOut {
		return "", nil, stateutil.CLIFail(usage)
	}
	if len(f.pos) < 2 {
		return "", nil, stateutil.CLIFail(usage)
	}
	trib = f.pos[1]
	rest := f.pos[2:]
	switch verb {
	case "set":
		if f.before != "" || f.after != "" || f.top || f.bottom {
			return "", nil, stateutil.CLIFail(usage)
		}
		return trib, rest, nil
	case "add":
		if len(rest) != 1 || f.top || f.bottom {
			return "", nil, stateutil.CLIFail(usage)
		}
		return trib, rest, nil
	case "remove":
		if len(rest) != 1 || f.before != "" || f.after != "" || f.top || f.bottom {
			return "", nil, stateutil.CLIFail(usage)
		}
		return trib, rest, nil
	case "move":
		if len(rest) != 1 {
			return "", nil, stateutil.CLIFail(usage)
		}
		return trib, rest, nil
	}
	return "", nil, stateutil.CLIFail(usage)
}

func applyMutation(verb string, current []string, args []string, f parsedFlags, trackerIDs map[string]bool, relPath string) ([]string, error) {
	var (
		next []string
		err  error
	)
	switch verb {
	case "set":
		next, err = tributaryplan.ApplySet(args)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", relPath, err)
		}
		for _, id := range next {
			if !trackerIDs[id] {
				return nil, fmt.Errorf("%s: id %s does not exist in the tracker", relPath, id)
			}
		}
	case "add":
		next, err = tributaryplan.ApplyAdd(current, args[0], f.before, f.after)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", relPath, err)
		}
		if !trackerIDs[args[0]] {
			return nil, fmt.Errorf("%s: id %s does not exist in the tracker", relPath, args[0])
		}
	case "remove":
		next, err = tributaryplan.ApplyRemove(current, args[0])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", relPath, err)
		}
	case "move":
		next, err = tributaryplan.ApplyMove(current, args[0], f.before, f.after, f.top, f.bottom)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", relPath, err)
		}
	}
	return next, nil
}

func runMutate(ctx context.Context, e guardutil.Env, verb string, f parsedFlags) error {
	trib, rest, err := validateMutationArgs(verb, f)
	if err != nil {
		return err
	}
	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		return err
	}
	proj, err := resolveProjectForTributary(e, reg, f.project, trib)
	if err != nil {
		return err
	}
	relPath, err := tributaryplan.PlanRelPath(proj.Root, trib)
	if err != nil {
		return err
	}

	canPublish := stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if f.local && canPublish {
		if inMain, merr := cli.InMainCheckout(ctx, e.RepoRoot, e.Environ); merr == nil && inMain {
			return fmt.Errorf("--local is refused in the main checkout of a repository with an origin; omit --local to publish to origin/main")
		}
	}

	if canPublish && !f.local {
		return mutatePublish(ctx, e, verb, proj.Root, trib, relPath, rest, f)
	}
	return mutateLocal(e, verb, proj.Root, trib, relPath, rest, f)
}

func mutateLocal(e guardutil.Env, verb, root, trib, relPath string, rest []string, f parsedFlags) error {
	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		return err
	}
	list, err := loadDefinedTributariesFromDisk(e.RepoRoot, root)
	if err != nil {
		return err
	}
	if !hasTributary(list, trib) {
		return fmt.Errorf("%s: tributary %s is not defined in %s", relPath, trib, query.TributariesFile)
	}
	cur, _, err := readPlanFromDisk(e.RepoRoot, relPath)
	if err != nil {
		return err
	}
	trackerIDs := collectDiskTrackerIDs(e.RepoRoot, reg)
	next, err := applyMutation(verb, cur.Order, rest, f, trackerIDs, relPath)
	if err != nil {
		return err
	}
	body := tributaryplan.Format(trib, next)
	abs := filepath.Join(e.RepoRoot, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	if err := fsx.ReplaceFile(abs, []byte(body), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(e.Stdout, "updated %s (%s): %d unit(s)\n", relPath, verb, len(next))
	return nil
}

func mutatePublish(ctx context.Context, e guardutil.Env, verb, root, trib, relPath string, rest []string, f parsedFlags) error {
	var finalCount int
	var snapIDs map[string]bool
	var snapTribs map[string][]query.Tributary

	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		snapIDs = collectSnapshotTrackerIDs(snap)
		snapTribs = make(map[string][]query.Tributary, len(snap.Roots))
		tFile := root + "/" + query.TributariesFile
		rawT, hasT, err := snap.Read(tFile)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", tFile, err)
		}
		if !hasT {
			return nil, fmt.Errorf("%s: tributary %s is not defined (missing %s on origin/main)", relPath, trib, tFile)
		}
		list, err := query.ParseTributaries(rawT)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", tFile, err)
		}
		snapTribs[root] = list
		if !hasTributary(list, trib) {
			return nil, fmt.Errorf("%s: tributary %s is not defined in %s on origin/main", relPath, trib, tFile)
		}
		var current []string
		existing, hasExisting, err := snap.Read(relPath)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", relPath, err)
		}
		if hasExisting {
			p, err := tributaryplan.Parse(existing)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", relPath, err)
			}
			current = p.Order
		}
		next, err := applyMutation(verb, current, rest, f, snapIDs, relPath)
		if err != nil {
			return nil, err
		}
		finalCount = len(next)
		return []publish.Change{{
			Path:    relPath,
			Content: tributaryplan.Format(trib, next),
			Mode:    "100644",
		}}, nil
	}

	gopts := stateutil.GuardOptions(nil)
	gopts.ValidatePlan = func(_, pRoot, pTrib, existing string, hasExisting bool, content string) error {
		return validatePlanContent(pRoot, pTrib, snapTribs[pRoot], snapIDs, existing, hasExisting, content)
	}

	res, err := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: plan %s (%s)", trib, verb)
	}, publish.Options{
		Guard: gopts,
		Env:   e.Environ,
	})
	if err != nil {
		return err
	}
	if inMain, merr := cli.InMainCheckout(ctx, e.RepoRoot, e.Environ); merr == nil && inMain {
		_, _ = stateutil.PullMain(ctx, e)
	}
	fmt.Fprintf(e.Stdout, "published %s (%s) to origin/main (%s): %d unit(s)\n", relPath, verb, res.SHA, finalCount)
	return nil
}

func validatePlanContent(pRoot, pTrib string, list []query.Tributary, ids map[string]bool, existing string, hasExisting bool, content string) error {
	tFile := pRoot + "/" + query.TributariesFile
	if !hasTributary(list, pTrib) {
		return fmt.Errorf("tributary %s is not defined in %s on origin/main", pTrib, tFile)
	}
	next, err := tributaryplan.Parse(content)
	if err != nil {
		return err
	}
	prevSet := make(map[string]bool)
	if hasExisting {
		if prev, perr := tributaryplan.Parse(existing); perr == nil {
			for _, id := range prev.Order {
				prevSet[id] = true
			}
		}
	}
	for _, id := range next.Order {
		if prevSet[id] {
			continue
		}
		if !ids[id] {
			return fmt.Errorf("id %s does not exist in the tracker on origin/main", id)
		}
	}
	return nil
}

// ValidatePlanWithSnapshot validates a plan write against a publish snapshot (exported for tests and reuse).
func ValidatePlanWithSnapshot(snap publish.Snapshot, pRoot, pTrib, existing string, hasExisting bool, content string) error {
	tFile := pRoot + "/" + query.TributariesFile
	rawT, hasT, err := snap.Read(tFile)
	if err != nil {
		return err
	}
	if !hasT {
		return fmt.Errorf("tributary %s is not defined in %s on origin/main", pTrib, tFile)
	}
	list, err := query.ParseTributaries(rawT)
	if err != nil {
		return err
	}
	return validatePlanContent(pRoot, pTrib, list, collectSnapshotTrackerIDs(snap), existing, hasExisting, content)
}
