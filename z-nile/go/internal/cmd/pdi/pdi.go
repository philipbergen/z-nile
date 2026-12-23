// Package pdi implements the `./zn pdi` CLI command for Pre-Design Investigations.
package pdi

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/newcmd"
	"znile/internal/cmd/stateutil"
	"znile/internal/pdi"
	"znile/internal/projects"
	"znile/internal/store"
)

const usageText = `usage: ./zn pdi <subcommand> ...
  new <slug> [--project <name>] [--title "<t>"] [--hunch "<text>"]
                                create a new PDI folder under <root>/pdis/PNNNN/
  list [--project <name>] [--status <open|reported|promoted|closed>]
                                list PDIs across project roots (read-only)
  show <P-id>                   print a PDI document and report status (read-only)
  report <P-id> [--template | --file <path>]
                                scaffold or validate report.md and mark reported
  check <P-id> [--base <ref>]   verify write isolation and document/report schema (read-only)
  promote <P-id> [--type <f|d|c>] [--slug <slug>] [--issue <id>]
                                create or link a z-idea issue from a reported PDI
  close <P-id> --reason "<why>" close a PDI outside the backlog`

var (
	issueIDRe     = regexp.MustCompile(`^[fdc][0-9]{4}$`)
	issueIDFindRe = regexp.MustCompile(`[fdc][0-9]{4}`)
)

// Deps holds injectable collaborators for testing cmd/pdi.
type Deps struct {
	NewIssue func(ctx context.Context, env guardutil.Env, args []string) (issueID string, err error)
}

// Run executes `./zn pdi ...` with default dependencies and returns the exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	return RunWithDeps(ctx, env, args, Deps{})
}

// RunWithDeps executes `./zn pdi ...` using deps and returns the exit code.
func RunWithDeps(ctx context.Context, env guardutil.Env, args []string, deps Deps) int {
	e := env.Normalized()
	if len(args) == 0 {
		fmt.Fprintln(e.Stderr, usageText)
		return 2
	}
	switch args[0] {
	case "--help", "-h", "help":
		fmt.Fprintln(e.Stdout, usageText)
		return 0
	}
	sub := args[0]
	pos, opts := cli.ParseFlags(args[1:], map[string]bool{"--template": true})
	if err := dispatch(ctx, e, sub, pos, opts, deps); err != nil {
		return stateutil.WriteErr(e.Stderr, "pdi", err)
	}
	return 0
}

func dispatch(ctx context.Context, e guardutil.Env, sub string, pos []string, opts map[string][]string, deps Deps) error {
	switch sub {
	case "new":
		return runNew(ctx, e, pos, opts)
	case "list":
		return runList(e, opts)
	case "show":
		return runShow(e, pos)
	case "report":
		return runReport(ctx, e, pos, opts)
	case "check":
		return runCheck(ctx, e, pos, opts)
	case "promote":
		return runPromote(ctx, e, pos, opts, deps)
	case "close":
		return runClose(ctx, e, pos, opts)
	default:
		return stateutil.CLIFailf("unknown subcommand %q\n%s", sub, usageText)
	}
}

func refuseMain(ctx context.Context, e guardutil.Env, sub, hint string) error {
	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "pdi "+sub, "", ""); err != nil {
		if hint != "" {
			return stateutil.CLIFailf("%s\nhint: cd \"$(./zn worktree %s)\"", err.Error(), hint)
		}
		return stateutil.CLIFail(err.Error())
	}
	return nil
}

func loadRegistry(repoRoot string) (projects.Registry, error) {
	reg, err := projects.Load(repoRoot)
	if err != nil {
		return projects.Registry{}, stateutil.EngineErr(err)
	}
	return reg, nil
}

func projectNameForRoot(reg projects.Registry, root string) string {
	if proj, ok := reg.ProjectOf(root); ok {
		return proj.Name
	}
	return filepath.Base(root)
}

