// Package stagegate judges a staged item's landing (f0618): a candidate commit made on origin's main from an item's
// stage, which `zn land --prep|--raft` pushes itself and the dispatcher's broker pushes for a step. Both ask the same
// judge, so a prep or a raft lands under one set of rules whoever pushes it. It reads only git objects: the main the
// candidate goes on and the candidate; the item's own files are put in a throwaway folder for the readers that read
// files.
package stagegate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"znile/internal/cmd/audit"
	"znile/internal/cmd/checkdesign"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/lessons"
	"znile/internal/cmd/stateutil"
	"znile/internal/dispatch"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/plumbing"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerstate"
)

// Gate is one candidate landing of a staged item.
type Gate struct {
	Ctx    context.Context
	Dir    string   // the repository the commits are in (the main checkout)
	Env    []string // the environment git runs in
	Home   string   // where throwaway folders go; "" for the system's
	Main   string   // the commit of origin's main the candidate goes on
	Merged string   // the candidate: one commit on Main
	ID     string   // the item that lands
}

func (g Gate) git(args ...string) (string, bool) {
	out, _, code, err := cli.GitRun(g.Ctx, g.Dir, g.Env, args...)
	return strings.TrimSpace(out), err == nil && code == 0
}

func (g Gate) gitRaw(args ...string) (string, bool) {
	out, _, code, err := cli.GitRun(g.Ctx, g.Dir, g.Env, args...)
	return out, err == nil && code == 0
}

func (g Gate) show(rev, path string) (string, bool) { return g.gitRaw("show", rev+":"+path) }

// locate is where item id lies on Main: its root and life folder ("" for the backlog, "active/", "done/", "retired/").
func (g Gate) locate(roots []string, kind, id string) (root, life string, found bool) {
	for _, r := range roots {
		for _, l := range []string{"", "active/", "done/", "retired/"} {
			if _, ok := g.git("cat-file", "-e", fmt.Sprintf("%s:%s/%s/%s%s/%s.md", g.Main, r, kind, l, id, id)); ok {
				return r, l, true
			}
		}
	}
	return "", "", false
}

func (g Gate) entries() ([]trackerstate.Entry, string) {
	raw, ok := g.gitRaw("diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", g.Main, g.Merged)
	if !ok {
		return nil, fmt.Sprintf("could not read the change %s..%s", g.Main, g.Merged)
	}
	entries, err := trackerstate.ParseRaw(raw)
	if err != nil {
		return nil, err.Error()
	}
	if len(entries) == 0 {
		return nil, fmt.Sprintf("nothing to land: %s's stage changes nothing on origin/main", g.ID)
	}
	return entries, ""
}

// folderFiles is every file under folder at rev, keyed by its path relative to folder.
func (g Gate) folderFiles(rev, folder string) (map[string]string, error) {
	listed, ok := g.gitRaw("ls-tree", "-r", "--name-only", "--full-tree", rev, "--", folder+"/")
	if !ok {
		return nil, fmt.Errorf("cannot list %s at %s", folder, rev)
	}
	var paths []string
	for _, p := range strings.Split(listed, "\n") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	blobs, err := gitx.BatchReadEnv(g.Ctx, g.Dir, g.Env, rev, paths)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(blobs))
	for p, b := range blobs {
		out[strings.TrimPrefix(p, folder+"/")] = string(b)
	}
	return out, nil
}

