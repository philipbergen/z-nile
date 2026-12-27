package query

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/completion"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/trackerstate"
)

var finalReviewFileRe = regexp.MustCompile(`^final-review-(\d{3,})\.md$`)

func gitReaderFor(ctx context.Context, repoRoot string, env []string) *gitx.Reader {
	opts := gitx.ReaderOptions{Dir: repoRoot, Env: env, Files: true}
	if rd := gitx.SessionReader(ctx, opts); rd != nil {
		return rd
	}
	return gitx.PoolReader(opts)
}

func readBytesAt(ctx context.Context, repoRoot string, env []string, tipRef, relPath string) ([]byte, bool, error) {
	if tipRef == "" {
		raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(relPath)))
		if err != nil {
			if os.IsNotExist(err) {
				return nil, false, nil
			}
			return nil, false, err
		}
		return raw, true, nil
	}
	obj, ok, err := gitReaderFor(ctx, repoRoot, env).Read(tipRef + ":" + relPath)
	if err != nil || !ok {
		return nil, false, err
	}
	return obj.Data, true, nil
}

func readTextAt(ctx context.Context, repoRoot string, env []string, tipRef, relPath string) (string, bool, error) {
	raw, ok, err := readBytesAt(ctx, repoRoot, env, tipRef, relPath)
	if err != nil || !ok {
		return "", false, err
	}
	return string(raw), true, nil
}

func listNamesAt(ctx context.Context, repoRoot string, env []string, tipRef, relDir string) ([]string, error) {
	if tipRef == "" {
		ents, err := os.ReadDir(filepath.Join(repoRoot, filepath.FromSlash(relDir)))
		if err != nil {
			if os.IsNotExist(err) {
				return nil, nil
			}
			return nil, err
		}
		out := make([]string, 0, len(ents))
		for _, ent := range ents {
			if !ent.IsDir() {
				out = append(out, ent.Name())
			}
		}
		return out, nil
	}
	ents, ok, err := gitReaderFor(ctx, repoRoot, env).Tree(tipRef + ":" + relDir)
	if err != nil || !ok {
		return nil, err
	}
	out := make([]string, 0, len(ents))
	for _, ent := range ents {
		if ent.Type != "tree" {
			out = append(out, ent.Path)
		}
	}
	return out, nil
}

func latestFinalReviewAt(ctx context.Context, repoRoot string, env []string, tipRef, raftDir string, minRound int) (name, text string, err error) {
	if raftDir == "" {
		return "", "", nil
	}
	names, err := listNamesAt(ctx, repoRoot, env, tipRef, raftDir)
	if err != nil || len(names) == 0 {
		return "", "", err
	}
	best := 0
	bestName := ""
	for _, n := range names {
		m := finalReviewFileRe.FindStringSubmatch(n)
		if m == nil {
			continue
		}
		num, nerr := strconv.Atoi(m[1])
		if nerr != nil || num < minRound {
			continue
		}
		if num > best {
			best = num
			bestName = n
		}
	}
	if bestName == "" {
		return "", "", nil
	}
	body, ok, err := readTextAt(ctx, repoRoot, env, tipRef, raftDir+"/"+bestName)
	if err != nil || !ok {
		return "", "", err
	}
	return bestName, body, nil
}

func resolveMergeBase(ctx context.Context, repoRoot string, env []string, tipRef string) (string, bool) {
	if tipRef == "" {
		tipRef = "HEAD"
	}
	if _, ok, err := gitReaderFor(ctx, repoRoot, env).Resolve("refs/remotes/origin/main"); err != nil || !ok {
		return "", false
	}
	out, _, code, err := cli.GitRun(ctx, repoRoot, env, "merge-base", "refs/remotes/origin/main", tipRef)
	if err != nil || code != 0 {
		return "", false
	}
	mb := strings.TrimSpace(out)
	return mb, mb != ""
}

func isSequesteredRel(rel string) bool {
	lower := strings.ToLower(rel)
	return lower == "check.sh" || strings.HasPrefix(lower, "acceptance/")
}

func isRegularGitMode(mode string) bool {
	return mode == "100644" || mode == "100755"
}