func collectExistingIDs(ctx context.Context, e guardutil.Env, reg projects.Registry) []string {
	var ids []string
	for _, root := range reg.Roots() {
		dir := filepath.Join(e.RepoRoot, filepath.FromSlash(root), pdi.DirName)
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range ents {
			if ent.IsDir() && pdi.IsID(ent.Name()) {
				ids = append(ids, ent.Name())
			}
		}
	}
	// Also scan local origin/main refs (offline; never fetch).
	if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/remotes/origin/main"); ok {
		for _, root := range reg.Roots() {
			prefix := strings.TrimSuffix(root, "/") + "/" + pdi.DirName
			out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-tree", "-r", "--name-only", "origin/main", "--", prefix)
			if err != nil || code != 0 {
				continue
			}
			for _, line := range strings.Split(out, "\n") {
				line = strings.TrimSpace(line)
				if !strings.HasPrefix(line, prefix+"/") {
					continue
				}
				rest := strings.TrimPrefix(line, prefix+"/")
				id, _, _ := strings.Cut(rest, "/")
				if pdi.IsID(id) {
					ids = append(ids, id)
				}
			}
		}
	}
	return ids
}

func validateEntryIdentity(docRel, id, project string, parsed *pdi.PDI) error {
	if parsed.ID != id {
		return stateutil.CLIFailf("%s: frontmatter id %q does not match folder id %q", docRel, parsed.ID, id)
	}
	if parsed.Project != project {
		return stateutil.CLIFailf("%s: frontmatter project %q does not match root project %q", docRel, parsed.Project, project)
	}
	return nil
}

func locateEntry(e guardutil.Env, reg projects.Registry, id string) (*pdi.Entry, string, error) {
	if !pdi.IsID(id) {
		return nil, "", stateutil.CLIFailf("invalid PDI id %q (expected PNNNN)", id)
	}
	var matches []*pdi.Entry
	for _, root := range reg.Roots() {
		dir := pdi.DirFor(root, id)
		absDir := filepath.Join(e.RepoRoot, filepath.FromSlash(dir))
		info, err := os.Stat(absDir)
		if err != nil || !info.IsDir() {
			continue
		}
		docRel := pdi.DocPath(root, id)
		absDoc := filepath.Join(e.RepoRoot, filepath.FromSlash(docRel))
		raw, rerr := os.ReadFile(absDoc)
		if rerr != nil {
			return nil, "", stateutil.CLIFailf("%s: missing %s", id, docRel)
		}
		parsed, perr := pdi.ParseDoc(string(raw))
		if perr != nil {
			return nil, "", stateutil.CLIFailf("%s (%s): %v", id, docRel, perr)
		}
		project := projectNameForRoot(reg, root)
		if ierr := validateEntryIdentity(docRel, id, project, parsed); ierr != nil {
			return nil, "", ierr
		}
		reportRel := pdi.ReportPath(root, id)
		_, repErr := os.Stat(filepath.Join(e.RepoRoot, filepath.FromSlash(reportRel)))
		matches = append(matches, &pdi.Entry{
			ID:        id,
			Root:      root,
			Project:   project,
			Dir:       dir,
			Doc:       docRel,
			Report:    reportRel,
			HasReport: repErr == nil,
			DocData:   *parsed,
		})
	}
	if len(matches) == 0 {
		return nil, "", stateutil.CLIFailf("PDI %s not found under any project root", id)
	}
	if len(matches) > 1 {
		var paths []string
		for _, m := range matches {
			paths = append(paths, m.Doc)
		}
		return nil, "", stateutil.CLIFailf("duplicate PDI %s found at %s", id, strings.Join(paths, ", "))
	}
	raw, err := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(matches[0].Doc)))
	if err != nil {
		return nil, "", stateutil.CLIFailf("%s: read %s: %v", id, matches[0].Doc, err)
	}
	return matches[0], string(raw), nil
}

