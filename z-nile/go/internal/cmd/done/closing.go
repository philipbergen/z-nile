package done

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/store"
	"znile/internal/taste"
	"znile/internal/trackerfmt"
)

func checkClosingDone(ctx context.Context, e guardutil.Env, raft store.Item, bindIssues []store.Item, marked bool, minRound int) error {
	raftDoc, hasDoc := deliveryutil.ReadRaftDocForClosing(ctx, e.RepoRoot, e.Environ, raft)
	if !hasDoc {
		return nil
	}
	commits, isClosing, err := trackerfmt.ParseCloses(raftDoc)
	if err != nil {
		return stateutil.CLIFailf("%s: invalid Closes: line: %s", raft.ID, err.Error())
	}
	if !isClosing {
		return nil
	}
	closesFull := make([]string, 0, len(commits))
	for _, c := range commits {
		full, rerr := deliveryutil.ResolveCommit(ctx, e.RepoRoot, e.Environ, c)
		if rerr != nil {
			return stateutil.CLIFailf("%s: Closes: commit %s: %s", raft.ID, c, rerr.Error())
		}
		closesFull = append(closesFull, full)
	}

	checkReadLine := func(relPath string) error {
		absPath := filepath.Join(e.RepoRoot, filepath.FromSlash(relPath))
		raw, rerr := os.ReadFile(absPath)
		if rerr != nil {
			return stateutil.CLIFailf("%s: cannot read %s: %s", raft.ID, relPath, rerr.Error())
		}
		reads, hasRead, perr := trackerfmt.ParseRead(string(raw))
		if perr != nil {
			return stateutil.CLIFailf("%s: %s has invalid Read: line: %s", raft.ID, relPath, perr.Error())
		}
		if !hasRead {
			return stateutil.CLIFailf("%s: %s is missing Read: line listing Closes: commits (%s)", raft.ID, relPath, strings.Join(shortSHAs(closesFull), ", "))
		}
		readFull := make([]string, 0, len(reads))
		for _, r := range reads {
			full, rerr := deliveryutil.ResolveCommit(ctx, e.RepoRoot, e.Environ, r)
			if rerr != nil {
				return stateutil.CLIFailf("%s: %s Read: commit %s: %s", raft.ID, relPath, r, rerr.Error())
			}
			readFull = append(readFull, full)
		}
		if missing := trackerfmt.MissingCommitSHAs(closesFull, readFull); len(missing) > 0 {
			return stateutil.CLIFailf("%s: %s Read: omits Closes: commit(s): %s", raft.ID, relPath, strings.Join(shortSHAs(missing), ", "))
		}
		return nil
	}

	// Final review Read: check (always required for a closing raft).
	reviewPrefix, _, latest := deliveryutil.LatestReview(e.RepoRoot, raft)
	if reviewPrefix != "final-review" || latest < minRound {
		return stateutil.CLIFailf("%s: closing raft requires final-review-%03d.md (or newer) with a Read: line", raft.ID, minRound)
	}
	if err := checkReadLine(fmt.Sprintf("%s/final-review-%03d.md", raft.Dir, latest)); err != nil {
		return err
	}

	// Legacy per-raft code review Read: check if any review-NNN.md exists in the raft folder.
	if rounds := guardutil.Rounds(ctx, e.RepoRoot, e.Environ, "", raft.Dir, "review-"); len(rounds) > 0 {
		if err := checkReadLine(fmt.Sprintf("%s/review-%03d.md", raft.Dir, rounds[len(rounds)-1])); err != nil {
			return err
		}
	}

	// Per-member code review Read: check (required for risk: risky members on layers: reviewed rafts, else checked when present).
	for _, m := range bindIssues {
		rounds := guardutil.Rounds(ctx, e.RepoRoot, e.Environ, "", m.Dir, "review-")
		localDoc := ""
		if raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc))); rerr == nil {
			localDoc = string(raw)
		}
		localRisk := cli.LenientFront(localDoc)["risk"]
		mainRisk := guardutil.IssueRiskOnMain(ctx, e.RepoRoot, e.Environ, m)
		required := marked && (localRisk == "risky" || mainRisk == "risky")
		if len(rounds) == 0 {
			if required {
				return stateutil.CLIFailf("%s: closing raft requires %s/review-NNN.md for risk: risky member %s with a Read: line", raft.ID, m.Dir, m.ID)
			}
		} else {
			if err := checkReadLine(fmt.Sprintf("%s/review-%03d.md", m.Dir, rounds[len(rounds)-1])); err != nil {
				return err
			}
		}

		// Split: Scope decision check (reading origin/main too so a branch cannot strip or shrink Split:).
		originDoc, hasOrigin := readIssueDocOnOrigin(ctx, e, m)
		originPeers, originSplit, oerr := trackerfmt.ParseSplit(originDoc)
		if hasOrigin && oerr != nil {
			return stateutil.CLIFailf("%s: %s has invalid Split: line on origin/main: %s", raft.ID, m.ID, oerr.Error())
		}
		localPeers, localSplit, lerr := trackerfmt.ParseSplit(localDoc)
		if lerr != nil {
			return stateutil.CLIFailf("%s: %s has invalid Split: line: %s", raft.ID, m.ID, lerr.Error())
		}
		if originSplit && !localSplit {
			return stateutil.CLIFailf("%s: %s removed Split: line that exists on origin/main", raft.ID, m.ID)
		}
		if originSplit {
			localSet := make(map[string]bool, len(localPeers))
			for _, p := range localPeers {
				localSet[p] = true
			}
			var dropped []string
			for _, op := range originPeers {
				if !localSet[op] {
					dropped = append(dropped, op)
				}
			}
			if len(dropped) > 0 {
				return stateutil.CLIFailf("%s: %s removed Split: peer(s) %s that exist on origin/main", raft.ID, m.ID, strings.Join(dropped, ", "))
			}
		}
		peerSeen := make(map[string]bool, len(originPeers)+len(localPeers))
		var peers []string
		for _, p := range append(append([]string(nil), originPeers...), localPeers...) {
			if !peerSeen[p] {
				peerSeen[p] = true
				peers = append(peers, p)
			}
		}
		if len(peers) > 0 {
			var rulingTexts []string
			for _, r := range taste.ScanDoc(m.ID, m.Doc, localDoc) {
				if r.Kind == "Scope decision" {
					rulingTexts = append(rulingTexts, r.Text)
				}
			}
			if !trackerfmt.HasScopeDecisionForIDs(rulingTexts, peers) {
				return stateutil.CLIFailf("%s: split ticket %s requires a Scope decision (user, ...) line naming every peer ID (%s)", raft.ID, m.ID, strings.Join(peers, ", "))
			}
		}
	}
	return nil
}

func readIssueDocOnOrigin(ctx context.Context, e guardutil.Env, m store.Item) (string, bool) {
	candidates := []string{m.Doc}
	for _, st := range []store.State{store.StateActive, store.StateBacklog, store.StateDone} {
		p := store.DirFor(store.KindIssue, st, m.ID, m.Root) + "/" + m.ID + ".md"
		if p != m.Doc {
			candidates = append(candidates, p)
		}
	}
	for _, ref := range []string{"origin/main", "main"} {
		for _, p := range candidates {
			out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", ref+":"+p)
			if err == nil && code == 0 {
				return out, true
			}
		}
	}
	return "", false
}

func shortSHAs(shas []string) []string {
	out := make([]string, len(shas))
	for i, s := range shas {
		if len(s) > 12 {
			out[i] = s[:12]
		} else {
			out[i] = s
		}
	}
	return out
}