// view puts the folders given, as the candidate has them, in a throwaway folder.
func (g Gate) view(folders ...string) (string, func(), error) {
	dir, err := os.MkdirTemp(g.Home, "zn-stagegate-")
	if err != nil {
		return "", nil, err
	}
	done := func() { _ = os.RemoveAll(dir) }
	for _, folder := range folders {
		files, ferr := g.folderFiles(g.Merged, folder)
		if ferr != nil {
			done()
			return "", nil, ferr
		}
		for rel, text := range files {
			dst := filepath.Join(dir, filepath.FromSlash(folder+"/"+rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				done()
				return "", nil, err
			}
			if err := os.WriteFile(dst, []byte(text), 0o644); err != nil {
				done()
				return "", nil, err
			}
		}
	}
	return dir, done, nil
}

// harvestOn says whether the lessons harvest is on: ZN_LESSONS_HARVEST, else origin/main's settings.
func (g Gate) harvestOn() bool {
	if cli.EnvLookup(g.Env, "ZN_LESSONS_HARVEST") != "" {
		return true
	}
	s, _ := host.ReadOriginSettings(g.Ctx, g.Dir, g.Env)
	return s.LessonsHarvest != host.SwitchSuspended
}

// Prep is why the candidate may not land as id's prep, "" when it may: it moves one backlog issue's own folder (and
// skill lessons) from design: draft to a design: ready, prepared document, with plain files, nothing deleted that
// the issue needs, no open bullet, a clean check-design, every guess named and every review finding harvested, and a
// merge that adds no audit error.
func (g Gate) Prep() (string, error) {
	reg, err := projects.AtEnv(g.Ctx, g.Dir, g.Env, g.Main)
	if err != nil {
		return fmt.Sprintf("cannot read the project roots at %s: %s", g.Main, err), nil
	}
	roots := reg.Roots()
	root, life, found := g.locate(roots, "issues", g.ID)
	switch {
	case !found:
		return fmt.Sprintf("%s is not on origin/main", g.ID), nil
	case life != "":
		return fmt.Sprintf("%s is %s on origin/main, not in the backlog: a prep lands only a backlog issue", g.ID, strings.TrimSuffix(life, "/")), nil
	}
	folder := root + "/issues/" + g.ID
	docPath := folder + "/" + g.ID + ".md"
	if was, ok := g.show(g.Main, docPath); ok && cli.IsClosed(cli.LenientFront(was)) {
		return fmt.Sprintf("%s is closed (won't do) on origin/main: nothing lands for it", g.ID), nil
	}
	entries, why := g.entries()
	if why != "" {
		return why, nil
	}
	if err := plumbing.ValidatePrepEntries(entries, roots, g.ID, folder); err != nil {
		return err.Error(), nil
	}
	if why := trackerstate.Check(g.git, g.Main, g.Merged, roots, trackerstate.Options{
		Sequestered: true,
		Own:         map[string]bool{g.ID: true},
		Allow:       dispatch.IsLesson,
		Only: func(path string) string {
			if strings.HasPrefix(path, folder+"/") || dispatch.IsLesson(path) {
				return ""
			}
			return fmt.Sprintf("it carries %s, outside the issue's own folder and the skill lessons", path)
		},
	}); why != "" {
		return why, nil
	}
	text, ok := g.show(g.Merged, docPath)
	if !ok {
		return fmt.Sprintf("%s: the landing has no %s", g.ID, docPath), nil
	}
	fm := cli.LenientFront(text)
	if fm["design"] != "ready" {
		return fmt.Sprintf("%s is not design: ready in its stage: z-design sets it before ./zn land --prep %s", g.ID, g.ID), nil
	}
	if !strings.HasPrefix(fm["status"], "prepared-") {
		return fmt.Sprintf("%s is not prepared in its stage: run ./zn status %s prepared before ./zn land --prep %s", g.ID, g.ID, g.ID), nil
	}
	if waiting := stateutil.OpenWaiting(text); len(waiting) > 0 {
		return fmt.Sprintf("%s has %d unruled bullet(s) under ## Open to the human: the person rules on them before the prep lands (%s)", g.ID, len(waiting), strings.Join(waiting, "; ")), nil
	}
	view, done, err := g.view(folder)
	if err != nil {
		return "", err
	}
	defer done()
	tracker := store.NewTracker(view, reg)
	item, err := tracker.Get(g.ID)
	if err != nil {
		return err.Error(), nil
	}
	if gap, derr := stateutil.DesignOpen(view, *item); derr != nil {
		return "", derr
	} else if gap != "" {
		return fmt.Sprintf("%s: %s", g.ID, gap), nil
	}
	if bad, cerr := checkdesign.RefusalAt(g.Ctx, guardutil.Env{RepoRoot: g.Dir, Environ: g.Env}, view, item); cerr != nil {
		return "", cerr
	} else if bad != "" {
		return fmt.Sprintf("%s: %s", g.ID, bad), nil
	}
	if unnamed, gerr := stateutil.GuessedGap(view, tracker, *item); gerr != nil {
		return "", gerr
	} else if unnamed != "" {
		return unnamed, nil
	}
	if g.harvestOn() {
		if it, any := lessons.ItemAt(g.ID, filepath.Join(view, filepath.FromSlash(folder))); any {
			if gaps := lessons.Uncovered([]lessons.Item{it}); len(gaps) > 0 {
				return fmt.Sprintf("%s: a review finding is not harvested (./zn lessons --uncovered %s): %s", g.ID, g.ID, strings.Join(gaps, "; ")), nil
			}
		}
	}
	return Audit(g.Ctx, g.Dir, g.Env, g.Home, g.Main, g.Merged, roots, nil, docPath)
}

// Raft is why the candidate may not land as raft id's, "" when it may: it changes the raft's own folder, its members'
// raft: lines and rafted records, the retirement of a raft whose members it took, and skill lessons, nothing else; the
// raft is prepared with its Theme and Order written, its grouped: record fresh against main and, with several
// members, a coherence review covering it; and the merge adds no audit error.
func (g Gate) Raft() (string, error) {
	reg, err := projects.AtEnv(g.Ctx, g.Dir, g.Env, g.Main)
	if err != nil {
		return fmt.Sprintf("cannot read the project roots at %s: %s", g.Main, err), nil
	}
	roots := reg.Roots()
	root, life, found := g.locate(roots, "rafts", g.ID)
	switch {
	case !found:
		return fmt.Sprintf("%s is not on origin/main (./zn new raft publishes it first)", g.ID), nil
	case life != "":
		return fmt.Sprintf("%s is %s on origin/main, not in the backlog: a raft lands only from the backlog", g.ID, strings.TrimSuffix(life, "/")), nil
	}
	folder := root + "/rafts/" + g.ID
	docPath := folder + "/" + g.ID + ".md"
	text, ok := g.show(g.Merged, docPath)
	if !ok {
		return fmt.Sprintf("%s: the landing has no %s", g.ID, docPath), nil
	}
	before, _ := g.show(g.Main, docPath)
	fm := cli.LenientFront(text)
	members := frontmatter.IDList(fm["issues"])
	known := append(slices.Clone(members), frontmatter.IDList(cli.LenientFront(before)["issues"])...)
	entries, why := g.entries()
	if why != "" {
		return why, nil
	}
	retiring := map[string]bool{}
	for _, e := range entries {
		if item, ok := trackerstate.ItemOf(e.Path, roots); ok && store.IsRaftID(item.ID) && item.ID != g.ID &&
			strings.HasPrefix(e.Path, root+"/rafts/retired/"+item.ID+"/") && e.Status == "A" {
			retiring[item.ID] = true
		}
	}
	for _, e := range entries {
		if why := g.raftPath(root, folder, e, known, retiring); why != "" {
			return why, nil
		}
	}
	if !strings.HasPrefix(fm["status"], "prepared-") {
		return fmt.Sprintf("%s is not prepared in its stage: run ./zn status %s prepared before ./zn land --raft %s", g.ID, g.ID, g.ID), nil
	}
	if len(members) == 0 {
		return fmt.Sprintf("%s has no members", g.ID), nil
	}
	for _, heading := range []string{"Theme", "Order & dependencies"} {
		if !stateutil.SectionWritten(text, heading) {
			return fmt.Sprintf("%s has no %s: z-raft writes it before ./zn land --raft %s", g.ID, heading, g.ID), nil
		}
	}
	gmap, problem := stateutil.ParseGrouped(fm["grouped"])
	if problem != "" {
		return fmt.Sprintf("%s: %s", docPath, problem), nil
	}
	now := map[string]string{}
	for _, m := range members {
		mdoc, ok := g.show(g.Merged, root+"/issues/"+m+"/"+m+".md")
		if !ok {
			return fmt.Sprintf("%s's member %s is not a backlog issue", g.ID, m), nil
		}
		mf := cli.LenientFront(mdoc)
		if mf["design"] != "ready" || mf["raft"] != g.ID {
			return fmt.Sprintf("%s's member %s is not design: ready with raft: %s", g.ID, m, g.ID), nil
		}
		files, ferr := g.folderFiles(g.Main, root+"/issues/"+m)
		if ferr != nil {
			return "", ferr
		}
		now[m] = stateutil.RecordHash(m, files)
	}
	if redesigned := stateutil.Regrouped(gmap, now); len(redesigned) > 0 {
		return fmt.Sprintf("%s: changed on origin/main since %s grouped it: drop it (./zn unfold %s <id>), then fold it again and rerun the coherence review", strings.Join(redesigned, ", "), g.ID, g.ID), nil
	}
	if len(members) > 1 {
		files, ferr := g.folderFiles(g.Merged, folder)
		if ferr != nil {
			return "", ferr
		}
		if !stateutil.ReviewCovers(files, gmap) {
			return fmt.Sprintf("%s's coherence review predates its record: run a new raft-mode round (zz-review); never edit a review that is already written", g.ID), nil
		}
	}
	return Audit(g.Ctx, g.Dir, g.Env, g.Home, g.Main, g.Merged, roots, []string{g.ID}, "")
}

// raftPath is why a raft's landing may not carry e, "" when it may.
func (g Gate) raftPath(root, folder string, e trackerstate.Entry, members []string, retiring map[string]bool) string {
	p := e.Path
	if why := trackerstate.NotPlain(p); why != "" {
		return fmt.Sprintf("%s: not a plain path (%s)", p, why)
	}
	if plumbing.IsConfig(p) {
		return fmt.Sprintf("%s: git's configuration or a setting that grants authority is never a raft's to land", p)
	}
	if e.Status != "D" && e.NewMode != "100644" && !(e.NewMode == "100755" && strings.HasSuffix(p, ".sh")) {
		return fmt.Sprintf("%s: mode %s is not a plain file", p, e.NewMode)
	}
	if strings.HasPrefix(p, folder+"/") || dispatch.IsLesson(p) {
		return ""
	}
	item, ok := trackerstate.ItemOf(p, []string{root})
	if !ok {
		return fmt.Sprintf("it carries %s, which is not one of the raft's own items", p)
	}
	if store.IsRaftID(item.ID) {
		if retiring[item.ID] && (strings.HasPrefix(p, root+"/rafts/"+item.ID+"/") && e.Status == "D" ||
			strings.HasPrefix(p, root+"/rafts/retired/"+item.ID+"/") && e.Status == "A") {
			return ""
		}
		return fmt.Sprintf("it carries %s, another raft's file", p)
	}
	if !slices.Contains(members, item.ID) {
		return fmt.Sprintf("it carries %s, an issue that is not %s's member", p, g.ID)
	}
	ifolder := root + "/issues/" + item.ID
	doc := ifolder + "/" + item.ID + ".md"
	before, hadDoc := g.show(g.Main, doc)
	after, hasDoc := g.show(g.Merged, doc)
	was, became := cli.LenientFront(before)["raft"], cli.LenientFront(after)["raft"]
	if !hadDoc || !hasDoc {
		return fmt.Sprintf("it changes %s: no member document to judge", p)
	}
	switch p {
	case doc:
		if stripRaft(before) != stripRaft(after) {
			return fmt.Sprintf("it changes %s beyond its raft: line", p)
		}
		if (became != "" && became != g.ID) || (was != "" && was != g.ID && !retiring[was]) {
			return fmt.Sprintf("it moves %s's raft: line from %q to %q: only between empty and %s", item.ID, was, became, g.ID)
		}
		return ""
	case ifolder + "/provenance.md":
		old, had := g.show(g.Main, p)
		now, has := g.show(g.Merged, p)
		if !has {
			return fmt.Sprintf("it removes %s: a raft only appends to a record", p)
		}
		if became == g.ID && was != g.ID {
			if why := stateutil.RaftedProblem(old, had, now, item.ID, g.ID); why != "" {
				return fmt.Sprintf("it changes %s: %s", p, why)
			}
			return ""
		}
		if why := stateutil.ProvenanceAppendOnly(old, had, now, item.ID); why != "" {
			return fmt.Sprintf("it changes %s: %s", p, why)
		}
		return ""
	}
	return fmt.Sprintf("it changes %s: a raft changes only a member's raft: line and record", p)
}

// stripRaft is a document with its raft: line left out.
func stripRaft(text string) string {
	var keep []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "raft:") {
			continue
		}
		keep = append(keep, line)
	}
	return strings.Join(keep, "\n")
}