func firstOpt(opts map[string][]string, key string) string {
	if vals := opts[key]; len(vals) > 0 {
		return vals[0]
	}
	return ""
}

func runNew(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	slug := ""
	if len(pos) > 0 {
		slug = pos[0]
	}
	if slug == "" {
		return stateutil.CLIFail("usage: zn pdi new <slug> [--project <name>] [--title \"<t>\"] [--hunch \"<text>\"]")
	}
	hint := "pdi-" + slug
	if err := refuseMain(ctx, e, "new", hint); err != nil {
		return err
	}
	if !pdi.ValidSlug(slug) {
		return stateutil.CLIFailf("invalid slug %q (expected lowercase words joined by hyphens: ^[a-z][a-z0-9-]*$)", slug)
	}
	root, err := stateutil.ProjectRoot(e.RepoRoot, e.Environ, opts, "pdi new")
	if err != nil {
		return err
	}
	reg, err := loadRegistry(e.RepoRoot)
	if err != nil {
		return err
	}
	projName := projectNameForRoot(reg, root)
	ids := collectExistingIDs(ctx, e, reg)
	id := pdi.FormatID(pdi.NextNumber(ids))

	title := strings.TrimSpace(firstOpt(opts, "--title"))
	if title == "" {
		title = pdi.SlugToTitle(slug)
	}
	hunch := firstOpt(opts, "--hunch")
	doc, err := pdi.RenderDoc(pdi.PDI{
		ID:      id,
		Title:   title,
		Slug:    slug,
		Project: projName,
		Status:  pdi.StatusOpen,
		Created: time.Now().Format("2006-01-02"),
	}, hunch, nil)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}

	relDoc := pdi.DocPath(root, id)
	absDoc := filepath.Join(e.RepoRoot, filepath.FromSlash(relDoc))
	if err := os.MkdirAll(filepath.Dir(absDoc), 0o755); err != nil {
		return stateutil.EngineErr(err)
	}
	if err := os.WriteFile(absDoc, []byte(doc), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintln(e.Stdout, relDoc)
	return nil
}

func runList(e guardutil.Env, opts map[string][]string) error {
	reg, err := loadRegistry(e.RepoRoot)
	if err != nil {
		return err
	}
	statusFilter := firstOpt(opts, "--status")
	if statusFilter != "" && !pdi.ValidStatus(statusFilter) {
		return stateutil.CLIFailf("invalid status filter %q (expected open, reported, promoted, or closed)", statusFilter)
	}
	roots := reg.Roots()
	if projFilter := firstOpt(opts, "--project"); projFilter != "" {
		proj, ok := reg.Named(projFilter)
		if !ok {
			return stateutil.CLIFailf("unknown project %q", projFilter)
		}
		roots = []string{proj.Root}
	}
	var entries []pdi.Entry
	for _, root := range roots {
		base := filepath.Join(e.RepoRoot, filepath.FromSlash(root), pdi.DirName)
		ents, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, ent := range ents {
			if !ent.IsDir() || !pdi.IsID(ent.Name()) {
				continue
			}
			id := ent.Name()
			docRel := pdi.DocPath(root, id)
			raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(docRel)))
			if rerr != nil {
				continue
			}
			parsed, perr := pdi.ParseDoc(string(raw))
			if perr != nil {
				return stateutil.CLIFailf("%s (%s): %v", id, docRel, perr)
			}
			project := projectNameForRoot(reg, root)
			if ierr := validateEntryIdentity(docRel, id, project, parsed); ierr != nil {
				return ierr
			}
			if statusFilter != "" && parsed.Status != statusFilter {
				continue
			}
			reportRel := pdi.ReportPath(root, id)
			_, repErr := os.Stat(filepath.Join(e.RepoRoot, filepath.FromSlash(reportRel)))
			entries = append(entries, pdi.Entry{
				ID:        id,
				Root:      root,
				Project:   project,
				Dir:       pdi.DirFor(root, id),
				Doc:       docRel,
				Report:    reportRel,
				HasReport: repErr == nil,
				DocData:   *parsed,
			})
		}
	}
	fmt.Fprint(e.Stdout, pdi.FormatList(entries))
	return nil
}

