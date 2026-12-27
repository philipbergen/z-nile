// Package ready implements the native Go handler for `./zn ready <R-id|issue-id> [--on <R-id>]`.
package ready

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"znile/internal/budget"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/skills"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/optstack"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/workprofile"
)

var (
	skillNameFromPathRe = regexp.MustCompile(`([^/]+)/SKILL\.md$`)
	skillWhenMap        = map[string]string{
		"zz-execute": "Read it first and follow it step by step. It is the protocol.",
		"zz-rules":   "Read it before creating, moving, committing or finishing tracked work.",
		"zz-arch":    "Read it before designing or writing tooling code.",
		"zz-test":    "Read it before writing a spec or running the gate.",
		"zz-review":  "Read it before the adversarial review, and give it to the reviewer.",
	}
	inlinedZNSkills = []string{"zz-execute", "zz-rules", "zz-arch", "zz-test", "zz-review"}
)

// Run executes `./zn ready <R-id|issue-id> [--on <R-id>]` and returns its exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, nil)
	if err := runReady(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "ready", err)
	}
	return 0
}

func runReady(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	for _, k := range guardutil.SortedKeys(opts) {
		if k != "--on" && k != "--optimistic" {
			return stateutil.CLIFailf("usage: ready <R-id|issue-id> [--on <R-id>] (unknown option %s)", k)
		}
	}
	dispatched := cli.EnvLookup(e.Environ, "ZN_DISPATCH") != ""
	optimistic := len(opts["--optimistic"]) > 0
	rawOns := opts["--on"]
	onIDs := make([]string, 0, len(rawOns))
	seenOn := make(map[string]bool, len(rawOns))
	for _, raw := range rawOns {
		if raw == "" || !store.IsRaftID(raw) {
			return stateutil.CLIFail("usage: ready <R-id|issue-id> [--on <R-id>]")
		}
		if seenOn[raw] {
			return stateutil.CLIFailf("ready: duplicate --on %s", raw)
		}
		seenOn[raw] = true
		onIDs = append(onIDs, raw)
	}
	sort.Strings(onIDs)
	if len(onIDs) > 3 {
		return stateutil.CLIFailf("ready: at most 3 --on bases allowed (got %d)", len(onIDs))
	}
	if optimistic && len(onIDs) == 0 {
		return stateutil.CLIFail("--optimistic requires --on <R-id>")
	}
	if optimistic && len(onIDs) >= 2 {
		return stateutil.CLIFail("--optimistic takes a single --on base")
	}
	if len(onIDs) > 0 && dispatched {
		return stateutil.CLIFail("--on is not for zn dispatch")
	}
	onID := ""
	if len(onIDs) > 0 {
		onID = onIDs[0]
	}
	hostName := guardutil.HostName(e.Environ)
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: ready <R-id|issue-id> [--on <R-id>]")
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	target, err := tracker.Get(pos[0])
	if err != nil {
		return stateutil.EngineErr(err)
	}

	raft := target
	singleID := ""
	singleOf := func(item store.Item, onMembers []string, onBaseTips []string) deliveryutil.SingleReadyCheck {
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "-q", "origin", "main")
		paths, lErr := listTreePaths(ctx, e, "origin/main")
		if lErr != nil {
			paths = make([]string, 0)
		}
		cache := make(map[string]struct {
			body string
			ok   bool
		})
		read := func(p string) (string, bool, error) {
			if c, hit := cache[p]; hit {
				return c.body, c.ok, nil
			}
			shown, _, sc, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
			ok := serr == nil && sc == 0
			cache[p] = struct {
				body string
				ok   bool
			}{body: shown, ok: ok}
			return shown, ok, nil
		}
		v := deliveryutil.CheckSingleReady(ctx, e.RepoRoot, e.Environ, item.ID, paths, read, deliveryutil.SingleReadyOpts{
			OnMembers:  onMembers,
			Stacked:    len(onIDs) > 0,
			Dispatched: dispatched,
		})
		if v.SettingsWarn != "" {
			fmt.Fprintln(e.Stderr, v.SettingsWarn)
		}
		if v.Why == "" {
			dir := item.Dir
			if dp := stateutil.DocPath(paths, item.ID); dp != "" {
				dir = dp[:len(dp)-len(item.ID)-4]
				_, _, root, _ := publish.ItemPath(dp)
				docText, ok, derr := read(dp)
				if derr != nil {
					v.Why = derr.Error()
				} else if ok {
					if terr := checkReadyTributary(root, item.ID, cli.LenientFront(docText)["tributary"], read); terr != nil {
						v.Why = terr.Error()
					}
				}
			}
			if v.Why == "" {
				lintPaths, mErr := mergeBasePathsMulti(ctx, e, paths, onBaseTips)
				if mErr != nil {
					v.Why = mErr.Error()
				} else if lerr := lintReadySnapshot(e.RepoRoot, lintPaths, read, deliveryutil.CheckLintTarget{
					Dir:   dir,
					ID:    item.ID,
					Kind:  item.Kind,
					State: item.State,
				}, nil); lerr != nil {
					v.Why = lerr.Error()
				}
			}
		}
		return v
	}

	if target.Kind == store.KindIssue {
		raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(target.Doc)))
		if rerr != nil {
			return stateutil.EngineErr(rerr)
		}
		raftID := cli.LenientFront(string(raw))["raft"]
		if raftID == "" {
			if len(onIDs) == 0 {
				chk := singleOf(*target, nil, nil)
				if chk.Why != "" {
					return stateutil.CLIFailf("ready: %s has no raft, and ready does not ready it alone: %s", target.ID, chk.Why)
				}
			}
			singleID = target.ID
		} else {
			rItem, gerr := tracker.Get(raftID)
			if gerr != nil {
				return stateutil.EngineErr(gerr)
			}
			raft = rItem
		}
	}
	if raft.Kind != store.KindRaft && singleID == "" {
		return stateutil.CLIFailf("%s is not a raft", raft.ID)
	}
	if err := deliveryutil.MainCheckoutGuards(ctx, e, "ready"); err != nil {
		return err
	}
	pulled, err := deliveryutil.PullMain(ctx, e)
	if err != nil {
		return err
	}
	if pulled != "" {
		return stateutil.CLIFailf("ready: cannot fast-forward the main checkout: %s", pulled)
	}
	// Reload tracker after pullMain.
	tracker, err = store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}

	readiedNow := false
	if singleID != "" {
		issue, gerr := tracker.Get(singleID)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		var onMembers []string
		var onBaseTips []string
		if len(onIDs) > 0 {
			var omErr error
			if optimistic {
				rawIssue, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Doc)))
				trib := cli.LenientFront(string(rawIssue))["tributary"]
				var tip string
				onMembers, tip, omErr = readyOptimisticMembers(ctx, e, tracker, *issue, []store.Item{*issue}, trib, onID)
				if tip != "" {
					onBaseTips = []string{tip}
				}
			} else {
				onMembers, onBaseTips, omErr = readyOnMembersMulti(ctx, e, tracker, *issue, []store.Item{*issue}, onIDs)
			}
			if omErr != nil {
				return omErr
			}
		}
		chk := singleOf(*issue, onMembers, onBaseTips)
		if chk.Why != "" {
			return stateutil.CLIFailf("ready: %s has no raft, and ready does not ready it alone: %s", issue.ID, chk.Why)
		}
		if rawIssue, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Doc))); rerr == nil {
			trib := cli.LenientFront(string(rawIssue))["tributary"]
			if trib == "" {
				trib = "unsorted"
			}
			if err := checkBudgetStart(ctx, e, []string{trib}); err != nil {
				return err
			}
		}
		chosen := ""
		isLight := false
		claim, cerr := deliveryutil.ClaimStamp(ctx, e)
		if cerr != nil {
			return stateutil.EngineErr(cerr)
		}
		if err := deliveryutil.RefuseStale(ctx, e); err != nil {
			return err
		}
		allLocalRafts, _ := tracker.All(store.KindRaft)
		build := func(snap publish.Snapshot) ([]publish.Change, error) {
			doc := stateutil.DocPath(snap.Paths, issue.ID)
			if doc == "" {
				return nil, fmt.Errorf("%s is not on origin/main", issue.ID)
			}
			text, ok, rerr := snap.Read(doc)
			if rerr != nil || !ok {
				return nil, fmt.Errorf("%s is not on origin/main", issue.ID)
			}
			front := cli.LenientFront(text)
			verdict := deliveryutil.CheckSingleReady(ctx, e.RepoRoot, e.Environ, issue.ID, snap.Paths, snap.Read, deliveryutil.SingleReadyOpts{
				OnMembers:  onMembers,
				Stacked:    len(onIDs) > 0,
				Dispatched: dispatched,
			})
			if verdict.SettingsWarn != "" {
				fmt.Fprintln(e.Stderr, verdict.SettingsWarn)
			}
			if verdict.Why != "" {
				return nil, fmt.Errorf("%s has no raft, and ready does not ready it alone on origin/main: %s", issue.ID, verdict.Why)
			}
			_, _, root, _ := publish.ItemPath(doc)
			if terr := checkReadyTributary(root, issue.ID, front["tributary"], snap.Read); terr != nil {
				return nil, terr
			}
			if lerr := singleSnapshotRefusalMulti(ctx, e, snap, *issue, doc, onBaseTips); lerr != nil {
				return nil, lerr
			}
			isLight = verdict.Light
			known := deliveryutil.IDsOf(snap.Paths, store.KindRaft)
			for _, other := range allLocalRafts {
				known = append(known, other.ID)
			}
			n, raise, resErr := deliveryutil.ReserveID("raft", known, snap.Read, snap.Counter)
			if resErr != nil {
				return nil, resErr
			}
			if raise == nil && n == 0 {
				n = guardutil.Highest("raft", known) + 1
			}
			chosen = fmt.Sprintf("R%04d", n)
			dirs := map[string]string{
				issue.ID: store.DirFor(store.KindIssue, store.StateActive, issue.ID, root),
				chosen:   store.DirFor(store.KindRaft, store.StateActive, chosen, root),
			}
			source := doc[:len(doc)-len(issue.ID)-4]
			changes := make([]publish.Change, 0)
			for _, p := range snap.Paths {
				fid, rel, _, okItem := publish.ItemPath(p)
				if !okItem || fid != issue.ID || rel == "" || len(p) <= len(rel)+1 || source != p[:len(p)-len(rel)-1] {
					continue
				}
				body, bok, berr := snap.Read(p)
				if berr != nil || !bok {
					return nil, fmt.Errorf("cannot read %s on origin/main", p)
				}
				if rel == fid+".md" {
					b1, w1 := stateutil.WithFront(body, "status", claim)
					if w1 != nil {
						return nil, w1
					}
					b2, w2 := stateutil.WithFront(b1, "raft", chosen)
					if w2 != nil {
						return nil, w2
					}
					body = b2
				} else if rel == "check.sh" {
					body = publish.RewriteCheckPaths(body, dirs)
				}
				changes = append(changes, publish.Change{Path: dirs[fid] + "/" + rel, From: p, Content: body})
			}
			itype := front["type"]
			if itype == "" {
				itype, _ = tracker.TypeOf(*issue)
			}
			title := front["title"]
			if title == "" {
				title = issue.ID
			}
			slug := front["slug"]
			if slug == "" {
				slug = issue.ID
			}
			takenRafts, terr := takenRaftSlugsOnOrigin(ctx, e, snap, slug)
			if terr != nil {
				return nil, terr
			}
			slug = trackerfmt.FreeSlug(slug, takenRafts)
			projName, _ := stateutil.ProjectNameOf(e.RepoRoot, root)
			vars := map[string]string{
				"ID":      chosen,
				"TYPE":    itype,
				"TITLE":   title,
				"SLUG":    slug,
				"SINGLE":  "true",
				"ISSUES":  issue.ID,
				"DATE":    stateutil.TodayLocal(),
				"PROJECT": projName,
			}
			rdoc, rerr := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/raft/doc.md", vars)
			if rerr != nil {
				return nil, rerr
			}
			rdoc, rerr = stateutil.WithFront(rdoc, "status", claim)
			if rerr != nil {
				return nil, rerr
			}
			rdoc, rerr = stateutil.WithFront(rdoc, "design", "ready")
			if rerr != nil {
				return nil, rerr
			}
			rdoc, rerr = stateutil.WithFront(rdoc, "layers", "reviewed")
			if rerr != nil {
				return nil, rerr
			}
			if isLight {
				rdoc, rerr = stateutil.WithFront(rdoc, "light", "true")
				if rerr != nil {
					return nil, rerr
				}
			}
			if front["tributary"] != "" {
				rdoc, rerr = stateutil.WithFront(rdoc, "tributary", front["tributary"])
				if rerr != nil {
					return nil, rerr
				}
			}
			fillSection := func(heading, body string) {
				re := regexp.MustCompile(`(?s)(## ` + regexp.QuoteMeta(heading) + `\n)<!--.*?-->`)
				rdoc = re.ReplaceAllString(rdoc, "${1}"+strings.ReplaceAll(body, "$", "$$"))
			}
			themeBody := fmt.Sprintf("%s is one ticket in no raft, so ready made this single raft for it in its claim commit (f0464). There is no rafting step: it is built and reviewed as any raft, on its own branch and pull request.", issue.ID)
			if isLight {
				themeBody = fmt.Sprintf("The light path: %s is one easy ticket in no raft, so ready made this single raft for it in its claim commit (f0420). There is no rafting step: the final review is its one review, as for every raft.", issue.ID)
			}
			fillSection("Theme", themeBody)
			fillSection("Order & dependencies", issue.ID)
			chkContent, cerr2 := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/raft/check.sh", vars)
			if cerr2 != nil {
				return nil, cerr2
			}
			changes = append(changes, publish.Change{Path: dirs[chosen] + "/" + chosen + ".md", Content: rdoc})
			changes = append(changes, publish.Change{Path: dirs[chosen] + "/check.sh", Content: chkContent, Mode: "100755"})
			if raise != nil {
				changes = append(changes, *raise)
			}
			return changes, nil
		}
		guardOpts := singleClaimGuard()
		preOff, _ := deliveryutil.PreCodeApprovalOff(ctx, e.RepoRoot, e.Environ)
		issueRaw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Doc)))
		imf := cli.LenientFront(string(issueRaw))
		iMode, _ := trackerfmt.ResolveApprovalMode(imf["approval"], imf["risk"], imf["type"], preOff)
		omitLands := iMode == "auto" && (imf["approval"] != "" || preOff)
		_, perr := deliveryutil.PublishCommit(ctx, e, build, func() string {
			return deliveryutil.SingleReadyClaimMessage(chosen, issue.ID, deliveryutil.ClaimHow{
				Dispatched: dispatched,
				On:         onID,
				Ons:        onIDs,
				Optimistic: optimistic,
				Light:      isLight,
				OmitLands:  omitLands,
				Host:       hostName,
			})
		}, publish.Options{
			Guard: guardOpts,
			Env:   e.Environ,
		})
		if perr != nil {
			return stateutil.CLIFailf("ready: %s", perr.Error())
		}
		failedLight, plErr := deliveryutil.PullMain(ctx, e)
		if plErr != nil {
			return plErr
		}
		if failedLight != "" {
			return stateutil.CLIFailf("readied on origin/main, but pulling the main checkout failed: %s; run zn ready again on the raft it made (it regenerates the prompt)", failedLight)
		}
		tracker, err = store.OpenTracker(e.RepoRoot)
		if err != nil {
			return stateutil.EngineErr(err)
		}
		raft, err = tracker.Get(chosen)
		if err != nil {
			return stateutil.EngineErr(err)
		}
		readiedNow = true
	}

	raft, err = tracker.Get(raft.ID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raftRaw, err := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(raft.Doc)))
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raftFM := cli.LenientFront(string(raftRaw))
	busRecs, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false)
	raftBlob := stateutil.OriginBlobSHA(ctx, e.RepoRoot, e.Environ, raft.Doc)
	st, _, _ := stateutil.EffectiveStatusOverlayFor(raftFM, string(raft.State), raftBlob, busRecs, raft.ID)
	reissue := raft.State == store.StateActive && st == "active"

	members, err := tracker.Members(raft.ID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		if m.State == store.StateDone {
			continue
		}
		ids = append(ids, m.ID)
	}

	if !reissue {
		var onMembers []string
		var onBaseTips []string
		if slices.Contains(onIDs, raft.ID) {
			return stateutil.CLIFailf("ready: %s cannot be built on itself", raft.ID)
		}
		recordRefusal := func(snap publish.Snapshot) string {
			rp := stateutil.DocPath(snap.Paths, raft.ID)
			if rp == "" {
				return fmt.Sprintf("%s is not on origin/main", raft.ID)
			}
			rt, ok, rerr := snap.Read(rp)
			if rerr != nil || !ok {
				return fmt.Sprintf("%s is not on origin/main", raft.ID)
			}
			built := make([]deliveryutil.ReadyMember, 0, len(members))
			for _, m := range members {
				mp := stateutil.DocPath(snap.Paths, m.ID)
				if mp != "" {
					mFiles := deliveryutil.TreeFolderFiles(snap, mp[:len(mp)-len(m.ID)-4])
					if prob := trackerfmt.PreparedReadProblem(mFiles, stateutil.DesignRecord(m.ID, mFiles)); prob != "" {
						return fmt.Sprintf("%s is prepared on origin/main but %s", m.ID, prob)
					}
					built = append(built, deliveryutil.ReadyMember{
						ID:    m.ID,
						Files: mFiles,
					})
				}
			}
			prof, perr := workprofile.FromEnv(ctx, e.RepoRoot, e.Environ)
			if perr != nil {
				return perr.Error()
			}
			if why := deliveryutil.ReadyCheckRecordWithWaiver(
				raft.ID,
				cli.LenientFront(rt)["grouped"],
				built,
				deliveryutil.TreeFolderFiles(snap, rp[:len(rp)-len(raft.ID)-4]),
				prof != nil && prof.ReviewRounds == 0,
			); why != "" {
				return why
			}
			if cerr := checkClosingRaft(ctx, e, raft.ID, rt, ids); cerr != nil {
				return cerr.Error()
			}
			if lerr := raftSnapshotRefusalMulti(ctx, e, snap, *raft, members, rp, onBaseTips); lerr != nil {
				return lerr.Error()
			}
			return ""
		}
		if len(onIDs) > 0 {
			var omErr error
			if optimistic {
				var tip string
				onMembers, tip, omErr = readyOptimisticMembers(ctx, e, tracker, *raft, members, raftFM["tributary"], onID)
				if tip != "" {
					onBaseTips = []string{tip}
				}
			} else {
				onMembers, onBaseTips, omErr = readyOnMembersMulti(ctx, e, tracker, *raft, members, onIDs)
			}
			if omErr != nil {
				return omErr
			}
		}
		if raft.State == store.StateBacklog && st == "prepared" {
			onOrigin, lErr := listTreePaths(ctx, e, "origin/main")
			if lErr != nil {
				return stateutil.CLIFail("ready: cannot list origin/main")
			}
			snap := publish.Snapshot{
				Paths: onOrigin,
				Read: func(p string) (string, bool, error) {
					shown, _, sc, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
					if serr != nil || sc != 0 {
						return "", false, nil
					}
					return shown, true, nil
				},
			}
			if early := recordRefusal(snap); early != "" {
				return stateutil.CLIFailf("ready: %s", early)
			}
		}
		preCodeOff, warn := deliveryutil.PreCodeApprovalOff(ctx, e.RepoRoot, e.Environ)
		if warn != "" {
			fmt.Fprintln(e.Stderr, warn)
		}
		if refused := deliveryutil.ReadyFactsReason(ctx, e.RepoRoot, e.Environ, tracker, *raft, members, dispatched, onMembers); refused != "" {
			return stateutil.CLIFail(refused)
		}
		memberTribs := make([]string, 0, len(members))
		memberModes := make([]string, 0, len(members))
		anyExplicit := false
		for _, m := range members {
			if mRaw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc))); rerr == nil {
				mf := cli.LenientFront(string(mRaw))
				memberTribs = append(memberTribs, mf["tributary"])
				if mf["approval"] != "" {
					anyExplicit = true
				}
				mode, merr := trackerfmt.ResolveApprovalMode(mf["approval"], mf["risk"], mf["type"], preCodeOff)
				if merr != nil {
					return stateutil.CLIFailf("%s: %s", m.ID, merr)
				}
				memberModes = append(memberModes, mode)
			}
		}
		raftMode := trackerfmt.StrictestApproval(memberModes)
		omitLands := raftMode == "auto" && (anyExplicit || preCodeOff)
		primaryTrib := raftFM["tributary"]
		if primaryTrib == "" {
			primaryTrib = "unsorted"
		}
		if err := checkBudgetStart(ctx, e, query.TributaryThemesOf(primaryTrib, memberTribs)); err != nil {
			return err
		}
		trailers := claimTrailersFull(dispatched, onIDs, optimistic, omitLands, hostName)
		all := append([]string{raft.ID}, ids...)
		claim, cerr := deliveryutil.ClaimStamp(ctx, e)
		if cerr != nil {
			return stateutil.EngineErr(cerr)
		}
		rTitle := raftFM["title"]
		if rTitle == "" {
			rTitle = raft.Slug
		}
		edits := map[string]map[string]string{
			raft.ID: {"layers": "reviewed"},
		}
		_, moveErr := deliveryutil.MoveOnOrigin(
			ctx, e, all, store.StateActive, claim,
			fmt.Sprintf("tracker: ready %s %s%s", raft.ID, rTitle, trailers),
			func(id, cur string) string {
				if cur != "prepared" {
					return fmt.Sprintf("%s is %s on origin/main, not prepared", id, cur)
				}
				return ""
			},
			recordRefusal,
			edits,
			stateutil.GuardOptions(nil),
		)
		if moveErr != nil {
			return stateutil.CLIFailf("ready: %s", moveErr.Error())
		}
		failed, pmErr := deliveryutil.PullMain(ctx, e)
		if pmErr != nil {
			return pmErr
		}
		if failed != "" {
			return stateutil.CLIFailf("readied on origin/main, but pulling the main checkout failed: %s; fix it and run ready again (it regenerates the prompt)", failed)
		}
		tracker, err = store.OpenTracker(e.RepoRoot)
		if err != nil {
			return stateutil.EngineErr(err)
		}
		raft, err = tracker.Get(raft.ID)
		if err != nil {
			return stateutil.EngineErr(err)
		}
	}

	text, planText, planErr, err := renderPrompt(e, tracker, *raft)
	if err != nil {
		return err
	}
	promptPath, err := cli.PromptPath(ctx, e.RepoRoot, e.Environ, raft.Root, raft.ID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if err := os.MkdirAll(filepath.Dir(promptPath), 0o755); err != nil {
		return stateutil.EngineErr(err)
	}
	if err := fsx.ReplaceFile(promptPath, []byte(text), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	parallel := "parallel: no"
	if planErr == nil {
		lines := strings.Split(strings.TrimRight(planText, "\n"), "\n")
		if len(lines) > 0 {
			parallel = lines[len(lines)-1]
		}
	}
	if readiedNow || !reissue {
		fields := map[string]any{"raft": raft.ID}
		if proj := projectOfRoot(e.RepoRoot, raft.Root); proj != "" {
			fields["project"] = proj
		}
		deliveryutil.DefaultEmitter().Emit(ctx, e, "readied", fields)
	}
	verb := "readied"
	if reissue && !readiedNow {
		verb = "regenerated"
	}
	fmt.Fprintf(e.Stdout, "%s %s\n", verb, raft.ID)
	fmt.Fprintf(e.Stdout, "prompt for %s (%s): %d chars -> %s\n", raft.ID, strings.Join(ids, ", "), len(text), promptPath)
	fmt.Fprintln(e.Stdout, parallel)
	return nil
}

func takenRaftSlugsOnOrigin(ctx context.Context, e guardutil.Env, snap publish.Snapshot, base string) (map[string]bool, error) {
	taken := make(map[string]bool)
	if base == "" || len(snap.Roots) == 0 {
		return taken, nil
	}
	if snap.Base == "" {
		return nil, fmt.Errorf("origin raft slug lookup failed: snapshot base commit is empty")
	}
	pathspecs := make([]string, 0, len(snap.Roots))
	for _, r := range snap.Roots {
		pathspecs = append(pathspecs, r+"/rafts/")
	}
	pattern := "^slug:[[:space:]]*" + regexp.QuoteMeta(base) + "(-[0-9]+)?[[:space:]]*$"
	args := append([]string{"grep", "-l", "-E", pattern, snap.Base, "--"}, pathspecs...)
	out, errOut, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, args...)
	if code != 0 && code != 1 {
		msg := strings.TrimSpace(errOut)
		if msg == "" && gerr != nil {
			msg = gerr.Error()
		}
		return nil, fmt.Errorf("origin raft slug lookup failed (git grep exit %d): %s", code, msg)
	}
	if code == 1 || strings.TrimSpace(out) == "" {
		return taken, nil
	}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		rel, ok := strings.CutPrefix(line, snap.Base+":")
		if !ok {
			continue
		}
		if _, _, ok := stateutil.ItemDocPath(rel, snap.Roots, "rafts", store.IsRaftID); !ok {
			continue
		}
		text, exists, rerr := snap.Read(rel)
		if rerr != nil {
			return nil, rerr
		}
		if !exists {
			continue
		}
		if s := cli.LenientFront(text)["slug"]; s != "" {
			taken[s] = true
		}
	}
	return taken, nil
}

