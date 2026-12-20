// Package dream is the f0533 prep prototype of the adapter `zn dream` (Design, internal/cmd/dream): it reads the revision,
// the done items, harvests, rework files, Claude sessions and docs, and writes the report. It is throwaway: run.sh's
// acceptance mode copies it into a scratch copy of z-nile/go, hooks it in front of cmd/zn's main, and runs the sequestered
// acceptance against the built zn (finding F1 of design-review-001). The model step, eval cases and schedule are prototyped
// only as far as Unknowns E12 says.
package dream

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/doctor"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/lessons"
	rules "znile/internal/dream"
	"znile/internal/fsx"
	"znile/internal/projects"
)

// known stands in for the names cmd/zn dispatches (the real adapter gets them from cmd/zn, G15).
var known = strings.Fields(`add affected app approve audit board busy capture check check-design close commit compact
deliverytest dispatch doctor done dream eval finish focus fold go-status guess guesses help idea init install land lessons
list live metrics migrate model new next promote-check provenance queue ready reap recombine record release remap renumber
restack rework rounds run salvage skills specs spend stack start status stop sync taste trace unfold upgrade version
watch who work worktree`)

type run struct {
	ctx            context.Context
	root, env0     string
	environ        []string
	rev, revName   string
	tree, dirs     map[string]bool
	homes          []string
	now            time.Time
	win            rules.Window
	days           int
	notRead        []string
	nDone, nOneOff int
	nSessions      int
	nRework, nDocs int
	renames        []rename // the compaction commits on R's first-parent line and the ids each renamed
	roundAdds      map[string][]roundAdd
	treeAt         map[string]map[string]bool
}

type rename struct {
	sha  string
	pos  int // R's first-parent order, 0 is R
	at   time.Time
	ids  map[string]bool
	read bool
}

type roundAdd struct {
	sha string
	at  time.Time
}

func (r *run) git(args ...string) (string, int) {
	out, _, code, _ := cli.GitRun(r.ctx, r.root, r.environ, args...)
	return out, code
}

// Main runs `zn dream args`, in dir, with environ.
func Main(args []string, dir string, environ []string, stdout, stderr io.Writer) int {
	ctx := context.Background()
	since, cliName := rules.DefaultSince, ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--since" && i+1 < len(args):
			since = args[i+1]
			i++
		case args[i] == "--cli" && i+1 < len(args):
			cliName = args[i+1]
			i++
		case args[i] == "schedule":
			return ScheduleMain(ctx, args[i+1:], dir, environ, stdout, stderr)
		default:
			fmt.Fprintln(stderr, "usage: zn dream [--since 1d|7d] [--cli <name>] | zn dream schedule on [--cli <name>]|off|status")
			return 2
		}
	}
	days, err := rules.ParseSince(since)
	if err != nil {
		fmt.Fprintln(stderr, "dream: "+err.Error())
		return 2
	}
	r := &run{ctx: ctx, environ: environ, days: days}
	top, _, code, _ := cli.GitRun(ctx, dir, environ, "rev-parse", "--show-toplevel")
	if code != 0 {
		fmt.Fprintln(stderr, "dream: not in a git checkout")
		return 1
	}
	r.root = strings.TrimSpace(top)
	r.now = time.Now()
	if v := envGet(environ, "ZN_DREAM_NOW"); v != "" && doctor.Checking(ctx, r.root, environ) {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			r.now = t
		}
	}
	r.win = rules.NewWindow(r.now, days)
	if _, c := r.git("rev-parse", "--verify", "--quiet", "origin/main^{commit}"); c == 0 {
		r.revName = "origin/main"
	} else {
		r.revName = "HEAD"
	}
	sha, c := r.git("rev-parse", "--verify", r.revName+"^{commit}")
	if c != 0 {
		fmt.Fprintln(stderr, "dream: cannot read "+r.revName)
		return 1
	}
	r.rev = strings.TrimSpace(sha)
	report := r.report(cliName)
	date := r.now.Format("2006-01-02")
	p := filepath.Join(r.root, ".cache", "dream", date+".md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		fmt.Fprintln(stderr, "dream: "+err.Error())
		return 1
	}
	if err := fsx.ReplaceFile(p, []byte(report), 0o644); err != nil {
		fmt.Fprintln(stderr, "dream: "+err.Error())
		return 1
	}
	for _, l := range r.notRead {
		fmt.Fprintln(stderr, "dream: "+l)
	}
	fmt.Fprintf(stdout, "dream: wrote .cache/dream/%s.md\n", date)
	return 0
}

