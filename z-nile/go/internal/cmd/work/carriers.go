package work

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
)

// prLimit bounds the one question to GitHub about a claim's branch.
const prLimit = 5 * time.Second

var carrierRe = regexp.MustCompile(`^([^\t]+)\t([^\t]+)\t(\d+)$`)

func carriersPath(mainRoot string) string {
	return filepath.Join(mainRoot, ".cache", "work", "carriers.tsv")
}

// carrierRows returns the file's lines by item; a line that is not one is left out.
func carrierRows(mainRoot string) (map[string][]string, error) {
	rows := make(map[string][]string)
	raw, err := os.ReadFile(carriersPath(mainRoot))
	if os.IsNotExist(err) {
		return rows, nil
	} else if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if m := carrierRe.FindStringSubmatch(line); m != nil {
			rows[m[1]] = m
		}
	}
	return rows, nil
}

// Carriers returns who last asked `work next` for each item of the main checkout, and how long ago.
func Carriers(mainRoot string) (map[string]Carrier, error) {
	if mainRoot == "" {
		return nil, nil
	}
	rows, err := carrierRows(mainRoot)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	out := make(map[string]Carrier, len(rows))
	for id, m := range rows {
		when, err := strconv.ParseInt(m[3], 10, 64)
		if err != nil {
			continue
		}
		out[id] = Carrier{Session: m[2], Age: int(now - when)}
	}
	return out, nil
}

// carry records that session carries the item now or, with carries false, that it lets it go. Another session's row stays: a worker told
// to wait must not erase the holder's.
func carry(mainRoot, id, session string, carries bool) error {
	if mainRoot == "" {
		return nil
	}
	rows, err := carrierRows(mainRoot)
	if err != nil {
		return err
	}
	if carries {
		rows[id] = []string{id + "\t" + session + "\t" + strconv.FormatInt(time.Now().Unix(), 10)}
	} else {
		if m := rows[id]; m == nil || m[2] != session {
			return nil
		}
		delete(rows, id)
	}
	var text strings.Builder
	for _, key := range sortedKeys(rows) {
		text.WriteString(rows[key][0] + "\n")
	}
	path := carriersPath(mainRoot)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsx.ReplaceFile(path, []byte(text.String()), 0o644)
}

// rememberedRaft returns the worktree of this checkout that remembers a preparing raft's very claim, and its branch's pull request; nil
// when none does.
func (r *reader) rememberedRaft(raft RaftFact) *ClaimFact {
	if r.mainRoot == "" || raft.Stamp == "" {
		return nil
	}
	dirs := []string{r.mainRoot}
	if entries, err := os.ReadDir(filepath.Join(r.mainRoot, ".worktree")); err == nil {
		for _, e := range entries {
			dirs = append(dirs, filepath.Join(r.mainRoot, ".worktree", e.Name()))
		}
	}
	slices.Sort(dirs)
	for _, dir := range dirs {
		if stateutil.RememberedClaim(dir, raft.ID) != raft.Stamp {
			continue
		}
		out, _, _, _ := cli.GitRun(r.ctx, dir, r.env.Environ, "branch", "--show-current")
		claim := &ClaimFact{Worktree: "the main checkout"}
		if rel, err := filepath.Rel(r.mainRoot, dir); err == nil && rel != "." {
			claim.Worktree = filepath.ToSlash(rel)
		}
		claim.PR, claim.Number = r.pullRequest(strings.TrimSpace(out))
		return claim
	}
	return nil
}

// pullRequest returns the state of a branch's pull request (open, merged, closed or none) and its number. A question GitHub does not
// answer in time is none.
func (r *reader) pullRequest(branch string) (state string, number int) {
	if branch == "" {
		return "none", 0
	}
	ctx, cancel := context.WithTimeout(r.ctx, prLimit)
	defer cancel()
	cmd, err := stateutil.CommandInEnv(ctx, r.mainRoot, r.env.Environ, "gh", "pr", "list", "--state", "all", "--head", branch, "--json", "number,state", "--limit", "5")
	if err != nil {
		return "none", 0
	}
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return "none", 0
	}
	for _, state := range []string{"OPEN", "MERGED", "CLOSED"} {
		if m := regexp.MustCompile(`"number":(\d+),"state":"` + state + `"`).FindSubmatch(out); m != nil {
			number, _ = strconv.Atoi(string(m[1]))
			return strings.ToLower(state), number
		}
	}
	return "none", 0
}
