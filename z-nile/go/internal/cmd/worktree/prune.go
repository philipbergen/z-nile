package worktree

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/projects"
)

const (
	pruneUsage       = "usage: worktree-prune [--all-merged]"
	sevenDaysSeconds = int64(604800)
	ghTimeout        = 30 * time.Second
)

// NamedContext holds pre-gathered facts for one named/scratch worktree evaluated under --all-merged.
type NamedContext struct {
	Name                 string
	Path                 string
	Branch               string
	Head                 string
	IsCurrent            bool
	Clean                bool
	IsAncestorOfBase     bool
	CherryAllApplied     bool
	OriginBranchCount    *int
	UpstreamGone         bool
	MergedViaMergeCommit bool
	LandedOnBranch       bool
	OriginIsGitHub       bool
	GhOpenOk             bool
	HasOpenPR            bool
	PrState              string
	PrHeadOid            string
	LastActivity         *int64
	Now                  int64
}

// Decision is the prune action ("remove", "keep", or "skip") and human-readable reason for a named worktree.
type Decision struct {
	Action string
	Reason string
}

type prEntry struct {
	HeadRefName string `json:"headRefName"`
	HeadRefOid  string `json:"headRefOid"`
	State       string `json:"state"`
}

type reflogEntry struct {
	OID string
	Msg string
}

// IsStanding reports whether name is a standing worktree that --all-merged must never remove.
func IsStanding(name string) bool {
	return name == "watch-net" || name == "zn-dispatch" || strings.HasPrefix(name, ".approve-")
}

// IsWorkflowName reports whether name or branch belongs to a prep-*, capture-*, or raft-* workflow.
func IsWorkflowName(name, branch string) bool {
	for _, s := range []string{name, branch} {
		if strings.HasPrefix(s, "prep-") || strings.HasPrefix(s, "capture-") || strings.HasPrefix(s, "raft-") {
			return true
		}
	}
	return false
}

// DecideNamed evaluates R8 safety invariants strictly before R9 eligibility rules for one named worktree.
func DecideNamed(ctx NamedContext) Decision {
	if ctx.IsCurrent {
		return Decision{Action: "skip", Reason: "it is the current directory"}
	}
	if IsStanding(ctx.Name) {
		return Decision{Action: "keep", Reason: "standing worktree"}
	}
	if !ctx.Clean {
		return Decision{Action: "keep", Reason: "dirty working tree"}
	}
	if ctx.OriginIsGitHub && !ctx.GhOpenOk {
		return Decision{Action: "keep", Reason: "could not verify PR state"}
	}
	if ctx.Branch != "" && ctx.HasOpenPR {
		return Decision{Action: "keep", Reason: "open PR"}
	}

	prMatchesHead := ctx.Branch != "" &&
		ctx.Head != "" &&
		(ctx.PrState == "MERGED" || ctx.PrState == "CLOSED") &&
		ctx.PrHeadOid == ctx.Head
	pushed := ctx.IsAncestorOfBase ||
		ctx.CherryAllApplied ||
		(ctx.Branch != "" && ctx.OriginBranchCount != nil && *ctx.OriginBranchCount == 0) ||
		prMatchesHead
	if !pushed {
		return Decision{Action: "keep", Reason: "unpushed commits"}
	}

	if ctx.Branch != "" && IsWorkflowName(ctx.Name, ctx.Branch) {
		if ctx.OriginIsGitHub && prMatchesHead && ctx.PrState == "MERGED" {
			return Decision{Action: "remove", Reason: "merged"}
		}
		if ctx.OriginIsGitHub && prMatchesHead && ctx.PrState == "CLOSED" {
			return Decision{Action: "remove", Reason: "closed PR"}
		}
		if ctx.CherryAllApplied {
			return Decision{Action: "remove", Reason: "merged"}
		}
		if ctx.MergedViaMergeCommit {
			return Decision{Action: "remove", Reason: "merged"}
		}
		if ctx.IsAncestorOfBase && (ctx.UpstreamGone || ctx.LandedOnBranch) {
			return Decision{Action: "remove", Reason: "merged"}
		}
	}

	if ctx.LastActivity != nil && (ctx.Now-*ctx.LastActivity) > sevenDaysSeconds {
		return Decision{Action: "remove", Reason: "stale scratch >7d"}
	}

	return Decision{Action: "keep", Reason: "active worktree"}
}