// AcceptanceDiff returns all sequestered changes between baseRef and tipRef across roots, catching case variants and mode swaps.
func AcceptanceDiff(ctx context.Context, repoRoot string, env []string, roots []string, baseRef, tipRef string) ([]trackerfmt.AcceptanceChange, error) {
	return acceptanceDiff(ctx, repoRoot, env, roots, nil, baseRef, tipRef)
}

// AcceptanceDiffWithRegistry behaves like AcceptanceDiff, and additionally suppresses pure R100 promotions of a done item's
// acceptance/ file to reg.PromotedDir(root, id)/<rel> when blob SHA and regular file mode match exactly.
func AcceptanceDiffWithRegistry(ctx context.Context, repoRoot string, env []string, reg projects.Registry, baseRef, tipRef string) ([]trackerfmt.AcceptanceChange, error) {
	return acceptanceDiff(ctx, repoRoot, env, reg.Roots(), &reg, baseRef, tipRef)
}

func doneAcceptanceDest(path string, roots []string, reg *projects.Registry) (string, bool) {
	if reg == nil {
		return "", false
	}
	root, rest, ok := projects.RootOf(path, roots)
	if !ok {
		return "", false
	}
	item, ok := trackerstate.ItemOf(path, roots)
	if !ok {
		return "", false
	}
	var prefix string
	switch {
	case strings.HasPrefix(rest, "issues/done/"+item.ID+"/acceptance/"):
		prefix = "issues/done/" + item.ID + "/acceptance/"
	case strings.HasPrefix(rest, "rafts/done/"+item.ID+"/acceptance/"):
		prefix = "rafts/done/" + item.ID + "/acceptance/"
	default:
		return "", false
	}
	accRel := strings.TrimPrefix(rest, prefix)
	if accRel == "" {
		return "", false
	}
	return reg.PromotedDir(root, item.ID) + "/" + accRel, true
}

