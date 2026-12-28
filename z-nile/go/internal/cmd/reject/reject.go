// Package reject implements the human-terminal-only `./zn reject <id> --lesson <lesson-id>` command.
package reject

import (
	"context"
	"fmt"
	"os"
	"strings"

	"znile/internal/agentenv"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/store"
	"znile/internal/tty"
)

const usage = "usage: reject <issue-id> --lesson <skill/slug>"

// Run executes `./zn reject <id> --lesson <lesson-id>` and returns its exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx)
	defer endSession()
	e := env.Normalized()
	if err := runReject(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "reject", err)
	}
	return 0
}

var isTerminal = tty.IsTerminal

func refuseAgentOrNonTTY(e guardutil.Env) error {
	if cli.EnvLookup(e.Environ, "ZN_DISPATCH") != "" {
		return stateutil.CLIFail("reject is refused while ZN_DISPATCH is set (human terminal only)")
	}
	if cli.EnvLookup(e.Environ, "ZN_APPROVE_SESSION") != "" {
		return stateutil.CLIFail("reject is refused inside a walkthrough session (ZN_APPROVE_SESSION is set)")
	}
	if marker := agentenv.FirstSet(func(k string) string { return cli.EnvLookup(e.Environ, k) }, agentenv.Markers); marker != "" {
		return stateutil.CLIFailf("reject is refused inside an agent session (%s is set)", marker)
	}
	if !isTerminal(os.Stdin.Fd()) {
		return stateutil.CLIFail("reject requires a human terminal (stdin is not a TTY)")
	}
	return nil
}