func runShow(e guardutil.Env, pos []string) error {
	if len(pos) == 0 {
		return stateutil.CLIFail("usage: zn pdi show <P-id>")
	}
	reg, err := loadRegistry(e.RepoRoot)
	if err != nil {
		return err
	}
	entry, raw, err := locateEntry(e, reg, pos[0])
	if err != nil {
		return err
	}
	fmt.Fprint(e.Stdout, raw)
	if !strings.HasSuffix(raw, "\n") {
		fmt.Fprintln(e.Stdout)
	}
	if entry.HasReport {
		fmt.Fprintf(e.Stdout, "report: present (%s)\n", entry.Report)
	} else {
		fmt.Fprintf(e.Stdout, "report: missing (%s)\n", entry.Report)
	}
	return nil
}

func runReport(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) == 0 {
		return stateutil.CLIFail("usage: zn pdi report <P-id> [--template | --file <path>]")
	}
	id := pos[0]
	if err := refuseMain(ctx, e, "report", "pdi-"+strings.ToLower(id)); err != nil {
		return err
	}
	wantTemplate := len(opts["--template"]) > 0
	fromFile := firstOpt(opts, "--file")
	if wantTemplate && fromFile != "" {
		return stateutil.CLIFail("--template and --file are mutually exclusive")
	}
	reg, err := loadRegistry(e.RepoRoot)
	if err != nil {
		return err
	}
	entry, rawDoc, err := locateEntry(e, reg, id)
	if err != nil {
		return err
	}
	if entry.DocData.Status == pdi.StatusPromoted || entry.DocData.Status == pdi.StatusClosed {
		return stateutil.CLIFailf("PDI %s is in terminal status %q and cannot be reported", id, entry.DocData.Status)
	}
	absReport := filepath.Join(e.RepoRoot, filepath.FromSlash(entry.Report))
	if wantTemplate {
		if _, statErr := os.Stat(absReport); statErr == nil {
			return stateutil.CLIFailf("PDI %s: %s already exists (refusing to overwrite)", id, entry.Report)
		}
		tmpl := pdi.RenderReportTemplate(id, entry.DocData.Title)
		if err := os.WriteFile(absReport, []byte(tmpl), 0o644); err != nil {
			return stateutil.EngineErr(err)
		}
		fmt.Fprintln(e.Stdout, entry.Report)
		return nil
	}

	var reportBytes []byte
	if fromFile != "" {
		pathToRead := fromFile
		if !filepath.IsAbs(pathToRead) {
			pathToRead = filepath.Join(e.RepoRoot, filepath.FromSlash(e.RelCwd), pathToRead)
		}
		var rerr error
		reportBytes, rerr = os.ReadFile(pathToRead)
		if rerr != nil {
			return stateutil.CLIFailf("cannot read report file %s: %v", fromFile, rerr)
		}
	} else {
		var rerr error
		reportBytes, rerr = os.ReadFile(absReport)
		if rerr != nil {
			return stateutil.CLIFailf("PDI %s: missing %s (run zn pdi report %s --template first)", id, entry.Report, id)
		}
	}
	if probs := pdi.ValidateReport(string(reportBytes)); len(probs) > 0 {
		return stateutil.CLIFailf("PDI %s report invalid:\n- %s", id, strings.Join(probs, "\n- "))
	}
	if fromFile != "" {
		if err := os.WriteFile(absReport, reportBytes, 0o644); err != nil {
			return stateutil.EngineErr(err)
		}
	}
	updatedDoc, err := pdi.TransitionReported(rawDoc, "reported — see "+pdi.ReportFile)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	absDoc := filepath.Join(e.RepoRoot, filepath.FromSlash(entry.Doc))
	if err := os.WriteFile(absDoc, []byte(updatedDoc), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintln(e.Stdout, entry.Report)
	return nil
}

