package deliveryutil

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/store"
)

const (
	prCloseTimeout = 30 * time.Second
	prListLimit    = "500"
)

var raftPrefixRe = regexp.MustCompile(`^(R[0-9]{4})/`)

// OpenDraftPR describes one open pull request returned by `gh pr list --state open --limit 500 --json number,isDraft,headRefName,title`.
type OpenDraftPR struct {
	Number      int    `json:"number"`
	IsDraft     bool   `json:"isDraft"`
	HeadRefName string `json:"headRefName"`
	Title       string `json:"title"`
}

// ClosePRTarget describes one pull request selected for closing and the comment explaining why.
type ClosePRTarget struct {
	Number  int
	HeadRef string
	Reason  string
}

// DonePRMatchInput specifies what SelectDoneDraftPRs needs after `zn done`.
type DonePRMatchInput struct {
	LandedRaft  string
	LandedIDs   map[string]bool
	ActiveRafts map[string]bool
	Early       bool
	OpenPRs     []OpenDraftPR
}

// ClosePRMatchInput specifies what SelectClosedIssueDraftPRs needs after `zn close`.
type ClosePRMatchInput struct {
	IssueID   string
	Reason    string
	OpenRafts map[string]bool
	OpenPRs   []OpenDraftPR
}

// ParseOpenDraftPRs decodes `gh pr list --json number,isDraft,headRefName,title` output.
// Empty whitespace or "null" returns an empty slice with no error for stub compatibility.
func ParseOpenDraftPRs(stdout string) ([]OpenDraftPR, error) {
	raw := strings.TrimSpace(stdout)
	if raw == "" || raw == "null" {
		return nil, nil
	}
	var prs []OpenDraftPR
	if err := json.Unmarshal([]byte(raw), &prs); err != nil {
		return nil, err
	}
	return prs, nil
}

// SelectDoneDraftPRs returns the open draft PRs to close after `zn done` lands a raft (or a prefix via --through).
func SelectDoneDraftPRs(in DonePRMatchInput) []ClosePRTarget {
	landedList := sortedTrueKeys(in.LandedIDs)
	var targets []ClosePRTarget
	for _, pr := range in.OpenPRs {
		if !pr.IsDraft || pr.Number <= 0 {
			continue
		}
		head := strings.TrimPrefix(pr.HeadRefName, "origin/")
		if raft, _, issue, ok := store.ParseLayerBranch(head); ok {
			if raft == in.LandedRaft {
				if !in.Early {
					targets = append(targets, ClosePRTarget{
						Number:  pr.Number,
						HeadRef: pr.HeadRefName,
						Reason:  fmt.Sprintf("Superseded: raft %s landed on main", in.LandedRaft),
					})
				} else if in.LandedIDs[issue] {
					targets = append(targets, ClosePRTarget{
						Number:  pr.Number,
						HeadRef: pr.HeadRefName,
						Reason:  fmt.Sprintf("Superseded: %s landed on main via %s", issue, in.LandedRaft),
					})
				}
				continue
			}
			if in.ActiveRafts[raft] {
				continue
			}
			if in.LandedIDs[issue] {
				targets = append(targets, ClosePRTarget{
					Number:  pr.Number,
					HeadRef: pr.HeadRefName,
					Reason:  fmt.Sprintf("Superseded: %s landed on main via %s", issue, in.LandedRaft),
				})
			}
			continue
		}
		if raft, ok := raftPrefix(head); ok {
			if raft == in.LandedRaft {
				if !in.Early {
					targets = append(targets, ClosePRTarget{
						Number:  pr.Number,
						HeadRef: pr.HeadRefName,
						Reason:  fmt.Sprintf("Superseded: raft %s landed on main", in.LandedRaft),
					})
				} else if id, matched := firstMatchingID(head, landedList); matched {
					targets = append(targets, ClosePRTarget{
						Number:  pr.Number,
						HeadRef: pr.HeadRefName,
						Reason:  fmt.Sprintf("Superseded: %s landed on main via %s", id, in.LandedRaft),
					})
				}
				continue
			}
			if in.ActiveRafts[raft] {
				continue
			}
			if id, matched := firstMatchingID(head, landedList); matched {
				targets = append(targets, ClosePRTarget{
					Number:  pr.Number,
					HeadRef: pr.HeadRefName,
					Reason:  fmt.Sprintf("Superseded: %s landed on main via %s", id, in.LandedRaft),
				})
			}
			continue
		}
		if id, matched := firstMatchingID(head, landedList); matched {
			targets = append(targets, ClosePRTarget{
				Number:  pr.Number,
				HeadRef: pr.HeadRefName,
				Reason:  fmt.Sprintf("Superseded: %s landed on main via %s", id, in.LandedRaft),
			})
			continue
		}
		if id, matched := firstMatchingID(pr.Title, landedList); matched {
			targets = append(targets, ClosePRTarget{
				Number:  pr.Number,
				HeadRef: pr.HeadRefName,
				Reason:  fmt.Sprintf("Superseded: %s landed on main via %s", id, in.LandedRaft),
			})
		}
	}
	return targets
}