func checkReadyTributary(root, id, declared string, read func(string) (string, bool, error)) error {
	var list []query.Tributary
	if root != "" {
		tFile := root + "/" + query.TributariesFile
		raw, ok, err := read(tFile)
		if err != nil {
			return fmt.Errorf("%s: %w", tFile, err)
		}
		if ok {
			parsed, perr := query.ParseTributaries(raw)
			if perr != nil {
				return fmt.Errorf("%s: %s", tFile, perr.Error())
			}
			list = parsed
		}
	}
	if msg := query.CheckTributaryUnit(list, id, declared); msg != "" {
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func singleSnapshotRefusal(ctx context.Context, e guardutil.Env, snap publish.Snapshot, issue store.Item, doc string, onBaseTip string) error {
	var tips []string
	if onBaseTip != "" {
		tips = []string{onBaseTip}
	}
	return singleSnapshotRefusalMulti(ctx, e, snap, issue, doc, tips)
}

func singleSnapshotRefusalMulti(ctx context.Context, e guardutil.Env, snap publish.Snapshot, issue store.Item, doc string, onBaseTips []string) error {
	return lintReadySnapshotAtMulti(ctx, e, snap, deliveryutil.CheckLintTarget{
		Dir:   doc[:len(doc)-len(issue.ID)-4],
		ID:    issue.ID,
		Kind:  issue.Kind,
		State: issue.State,
	}, nil, onBaseTips)
}

func raftSnapshotRefusal(ctx context.Context, e guardutil.Env, snap publish.Snapshot, raft store.Item, members []store.Item, rp string, onBaseTip string) error {
	var tips []string
	if onBaseTip != "" {
		tips = []string{onBaseTip}
	}
	return raftSnapshotRefusalMulti(ctx, e, snap, raft, members, rp, tips)
}

func raftSnapshotRefusalMulti(ctx context.Context, e guardutil.Env, snap publish.Snapshot, raft store.Item, members []store.Item, rp string, onBaseTips []string) error {
	memberTargets := make([]deliveryutil.CheckLintTarget, 0, len(members))
	for _, m := range members {
		if m.State == store.StateDone {
			continue
		}
		mDir := m.Dir
		if mp := stateutil.DocPath(snap.Paths, m.ID); mp != "" {
			mDir = mp[:len(mp)-len(m.ID)-4]
		}
		memberTargets = append(memberTargets, deliveryutil.CheckLintTarget{
			Dir:   mDir,
			ID:    m.ID,
			Kind:  m.Kind,
			State: m.State,
		})
	}
	return lintReadySnapshotAtMulti(ctx, e, snap, deliveryutil.CheckLintTarget{
		Dir:   rp[:len(rp)-len(raft.ID)-4],
		ID:    raft.ID,
		Kind:  raft.Kind,
		State: raft.State,
	}, memberTargets, onBaseTips)
}

func listTreePaths(ctx context.Context, e guardutil.Env, ref string) ([]string, error) {
	listed, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-tree", "-r", "--name-only", ref)
	if err != nil || code != 0 {
		return nil, fmt.Errorf("cannot list %s for check.sh lint", ref)
	}
	paths := make([]string, 0)
	for _, p := range strings.Split(listed, "\n") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func mergeBasePaths(ctx context.Context, e guardutil.Env, paths []string, baseTip string) ([]string, error) {
	if baseTip == "" {
		return paths, nil
	}
	return mergeBasePathsMulti(ctx, e, paths, []string{baseTip})
}

func mergeBasePathsMulti(ctx context.Context, e guardutil.Env, paths []string, baseTips []string) ([]string, error) {
	if len(baseTips) == 0 {
		return paths, nil
	}
	seen := make(map[string]bool, len(paths))
	merged := make([]string, 0, len(paths))
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			merged = append(merged, p)
		}
	}
	for _, baseTip := range baseTips {
		if baseTip == "" {
			continue
		}
		basePaths, err := listTreePaths(ctx, e, baseTip)
		if err != nil {
			return nil, err
		}
		for _, p := range basePaths {
			if !seen[p] {
				seen[p] = true
				merged = append(merged, p)
			}
		}
	}
	return merged, nil
}

func lintReadySnapshotAtMulti(ctx context.Context, e guardutil.Env, snap publish.Snapshot, target deliveryutil.CheckLintTarget, members []deliveryutil.CheckLintTarget, onBaseTips []string) error {
	paths := snap.Paths
	if snap.Base != "" {
		var err error
		paths, err = listTreePaths(ctx, e, snap.Base)
		if err != nil {
			return err
		}
	}
	var err error
	paths, err = mergeBasePathsMulti(ctx, e, paths, onBaseTips)
	if err != nil {
		return err
	}
	return lintReadySnapshot(e.RepoRoot, paths, snap.Read, target, members)
}

func lintReadySnapshot(base string, snapPaths []string, read func(string) (string, bool, error), target deliveryutil.CheckLintTarget, members []deliveryutil.CheckLintTarget) error {
	probs, err := deliveryutil.LintCheckSnapshot(base, snapPaths, read, target, members)
	if err != nil {
		return err
	}
	if len(probs) > 0 {
		return fmt.Errorf("%s: %s", target.ID, strings.Join(probs, "; "))
	}
	return nil
}

func checkBudgetStart(ctx context.Context, e guardutil.Env, themes []string) error {
	cfg, err := budget.ReadOriginConfig(ctx, e.RepoRoot, e.Environ, "origin/main")
	if err != nil {
		return stateutil.CLIFailf("ready: %s", err.Error())
	}
	if !cfg.Present {
		return nil
	}
	rows, err := budget.ReadLedger(ctx, e.RepoRoot, e.Environ, true)
	if err != nil {
		return stateutil.CLIFailf("ready: cannot read budget ledger: %v", err)
	}
	if blocked, reason, _ := budget.CheckStart(cfg, rows, themes, time.Now().UTC()); blocked {
		return stateutil.CLIFailf("ready: budget wall: %s", reason)
	}
	return nil
}

func readyOnMembersMulti(ctx context.Context, e guardutil.Env, tracker *store.Tracker, raft store.Item, members []store.Item, onIDs []string) ([]string, []string, error) {
	if len(onIDs) == 1 {
		ids, tip, err := readyOnMembers(ctx, e, tracker, raft, members, onIDs[0])
		if err != nil {
			return nil, nil, err
		}
		return ids, []string{tip}, nil
	}
	if len(onIDs) > 3 {
		return nil, nil, stateutil.CLIFailf("ready: at most 3 --on bases allowed (got %d)", len(onIDs))
	}
	if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin")
	}
	baseMemberSet := make(map[string]map[string]bool, len(onIDs))
	unionMembers := make(map[string]bool)
	tips := make([]string, 0, len(onIDs))
	for _, onID := range onIDs {
		base, err := tracker.Find(onID)
		if err != nil {
			return nil, nil, stateutil.EngineErr(err)
		}
		if base == nil || base.State != store.StateActive {
			return nil, nil, stateutil.CLIFailf("--on %s: %s is not an active raft", onID, onID)
		}
		baseRaw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(base.Doc)))
		if rerr != nil || cli.EffectiveStatus(cli.LenientFront(string(baseRaw)), string(base.State)) != "active" {
			return nil, nil, stateutil.CLIFailf("--on %s: %s is not an active raft", onID, onID)
		}
		baseIssues, err := deliveryutil.OrderedMembers(e.RepoRoot, tracker, *base)
		if err != nil {
			return nil, nil, err
		}
		var landedBase []string
		for _, b := range baseIssues {
			if b.State == store.StateDone {
				landedBase = append(landedBase, b.ID)
			}
		}
		if len(landedBase) > 0 {
			return nil, nil, stateutil.CLIFailf("--on %s: %s is partly landed (%s): wait for %s to finish landing before building on it", onID, onID, strings.Join(landedBase, ", "), onID)
		}
		mset := make(map[string]bool, len(baseIssues))
		for _, b := range baseIssues {
			mset[b.ID] = true
			unionMembers[b.ID] = true
		}
		baseMemberSet[onID] = mset

		have := make(map[int]guardutil.Layer)
		for _, l := range guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, onID) {
			have[l.Position] = l
		}
		firstTip := ""
		if l1, ok := have[1]; ok {
			firstTip, _ = guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, l1)
		}
		below, _, berr := guardutil.LayerOneBase(ctx, e.RepoRoot, e.Environ, tracker, onID, firstTip, "")
		if berr != nil {
			return nil, nil, stateutil.EngineErr(berr)
		}
		for i, b := range baseIssues {
			layer, ok := have[i+1]
			if !ok || layer.Issue != b.ID || !guardutil.LayerFinished(ctx, e.RepoRoot, e.Environ, tracker, layer, below) {
				return nil, nil, stateutil.CLIFailf("--on %s: %s's layer for %s is not finished: %s can be built on %s once every layer of %s is finished", onID, onID, b.ID, raft.ID, onID, onID)
			}
			if tip, tok := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, layer); tok && tip != "" {
				below = tip
			}
		}
		tips = append(tips, below)
	}
	isMember := make(map[string]bool, len(members))
	for _, m := range members {
		isMember[m.ID] = true
	}
	usedBase := make(map[string]bool, len(onIDs))
	for _, m := range members {
		raw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc)))
		for _, dep := range frontmatter.IDList(cli.LenientFront(string(raw))["depends_on"]) {
			if isMember[dep] {
				continue
			}
			if unionMembers[dep] {
				for _, onID := range onIDs {
					if baseMemberSet[onID][dep] {
						usedBase[onID] = true
					}
				}
				continue
			}
			found, _ := tracker.Find(dep)
			if found == nil || found.State != store.StateDone {
				return nil, nil, stateutil.CLIFailf("--on %s: %s depends on %s, which is not done and not in %s", strings.Join(onIDs, " "), m.ID, dep, strings.Join(onIDs, ", "))
			}
		}
	}
	for _, onID := range onIDs {
		if !usedBase[onID] {
			return nil, nil, stateutil.CLIFailf("--on %s: nothing in %s depends on %s", onID, raft.ID, onID)
		}
	}
	// Pre-flight in-memory merge check across all 2 or 3 base tips before publishing the claim commit.
	out12, err12, code12, rerr12 := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-tree", "--write-tree", tips[0], tips[1])
	if rerr12 != nil || code12 != 0 {
		detail := strings.TrimSpace(err12 + "\n" + out12)
		return nil, nil, stateutil.CLIFailf("ready: conflicting --on bases %s and %s: %s", onIDs[0], onIDs[1], detail)
	}
	if len(tips) == 3 {
		tree12 := ""
		if fields := strings.Fields(out12); len(fields) > 0 {
			tree12 = fields[0]
		}
		commit12, cerr := gitx.CommitTreeParentsEnv(ctx, e.RepoRoot, e.Environ, tree12, []string{tips[0], tips[1]}, "ephemeral merge check", gitx.CommitIdentity{})
		if cerr != nil {
			return nil, nil, stateutil.CLIFailf("ready: cannot build ephemeral merge tree for %s and %s: %v", onIDs[0], onIDs[1], cerr)
		}
		out3, err3, code3, rerr3 := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-tree", "--write-tree", commit12, tips[2])
		if rerr3 != nil || code3 != 0 {
			detail := strings.TrimSpace(err3 + "\n" + out3)
			return nil, nil, stateutil.CLIFailf("ready: conflicting --on bases %s, %s, and %s: %s", onIDs[0], onIDs[1], onIDs[2], detail)
		}
	}
	return guardutil.SortedKeys(unionMembers), tips, nil
}