func acceptanceDiff(ctx context.Context, repoRoot string, env []string, roots []string, reg *projects.Registry, baseRef, tipRef string) ([]trackerfmt.AcceptanceChange, error) {
	if len(roots) == 0 || baseRef == "" || tipRef == "" || baseRef == tipRef {
		return nil, nil
	}
	args := []string{"-c", "core.quotePath=false", "diff-tree", "-r", "--raw", "--no-renames", baseRef, tipRef, "--"}
	args = append(args, roots...)
	out, errOut, code, err := cli.GitRun(ctx, repoRoot, env, args...)
	if err != nil || code != 0 {
		return nil, fmt.Errorf("git diff-tree %s %s: code=%d %s", baseRef, tipRef, code, strings.TrimSpace(errOut))
	}
	entries, err := trackerstate.ParseRaw(out)
	if err != nil {
		return nil, err
	}
	type pairKey struct {
		issueID string
		relPath string
	}
	var rawChanges []trackerfmt.AcceptanceChange
	var rawPaths []string
	dByKey := make(map[pairKey]trackerfmt.AcceptanceChange)
	aByKey := make(map[pairKey]trackerfmt.AcceptanceChange)
	for _, e := range entries {
		item, ok := trackerstate.ItemOf(e.Path, roots)
		if !ok || !isSequesteredRel(item.Rel) {
			continue
		}
		ch := trackerfmt.AcceptanceChange{
			IssueID: item.ID,
			RelPath: item.Rel,
			Path:    e.Path,
			InDone:  strings.HasSuffix(item.Dir, "/issues/done/"+item.ID),
			Status:  e.Status,
			OldMode: e.OldMode,
			NewMode: e.NewMode,
			OldBlob: e.OldBlob,
			NewBlob: e.NewBlob,
		}
		k := pairKey{issueID: item.ID, relPath: item.Rel}
		switch e.Status {
		case "D":
			dByKey[k] = ch
		case "A":
			aByKey[k] = ch
		}
		rawChanges = append(rawChanges, ch)
		rawPaths = append(rawPaths, e.Path)
	}
	paired := make(map[pairKey]bool)
	emittedPair := make(map[pairKey]bool)
	for k, d := range dByKey {
		if a, ok := aByKey[k]; ok {
			paired[k] = true
			// Suppress pure R100 moves only when blob and regular mode are identical.
			if d.OldBlob == a.NewBlob && d.OldMode == a.NewMode && isRegularGitMode(a.NewMode) {
				emittedPair[k] = true // suppress both D and A
			}
		}
	}
	doneDests := make(map[int]string)
	destSeen := make(map[string]bool)
	var candidateDests []string
	if reg != nil {
		for idx, ch := range rawChanges {
			k := pairKey{issueID: ch.IssueID, relPath: ch.RelPath}
			if paired[k] || ch.Status != "D" || !isRegularGitMode(ch.OldMode) {
				continue
			}
			if dest, ok := doneAcceptanceDest(rawPaths[idx], roots, reg); ok {
				doneDests[idx] = dest
				if !destSeen[dest] {
					destSeen[dest] = true
					candidateDests = append(candidateDests, dest)
				}
			}
		}
	}
	suppressedDonePromo := make(map[int]bool)
	if len(candidateDests) > 0 {
		sort.Strings(candidateDests)
		pArgs := []string{"-c", "core.quotePath=false", "diff-tree", "-r", "--raw", "--no-renames", baseRef, tipRef, "--"}
		pArgs = append(pArgs, candidateDests...)
		pOut, pErrOut, pCode, pErr := cli.GitRun(ctx, repoRoot, env, pArgs...)
		if pErr != nil || pCode != 0 {
			return nil, fmt.Errorf("git diff-tree promoted %s %s: code=%d %s", baseRef, tipRef, pCode, strings.TrimSpace(pErrOut))
		}
		pEntries, perr := trackerstate.ParseRaw(pOut)
		if perr != nil {
			return nil, perr
		}
		promotedAdds := make(map[string]trackerstate.Entry, len(pEntries))
		for _, pe := range pEntries {
			if pe.Status == "A" {
				promotedAdds[pe.Path] = pe
			}
		}
		for idx, dest := range doneDests {
			d := rawChanges[idx]
			if pe, ok := promotedAdds[dest]; ok && pe.NewBlob == d.OldBlob && pe.NewMode == d.OldMode && isRegularGitMode(pe.NewMode) {
				suppressedDonePromo[idx] = true
			}
		}
	}
	var result []trackerfmt.AcceptanceChange
	for idx, ch := range rawChanges {
		if suppressedDonePromo[idx] {
			continue
		}
		k := pairKey{issueID: ch.IssueID, relPath: ch.RelPath}
		if paired[k] {
			if emittedPair[k] {
				continue
			}
			emittedPair[k] = true
			d := dByKey[k]
			a := aByKey[k]
			result = append(result, trackerfmt.AcceptanceChange{
				IssueID: k.issueID,
				RelPath: k.relPath,
				Path:    a.Path,
				InDone:  false,
				Status:  "M",
				OldMode: d.OldMode,
				NewMode: a.NewMode,
				OldBlob: d.OldBlob,
				NewBlob: a.NewBlob,
			})
			continue
		}
		result = append(result, ch)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].IssueID != result[j].IssueID {
			return result[i].IssueID < result[j].IssueID
		}
		if result[i].RelPath != result[j].RelPath {
			return result[i].RelPath < result[j].RelPath
		}
		return result[i].Status < result[j].Status
	})
	return result, nil
}

func isStrictAncestor(ctx context.Context, repoRoot string, env []string, older, newer string) bool {
	if older == "" || newer == "" || older == newer {
		return false
	}
	_, _, code, err := cli.GitRun(ctx, repoRoot, env, "merge-base", "--is-ancestor", older, newer)
	return err == nil && code == 0
}

