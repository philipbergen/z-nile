package metrics

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/lessons"
	"znile/internal/cmd/query"
	"znile/internal/cmd/skills"
	"znile/internal/gitx"
)

func printReviewRoundsAtMax(r *report) error {
	e := r.m.e
	fmt.Fprintln(e.Stdout, "\n## Review rounds at max")
	tree, err := r.lessonsData()
	if err != nil {
		fmt.Fprintln(e.Stdout, "  none (unable to load lessons)")
		return nil
	}
	limits, err := query.WalkModelsRoundsAt(e.RepoRoot, func(rel string) (string, bool) {
		raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(rel)))
		if rerr != nil {
			return "", false
		}
		return string(raw), true
	})
	if err != nil {
		fmt.Fprintln(e.Stdout, "  none (unable to read round limits)")
		return nil
	}
	known := make(map[string]bool, len(tree.Lessons))
	for lid := range tree.Lessons {
		known[lid] = true
		known[skills.MovedID(lid)] = true
	}
	found := false
	for _, it := range tree.Items {
		if !lessons.HasRoundReviews(it) {
			continue
		}
		res, rerr := lessons.CheckRoundsItem(e.RepoRoot, r.m.tr, limits, it, tree.HasAreas, known)
		if rerr != nil {
			continue
		}
		atDesignMax := res.DesignMax > 0 && res.DesignCount >= res.DesignMax
		atFinalMax := res.FinalMax > 0 && res.FinalCount >= res.FinalMax
		if !atDesignMax && !atFinalMax {
			continue
		}
		found = true
		status := res.BulletSummary
		if status == "" {
			status = "missing"
		}
		fmt.Fprintf(e.Stdout, "- %s: design %d/%d, final %d/%d; %s\n", res.ID, res.DesignCount, res.DesignMax, res.FinalCount, res.FinalMax, status)
	}
	if !found {
		fmt.Fprintln(e.Stdout, "(none)")
	}
	return nil
}

// canonicalLessonPath rewrites old skill names in `<prefix>/skills/<skill>/lessons/<slug>.md`
// through skills.RenamedSkills and skills.MovedID, and returns the `<slug>.md` basename.
func canonicalLessonPath(rel string) (canon, slugFile string) {
	slash := strings.LastIndexByte(rel, '/')
	if slash >= 0 {
		slugFile = rel[slash+1:]
	} else {
		slugFile = rel
	}
	prefix := ""
	rest := rel
	if idx := strings.Index(rel, "/skills/"); idx >= 0 {
		prefix = rel[:idx+len("/skills/")]
		rest = rel[idx+len("/skills/"):]
	} else if strings.HasPrefix(rel, "skills/") {
		prefix = "skills/"
		rest = rel[len("skills/"):]
	} else {
		return rel, slugFile
	}
	lessonsIdx := strings.Index(rest, "/lessons/")
	if lessonsIdx <= 0 {
		return rel, slugFile
	}
	skill := rest[:lessonsIdx]
	tail := rest[lessonsIdx:]
	for i := 0; i < 4; i++ {
		if next, ok := skills.RenamedSkills[skill]; ok && next != skill {
			skill = next
			continue
		}
		moved := skills.MovedID(skill + "/x")
		if s, _, ok := strings.Cut(moved, "/"); ok && s != skill {
			skill = s
			continue
		}
		break
	}
	return prefix + skill + tail, slugFile
}

// latestCheckCommits returns the most recent commit SHA modifying a `^check:` line for each lesson path in one git pass.
func latestCheckCommits(r *report) map[string]string {
	out := make(map[string]string)
	logOut, _, err := gitx.Run(r.m.ctx, r.m.e.RepoRoot, nil, "log", "-G", "^check:", "--name-only", "--format=COMMIT:%H", "--", "*skills/*/lessons/*.md")
	if err != nil {
		return out
	}
	curSHA := ""
	for _, raw := range strings.Split(logOut, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "COMMIT:") {
			curSHA = strings.TrimPrefix(line, "COMMIT:")
			continue
		}
		if curSHA != "" {
			if _, seen := out[line]; !seen {
				out[line] = curSHA
			}
			canon, slugFile := canonicalLessonPath(line)
			if canon != line {
				if _, seen := out[canon]; !seen {
					out[canon] = curSHA
				}
			}
			if slugFile != "" {
				key := "slug:" + slugFile
				if _, seen := out[key]; !seen {
					out[key] = curSHA
				}
			}
		}
	}
	return out
}

// allHarvestCandidates collects every historical path each itemID's harvest.md has lived at in one git pass.
func allHarvestCandidates(r *report) map[string][]string {
	seen := make(map[string]map[string]bool)
	out := make(map[string][]string)
	add := func(p string) {
		p = strings.TrimSpace(p)
		if !strings.HasSuffix(p, "/harvest.md") {
			return
		}
		itemID := filepath.Base(filepath.Dir(p))
		if itemID == "" || itemID == "." {
			return
		}
		if seen[itemID] == nil {
			seen[itemID] = make(map[string]bool)
		}
		if !seen[itemID][p] {
			seen[itemID][p] = true
			out[itemID] = append(out[itemID], p)
		}
	}
	for _, it := range r.issues {
		add(it.Dir + "/harvest.md")
	}
	if r.m.tr != nil {
		if rafts, err := r.m.tr.All("raft"); err == nil {
			for _, rf := range rafts {
				add(rf.Dir + "/harvest.md")
			}
		}
	}
	if logOut, _, err := gitx.Run(r.m.ctx, r.m.e.RepoRoot, nil, "log", "--name-only", "--diff-filter=AR", "--format=", "--", "*harvest.md"); err == nil {
		for _, line := range strings.Split(logOut, "\n") {
			add(line)
		}
	}
	return out
}