func readyOnMembers(ctx context.Context, e guardutil.Env, tracker *store.Tracker, raft store.Item, members []store.Item, onID string) ([]string, string, error) {
	base, err := tracker.Find(onID)
	if err != nil {
		return nil, "", stateutil.EngineErr(err)
	}
	if base == nil || base.State != store.StateActive {
		return nil, "", stateutil.CLIFailf("--on %s: %s is not an active raft", onID, onID)
	}
	baseRaw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(base.Doc)))
	if rerr != nil || cli.EffectiveStatus(cli.LenientFront(string(baseRaw)), string(base.State)) != "active" {
		return nil, "", stateutil.CLIFailf("--on %s: %s is not an active raft", onID, onID)
	}
	baseIssues, err := deliveryutil.OrderedMembers(e.RepoRoot, tracker, *base)
	if err != nil {
		return nil, "", err
	}
	landedBase := make([]string, 0)
	for _, b := range baseIssues {
		if b.State == store.StateDone {
			landedBase = append(landedBase, b.ID)
		}
	}
	if len(landedBase) > 0 {
		return nil, "", stateutil.CLIFailf("--on %s: %s is partly landed (%s): wait for %s to finish landing before building on it", onID, onID, strings.Join(landedBase, ", "), onID)
	}
	inBase := make(map[string]bool, len(baseIssues))
	for _, b := range baseIssues {
		inBase[b.ID] = true
	}
	isMember := make(map[string]bool, len(members))
	for _, m := range members {
		isMember[m.ID] = true
	}
	anyDep := false
	stray := ""
	for _, m := range members {
		raw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc)))
		for _, dep := range frontmatter.IDList(cli.LenientFront(string(raw))["depends_on"]) {
			if isMember[dep] {
				continue
			}
			if inBase[dep] {
				anyDep = true
			} else {
				found, _ := tracker.Find(dep)
				if (found == nil || found.State != store.StateDone) && stray == "" {
					stray = fmt.Sprintf("--on %s: %s depends on %s, which is not done and not in %s (a raft is built on one raft)", onID, m.ID, dep, onID)
				}
			}
		}
	}
	if !anyDep {
		return nil, "", stateutil.CLIFailf("--on %s: nothing in %s depends on %s", onID, raft.ID, onID)
	}
	if stray != "" {
		return nil, "", stateutil.CLIFail(stray)
	}
	if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin")
	}
	have := make(map[int]guardutil.Layer)
	for _, l := range guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, onID) {
		have[l.Position] = l
	}
	firstTip := ""
	if l1, ok := have[1]; ok {
		firstTip, _ = guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, l1)
	}
	below, _, berr := guardutil.LayerOneBase(ctx, e.RepoRoot, e.Environ, tracker, onID, firstTip, "")
	if berr != nil {
		return nil, "", stateutil.EngineErr(berr)
	}
	ids := make([]string, 0, len(baseIssues))
	for i, b := range baseIssues {
		layer, ok := have[i+1]
		if !ok || layer.Issue != b.ID || !guardutil.LayerFinished(ctx, e.RepoRoot, e.Environ, tracker, layer, below) {
			return nil, "", stateutil.CLIFailf("--on %s: %s's layer for %s is not finished: %s can be built on %s once every layer of %s is finished", onID, onID, b.ID, raft.ID, onID, onID)
		}
		if tip, tok := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, layer); tok && tip != "" {
			below = tip
		}
		ids = append(ids, b.ID)
	}
	return ids, below, nil
}