// RunPrune executes `./zn worktree-prune [--all-merged]` and returns its exit code.
func RunPrune(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, nil)
	if len(pos) > 0 {
		return stateutil.WriteErr(e.Stderr, "worktree-prune", stateutil.CLIFail(pruneUsage))
	}
	allMerged := false
	for k := range opts {
		if k == "--all-merged" {
			allMerged = true
		} else {
			return stateutil.WriteErr(e.Stderr, "worktree-prune", stateutil.CLIFail(pruneUsage))
		}
	}
	failed, err := runPrune(ctx, e, allMerged)
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "worktree-prune", err)
	}
	if failed {
		return 1
	}
	return 0
}

func resolveHere(ctx context.Context, e guardutil.Env) (string, error) {
	if rel := cli.HereDir(e.RepoRoot, e.Environ); rel != "" {
		callerDir := filepath.Join(e.RepoRoot, filepath.FromSlash(rel))
		if info, err := os.Stat(callerDir); err == nil && info.IsDir() {
			if out, _, c, gerr := cli.GitRun(ctx, callerDir, e.Environ, "rev-parse", "--show-toplevel"); gerr == nil && c == 0 {
				if trimmed := strings.TrimSpace(out); trimmed != "" {
					return trimmed, nil
				}
			}
		}
	}
	hereOut, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--show-toplevel")
	if err != nil || code != 0 {
		return "", deliveryutil.GitFailure([]string{"rev-parse", "--show-toplevel"}, code, hereOut, stderr, err)
	}
	return strings.TrimSpace(hereOut), nil
}

func isAncestor(ctx context.Context, root string, env []string, anc, desc string) bool {
	if anc == "" || desc == "" {
		return false
	}
	_, _, c, err := cli.GitRun(ctx, root, env, "merge-base", "--is-ancestor", anc, desc)
	return err == nil && c == 0
}

func checkCherry(ctx context.Context, root string, env []string, base, head string) bool {
	if head == "" {
		return false
	}
	out, _, c, err := cli.GitRun(ctx, root, env, "cherry", base, head)
	if err != nil || c != 0 {
		return false
	}
	minus, plus := 0, 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "- ") {
			minus++
		} else if strings.HasPrefix(line, "+ ") {
			plus++
		}
	}
	return minus >= 1 && plus == 0
}

func checkMergedViaMerge(ctx context.Context, root string, env []string, base, head string, isAnc bool) bool {
	if !isAnc || head == "" {
		return false
	}
	out, _, c, err := cli.GitRun(ctx, root, env, "rev-list", "--merges", "--parents", head+".."+base)
	if err != nil || c != 0 {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}
		if isAncestor(ctx, root, env, head, parts[1]) {
			continue
		}
		for _, p := range parts[2:] {
			if isAncestor(ctx, root, env, head, p) {
				return true
			}
		}
	}
	return false
}

func isAuthoredAction(msg string) bool {
	return strings.HasPrefix(msg, "commit:") ||
		strings.HasPrefix(msg, "commit (amend):") ||
		strings.HasPrefix(msg, "cherry-pick:") ||
		strings.HasPrefix(msg, "rebase")
}