func envGet(env []string, k string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], k+"="); ok {
			return v
		}
	}
	return ""
}

func (r *run) loadTree() {
	out, _ := r.git("ls-tree", "-r", "--name-only", r.rev)
	r.tree, r.dirs = map[string]bool{}, map[string]bool{}
	for _, p := range strings.Split(strings.TrimSpace(out), "\n") {
		if p == "" {
			continue
		}
		r.tree[p] = true
		for d := filepath.Dir(p); d != "." && !r.dirs[d]; d = filepath.Dir(d) {
			r.dirs[d] = true
		}
	}
}

func (r *run) has(p string) bool { return r.tree[p] || r.dirs[p] }

var doneDocRe = regexp.MustCompile(`(?:^|/)done/([^/]+)/([^/]+)\.md$`)

type landing struct {
	sha string
	at  time.Time
	cut bool
}

// landings (G20): one first-parent log over R's whole history of every done/<id>/<id>.md added; the compaction commits
// (guardutil.CutFiles) and the ids each one's maps rename (guardutil.Renamed, fail closed by guardutil.Resets). An id that
// compaction C renamed while its done document existed at C has a cut history; one renamed while not done lands at its oldest
// add after C; an id no compaction renamed lands at its oldest add.
func (r *run) landings() map[string]landing {
	order := map[string]int{}
	for i, h := range strings.Fields(mustOut(r.git("rev-list", "--first-parent", r.rev))) {
		order[h] = i // 0 is R
	}
	out, _ := r.git("log", r.rev, "--first-parent", "--no-renames", "--diff-filter=A", "--format=@%H %ct",
		"--name-only", "--", ":(glob)**/done/*/*.md")
	type add struct {
		sha string
		at  time.Time
	}
	adds := map[string][]add{} // newest first
	var cur add
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "@") {
			f := strings.Fields(l[1:])
			var s int64
			fmt.Sscan(f[1], &s)
			cur = add{f[0], time.Unix(s, 0)}
			continue
		}
		if m := doneDocRe.FindStringSubmatch(l); m != nil && m[1] == m[2] {
			adds[m[1]] = append(adds[m[1]], cur)
		}
	}
	type cut struct {
		sha  string
		pos  int
		ids  map[string]bool
		read bool
		done map[string]bool // the ids whose done document exists at the commit
	}
	var cuts []cut
	cutAt, _ := guardutil.CutFiles(r.ctx, r.root, r.environ, r.rev)
	for sha := range cutAt {
		pos, ok := order[sha]
		if !ok {
			continue // not on R's first-parent line: a compaction lands on main
		}
		listed := mustOut(r.git(append([]string{"diff-tree", "--root", "-r", "--no-renames", "--diff-filter=AM", "--name-only", "--no-commit-id", sha, "--"}, guardutil.MapFiles...)...))
		var maps []string
		for _, f := range strings.Fields(listed) {
			maps = append(maps, mustOut(r.git("show", sha+":"+f)))
		}
		ids, read := guardutil.Renamed(maps)
		done := map[string]bool{}
		for _, p := range strings.Split(mustOut(r.git("ls-tree", "-r", "--name-only", sha)), "\n") {
			if m := doneDocRe.FindStringSubmatch(p); m != nil && m[1] == m[2] {
				done[m[1]] = true
			}
		}
		cuts = append(cuts, cut{sha, pos, ids, read && len(maps) > 0, done})
		ct, _ := r.git("log", "-1", "--format=%ct", sha)
		var sec int64
		fmt.Sscan(strings.TrimSpace(ct), &sec)
		r.renames = append(r.renames, rename{sha, pos, time.Unix(sec, 0), ids, read && len(maps) > 0})
	}
	res := map[string]landing{}
	for id, as := range adds {
		newest := -1
		var by cut
		for _, c := range cuts {
			if guardutil.Resets(c.ids, c.read, id) && (newest < 0 || c.pos < newest) {
				newest, by = c.pos, c
			}
		}
		if newest >= 0 && by.done[id] {
			res[id] = landing{sha: by.sha, cut: true}
			continue
		}
		found := false
		for _, a := range as { // newest first: the last one newer than the cut is the oldest
			if newest < 0 || order[a.sha] < newest {
				res[id] = landing{sha: a.sha, at: a.at}
				found = true
			}
		}
		if !found {
			res[id] = landing{sha: by.sha, cut: true}
		}
	}
	return res
}

