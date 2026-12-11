package spendutil

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// PendingRow represents one unrecorded dispatcher spend row stored in state.json.
type PendingRow struct {
	ID      string  `json:"id"`
	Phase   string  `json:"phase"`
	Tokens  int64   `json:"tokens"`
	Minutes float64 `json:"minutes"`
	Model   string  `json:"model"`
	Note    string  `json:"note"`
}

// DispatchHomeAt returns the dispatcher's .cache/dispatch state folder under mainRoot.
func DispatchHomeAt(mainRoot string) string {
	return filepath.Join(mainRoot, ".cache", "dispatch")
}

// PendingLine formats one pending dispatcher spend row matching dispatcher.luau:pendingLine.
func PendingLine(row PendingRow) string {
	mins := strconv.FormatFloat(row.Minutes, 'f', -1, 64)
	return fmt.Sprintf(`%s %s %d tokens, %s min, %s, note "%s"`, row.ID, row.Phase, row.Tokens, mins, row.Model, row.Note)
}

type dispatchStateDoc struct {
	Pending []PendingRow `json:"pending"`
}

func isPlainDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink == 0 && info.IsDir()
}

func walkPendingStates(dir string, top bool, visit func(dir string, pending []PendingRow)) {
	if !isPlainDir(dir) {
		return
	}
	statePath := filepath.Join(dir, "state.json")
	if info, err := os.Lstat(statePath); err == nil && info.Mode()&os.ModeSymlink == 0 && info.Mode().IsRegular() {
		if raw, rerr := os.ReadFile(statePath); rerr == nil {
			var doc dispatchStateDoc
			if json.Unmarshal(raw, &doc) == nil && len(doc.Pending) > 0 {
				visit(dir, doc.Pending)
			}
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if name == "gh" || name == "broker" || (top && strings.HasPrefix(name, "judge")) {
			continue
		}
		child := filepath.Join(dir, name)
		if isPlainDir(child) {
			walkPendingStates(child, false, visit)
		}
	}
}

// PendingReport collects sorted unrecorded dispatcher spend lines under home (filtered to filterID when non-empty).
func PendingReport(home string, filterID string) []string {
	lines := make([]string, 0)
	walkPendingStates(home, true, func(dir string, pending []PendingRow) {
		shownDir := filepath.ToSlash(dir)
		for _, row := range pending {
			if filterID == "" || row.ID == filterID {
				lines = append(lines, fmt.Sprintf("unrecorded spend: %s [%s/state.json]", PendingLine(row), shownDir))
			}
		}
	})
	sort.Strings(lines)
	return lines
}
