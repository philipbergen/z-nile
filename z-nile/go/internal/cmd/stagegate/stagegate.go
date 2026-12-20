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
	"sort"
	"strings"

	"znile/internal/cmd/audit"
	"znile/internal/cmd/checkdesign"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/lessons"
	"znile/internal/cmd/skills"
	"znile/internal/cmd/stateutil"
	"znile/internal/dispatch"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/plumbing"
	"znile/internal/projects"
	"znile/internal/raftcheck"
	"znile/internal/store"
	"znile/internal/trackerstate"
)

// raftTemplate is the raft check.sh template a raft's own check.sh is judged against, as the rafting gate does.
const raftTemplate = "z-nile/templates/raft/check.sh"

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
			if gaps := lessons.Unattributed([]lessons.Item{it}); len(gaps) > 0 {
				return fmt.Sprintf("%s: a harvest entry names no step (./zn lessons --unattributed %s): %s", g.ID, g.ID, strings.Join(gaps, "; ")), nil
			}
		}
	}
	// the checks a prep pull request's branch gate ran (R0340 final-review-001 F5): the check.sh lint, the lessons
	// check and the Luau static stages, on what lands
	if raw, err := os.ReadFile(filepath.Join(view, filepath.FromSlash(folder), "check.sh")); err == nil {
		if why := deliveryutil.OwnFolderRefusal(string(raw), folder); why != "" {
			return why, nil
		}
	}
	problems, err := deliveryutil.LintStagedCheck(g.Dir, view, deliveryutil.CheckLintTarget{Dir: item.Dir, ID: item.ID, Kind: item.Kind, State: item.State})
	if err != nil {
		return "", err
	}
	if len(problems) > 0 {
		return fmt.Sprintf("%s: its check.sh does not pass the lint: %s", g.ID, strings.Join(problems, "; ")), nil
	}
	if why, err := g.static(reg, roots, entries); why != "" || err != nil {
		return why, err
	}
	return Audit(g.Ctx, g.Dir, g.Env, g.Home, g.Main, g.Merged, roots, nil, docPath)
}

// static is why what the candidate changes fails a static stage the gate runs, "" when none does: every Luau file it
// adds or changes passes stylua --check and selene, read from the candidate under its own path in the repository
// (so each finds the configuration the gate's run finds), and the lessons check finds no problem on the candidate
// that main does not have. A prep or a raft lands with no pull request, so no branch gate ran these.
func (g Gate) static(reg projects.Registry, roots []string, entries []trackerstate.Entry) (string, error) {
	lessonTouched := false
	for _, e := range entries {
		if dispatch.IsLesson(e.Path) {
			lessonTouched = true
		}
		if e.Status == "D" || !strings.HasSuffix(e.Path, ".luau") {
			continue
		}
		text, ok := g.gitRaw("cat-file", "blob", e.NewBlob)
		if !ok {
			return fmt.Sprintf("%s could not be read for the static stages", e.Path), nil
		}
		for _, tool := range [][]string{
			{"stylua", "--check", "--stdin-filepath", e.Path, "-"},
			{"selene", "--quiet", "-"},
		} {
			if said, ok := g.tool(text, tool...); !ok {
				return fmt.Sprintf("%s does not pass %s: %s", e.Path, tool[0], said), nil
			}
		}
	}
	if !lessonTouched && !g.harvestOn() {
		return "", nil
	}
	return g.lessonsAdded(reg, roots)
}

// tool runs a static tool in the repository with text on its standard input; said is what it printed.
func (g Gate) tool(text string, args ...string) (said string, ok bool) {
	cmd, err := stateutil.CommandInEnv(g.Ctx, g.Dir, g.Env, args[0], args[1:]...)
	if err != nil {
		return err.Error(), false
	}
	cmd.Stdin = strings.NewReader(text)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err == nil
}