// PostApprovalAcceptanceEdits returns adapted non-.spec.luau acceptance/ paths whose latest commit on baseRef..tipRef is not strictly before approval.md's latest commit.
func PostApprovalAcceptanceEdits(ctx context.Context, repoRoot string, env []string, issueDir, baseRef, tipRef string, changes []trackerfmt.AcceptanceChange) ([]string, error) {
	if issueDir == "" || baseRef == "" || tipRef == "" || len(changes) == 0 {
		return nil, nil
	}
	rng := baseRef + ".." + tipRef
	approvalCommit := ""
	approvalChecked := false
	seen := make(map[string]bool)
	var out []string
	for _, ch := range changes {
		if ch.Status != "M" || ch.RelPath == "acceptance/watch.txt" || !strings.HasPrefix(ch.RelPath, "acceptance/") || strings.HasSuffix(ch.RelPath, ".spec.luau") {
			continue
		}
		if seen[ch.RelPath] {
			continue
		}
		seen[ch.RelPath] = true
		specOut, specErrOut, specCode, specErr := cli.GitRun(ctx, repoRoot, env, "log", "-1", "--format=%H", rng, "--", issueDir+"/"+ch.RelPath)
		if specErr != nil || specCode != 0 {
			return nil, fmt.Errorf("git log for %s/%s failed (%d, %v): %s", issueDir, ch.RelPath, specCode, specErr, strings.TrimSpace(specErrOut))
		}
		specCommit := strings.TrimSpace(specOut)
		if specCommit == "" {
			continue
		}
		if !approvalChecked {
			approvalChecked = true
			appOut, appErrOut, appCode, appErr := cli.GitRun(ctx, repoRoot, env, "log", "-1", "--format=%H", rng, "--", issueDir+"/"+ApprovalFile)
			if appErr != nil || appCode != 0 {
				return nil, fmt.Errorf("git log for %s/%s failed (%d, %v): %s", issueDir, ApprovalFile, appCode, appErr, strings.TrimSpace(appErrOut))
			}
			approvalCommit = strings.TrimSpace(appOut)
		}
		if !isStrictAncestor(ctx, repoRoot, env, specCommit, approvalCommit) {
			out = append(out, ch.RelPath)
		}
	}
	sort.Strings(out)
	return out, nil
}

func allMemberIDsAt(ctx context.Context, repoRoot string, env []string, tipRef, raftDoc, fallbackID string) []string {
	if raftDoc != "" {
		if body, ok, err := readTextAt(ctx, repoRoot, env, tipRef, raftDoc); err == nil && ok {
			if ids := frontmatter.IDList(cli.LenientFront(body)["issues"]); len(ids) > 0 {
				return ids
			}
		}
	}
	if fallbackID != "" {
		return []string{fallbackID}
	}
	return nil
}

func inferRoot(dir string, roots []string) string {
	for _, rt := range roots {
		if strings.HasPrefix(dir, rt+"/") {
			return rt
		}
	}
	return ""
}

func collectOverridesFor(ctx context.Context, repoRoot string, env []string, baseRef, tipRef string, issue store.Item) (baseOv, tipOv trackerfmt.Overrides, baseType, tipType string, ok bool, err error) {
	if issue.Doc == "" {
		return trackerfmt.Overrides{}, trackerfmt.Overrides{}, "", "", false, nil
	}
	baseBody, hasBase, errB := readTextAt(ctx, repoRoot, env, baseRef, issue.Doc)
	if errB != nil {
		return trackerfmt.Overrides{}, trackerfmt.Overrides{}, "", "", false, fmt.Errorf("read %s:%s for Overrides: %w", baseRef, issue.Doc, errB)
	}
	if !hasBase && issue.State == store.StateActive && issue.ID != "" && issue.Root != "" {
		backlogDoc := store.DirFor(store.KindIssue, store.StateBacklog, issue.ID, issue.Root) + "/" + issue.ID + ".md"
		baseBody, hasBase, errB = readTextAt(ctx, repoRoot, env, baseRef, backlogDoc)
		if errB != nil {
			return trackerfmt.Overrides{}, trackerfmt.Overrides{}, "", "", false, fmt.Errorf("read %s:%s for Overrides: %w", baseRef, backlogDoc, errB)
		}
	}
	tipBody, hasTip, errT := readTextAt(ctx, repoRoot, env, tipRef, issue.Doc)
	if errT != nil {
		return trackerfmt.Overrides{}, trackerfmt.Overrides{}, "", "", false, fmt.Errorf("read %s:%s for Overrides: %w", tipRef, issue.Doc, errT)
	}
	if !hasBase && !hasTip {
		return trackerfmt.Overrides{}, trackerfmt.Overrides{}, "", "", false, nil
	}
	if hasBase {
		baseOv = trackerfmt.OverridesOf(baseBody)
		baseType = strings.TrimSpace(cli.LenientFront(baseBody)["type"])
	}
	if hasTip {
		tipOv = trackerfmt.OverridesOf(tipBody)
		tipType = strings.TrimSpace(cli.LenientFront(tipBody)["type"])
	}
	return baseOv, tipOv, baseType, tipType, true, nil
}