func runCheck(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) == 0 {
		return stateutil.CLIFail("usage: zn pdi check <P-id> [--base <ref>]")
	}
	reg, err := loadRegistry(e.RepoRoot)
	if err != nil {
		return err
	}
	entry, _, err := locateEntry(e, reg, pos[0])
	if err != nil {
		return err
	}
	var problems []string
	if entry.HasReport {
		repRaw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(entry.Report)))
		if rerr != nil {
			return stateutil.CLIFailf("%s: read %s: %v", entry.ID, entry.Report, rerr)
		}
		for _, prob := range pdi.ValidateReport(string(repRaw)) {
			problems = append(problems, fmt.Sprintf("%s: %s", entry.Report, prob))
		}
	}

	baseRef := firstOpt(opts, "--base")
	if baseRef == "" {
		if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/remotes/origin/main"); !ok {
			return stateutil.CLIFail("origin/main ref not found; pass --base <ref>")
		}
		baseRef = "origin/main"
	}
	var changed []string
	out, stderr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "diff", "--name-only", "--no-renames", baseRef+"...HEAD")
	if gerr != nil || code != 0 {
		return stateutil.CLIFailf("git diff %s...HEAD failed: %s", baseRef, strings.TrimSpace(stderr))
	}
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			changed = append(changed, line)
		}
	}
	statusOut, statusErr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "status", "--porcelain", "-z", "-uall")
	if gerr != nil || code != 0 {
		return stateutil.CLIFailf("git status --porcelain -z -uall failed: %s", strings.TrimSpace(statusErr))
	}
	changed = append(changed, parsePorcelainZPaths(statusOut)...)
	problems = append(problems, pdi.ValidateDiff(changed, entry.Dir)...)
	if len(problems) > 0 {
		return stateutil.CLIFailf("pdi check %s:\n- %s", entry.ID, strings.Join(problems, "\n- "))
	}
	fmt.Fprintf(e.Stdout, "pdi check %s: ok\n", entry.ID)
	return nil
}

func parsePorcelainZPaths(out string) []string {
	var paths []string
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts); i++ {
		rec := parts[i]
		if len(rec) < 4 {
			continue
		}
		xy := rec[:2]
		p := rec[3:]
		if p != "" {
			paths = append(paths, p)
		}
		if strings.ContainsAny(xy, "RC") && i+1 < len(parts) {
			i++
			if parts[i] != "" {
				paths = append(paths, parts[i])
			}
		}
	}
	return paths
}

