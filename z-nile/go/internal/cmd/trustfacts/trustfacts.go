// Package trustfacts reads what the trust streaks count from an item's folder (its risk, guesses.md and the rulings of
// approval.md and rework.md) into internal/trust's plain values. It decides nothing: every rule is trust's.
package trustfacts

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/query"
	"znile/internal/cmd/rulings"
	"znile/internal/fsx"
	"znile/internal/store"
	"znile/internal/trust"
)

// Covered says how many guesses (G1..k) an approval row approved: the k whose version of guessesText (its header and first k
// guesses; guesses.md is append-only) hashes, as ./zn approve hashes the guesses part, to hash. An empty hash (a row with no
// guesses part) approved none; a hash no version matches gives -1.
func Covered(guessesText, hash string) int {
	if hash == "" {
		return 0
	}
	if guessesText == "" {
		return -1
	}
	lines := strings.Split(strings.TrimRight(query.NormalizeContractText(guessesText), "\n"), "\n")
	for k := len(lines) - 1; k >= 0; k-- {
		if fsx.SHA256Bytes([]byte(query.NormalizeContractText(strings.Join(lines[:k+1], "\n")))) == hash {
			count := 0
			for _, ln := range lines[:k+1] {
				if strings.HasPrefix(ln, "- G") {
					count++
				}
			}
			return count
		}
	}
	return -1
}

// Ticket reads the issue item's folder under root. It is false, with no error, when the folder holds no ruling. A guesses.md that
// does not parse marks the ticket GuessesUnread; an approval.md or rework.md that does not parse is an error naming it.
func Ticket(root string, item store.Item) (trust.Ticket, bool, error) {
	dir := filepath.Join(root, filepath.FromSlash(item.Dir))
	rs, err := rulings.LoadFiles(dir, rulings.TrustFiles)
	if err != nil {
		return trust.Ticket{}, false, err
	}
	if len(rs) == 0 {
		return trust.Ticket{}, false, nil
	}
	t := trust.Ticket{ID: item.ID}
	doc, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(item.Doc)))
	if err != nil {
		return trust.Ticket{}, false, fmt.Errorf("%s: %w", item.ID, err)
	}
	t.Risk = cli.LenientFront(query.NormalizeContractText(string(doc)))["risk"]
	guessesText := ""
	raw, err := os.ReadFile(filepath.Join(dir, query.GuessesFile))
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return trust.Ticket{}, false, err
	default:
		gs, perr := query.ParseGuesses(string(raw))
		if perr != nil {
			t.GuessesUnread = true
			break
		}
		guessesText = string(raw)
		for i, g := range gs {
			t.Guesses = append(t.Guesses, trust.Guess{N: i + 1, Step: g.Step, Open: g.Open})
		}
	}
	for _, r := range rs {
		switch r.Kind {
		case rulings.Approval:
			covers := 0
			if !t.GuessesUnread {
				covers = Covered(guessesText, r.GuessesHash)
			}
			t.Approvals = append(t.Approvals, trust.Approval{At: r.At, File: r.File, Row: r.Row, Covers: covers})
		case rulings.Change, rulings.Rework:
			t.Changes = append(t.Changes, trust.Change{At: r.At, File: r.File, Row: r.Row, Guess: r.Guess})
		}
	}
	return t, true, nil
}

// Collect reads every issue among items, in their order, keeping those with at least one ruling.
func Collect(root string, items []store.Item) ([]trust.Ticket, error) {
	var out []trust.Ticket
	for _, it := range items {
		if it.Kind != store.KindIssue {
			continue
		}
		t, ok, err := Ticket(root, it)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, t)
		}
	}
	return out, nil
}
