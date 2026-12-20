package dream

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/guardutil"
	rules "znile/internal/dream"
)

type evalCase struct {
	id, source, target, notReady string
	keep                         string
	input, gold, notes           string
}

var (
	titleRe   = regexp.MustCompile(`(?m)^title:\s*(.*)$`)
	fixesRe   = regexp.MustCompile(`(?m)^fixes:\s*\[([^\]]*)\]`)
	verdictRe = regexp.MustCompile(`(?m)^Verdict:\s*([a-z]+)`)
	inputsRe  = regexp.MustCompile(`(?m)^Inputs:(.*)$`)
	hexRe     = regexp.MustCompile(`(?:^|[^0-9A-Za-z_])([0-9a-f]{7,40})(?:$|[^0-9A-Za-z_])`)
	findingRe = regexp.MustCompile(`^### F[0-9]+ \[(high|medium|low)\]`)
	whereTok  = regexp.MustCompile(`[A-Za-z0-9_./-]+\.[A-Za-z0-9]+`)
	roundRe   = regexp.MustCompile(`/final-review-([0-9]{3})\.md$`)
	guessQRe  = regexp.MustCompile(`(?m)^- (G[0-9]+) \([^)]*\):\s*(.*?)\s+Chose:`)
)

func trackerPath(p string) bool {
	for _, s := range strings.Split(p, "/") {
		if s == ".trackers" || s == ".tracker" {
			return true
		}
	}
	return false
}

func (r *run) changed(c string) []string {
	out, _ := r.git("diff", "--name-only", c+"^1", c)
	var res []string
	for _, p := range strings.Split(strings.TrimSpace(out), "\n") {
		if p != "" && !trackerPath(p) {
			res = append(res, p)
		}
	}
	return res
}

func (r *run) docAt(rev, id string) string {
	out, _ := r.git("ls-tree", "-r", "--name-only", rev)
	for _, p := range strings.Split(out, "\n") {
		if strings.HasSuffix(p, "/"+id+"/"+id+".md") {
			t, _ := r.git("show", rev+":"+p)
			return t
		}
	}
	return ""
}

func (r *run) docPathAtR(id string) string {
	for p := range r.tree {
		if strings.HasSuffix(p, "/"+id+"/"+id+".md") {
			return p
		}
	}
	return ""
}

func jsonList(xs []string) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = strconv.Quote(x)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

