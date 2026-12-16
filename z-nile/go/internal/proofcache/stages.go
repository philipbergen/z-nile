package proofcache

import (
	"strings"
)

// TrackerStages are the gate's stages between its static stages and its specs, in its order: the z-nile/ CLIs
// `gate_tracker_stages` in z-nile/check.sh runs (R0310 final-review-001 F2, F7). They read the tracker (every watch
// file; each item's status, design, depends_on and Touched modules), which no key covers, so finish runs them before
// it writes a gate receipt and done runs them on a receipt hit. Mirrors proofcache.TRACKER_STAGES; TestProofCacheTrackerStages
// holds this list to the gate's function.
var TrackerStages = []string{"watch-check", "reach-check"}

// TrackerStageArgs is the `lune` argument list of each tracker stage; base goes to reach-check, as the gate's --base does.
func TrackerStageArgs(base string) [][]string {
	out := make([][]string, 0, len(TrackerStages))
	for _, stage := range TrackerStages {
		args := []string{"run", "z-nile/" + stage}
		if stage == "reach-check" && base != "" {
			args = append(args, "--base", base)
		}
		out = append(out, args)
	}
	return out
}

// SpecsMissingFromResults is the gate input's selected specs (`<project>:<home-relative path>`) that the gate runs and
// results.txt does not list: a gate receipt from finish stands for the gate's specs only when there are none (R0310
// final-review-001 F7). The gate runs its selection with `--exclude-slow`, so a project's slow tier (slow, by project;
// only z-nile has one) is left out, as the gate leaves it out (final-review-002 F2). A spec listed with no case counts:
// it is how the runner records a suspended spec, which the gate skips the same way. An unreadable results text, or a
// spec of a project homes does not name, counts as missing.
func SpecsMissingFromResults(selected []string, homes map[string]string, slow map[string]map[string]bool, resultsText string) []string {
	parsed, perr := ParseResults(resultsText)
	missing := []string{}
	for _, tagged := range selected {
		proj, rel, ok := strings.Cut(tagged, ":")
		if ok && slow[proj][rel] {
			continue
		}
		home, known := homes[proj]
		path := ""
		if ok && known && rel != "" {
			if home == "." {
				path = rel
			} else {
				path = home + "/" + rel
			}
		}
		if _, listed := parsed[path]; perr != nil || parsed == nil || path == "" || !listed {
			missing = append(missing, tagged)
		}
	}
	return missing
}