func resolveMinRound(ctx context.Context, repoRoot string, env []string, raftDir, raftID, root string, state store.State, minRound int) int {
	if minRound > 0 {
		return minRound
	}
	if raftID == "" || raftDir == "" {
		return 1
	}
	raftItem := store.Item{ID: raftID, Kind: store.KindRaft, State: state, Root: root, Dir: raftDir, Doc: raftDir + "/" + raftID + ".md"}
	if guardutil.Marked(ctx, repoRoot, env, raftItem) {
		if mainRef := guardutil.MainRef(ctx, repoRoot, env); mainRef != "" {
			onMain := guardutil.Rounds(ctx, repoRoot, env, mainRef, raftDir, "final-review-")
			return completion.NextRound(onMain, nil)
		}
	}
	return 1
}

func loadGuessesAt(ctx context.Context, repoRoot string, env []string, tipRef, issueDir string) ([]Guess, string) {
	if issueDir == "" {
		return nil, ""
	}
	raw, ok, err := readTextAt(ctx, repoRoot, env, tipRef, issueDir+"/"+GuessesFile)
	if err != nil {
		return nil, err.Error()
	}
	if !ok {
		return nil, ""
	}
	gs, perr := ParseGuesses(raw)
	if perr != nil {
		return nil, perr.Error()
	}
	return gs, ""
}

