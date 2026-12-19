// Package rulings is the one reader of a tracker item's recorded rulings: the owner's decisions with their times, as ./zn metrics'
// sections read them (f0532's lead time; f0626 adds the kinds its trust streaks need here, beside Approval).
package rulings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"znile/internal/cmd/query"
)

// Kind names what a ruling decided.
type Kind string

// Approval is a row of approval.md: the owner approved the item's contract.
const Approval Kind = "approval"

// Ruling is one recorded ruling: when, in which file and which of its rows (1-based), what kind, and who gave it.
type Ruling struct {
	At   int64
	File string
	Row  int
	Kind Kind
	Who  string
}

// Parse reads the rulings in the text of the file named file, which is one of the item files Load reads.
func Parse(file, text string) ([]Ruling, error) {
	switch file {
	case query.ApprovalFile:
		rows, err := query.ParseApproval(text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out := make([]Ruling, 0, len(rows))
		for i, row := range rows {
			at, err := time.Parse("2006-01-02T15:04:05Z", row.When)
			if err != nil {
				return nil, fmt.Errorf("%s row %d: when %q is not a UTC time", file, i+1, row.When)
			}
			out = append(out, Ruling{At: at.Unix(), File: file, Row: i + 1, Kind: Approval, Who: row.Who})
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s holds no rulings this reader knows", file)
}

// Files are the item files Load reads, in order.
var Files = []string{query.ApprovalFile}

// Load reads every ruling in the item folder dir, ordered by time, then file, then row. A file that is not there holds none; one
// that does not parse is an error naming it.
func Load(dir string) ([]Ruling, error) {
	var out []Ruling
	for _, name := range Files {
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