// Audit is the backstop of a landing: the tracker's own audit of main and of merged (a commit or a tree on it). A
// merged tree with an audit error main does not have, or a carried raft whose list and members disagree, is refused.
// issueDoc is a prep's document, whose raft is held to its list too.
func Audit(ctx context.Context, dir string, env []string, home, main, merged string, roots, rafts []string, issueDoc string) (string, error) {
	if home != "" {
		if err := os.MkdirAll(home, 0o755); err != nil {
			return "", err
		}
	}
	scratch, err := os.MkdirTemp(home, "zn-audit-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	paths := append([]string{projects.File, trackerstate.Counter}, trackerstate.LegacyCounters()...)
	paths = append(paths, roots...)
	before, why := audited(ctx, dir, env, filepath.Join(scratch, "main"), main, paths)
	if why != "" {
		return why, nil
	}
	mergedDir := filepath.Join(scratch, "merged")
	after, why := audited(ctx, dir, env, mergedDir, merged, paths)
	if why != "" {
		return why, nil
	}
	for _, problem := range after {
		if !slices.Contains(before, problem) {
			return "its merge would add an audit error: " + problem, nil
		}
	}
	if raw, err := os.ReadFile(filepath.Join(mergedDir, filepath.FromSlash(issueDoc))); issueDoc != "" && err == nil {
		if raft := audit.Front(string(raw))["raft"]; raft != "" {
			rafts = append(slices.Clone(rafts), raft)
		}
	}
	bad, err := audit.Membership(mergedDir, rafts)
	if err != nil {
		return fmt.Sprintf("the merged tree's raft membership could not be read: %v", err), nil
	}
	if len(bad) > 0 {
		return "its merge would leave a carried raft inconsistent: " + bad[0], nil
	}
	return "", nil
}

// audited puts the tracker's part of rev in out, as a repository of its own, and returns the errors its audit finds.
func audited(ctx context.Context, dir string, env []string, out, rev string, paths []string) (errs []string, why string) {
	label := filepath.Base(out)
	run := func(in string, args ...string) bool {
		_, _, code, err := cli.GitRun(ctx, in, env, args...)
		return err == nil && code == 0
	}
	var here []string
	for _, p := range paths {
		if run(dir, "cat-file", "-e", rev+":"+p) {
			here = append(here, p)
		}
	}
	tar := out + ".tar"
	if len(here) == 0 || os.MkdirAll(out, 0o755) != nil {
		return nil, fmt.Sprintf("the %s tree could not be exported for the audit", label)
	}
	if !run(dir, append([]string{"archive", "--format=tar", "-o", tar, rev, "--"}, here...)...) {
		return nil, fmt.Sprintf("the %s tree could not be exported for the audit", label)
	}
	cmd, err := stateutil.CommandInEnv(ctx, out, env, "tar", "-xf", tar, "-C", out)
	if err != nil || cmd.Run() != nil {
		return nil, fmt.Sprintf("the %s tree could not be exported for the audit", label)
	}
	made := run(out, "init", "-q")
	if made = made && guardutil.IsDir(filepath.Join(out, ".git")); made { // without its own .git the next command would stage in the repository around it
		made = run(out, "add", "-A")
	}
	if !made {
		return nil, fmt.Sprintf("the %s tree could not be prepared for the audit", label)
	}
	for _, p := range audit.RunAudit(ctx, out, env) {
		if p.Level == "error" {
			errs = append(errs, audit.Format(p))
		}
	}
	return errs, ""
}
