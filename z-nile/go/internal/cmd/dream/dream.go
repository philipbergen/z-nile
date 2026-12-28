// Package dream implements the `./zn dream` command (f0533).
package dream

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"znile/internal/boundcmd"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/doctor"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/lessons"
	"znile/internal/cmd/rulings"
	rules "znile/internal/dream"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/modelstep"
	"znile/internal/projects"
)

// auditTimeout bounds the single contradiction model step (AuditMinutes = 20).
var auditTimeout = 20 * time.Minute

type run struct {
	ctx            context.Context
	root           string
	environ        []string
	stderr         io.Writer
	rev, revName   string
	tree, dirs     map[string]bool
	homes          []string
	known          map[string]bool
	driveFn        func(context.Context, modelstep.DriveRequest) modelstep.Driven
	now            time.Time
	win            rules.Window
	days           int
	notRead        []string
	lessonNotRead  []string
	tasteNotRead   []string
	nDone, nOneOff int
	nSessions      int
	nRework, nDocs int
	nLesson        int
	nTaste         int
	nDead          int
	nPairs         int
	nEval          int
	seedMissed     bool
	auditRan       bool
	auditModel     string
	auditTokens    int64
	auditWall      *float64
	auditCPU       *float64
	auditCostUSD   float64
	renames        []rename
	roundAdds      map[string][]roundAdd
	treeAt         map[string]map[string]bool
}

type rename struct {
	sha  string
	pos  int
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

// Run executes the `./zn dream` command using the supplied known command list.
func Run(ctx context.Context, env guardutil.Env, args []string, knownCommands []string) int {
	e := env.Normalized()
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
			return ScheduleMain(ctx, args[i+1:], e.RepoRoot, e.Environ, e.Stdout, e.Stderr)
		default:
			fmt.Fprintln(e.Stderr, "usage: zn dream [--since <N><d|w|m|q|y>] [--cli <name>] | zn dream schedule on [--cli <name>]|off|status")
			return 2
		}
	}
	days, err := rules.ParseSince(since)
	if err != nil {
		fmt.Fprintln(e.Stderr, "dream: "+err.Error())
		return 2
	}
	kn := make(map[string]bool, len(knownCommands)+2)
	for _, k := range knownCommands {
		kn[k] = true
	}
	kn["help"] = true
	kn["version"] = true
	r := &run{
		ctx:     ctx,
		environ: e.Environ,
		stderr:  e.Stderr,
		days:    days,
		known:   kn,
		driveFn: modelstep.Drive,
	}
	top, _, code, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--show-toplevel")
	if code != 0 {
		fmt.Fprintln(e.Stderr, "dream: not in a git checkout")
		return 1
	}
	r.root = strings.TrimSpace(top)
	r.now = time.Now()
	if v := envGet(e.Environ, "ZN_DREAM_NOW"); v != "" && doctor.Checking(ctx, r.root, e.Environ) {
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
		fmt.Fprintln(e.Stderr, "dream: cannot read "+r.revName)
		return 1
	}
	r.rev = strings.TrimSpace(sha)
	wallStart := time.Now()
	report, gitReport := r.report(cliName)
	date := r.now.Format("2006-01-02")
	p := filepath.Join(r.root, ".cache", "dream", date+".md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		fmt.Fprintln(e.Stderr, "dream: "+err.Error())
		return 1
	}
	if err := fsx.ReplaceFile(p, []byte(report), 0o644); err != nil {
		fmt.Fprintln(e.Stderr, "dream: "+err.Error())
		return 1
	}
	wallSec := time.Since(wallStart).Seconds()
	if wallSec < 0 {
		wallSec = 0
	}
	metrics := rules.RunMetrics{
		When:    r.now.UTC().Format(time.RFC3339),
		Subject: fmt.Sprintf("dream %s (%s)", date, since),
		Minutes: math.Round((wallSec/60.0)*10) / 10,
		Records: 1,
		Wall:    &wallSec,
	}
	if r.auditRan {
		metrics.Model = r.auditModel
		if r.auditTokens > 0 {
			tok := r.auditTokens
			metrics.Tokens = &tok
		}
		metrics.AI = r.auditWall
		metrics.CPU = r.auditCPU
		if r.auditCostUSD > 0 {
			cost := r.auditCostUSD
			metrics.CostUSD = &cost
		}
	}
	shortSHA, err := r.commitArtifact(date, since, gitReport, metrics)
	if err != nil {
		fmt.Fprintln(e.Stderr, "dream: "+err.Error())
		return 1
	}
	for _, l := range r.notRead {
		fmt.Fprintln(e.Stderr, "dream: "+l)
	}
	seedSuffix := ""
	if r.seedMissed {
		seedSuffix = ", Seed: missed"
	}
	fmt.Fprintf(e.Stdout, "dream: wrote .cache/dream/%s.md and committed dream-log:%s (%d lesson, %d taste, %d dead, %d pairs, %d eval%s)\n",
		date, shortSHA, r.nLesson, r.nTaste, r.nDead, r.nPairs, r.nEval, seedSuffix)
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

