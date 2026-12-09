package stateutil

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/frontmatter"
	"znile/internal/store"
)

// GuessedBullet records one unruled Guessed line parsed under "## Open to the human".
type GuessedBullet = query.GuessedBullet

var (
	ideaKeyNLRe       = regexp.MustCompile(`\nidea:\s*([A-Za-z0-9-]+)`)
	ideaKeyStartRe    = regexp.MustCompile(`^idea:\s*([A-Za-z0-9-]+)`)
	htmlCommentRe     = regexp.MustCompile(`(?s)<!--.*?-->`)
	designReviewNumRe = regexp.MustCompile(`^design-review-(\d+)\.md$`)
)

// OpenPending returns bullet IDs under "## Open to the human" that have no Ruled (user, YYYY-MM-DD): line.
func OpenPending(doc string) []string {
	return query.OpenPending(doc)
}

// OpenGuessed returns Guessed lines attached to unruled bullets under "## Open to the human".
func OpenGuessed(doc string) []GuessedBullet {
	return query.OpenGuessed(doc)
}

// OpenGuessedWords returns the raw words after the colon of bullet id's Guessed line.
func OpenGuessedWords(doc, id string) string {
	return query.OpenGuessedWords(doc, id)
}

// OpenWaiting returns bullet IDs under "## Open to the human" that have neither a Ruled nor a Guessed line.
func OpenWaiting(doc string) []string {
	return query.OpenWaiting(doc)
}

// OpenProblem returns a refusal when review/refute has a finding needing the human that is missing or waiting in doc.
func OpenProblem(review, refute, doc, reviewName string) string {
	return query.OpenProblem(review, refute, doc, reviewName)
}

// IdeaDesignRefusal enforces idea.luau:designRefusal before z-design may start on a ticket with an idea: key.
func IdeaDesignRefusal(doc, review string, hasReview bool, id string) string {
	key := ""
	if m := ideaKeyNLRe.FindStringSubmatch(doc); m != nil {
		key = m[1]
	} else if strings.HasPrefix(doc, "idea:") {
		if m := ideaKeyStartRe.FindStringSubmatch(doc); m != nil {
			key = m[1]
		}
	}
	if key == "" {
		return ""
	}
	if key != "challenged" || !hasReview || strings.TrimSpace(review) == "" {
		return fmt.Sprintf("no idea-review-001.md (the idea was not challenged): ./zn idea %s", id)
	}
	pending := OpenPending(doc)
	if len(pending) > 0 {
		return fmt.Sprintf("open to the human (%s): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):", strings.Join(pending, ", "))
	}
	return ""
}

// GuessesHas reports whether guessesText parses cleanly and contains an entry with ID guessID.
func GuessesHas(guessesText string, hasText bool, guessID string) bool {
	if !hasText || guessesText == "" || guessID == "" {
		return false
	}
	list, err := query.ParseGuesses(guessesText)
	if err != nil {
		return false
	}
	for _, g := range list {
		if g.ID == guessID {
			return true
		}
	}
	return false
}

// GuessedProblem verifies every Guessed line under "## Open to the human" names an existing guess in guesses.md.
func GuessedProblem(id, doc, own string, textOf func(issueID string) (string, bool)) string {
	for _, g := range OpenGuessed(doc) {
		issue := g.Issue
		if issue == "" {
			issue = own
		}
		txt, ok := textOf(issue)
		if g.Guess == "" || !GuessesHas(txt, ok, g.Guess) {
			named := issue + " " + g.Guess
			if g.Guess == "" {
				named = OpenGuessedWords(doc, g.ID)
			}
			return fmt.Sprintf("%s: %s's Guessed line names %s, which is not in %s's guesses.md", id, g.ID, named, issue)
		}
	}
	return ""
}

// GuessedGap checks GuessedProblem for item against on-disk guesses.md files (matching guesscheck.guessedGap).
func GuessedGap(dir string, tracker *store.Tracker, item store.Item) (string, error) {
	rawDoc, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc)))
	if err != nil {
		return "", EngineErr(err)
	}
	own := item.ID
	if item.Kind == store.KindRaft {
		members, merr := tracker.Members(item.ID)
		if merr != nil {
			return "", EngineErr(merr)
		}
		om := make([]query.OrderMember, 0, len(members))
		for _, m := range members {
			fm, ferr := tracker.ReadFront(m.Doc)
			if ferr != nil {
				return "", EngineErr(ferr)
			}
			deps, _ := fm.Get("depends_on")
			om = append(om, query.OrderMember{ID: m.ID, DependsOn: frontmatter.IDList(deps)})
		}
		orderSec := guardutil.ExtractSection(string(rawDoc), "Order & dependencies")
		if strings.HasPrefix(orderSec, "(no ## ") {
			orderSec = ""
		}
		ordered, oerr := query.OrderMembers(item.ID, orderSec, om)
		if oerr != nil {
			return "", EngineErr(oerr)
		}
		if len(ordered) > 0 {
			own = ordered[0]
		} else {
			own = ""
		}
	}
	return GuessedProblem(item.ID, string(rawDoc), own, func(issueID string) (string, bool) {
		if !store.IsIssueID(issueID) {
			return "", false
		}
		found, ferr := tracker.Find(issueID)
		if ferr != nil || found == nil {
			return "", false
		}
		p := filepath.Join(dir, filepath.FromSlash(found.Dir), query.GuessesFile)
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return "", false
		}
		return string(b), true
	}), nil
}

// DesignOpen checks the latest design-review-NNN.md in item's folder for any open-to-the-human findings.
func DesignOpen(dir string, item store.Item) (string, error) {
	absDir := filepath.Join(dir, filepath.FromSlash(item.Dir))
	if !guardutil.IsDir(absDir) {
		return "", nil
	}
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return "", EngineErr(err)
	}
	best := 0
	for _, e := range entries {
		if m := designReviewNumRe.FindStringSubmatch(e.Name()); m != nil {
			if n, perr := strconv.Atoi(m[1]); perr == nil && n > best {
				best = n
			}
		}
	}
	if best == 0 {
		return "", nil
	}
	num := fmt.Sprintf("%03d", best)
	reviewName := fmt.Sprintf("design-review-%s.md", num)
	reviewBytes, err := os.ReadFile(filepath.Join(absDir, reviewName))
	if err != nil {
		return "", EngineErr(err)
	}
	refute := ""
	if rb, rerr := os.ReadFile(filepath.Join(absDir, fmt.Sprintf("design-refute-%s.md", num))); rerr == nil {
		refute = string(rb)
	}
	docBytes, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc)))
	if err != nil {
		return "", EngineErr(err)
	}
	return OpenProblem(string(reviewBytes), refute, string(docBytes), reviewName), nil
}

// SectionWritten reports whether "## <heading>" in text holds non-whitespace content outside HTML comments.
func SectionWritten(text, heading string) bool {
	hay := text + "\n## "
	needle := "\n## " + heading + "\n"
	idx := strings.Index(hay, needle)
	if idx < 0 {
		return false
	}
	rest := hay[idx+len(needle):]
	end := strings.Index(rest, "\n## ")
	if end < 0 {
		return false
	}
	body := htmlCommentRe.ReplaceAllString(rest[:end], "")
	return strings.TrimSpace(body) != ""
}