func isHex40(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func checkLandedReflog(ctx context.Context, root string, env []string, branch, head string) bool {
	if branch == "" || head == "" {
		return false
	}
	out, _, c, err := cli.GitRun(ctx, root, env, "log", "-g", "--format=%H\t%gs", "refs/heads/"+branch)
	if err != nil || c != 0 {
		return false
	}
	entries := make([]reflogEntry, 0)
	for _, line := range strings.Split(out, "\n") {
		oid, msg, ok := strings.Cut(line, "\t")
		if ok && oid != "" {
			entries = append(entries, reflogEntry{OID: oid, Msg: msg})
		}
	}
	if len(entries) == 0 {
		return false
	}
	oldest := entries[len(entries)-1]
	if !strings.HasPrefix(oldest.Msg, "branch: Created") || oldest.OID == head {
		return false
	}
	e0 := entries[0]
	if e0.OID != head {
		return false
	}
	if isAuthoredAction(e0.Msg) {
		return true
	}
	if isHex40(head) && e0.Msg == "reset: moving to "+head {
		if len(entries) < 2 {
			return false
		}
		oidAt1 := entries[1].OID
		targetMsg := ""
		found := false
		for i := 1; i < len(entries); i++ {
			m := entries[i].Msg
			if strings.HasPrefix(m, "merge ") || strings.HasPrefix(m, "merge:") {
				continue
			}
			targetMsg = m
			found = true
			break
		}
		if found && isAuthoredAction(targetMsg) {
			return head == oidAt1 || !isAncestor(ctx, root, env, head, oidAt1)
		}
	}
	return false
}

func readLastActivity(ctx context.Context, env []string, wtPath string) *int64 {
	ctOut, _, c, err := cli.GitRun(ctx, wtPath, env, "log", "-1", "--format=%ct", "HEAD")
	if err != nil || c != 0 {
		return nil
	}
	ct, perr := strconv.ParseInt(strings.TrimSpace(ctOut), 10, 64)
	if perr != nil {
		return nil
	}
	gdOut, _, gdc, gderr := cli.GitRun(ctx, wtPath, env, "rev-parse", "--git-dir")
	if gderr != nil || gdc != 0 {
		return nil
	}
	gd := strings.TrimSpace(gdOut)
	if gd == "" {
		return nil
	}
	absGd := gd
	if !filepath.IsAbs(absGd) {
		absGd = filepath.Join(wtPath, gd)
	}
	paths := []string{wtPath, filepath.Join(absGd, "HEAD"), filepath.Join(absGd, "index")}
	best := ct
	for _, p := range paths {
		info, serr := os.Stat(p)
		if serr != nil {
			return nil
		}
		mt := info.ModTime().Unix()
		if mt > best {
			best = mt
		}
	}
	return &best
}

func lookBinInEnv(dir string, env []string, bin string) (string, error) {
	if env == nil {
		return exec.LookPath(bin)
	}
	pathVal := "/usr/bin:/bin"
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			pathVal = v
		}
	}
	if pathVal == "" {
		return "", &exec.Error{Name: bin, Err: exec.ErrNotFound}
	}
	for _, seg := range filepath.SplitList(pathVal) {
		base := seg
		if base == "" {
			base = "."
		}
		if !filepath.IsAbs(base) && dir != "" {
			base = filepath.Join(dir, base)
		}
		cand := filepath.Join(base, bin)
		st, err := os.Stat(cand)
		if err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			if abs, aerr := filepath.Abs(cand); aerr == nil {
				return abs, nil
			}
			return cand, nil
		}
	}
	return "", &exec.Error{Name: bin, Err: exec.ErrNotFound}
}

func runGh(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, ghTimeout)
		defer cancel()
	}
	ghPath, err := lookBinInEnv(dir, env, "gh")
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, ghPath, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if rerr := cmd.Run(); rerr != nil {
		return "", fmt.Errorf("gh failed: %w (%s)", rerr, strings.TrimSpace(errBuf.String()))
	}
	return outBuf.String(), nil
}

func fetchOpenPRs(ctx context.Context, root string, env []string) (bool, map[string]bool) {
	out, err := runGh(ctx, root, env, "pr", "list", "--state", "open", "--limit", "500", "--json", "headRefName,headRefOid,state")
	if err != nil {
		return false, nil
	}
	var list []prEntry
	if jerr := json.Unmarshal([]byte(out), &list); jerr != nil {
		return false, nil
	}
	if len(list) >= 500 {
		return false, nil
	}
	openSet := make(map[string]bool, len(list))
	for _, pr := range list {
		if strings.ToUpper(pr.State) == "OPEN" && pr.HeadRefName != "" {
			openSet[pr.HeadRefName] = true
		}
	}
	return true, openSet
}