// lessonsAdded is the first problem ./zn lessons --check finds on the candidate and not on main, "" for none.
func (g Gate) lessonsAdded(reg projects.Registry, roots []string) (string, error) {
	paths := append([]string{projects.File}, roots...)
	for _, f := range skills.Folders(reg) {
		paths = append(paths, f.Path)
	}
	scratch, err := os.MkdirTemp(g.Home, "zn-lessons-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	var found [2][]string
	for i, rev := range []string{g.Main, g.Merged} {
		out := filepath.Join(scratch, fmt.Sprint(i))
		if why := export(g.Ctx, g.Dir, g.Env, out, rev, paths); why != "" {
			return why, nil
		}
		tree, err := lessons.Load(out)
		if err != nil {
			return fmt.Sprintf("the lessons could not be read for the check: %v", err), nil
		}
		found[i] = lessons.Check(tree)
	}
	for _, p := range found[1] {
		if !slices.Contains(found[0], p) {
			return "its merge would add a lessons --check problem: " + p, nil
		}
	}
	return "", nil
}

// Raft is why the candidate may not land as raft id's, "" when it may: it changes the raft's own folder (never its
// record; its check.sh kept and, while the raft is a draft, the template's), its members' raft: lines and rafted
// records, another backlog raft's list for the members it gives up (a partial recombine) or that raft's retirement
// whole when it gives up all of them, and skill lessons, nothing else; sequestered files stay as they are; the raft
// is prepared with its Theme and Order written, its grouped: record fresh against main and, with several members, a
// coherence review covering it, unless the landing only empties it (an unfold of its last members); the static stages
// pass; and the merge adds no audit error (R0340 final-review-001 F1, F2, F5).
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
	had := frontmatter.IDList(cli.LenientFront(before)["issues"])
	known := append(slices.Clone(members), had...)
	entries, why := g.entries()
	if why != "" {
		return why, nil
	}
	retiring, carried := map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		item, ok := trackerstate.ItemOf(e.Path, roots)
		if !ok || !store.IsRaftID(item.ID) || item.ID == g.ID {
			continue
		}
		if strings.HasPrefix(e.Path, root+"/rafts/retired/"+item.ID+"/") && e.Status == "A" {
			retiring[item.ID] = true
		}
	}
	for _, e := range entries {
		item, ok := trackerstate.ItemOf(e.Path, roots)
		if ok && store.IsRaftID(item.ID) && item.ID != g.ID && !retiring[item.ID] &&
			e.Path == root+"/rafts/"+item.ID+"/"+item.ID+".md" && e.Status == "M" {
			carried[item.ID] = true
		}
	}
	for _, e := range entries {
		if why := g.raftPath(root, folder, e, known, retiring, carried); why != "" {
			return why, nil
		}
	}
	for _, other := range guardutil.SortedKeys(retiring) {
		if why, err := g.retired(roots, root, other); why != "" || err != nil {
			return why, err
		}
	}
	for _, other := range guardutil.SortedKeys(carried) {
		if why := g.gaveUp(roots, root, other); why != "" {
			return why, nil
		}
	}
	// sequestered files stay as they are: a draft raft's own check.sh is the raft's to write (judged below), a
	// prepared raft's and every issue's are not
	own := map[string]bool{}
	if cli.LenientFront(before)["design"] != "ready" {
		own[g.ID] = true
	}
	if why := trackerstate.Check(g.git, g.Main, g.Merged, roots, trackerstate.Options{Sequestered: true, Own: own, Allow: dispatch.IsLesson}); why != "" {
		return why, nil
	}
	if why := g.raftCheck(reg, root, folder); why != "" {
		return why, nil
	}
	if why, err := g.static(reg, roots, entries); why != "" || err != nil {
		return why, err
	}
	rafts := append([]string{g.ID}, guardutil.SortedKeys(carried)...)
	if len(members) == 0 && len(had) > 0 {
		// it only empties the raft (zn unfold of its last members): nothing is left to prepare or review
		return Audit(g.Ctx, g.Dir, g.Env, g.Home, g.Main, g.Merged, roots, rafts, "")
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
	return Audit(g.Ctx, g.Dir, g.Env, g.Home, g.Main, g.Merged, roots, rafts, "")
}

// raftCheck is why the raft's check.sh may not land, "" when it may: it is there, and one that the landing changes is
// the raft template's for this raft, as raftcheck judges a new raft's in a rafting pull request.
func (g Gate) raftCheck(reg projects.Registry, root, folder string) string {
	path := folder + "/check.sh"
	text, ok := g.show(g.Merged, path)
	if !ok {
		return fmt.Sprintf("%s: the landing has no %s: a raft keeps its check.sh", g.ID, path)
	}
	if was, _ := g.show(g.Main, path); was == text {
		return ""
	}
	template, ok := g.show(g.Main, raftTemplate)
	if !ok {
		return fmt.Sprintf("it carries %s, which could not be judged against the raft template", path)
	}
	project := root
	if p, ok := reg.ProjectOf(root); ok {
		project = p.Name
	}
	if why := raftcheck.Judge(text, raftcheck.Render(template, map[string]string{"ID": g.ID, "PROJECT": project})); why != "" {
		return fmt.Sprintf("it carries %s: %s", path, why)
	}
	return ""
}

