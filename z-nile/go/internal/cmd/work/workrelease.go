package work

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/store"
)

func (c *command) release() error {
	if len(c.pos) != 2 || c.pos[1] == "" || !c.allowOnly("--back") {
		return stateutil.CLIFail("usage: zn work release <unit> [--back]")
	}
	unit := c.pos[1]
	outcome := "done"
	if c.has("--back") {
		outcome = "back"
	}

	wt := c.findUnitWorktree(unit)
	if wt != "" {
		statusOut, _, sCode, sErr := cli.GitRun(c.ctx, wt, c.env.Environ, "status", "--porcelain", "--untracked-files=normal")
		if sErr != nil || sCode != 0 {
			return stateutil.CLIFailf("work release %s: cannot check git status in %s", unit, wt)
		}
		if trimmed := strings.TrimSpace(statusOut); trimmed != "" {
			var files []string
			for _, line := range strings.Split(statusOut, "\n") {
				if len(line) > 3 {
					files = append(files, strings.TrimSpace(line[3:]))
				} else if strings.TrimSpace(line) != "" {
					files = append(files, strings.TrimSpace(line))
				}
			}
			return stateutil.CLIFailf("work release %s: worktree %s has dirty/untracked files: %s", unit, wt, strings.Join(files, ", "))
		}
		if ahead, refDesc := c.unpushedCount(wt); ahead > 0 {
			return stateutil.CLIFailf("work release %s: worktree %s has %d unpushed commit(s) (%s)", unit, wt, ahead, refDesc)
		}
	}

	w := newWorker(c.ctx, c.env)
	if w.live.binary() == "" {
		c.print(fmt.Sprintf("released %s (%s)", unit, outcome))
		return nil
	}

	workerID := guardutil.AssignedWorker(c.env.Environ)
	var otherHolder string
	heldByUs := false
	if workerID == "" {
		cliName, pid, _ := guardutil.WorkerIdentity(c.env.Environ)
		ownPrefix := ""
		if pid > 0 && cliName != "" {
			ownPrefix = fmt.Sprintf("%s-%d@", cliName, pid)
		}
		if ownPrefix != "" {
			code, reply := w.live.call(c.ctx, "workers")
			if code == 0 {
				if workers, ok := reply["workers"].([]any); ok {
					for _, raw := range workers {
						wm, _ := raw.(map[string]any)
						wid, _ := wm["id"].(string)
						if strings.HasPrefix(wid, ownPrefix) {
							workerID = wid
							break
						}
					}
				}
			}
		}
		if code, reply := w.live.call(c.ctx, "claims"); code == 0 {
			if claims, ok := reply["claims"].([]any); ok {
				for _, raw := range claims {
					cm, _ := raw.(map[string]any)
					cu, _ := cm["unit"].(string)
					cw, _ := cm["worker"].(string)
					if cu != unit || cw == "" {
						continue
					}
					if ownPrefix != "" && strings.HasPrefix(cw, ownPrefix) {
						workerID = cw
						heldByUs = true
						otherHolder = ""
						break
					}
					otherHolder = cw
				}
			}
		}
	}
	if otherHolder != "" && !heldByUs {
		return stateutil.CLIFailf("work release %s: held by another worker %s", unit, otherHolder)
	}
	if workerID == "" {
		c.print(fmt.Sprintf("released %s (%s)", unit, outcome))
		return nil
	}
	code, reply := w.live.call(c.ctx, "release", "--worker", workerID, "--unit", unit, "--outcome", outcome)
	if code == 1 {
		why, _ := reply["why"].(string)
		if why == "" {
			why, _ = reply["refused"].(string)
		}
		if why == "" {
			why = "release refused by live daemon"
		}
		return stateutil.CLIFailf("work release %s: %s", unit, why)
	}
	c.print(fmt.Sprintf("released %s (%s)", unit, outcome))
	return nil
}

func (c *command) findUnitWorktree(unit string) string {
	matchesBranch := func(branch string) bool {
		if branch == "" {
			return false
		}
		if l, ok := guardutil.ParseLayer(branch); ok && l.Raft == unit {
			return true
		}
		return false
	}
	slug := ""
	if store.IsIssueID(unit) {
		if tr, err := store.OpenTracker(c.env.RepoRoot); err == nil {
			if it, ferr := tr.Find(unit); ferr == nil && it != nil {
				slug = it.Slug
			}
		}
	}
	matchesDir := func(dir string) bool {
		base := filepath.Base(dir)
		if base == unit {
			return true
		}
		if slug != "" && base == "prep-"+slug {
			return true
		}
		return false
	}

	if brOut, _, brCode, brErr := cli.GitRun(c.ctx, c.env.RepoRoot, c.env.Environ, "branch", "--show-current"); brErr == nil && brCode == 0 {
		br := strings.TrimSpace(brOut)
		if matchesBranch(br) || (slug != "" && br == "prep-"+slug) {
			return c.env.RepoRoot
		}
	}

	out, _, code, err := cli.GitRun(c.ctx, c.env.RepoRoot, c.env.Environ, "worktree", "list", "--porcelain")
	if err != nil || code != 0 {
		return ""
	}
	var curPath, curBranch string
	check := func() string {
		if curPath == "" {
			return ""
		}
		if matchesBranch(curBranch) || (slug != "" && curBranch == "prep-"+slug) || matchesDir(curPath) {
			return curPath
		}
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			if found := check(); found != "" {
				return found
			}
			curPath = strings.TrimPrefix(line, "worktree ")
			curBranch = ""
		case strings.HasPrefix(line, "branch "):
			curBranch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case line == "":
			if found := check(); found != "" {
				return found
			}
			curPath = ""
			curBranch = ""
		}
	}
	return check()
}

func (c *command) unpushedCount(wt string) (int, string) {
	if out, _, code, err := cli.GitRun(c.ctx, wt, c.env.Environ, "rev-list", "--count", "@{u}..HEAD"); err == nil && code == 0 {
		n, _ := strconv.Atoi(strings.TrimSpace(out))
		return n, "@{u}..HEAD"
	}
	brOut, _, brCode, brErr := cli.GitRun(c.ctx, wt, c.env.Environ, "branch", "--show-current")
	branch := ""
	if brErr == nil && brCode == 0 {
		branch = strings.TrimSpace(brOut)
	}
	if branch != "" {
		ref := "origin/" + branch
		if out, _, code, err := cli.GitRun(c.ctx, wt, c.env.Environ, "rev-list", "--count", ref+"..HEAD"); err == nil && code == 0 {
			n, _ := strconv.Atoi(strings.TrimSpace(out))
			return n, ref + "..HEAD"
		}
	}
	if _, _, mCode, mErr := cli.GitRun(c.ctx, wt, c.env.Environ, "rev-parse", "--verify", "--quiet", "origin/main"); mErr == nil && mCode == 0 {
		if out, _, code, err := cli.GitRun(c.ctx, wt, c.env.Environ, "rev-list", "--count", "origin/main..HEAD"); err == nil && code == 0 {
			n, _ := strconv.Atoi(strings.TrimSpace(out))
			if n > 0 {
				return n, "origin/main..HEAD"
			}
		}
	}
	return 0, ""
}