// CheckRaftAcceptance validates all sequestered changes on baseRef..tipRef for a raft landing against bindIssues.
func CheckRaftAcceptance(ctx context.Context, repoRoot string, env []string, tracker *store.Tracker, raft store.Item, bindIssues []store.Item, baseRef, tipRef string, minRound int) (trackerfmt.AcceptanceGateResult, string, error) {
	if minRound <= 0 {
		minRound = 1
	}
	if tipRef == "" {
		tipRef = "HEAD"
	}
	if baseRef == "" {
		if mb, ok := resolveMergeBase(ctx, repoRoot, env, tipRef); ok {
			baseRef = mb
		}
	}
	var changes []trackerfmt.AcceptanceChange
	if baseRef != "" {
		var err error
		changes, err = AcceptanceDiffWithRegistry(ctx, repoRoot, env, tracker.Registry, baseRef, tipRef)
		if err != nil {
			return trackerfmt.AcceptanceGateResult{}, "", err
		}
	}
	allMemberIDs := allMemberIDsAt(ctx, repoRoot, env, tipRef, raft.Doc, "")
	targetIDs := make([]string, 0, len(bindIssues))
	byID := make(map[string]store.Item, len(bindIssues))
	for _, it := range bindIssues {
		targetIDs = append(targetIDs, it.ID)
		byID[it.ID] = it
	}
	if len(allMemberIDs) == 0 {
		allMemberIDs = append([]string(nil), targetIDs...)
	}
	reviewName, reviewText, err := latestFinalReviewAt(ctx, repoRoot, env, tipRef, raft.Dir, minRound)
	if err != nil {
		return trackerfmt.AcceptanceGateResult{}, "", err
	}

	changesByIssue := make(map[string][]trackerfmt.AcceptanceChange)
	for _, ch := range changes {
		if ch.RelPath != "acceptance/watch.txt" {
			changesByIssue[ch.IssueID] = append(changesByIssue[ch.IssueID], ch)
		}
	}

	guessesByIssue := make(map[string][]Guess)
	guessErrByIssue := make(map[string]string)
	baseOverrides := make(map[string]trackerfmt.Overrides)
	tipOverrides := make(map[string]trackerfmt.Overrides)
	baseTargetTypes := make(map[string]string)
	tipTargetTypes := make(map[string]string)
	postApprovalEdits := make(map[string][]string)
	loadedOverrides := make(map[string]bool)

	for issueID, issueChanges := range changesByIssue {
		it, ok := byID[issueID]
		if !ok {
			continue
		}
		if it.Root == "" && it.Dir != "" {
			it.Root = inferRoot(it.Dir, tracker.Registry.Roots())
		}
		gs, gErr := loadGuessesAt(ctx, repoRoot, env, tipRef, it.Dir)
		if gErr != "" {
			guessErrByIssue[issueID] = gErr
		} else {
			guessesByIssue[issueID] = gs
		}
		loadedOverrides[issueID] = true
		if baseOv, tipOv, baseType, tipType, okOv, ovErr := collectOverridesFor(ctx, repoRoot, env, baseRef, tipRef, it); ovErr != nil {
			return trackerfmt.AcceptanceGateResult{}, "", ovErr
		} else if okOv {
			baseOverrides[issueID] = baseOv
			tipOverrides[issueID] = tipOv
			baseTargetTypes[issueID] = baseType
			tipTargetTypes[issueID] = tipType
		}
		if edits, perr := PostApprovalAcceptanceEdits(ctx, repoRoot, env, it.Dir, baseRef, tipRef, issueChanges); perr != nil {
			return trackerfmt.AcceptanceGateResult{}, "", perr
		} else if len(edits) > 0 {
			postApprovalEdits[issueID] = edits
		}
	}

	var doneCheckInputs map[string]trackerfmt.DoneCheckDigestInput
	hasDoneCheckEdit := false
	for _, ch := range changes {
		if ch.RelPath == "check.sh" && ch.InDone {
			hasDoneCheckEdit = true
			break
		}
	}
	if hasDoneCheckEdit {
		for _, it := range bindIssues {
			if loadedOverrides[it.ID] {
				continue
			}
			if it.Root == "" && it.Dir != "" {
				it.Root = inferRoot(it.Dir, tracker.Registry.Roots())
			}
			loadedOverrides[it.ID] = true
			if baseOv, tipOv, baseType, tipType, okOv, ovErr := collectOverridesFor(ctx, repoRoot, env, baseRef, tipRef, it); ovErr != nil {
				return trackerfmt.AcceptanceGateResult{}, "", ovErr
			} else if okOv {
				baseOverrides[it.ID] = baseOv
				tipOverrides[it.ID] = tipOv
				baseTargetTypes[it.ID] = baseType
				tipTargetTypes[it.ID] = tipType
			}
		}
		changedFiles := make(map[string]bool)
		if baseRef != "" {
			out, errOut, code, gerr := cli.GitRun(ctx, repoRoot, env, "-c", "core.quotePath=false", "diff-tree", "-r", "--name-only", "--no-renames", baseRef, tipRef, "--")
			if gerr != nil || code != 0 {
				return trackerfmt.AcceptanceGateResult{}, "", fmt.Errorf("git diff-tree --name-only %s %s: code=%d %s", baseRef, tipRef, code, strings.TrimSpace(errOut))
			}
			for _, line := range strings.Split(out, "\n") {
				if line != "" {
					changedFiles[line] = true
				}
			}
		}
		doneCheckInputs = make(map[string]trackerfmt.DoneCheckDigestInput)
		for _, ch := range changes {
			if ch.RelPath != "check.sh" || !ch.InDone || ch.Status != "M" || !isRegularGitMode(ch.OldMode) || !isRegularGitMode(ch.NewMode) {
				continue
			}
			home := tracker.Registry.HomeOf(ch.Path)
			baseText, hasBase, errB := readTextAt(ctx, repoRoot, env, baseRef, ch.Path)
			if errB != nil {
				return trackerfmt.AcceptanceGateResult{}, "", fmt.Errorf("read %s:%s for digest check: %w", baseRef, ch.Path, errB)
			}
			tipText, hasTip, errT := readTextAt(ctx, repoRoot, env, tipRef, ch.Path)
			if errT != nil {
				return trackerfmt.AcceptanceGateResult{}, "", fmt.Errorf("read %s:%s for digest check: %w", tipRef, ch.Path, errT)
			}
			tipFileBytes := make(map[string][]byte)
			tipFileExists := make(map[string]bool)
			if hasBase && hasTip {
				if edits, diffErr := trackerfmt.DiffDoneCheckDigests(baseText, tipText); diffErr == "" {
					for _, edit := range edits {
						targets, resErr := trackerfmt.ResolveDigestTargets(baseText, ch.IssueID, home, edit.Var)
						if resErr != "" {
							continue
						}
						for _, p := range targets {
							if _, seen := tipFileExists[p]; seen {
								continue
							}
							raw, exists, rerr := readBytesAt(ctx, repoRoot, env, tipRef, p)
							if rerr != nil {
								return trackerfmt.AcceptanceGateResult{}, "", fmt.Errorf("read %s:%s for digest check: %w", tipRef, p, rerr)
							}
							tipFileExists[p] = exists
							if exists {
								tipFileBytes[p] = raw
							}
						}
					}
				}
			}
			doneCheckInputs[ch.Path] = trackerfmt.DoneCheckDigestInput{
				IssueID:       ch.IssueID,
				Path:          ch.Path,
				Home:          home,
				BaseText:      baseText,
				TipText:       tipText,
				HasBase:       hasBase,
				HasTip:        hasTip,
				ChangedFiles:  changedFiles,
				TipFileBytes:  tipFileBytes,
				TipFileExists: tipFileExists,
			}
		}
	}

	res := trackerfmt.CheckAcceptanceAdaptations(trackerfmt.AcceptanceGateInput{
		Changes:           changes,
		GuessesByIssue:    guessesByIssue,
		GuessErrByIssue:   guessErrByIssue,
		AllMemberIDs:      allMemberIDs,
		TargetIDs:         targetIDs,
		ReviewText:        reviewText,
		ReviewName:        reviewName,
		BaseOverrides:     baseOverrides,
		TipOverrides:      tipOverrides,
		BaseTargetTypes:   baseTargetTypes,
		TipTargetTypes:    tipTargetTypes,
		DoneCheckInputs:   doneCheckInputs,
		PostApprovalEdits: postApprovalEdits,
	})
	return res, reviewName, nil
}