func fetchBranchPR(ctx context.Context, root string, env []string, branch, head string) (ok bool, hasOpen bool, prState string, prOid string) {
	out, err := runGh(ctx, root, env, "pr", "list", "--head", branch, "--state", "all", "--limit", "10", "--json", "headRefName,headRefOid,state")
	if err != nil {
		return false, false, "", ""
	}
	var list []prEntry
	if jerr := json.Unmarshal([]byte(out), &list); jerr != nil {
		return false, false, "", ""
	}
	for _, pr := range list {
		st := strings.ToUpper(pr.State)
		if st == "OPEN" {
			return true, true, "OPEN", pr.HeadRefOid
		}
		if pr.HeadRefOid == head && head != "" {
			if st == "MERGED" {
				prState, prOid = "MERGED", pr.HeadRefOid
			} else if st == "CLOSED" && prState != "MERGED" {
				prState, prOid = "CLOSED", pr.HeadRefOid
			}
		} else if prState == "" {
			prState, prOid = st, pr.HeadRefOid
		}
	}
	return true, false, prState, prOid
}

func onGitHub(ctx context.Context, dir string, env []string) bool {
	out, _, c, err := cli.GitRun(ctx, dir, env, "config", "--get", "remote.origin.url")
	return err == nil && c == 0 && strings.Contains(out, "github.com")
}

