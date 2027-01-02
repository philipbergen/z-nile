package lessons

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"znile/internal/cmd/skills"
	"znile/internal/cmd/spendutil"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/lessonareas"
	"znile/internal/projects"
	"znile/internal/trackerfmt"
)

// EffectivenessStatus classifies an active lesson's effectiveness from harvest citations and post-lesson defects.
type EffectivenessStatus string

// EffectivenessStatus values ordered by display priority.
const (
	StatusIneffective       EffectivenessStatus = "ineffective"
	StatusGraduateCandidate EffectivenessStatus = "graduate-candidate"
	StatusActive            EffectivenessStatus = "active"
	StatusUnused            EffectivenessStatus = "unused"
)

// DefectFact holds the committed fields of a shipped defect needed for lesson effectiveness matching.
type DefectFact struct {
	ID      string
	Created string
	Touched []string
}

// LessonFact pairs an active lesson with its first git commit date (YYYY-MM-DD).
type LessonFact struct {
	ID              string
	FirstCommitDate string
	Lesson          Lesson
}

// EffectivenessRow is one deterministic output row of `./zn lessons --stats`.
type EffectivenessRow struct {
	LessonID          string
	CatchCitations    int
	PostLessonDefects int
	Status            EffectivenessStatus
}

// ClassifyEffectiveness returns the effectiveness status for a lesson's catch citations and post-lesson defects.
func ClassifyEffectiveness(catchCitations, postLessonDefects int) EffectivenessStatus {
	if postLessonDefects > 0 {
		return StatusIneffective
	}
	if catchCitations >= GraduateItems {
		return StatusGraduateCandidate
	}
	if catchCitations == 0 {
		return StatusUnused
	}
	return StatusActive
}

// HasPathMetadata reports whether l carries explicit paths: or a tag mapped to a concrete repository path prefix.
func HasPathMetadata(l Lesson, areas *lessonareas.Table) bool {
	if len(l.Paths) > 0 {
		return true
	}
	if areas == nil {
		return false
	}
	for _, tg := range l.Tags {
		for _, entry := range areas.Areas[tg] {
			if entry != "" && entry != "@skill" && entry != "@item" {
				return true
			}
		}
	}
	return false
}

// MatchesDefect reports whether l's path metadata overlaps any touched module in defect.
// When l.Paths is non-empty, only explicit paths: are checked; otherwise only concrete
// non-sentinel entries (@skill and @item are excluded) from areas.Areas are checked.
func MatchesDefect(l Lesson, defect DefectFact, areas *lessonareas.Table) bool {
	if len(defect.Touched) == 0 {
		return false
	}
	if len(l.Paths) > 0 {
		for _, lp := range l.Paths {
			for _, qp := range defect.Touched {
				if lessonareas.Overlap(qp, lp) {
					return true
				}
			}
		}
		return false
	}
	if areas == nil {
		return false
	}
	for _, tg := range l.Tags {
		for _, entry := range areas.Areas[tg] {
			if entry == "" || entry == "@skill" || entry == "@item" {
				continue
			}
			for _, qp := range defect.Touched {
				if lessonareas.Overlap(qp, entry) {
					return true
				}
			}
		}
	}
	return false
}

func statusPriority(s EffectivenessStatus) int {
	switch s {
	case StatusIneffective:
		return 1
	case StatusGraduateCandidate:
		return 2
	case StatusActive:
		return 3
	case StatusUnused:
		return 4
	default:
		return 5
	}
}