// retired is why the retirement of raft other may not land with this one, "" when it may: other was a backlog raft on
// main, and its whole folder moves to rafts/retired/<other>/ unchanged but for retired: <id> in its document.
func (g Gate) retired(roots []string, root, other string) (string, error) {
	if r, life, found := g.locate(roots, "rafts", other); !found || life != "" || r != root {
		return fmt.Sprintf("it retires %s, which is not a backlog raft of %s on origin/main", other, root), nil
	}
	from, err := g.folderFiles(g.Main, root+"/rafts/"+other)
	if err != nil {
		return "", err
	}
	to, err := g.folderFiles(g.Merged, root+"/rafts/retired/"+other)
	if err != nil {
		return "", err
	}
	left, err := g.folderFiles(g.Merged, root+"/rafts/"+other)
	if err != nil {
		return "", err
	}
	if len(left) > 0 {
		return fmt.Sprintf("it retires %s but leaves files in its backlog folder", other), nil
	}
	doc := other + ".md"
	for rel, was := range from {
		now, moved := to[rel]
		switch {
		case !moved:
			return fmt.Sprintf("it retires %s without moving its %s", other, rel), nil
		case rel == doc:
			if cli.LenientFront(now)["retired"] != g.ID || stripLines(was, "retired:") != stripLines(now, "retired:") {
				return fmt.Sprintf("it retires %s with a document changed beyond retired: %s", other, g.ID), nil
			}
		case now != was:
			return fmt.Sprintf("it retires %s with %s changed: a retirement moves a raft's files as they are", other, rel), nil
		}
	}
	for rel := range to {
		if _, ok := from[rel]; !ok {
			return fmt.Sprintf("it retires %s with %s added", other, rel), nil
		}
	}
	return "", nil
}

// gaveUp is why the change to raft other's document may not land with this one, "" when it may: other is a backlog
// raft on main, and its document changes only its issues: list, by dropping members, and its grouped: record (a
// partial zn recombine moves those members here).
func (g Gate) gaveUp(roots []string, root, other string) string {
	if r, life, found := g.locate(roots, "rafts", other); !found || life != "" || r != root {
		return fmt.Sprintf("it changes %s, which is not a backlog raft of %s on origin/main", other, root)
	}
	doc := root + "/rafts/" + other + "/" + other + ".md"
	was, _ := g.show(g.Main, doc)
	now, _ := g.show(g.Merged, doc)
	if stripLines(was, "issues:", "grouped:") != stripLines(now, "issues:", "grouped:") {
		return fmt.Sprintf("it changes %s beyond its issues: and grouped: lines", doc)
	}
	before := frontmatter.IDList(cli.LenientFront(was)["issues"])
	for _, id := range frontmatter.IDList(cli.LenientFront(now)["issues"]) {
		if !slices.Contains(before, id) {
			return fmt.Sprintf("it adds %s to %s: a raft only gives members up to %s", id, other, g.ID)
		}
	}
	return ""
}

