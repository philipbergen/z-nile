package deliveryutil

import (
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/guardutil"
)

var (
	addedReviewStemRe = regexp.MustCompile(`(?:^|/)((?:final-)?review-\d{3})\.md$`)
)

// AddedReview returns the stem (`final-review-NNN` or `review-NNN`) of a newly added review file in git status --porcelain output, or "".
func AddedReview(porcelain string) string {
	for _, line := range strings.Split(porcelain, "\n") {
		if len(line) < 4 || line[2] != ' ' {
			continue
		}
		st := line[:2]
		path := line[3:]
		if st == "??" || st == "A " || st == "AM" {
			if m := addedReviewStemRe.FindStringSubmatch(path); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

// DeclaredNote returns "(declared)" when modelName was supplied from a CLI whose session transcripts z-nile does not read.
func DeclaredNote(modelName string, env map[string]string) string {
	if modelName == "" || env["ZN_DISPATCH"] != "" {
		return ""
	}
	cliName, _ := guardutil.CLIOf("", env)
	if cliName == "" || !slices.Contains(guardutil.CLIs, cliName) || guardutil.SessionReadCLIs[cliName] {
		return ""
	}
	return "(declared)"
}

// SessionNote returns the interactive agy mismatch annotation when modelName differs from agy's transcript model.
func SessionNote(modelName string, env map[string]string) string {
	if modelName == "" || !guardutil.AgySession(env) {
		return ""
	}
	named, _ := guardutil.AgyModel(env)
	if named == "" || strings.EqualFold(named, modelName) {
		return ""
	}
	return "(agy's transcript names " + named + ")"
}

// SessionRunning delegates to guardutil.SessionRunning: the running CLI session's transcript for cwd.
func SessionRunning(cwd string, env map[string]string, agy bool) guardutil.SessionRead {
	return guardutil.SessionRunning(cwd, env, agy)
}