// ComputeEffectiveness calculates and deterministically sorts one EffectivenessRow per active lesson.
func ComputeEffectiveness(facts []LessonFact, sources map[string][]string, defects []DefectFact, areas *lessonareas.Table) []EffectivenessRow {
	rows := make([]EffectivenessRow, 0, len(facts))
	for _, fact := range facts {
		catchCitations := len(distinctItemsOf(sources[fact.ID]))
		postDefects := 0
		if fact.FirstCommitDate != "" {
			if lessonDay, ok := Day(fact.FirstCommitDate); ok {
				seenDefects := make(map[string]bool)
				for _, defect := range defects {
					if seenDefects[defect.ID] {
						continue
					}
					defectDay, dok := Day(defect.Created)
					if !dok || defectDay <= lessonDay {
						continue
					}
					if MatchesDefect(fact.Lesson, defect, areas) {
						seenDefects[defect.ID] = true
						postDefects++
					}
				}
			}
		}
		rows = append(rows, EffectivenessRow{
			LessonID:          fact.ID,
			CatchCitations:    catchCitations,
			PostLessonDefects: postDefects,
			Status:            ClassifyEffectiveness(catchCitations, postDefects),
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		pi, pj := statusPriority(rows[i].Status), statusPriority(rows[j].Status)
		if pi != pj {
			return pi < pj
		}
		if rows[i].PostLessonDefects != rows[j].PostLessonDefects {
			return rows[i].PostLessonDefects > rows[j].PostLessonDefects
		}
		if rows[i].CatchCitations != rows[j].CatchCitations {
			return rows[i].CatchCitations > rows[j].CatchCitations
		}
		return rows[i].LessonID < rows[j].LessonID
	})
	return rows
}

// RenderEffectiveness formats effectiveness rows as a deterministic TSV table with a header line.
func RenderEffectiveness(rows []EffectivenessRow) string {
	var b strings.Builder
	b.WriteString("lesson_id\tcatch_citations\tpost_lesson_defects\tstatus\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "%s\t%d\t%d\t%s\n", r.LessonID, r.CatchCitations, r.PostLessonDefects, r.Status)
	}
	return b.String()
}

func parseCommittedLessonPath(path string, bases []string) (skill, slug string, ok bool) {
	for _, base := range bases {
		prefix := base + "/"
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		rest := strings.TrimPrefix(path, prefix)
		parts := strings.Split(rest, "/")
		if len(parts) != 3 || parts[1] != "lessons" {
			continue
		}
		sk, name := parts[0], parts[2]
		if sk == "" || strings.HasPrefix(name, ".") {
			continue
		}
		sl, cut := strings.CutSuffix(name, ".md")
		if !cut || sl == "" {
			continue
		}
		return sk, sl, true
	}
	return "", "", false
}

func parseCommittedHarvestPath(path string, roots []string) (itemID string, ok bool) {
	_, rest, matched := projects.RootOf(path, roots)
	if !matched {
		return "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 3 || len(parts) > 4 || parts[len(parts)-1] != "harvest.md" {
		return "", false
	}
	if parts[0] != "issues" && parts[0] != "rafts" {
		return "", false
	}
	if len(parts) == 4 && parts[1] != "active" && parts[1] != "done" && parts[1] != "retired" {
		return "", false
	}
	id := parts[len(parts)-2]
	if !itemIDRe.MatchString(id) {
		return "", false
	}
	return id, true
}

func parseCommittedShippedDefectPath(path string, projs []projects.Project) (proj projects.Project, defectID string, ok bool) {
	for _, p := range projs {
		prefix := p.Root + "/issues/done/"
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		rest := strings.TrimPrefix(path, prefix)
		parts := strings.Split(rest, "/")
		if len(parts) != 2 {
			continue
		}
		id, file := parts[0], parts[1]
		if !strings.HasPrefix(id, "d") || !itemIDRe.MatchString(id) || file != id+".md" {
			continue
		}
		return p, id, true
	}
	return projects.Project{}, "", false
}

func lookupFirstCommitDates(ctx context.Context, dir string, env []string, bases []string, paths []string) (map[string]string, error) {
	dates := make(map[string]string, len(paths))
	if len(paths) == 0 {
		return dates, nil
	}
	specSet := make(map[string]bool, len(bases)+2)
	for _, b := range bases {
		if b != "" {
			specSet[b+"/*/lessons/*.md"] = true
		}
	}
	specSet[LegacySkills+"/*/lessons/*.md"] = true
	specSet["*/skills/*/lessons/*.md"] = true
	pathspecs := make([]string, 0, len(specSet))
	for s := range specSet {
		pathspecs = append(pathspecs, s)
	}
	sort.Strings(pathspecs)

	args := make([]string, 0, len(pathspecs)+10)
	args = append(args, "-c", "core.quotepath=false", "log", "--diff-filter=AR", "-M", "--name-status", "--format=COMMIT:%cs", "HEAD", "--")
	args = append(args, pathspecs...)
	stdout, stderr, err := gitx.RunEnv(ctx, dir, env, nil, args...)
	if err != nil {
		return nil, fmt.Errorf("lessons --stats: git log failed: %s", strings.TrimSpace(stderr))
	}

	tracked := make(map[string][]string, len(paths))
	for _, p := range paths {
		tracked[p] = []string{p}
	}
	currentDate := ""
	for _, raw := range strings.Split(stdout, "\n") {
		line := strings.TrimRight(raw, "\r")
		if line == "" {
			continue
		}
		if d, ok := strings.CutPrefix(line, "COMMIT:"); ok {
			currentDate = strings.TrimSpace(d)
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) >= 3 && strings.HasPrefix(fields[0], "R") {
			oldPath, newPath := fields[1], fields[2]
			if origs := tracked[newPath]; len(origs) > 0 {
				delete(tracked, newPath)
				tracked[oldPath] = append(tracked[oldPath], origs...)
			}
			continue
		}
		if len(fields) >= 2 && fields[0] == "A" && currentDate != "" {
			if origs := tracked[fields[1]]; len(origs) > 0 {
				for _, orig := range origs {
					if dates[orig] == "" || currentDate < dates[orig] {
						dates[orig] = currentDate
					}
				}
			}
		}
	}

	for _, p := range paths {
		if dates[p] != "" {
			continue
		}
		out, fstderr, ferr := gitx.RunEnv(ctx, dir, env, nil, "-c", "core.quotepath=false", "log", "--diff-filter=A", "--follow", "--format=%cs", "HEAD", "--", p)
		if ferr != nil {
			return nil, fmt.Errorf("lessons --stats: git log --follow %s failed: %s", p, strings.TrimSpace(fstderr))
		}
		for _, raw := range strings.Split(out, "\n") {
			line := strings.TrimSpace(raw)
			if line != "" && (dates[p] == "" || line < dates[p]) {
				dates[p] = line
			}
		}
	}
	return dates, nil
}

func loadCommittedStats(ctx context.Context, dir string, env []string) ([]LessonFact, map[string][]string, []DefectFact, *lessonareas.Table, error) {
	reg, err := projects.AtEnv(ctx, dir, env, "HEAD")
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("lessons --stats: %s", err.Error())
	}
	ctx, endSession := gitx.StartSession(ctx)
	defer endSession()
	reader := gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: dir, Env: env, Files: true})
	if reader == nil {
		return nil, nil, nil, nil, fmt.Errorf("lessons --stats: could not open git reader for %s", dir)
	}
	entries, ok, err := reader.Walk("HEAD")
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("lessons --stats: %s", err.Error())
	}
	if !ok {
		return nil, nil, nil, nil, fmt.Errorf("lessons --stats: HEAD is not readable")
	}

	// Determine active skill base folders present in HEAD, matching Load's fallback to LegacySkills.
	regBases := make([]string, 0)
	for _, f := range skills.Folders(reg) {
		regBases = append(regBases, f.Path)
	}
	hasRegBase := make(map[string]bool)
	for _, e := range entries {
		if e.Type != "blob" {
			continue
		}
		for _, b := range regBases {
			if strings.HasPrefix(e.Path, b+"/") {
				hasRegBase[b] = true
			}
		}
	}
	bases := make([]string, 0, len(regBases))
	for _, b := range regBases {
		if hasRegBase[b] {
			bases = append(bases, b)
		}
	}
	if len(bases) == 0 {
		bases = []string{LegacySkills}
	}

	roots := reg.Roots()
	var areas *lessonareas.Table
	type rawLesson struct {
		id   string
		path string
		oid  string
	}
	type rawHarvest struct {
		itemID string
		oid    string
	}
	type rawDefect struct {
		proj projects.Project
		id   string
		oid  string
	}
	var lessonEntries []rawLesson
	var harvestEntries []rawHarvest
	var defectEntries []rawDefect
	seenLessonID := make(map[string]bool)

	for _, e := range entries {
		if e.Type != "blob" {
			continue
		}
		if e.Path == lessonareas.File {
			obj, found, rerr := reader.Read(e.OID)
			if rerr != nil {
				return nil, nil, nil, nil, fmt.Errorf("lessons --stats: read %s: %s", e.Path, rerr.Error())
			}
			if found {
				tbl := lessonareas.Parse(string(obj.Data))
				areas = &tbl
			}
			continue
		}
		if sk, sl, matched := parseCommittedLessonPath(e.Path, bases); matched {
			id := sk + "/" + sl
			if !seenLessonID[id] {
				seenLessonID[id] = true
				lessonEntries = append(lessonEntries, rawLesson{id: id, path: e.Path, oid: e.OID})
			}
			continue
		}
		if itemID, matched := parseCommittedHarvestPath(e.Path, roots); matched {
			harvestEntries = append(harvestEntries, rawHarvest{itemID: itemID, oid: e.OID})
			continue
		}
		if proj, defectID, matched := parseCommittedShippedDefectPath(e.Path, reg.Projects); matched {
			defectEntries = append(defectEntries, rawDefect{proj: proj, id: defectID, oid: e.OID})
		}
	}

	items := make([]Item, 0, len(harvestEntries))
	for _, he := range harvestEntries {
		obj, found, rerr := reader.Read(he.oid)
		if rerr != nil {
			return nil, nil, nil, nil, fmt.Errorf("lessons --stats: read harvest %s: %s", he.itemID, rerr.Error())
		}
		if !found {
			continue
		}
		items = append(items, Item{
			ID:         he.itemID,
			Harvest:    string(obj.Data),
			HasHarvest: true,
		})
	}
	sources := Sources(items)

	defects := make([]DefectFact, 0, len(defectEntries))
	for _, de := range defectEntries {
		obj, found, rerr := reader.Read(de.oid)
		if rerr != nil {
			return nil, nil, nil, nil, fmt.Errorf("lessons --stats: read defect %s: %s", de.id, rerr.Error())
		}
		if !found {
			continue
		}
		text := string(obj.Data)
		doc, perr := frontmatter.Parse(text)
		if perr != nil {
			continue
		}
		if typ, _ := doc.Get("type"); typ != "defect" {
			continue
		}
		if spendutil.IsRuled(doc.Fields, text) {
			continue
		}
		created, _ := doc.Get("created")
		rawTouched := trackerfmt.TouchedModules(text + "\n##\n")
		touched := make([]string, 0, len(rawTouched))
		for _, p := range rawTouched {
			if de.proj.Home != "" && de.proj.Home != "." && !isRepoRelativeTouched(p, &reg, areas) {
				p = de.proj.Home + "/" + p
			}
			touched = append(touched, p)
		}
		defects = append(defects, DefectFact{
			ID:      de.id,
			Created: created,
			Touched: touched,
		})
	}

	parsedLessons := make([]Lesson, 0, len(lessonEntries))
	pathByID := make(map[string]string, len(lessonEntries))
	lessonPaths := make([]string, 0, len(lessonEntries))
	for _, le := range lessonEntries {
		obj, found, rerr := reader.Read(le.oid)
		if rerr != nil {
			return nil, nil, nil, nil, fmt.Errorf("lessons --stats: read lesson %s: %s", le.id, rerr.Error())
		}
		if !found {
			continue
		}
		l, prob := Parse(le.id, string(obj.Data))
		if prob != "" || l == nil {
			continue
		}
		parsedLessons = append(parsedLessons, *l)
		pathByID[le.id] = le.path
		lessonPaths = append(lessonPaths, le.path)
	}
	sort.Strings(lessonPaths)

	firstDates, err := lookupFirstCommitDates(ctx, dir, env, bases, lessonPaths)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	facts := make([]LessonFact, 0, len(parsedLessons))
	for _, l := range parsedLessons {
		facts = append(facts, LessonFact{
			ID:              l.ID,
			FirstCommitDate: firstDates[pathByID[l.ID]],
			Lesson:          l,
		})
	}
	sort.Slice(facts, func(i, j int) bool { return facts[i].ID < facts[j].ID })
	return facts, sources, defects, areas, nil
}