// CollectAcceptanceSummary builds the single-issue acceptance adaptation and audit summary, reading tip-side files via gitx.Reader when tipRef is set.
func CollectAcceptanceSummary(ctx context.Context, repoRoot string, env []string, tracker *store.Tracker, issue store.Item, baseRef, tipRef string, minRound int) (trackerfmt.AcceptanceGateResult, string, error) {
	if issue.Root == "" && issue.Dir != "" {
		issue.Root = inferRoot(issue.Dir, tracker.Registry.Roots())
	}
	effTip := tipRef
	if effTip == "" {
		effTip = "HEAD"
	}
	if baseRef == "" {
		if mb, ok := resolveMergeBase(ctx, repoRoot, env, effTip); ok {
			baseRef = mb
		}
	}

	var allChanges []trackerfmt.AcceptanceChange
	if baseRef != "" {
		var err error
		allChanges, err = AcceptanceDiffWithRegistry(ctx, repoRoot, env, tracker.Registry, baseRef, effTip)
		if err != nil {
			return trackerfmt.AcceptanceGateResult{}, "", err
		}
	}
	var issueChanges []trackerfmt.AcceptanceChange
	for _, ch := range allChanges {
		if ch.IssueID == issue.ID {
			issueChanges = append(issueChanges, ch)
		}
	}

	raftID := ""
	raftDir := ""
	raftDoc := ""
	if docBody, ok, err := readTextAt(ctx, repoRoot, env, tipRef, issue.Doc); err == nil && ok {
		if raftID = cli.LenientFront(docBody)["raft"]; raftID != "" {
			if raftItem, ferr := tracker.Find(raftID); ferr == nil && raftItem != nil && (tipRef == "" || raftItem.State == issue.State) {
				raftDir = raftItem.Dir
				raftDoc = raftItem.Doc
			} else {
				raftDir = store.DirFor(store.KindRaft, issue.State, raftID, issue.Root)
				raftDoc = raftDir + "/" + raftID + ".md"
			}
		}
	}
	minRound = resolveMinRound(ctx, repoRoot, env, raftDir, raftID, issue.Root, issue.State, minRound)

	allMemberIDs := allMemberIDsAt(ctx, repoRoot, env, tipRef, raftDoc, issue.ID)
	reviewName, reviewText, err := latestFinalReviewAt(ctx, repoRoot, env, tipRef, raftDir, minRound)
	if err != nil {
		return trackerfmt.AcceptanceGateResult{}, "", err
	}

	guessesByIssue := make(map[string][]Guess)
	guessErrByIssue := make(map[string]string)
	baseOverrides := make(map[string]trackerfmt.Overrides)
	tipOverrides := make(map[string]trackerfmt.Overrides)
	postApprovalEdits := make(map[string][]string)

	hasRealChange := false
	for _, ch := range issueChanges {
		if ch.RelPath != "acceptance/watch.txt" {
			hasRealChange = true
			break
		}
	}
	if hasRealChange {
		gs, gErr := loadGuessesAt(ctx, repoRoot, env, tipRef, issue.Dir)
		if gErr != "" {
			guessErrByIssue[issue.ID] = gErr
		} else {
			guessesByIssue[issue.ID] = gs
		}
		if baseOv, tipOv, _, _, okOv, ovErr := collectOverridesFor(ctx, repoRoot, env, baseRef, effTip, issue); ovErr != nil {
			return trackerfmt.AcceptanceGateResult{}, "", ovErr
		} else if okOv {
			baseOverrides[issue.ID] = baseOv
			tipOverrides[issue.ID] = tipOv
		}
		if edits, perr := PostApprovalAcceptanceEdits(ctx, repoRoot, env, issue.Dir, baseRef, effTip, issueChanges); perr != nil {
			return trackerfmt.AcceptanceGateResult{}, "", perr
		} else if len(edits) > 0 {
			postApprovalEdits[issue.ID] = edits
		}
	}

	res := trackerfmt.CheckAcceptanceAdaptations(trackerfmt.AcceptanceGateInput{
		Changes:           issueChanges,
		GuessesByIssue:    guessesByIssue,
		GuessErrByIssue:   guessErrByIssue,
		AllMemberIDs:      allMemberIDs,
		TargetIDs:         []string{issue.ID},
		ReviewText:        reviewText,
		ReviewName:        reviewName,
		BaseOverrides:     baseOverrides,
		TipOverrides:      tipOverrides,
		PostApprovalEdits: postApprovalEdits,
	})
	// Filter audit lines to this issue so an unadapted sibling in a multi-member raft emits nothing extra.
	var ownAudits []trackerfmt.AcceptanceAudit
	for _, a := range res.Audits {
		if a.IssueID == issue.ID {
			ownAudits = append(ownAudits, a)
		}
	}
	res.Audits = ownAudits
	return res, reviewName, nil
}

