package deliveryutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/lessons"
	"znile/internal/escalation"
	"znile/internal/host"
	"znile/internal/store"
)

var harvestNonNegIntRe = regexp.MustCompile(`^[0-9]+$`)

// HarvestOn reports whether lessons/escape harvest gates are active (ZN_LESSONS_HARVEST else origin/main settings.toml).
func HarvestOn(ctx context.Context, dir string, env []string) bool {
	if v := cli.EnvLookup(env, "ZN_LESSONS_HARVEST"); v != "" {
		return !strings.EqualFold(v, "off") && v != "0" && !strings.EqualFold(v, "false")
	}
	s, _ := host.ReadOriginSettings(ctx, dir, env)
	return s.LessonsHarvest != host.SwitchSuspended
}

// HarvestProblem checks local harvest.md, approval.md, stops:, uncovered findings, and uncovered escapes for ids.
// Returns "" when every named item parses cleanly and has no uncovered finding or escape.
func HarvestProblem(root string, ids []string) string {
	tr, err := store.OpenTracker(root)
	if err != nil {
		return fmt.Sprintf("cannot open tracker at %s: %s", root, err.Error())
	}
	dirs := make(map[string]string, len(ids))
	for _, id := range ids {
		it, ferr := tr.Find(id)
		if ferr != nil || it == nil {
			continue
		}
		dirs[id] = filepath.Join(root, filepath.FromSlash(it.Dir))
	}
	return harvestProblemForDirs(ids, dirs)
}

func harvestProblemForDirs(ids []string, dirs map[string]string) string {
	items := make([]lessons.Item, 0, len(ids))
	for _, id := range ids {
		itemDir, ok := dirs[id]
		if !ok {
			continue
		}
		item, any := lessons.ItemAt(id, itemDir)
		if !any {
			continue
		}
		if item.HasHarvest {
			if _, probs := lessons.ParseHarvest(id, item.Harvest); len(probs) > 0 {
				return probs[0]
			}
		}
		if item.ApprovalErr != "" {
			return fmt.Sprintf("%s/approval.md: %s", id, item.ApprovalErr)
		}
		if item.StopsErr != "" {
			return fmt.Sprintf("%s/%s.md: %s", id, id, item.StopsErr)
		}
		if item.EscalationErr != "" {
			return fmt.Sprintf("%s/%s: %s", id, escalation.FileName, item.EscalationErr)
		}
		items = append(items, item)
	}
	findings := lessons.Uncovered(items)
	escapes := lessons.UncoveredEscapes(items)
	all := append(findings, escapes...)
	if len(all) == 0 {
		return ""
	}
	first := all[0]
	hint := fmt.Sprintf("- %s (erred <skill>): ...", first)
	if _, rest, ok := strings.Cut(first, " "); ok {
		switch rest {
		case "escape rework 1 (idea)":
			hint = "- escape rework 1 (erred z-idea): ..."
		case "escape rework 1 (design)":
			hint = "- escape rework 1 (erred z-design): ..."
		case "escape rework 1 (implementation)":
			hint = "- escape rework 1 (erred zz-execute): ..."
		default:
			hint = fmt.Sprintf("- %s (erred <skill>): ...", rest)
		}
	}
	extra := ""
	if len(all) > 1 {
		extra = fmt.Sprintf(" (and %d more)", len(all)-1)
	}
	joined := strings.Join(ids, " ")
	return fmt.Sprintf("%s: unharvested %s%s; add the harvest entry (%s) and run zn lessons --uncovered %s", joined, first, extra, hint, joined)
}