// SelectClosedIssueDraftPRs returns the open draft PRs to close after `zn close` closes an issue on origin/main.
func SelectClosedIssueDraftPRs(in ClosePRMatchInput) []ClosePRTarget {
	if in.IssueID == "" {
		return nil
	}
	reason := fmt.Sprintf("Closed issue %s", in.IssueID)
	if r := strings.TrimSpace(in.Reason); r != "" {
		reason = fmt.Sprintf("Closed issue %s: %s", in.IssueID, r)
	}
	var targets []ClosePRTarget
	for _, pr := range in.OpenPRs {
		if !pr.IsDraft || pr.Number <= 0 {
			continue
		}
		head := strings.TrimPrefix(pr.HeadRefName, "origin/")
		if raft, _, issue, ok := store.ParseLayerBranch(head); ok {
			if issue == in.IssueID && !in.OpenRafts[raft] {
				targets = append(targets, ClosePRTarget{
					Number:  pr.Number,
					HeadRef: pr.HeadRefName,
					Reason:  reason,
				})
			}
			continue
		}
		if raft, ok := raftPrefix(head); ok {
			if !in.OpenRafts[raft] && containsIDToken(head, in.IssueID) {
				targets = append(targets, ClosePRTarget{
					Number:  pr.Number,
					HeadRef: pr.HeadRefName,
					Reason:  reason,
				})
			}
			continue
		}
		if containsIDToken(head, in.IssueID) || containsIDToken(pr.Title, in.IssueID) {
			targets = append(targets, ClosePRTarget{
				Number:  pr.Number,
				HeadRef: pr.HeadRefName,
				Reason:  reason,
			})
		}
	}
	return targets
}

