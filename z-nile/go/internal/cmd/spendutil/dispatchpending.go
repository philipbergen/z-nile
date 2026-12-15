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

// PendingRow is a spend row the dispatcher could not write yet, as its state.json keeps it.
type PendingRow struct {
	CPU     *float64 `json:"cpu,omitempty"`
	ID      string   `json:"id"`
	Members []string `json:"members,omitempty"` // a raft's row: its members as the step's own worktree held them
	Minutes float64  `json:"minutes"`
	Model   string   `json:"model"`
	Note    string   `json:"note"`
	Phase   string   `json:"phase"`
	Tokens  int64    `json:"tokens"`
	Wall    *float64 `json:"wall,omitempty"`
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

// DispatchRuns returns the folders under home that hold a run's state.json: each item's and the nested runs of its steps. A link is never
// entered, because a step can plant one in its own folder, and a gate judgement's scratch tree is no run.
func DispatchRuns(home string) []string {
	var out []string
	var walk func(dir string)
	walk = func(dir string) {
		if !isPlainDir(dir) {
			return
		}
		if info, err := os.Lstat(filepath.Join(dir, "state.json")); err == nil && info.Mode().IsRegular() {
			out = append(out, dir)
		}
		entries, _ := os.ReadDir(dir) // a folder that vanishes while it is read holds no run
		for _, e := range entries {
			if name := e.Name(); name != "gh" && name != "broker" && !(dir == home && strings.HasPrefix(name, "judge")) {
				walk(filepath.Join(dir, name))
			}
		}
	}
	walk(home)
	return out
}

// PendingLines returns one sorted line for each unwritten spend row under home, of filterID only when it is given. fate says what becomes of
// a row; nil leaves it out.
func PendingLines(home, filterID string, fate func(PendingRow) string) []string {
	lines := make([]string, 0)
	for _, dir := range DispatchRuns(home) {
		var doc dispatchStateDoc
		raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
		if err != nil || json.Unmarshal(raw, &doc) != nil {
			continue
		}
		for _, row := range doc.Pending {
			if filterID != "" && row.ID != filterID {
				continue
			}
			what := ""
			if fate != nil {
				what = " (" + fate(row) + ")"
			}
			lines = append(lines, fmt.Sprintf("unrecorded spend%s: %s [%s/state.json]", what, PendingLine(row), filepath.ToSlash(dir)))
		}
	}
	sort.Strings(lines)
	return lines
}

// PendingReport collects sorted unrecorded dispatcher spend lines under home (filtered to filterID when non-empty).
func PendingReport(home string, filterID string) []string { return PendingLines(home, filterID, nil) }