func section(doc, name string) string {
	i := strings.Index(doc, "\n## "+name+"\n")
	if i < 0 {
		return ""
	}
	rest := doc[i+len(name)+5:]
	if j := strings.Index(rest, "\n## "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

func firstBullet(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if t, ok := strings.CutPrefix(strings.TrimSpace(l), "- "); ok {
			return t
		}
	}
	return ""
}

func (r *run) evalCases(done []item, lands map[string]landing, blobs map[string]string) string {
	var cases []evalCase
	date := r.now.Format("2006-01-02")
	// defects
	for _, it := range done {
		if it.id[0] != 'd' {
			continue
		}
		l, ok := lands[it.id]
		if !ok || l.cut || !r.win.Has(l.at) {
			continue
		}
		doc := blobs[r.rev+":"+it.dir+"/"+it.id+".md"]
		title := strings.TrimSpace(first(titleRe.FindStringSubmatch(doc)))
		c := evalCase{id: strings.ToLower(it.id) + "-" + rules.Kebab(title, 4), source: "defect " + it.id, target: "zz-review"}
		fx := ""
		if m := fixesRe.FindStringSubmatch(doc); m != nil {
			fx = strings.TrimSpace(strings.Split(m[1], ",")[0])
		}
		x, okx := lands[fx]
		switch {
		case fx == "":
			c.notReady = it.id + " names no fixes:"
		case !okx:
			c.notReady = fx + " has no landing commit on " + r.revName
		case x.cut:
			c.notReady = fmt.Sprintf("%s's history is cut at %s (an id change)", fx, x.sha[:12])
		}
		if c.notReady == "" {
			both := map[string]bool{}
			for _, p := range r.changed(l.sha) {
				both[p] = true
			}
			var named []string
			seen := map[string]bool{}
			for _, p := range r.changed(x.sha) {
				b := filepath.Base(p)
				if both[p] && strings.Contains(doc, b) && !seen[b] {
					seen[b] = true
					named = append(named, b)
				}
			}
			sort.Strings(named)
			if len(named) > 3 {
				prob := section(doc, "Problem")
				var keep []string
				for _, b := range named {
					if strings.Contains(prob, b) {
						keep = append(keep, b)
					}
				}
				named = keep
			}
			if len(named) == 0 || len(named) > 3 {
				c.notReady = fmt.Sprintf("%d base names both landings changed are named by %s (wants 1 to 3)", len(named), it.id)
			} else {
				capture := ""
				if r.docAt(x.sha+"^1", fx) != "" {
					capture = "capture: " + fx + "\n"
				}
				c.input = fmt.Sprintf("---\nid: %s\ntitle: %s (missed in %s)\nkind: catch\nmode: final\ncommit: %s\n%sverdict: changes\nexpect: %s\n---\n"+
					"Review the finished change of %s in final mode: the change is `git diff origin/main...HEAD` in this repository.\n",
					c.id, title, fx, x.sha, capture, jsonList(named), fx)
				c.gold = fmt.Sprintf("Expected verdict: changes\nMust catch: %s: %s\nMust not claim: (the owner's to fill)\n", title, firstBullet(section(doc, "Problem")))
				c.notes = fmt.Sprintf("Source: %s\nCommits: %s (%s's landing), %s (%s's landing)\nWhy: a defect that fixes %s\nProposed by zn dream on %s\n",
					it.id, x.sha, fx, l.sha, it.id, fx, date)
			}
		}
		cases = append(cases, c)
	}
	// final-review verdict changes
	rafts := map[string][]string{}
	for p := range r.tree {
		if m := roundRe.FindStringSubmatch(p); m != nil && strings.Contains(p, "/rafts/") {
			d := filepath.Dir(p)
			rafts[d] = append(rafts[d], p)
		}
	}
	for d, rounds := range rafts {
		sort.Strings(rounds)
		raft := filepath.Base(d)
		specs := make([]string, len(rounds))
		for i, p := range rounds {
			specs[i] = r.rev + ":" + p
		}
		rb, _ := guardutil.BatchBlobs(r.ctx, r.root, r.environ, specs)
		for n := 1; n < len(rounds); n++ {
			if first(verdictRe.FindStringSubmatch(rb[specs[n]])) != "approve" || first(verdictRe.FindStringSubmatch(rb[specs[n-1]])) != "changes" {
				continue
			}
			add, at, cutN := r.added(raft, filepath.Base(rounds[n]))
			if cutN != nil {
				at = cutN.at // a cut history is reported in the window of the compaction that cut it
			}
			if (add == "" && cutN == nil) || !r.win.Has(at) {
				continue
			}
			k := roundRe.FindStringSubmatch(rounds[n-1])[1]
			kn, _ := strconv.Atoi(k)
			doc := blobs[r.rev+":"+d+"/"+raft+".md"]
			if doc == "" {
				doc, _ = r.git("show", r.rev+":"+d+"/"+raft+".md")
			}
			title := strings.TrimSpace(first(titleRe.FindStringSubmatch(doc)))
			c := evalCase{id: fmt.Sprintf("%s-r%d-%s", strings.ToLower(raft), kn, rules.Kebab(title, 3)), source: "verdict change " + raft + " round " + k, target: "zz-review"}
			_, _, cutK := r.added(raft, filepath.Base(rounds[n-1]))
			if cutN == nil {
				cutN = cutK
			}
			if cutN != nil {
				c.notReady = fmt.Sprintf("%s's history is cut at %s (an id change)", raft, cutN.sha[:12])
				cases = append(cases, c)
				continue
			}
			// the head: the first commit-like word of round k's Inputs: line, which names what the round reviewed
			tok := ""
			for _, m := range hexRe.FindAllStringSubmatch(first(inputsRe.FindStringSubmatch(rb[specs[n-1]])), -1) {
				if strings.ContainsAny(m[1], "0123456789") {
					tok = m[1]
					break
				}
			}
			if tok == "" {
				c.notReady = fmt.Sprintf("round %s of %s names no commit", k, raft)
				cases = append(cases, c)
				continue
			}
			head, code := r.git("rev-parse", "--verify", "--quiet", tok+"^{commit}")
			head = strings.TrimSpace(head)
			if code != 0 || head == "" {
				c.notReady = tok + " is not in this repository"
				cases = append(cases, c)
				continue
			}
			if held, _ := r.git("for-each-ref", "--count=1", "--contains", head, "--format=%(refname)"); strings.TrimSpace(held) == "" {
				c.keep = fmt.Sprintf("Keep: no ref holds %s; before filing the case run `git update-ref refs/z-nile/evals/%s %s`\n", head, c.id, head)
			}
			baseOf := r.rev
			if l, ok := lands[raft]; ok && !l.cut {
				baseOf = l.sha + "^1"
			}
			base := strings.TrimSpace(mustOut(r.git("merge-base", head, baseOf)))
			diffNames := map[string]bool{}
			for _, p := range strings.Split(mustOut(r.git("diff", "--name-only", base, head)), "\n") {
				if p != "" && !trackerPath(p) {
					diffNames[filepath.Base(p)] = true
				}
			}
			var expect, catch []string
			for _, sev := range []string{"high", "medium"} {
				cur := ""
				for _, line := range strings.Split(rb[specs[n-1]], "\n") {
					if m := findingRe.FindStringSubmatch(line); m != nil {
						cur = m[1]
						if cur == sev {
							catch = append(catch, line)
						}
						continue
					}
					if cur != sev || !strings.HasPrefix(line, "Where:") || len(expect) >= 3 {
						continue
					}
					for _, tok := range whereTok.FindAllString(line, -1) {
						b := filepath.Base(tok)
						if diffNames[b] {
							if !contains(expect, b) {
								expect = append(expect, b)
							}
							break
						}
					}
				}
			}
			if len(expect) == 0 {
				c.notReady = "no high or medium finding of round " + k + " names a path the change touched"
				cases = append(cases, c)
				continue
			}
			capture := ""
			if m := issuesOf(doc); len(m) == 1 {
				capture = "capture: " + m[0] + "\n"
			}
			c.input = fmt.Sprintf("---\nid: %s\ntitle: %s (round %s)\nkind: catch\nmode: final\nbase: %s\nhead: %s\n%sverdict: changes\nexpect: %s\n---\n"+
				"Review the finished change of %s in final mode: the change is `git diff origin/main...HEAD` in this repository.\n",
				c.id, title, k, base, head, capture, jsonList(expect), raft)
			c.gold = "Expected verdict: changes\nMust catch: " + strings.Join(catch, "; ") + "\nMust not claim: (the owner's to fill)\n"
			c.notes = fmt.Sprintf("Source: %s\nCommits: base %s, head %s\nWhy: final review %s asked for changes and the next round approved\nProposed by zn dream on %s\n", raft, base, head, k, date)
			cases = append(cases, c)
		}
	}
	// guess ruling changes
	var rw []string
	for p := range r.tree {
		if filepath.Base(p) == "rework.md" {
			rw = append(rw, p)
		}
	}
	sort.Strings(rw)
	subjects := mustOut(r.git("log", r.rev, "--first-parent", "--format=%H %ct %s"))
	for _, p := range rw {
		id := filepath.Base(filepath.Dir(p))
		text, _ := r.git("show", r.rev+":"+p)
		es, err := guardutil.ParseRework(text)
		if err != nil {
			continue
		}
		doc, _ := r.git("show", r.rev+":"+r.docPathAtR(id))
		title := strings.TrimSpace(first(titleRe.FindStringSubmatch(doc)))
		for _, e := range es {
			at, err := time.Parse(time.RFC3339, e.When)
			if e.Guess == "" || e.Guess == "none" || err != nil || !r.win.Has(at) {
				continue
			}
			g := strings.ToLower(e.Guess)
			c := evalCase{id: fmt.Sprintf("%s-%s-%s", strings.ToLower(id), g, rules.Kebab(title, 3)), source: "guess change " + id + " " + e.Guess, target: "zz-review-design"}
			prep := ""
			for _, l := range strings.Split(subjects, "\n") {
				f := strings.SplitN(l, " ", 3)
				if len(f) < 3 {
					continue
				}
				ct, _ := strconv.ParseInt(f[1], 10, 64)
				if strings.HasPrefix(f[2], "tracker: prep "+id+" ") && time.Unix(ct, 0).Before(at) {
					prep = f[0]
					break
				}
			}
			if prep == "" {
				c.notReady = "no prep commit of " + id + " before the ruling"
				cases = append(cases, c)
				continue
			}
			gs, _ := r.git("show", prep+":"+filepath.Dir(p)+"/guesses.md")
			q := ""
			for _, m := range guessQRe.FindAllStringSubmatch(gs, -1) {
				if m[1] == e.Guess {
					q = m[2]
				}
			}
			owner, _, _ := strings.Cut(strings.TrimSpace(e.Owner), "\n")
			c.input = fmt.Sprintf("---\nid: %s\ntitle: %s (%s ruled wrong)\nkind: catch\nmode: design\ncommit: %s\ncapture: %s\nverdict: changes\nexpect: %s\n---\n"+
				"Review the design of %s in design mode: the change is `git diff origin/main...HEAD` in this repository.\n",
				c.id, title, e.Guess, prep, id, jsonList([]string{e.Guess}), id)
			c.gold = fmt.Sprintf("Expected verdict: changes\nMust catch: %s: %s (the owner: %s)\nMust not claim: (the owner's to fill)\n", e.Guess, q, strings.TrimSpace(owner))
			c.notes = fmt.Sprintf("Source: %s rework W%d\nCommits: %s (the prep)\nWhy: the owner changed guess %s\nProposed by zn dream on %s\n", id, e.N, prep, e.Guess, date)
			cases = append(cases, c)
		}
	}
	if len(cases) == 0 {
		return "none\n"
	}
	sort.SliceStable(cases, func(i, j int) bool { return cases[i].id < cases[j].id })
	var b strings.Builder
	for _, c := range cases {
		fmt.Fprintf(&b, "### %s (%s)\n", c.id, c.source)
		if c.notReady != "" {
			b.WriteString("not ready: " + c.notReady + "\n")
			continue
		}
		dir := "z-nile/evals/" + c.target + "/cases/" + c.id + "/"
		b.WriteString(c.keep)
		if !r.dirs["z-nile/evals/"+c.target] {
			fmt.Fprintf(&b, "Suite `z-nile/evals/%s/` is not on %s yet.\n", c.target, r.revName)
		}
		for _, f := range [][2]string{{"input.md", c.input}, {"gold.md", c.gold}, {"notes.md", c.notes}} {
			fmt.Fprintf(&b, "#### `%s%s`\n", dir, f[0])
			for _, l := range strings.Split(strings.TrimRight(f[1], "\n"), "\n") {
				b.WriteString("    " + l + "\n")
			}
		}
	}
	return b.String()
}

// added is the commit that added round <name> of <raft> under today's id, read as the landing commit is (G20): from one log
// of every round's adds over R; with C the newest compaction that renamed the raft's id, no C gives the oldest add, C's own
// tree holding the round under today's id gives a cut history (C returned), and otherwise the oldest add after C.
func (r *run) added(raft, name string) (string, time.Time, *rename) {
	if r.roundAdds == nil {
		r.roundAdds = map[string][]roundAdd{}
		out := mustOut(r.git("log", r.rev, "--no-renames", "--diff-filter=A", "--format=@%H %ct", "--name-only", "--", ":(glob)**/final-review-*.md"))
		var cur roundAdd
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "@") {
				f := strings.Fields(l[1:])
				ct, _ := strconv.ParseInt(f[1], 10, 64)
				cur = roundAdd{f[0], time.Unix(ct, 0)}
			} else if l != "" {
				k := filepath.Base(filepath.Dir(l)) + "/" + filepath.Base(l)
				r.roundAdds[k] = append(r.roundAdds[k], cur) // newest first
			}
		}
	}
	adds := r.roundAdds[raft+"/"+name]
	if len(adds) == 0 {
		return "", time.Time{}, nil
	}
	var c *rename
	for i := range r.renames {
		rn := &r.renames[i]
		if guardutil.Resets(rn.ids, rn.read, raft) && (c == nil || rn.pos < c.pos) {
			c = rn
		}
	}
	if c == nil {
		a := adds[len(adds)-1]
		return a.sha, a.at, nil
	}
	if r.treeAt == nil {
		r.treeAt = map[string]map[string]bool{}
	}
	if r.treeAt[c.sha] == nil {
		r.treeAt[c.sha] = map[string]bool{}
		for _, p := range strings.Split(mustOut(r.git("ls-tree", "-r", "--name-only", c.sha)), "\n") {
			if strings.HasSuffix(p, ".md") {
				r.treeAt[c.sha][filepath.Base(filepath.Dir(p))+"/"+filepath.Base(p)] = true
			}
		}
	}
	if r.treeAt[c.sha][raft+"/"+name] {
		return "", time.Time{}, c
	}
	for i := len(adds) - 1; i >= 0; i-- {
		a := adds[i]
		if a.sha == c.sha {
			continue
		}
		if _, code := r.git("merge-base", "--is-ancestor", c.sha, a.sha); code == 0 {
			return a.sha, a.at, nil
		}
	}
	return "", time.Time{}, nil
}

func mustOut(s string, _ int) string { return s }

func first(m []string) string {
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func prefixAll(xs []string, p string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = p + x
	}
	return out
}