// CloseDoneDraftPRs best-effort closes open draft PRs for a landed raft and superseded drafts for its landed issues.
func CloseDoneDraftPRs(ctx context.Context, env guardutil.Env, tracker *store.Tracker, landedRaft string, landedIDs []string, early bool) {
	e := env.Normalized()
	if !cli.HasOrigin(ctx, e.RepoRoot, e.Environ) || !OnGitHub(ctx, e.RepoRoot, e.Environ) {
		return
	}
	openPRs, err := listOpenDraftPRs(ctx, e)
	if err != nil {
		fmt.Fprintf(e.Stderr, "warning: could not list open draft PRs after landing %s: %v\n", landedRaft, err)
		return
	}
	if len(openPRs) == 0 {
		return
	}
	activeRafts := make(map[string]bool)
	var activeErr error
	if tracker == nil {
		activeErr = fmt.Errorf("tracker is nil")
	} else if rafts, rerr := tracker.All(store.KindRaft); rerr != nil {
		activeErr = rerr
	} else {
		for _, r := range rafts {
			if r.State == store.StateActive && r.ID != landedRaft {
				activeRafts[r.ID] = true
			}
		}
	}
	if activeErr != nil {
		fmt.Fprintf(e.Stderr, "warning: could not read active rafts after landing %s: %v; skipping other raft-branch draft PRs\n", landedRaft, activeErr)
		filtered := make([]OpenDraftPR, 0, len(openPRs))
		for _, pr := range openPRs {
			head := strings.TrimPrefix(pr.HeadRefName, "origin/")
			if raft, _, _, ok := store.ParseLayerBranch(head); ok && raft != landedRaft {
				continue
			}
			if raft, ok := raftPrefix(head); ok && raft != landedRaft {
				continue
			}
			filtered = append(filtered, pr)
		}
		openPRs = filtered
	}
	landedSet := make(map[string]bool, len(landedIDs))
	for _, id := range landedIDs {
		if id != "" {
			landedSet[id] = true
		}
	}
	targets := SelectDoneDraftPRs(DonePRMatchInput{
		LandedRaft:  landedRaft,
		LandedIDs:   landedSet,
		ActiveRafts: activeRafts,
		Early:       early,
		OpenPRs:     openPRs,
	})
	closeDraftPRTargets(ctx, e, targets)
}

// CloseClosedIssueDraftPRs best-effort closes open draft PRs matching an issue closed on origin/main.
func CloseClosedIssueDraftPRs(ctx context.Context, env guardutil.Env, issueID, reason string) {
	e := env.Normalized()
	if !cli.HasOrigin(ctx, e.RepoRoot, e.Environ) || !OnGitHub(ctx, e.RepoRoot, e.Environ) {
		return
	}
	openPRs, err := listOpenDraftPRs(ctx, e)
	if err != nil {
		fmt.Fprintf(e.Stderr, "warning: could not list open draft PRs after closing %s: %v\n", issueID, err)
		return
	}
	if len(openPRs) == 0 {
		return
	}
	hasRaftPR := false
	for _, pr := range openPRs {
		if !pr.IsDraft || pr.Number <= 0 {
			continue
		}
		if _, ok := raftPrefix(strings.TrimPrefix(pr.HeadRefName, "origin/")); ok {
			hasRaftPR = true
			break
		}
	}
	var openRafts map[string]bool
	if hasRaftPR {
		openRafts, err = openRaftsAtOrigin(ctx, e, issueID)
		if err != nil {
			fmt.Fprintf(e.Stderr, "warning: could not read open rafts from origin/main after closing %s: %v; skipping raft-branch draft PRs\n", issueID, err)
			filtered := make([]OpenDraftPR, 0, len(openPRs))
			for _, pr := range openPRs {
				if _, ok := raftPrefix(strings.TrimPrefix(pr.HeadRefName, "origin/")); ok {
					continue
				}
				filtered = append(filtered, pr)
			}
			openPRs = filtered
		}
	}
	targets := SelectClosedIssueDraftPRs(ClosePRMatchInput{
		IssueID:   issueID,
		Reason:    reason,
		OpenRafts: openRafts,
		OpenPRs:   openPRs,
	})
	closeDraftPRTargets(ctx, e, targets)
}

func listOpenDraftPRs(ctx context.Context, e guardutil.Env) ([]OpenDraftPR, error) {
	callCtx, cancel := context.WithTimeout(ctx, prCloseTimeout)
	defer cancel()
	out, stderr, code, err := CaptureCommand(callCtx, e.RepoRoot, e.Environ,
		"gh", "pr", "list", "--state", "open", "--limit", prListLimit, "--json", "number,isDraft,headRefName,title")
	if err != nil || code != 0 {
		return nil, fmt.Errorf("%s", ghErrText(stderr, out, err))
	}
	return ParseOpenDraftPRs(out)
}

