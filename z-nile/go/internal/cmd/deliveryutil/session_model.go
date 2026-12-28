package deliveryutil

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/guardutil"
)

// ReviewTarget describes a newly added review file extracted from git status --porcelain output.
type ReviewTarget struct {
	Stem    string
	IssueID string
	Path    string
}

var (
	addedIssueReviewRe = regexp.MustCompile(`(?:^|/)issues/(?:active/)?([fdc][0-9]{4})/(review-[0-9]{3})\.md$`)
	addedReviewStemRe  = regexp.MustCompile(`(?:^|/)((?:final-)?review-\d{3})\.md$`)
)

func porcelainReviewPath(st, rest string) string {
	if st[0] == 'R' || st[0] == 'C' {
		if _, newP, isRen := strings.Cut(rest, " -> "); isRen {
			rest = newP
		}
	}
	rest = strings.TrimSpace(rest)
	if len(rest) >= 2 && rest[0] == '"' && rest[len(rest)-1] == '"' {
		if unq, err := strconv.Unquote(rest); err == nil {
			rest = unq
		}
	}
	return filepath.ToSlash(rest)
}

// AddedReviewTargets returns every newly added review file (??, A, R, or C) in git status --porcelain output.
func AddedReviewTargets(porcelain string) []ReviewTarget {
	var out []ReviewTarget
	for _, line := range strings.Split(porcelain, "\n") {
		if len(line) < 4 || line[2] != ' ' {
			continue
		}
		st := line[:2]
		if st != "??" && st[0] != 'A' && st[1] != 'A' && st[0] != 'R' && st[0] != 'C' {
			continue
		}
		path := porcelainReviewPath(st, line[3:])
		if m := addedIssueReviewRe.FindStringSubmatch(path); m != nil {
			out = append(out, ReviewTarget{Stem: m[2], IssueID: m[1], Path: path})
		} else if m := addedReviewStemRe.FindStringSubmatch(path); m != nil {
			out = append(out, ReviewTarget{Stem: m[1], IssueID: "", Path: path})
		}
	}
	return out
}

// AddedReviewTarget returns the stem and owning issue ID (if under issues/ or issues/active/) of the first newly added review file in porcelain output.
func AddedReviewTarget(porcelain string) (stem, issueID string) {
	targets := AddedReviewTargets(porcelain)
	if len(targets) == 0 {
		return "", ""
	}
	return targets[0].Stem, targets[0].IssueID
}

// AddedReview returns the stem (`final-review-NNN` or `review-NNN`) of a newly added review file in git status --porcelain output, or "".
func AddedReview(porcelain string) string {
	stem, _ := AddedReviewTarget(porcelain)
	return stem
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