// raftPath is why a raft's landing may not carry e, "" when it may.
func (g Gate) raftPath(root, folder string, e trackerstate.Entry, members []string, retiring, carried map[string]bool) string {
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
	if dispatch.IsLesson(p) {
		return ""
	}
	if strings.HasPrefix(p, folder+"/") {
		switch {
		case p == folder+"/provenance.md":
			return fmt.Sprintf("it changes %s: a raft's landing does not write a raft's record", p)
		case p == folder+"/check.sh" && e.Status == "D":
			return fmt.Sprintf("it removes %s: a raft keeps its check.sh", p)
		}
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
		if carried[item.ID] && p == root+"/rafts/"+item.ID+"/"+item.ID+".md" && e.Status == "M" {
			return "" // gaveUp judges the whole document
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
		if (became != "" && became != g.ID) || (was != "" && was != g.ID && !retiring[was] && !carried[was]) {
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

// stripLines is a document with every line that starts with one of the prefixes left out.
func stripLines(text string, prefixes ...string) string {
	var keep []string
	for _, line := range strings.Split(text, "\n") {
		if !slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(line, p) }) {
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "\n")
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

type gitFile struct {
	mode string
	oid  string
}

type diffEntry struct {
	path    string
	status  string
	newMode string
	newOID  string
}

func isRegularMode(mode string) bool { return mode == "100644" || mode == "100755" }

func isHexOID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func parseLSTreeZ(raw string) (map[string]gitFile, error) {
	out := make(map[string]gitFile)
	if raw == "" {
		return out, nil
	}
	if !strings.HasSuffix(raw, "\x00") {
		return nil, fmt.Errorf("ls-tree output is not NUL-terminated")
	}
	for _, rec := range strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00") {
		tab := strings.IndexByte(rec, '\t')
		if tab < 0 {
			return nil, fmt.Errorf("ls-tree record missing tab separator: %q", rec)
		}
		head, path := rec[:tab], rec[tab+1:]
		if path == "" {
			return nil, fmt.Errorf("ls-tree record has empty path: %q", rec)
		}
		fields := strings.Split(head, " ")
		if len(fields) != 3 || fields[0] == "" || fields[1] == "" || !isHexOID(fields[2]) {
			return nil, fmt.Errorf("ls-tree record has malformed header: %q", head)
		}
		out[path] = gitFile{mode: fields[0], oid: strings.ToLower(fields[2])}
	}
	return out, nil
}

func parseRawZ(raw string) ([]diffEntry, error) {
	if raw == "" {
		return nil, nil
	}
	if !strings.HasSuffix(raw, "\x00") {
		return nil, fmt.Errorf("diff-tree output is not NUL-terminated")
	}
	parts := strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00")
	if len(parts)%2 != 0 {
		return nil, fmt.Errorf("diff-tree output has truncated record")
	}
	out := make([]diffEntry, 0, len(parts)/2)
	for i := 0; i < len(parts); i += 2 {
		meta, path := parts[i], parts[i+1]
		if !strings.HasPrefix(meta, ":") {
			return nil, fmt.Errorf("diff-tree record missing leading colon: %q", meta)
		}
		if path == "" {
			return nil, fmt.Errorf("diff-tree record has empty path: %q", meta)
		}
		fields := strings.Split(meta[1:], " ")
		if len(fields) != 5 {
			return nil, fmt.Errorf("diff-tree record has malformed header: %q", meta)
		}
		newMode, newOID, status := fields[1], fields[3], fields[4]
		switch status {
		case "D":
		case "A", "M", "T":
			if !isHexOID(newOID) {
				return nil, fmt.Errorf("diff-tree record has invalid new oid %q for %s", newOID, path)
			}
		default:
			return nil, fmt.Errorf("diff-tree record has unknown status %q for %s", status, path)
		}
		out = append(out, diffEntry{path: path, status: status, newMode: newMode, newOID: strings.ToLower(newOID)})
	}
	return out, nil
}

func loadMainTree(ctx context.Context, dir string, env []string, main string, paths []string) (map[string]gitFile, bool) {
	args := append([]string{"ls-tree", "-r", "-z", "--full-tree", main, "--"}, paths...)
	out, _, code, err := cli.GitRun(ctx, dir, env, args...)
	if err != nil || code != 0 {
		return nil, false
	}
	files, perr := parseLSTreeZ(out)
	if perr != nil || len(files) == 0 {
		return nil, false
	}
	return files, true
}

func applyDiffTree(ctx context.Context, dir string, env []string, main, merged string, paths []string, mainFiles map[string]gitFile) (map[string]gitFile, bool) {
	args := append([]string{"diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", "-z", main, merged, "--"}, paths...)
	out, _, code, err := cli.GitRun(ctx, dir, env, args...)
	if err != nil || code != 0 {
		return nil, false
	}
	diffs, perr := parseRawZ(out)
	if perr != nil {
		return nil, false
	}
	mergedFiles := make(map[string]gitFile, len(mainFiles))
	for p, f := range mainFiles {
		mergedFiles[p] = f
	}
	for _, d := range diffs {
		switch d.status {
		case "D":
			delete(mergedFiles, d.path)
		case "A", "M", "T":
			mergedFiles[d.path] = gitFile{mode: d.newMode, oid: d.newOID}
		default:
			return nil, false
		}
	}
	return mergedFiles, true
}

func isAuditPath(p string, roots, legacyCounters []string) bool {
	if p == projects.File || p == trackerstate.Counter || slices.Contains(legacyCounters, p) {
		return true
	}
	for _, r := range roots {
		prefix := r + "/"
		if !strings.HasPrefix(p, prefix) {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(p, prefix), "/")
		var id, file string
		switch len(parts) {
		case 3:
			if parts[0] != "issues" && parts[0] != "rafts" {
				return false
			}
			id, file = parts[1], parts[2]
		case 4:
			if (parts[0] != "issues" && parts[0] != "rafts") ||
				(parts[1] != "active" && parts[1] != "done" && parts[1] != "retired") {
				return false
			}
			id, file = parts[2], parts[3]
		default:
			return false
		}
		if !store.IsIssueID(id) && !store.IsRaftID(id) {
			return false
		}
		return file == id+".md" || file == "provenance.md"
	}
	return false
}

func collectAuditOIDs(mainFiles, mergedFiles map[string]gitFile, roots, legacyCounters []string) []string {
	seen := make(map[string]bool)
	var oids []string
	add := func(files map[string]gitFile) {
		for p, f := range files {
			if !isRegularMode(f.mode) || !isAuditPath(p, roots, legacyCounters) {
				continue
			}
			if seen[f.oid] {
				continue
			}
			seen[f.oid] = true
			oids = append(oids, f.oid)
		}
	}
	add(mainFiles)
	add(mergedFiles)
	sort.Strings(oids)
	return oids
}

type gitTree struct {
	ctx   context.Context
	dir   string
	env   []string
	label string
	files map[string]gitFile
	dirs  map[string][]audit.DirEntry
	blobs map[string][]byte
	err   error
}

func newGitTree(ctx context.Context, dir string, env []string, label string, files map[string]gitFile, blobs map[string][]byte) *gitTree {
	if blobs == nil {
		blobs = make(map[string][]byte)
	}
	dirs := make(map[string][]audit.DirEntry)
	childSeen := make(map[string]map[string]bool)
	addChild := func(parent, child string, isDir bool) {
		seen := childSeen[parent]
		if seen == nil {
			seen = make(map[string]bool)
			childSeen[parent] = seen
		}
		if seen[child] {
			return
		}
		seen[child] = true
		dirs[parent] = append(dirs[parent], audit.DirEntry{Name: child, IsDir: isDir})
	}
	for p := range files {
		parts := strings.Split(p, "/")
		if len(parts) == 0 {
			continue
		}
		addChild("", parts[0], len(parts) > 1)
		for i := 0; i < len(parts)-1; i++ {
			parent := strings.Join(parts[:i+1], "/")
			addChild(parent, parts[i+1], i+1 < len(parts)-1)
		}
	}
	for parent := range dirs {
		entries := dirs[parent]
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
		dirs[parent] = entries
	}
	return &gitTree{
		ctx:   ctx,
		dir:   dir,
		env:   env,
		label: label,
		files: files,
		dirs:  dirs,
		blobs: blobs,
	}
}

func (t *gitTree) ReadFile(rel string) ([]byte, bool) {
	rel = strings.TrimSuffix(rel, "/")
	f, ok := t.files[rel]
	if !ok || !isRegularMode(f.mode) {
		return nil, false
	}
	if b, ok := t.blobs[f.oid]; ok {
		return b, true
	}
	fetched, err := gitx.BatchReadOIDsEnv(t.ctx, t.dir, t.env, []string{f.oid})
	if err != nil {
		if t.err == nil {
			t.err = err
		}
		return nil, false
	}
	b, ok := fetched[f.oid]
	if !ok {
		if t.err == nil {
			t.err = fmt.Errorf("missing blob %s for %s", f.oid, rel)
		}
		return nil, false
	}
	t.blobs[f.oid] = b
	return b, true
}

func (t *gitTree) ReadDir(rel string) ([]audit.DirEntry, bool) {
	rel = strings.TrimSuffix(rel, "/")
	entries, ok := t.dirs[rel]
	return entries, ok
}

func (t *gitTree) IsFile(rel string) bool {
	rel = strings.TrimSuffix(rel, "/")
	f, ok := t.files[rel]
	return ok && isRegularMode(f.mode)
}

func (t *gitTree) IsDir(rel string) bool {
	rel = strings.TrimSuffix(rel, "/")
	_, ok := t.dirs[rel]
	return ok
}

func (t *gitTree) FilesUnder(dir string) []string {
	dir = strings.TrimSuffix(dir, "/")
	prefix := dir + "/"
	out := make([]string, 0)
	for p := range t.files {
		if p == dir || strings.HasPrefix(p, prefix) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func (t *gitTree) tree() audit.Tree {
	return audit.Tree{
		Root:       t.label,
		ReadFile:   t.ReadFile,
		ReadDir:    t.ReadDir,
		IsFile:     t.IsFile,
		IsDir:      t.IsDir,
		FilesUnder: t.FilesUnder,
	}
}

// Audit is the backstop of a landing: the tracker's own audit of main and of merged (a commit or a tree on it). A
// merged tree with an audit error main does not have, or a carried raft whose list and members disagree, is refused.
// issueDoc is a prep's document, whose raft is held to its list too.
func Audit(ctx context.Context, dir string, env []string, _ string, main, merged string, roots, rafts []string, issueDoc string) (string, error) {
	legacyCounters := trackerstate.LegacyCounters()
	paths := append([]string{projects.File, trackerstate.Counter}, legacyCounters...)
	paths = append(paths, roots...)
	mainFiles, ok := loadMainTree(ctx, dir, env, main, paths)
	if !ok {
		return "the main tree could not be prepared for the audit", nil
	}
	mergedFiles, ok := applyDiffTree(ctx, dir, env, main, merged, paths, mainFiles)
	if !ok {
		return "the merged tree could not be prepared for the audit", nil
	}
	blobs, err := gitx.BatchReadOIDsEnv(ctx, dir, env, collectAuditOIDs(mainFiles, mergedFiles, roots, legacyCounters))
	if err != nil {
		return "the audit blobs could not be read: " + err.Error(), nil
	}
	mainTree := newGitTree(ctx, dir, env, "main", mainFiles, blobs)
	mergedTree := newGitTree(ctx, dir, env, "merged", mergedFiles, blobs)

	var before []string
	for _, p := range audit.RunAuditTree(mainTree.tree()) {
		if p.Level == "error" {
			before = append(before, audit.Format(p))
		}
	}
	if mainTree.err != nil {
		return "the audit blobs could not be read: " + mainTree.err.Error(), nil
	}
	var after []string
	for _, p := range audit.RunAuditTree(mergedTree.tree()) {
		if p.Level == "error" {
			after = append(after, audit.Format(p))
		}
	}
	if mergedTree.err != nil {
		return "the audit blobs could not be read: " + mergedTree.err.Error(), nil
	}
	for _, problem := range after {
		if !slices.Contains(before, problem) {
			return "its merge would add an audit error: " + problem, nil
		}
	}
	if issueDoc != "" {
		if raw, ok := mergedTree.ReadFile(issueDoc); ok {
			if raft := audit.Front(string(raw))["raft"]; raft != "" {
				rafts = append(slices.Clone(rafts), raft)
			}
		}
		if mergedTree.err != nil {
			return "the audit blobs could not be read: " + mergedTree.err.Error(), nil
		}
	}
	bad, err := audit.MembershipTree(mergedTree.tree(), rafts)
	if mergedTree.err != nil {
		return "the audit blobs could not be read: " + mergedTree.err.Error(), nil
	}
	if err != nil {
		return fmt.Sprintf("the merged tree's raft membership could not be read: %v", err), nil
	}
	if len(bad) > 0 {
		return "its merge would leave a carried raft inconsistent: " + bad[0], nil
	}
	return "", nil
}

// export puts paths of rev (those rev has) in out, as plain files; why says what failed.
func export(ctx context.Context, dir string, env []string, out, rev string, paths []string) (why string) {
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
		return fmt.Sprintf("the %s tree could not be exported", label)
	}
	if !run(dir, append([]string{"archive", "--format=tar", "-o", tar, rev, "--"}, here...)...) {
		return fmt.Sprintf("the %s tree could not be exported", label)
	}
	cmd, err := stateutil.CommandInEnv(ctx, out, env, "tar", "-xf", tar, "-C", out)
	if err != nil || cmd.Run() != nil {
		return fmt.Sprintf("the %s tree could not be exported", label)
	}
	return ""
}