func runPrune(ctx context.Context, e guardutil.Env, allMerged bool) (bool, error) {
	root, err := cli.MainRoot(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return false, stateutil.EngineErr(err)
	}
	_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "worktree", "prune")
	if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "--prune", "origin")
	}
	base := "main"
	if refExists(ctx, e.RepoRoot, e.Environ, "refs/remotes/origin/main") {
		base = "origin/main"
	}
	here, err := resolveHere(ctx, e)
	if err != nil {
		return false, err
	}
	prefix := root + "/.worktree/"
	baseReg, regErr := projects.AtEnv(ctx, root, e.Environ, base)
	if regErr != nil {
		return false, stateutil.CLIFailf("worktree-prune: %s", regErr.Error())
	}
	doneRoots := baseReg.AllRoots()
	isDone := func(name string) bool {
		for _, r := range doneRoots {
			out, _, c, gerr := cli.GitRun(ctx, root, e.Environ, "ls-tree", "-d", base, r+"/rafts/done/"+name)
			if gerr == nil && c == 0 && strings.TrimSpace(out) != "" {
				return true
			}
		}
		return false
	}

	originIsGitHub := false
	ghOpenOk := true
	var openPRs map[string]bool
	now := time.Now().Unix()
	if allMerged {
		originIsGitHub = onGitHub(ctx, e.RepoRoot, e.Environ)
		if originIsGitHub {
			ghOpenOk, openPRs = fetchOpenPRs(ctx, root, e.Environ)
		}
	}

	entries, err := List(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return false, err
	}
	failed := false
	for _, w := range entries {
		name, ok := strings.CutPrefix(w.Path, prefix)
		if !ok || strings.Contains(name, "/") {
			continue
		}
		if !raftIDRe.MatchString(name) {
			if !allMerged {
				fmt.Fprintf(e.Stdout, "kept %s (named worktree: remove it when its PR has merged)\n", w.Path)
				continue
			}
			isCurrent := w.Path == here
			standing := IsStanding(name)
			clean := false
			head := ""
			isAnc := false
			cherryOk := false
			var originCount *int
			upstreamGone := false
			mergedCommit := false
			landedReflog := false
			wtGhOk := ghOpenOk
			hasOpen := w.Branch != "" && openPRs[w.Branch]
			prState := ""
			prOid := ""
			var lastAct *int64

			if !isCurrent && !standing {
				stOut, _, stCode, stErr := cli.GitRun(ctx, w.Path, e.Environ, "--no-optional-locks", "status", "--porcelain")
				clean = stErr == nil && stCode == 0 && stOut == ""
				if clean && (!originIsGitHub || ghOpenOk) && !hasOpen {
					if hOut, _, hc, herr := cli.GitRun(ctx, w.Path, e.Environ, "rev-parse", "HEAD"); herr == nil && hc == 0 {
						head = strings.TrimSpace(hOut)
					}
					isAnc = isAncestor(ctx, root, e.Environ, head, base)
					cherryOk = checkCherry(ctx, root, e.Environ, base, head)
					if w.Branch != "" {
						if refExists(ctx, root, e.Environ, "refs/remotes/origin/"+w.Branch) {
							if cOut, _, cc, cerr := cli.GitRun(ctx, root, e.Environ, "rev-list", "--count", "refs/remotes/origin/"+w.Branch+".."+head); cerr == nil && cc == 0 {
								if n, nerr := strconv.Atoi(strings.TrimSpace(cOut)); nerr == nil {
									originCount = &n
								}
							}
						}
						if trOut, _, tc, terr := cli.GitRun(ctx, root, e.Environ, "for-each-ref", "--format=%(upstream:track)", "refs/heads/"+w.Branch); terr == nil && tc == 0 {
							upstreamGone = strings.TrimSpace(trOut) == "[gone]"
						}
						mergedCommit = checkMergedViaMerge(ctx, root, e.Environ, base, head, isAnc)
						landedReflog = checkLandedReflog(ctx, root, e.Environ, w.Branch, head)
						locallyMerged := cherryOk || mergedCommit || (isAnc && (upstreamGone || landedReflog))
						if originIsGitHub && IsWorkflowName(name, w.Branch) && !locallyMerged {
							okB, openB, stB, oidB := fetchBranchPR(ctx, root, e.Environ, w.Branch, head)
							if !okB {
								wtGhOk = false
							} else {
								if openB {
									hasOpen = true
								}
								prState, prOid = stB, oidB
							}
						}
					}
					lastAct = readLastActivity(ctx, e.Environ, w.Path)
				}
			}

			d := DecideNamed(NamedContext{
				Name:                 name,
				Path:                 w.Path,
				Branch:               w.Branch,
				Head:                 head,
				IsCurrent:            isCurrent,
				Clean:                clean,
				IsAncestorOfBase:     isAnc,
				CherryAllApplied:     cherryOk,
				OriginBranchCount:    originCount,
				UpstreamGone:         upstreamGone,
				MergedViaMergeCommit: mergedCommit,
				LandedOnBranch:       landedReflog,
				OriginIsGitHub:       originIsGitHub,
				GhOpenOk:             wtGhOk,
				HasOpenPR:            hasOpen,
				PrState:              prState,
				PrHeadOid:            prOid,
				LastActivity:         lastAct,
				Now:                  now,
			})
			switch d.Action {
			case "skip":
				fmt.Fprintf(e.Stdout, "skipped %s (%s)\n", w.Path, d.Reason)
			case "keep":
				fmt.Fprintf(e.Stdout, "kept %s (%s)\n", w.Path, d.Reason)
			default:
				_, rmErr, rmCode, rerr := cli.GitRun(ctx, root, e.Environ, "worktree", "remove", w.Path)
				if rerr == nil && rmCode == 0 {
					if w.Branch != "" {
						if _, berr := deliveryutil.Git(ctx, root, e.Environ, "-C", root, "branch", "-D", w.Branch); berr != nil {
							return false, berr
						}
					}
					fmt.Fprintf(e.Stdout, "removed %s (%s)\n", w.Path, d.Reason)
				} else {
					fmt.Fprintf(e.Stderr, "kept %s: %s\n", w.Path, strings.TrimSpace(rmErr))
					failed = true
				}
			}
			continue
		}
		if !isDone(name) {
			continue
		}
		if w.Path == here {
			fmt.Fprintf(e.Stdout, "skipped %s (it is the current directory)\n", w.Path)
			continue
		}
		_, rmErr, rmCode, rerr := cli.GitRun(ctx, root, e.Environ, "worktree", "remove", w.Path)
		if rerr == nil && rmCode == 0 {
			if w.Branch != "" {
				if _, berr := deliveryutil.Git(ctx, root, e.Environ, "-C", root, "branch", "-D", w.Branch); berr != nil {
					return false, berr
				}
			}
			fmt.Fprintf(e.Stdout, "removed %s\n", w.Path)
		} else {
			fmt.Fprintf(e.Stderr, "kept %s: %s\n", w.Path, strings.TrimSpace(rmErr))
			failed = true
		}
	}

	afterEntries, err := List(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return failed, err
	}
	for _, w := range afterEntries {
		if w.Path != root && !strings.HasPrefix(w.Path, prefix) {
			fmt.Fprintf(e.Stderr, "warning: %s is outside .worktree/: move it with git worktree move, or remove it\n", w.Path)
		}
	}
	return failed, nil
}