type item struct{ id, dir string }

func (r *run) report(cliName string) string {
	r.loadTree()
	reg, err := projects.AtEnv(r.ctx, r.root, r.environ, r.rev)
	if err != nil {
		r.notRead = append(r.notRead, "projects not read: "+err.Error())
	}
	r.homes = []string{"z-nile"}
	for _, p := range reg.Projects {
		if p.Home != "." && p.Home != "z-nile" {
			r.homes = append(r.homes, p.Home)
		}
	}
	// done items
	var done []item
	for p := range r.tree {
		for _, root := range reg.AllRoots() {
			rest, ok := strings.CutPrefix(p, root+"/")
			if !ok {
				continue
			}
			f := strings.Split(rest, "/")
			if len(f) == 4 && (f[0] == "issues" || f[0] == "rafts") && f[1] == "done" && f[3] == f[2]+".md" {
				done = append(done, item{f[2], root + "/" + f[0] + "/done/" + f[2]})
			}
		}
	}
	sort.Slice(done, func(i, j int) bool { return done[i].id < done[j].id })
	r.nDone = len(done)
	lands := r.landings()
	specs := []string{}
	for _, it := range done {
		specs = append(specs, r.rev+":"+it.dir+"/harvest.md", r.rev+":"+it.dir+"/"+it.id+".md")
	}
	blobs, _ := guardutil.BatchBlobs(r.ctx, r.root, r.environ, specs)
	newItems, delivery := map[string]bool{}, map[string]string{}
	var oneoffs []rules.OneOff
	for _, it := range done {
		if l, ok := lands[it.id]; ok && !l.cut && r.win.Has(l.at) {
			newItems[it.id] = true
		}
		if it.id[0] == 'R' {
			for _, m := range issuesOf(blobs[r.rev+":"+it.dir+"/"+it.id+".md"]) {
				delivery[m] = it.id
			}
		}
		text, ok := blobs[r.rev+":"+it.dir+"/harvest.md"]
		if !ok {
			continue
		}
		es, probs := lessons.ParseHarvest(it.id, text)
		if len(probs) > 0 {
			r.notRead = append(r.notRead, fmt.Sprintf("%s/harvest.md: %d problems", it.dir, len(probs)))
		}
		for _, e := range es {
			if e.OneOff == "" {
				continue
			}
			ref := strings.TrimSpace(e.Review + " " + e.Finding)
			if e.Review == "note" || e.HasNote {
				ref = "note"
			}
			oneoffs = append(oneoffs, rules.OneOff{Item: it.id, Ref: ref, Cause: e.OneOff, Erred: e.Erred})
		}
	}
	r.nOneOff = len(oneoffs)
	lessonIDs, skillDir := map[string]bool{}, map[string]string{}
	for p := range r.tree {
		for _, h := range r.homes {
			rest, ok := strings.CutPrefix(p, h+"/skills/")
			if !ok {
				continue
			}
			f := strings.Split(rest, "/")
			if len(f) == 2 && f[1] == "SKILL.md" {
				skillDir[f[0]] = h + "/skills/" + f[0]
			}
			if len(f) == 3 && f[1] == "lessons" && strings.HasSuffix(f[2], ".md") {
				lessonIDs[f[0]+"/"+strings.TrimSuffix(f[2], ".md")] = true
				skillDir[f[0]] = h + "/skills/" + f[0]
			}
		}
	}
	cands := rules.LessonCandidates(oneoffs, lessonIDs, newItems, delivery)
	taste := r.taste(reg)
	dead, docs := r.deadRefs()
	r.nDocs = len(docs)

	var b strings.Builder
	date := r.now.Format("2006-01-02")
	fmt.Fprintf(&b, "# zn dream %s\n\nWindow: %s to %s local (%dd)\n", date, r.win.From.Format("2006-01-02 15:04"), r.win.To.Format("2006-01-02 15:04"), r.days)
	rd, _ := r.git("show", "-s", "--format=%cs", r.rev)
	fmt.Fprintf(&b, "Read: %s %s (%s); %d done items, %d harvest one-offs, %d claude sessions, %d rework.md files, %d instruction docs\n",
		r.revName, r.rev[:12], strings.TrimSpace(rd), r.nDone, r.nOneOff, r.nSessions, r.nRework, r.nDocs)
	b.WriteString("Not read: grok, cursor, kimi and agy sessions (their turn shapes are not confirmed)\n\n## Lesson candidates\n")
	if len(cands) == 0 {
		b.WriteString("none\n")
	} else {
		nNew := 0
		for _, c := range cands {
			if c.New {
				nNew++
			}
		}
		fmt.Fprintf(&b, "%d candidates, %d new in the window\n", len(cands), nNew)
		for k, c := range cands {
			skill := c.Skill
			if skill == "" {
				skill = "<skill>"
			}
			nw := ""
			if c.New {
				nw = ", new"
			}
			fmt.Fprintf(&b, "### %d. %s/%s (%d items%s)\nNote: `%s`\n", k+1, skill, c.Slug, c.Items, nw, c.NotePath(skillDir, date))
			if !lessonIDs[c.Skill+"/"+c.Slug] {
				fmt.Fprintf(&b, "No lesson `%s/%s.md` yet: write the lesson first, then this note.\n", skill, c.Slug)
			}
			for _, l := range strings.Split(strings.TrimRight(c.NoteText(date), "\n"), "\n") {
				b.WriteString("    " + l + "\n")
			}
		}
	}
	b.WriteString("\n## Taste candidates\n")
	if len(taste) == 0 {
		b.WriteString("none\n")
	}
	for _, t := range taste {
		b.WriteString(t.Line() + "\n")
	}
	b.WriteString("\n## Doc audit\n### Dead references\n")
	if len(dead) == 0 {
		b.WriteString("none\n")
	}
	for _, d := range dead {
		switch d.Kind {
		case "command":
			w := strings.Fields(strings.TrimPrefix(d.Span, "./"))[1]
			fmt.Fprintf(&b, "- `%s:%d` command `%s`: zn has no `%s`\n", d.Doc, d.Line, d.Span, w)
		case "may":
			fmt.Fprintf(&b, "- `%s:%d` path `%s` may not exist yet (z-nile's Go source names it)\n", d.Doc, d.Line, d.Span)
		default:
			fmt.Fprintf(&b, "- `%s:%d` path `%s` does not exist\n", d.Doc, d.Line, d.Span)
		}
	}
	b.WriteString("### Contradictions\n")
	b.WriteString(r.audit(cliName, docs))
	b.WriteString("\n## Eval cases\n")
	b.WriteString(r.evalCases(done, lands, blobs))
	return b.String()
}

