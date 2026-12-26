// Package run implements the native Go bounded runner command matching bounded.pl, cpu.sh, and measure.pl.
package run

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// BufferRow holds the fields of one record appended to .cache/measure.tsv (14 cols unset, 15 cols with work_profile).
type BufferRow struct {
	MS          int64
	Kind        string
	Phase       string
	Subject     string
	WallSec     float64
	CPUSec      float64
	ID          string
	Branch      string
	Head        string
	WorkProfile string
}

func sanitizeField(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\t', '\r', '\n':
			return ' '
		default:
			return r
		}
	}, s)
}

// FormatBufferRow formats a BufferRow as a 14-column TSV line (15 columns when WorkProfile is non-empty).
func FormatBufferRow(r BufferRow) string {
	wall := r.WallSec
	if wall < 0 {
		wall = 0
	}
	cpu := r.CPUSec
	if cpu < 0 {
		cpu = 0
	}
	branch := r.Branch
	if branch == "HEAD" {
		branch = ""
	}
	testCol := ""
	if r.Phase == "test" {
		testCol = fmt.Sprintf("%.3f", wall)
	}
	cols := []string{
		strconv.FormatInt(r.MS, 10),
		sanitizeField(r.Kind),
		sanitizeField(r.Phase),
		sanitizeField(r.Subject),
		fmt.Sprintf("%.3f", wall),
		fmt.Sprintf("%.3f", cpu),
		"",
		testCol,
		"",
		"",
		"tokens,ai",
		sanitizeField(r.ID),
		sanitizeField(branch),
		sanitizeField(r.Head),
	}
	if r.WorkProfile != "" {
		cols = append(cols, sanitizeField(r.WorkProfile))
	}
	return strings.Join(cols, "\t")
}

// AppendBuffer appends one formatted BufferRow line to <root>/.cache/measure.tsv without following symlinks.
func AppendBuffer(root string, row BufferRow) error {
	if root == "" {
		return errors.New("measure: repository root is empty")
	}
	cacheDir := filepath.Join(root, ".cache")
	info, err := os.Lstat(cacheDir)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("measure: %s is not a plain directory; refusing", cacheDir)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		if mkErr := os.Mkdir(cacheDir, 0o755); mkErr != nil {
			info2, err2 := os.Lstat(cacheDir)
			if err2 != nil || info2.Mode()&os.ModeSymlink != 0 || !info2.IsDir() {
				return fmt.Errorf("measure: cannot create %s: %w", cacheDir, mkErr)
			}
		}
	} else {
		return fmt.Errorf("measure: lstat %s: %w", cacheDir, err)
	}

	path := filepath.Join(cacheDir, "measure.tsv")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return fmt.Errorf("measure: open %s: %w", path, err)
	}
	line := FormatBufferRow(row) + "\n"
	_, werr := f.WriteString(line)
	cerr := f.Close()
	if werr != nil {
		return fmt.Errorf("measure: write %s: %w", path, werr)
	}
	if cerr != nil {
		return fmt.Errorf("measure: close %s: %w", path, cerr)
	}
	return nil
}

func readFocusID(root string) string {
	data, err := os.ReadFile(filepath.Join(root, ".cache", "tracker-focus"))
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(data), "\n")
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}
