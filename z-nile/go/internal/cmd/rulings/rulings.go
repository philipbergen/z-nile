// Package rulings is the one reader of a tracker item's recorded rulings: the owner's decisions with their times, as ./zn metrics'
// sections read them (f0532's lead time reads approval.md; f0626's trust streaks also read rework.md's change rulings).
package rulings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
)

// Kind names what a ruling decided.
type Kind string

// Approval is a row of approval.md: the owner approved the item's contract.
const Approval Kind = "approval"

// Change is an entry of rework.md that names a guess (`./zn rework --guess G<n>`): the owner changed that guess.
const Change Kind = "change"

// Rework is an entry of rework.md that names no guess (`--guess none`): the owner sent the whole ticket back.
const Rework Kind = "rework"

// Ruling is one recorded ruling: when, in which file and which of its rows (1-based; a rework.md entry's W number), what kind, who
// gave it (an approval's who; empty for rework.md, whose entries are the owner's), the guess a change names (G<Guess>, 0
// otherwise), a rework entry's stage, and an approval row's guesses part hash (empty when the row has none).
type Ruling struct {
	At          int64
	File        string
	Row         int
	Kind        Kind
	Who         string
	Guess       int
	Stage       string
	GuessesHash string
}

func utc(file string, row int, when string) (int64, error) {
	at, err := time.Parse("2006-01-02T15:04:05Z", when)
	if err != nil {
		return 0, fmt.Errorf("%s row %d: when %q is not a UTC time", file, row, when)
	}
	return at.Unix(), nil
}

// Parse reads the rulings in the text of the file named file, approval.md or rework.md, in the file's order.
func Parse(file, text string) ([]Ruling, error) {
	switch file {
	case query.ApprovalFile:
		rows, err := query.ParseApproval(text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out := make([]Ruling, 0, len(rows))
		for i, row := range rows {
			at, err := utc(file, i+1, row.When)
			if err != nil {
				return nil, err
			}
			out = append(out, Ruling{At: at, File: file, Row: i + 1, Kind: Approval, Who: row.Who, GuessesHash: row.Parts["guesses"]})
		}
		return out, nil
	case guardutil.ReworkFile:
		entries, err := guardutil.ParseRework(text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out := make([]Ruling, 0, len(entries))
		for _, e := range entries {
			at, err := utc(file, e.N, e.When)
			if err != nil {
				return nil, err
			}
			r := Ruling{At: at, File: file, Row: e.N, Kind: Rework, Stage: e.Stage}
			if n, ok := strings.CutPrefix(e.Guess, "G"); ok {
				g, err := strconv.Atoi(n)
				if err != nil || g < 1 {
					return nil, fmt.Errorf("%s W%d: guess %q is not G<n>", file, e.N, e.Guess)
				}
				r.Kind, r.Guess = Change, g
			}
			out = append(out, r)
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s holds no rulings this reader knows", file)
}

// Files are the item files Load reads: approval.md only (f0532's lead time reads approvals; its acceptance pins this list).
var Files = []string{query.ApprovalFile}

// TrustFiles are the item files the trust streaks read: the approvals and the rework records.
var TrustFiles = []string{query.ApprovalFile, guardutil.ReworkFile}

// Load reads every ruling of Files in the item folder dir, as LoadFiles does.
func Load(dir string) ([]Ruling, error) { return LoadFiles(dir, Files) }

// LoadFiles reads every ruling in the named files of the item folder dir, ordered by time, then file, then row. A file that is not
// there holds none; one that does not parse is an error naming the folder and the file.
func LoadFiles(dir string, files []string) ([]Ruling, error) {
	var out []Ruling
	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		got, err := Parse(name, string(raw))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", dir, err)
		}
		out = append(out, got...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.At != b.At {
			return a.At < b.At
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Row < b.Row
	})
	return out, nil
}