func closeDraftPRTargets(ctx context.Context, e guardutil.Env, targets []ClosePRTarget) {
	for _, tgt := range targets {
		callCtx, cancel := context.WithTimeout(ctx, prCloseTimeout)
		out, stderr, code, err := CaptureCommand(callCtx, e.RepoRoot, e.Environ,
			"gh", "pr", "close", strconv.Itoa(tgt.Number), "--comment", tgt.Reason)
		cancel()
		if err != nil || code != 0 {
			fmt.Fprintf(e.Stderr, "warning: could not close draft PR #%d (%s): %s\n", tgt.Number, tgt.HeadRef, ghErrText(stderr, out, err))
			continue
		}
		fmt.Fprintf(e.Stdout, "closed draft PR #%d (%s)\n", tgt.Number, tgt.HeadRef)
	}
}

func openRaftsAtOrigin(ctx context.Context, e guardutil.Env, closingID string) (map[string]bool, error) {
	reg, err := projects.AtEnv(ctx, e.RepoRoot, e.Environ, "origin/main")
	if err != nil {
		return nil, err
	}
	sr := gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: e.RepoRoot, Env: e.Environ})
	readDoc := func(p string) (string, bool, error) {
		if sr != nil {
			obj, ok, rerr := sr.Read("origin/main:" + p)
			if rerr != nil {
				return "", false, rerr
			}
			if !ok {
				return "", false, nil
			}
			return string(obj.Data), true, nil
		}
		out, stderr, code, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
		if rerr != nil || code != 0 {
			return "", false, fmt.Errorf("%s", strings.TrimSpace(stderr+out))
		}
		return out, true, nil
	}
	openRafts := make(map[string]bool)
	for _, root := range reg.Roots() {
		lsOut, lsErr, lsCode, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-tree", "-r", "--name-only", "-z", "origin/main", "--", root+"/issues/")
		if err != nil || lsCode != 0 {
			return nil, fmt.Errorf("ls-tree %s/issues/: %s", root, strings.TrimSpace(lsErr+lsOut))
		}
		for _, p := range strings.Split(lsOut, "\x00") {
			if p == "" || !strings.HasSuffix(p, ".md") || strings.Contains(p, "/done/") {
				continue
			}
			base := p
			if idx := strings.LastIndexByte(p, '/'); idx >= 0 {
				base = p[idx+1:]
			}
			id := strings.TrimSuffix(base, ".md")
			parent := ""
			if idx := strings.LastIndexByte(p, '/'); idx > 0 {
				rest := p[:idx]
				if pidx := strings.LastIndexByte(rest, '/'); pidx >= 0 {
					parent = rest[pidx+1:]
				} else {
					parent = rest
				}
			}
			if id == "" || id != parent || id == closingID {
				continue
			}
			doc, ok, rerr := readDoc(p)
			if rerr != nil {
				return nil, rerr
			}
			if !ok {
				continue
			}
			fm := cli.LenientFront(doc)
			if cli.IsClosed(fm) {
				continue
			}
			if raft := strings.TrimSpace(fm["raft"]); raft != "" {
				openRafts[raft] = true
			}
		}
	}
	return openRafts, nil
}

func raftPrefix(head string) (string, bool) {
	m := raftPrefixRe.FindStringSubmatch(head)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func containsIDToken(text, id string) bool {
	if id == "" {
		return false
	}
	offset := 0
	for {
		idx := strings.Index(text[offset:], id)
		if idx < 0 {
			return false
		}
		pos := offset + idx
		end := pos + len(id)
		beforeOK := pos == 0 || !isASCIIAlphaNum(text[pos-1])
		afterOK := end == len(text) || !isASCIIAlphaNum(text[end])
		if beforeOK && afterOK {
			return true
		}
		offset = pos + 1
	}
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func firstMatchingID(text string, ids []string) (string, bool) {
	for _, id := range ids {
		if containsIDToken(text, id) {
			return id, true
		}
	}
	return "", false
}

func sortedTrueKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k, v := range m {
		if v && k != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}
