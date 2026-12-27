package trackerfmt

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	designReviewThreeRe  = regexp.MustCompile(`^design-review-([0-9]{3})\.md$`)
	hex12OnlyRe          = regexp.MustCompile(`^[0-9a-f]{12}$`)
	defectClosureLineRe  = regexp.MustCompile(`(?i)^\s*(?:[-*+]\s+)?(?:\*\*)?(?:change:\s*)?(?:no code change|close without code change)(?:[^a-z0-9]|$)`)
	htmlCommentBlockRe   = regexp.MustCompile(`(?s)<!--.*?-->`)
	designFrontTypeRe    = regexp.MustCompile(`(?m)^type:[ \t]*([^\n\r]*)$`)
	designFrontRiskRe    = regexp.MustCompile(`(?m)^risk:[ \t]*([^\n\r]*)$`)
	designFrontIDRe      = regexp.MustCompile(`(?m)^id:[ \t]*([^\n\r]*)$`)
	designHeadingLevelRe = regexp.MustCompile(`^(#+)[ \t]+(.*?)[ \t]*$`)
)

func hasAnyPrefix(line string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}

// StripFrontLines returns text with frontmatter lines starting with any of prefixes removed.
// Only the first frontmatter block (delimited by --- lines) is filtered.
func StripFrontLines(text string, prefixes ...string) string {
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	inFront := false
	seen := 0
	for _, line := range lines {
		if line == "---" && seen < 2 {
			seen++
			inFront = seen == 1
			kept = append(kept, line)
		} else if inFront && hasAnyPrefix(line, prefixes) {
			continue
		} else {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// RecordPaths returns the sorted relative paths covered by a design review round.
// When specsOnly is true, only check.sh and acceptance/** are returned.
func RecordPaths(id string, files map[string]string, specsOnly bool) []string {
	out := make([]string, 0, len(files))
	for rel := range files {
		if specsOnly {
			if rel == "check.sh" || strings.HasPrefix(rel, "acceptance/") {
				out = append(out, rel)
			}
			continue
		}
		if rel == id+".md" ||
			rel == "check.sh" ||
			strings.HasPrefix(rel, "acceptance/") ||
			strings.HasPrefix(rel, "experiments/") {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

// DesignRecord computes the first 12 lowercase hex digits of SHA-256 over RecordPaths(id, files, false),
// with <id>.md stripped of status:, raft:, and design: frontmatter lines.
func DesignRecord(id string, files map[string]string) string {
	rels := RecordPaths(id, files, false)
	parts := make([]string, 0, len(rels))
	for _, rel := range rels {
		text := files[rel]
		if rel == id+".md" {
			text = StripFrontLines(text, "status:", "raft:", "design:")
		}
		parts = append(parts, fmt.Sprintf("%s\x00%d\x00%s", rel, len(text), text))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:12]
}

// RoundLines is the one reader of a design review round's column-0 "Verdict: " and "Design record: " lines.
func RoundLines(text string) (verdict, record, problem string) {
	seenVerdict := false
	seenRecord := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if v, ok := strings.CutPrefix(line, "Verdict: "); ok {
			if seenVerdict {
				return "", "", `has two "Verdict:" lines: a round is written once (zz-review)`
			}
			seenVerdict = true
			verdict = strings.TrimSpace(v)
		} else if r, ok := strings.CutPrefix(line, "Design record: "); ok {
			if seenRecord {
				return "", "", `has two "Design record:" lines: a round is written once (zz-review)`
			}
			seenRecord = true
			val := strings.TrimSpace(r)
			if !hex12OnlyRe.MatchString(val) {
				return "", "", `has a "Design record:" line with extra text or an invalid hash (expected 12 lowercase hex digits)`
			}
			record = val
		}
	}
	return verdict, record, ""
}

// LatestDesignReview returns the highest-numbered top-level design-review-NNN.md in files.
func LatestDesignReview(files map[string]string) (name, text string, ok bool) {
	best := -1
	for rel, content := range files {
		if strings.Contains(rel, "/") {
			continue
		}
		m := designReviewThreeRe.FindStringSubmatch(rel)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		if n > best {
			best = n
			name = rel
			text = content
			ok = true
		}
	}
	return name, text, ok
}

func frontMatterBlock(doc string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(doc, "\r\n", "\n"), "\r", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return ""
	}
	rest := norm[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func frontValue(front string, re *regexp.Regexp) string {
	if m := re.FindStringSubmatch(front); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func designSectionBody(doc string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(doc, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(norm, "\n")
	inDesign := false
	fenced := false
	var out []string
	for _, line := range lines {
		trim := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if m := designHeadingLevelRe.FindStringSubmatch(line); m != nil && len(m[1]) == 2 {
			title := strings.ToLower(strings.TrimSpace(m[2]))
			if title == "design" {
				inDesign = true
				continue
			}
			if inDesign {
				break
			}
		}
		if inDesign {
			out = append(out, line)
		}
	}
	return htmlCommentBlockRe.ReplaceAllString(strings.Join(out, "\n"), "")
}

// IsDefectClosure reports whether doc is a defect issue whose ## Design declares no code change.
func IsDefectClosure(doc string) bool {
	front := frontMatterBlock(doc)
	typ := strings.ToLower(frontValue(front, designFrontTypeRe))
	id := frontValue(front, designFrontIDRe)
	isDefect := typ == "defect" || (typ == "" && strings.HasPrefix(id, "d"))
	if !isDefect {
		return false
	}
	body := designSectionBody(doc)
	for _, line := range strings.Split(body, "\n") {
		if defectClosureLineRe.MatchString(line) {
			return true
		}
	}
	return false
}

// DesignReviewRequired reports whether doc requires a design review under current policy:
// defect closures (no code change) and risk: risky issues.
func DesignReviewRequired(doc string) bool {
	if IsDefectClosure(doc) {
		return true
	}
	risk := strings.ToLower(frontValue(frontMatterBlock(doc), designFrontRiskRe))
	return risk == "risky"
}

// HasAnyDesignRecordQuote reports whether any top-level design-review-NNN.md in files contains a column-0 "Design record: " line.
func HasAnyDesignRecordQuote(files map[string]string) bool {
	for rel, content := range files {
		if strings.Contains(rel, "/") || !designReviewThreeRe.MatchString(rel) {
			continue
		}
		for _, raw := range strings.Split(content, "\n") {
			if strings.HasPrefix(strings.TrimSuffix(raw, "\r"), "Design record: ") {
				return true
			}
		}
	}
	return false
}

func validateLatestRound(name, text, record string) string {
	verdict, quoted, problem := RoundLines(text)
	if problem != "" {
		return name + " " + problem
	}
	if verdict == "changes" {
		return fmt.Sprintf(`%s says "Verdict: changes": the final round must approve; edit the design and run the next round (z-design step 5.4)`, name)
	}
	if verdict != verdictPassWord {
		return fmt.Sprintf(`%s has no "Verdict: approve" or "Verdict: changes" line (zz-review's format)`, name)
	}
	if quoted == "" {
		return fmt.Sprintf(`%s quotes no "Design record: <hash>" line: the reviewer ends the round with the output of ./zn design-record <id>`, name)
	}
	if quoted != record {
		return fmt.Sprintf(`%s quotes Design record %s, but the design is now %s: it changed after this round, or the round quoted another checkout's design; run a design round for this issue in the worktree holding the edit and land it with it (for a rafted member: unfold it with the edit and round, land, then fold it again: z-raft 2)`, name, quoted, record)
	}
	return ""
}

// DesignReviewProblem enforces the current review policy (c0435, c0458, c0666):
// defect closures and risk: risky issues require an approving hash-quoted round;
// any issue that actually has a design review must end on an approving hash-quoted round;
// non-closure easy/normal issues with no design review pass.
func DesignReviewProblem(files map[string]string, doc, record string) string {
	name, text, hasRound := LatestDesignReview(files)
	if !hasRound {
		if DesignReviewRequired(doc) {
			return "has no design-review-001.md: defect closures (no code change) and risk: risky issues require at least one clean design review round before prepared (z-design step 5)"
		}
		return ""
	}
	return validateLatestRound(name, text, record)
}

// PreparedReadProblem implements check-at-next-read for a prepared issue on origin/main.
// Issues with no quoted "Design record: " line in any design-review-NNN.md are exempt.
func PreparedReadProblem(files map[string]string, record string) string {
	if !HasAnyDesignRecordQuote(files) {
		return ""
	}
	name, text, hasRound := LatestDesignReview(files)
	if !hasRound {
		return ""
	}
	return validateLatestRound(name, text, record)
}

// RewriteDesignRecord replaces exact column-0 "Design record: <oldHash>" lines with newHash,
// preserving trailing \r if present.
func RewriteDesignRecord(text, oldHash, newHash string) (string, bool) {
	if oldHash == "" || newHash == "" || oldHash == newHash {
		return text, false
	}
	target := "Design record: " + oldHash
	repl := "Design record: " + newHash
	lines := strings.Split(text, "\n")
	changed := false
	for i, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if line == target {
			if strings.HasSuffix(raw, "\r") {
				lines[i] = repl + "\r"
			} else {
				lines[i] = repl
			}
			changed = true
		}
	}
	if !changed {
		return text, false
	}
	return strings.Join(lines, "\n"), true
}