// CanFinishAdaptationDrift reports whether changed approval parts may pass ./zn finish as build-guess or adapted .spec.luau drift with unchanged Overrides:.
func CanFinishAdaptationDrift(ctx context.Context, repoRoot string, env []string, _ projects.Registry, issue store.Item, changed []string, baseRef string) (bool, string) {
	if len(changed) == 0 {
		return false, "no changed contract parts"
	}
	if baseRef == "" {
		baseRef = "refs/remotes/origin/main"
	}
	guessRaw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(issue.Dir), GuessesFile))
	if err != nil {
		return false, fmt.Sprintf("%s: missing or unreadable %s", issue.ID, GuessesFile)
	}
	guesses, perr := ParseGuesses(string(guessRaw))
	if perr != nil {
		return false, fmt.Sprintf("%s: %s does not parse: %s", issue.ID, GuessesFile, perr)
	}
	hasBuildGuess := false
	for _, g := range guesses {
		if g.Step == "build" {
			hasBuildGuess = true
			break
		}
	}
	for _, part := range changed {
		switch {
		case part == "design" || part == "check.sh" || part == "risk" || part == "contract":
			return false, fmt.Sprintf("%s: contract part %q changed (not permitted during finish)", issue.ID, part)
		case part == "guesses":
			if !hasBuildGuess {
				return false, fmt.Sprintf("%s: guesses changed without a --step build guess", issue.ID)
			}
		case strings.HasSuffix(part, ".spec.luau"):
			rel := part
			if !strings.HasPrefix(rel, "acceptance/") {
				rel = "acceptance/" + rel
			}
			if _, ok := trackerfmt.HasAdaptationGuess(guesses, rel); !ok {
				return false, fmt.Sprintf("%s: %s changed without a --step build guess", issue.ID, rel)
			}
		default:
			return false, fmt.Sprintf("%s: contract part %q is not permitted during finish", issue.ID, part)
		}
	}
	baseDoc, hasBase, errB := readTextAt(ctx, repoRoot, env, baseRef, issue.Doc)
	if errB != nil || !hasBase {
		return false, fmt.Sprintf("%s: cannot read %s:%s to verify Overrides:", issue.ID, baseRef, issue.Doc)
	}
	tipRaw, errT := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(issue.Doc)))
	if errT != nil {
		return false, fmt.Sprintf("%s: cannot read %s to verify Overrides:", issue.ID, issue.Doc)
	}
	if !trackerfmt.OverridesEqual(trackerfmt.OverridesOf(baseDoc), trackerfmt.OverridesOf(string(tipRaw))) {
		return false, fmt.Sprintf("%s: Overrides: in Regression guard changed", issue.ID)
	}
	return true, ""
}