func readyOptimisticMembers(ctx context.Context, e guardutil.Env, tracker *store.Tracker, target store.Item, members []store.Item, candidateTrib, onID string) ([]string, string, error) {
	hasOrigin := cli.HasOrigin(ctx, e.RepoRoot, e.Environ)
	if hasOrigin {
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin")
	}
	nodes, holds, err := stateutil.ReadEffectiveHoldsWithOpts(ctx, e, tracker, false, hasOrigin, true)
	if err != nil {
		return nil, "", stateutil.CLIFailf("--on %s --optimistic: %s", onID, err.Error())
	}
	isMember := make(map[string]bool, len(members))
	for _, m := range members {
		isMember[m.ID] = true
	}
	candidateDeps := make([]string, 0)
	for _, m := range members {
		raw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc)))
		for _, dep := range frontmatter.IDList(cli.LenientFront(string(raw))["depends_on"]) {
			if !isMember[dep] {
				candidateDeps = append(candidateDeps, dep)
			}
		}
	}
	doneIssues := map[string]bool{}
	if allIssues, aerr := tracker.All(store.KindIssue); aerr == nil {
		for _, iss := range allIssues {
			if iss.State == store.StateDone {
				doneIssues[iss.ID] = true
			}
		}
	}
	if err := optstack.CanStackOptimistic(nodes, target.ID, candidateTrib, candidateDeps, doneIssues, onID, holds); err != nil {
		return nil, "", stateutil.CLIFail(err.Error())
	}
	base, err := tracker.Find(onID)
	if err != nil {
		return nil, "", stateutil.EngineErr(err)
	}
	if base == nil || base.State != store.StateActive {
		return nil, "", stateutil.CLIFailf("--on %s: %s is not an active raft", onID, onID)
	}
	baseIssues, err := deliveryutil.OrderedMembers(e.RepoRoot, tracker, *base)
	if err != nil {
		return nil, "", err
	}
	have := make(map[int]guardutil.Layer)
	for _, l := range guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, onID) {
		have[l.Position] = l
	}
	firstTip := ""
	if l1, ok := have[1]; ok {
		firstTip, _ = guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, l1)
	}
	below, _, berr := guardutil.LayerOneBase(ctx, e.RepoRoot, e.Environ, tracker, onID, firstTip, "")
	if berr != nil {
		return nil, "", stateutil.EngineErr(berr)
	}
	for i, b := range baseIssues {
		layer, ok := have[i+1]
		if !ok || layer.Issue != b.ID || !guardutil.LayerFinished(ctx, e.RepoRoot, e.Environ, tracker, layer, below) {
			return nil, "", stateutil.CLIFailf("--on %s: %s's layer for %s is not finished: %s can be built on %s once every layer of %s is finished", onID, onID, b.ID, target.ID, onID, onID)
		}
		if tip, tok := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, layer); tok && tip != "" {
			below = tip
		}
	}
	ancSet := optstack.AncestorIssues(nodes, onID)
	for _, b := range baseIssues {
		ancSet[b.ID] = true
	}
	return guardutil.SortedKeys(ancSet), below, nil
}

