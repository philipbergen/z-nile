package rework

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/skills"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

// ReworkLessonSkill maps a rework entry's guess step (or stage when no guess) to its skill folder and `when:` value.
func ReworkLessonSkill(stage, guessStep string) (skill, when string) {
	switch guessStep {
	case "design":
		return "z-design", "design"
	case "raft":
		return "z-raft", "design"
	case "build":
		return "zz-execute", "build"
	}
	switch stage {
	case "idea":
		return "z-idea", "design"
	case "design":
		return "z-design", "design"
	case "code":
		return "zz-execute", "build"
	default:
		return "z-design", "design"
	}
}

// LessonSlug builds a unique lowercase kebab-case slug (up to 6 words) from the first sentence of rule.
func LessonSlug(rule string, exists func(string) bool) string {
	first := strings.TrimSpace(rule)
	if idx := strings.IndexAny(first, ".!?\n"); idx >= 0 {
		first = first[:idx]
	}
	words := strings.Fields(strings.TrimSpace(nonAlnumRe.ReplaceAllString(strings.ToLower(first), " ")))
	if len(words) > 6 {
		words = words[:6]
	}
	base := strings.Join(words, "-")
	if base == "" {
		base = "ruled-guess"
	}
	if exists == nil || !exists(base) {
		return base
	}
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s-%d", base, n)
		if !exists(cand) {
			return cand
		}
	}
}

// RenderRuledLesson formats one ruled lesson markdown file with frontmatter and rationale body.
func RenderRuledLesson(id, skill, slug, when, stepOrStage, rule, ask, guessID, date, chose, run, owner string) string {
	_ = skill
	_ = slug
	title := strings.ReplaceAll(strings.TrimSpace(rule), "\n", " ")
	askLine := strings.ReplaceAll(strings.TrimSpace(ask), "\n", " ")
	if askLine != "" && !strings.HasSuffix(askLine, "?") {
		askLine += "?"
	}
	tag := strings.ToLower(strings.TrimSpace(stepOrStage))
	if tag == "" {
		tag = "design"
	}
	guessText := guessID
	if guessText == "" {
		guessText = "none"
	}
	runText := run
	if runText == "" {
		runText = "manual"
	}
	choseText := strings.ReplaceAll(strings.TrimSpace(chose), "\n", " ")
	ownerText := strings.ReplaceAll(strings.TrimSpace(owner), "\n", " ")
	return fmt.Sprintf("---\ntitle: %s\nwhen: %s\ntags: [guess, ruled, %s]\ncheck: %s\n---\n\n%s\n\n**Why:** %s %s (%s, %s) chose %q; the owner ruled %s (%s): %q\n\n**How to apply:** before a guess like this, ask: %s\n",
		title, when, tag, askLine, strings.TrimSpace(rule), id, guessText, tag, date, choseText, date, runText, ownerText, askLine)
}

// ReworkHarvestNote returns the harvest.md note line attributing rework entry W<n> to lessonID.
func ReworkHarvestNote(n int, guess, skill, lessonID string) string {
	guessText := strings.TrimSpace(guess)
	if guessText == "" {
		guessText = "none"
	}
	return fmt.Sprintf("- note rework W%d %s overruled by the owner (erred %s): %s", n, guessText, skill, lessonID)
}

// MissingReworkLessonNotes returns every rework entry carrying a Lesson whose harvest marker is absent from harvestText.
func MissingReworkLessonNotes(entries []trackerfmt.ReworkEntry, harvestText string) []trackerfmt.ReworkEntry {
	var missing []trackerfmt.ReworkEntry
	for _, entry := range entries {
		if strings.TrimSpace(entry.Lesson) == "" {
			continue
		}
		guessText := strings.TrimSpace(entry.Guess)
		if guessText == "" {
			guessText = "none"
		}
		marker := fmt.Sprintf("rework W%d %s overruled by the owner", entry.N, guessText)
		if !strings.Contains(harvestText, marker) {
			missing = append(missing, entry)
		}
	}
	return missing
}