func (r *run) landings() map[string]landing {
	order := map[string]int{}
	for i, h := range strings.Fields(mustOut(r.git("rev-list", "--first-parent", r.rev))) {
		order[h] = i
	}
	out, _ := r.git("log", r.rev, "--first-parent", "--no-renames", "--diff-filter=A", "--format=@%H %ct",
		"--name-only", "--", ":(glob)**/done/*/*.md")
	type add struct {
		sha string
		at  time.Time
	}
	adds := map[string][]add{}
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
		done map[string]bool
	}
	var cuts []cut
	cutAt, _ := guardutil.CutFiles(r.ctx, r.root, r.environ, r.rev)
	for sha := range cutAt {
		pos, ok := order[sha]
		if !ok {
			continue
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
		for _, a := range as {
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

func (r *run) report(cliName string) (localReport, gitReport string) {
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
			msg := fmt.Sprintf("%s/harvest.md: %d problems", it.dir, len(probs))
			r.notRead = append(r.notRead, msg)
			r.lessonNotRead = append(r.lessonNotRead, msg)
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
	r.nLesson = len(cands)
	r.nTaste = len(taste)
	r.nDead = len(dead)

	var b strings.Builder
	date := r.now.Format("2006-01-02")
	fmt.Fprintf(&b, "# zn dream %s\n\nWindow: %s to %s local (%dd)\n", date, r.win.From.Format("2006-01-02 15:04"), r.win.To.Format("2006-01-02 15:04"), r.days)
	rd, _ := r.git("show", "-s", "--format=%cs", r.rev)
	fmt.Fprintf(&b, "Read: %s %s (%s); %d done items, %d harvest one-offs, %d claude sessions, %d rework.md files, %d instruction docs\n",
		r.revName, r.rev[:12], strings.TrimSpace(rd), r.nDone, r.nOneOff, r.nSessions, r.nRework, r.nDocs)
	b.WriteString("Not read: grok, cursor, kimi and agy sessions (their turn shapes are not confirmed)\n\n## Lesson candidates\n")
	for _, msg := range r.lessonNotRead {
		b.WriteString("Lesson candidates not read: " + msg + "\n")
	}
	if len(cands) == 0 {
		if len(r.lessonNotRead) == 0 {
			b.WriteString("none\n")
		}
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
	var localTaste, gitTaste strings.Builder
	localTaste.WriteString("\n## Taste candidates\n")
	gitTaste.WriteString("\n## Taste candidates\n")
	for _, msg := range r.tasteNotRead {
		localTaste.WriteString("Taste candidates not read: " + msg + "\n")
		gitTaste.WriteString("Taste candidates not read: " + msg + "\n")
	}
	if len(taste) == 0 {
		if len(r.tasteNotRead) == 0 {
			localTaste.WriteString("none\n")
			gitTaste.WriteString("none\n")
		}
	}
	redactedTaste := rules.RedactTasteCandidates(taste)
	for i, t := range taste {
		localTaste.WriteString(t.Line() + "\n")
		gitTaste.WriteString(redactedTaste[i] + "\n")
	}
	var tail strings.Builder
	tail.WriteString("\n## Doc audit\n### Dead references\n")
	if len(dead) == 0 {
		tail.WriteString("none\n")
	}
	for _, d := range dead {
		switch d.Kind {
		case "command":
			w := strings.Fields(strings.TrimPrefix(d.Span, "./"))[1]
			fmt.Fprintf(&tail, "- `%s:%d` command `%s`: zn has no `%s`\n", d.Doc, d.Line, d.Span, w)
		case "may":
			fmt.Fprintf(&tail, "- `%s:%d` path `%s` may not exist yet (z-nile's Go source names it)\n", d.Doc, d.Line, d.Span)
		default:
			fmt.Fprintf(&tail, "- `%s:%d` path `%s` does not exist\n", d.Doc, d.Line, d.Span)
		}
	}
	tail.WriteString("### Contradictions\n")
	tail.WriteString(r.audit(cliName, docs))
	tail.WriteString("\n## Eval cases\n")
	tail.WriteString(r.evalCases(done, lands, blobs))
	prefix := b.String()
	suffix := tail.String()
	return prefix + localTaste.String() + suffix, prefix + gitTaste.String() + suffix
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
		rs, rerr := rulings.Parse(guardutil.ReworkFile, text)
		if rerr != nil {
			msg := spec + ": " + rerr.Error()
			r.notRead = append(r.notRead, msg)
			r.tasteNotRead = append(r.tasteNotRead, msg)
			continue
		}
		es, err := guardutil.ParseRework(text)
		if err != nil {
			msg := spec + ": " + err.Error()
			r.notRead = append(r.notRead, msg)
			r.tasteNotRead = append(r.tasteNotRead, msg)
			continue
		}
		changeRows := map[int]bool{}
		for _, ru := range rs {
			if ru.Kind == rulings.Change {
				changeRows[ru.Row] = true
			}
		}
		for _, e := range es {
			if !changeRows[e.N] {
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
	literal := func(seg string) bool {
		_, c := r.git("grep", "-qF", `"`+seg+`"`, r.rev, "--", "z-nile/go/*.go", ":!*_test.go")
		return c == 0
	}
	candidates := map[string]bool{}
	collectPaths := rules.Paths{
		First:   exists,
		Exists:  exists,
		Known:   r.known,
		Ignored: func(rel string) bool { candidates[rel] = true; return false },
		Literal: func(string) bool { return false },
	}
	for _, d := range docs {
		_ = rules.DeadRefs(d, blobs[r.rev+":"+d], collectPaths)
	}
	ignored := map[string]bool{}
	if len(candidates) > 0 {
		keys := make([]string, 0, len(candidates))
		for k := range candidates {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		stdin := []byte(strings.Join(keys, "\n") + "\n")
		stdout, _, _ := gitx.RunEnv(r.ctx, r.root, r.environ, stdin, "check-ignore", "--no-index", "--stdin")
		for _, line := range strings.Split(stdout, "\n") {
			if l := strings.TrimSpace(line); l != "" {
				ignored[l] = true
			}
		}
	}
	p := rules.Paths{
		First:   exists,
		Exists:  exists,
		Known:   r.known,
		Ignored: func(rel string) bool { return ignored[rel] },
		Literal: literal,
	}
	var out []rules.DeadRef
	for _, d := range docs {
		out = append(out, rules.DeadRefs(d, blobs[r.rev+":"+d], p)...)
	}
	return out, docs
}

func auditChildEnv(callerEnv []string) []string {
	drop := map[string]bool{
		"SSH_AUTH_SOCK":               true,
		"OLDPWD":                      true,
		"PWD":                         true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"GH_TOKEN":                    true,
		"GITHUB_TOKEN":                true,
		"GH_ENTERPRISE_TOKEN":         true,
		"GITHUB_ENTERPRISE_TOKEN":     true,
		"GH_CONFIG_DIR":               true,
	}
	for _, m := range boundcmd.AgentMarkers {
		drop[m] = true
	}
	for _, m := range boundcmd.AgentOwn {
		drop[m] = true
	}
	out := make([]string, 0, len(callerEnv)+1)
	for _, kv := range callerEnv {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if drop[k] || strings.HasPrefix(k, "ZN_") || strings.HasPrefix(k, "GIT_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "ZN_LIVE=off")
}

func toolInputRuntimeSupported(runtime string) bool {
	if slices.Contains(modelstep.ToolInputRuntimes, runtime) {
		return true
	}
	return runtime == "agy-cli" && slices.Contains(modelstep.ToolInputRuntimes, "agy")
}

func pathInsideDir(child, parent string) bool {
	if child == "" || parent == "" {
		return false
	}
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func (r *run) checkoutDirs() []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		c := filepath.Clean(p)
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
		if phys, err := filepath.EvalSymlinks(c); err == nil {
			phys = filepath.Clean(phys)
			if !seen[phys] {
				seen[phys] = true
				out = append(out, phys)
			}
		}
	}
	add(r.root)
	if wtOut, code := r.git("worktree", "list", "--porcelain"); code == 0 {
		for _, line := range strings.Split(wtOut, "\n") {
			if p, ok := strings.CutPrefix(line, "worktree "); ok {
				add(p)
			}
		}
	}
	return out
}

func sweepStaleDreamWork(work string, now time.Time) {
	entries, err := os.ReadDir(work)
	if err != nil {
		return
	}
	cutoff := now.Add(-24 * time.Hour)
	for _, ent := range entries {
		name := ent.Name()
		if !strings.HasPrefix(name, "run-") && !strings.HasPrefix(name, "state-") {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.RemoveAll(filepath.Join(work, name))
		}
	}
}

func (r *run) audit(cliName string, docs []string) string {
	skip := func(why string) string {
		r.notRead = append(r.notRead, "doc audit skipped: "+why)
		return "doc audit skipped: " + why + "\n"
	}
	// Step 0: read and validate .models.toml at R before CLI/runtime checks.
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
	// Step 1: pick CLI through guardutil.CLIFor.
	picked, problem, err := guardutil.CLIFor(cfg.Layers, "design-review", cliName, envGet(r.environ, "ZN_CLI"), "dream")
	if err != nil {
		return skip(err.Error())
	}
	if picked == "" {
		if problem == "" {
			problem = "which CLI runs design-review? pass --cli <name> or set ZN_CLI"
		}
		return skip(problem)
	}
	cliName = picked
	// Step 2: resolve light review alias.
	spec, _, err := guardutil.ResolveActivityAlias(cfg.Layers, cliName, "design-review", "light")
	if err != nil || spec == nil {
		why := "no light alias for " + cliName
		if err != nil {
			why = err.Error()
		}
		return skip(why)
	}
	// Step 3: token cap (call-capped runtimes also forward MaxCalls/MaxMinutes below).
	limit := rules.AuditMaxTokens
	if spec.MaxTokens > 0 && spec.MaxTokens < limit {
		limit = spec.MaxTokens
	}
	// Step 4: require runtime supported by modelstep.ToolInputRuntimes (modelstep lists "agy" while adapters use "agy-cli").
	if !toolInputRuntimeSupported(spec.Runtime) {
		return skip(cliName + " tool calls cannot be checked, so the step could read outside its folder")
	}
	// Step 5: work folder outside every checkout (physical and logical) in normal runs, or inside .cache in check runs.
	home := envGet(r.environ, "HOME")
	work := filepath.Join(home, ".cache", "zn", "dream-work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		return skip(err.Error())
	}
	phys, err := filepath.EvalSymlinks(work)
	if err != nil {
		phys = filepath.Clean(work)
	} else {
		phys = filepath.Clean(phys)
	}
	checking := doctor.Checking(r.ctx, r.root, r.environ)
	if checking && !strings.HasPrefix(phys+"/", doctor.PhysicalCache(r.root)) {
		return skip("the work folder " + phys + " is outside this checkout's .cache in a check run")
	}
	if !checking {
		for _, co := range r.checkoutDirs() {
			if pathInsideDir(phys, co) || pathInsideDir(filepath.Clean(work), co) {
				return skip("the work folder " + phys + " lies in the checkout " + co)
			}
		}
	}
	now := r.now
	if now.IsZero() {
		now = time.Now()
	}
	sweepStaleDreamWork(work, now)
	dir, err := os.MkdirTemp(work, "run-")
	if err != nil {
		return skip(err.Error())
	}
	defer os.RemoveAll(dir)
	stateDir, err := os.MkdirTemp(work, "state-")
	if err != nil {
		return skip(err.Error())
	}
	defer os.RemoveAll(stateDir)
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
	// Step 6: resolve bin, apply check-run guard, and run PreflightCLI before starting the model step.
	guardFn := func(bin string) string {
		if !checking {
			return ""
		}
		return doctor.OutsideCache(r.root, filepath.Base(bin), bin)
	}
	pathEnv := envGet(r.environ, "PATH")
	childEnv := auditChildEnv(r.environ)
	if bin := guardutil.ResolveBinInDir(r.root, cliName, pathEnv); bin != "" {
		if why := guardFn(bin); why != "" {
			return skip(why)
		}
		check, perr := guardutil.PreflightCLI(r.ctx, cliName, bin, cfg.Layers, childEnv, guardFn)
		if perr != nil {
			return skip("preflight " + cliName + ": " + perr.Error())
		}
		if why := guardutil.FormatRefusal("dream", check); why != "" {
			return skip(why)
		}
	}
	st := guardutil.SettingsOf(cfg.Layers)
	stallSec, toolSec := st.StallSeconds, st.ToolSeconds
	if stallSec <= 0 {
		stallSec = 600
	}
	if toolSec <= 0 {
		toolSec = 600
	}
	auditCtx, cancel := context.WithTimeout(r.ctx, auditTimeout)
	defer cancel()
	driveFn := r.driveFn
	if driveFn == nil {
		driveFn = modelstep.Drive
	}
	// Step 7: drive model step with scrubbed env and forwarded call/minute limits.
	driven := driveFn(auditCtx, modelstep.DriveRequest{
		Spec: modelstep.ModelSpec{
			CLI:        spec.CLI,
			Runtime:    spec.Runtime,
			Model:      spec.Model,
			Effort:     spec.Effort,
			MaxTokens:  limit,
			MaxCalls:   spec.MaxCalls,
			MaxMinutes: spec.MaxMinutes,
		},
		Settings: modelstep.Settings{StallSeconds: stallSec, ToolSeconds: toolSec},
		Prompt:   rules.AuditPrompt(docs),
		Cwd:      dir,
		StateDir: stateDir,
		Path:     pathEnv,
		Env:      childEnv,
		Guard:    guardFn,
	})
	r.auditRan = true
	r.auditModel = modelstep.SpecID(modelstep.ModelSpec{
		CLI:     spec.CLI,
		Runtime: spec.Runtime,
		Model:   spec.Model,
		Effort:  spec.Effort,
	})
	var totalWall, totalCPU float64
	hasWall, hasCPU := false, false
	for _, a := range driven.Attempts {
		r.auditTokens += int64(a.Tokens)
		r.auditCostUSD += a.CostUSD
		if a.Wall != nil {
			totalWall += *a.Wall
			hasWall = true
		}
		if a.CPU != nil {
			totalCPU += *a.CPU
			hasCPU = true
		}
	}
	if hasWall {
		r.auditWall = &totalWall
	}
	if hasCPU {
		r.auditCPU = &totalCPU
	}
	if auditCtx.Err() != nil {
		return skip("the model step timed out")
	}
	if driven.Outcome != "ok" {
		return skip("the model step ended " + driven.Outcome + ": " + driven.Detail)
	}
	used := 0
	for _, a := range driven.Attempts {
		used += a.Tokens
	}
	head := fmt.Sprintf("Model: %s %s %s (light review alias), cap %d tokens, used %d\n", cliName, spec.Model, spec.Effort, limit, used)
	bad := 0
	for _, tc := range modelstep.ToolCalls(driven.Prose) {
		if !rules.ScanCall(rules.ToolCall{Name: tc.Name, Inputs: tc.Input}, spec.Runtime, []string{dir, pdir}) {
			bad++
		}
	}
	if bad > 0 {
		return skip(fmt.Sprintf("the model step read outside its folder (%d calls)", bad))
	}
	answer := modelstep.FinalAnswer(driven.Prose)
	pairs, _ := rules.ParsePairs(answer, lines)
	rest, found := rules.SplitSeed(pairs, seedLine)
	r.nPairs = len(rest)
	var b strings.Builder
	b.WriteString(head)
	if found {
		b.WriteString("Seed: found\n")
	} else {
		r.seedMissed = true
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