func projectOfRoot(dir, root string) string {
	reg, err := projects.Load(dir)
	if err != nil {
		return ""
	}
	if p, ok := reg.ProjectOf(root); ok {
		return p.Name
	}
	return ""
}

func architectureOf(dir string, reg projects.Registry, raft store.Item) string {
	home := deliveryutil.HomeOf(reg, raft)
	path := deliveryutil.InHome(home, "architecture.md")
	label := projectOfRoot(dir, raft.Root)
	if label == "" {
		if home == "." {
			label = raft.Root
		} else {
			label = home
		}
	}
	if guardutil.IsFile(filepath.Join(dir, filepath.FromSlash(path))) {
		return fmt.Sprintf("Read `%s` before you change a dependency.", path)
	}
	return fmt.Sprintf("(%s has no architecture.md: this project has none)", label)
}

func namedSkills(dir, project string) []string {
	found, _, err := skills.Load(dir)
	if err != nil {
		out := make([]string, 0, len(inlinedZNSkills))
		for _, name := range inlinedZNSkills {
			out = append(out, skills.ZNileProject+"/skills/"+name+"/SKILL.md")
		}
		return out
	}
	list, _ := skills.Plan(found)
	byName := make(map[string]skills.Skill, len(list))
	for _, sk := range list {
		byName[sk.Name] = sk
	}
	out := make([]string, 0)
	seen := make(map[string]bool)
	add := func(name, fallback string) {
		if seen[name] {
			return
		}
		seen[name] = true
		if sk, ok := byName[name]; ok {
			out = append(out, sk.Dir+"/SKILL.md")
		} else if fallback != "" {
			out = append(out, fallback)
		}
	}
	for _, name := range inlinedZNSkills {
		add(name, skills.ZNileProject+"/skills/"+name+"/SKILL.md")
	}
	if project != "" && project != skills.ZNileProject {
		bases := make(map[string]bool)
		for _, sk := range list {
			if sk.Project == project {
				add(sk.Name, "")
				if sk.Extends != "" {
					bases[sk.Extends] = true
				}
			}
		}
		for _, sk := range list {
			if bases[sk.Name] {
				add(sk.Name, "")
			}
		}
	}
	return out
}