func runLessons(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	for _, k := range guardutil.SortedKeys(opts) {
		if k != "--lessons" && k != "--help" {
			return stateutil.CLIFailf("%s (unknown option %s)", reworkUsage, k)
		}
	}
	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "rework --lessons", "", ""); err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if len(pos) != 1 || !store.IsIssueID(pos[0]) {
		return stateutil.CLIFail("usage: rework <issue-id> --lessons")
	}
	id := pos[0]
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	item, err := tracker.Find(id)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if item == nil {
		return stateutil.CLIFailf("%s is not an issue in this checkout", id)
	}
	itemAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(item.Dir))
	rwPath := filepath.Join(itemAbs, stateutil.ReworkFile)
	var entries []trackerfmt.ReworkEntry
	if raw, rerr := os.ReadFile(rwPath); rerr == nil {
		entries, err = stateutil.ParseRework(string(raw))
		if err != nil {
			return stateutil.CLIFailf("%s: %s does not parse: %s", id, stateutil.ReworkFile, err.Error())
		}
	} else {
		entries, _, err = stateutil.ReadOriginRework(ctx, e.RepoRoot, e.Environ, id, "origin/main")
		if err != nil {
			return stateutil.CLIFailf("%s: %s", id, err.Error())
		}
	}
	harvestPath := filepath.Join(itemAbs, "harvest.md")
	harvestText := ""
	if raw, rerr := os.ReadFile(harvestPath); rerr == nil {
		harvestText = string(raw)
	}
	missing := MissingReworkLessonNotes(entries, harvestText)
	if len(missing) == 0 {
		fmt.Fprintf(e.Stdout, "0 lessons written (already harvested)\n")
		return nil
	}
	guesses := make(map[string]query.Guess)
	if raw, rerr := os.ReadFile(filepath.Join(itemAbs, query.GuessesFile)); rerr == nil {
		if list, perr := query.ParseGuesses(string(raw)); perr == nil {
			for _, g := range list {
				guesses[g.ID] = g
			}
		}
	}
	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	findSkillLesson := func(sk, slug string) string {
		for _, f := range skills.Folders(reg) {
			p := filepath.Join(e.RepoRoot, filepath.FromSlash(f.Path), sk, "lessons", slug+".md")
			if st, serr := os.Stat(p); serr == nil && !st.IsDir() {
				return p
			}
		}
		return filepath.Join(e.RepoRoot, "z-nile", "skills", sk, "lessons", slug+".md")
	}

	var b strings.Builder
	b.WriteString(harvestText)
	if harvestText != "" && !strings.HasSuffix(harvestText, "\n") {
		b.WriteByte('\n')
	}
	type plannedWrite struct {
		dir    string
		target string
		body   []byte
	}
	var writes []plannedWrite
	plannedPaths := make(map[string]bool)
	plannedIdx := make(map[string]int)
	today := stateutil.TodayUTC()
	validSegment := func(seg string) bool {
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, ".") {
			return false
		}
		for _, r := range seg {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
				continue
			}
			return false
		}
		return true
	}
	for _, entry := range missing {
		g := guesses[entry.Guess]
		skill, when := ReworkLessonSkill(entry.Stage, g.Step)
		stepOrStage := g.Step
		if stepOrStage == "" {
			stepOrStage = entry.Stage
		}
		date := entry.When
		if len(date) >= 10 {
			date = date[:10]
		} else {
			date = today
		}
		var lessonID string
		if strings.TrimSpace(entry.Into) != "" {
			into := strings.TrimSpace(entry.Into)
			sk, slug, ok := strings.Cut(into, "/")
			if !ok || !validSegment(sk) || !validSegment(slug) {
				return stateutil.CLIFailf("%s: W%d --into %q must be <skill>/<slug>", id, entry.N, into)
			}
			target := findSkillLesson(sk, slug)
			var updated string
			idx, seen := plannedIdx[target]
			if seen {
				updated = string(writes[idx].body)
			} else {
				raw, rerr := os.ReadFile(target)
				if rerr != nil {
					return stateutil.CLIFailf("%s: W%d --into %s not found at %s", id, entry.N, into, target)
				}
				updated = string(raw)
			}
			if updated != "" && !strings.HasSuffix(updated, "\n") {
				updated += "\n"
			}
			updated += fmt.Sprintf("\n**Note** (%s, %s W%d): %s Ask: %s\n", date, id, entry.N, strings.TrimSpace(entry.Lesson), strings.TrimSpace(entry.Ask))
			if seen {
				writes[idx].body = []byte(updated)
			} else {
				writes = append(writes, plannedWrite{target: target, body: []byte(updated)})
				plannedIdx[target] = len(writes) - 1
			}
			skill = sk
			lessonID = into
		} else {
			lessonDir := filepath.Join(e.RepoRoot, "z-nile", "skills", skill, "lessons")
			slug := LessonSlug(entry.Lesson, func(cand string) bool {
				p := filepath.Join(lessonDir, cand+".md")
				if plannedPaths[p] {
					return true
				}
				_, serr := os.Stat(p)
				return serr == nil
			})
			target := filepath.Join(lessonDir, slug+".md")
			plannedPaths[target] = true
			body := RenderRuledLesson(id, skill, slug, when, stepOrStage, entry.Lesson, entry.Ask, entry.Guess, date, g.Chose, entry.Run, entry.Owner)
			writes = append(writes, plannedWrite{dir: lessonDir, target: target, body: []byte(body)})
			lessonID = skill + "/" + slug
		}
		b.WriteString(ReworkHarvestNote(entry.N, entry.Guess, skill, lessonID))
		b.WriteByte('\n')
	}
	for _, w := range writes {
		if w.dir != "" {
			if err := os.MkdirAll(w.dir, 0o755); err != nil {
				return stateutil.EngineErr(err)
			}
		}
		if werr := fsx.ReplaceFile(w.target, w.body, 0o644); werr != nil {
			return stateutil.EngineErr(werr)
		}
	}
	if err := fsx.ReplaceFile(harvestPath, []byte(b.String()), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintf(e.Stdout, "%d lesson(s) written for %s\n", len(missing), id)
	return nil
}