// PreparedIssueEscapeProblemAt enforces the prepared-issue escape rules directly on itemDir (no projects.toml needed).
func PreparedIssueEscapeProblemAt(itemDir, id string) string {
	docPath := filepath.Join(itemDir, id+".md")
	if guardutil.IsFile(docPath) {
		raw, rerr := os.ReadFile(docPath)
		if rerr != nil {
			return fmt.Sprintf("%s: cannot read %s: %s", id, docPath, rerr.Error())
		}
		fm := cli.LenientFront(string(raw))
		if fm["type"] == "defect" && strings.TrimSpace(fm["reworks"]) == "" {
			return fmt.Sprintf("%s: a defect issue needs reworks: <id> (or reworks: untracked when merged work has no tracker id) before status %s prepared", id, id)
		}
	}
	if why := harvestProblemForDirs([]string{id}, map[string]string{id: itemDir}); why != "" {
		return why
	}
	item, _ := lessons.ItemAt(id, itemDir)
	item.State = "backlog"
	pend, perr := lessons.PendingRedesignAt(item, itemDir)
	if perr != nil {
		return fmt.Sprintf("%s: cannot compute contract hash for redesign check: %s", id, perr.Error())
	}
	if pend > 0 {
		covered := false
		if item.HasHarvest {
			entries, _ := lessons.ParseHarvest(id, item.Harvest)
			for _, e := range entries {
				if e.EscapeKind == "redesign" && e.EscapeN == pend {
					covered = true
					break
				}
			}
		}
		if !covered {
			return fmt.Sprintf("%s: contract changed since last approval; add \"- escape redesign %d (erred <skill>): ...\" to %s/harvest.md (upkeep: is allowed before build) before status %s prepared", id, pend, id, id)
		}
	}
	return ""
}

// StopHarvestProblem checks a raft's stops: frontmatter and harvest.md for zn ready and zn work next.
func StopHarvestProblem(id, doc, harvest string, hasHarvest bool) string {
	fm := cli.LenientFront(doc)
	rawStops := strings.TrimSpace(fm["stops"])
	stops := 0
	if rawStops != "" {
		if !harvestNonNegIntRe.MatchString(rawStops) {
			return fmt.Sprintf("%s: stops: must be a non-negative integer, got %q", id, rawStops)
		}
		n, err := strconv.Atoi(rawStops)
		if err != nil || n < 0 {
			return fmt.Sprintf("%s: stops: must be a non-negative integer, got %q", id, rawStops)
		}
		stops = n
	}
	if stops == 0 {
		return ""
	}
	if hasHarvest {
		if _, probs := lessons.ParseHarvest(id, harvest); len(probs) > 0 {
			return probs[0]
		}
	}
	uncov := lessons.UncoveredEscapes([]lessons.Item{{
		ID:         id,
		Stops:      stops,
		Harvest:    harvest,
		HasHarvest: hasHarvest,
	}})
	if len(uncov) == 0 {
		return ""
	}
	first := uncov[0]
	label := first
	if _, rest, ok := strings.Cut(first, " escape "); ok {
		label = rest
	}
	return fmt.Sprintf(`%s was stopped after it started (%s) and its harvest.md has no entry for it: add "- escape %s (erred <skill>): ..." in a harvest-%s PR, then ready it again`, id, label, label, id)
}

// DefectReworkHarvestProblem checks that a defect with reworks: has all three rework 1 stage entries in harvest.md.
func DefectReworkHarvestProblem(id, doc, harvest string, hasHarvest bool) string {
	fm := cli.LenientFront(doc)
	reworks := strings.TrimSpace(fm["reworks"])
	if fm["type"] != "defect" || reworks == "" {
		return ""
	}
	if hasHarvest {
		if _, probs := lessons.ParseHarvest(id, harvest); len(probs) > 0 {
			return probs[0]
		}
	}
	uncov := lessons.UncoveredEscapes([]lessons.Item{{
		ID:         id,
		Reworks:    reworks,
		Harvest:    harvest,
		HasHarvest: hasHarvest,
	}})
	if len(uncov) == 0 {
		return ""
	}
	first := uncov[0]
	label := first
	if _, rest, ok := strings.Cut(first, " escape "); ok {
		label = rest
	}
	example := "erred <skill>"
	switch label {
	case "rework 1 (idea)":
		example = "erred z-idea"
	case "rework 1 (design)":
		example = "erred z-design"
	case "rework 1 (implementation)":
		example = "erred zz-execute"
	}
	return fmt.Sprintf(`%s is a defect with reworks: %s and its harvest.md is missing %s: add "- escape rework 1 (%s): ..." to %s/harvest.md`, id, reworks, label, example, id)
}