func skillLine(path string) string {
	name := path
	if m := skillNameFromPathRe.FindStringSubmatch(path); m != nil {
		name = m[1]
	}
	when := skillWhenMap[name]
	if when == "" {
		if strings.HasSuffix(name, "-arch") {
			when = "Read it before designing or writing that project's code."
		} else if strings.HasSuffix(name, "-test") {
			when = "Read it before writing that project's specs."
		} else {
			when = "Read it before the work it governs."
		}
	}
	return fmt.Sprintf("- `%s` — %s", path, when)
}

func raftSection(text, heading string) string {
	hay := "\n" + text
	mark := "\n## " + heading
	s := strings.Index(hay, mark)
	if s < 0 {
		return fmt.Sprintf("(no ## %s section)", heading)
	}
	body := hay[s+len(mark):]
	if nxt := strings.Index(body, "\n## "); nxt >= 0 {
		body = body[:nxt]
	}
	return strings.TrimSpace(body)
}

func renderPrompt(e guardutil.Env, tracker *store.Tracker, raft store.Item) (string, string, error, error) {
	members, err := tracker.Members(raft.ID)
	if err != nil {
		return "", "", nil, stateutil.EngineErr(err)
	}
	ids := make([]string, 0, len(members))
	issues := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.ID)
		mRaw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc)))
		issueTitle := cli.LenientFront(string(mRaw))["title"]
		if issueTitle == "" {
			issueTitle = m.ID
		}
		acc := m.Dir + "/acceptance"
		accNote := ""
		if guardutil.IsDir(filepath.Join(e.RepoRoot, filepath.FromSlash(acc))) {
			accNote = fmt.Sprintf(", acceptance `%s/`", acc)
		}
		issues = append(issues, fmt.Sprintf("- %s %s: document `%s`, checks `%s/check.sh`%s", m.ID, issueTitle, m.Doc, m.Dir, accNote))
	}
	project := projectOfRoot(e.RepoRoot, raft.Root)
	skillLines := make([]string, 0)
	for _, p := range namedSkills(e.RepoRoot, project) {
		skillLines = append(skillLines, skillLine(p))
	}
	planText, _, planErr := query.PlanWorkstreams(raft, members, func(rel string) (string, error) {
		raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(rel)))
		if rerr != nil {
			return "", rerr
		}
		return string(raw), nil
	})
	planShown := planText
	if planErr != nil {
		planShown = fmt.Sprintf("plan unavailable: %s\nparallel: no", planErr.Error())
	}
	raftRaw, err := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(raft.Doc)))
	if err != nil {
		return "", "", nil, stateutil.EngineErr(err)
	}
	raftDoc := string(raftRaw)
	raftFM := cli.LenientFront(raftDoc)
	rTitle := raftFM["title"]
	if rTitle == "" {
		rTitle = raft.Slug
	}
	rType, err := tracker.TypeOf(raft)
	if err != nil {
		return "", "", nil, stateutil.EngineErr(err)
	}
	projLabel := project
	if projLabel == "" {
		projLabel = raft.Root
	}
	home := deliveryutil.HomeOf(tracker.Registry, raft)
	text, err := stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/prompt.md", map[string]string{
		"RAFT_ID":           raft.ID,
		"RAFT_TITLE":        rTitle,
		"RAFT_TYPE":         rType,
		"ISSUE_IDS":         strings.Join(ids, ", "),
		"ISSUES":            strings.Join(issues, "\n"),
		"SKILLS":            strings.Join(skillLines, "\n"),
		"ARCHITECTURE":      architectureOf(e.RepoRoot, tracker.Registry, raft),
		"ARCHITECTURE_PATH": deliveryutil.InHome(home, "architecture.md"),
		"RAFT_DOC":          raft.Doc,
		"RAFT_CHECK":        raft.Dir + "/check.sh",
		"THEME":             raftSection(raftDoc, "Theme"),
		"ORDER":             raftSection(raftDoc, "Order & dependencies"),
		"CROSS_RAFT":        raftSection(raftDoc, "Cross-raft waits"),
		"INTERFACES":        raftSection(raftDoc, "Whole-raft design"),
		"WORKSTREAMS":       planShown,
		"PROJECT":           projLabel,
	})
	if err != nil {
		return "", "", nil, err
	}
	for _, m := range members {
		mRaw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc)))
		if cli.LenientFront(string(mRaw))["design"] != "ready" {
			fmt.Fprintf(e.Stderr, "warning: %s is not design: ready\n", m.ID)
		}
	}
	return text, planText, planErr, nil
}