var issuesRe = regexp.MustCompile(`(?m)^issues:\s*\[([^\]]*)\]`)

func issuesOf(doc string) []string {
	m := issuesRe.FindStringSubmatch(doc)
	if m == nil {
		return nil
	}
	var out []string
	for _, s := range strings.Split(m[1], ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

var nonWord = regexp.MustCompile(`[^A-Za-z0-9_]`)

func (r *run) taste(reg projects.Registry) []rules.TasteCandidate {
	var cs []rules.Correction
	home := envGet(r.environ, "HOME")
	main, err := cli.MainRoot(r.ctx, r.root, r.environ)
	if err == nil {
		if p, e := filepath.EvalSymlinks(main); e == nil {
			main = p
		}
	}
	if home != "" && err == nil {
		seen := map[string]bool{}
		for _, enc := range []string{nonWord.ReplaceAllString(main, "-"), strings.ReplaceAll(main, "/", "-")} {
			base := filepath.Join(home, ".claude", "projects")
			dirs := []string{filepath.Join(base, enc)}
			more, _ := filepath.Glob(filepath.Join(base, enc+"--worktree-*"))
			dirs = append(dirs, more...)
			for _, d := range dirs {
				files, _ := filepath.Glob(filepath.Join(d, "*.jsonl"))
				for _, f := range files {
					if seen[f] {
						continue
					}
					seen[f] = true
					st, err := os.Stat(f)
					if err != nil || st.ModTime().Before(r.win.From) {
						continue
					}
					raw, err := os.ReadFile(f)
					if err != nil {
						continue
					}
					r.nSessions++
					name := strings.TrimSuffix(filepath.Base(f), ".jsonl")
					short := name
					if len(short) > 8 {
						short = short[:8]
					}
					for _, t := range rules.ClaudeTurns(string(raw)) {
						if !r.win.Has(t.At) {
							continue
						}
						if l, ok := rules.CorrectionLine(t.Text); ok {
							cs = append(cs, rules.Correction{Source: "claude/" + short, Owner: "claude/" + name, At: t.At, Text: l})
						}
					}
				}
			}
		}
	}
	// rework.md of any item folder of any root (the prototype stands in for f0626's rulings.Parse: a named guess is a change)
	var specs []string
	for p := range r.tree {
		if filepath.Base(p) != "rework.md" {
			continue
		}
		for _, root := range reg.AllRoots() {
			if strings.HasPrefix(p, root+"/") {
				specs = append(specs, r.rev+":"+p)
			}
		}
	}
	blobs, _ := guardutil.BatchBlobs(r.ctx, r.root, r.environ, specs)
	r.nRework = len(blobs)
	for spec, text := range blobs {
		id := filepath.Base(filepath.Dir(spec[strings.Index(spec, ":")+1:]))
		es, err := guardutil.ParseRework(text)
		if err != nil {
			r.notRead = append(r.notRead, spec+": "+err.Error())
			continue
		}
		for _, e := range es {
			if e.Guess == "" || e.Guess == "none" {
				continue
			}
			at, err := time.Parse(time.RFC3339, e.When)
			if err != nil || !r.win.Has(at) {
				continue
			}
			first, _, _ := strings.Cut(strings.TrimSpace(e.Owner), "\n")
			if first = strings.TrimSpace(first); first != "" {
				cs = append(cs, rules.Correction{Source: fmt.Sprintf("%s rework W%d", id, e.N), Owner: id, At: at, Text: first})
			}
		}
	}
	return rules.TasteCandidates(cs)
}

func (r *run) docs() []string {
	docs := []string{}
	for _, d := range []string{"AGENTS.md", "z-nile/README.md"} {
		if r.tree[d] {
			docs = append(docs, d)
		}
	}
	for _, h := range r.homes {
		var sk []string
		for p := range r.tree {
			if rest, ok := strings.CutPrefix(p, h+"/skills/"); ok && strings.Count(rest, "/") == 1 && strings.HasSuffix(rest, "/SKILL.md") {
				sk = append(sk, p)
			}
		}
		sort.Strings(sk)
		docs = append(docs, sk...)
		if r.tree[h+"/game-design.md"] {
			docs = append(docs, h+"/game-design.md")
		}
	}
	return docs
}

func (r *run) deadRefs() ([]rules.DeadRef, []string) {
	docs := r.docs()
	specs := make([]string, len(docs))
	for i, d := range docs {
		specs[i] = r.rev + ":" + d
	}
	blobs, _ := guardutil.BatchBlobs(r.ctx, r.root, r.environ, specs)
	exists := func(rel string) bool {
		if r.has(rel) {
			return true
		}
		for _, h := range r.homes {
			if r.has(h + "/" + rel) {
				return true
			}
		}
		return false
	}
	kn := map[string]bool{}
	for _, k := range known {
		kn[k] = true
	}
	p := rules.Paths{First: exists, Exists: exists, Known: kn,
		Ignored: func(rel string) bool {
			_, c := r.git("check-ignore", "-q", "--no-index", rel)
			return c == 0
		},
		Literal: func(seg string) bool {
			_, c := r.git("grep", "-qF", `"`+seg+`"`, r.rev, "--", "z-nile/go/*.go", ":!*_test.go")
			return c == 0
		}}
	var out []rules.DeadRef
	for _, d := range docs {
		out = append(out, rules.DeadRefs(d, blobs[r.rev+":"+d], p)...)
	}
	return out, docs
}

// audit is the prototype's model step. It stands in for f0529's ResolveActivityAlias and ToolInputs with small readers, and
// starts the CLI with a plain exec and no context, so no signal code runs in a prep experiment (modelstep.Drive's
// supervision is the build's; E12 lists it as unexercised).
func (r *run) audit(cliName string, docs []string) string {
	skip := func(why string) string {
		r.notRead = append(r.notRead, "doc audit skipped: "+why)
		return "doc audit skipped: " + why + "\n"
	}
	if cliName == "" {
		cliName = envGet(r.environ, "ZN_CLI")
	}
	if cliName == "" {
		return skip("which CLI runs design-review? pass --cli <name> or set ZN_CLI")
	}
	if cliName != "claude" {
		return skip(cliName + " tool calls cannot be checked, so the step could read outside its folder")
	}
	// layers: the .models.toml files at R, read and validated by the tree's one reader (guardutil.WalkAt over R's blobs);
	// the build resolves the model with f0529's ResolveActivityAlias, which the prototype stands in for with ResolveAlias
	// (the fixture has no review table, where the two agree)
	cfg, err := guardutil.WalkAt(".", func(rel string) (string, bool) {
		if !r.tree[rel] {
			return "", false
		}
		t, code := r.git("show", r.rev+":"+rel)
		return t, code == 0
	}, nil)
	if err != nil {
		return skip(".models.toml at " + r.rev[:12] + ": " + err.Error())
	}
	spec, _, err := guardutil.ResolveAlias(cfg.Layers, cliName, "light")
	if err != nil || spec == nil {
		why := "no light alias for " + cliName
		if err != nil {
			why = err.Error()
		}
		return skip(why)
	}
	model, effort := spec.Model, spec.Effort
	limit := rules.AuditMaxTokens
	if a, ok := cfg.Activities["design-review"]; ok && a.MaxTokens > 0 && a.MaxTokens < limit {
		limit = a.MaxTokens
	}
	home := envGet(r.environ, "HOME")
	work := filepath.Join(home, ".cache", "zn", "dream-work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		return skip(err.Error())
	}
	phys, _ := filepath.EvalSymlinks(work)
	checking := doctor.Checking(r.ctx, r.root, r.environ)
	if checking && !strings.HasPrefix(phys+"/", doctor.PhysicalCache(r.root)) {
		return skip("the work folder " + phys + " is outside this checkout's .cache in a check run")
	}
	if !checking {
		if rel, err := filepath.Rel(r.root, phys); err == nil && !strings.HasPrefix(rel, "..") {
			return skip("the work folder " + phys + " lies in the checkout " + r.root)
		}
	}
	dir, err := os.MkdirTemp(work, "run-")
	if err != nil {
		return skip(err.Error())
	}
	defer os.RemoveAll(dir)
	pdir, _ := filepath.EvalSymlinks(dir)
	specs := make([]string, len(docs))
	for i, d := range docs {
		specs[i] = r.rev + ":" + d
	}
	blobs, _ := guardutil.BatchBlobs(r.ctx, r.root, r.environ, specs)
	lines := map[string]int{}
	seedLine := 0
	for _, d := range docs {
		text := blobs[r.rev+":"+d]
		lines[d] = len(strings.Split(strings.TrimSuffix(text, "\n"), "\n"))
		if d == "z-nile/README.md" {
			text, seedLine = rules.Seed(text)
			if seedLine > lines[d] {
				lines[d] = seedLine
			}
		}
		p := filepath.Join(dir, "docs", filepath.FromSlash(d))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			return skip(err.Error())
		}
	}
	bin := ""
	for _, d := range filepath.SplitList(envGet(r.environ, "PATH")) {
		if st, err := os.Stat(filepath.Join(d, cliName)); err == nil && !st.IsDir() {
			bin = filepath.Join(d, cliName)
			break
		}
	}
	if bin == "" {
		return skip(cliName + " not found on PATH")
	}
	pbin, _ := filepath.EvalSymlinks(bin)
	if checking {
		if why := doctor.OutsideCache(r.root, cliName, pbin); why != "" {
			return skip(why)
		}
	}
	cmd := exec.Command(pbin, "-p", rules.AuditPrompt(docs), "--model", model, "--effort", effort, "--output-format", "stream-json", "--verbose")
	cmd.Dir = dir
	cmd.Env = r.environ
	raw, err := cmd.Output()
	if err != nil {
		return skip("the model step ended failed: " + err.Error())
	}
	answer, used, inputs := readStream(string(raw))
	head := fmt.Sprintf("Model: %s %s %s (light review alias), cap %d tokens, used %d\n", cliName, model, effort, limit, used)
	bad := 0
	for _, in := range inputs {
		if !rules.ScanCall(in, "claude-cli", []string{dir, pdir}) {
			bad++
		}
	}
	if bad > 0 {
		return skip(fmt.Sprintf("the model step read outside its folder (%d calls)", bad))
	}
	pairs, _ := rules.ParsePairs(answer, lines)
	rest, found := rules.SplitSeed(pairs, seedLine)
	var b strings.Builder
	b.WriteString(head)
	if found {
		b.WriteString("Seed: found\n")
	} else {
		b.WriteString("Seed: missed\n")
		r.notRead = append(r.notRead, "Seed: missed")
	}
	quote := func(l rules.Loc) string {
		ls := strings.Split(blobs[r.rev+":"+l.Path], "\n")
		return fmt.Sprintf("- `%s:%d`: %s\n", l.Path, l.Line, strings.TrimSpace(ls[l.Line-1]))
	}
	for k, p := range rest {
		fmt.Fprintf(&b, "#### C%d\n%s%sWhy: %s\n", k+1, quote(p.A), quote(p.B), p.Why)
		for _, d := range p.Diff {
			b.WriteString("    " + d + "\n")
		}
	}
	return b.String()
}

// readStream is the prototype's reader of claude's stream-json: the result text, the tokens and each tool call with its name and
// its input's string values by key (the build's modelstep.ToolCalls, beside f0529's ToolInputs).
func readStream(s string) (string, int, []rules.ToolCall) {
	result, used := "", 0
	var inputs []rules.ToolCall
	for _, l := range strings.Split(s, "\n") {
		var o struct {
			Type    string `json:"type"`
			Result  string `json:"result"`
			Usage   map[string]int
			Message struct {
				Usage   map[string]int `json:"usage"`
				Content []struct {
					Type  string         `json:"type"`
					Name  string         `json:"name"`
					Input map[string]any `json:"input"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(l), &o) != nil {
			continue
		}
		switch o.Type {
		case "assistant":
			used += o.Message.Usage["input_tokens"] + o.Message.Usage["output_tokens"]
			for _, c := range o.Message.Content {
				if c.Type != "tool_use" {
					continue
				}
				call := rules.ToolCall{Name: c.Name, Inputs: map[string]string{}}
				for k, v := range c.Input {
					if s, ok := v.(string); ok {
						call.Inputs[k] = s
					}
				}
				inputs = append(inputs, call)
			}
		case "result":
			result = o.Result
		}
	}
	return result, used, inputs
}
