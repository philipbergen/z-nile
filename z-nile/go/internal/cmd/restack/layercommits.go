package restack

import (
	"fmt"
	"sort"
	"strings"

	"znile/internal/cmd/stateutil"
)

// LayerCommit holds one commit's subject and normalized patch key for restack verification.
type LayerCommit struct {
	Subject string
	Change  string
}

func diffGitPath(header string) string {
	rest, ok := strings.CutPrefix(header, "diff --git ")
	if !ok {
		return ""
	}
	if strings.HasPrefix(rest, "a/") {
		if idx := strings.LastIndex(rest, " b/"); idx >= 2 {
			aPath := rest[2:idx]
			bPath := rest[idx+3:]
			if aPath == bPath {
				return aPath
			}
			return bPath
		}
	}
	return ""
}

func isDiffHeaderLine(line string) bool {
	return strings.HasPrefix(line, "diff --git ") ||
		strings.HasPrefix(line, "index ") ||
		strings.HasPrefix(line, "--- ") ||
		strings.HasPrefix(line, "+++ ") ||
		strings.HasPrefix(line, "new file mode ") ||
		strings.HasPrefix(line, "deleted file mode ") ||
		strings.HasPrefix(line, "old mode ") ||
		strings.HasPrefix(line, "new mode ") ||
		strings.HasPrefix(line, "copy from ") ||
		strings.HasPrefix(line, "copy to ") ||
		strings.HasPrefix(line, "rename from ") ||
		strings.HasPrefix(line, "rename to ") ||
		strings.HasPrefix(line, "similarity index ") ||
		strings.HasPrefix(line, "dissimilarity index ") ||
		strings.HasPrefix(line, "Binary files ")
}

// ChangeKey normalizes the stdout of
// `git diff-tree -p -U0 --binary --full-index --no-renames --no-commit-id -r <sha>`
// so renames, line numbers, section ordering, and blob IDs leave the key unchanged while
// preserving mode lines, binary patch content, and all hunk content lines (including
// removed Luau `--- ` comments and added `+++ ` lines).
func ChangeKey(patch, raftID string, skipProvenance bool) string {
	if patch == "" {
		return ""
	}
	var sections []string
	var cur []string
	skip := false
	inSection := false
	inHeader := false

	flush := func() {
		if !inSection || skip {
			cur = nil
			return
		}
		if len(cur) > 0 {
			sections = append(sections, strings.Join(cur, "\n"))
		}
		cur = nil
	}

	spendSuffix := ""
	if raftID != "" {
		spendSuffix = "/" + raftID + "/spend.md"
	}

	for _, line := range strings.Split(strings.TrimSuffix(patch, "\n"), "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			inSection = true
			inHeader = true
			skip = false
			if spendSuffix != "" && strings.HasSuffix(line, spendSuffix) {
				skip = true
			} else if skipProvenance {
				if p := diffGitPath(line); p != "" && stateutil.IsRecordPath(p) {
					skip = true
				}
			}
			continue
		}
		if !inSection || skip {
			continue
		}
		if inHeader {
			if strings.HasPrefix(line, "@@") || line == "GIT binary patch" || !isDiffHeaderLine(line) {
				inHeader = false
			} else {
				if strings.HasPrefix(line, "index ") || strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "+++ ") {
					continue
				}
				cur = append(cur, line)
				continue
			}
		}
		if strings.HasPrefix(line, "@@") {
			line = "@@"
		}
		cur = append(cur, line)
	}
	flush()
	if len(sections) == 0 {
		return ""
	}
	sort.Strings(sections)
	return strings.Join(sections, "\n")
}

// KeepsCommits compares a layer's commits before and after a rebase and returns "" when every
// commit matches in count, order, subject, and normalized change key.
func KeepsCommits(before, after []LayerCommit) string {
	if len(after) < len(before) {
		have := make(map[string]int, len(after))
		for _, a := range after {
			have[a.Subject]++
		}
		for _, b := range before {
			if have[b.Subject] > 0 {
				have[b.Subject]--
				continue
			}
			return fmt.Sprintf("%q is missing after the rebase (made %d commits from %d)", b.Subject, len(after), len(before))
		}
		return fmt.Sprintf("the rebase made %d commits from %d", len(after), len(before))
	}
	if len(after) > len(before) {
		return fmt.Sprintf("the rebase made %d commits from %d", len(after), len(before))
	}
	for i := range before {
		if before[i].Subject != after[i].Subject {
			return fmt.Sprintf("commit %d was %q and is %q after the rebase", i+1, before[i].Subject, after[i].Subject)
		}
		if before[i].Change != after[i].Change {
			if before[i].Change != "" && after[i].Change == "" {
				return fmt.Sprintf("%q is empty on the new base (its change is already there)", before[i].Subject)
			}
			return fmt.Sprintf("%q changes something else after the rebase", before[i].Subject)
		}
	}
	return ""
}