func runReject(ctx context.Context, e guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, map[string]bool{"--lesson": true, "--help": false})
	if len(opts["--help"]) > 0 {
		fmt.Fprintln(e.Stdout, usage)
		return nil
	}
	if err := refuseAgentOrNonTTY(e); err != nil {
		return err
	}
	if len(pos) != 1 || pos[0] == "" {
		return stateutil.CLIFail(usage)
	}
	lessonID := ""
	if vals := opts["--lesson"]; len(vals) > 0 {
		lessonID = strings.TrimSpace(vals[len(vals)-1])
	}
	if lessonID == "" {
		return stateutil.CLIFail(usage)
	}
	id := pos[0]
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if !guardutil.HasNotWorthDoingLesson(e.RepoRoot, tracker.Registry, lessonID) {
		return stateutil.CLIFailf("reject %s: %s is not a lesson tagged not-worth-doing", id, lessonID)
	}
	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return stateutil.CLIFail("reject requires publishing to origin/main")
	}

	rejectedDir := ""
	raftID := ""
	raftSrcDir := ""
	raftDstDir := ""
	allowedFollowers := map[string]bool{}
	rejectedBefore := ""

	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		docPath := stateutil.DocPath(snap.Paths, id)
		if docPath == "" {
			return nil, fmt.Errorf("%s is not on origin/main", id)
		}
		if stateutil.StateOfPath(docPath) != store.StateActive {
			return nil, fmt.Errorf("%s is not an active waiting issue", id)
		}
		docText, hasDoc, rerr := snap.Read(docPath)
		if rerr != nil || !hasDoc {
			return nil, fmt.Errorf("%s cannot be read on origin/main", id)
		}
		fm := cli.LenientFront(docText)
		if fm["waits"] != "approval" {
			return nil, fmt.Errorf("%s is not waiting for approval (waits: %q)", id, fm["waits"])
		}
		raftID = fm["raft"]
		if raftID == "" {
			return nil, fmt.Errorf("%s has no raft:", id)
		}
		rejectedDir = docPath[:len(docPath)-len(id+".md")-1]
		if _, hasApp, _ := snap.Read(rejectedDir + "/" + query.ApprovalFile); hasApp {
			return nil, fmt.Errorf("%s is already approved and no longer waiting for approval", id)
		}
		if _, hasLayer := guardutil.LayersByIssue(guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raftID))[id]; hasLayer {
			return nil, fmt.Errorf("%s already has a layer branch in %s and cannot be rejected", id, raftID)
		}
		rejectedBefore = fm["before"]
		raftPath := stateutil.DocPath(snap.Paths, raftID)
		if raftPath == "" || stateutil.StateOfPath(raftPath) != store.StateActive {
			return nil, fmt.Errorf("%s is not an active raft on origin/main", raftID)
		}
		raftText, hasRaft, rerr := snap.Read(raftPath)
		if rerr != nil || !hasRaft {
			return nil, fmt.Errorf("%s cannot be read on origin/main", raftID)
		}
		rParsed, perr := frontmatter.Parse(raftText)
		if perr != nil {
			return nil, fmt.Errorf("%s: invalid frontmatter: %w", raftID, perr)
		}
		oldIssuesRaw, _ := rParsed.Get("issues")
		oldList := frontmatter.IDList(oldIssuesRaw)
		newList := make([]string, 0, len(oldList))
		for _, m := range oldList {
			if m != id {
				newList = append(newList, m)
			}
		}
		if err := rParsed.Set("issues", "["+strings.Join(newList, ", ")+"]"); err != nil {
			return nil, err
		}

		prefix := rejectedDir + "/"
		changes := make([]publish.Change, 0)
		for _, p := range snap.Paths {
			if strings.HasPrefix(p, prefix) {
				changes = append(changes, publish.Change{Path: p, Delete: true})
			}
		}

		// Re-point any active member whose before: named the rejected issue.
		unlandedLeft := 0
		for _, mid := range newList {
			mp := stateutil.DocPath(snap.Paths, mid)
			if mp == "" {
				continue
			}
			mState := stateutil.StateOfPath(mp)
			if mState != store.StateDone {
				unlandedLeft++
			}
			if mState != store.StateActive {
				continue
			}
			mText, hasM, merr := snap.Read(mp)
			if merr != nil || !hasM {
				continue
			}
			mParsed, mperr := frontmatter.Parse(mText)
			if mperr != nil {
				continue
			}
			if b, _ := mParsed.Get("before"); b == id {
				if rejectedBefore != "" {
					if err := mParsed.Set("before", rejectedBefore); err != nil {
						return nil, err
					}
				} else {
					mParsed.Delete("before")
				}
				allowedFollowers[mid] = true
				changes = append(changes, publish.Change{
					Path:    mp,
					Content: string(mParsed.Bytes()),
				})
			}
		}

		if unlandedLeft == 0 {
			raftSrcDir = raftPath[:len(raftPath)-len(raftID+".md")-1]
			root := ""
			if idx := strings.Index(raftSrcDir, "/rafts/"); idx > 0 {
				root = raftSrcDir[:idx]
			}
			raftDstDir = store.DirFor(store.KindRaft, store.StateDone, raftID, root)
			rPrefix := raftSrcDir + "/"
			for _, p := range snap.Paths {
				if !strings.HasPrefix(p, rPrefix) {
					continue
				}
				rel := strings.TrimPrefix(p, rPrefix)
				content := ""
				if p == raftPath {
					content = string(rParsed.Bytes())
				} else {
					txt, _, rerr := snap.Read(p)
					if rerr != nil {
						return nil, rerr
					}
					content = txt
				}
				changes = append(changes, publish.Change{
					From:    p,
					Path:    raftDstDir + "/" + rel,
					Content: content,
				})
			}
		} else {
			changes = append(changes, publish.Change{
				Path:    raftPath,
				Content: string(rParsed.Bytes()),
			})
		}
		return changes, nil
	}

	guardOpts := stateutil.GuardOptions(nil)
	guardOpts.AllowDelete = func(path string) bool {
		return rejectedDir != "" && strings.HasPrefix(path, rejectedDir+"/")
	}
	guardOpts.AllowDoneRaft = func(src, dst string) bool {
		return raftSrcDir != "" && raftDstDir != "" && src == raftSrcDir && dst == raftDstDir
	}
	guardOpts.ValidateDocEdit = func(_, editID, existing, content string) (bool, error) {
		if editID == raftID {
			was, err := frontmatter.Parse(existing)
			if err != nil {
				return true, err
			}
			now, err := frontmatter.Parse(content)
			if err != nil {
				return true, err
			}
			newRaw, _ := now.Get("issues")
			if err := was.Set("issues", newRaw); err != nil {
				return true, err
			}
			if string(was.Bytes()) != content {
				return true, fmt.Errorf("reject changes only issues: on %s", raftID)
			}
			return true, nil
		}
		if allowedFollowers[editID] {
			was, err := frontmatter.Parse(existing)
			if err != nil {
				return true, err
			}
			if rejectedBefore != "" {
				if err := was.Set("before", rejectedBefore); err != nil {
					return true, err
				}
			} else {
				was.Delete("before")
			}
			if string(was.Bytes()) != content {
				return true, fmt.Errorf("reject changes only before: on follower %s", editID)
			}
			return true, nil
		}
		return false, nil
	}
	guardOpts.ValidateMovedDoc = func(c publish.Change, old string, _ []publish.Change, _ map[string]string, _ func(string) (string, bool, error)) (bool, error) {
		if raftSrcDir == "" || !strings.HasPrefix(c.From, raftSrcDir+"/") {
			return false, nil
		}
		was, err := frontmatter.Parse(old)
		if err != nil {
			return true, err
		}
		now, err := frontmatter.Parse(c.Content)
		if err != nil {
			return true, err
		}
		newRaw, _ := now.Get("issues")
		if err := was.Set("issues", newRaw); err != nil {
			return true, err
		}
		return string(was.Bytes()) == c.Content, nil
	}

	_, perr := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: reject %s (%s)", id, lessonID)
	}, publish.Options{
		Guard: guardOpts,
		Env:   e.Environ,
	})
	if perr != nil {
		return stateutil.CLIFailf("reject %s: %s", id, perr.Error())
	}
	fmt.Fprintf(e.Stdout, "rejected %s (%s)\n", id, lessonID)
	return nil
}