func runPromote(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string, deps Deps) error {
	if len(pos) == 0 {
		return stateutil.CLIFail("usage: zn pdi promote <P-id> [--type <f|d|c>] [--slug <slug>] [--issue <id>]")
	}
	id := pos[0]
	if err := refuseMain(ctx, e, "promote", "pdi-"+strings.ToLower(id)); err != nil {
		return err
	}
	reg, err := loadRegistry(e.RepoRoot)
	if err != nil {
		return err
	}
	entry, rawDoc, err := locateEntry(e, reg, id)
	if err != nil {
		return err
	}
	if entry.DocData.Status != pdi.StatusReported {
		return stateutil.CLIFailf("PDI %s must be in status %q to promote (got %q)", id, pdi.StatusReported, entry.DocData.Status)
	}
	if !entry.HasReport {
		return stateutil.CLIFailf("PDI %s: missing %s", id, entry.Report)
	}
	repRaw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(entry.Report)))
	if rerr != nil {
		return stateutil.CLIFailf("%s: read %s: %v", id, entry.Report, rerr)
	}
	if probs := pdi.ValidateReport(string(repRaw)); len(probs) > 0 {
		return stateutil.CLIFailf("PDI %s report invalid:\n- %s", id, strings.Join(probs, "\n- "))
	}

	issueID := firstOpt(opts, "--issue")
	if issueID != "" {
		if !issueIDRe.MatchString(issueID) {
			return stateutil.CLIFailf("invalid issue id %q (expected [fdc]NNNN)", issueID)
		}
		tracker, terr := store.OpenTracker(e.RepoRoot)
		if terr != nil {
			return stateutil.EngineErr(terr)
		}
		if _, gerr := tracker.Get(issueID); gerr != nil {
			return stateutil.CLIFailf("issue %s not found: %v", issueID, gerr)
		}
	} else {
		typ := firstOpt(opts, "--type")
		if typ == "" {
			typ = "f"
		}
		if !slices.Contains([]string{"f", "d", "c"}, typ) {
			return stateutil.CLIFailf("invalid --type %q (expected f, d, or c)", typ)
		}
		slug := firstOpt(opts, "--slug")
		if slug == "" {
			slug = entry.DocData.Slug
		}
		if !pdi.ValidSlug(slug) {
			return stateutil.CLIFailf("invalid slug %q", slug)
		}
		if stateutil.Publishing(ctx, e.RepoRoot, e.Environ, io.Discard) {
			porcelain, _, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
			if gerr != nil || code != 0 {
				return stateutil.CLIFail("cannot check working tree cleanliness before promote")
			}
			if strings.TrimSpace(porcelain) != "" {
				return stateutil.CLIFail("working tree must be clean before promote when publishing is enabled (or pass --issue <id>)")
			}
		}
		desc := pdi.PromoteDesc(entry.DocData.Title, entry.ID, entry.Report)
		newArgs := []string{"issue", typ, slug, "--project", entry.Project, "--desc", desc}
		newFn := deps.NewIssue
		if newFn == nil {
			newFn = defaultNewIssue
		}
		var nerr error
		issueID, nerr = newFn(ctx, e, newArgs)
		if nerr != nil {
			return stateutil.CLIFailf("promote %s: %v", id, nerr)
		}
	}

	updatedDoc, err := pdi.TransitionPromoted(rawDoc, issueID, entry.Report)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	absDoc := filepath.Join(e.RepoRoot, filepath.FromSlash(entry.Doc))
	if err := os.WriteFile(absDoc, []byte(updatedDoc), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintf(e.Stdout, "%s promoted to %s\n", id, issueID)
	return nil
}

func defaultNewIssue(ctx context.Context, e guardutil.Env, args []string) (string, error) {
	var out, errBuf bytes.Buffer
	subEnv := e
	subEnv.Stdout = &out
	subEnv.Stderr = &errBuf
	code := newcmd.Run(ctx, subEnv, args)
	if code != 0 {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		return "", fmt.Errorf("zn new %s failed (exit %d): %s", strings.Join(args, " "), code, msg)
	}
	id := issueIDFindRe.FindString(out.String())
	if id == "" {
		return "", fmt.Errorf("zn new did not print an issue id: %q", out.String())
	}
	return id, nil
}

func runClose(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) == 0 {
		return stateutil.CLIFail("usage: zn pdi close <P-id> --reason \"<why>\"")
	}
	id := pos[0]
	if err := refuseMain(ctx, e, "close", "pdi-"+strings.ToLower(id)); err != nil {
		return err
	}
	reason := firstOpt(opts, "--reason")
	reg, err := loadRegistry(e.RepoRoot)
	if err != nil {
		return err
	}
	entry, rawDoc, err := locateEntry(e, reg, id)
	if err != nil {
		return err
	}
	updatedDoc, err := pdi.TransitionClosed(rawDoc, reason)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	absDoc := filepath.Join(e.RepoRoot, filepath.FromSlash(entry.Doc))
	if err := os.WriteFile(absDoc, []byte(updatedDoc), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintf(e.Stdout, "%s closed\n", id)
	return nil
}