// singleClaimGuard is the publish guard of a single ticket's claim commit: the moved issue document may only gain its
// raft: line, as publish.luau's lightClaim allows (zz-arch Rule 7: the guard fails closed at the push).
func singleClaimGuard() publish.GuardOptions {
	g := stateutil.GuardOptions(nil)
	g.ValidateMovedDoc = deliveryutil.LightClaimValidator("")
	return g
}

// claimTrailers are the claim commit's trailers: a raft a person readies (not under dispatch) lands only on approval,
// which done reads back from "Lands: approved", and one built on another raft names it with "On:".
func claimTrailers(dispatched bool, onID string, omitLands bool) string {
	return claimTrailersWithOpt(dispatched, onID, false, omitLands)
}

func claimTrailersWithOpt(dispatched bool, onID string, optimistic bool, omitLands bool) string {
	var onIDs []string
	if onID != "" {
		onIDs = []string{onID}
	}
	return claimTrailersFull(dispatched, onIDs, optimistic, omitLands, "")
}

func claimTrailersFull(dispatched bool, onIDs []string, optimistic bool, omitLands bool, host string) string {
	var parts []string
	if !dispatched {
		if !omitLands {
			parts = append(parts, "Lands: approved")
		}
		if len(onIDs) > 0 {
			sorted := slices.Clone(onIDs)
			sort.Strings(sorted)
			sorted = slices.Compact(sorted)
			parts = append(parts, "On: "+strings.Join(sorted, " "))
			if optimistic {
				parts = append(parts, "Stack: optimistic")
			}
		}
	}
	if host != "" {
		parts = append(parts, "Host: "+host)
	}
	if len(parts) == 0 {
		return ""
	}
	return "\n\n" + strings.Join(parts, "\n")
}