// readBlobsBatch reads every requested `<sha>:<path>` object in a single `git cat-file --batch` call.
func readBlobsBatch(r *report, specs []string) map[string]string {
	out := make(map[string]string, len(specs))
	if len(specs) == 0 {
		return out
	}
	stdin := []byte(strings.Join(specs, "\n") + "\n")
	raw, _, err := gitx.Run(r.m.ctx, r.m.e.RepoRoot, stdin, "cat-file", "--batch")
	if err != nil {
		return out
	}
	pos := 0
	for _, spec := range specs {
		nl := strings.IndexByte(raw[pos:], '\n')
		if nl < 0 {
			break
		}
		header := raw[pos : pos+nl]
		pos += nl + 1
		if strings.HasSuffix(header, " missing") {
			continue
		}
		fields := strings.Fields(header)
		if len(fields) < 3 {
			break
		}
		size, serr := strconv.Atoi(fields[2])
		if serr != nil || size < 0 || pos+size > len(raw) {
			break
		}
		if fields[1] == "blob" {
			out[spec] = raw[pos : pos+size]
		}
		pos += size
		if pos < len(raw) && raw[pos] == '\n' {
			pos++
		}
	}
	return out
}

func printLessonRecurrence(r *report) error {
	e := r.m.e
	fmt.Fprintln(e.Stdout, "\n## Lesson recurrence")
	tree, err := r.lessonsData()
	if err != nil {
		fmt.Fprintln(e.Stdout, "  none (unable to load lessons)")
		return nil
	}
	sources := lessons.Sources(tree.Items)
	type row struct {
		id         string
		later      int
		sinceCheck int
		checkSHA   string
	}
	rows := make([]row, 0)
	for id, srcs := range sources {
		later := lessons.LaterCount(len(srcs))
		if later <= 0 {
			continue
		}
		rows = append(rows, row{id: id, later: later})
	}
	if len(rows) == 0 {
		fmt.Fprintln(e.Stdout, "(none)")
		return nil
	}

	// Pass 1: two batched git logs (latest `^check:` commit per lesson, and all historical harvest.md paths).
	checkCommits := latestCheckCommits(r)
	candidates := allHarvestCandidates(r)

	wantSpec := make(map[string]bool)
	type itemReq struct {
		sha    string
		itemID string
		spec   string
	}
	reqs := make([]itemReq, 0)

	for i := range rows {
		id := rows[i].id
		raw, ok := tree.Lessons[id]
		if !ok {
			continue
		}
		l, errMsg := lessons.Parse(id, raw)
		if l == nil || errMsg != "" {
			continue
		}
		rel := lessons.FolderOf(*tree, l.Skill) + "/lessons/" + l.Slug + ".md"
		sha := checkCommits[rel]
		if sha == "" {
			sha = checkCommits["slug:"+l.Slug+".md"]
		}
		if sha == "" {
			continue
		}
		rows[i].checkSHA = sha
		for _, src := range sources[id] {
			itemID := src
			if sp := strings.IndexByte(src, ' '); sp >= 0 {
				itemID = src[:sp]
			}
			for _, hp := range candidates[itemID] {
				spec := sha + ":" + hp
				if !wantSpec[spec] {
					wantSpec[spec] = true
					reqs = append(reqs, itemReq{sha: sha, itemID: itemID, spec: spec})
				}
			}
		}
	}

	// Pass 2: one batched `git cat-file --batch` for all candidate `<checkSHA>:<harvestPath>` blobs.
	specs := make([]string, len(reqs))
	for i, rq := range reqs {
		specs[i] = rq.spec
	}
	blobs := readBlobsBatch(r, specs)

	// Index parsed sources by (checkSHA, itemID) -> lessonID -> source set.
	sourcesAtItem := make(map[string]map[string]map[string]bool)
	for _, rq := range reqs {
		content, ok := blobs[rq.spec]
		if !ok {
			continue
		}
		key := rq.sha + "\x00" + rq.itemID
		m := sourcesAtItem[key]
		if m == nil {
			m = make(map[string]map[string]bool)
			sourcesAtItem[key] = m
		}
		entries, _ := lessons.ParseHarvest(rq.itemID, content)
		for _, en := range entries {
			for _, lid := range en.Lessons {
				cid := skills.MovedID(lid)
				src := fmt.Sprintf("%s %s %s", en.Item, en.Review, en.Finding)
				if en.HasNote {
					src = fmt.Sprintf("%s note %s", en.Item, en.Note)
				}
				if m[cid] == nil {
					m[cid] = make(map[string]bool)
				}
				m[cid][src] = true
			}
		}
	}

	for i := range rows {
		id := rows[i].id
		sha := rows[i].checkSHA
		if sha == "" {
			continue
		}
		since := 0
		for idx, src := range sources[id] {
			itemID := src
			if sp := strings.IndexByte(src, ' '); sp >= 0 {
				itemID = src[:sp]
			}
			afterCheck := true
			if at, ok := sourcesAtItem[sha+"\x00"+itemID]; ok && at[id][src] {
				afterCheck = false
			}
			if lessons.Recurred(afterCheck, idx == 0) {
				since++
			}
		}
		rows[i].sinceCheck = since
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].later != rows[j].later {
			return rows[i].later > rows[j].later
		}
		return rows[i].id < rows[j].id
	})
	for _, rw := range rows {
		fmt.Fprintf(e.Stdout, "- %s: later %d, since check %d\n", rw.id, rw.later, rw.sinceCheck)
	}
	return nil
}
