package deliveryutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/preflight"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/projects"
	"znile/internal/stageproof"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/workprofile"
)

// MutantsLine is the canonical Test plan marker that enables build-time mutant tracking.
const MutantsLine = "Mutants: mutants.md"

// MutantRow represents one parsed markdown table row in mutants.md.
type MutantRow struct {
	N      int
	Cells  int
	Rule   string
	Case   string
	Mutant string
	Result string
}

// MutantsInput supplies the pure inputs to MutantsRefusal.
type MutantsInput struct {
	TestPlan string
	Risk     string
	Paths    []string
	File     string
	HasFile  bool
	Name     string
}

// PreflightStep is one ordered preflight step for ./zn finish.
type PreflightStep = preflight.Step

var (
	mutantListPrefixRe = regexp.MustCompile(`^-\s+`)
	mutantSepCellRe    = regexp.MustCompile(`^:?-+?:?$`)
)

// GuessedGap delegates to stateutil.GuessedGap checking Guessed bullets in item's document against guesses.md.
func GuessedGap(dir string, tracker *store.Tracker, item store.Item) (string, error) {
	return stateutil.GuessedGap(dir, tracker, item)
}

// GuessesExtends reports whether now extends was without modifying or removing any previously recorded guess.
func GuessesExtends(was string, now string, hasNow bool) bool {
	oldList, errOld := query.ParseGuesses(was)
	if errOld != nil {
		return false
	}
	if !hasNow {
		return len(oldList) == 0
	}
	newList, errNew := query.ParseGuesses(now)
	if errNew != nil {
		return false
	}
	ok, _ := trackerfmt.GuessesExtend(oldList, newList)
	return ok
}

// GuessesDroppedProblem checks whether now extends was and returns the refusal naming the dropped/altered guess, or "" when valid.
func GuessesDroppedProblem(id, was, now string, hasNow bool) string {
	if GuessesExtends(was, now, hasNow) {
		return ""
	}
	oldList, _ := query.ParseGuesses(was)
	var newList []query.Guess
	if hasNow {
		newList, _ = query.ParseGuesses(now)
	}
	_, lost := trackerfmt.GuessesExtend(oldList, newList)
	if lost == "" {
		lost = "G1"
		if len(oldList) > 0 {
			lost = oldList[0].ID
		}
	}
	return fmt.Sprintf("%s: guesses.md no longer holds %s as it was pushed: a guess is never removed or changed (add a new one that names it)", id, lost)
}

// GuessesKept verifies that issue's guesses.md on disk preserves every guess pushed on refs.
func GuessesKept(ctx context.Context, env guardutil.Env, issue store.Item, refs []string) (string, error) {
	e := env.Normalized()
	relPath := issue.Dir + "/" + query.GuessesFile
	absPath := filepath.Join(e.RepoRoot, filepath.FromSlash(relPath))
	now := ""
	hasNow := false
	if guardutil.IsFile(absPath) {
		raw, err := os.ReadFile(absPath)
		if err != nil {
			return "", err
		}
		now = string(raw)
		hasNow = true
	}
	for _, ref := range refs {
		places := []string{relPath}
		for _, st := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
			at := store.DirFor(store.KindIssue, st, issue.ID, issue.Root) + "/" + query.GuessesFile
			seen := false
			for _, p := range places {
				if p == at {
					seen = true
					break
				}
			}
			if !seen {
				places = append(places, at)
			}
		}
		for _, at := range places {
			was, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", ref+":"+at)
			if err == nil && code == 0 {
				if prob := GuessesDroppedProblem(issue.ID, was, now, hasNow); prob != "" {
					return prob, nil
				}
			}
		}
	}
	return "", nil
}

// ApprovalGap returns the short reason an issue's approval does not hold ("no approval", "changed: ..."), or "" when it holds.
func ApprovalGap(dir string, reg projects.Registry, issue store.Item) (string, error) {
	v, err := query.CheckApproval(dir, reg, issue)
	if err != nil {
		return "", stateutil.CLIFailf("%s: %s", issue.ID, err.Error())
	}
	switch v.State {
	case "holds":
		return "", nil
	case "none":
		return "no approval", nil
	case "bad":
		return "", stateutil.CLIFailf("%s: %s/%s does not parse: %s", issue.ID, issue.Dir, query.ApprovalFile, v.Err)
	default:
		return "changed: " + strings.Join(v.Changed, ", "), nil
	}
}

// ApprovalRefusal returns a refusal when issue's approval is bad/changed (or missing when required is true).
func ApprovalRefusal(dir string, reg projects.Registry, issue store.Item, required bool) string {
	v, err := query.CheckApproval(dir, reg, issue)
	if err != nil {
		return fmt.Sprintf("%s: %s", issue.ID, err.Error())
	}
	switch v.State {
	case "holds":
		return ""
	case "none":
		if !required {
			return ""
		}
		return fmt.Sprintf("%s has no approval: run zn approve %s in a terminal, from anywhere in the checkout. This is a one-time step for an item prepared before approval.", issue.ID, issue.ID)
	case "bad":
		return fmt.Sprintf("%s: %s/%s does not parse: %s", issue.ID, issue.Dir, query.ApprovalFile, v.Err)
	default:
		return fmt.Sprintf("%s's contract changed since approval: %s. Run zn approve %s again.", issue.ID, strings.Join(v.Changed, ", "), issue.ID)
	}
}

// GuessesWithoutApproval returns a refusal when a member has any guess (or unreadable/malformed guesses.md) whose approval does not hold, "" otherwise.
func GuessesWithoutApproval(dir string, tracker *store.Tracker, m store.Item) string {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(m.Dir), "guesses.md"))
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		return fmt.Sprintf("%s has unreadable guesses.md (%s): zn approve %s", m.ID, err.Error(), m.ID)
	}
	list, perr := query.ParseGuesses(string(raw))
	if perr == nil && trackerfmt.CountActiveGuesses(list) == 0 {
		return ""
	}
	gap, gerr := ApprovalGap(dir, tracker.Registry, m)
	if gerr != nil {
		return fmt.Sprintf("%s has guesses with no approval (%s): zn approve %s", m.ID, gerr.Error(), m.ID)
	}
	if gap == "" {
		return ""
	}
	return fmt.Sprintf("%s has guesses with no approval (%s): zn approve %s", m.ID, gap, m.ID)
}

// ApprovalReasonOf formats the approval refusal from already-loaded contract parts and optional approval.md text.
func ApprovalReasonOf(id, fileRel string, parts map[string]string, approvalText string, hasApproval, required bool) string {
	if !hasApproval {
		if !required {
			return ""
		}
		return fmt.Sprintf("%s has no approval: run zn approve %s in a terminal, from anywhere in the checkout. This is a one-time step for an item prepared before approval.", id, id)
	}
	rows, err := query.ParseApproval(approvalText)
	if err != nil {
		return fmt.Sprintf("%s: %s does not parse: %s", id, fileRel, err.Error())
	}
	changed := query.ChangedParts(rows[len(rows)-1], parts)
	if len(changed) == 0 {
		return ""
	}
	return fmt.Sprintf("%s's contract changed since approval: %s. Run zn approve %s again.", id, strings.Join(changed, ", "), id)
}

// ApprovalStanding classifies approvalText against parts as "holds", "guesses" (only guesses changed), or "stale".
func ApprovalStanding(approvalText string, parts map[string]string) string {
	rows, err := query.ParseApproval(approvalText)
	if err != nil || len(rows) == 0 {
		return "stale"
	}
	changed := query.ChangedParts(rows[len(rows)-1], parts)
	if len(changed) == 0 {
		return "holds"
	}
	if len(changed) == 1 && changed[0] == "guesses" {
		return "guesses"
	}
	return "stale"
}

// ReworkStateFor evaluates rework.md state for issue against approvalWhen, reading origin/main when available.
func ReworkStateFor(ctx context.Context, env guardutil.Env, tracker *store.Tracker, issue store.Item, approvalWhen string) (stateutil.ReworkState, error) {
	e := env.Normalized()
	var entries []stateutil.ReworkEntry
	if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		parsed, _, err := stateutil.ReadOriginRework(ctx, e.RepoRoot, e.Environ, issue.ID, "origin/main")
		if err != nil {
			return stateutil.ReworkState{}, err
		}
		entries = parsed
	} else {
		rwPath := filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Dir), stateutil.ReworkFile)
		if guardutil.IsFile(rwPath) {
			raw, err := os.ReadFile(rwPath)
			if err != nil {
				return stateutil.ReworkState{}, err
			}
			parsed, perr := stateutil.ParseRework(string(raw))
			if perr != nil {
				return stateutil.ReworkState{}, stateutil.CLIFailf("%s: %s does not parse: %s", issue.ID, stateutil.ReworkFile, perr.Error())
			}
			entries = parsed
		}
	}
	if len(entries) == 0 {
		return stateutil.EvalReworkState(nil, true, "", false, "", false, "backlog", "", approvalWhen), nil
	}
	docBytes, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Doc)))
	fm := cli.LenientFront(string(docBytes))
	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		return stateutil.ReworkState{}, stateutil.EngineErr(err)
	}
	parts, designParts, hasHash := collectContractParts(e.RepoRoot, reg, issue)
	hash, designHash := "", ""
	if hasHash {
		hash = query.HashContract(parts)
	}
	hasDesignHash := designParts != nil
	if hasDesignHash {
		designHash = query.HashContract(designParts)
	}
	layerState := "backlog"
	finishPatchID := ""
	if issue.State == store.StateActive && fm["raft"] != "" {
		layerState, finishPatchID = LayerReworkState(ctx, e, tracker, fm["raft"], issue.ID)
	}
	return stateutil.EvalReworkState(entries, fm["design"] == "ready", hash, hasHash, designHash, hasDesignHash, layerState, finishPatchID, approvalWhen), nil
}

// filesAt reads every file under dir as the commit rev holds it, by its path in dir. A file it lists and cannot read is an error.
func filesAt(ctx context.Context, env guardutil.Env, rev, dir string) (map[string]string, error) {
	listed, words, ok := stateutil.TryGit(ctx, env, "ls-tree", "-r", "-z", "--name-only", "--full-tree", rev, "--", dir+"/")
	if !ok {
		return nil, stateutil.CLIFailf("cannot list %s at %s: %s", dir, rev, words)
	}
	var specs []string
	for _, p := range strings.Split(listed, "\x00") {
		if p != "" {
			specs = append(specs, rev+":"+p)
		}
	}
	blobs, err := guardutil.BatchBlobs(ctx, env.RepoRoot, env.Environ, specs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(specs))
	for _, s := range specs {
		text, ok := blobs[s]
		if !ok {
			return nil, stateutil.CLIFailf("cannot read %s", s)
		}
		out[strings.TrimPrefix(s, rev+":"+dir+"/")] = text
	}
	return out, nil
}

// BacklogReworkAt is the rework state of the backlog issue id under root as the commit rev holds it, nil when it has no rework there.
func BacklogReworkAt(ctx context.Context, env guardutil.Env, reg projects.Registry, id, rev, root string) (*stateutil.ReworkState, error) {
	e := env.Normalized()
	files, err := filesAt(ctx, e, rev, store.DirFor(store.KindIssue, store.StateBacklog, id, root))
	if err != nil {
		return nil, err
	}
	text, has := files[stateutil.ReworkFile]
	doc, hasDoc := files[id+".md"]
	if !has || !hasDoc {
		return nil, nil
	}
	entries, err := stateutil.ParseRework(text)
	if err != nil {
		return nil, stateutil.CLIFailf("%s: %s does not parse: %s", id, stateutil.ReworkFile, err)
	}
	promoted := make(map[string]string)
	if specs := ReadyCheckSpecs(files, nil); len(specs) == 0 {
		if promoted, err = filesAt(ctx, e, rev, reg.PromotedDir(root, id)); err != nil {
			return nil, err
		}
	}
	hash, hasHash := "", false
	designHash, hasDesignHash := "", false
	if parts, err := query.PartsOf(id, files, promoted); err == nil {
		hash, hasHash = query.HashContract(parts), true
		if dParts, derr := query.DesignReworkPartsOf(id, files, promoted); derr == nil {
			designHash, hasDesignHash = query.HashContract(dParts), true
		}
	}
	ready := cli.LenientFront(doc)["design"] == "ready"
	st := stateutil.EvalReworkState(entries, ready, hash, hasHash, designHash, hasDesignHash, "backlog", "", stateutil.LastApprovalWhen(files[query.ApprovalFile]))
	return &st, nil
}

func collectContractParts(dir string, reg projects.Registry, issue store.Item) (map[string]string, map[string]string, bool) {
	docBytes, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(issue.Doc)))
	checkBytes, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(issue.Dir), "check.sh"))
	guessBytes, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(issue.Dir), query.GuessesFile))
	if len(guessBytes) > 0 {
		if _, err := query.ParseGuesses(string(guessBytes)); err != nil {
			return nil, nil, false
		}
	}
	specs := make(map[string]string)
	walkSpecFiles(filepath.Join(dir, filepath.FromSlash(issue.Dir), "acceptance"), "", specs)
	if len(specs) == 0 {
		walkSpecFiles(filepath.Join(dir, filepath.FromSlash(PromotedDir(reg, issue))), "", specs)
	}
	parts, err := query.BuildContract(string(docBytes), string(checkBytes), specs, string(guessBytes))
	if err != nil {
		return nil, nil, false
	}
	designParts, _ := query.BuildDesignReworkContract(string(docBytes), string(checkBytes), specs, string(guessBytes))
	return parts, designParts, true
}

func walkSpecFiles(baseDir, prefix string, out map[string]string) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		rel := name
		if prefix != "" {
			rel = prefix + "/" + name
		}
		full := filepath.Join(baseDir, name)
		if entry.IsDir() {
			walkSpecFiles(full, rel, out)
		} else if strings.HasSuffix(name, ".spec.luau") {
			if raw, rerr := os.ReadFile(full); rerr == nil {
				out[rel] = string(raw)
			}
		}
	}
}

// MutantsCarries reports whether testPlan carries Mutants: mutants.md outside code fences, or a near-miss hint.
func MutantsCarries(testPlan string) (bool, string) {
	fenced := false
	nearErr := ""
	norm := strings.ReplaceAll(strings.ReplaceAll(testPlan, "\r\n", "\n"), "\r", "\n")
	for _, raw := range strings.Split(norm, "\n") {
		trimRaw := strings.TrimSpace(raw)
		if strings.HasPrefix(trimRaw, "```") || strings.HasPrefix(trimRaw, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		noList := strings.TrimSpace(mutantListPrefixRe.ReplaceAllString(trimRaw, ""))
		if noList == MutantsLine {
			return true, ""
		}
		cleaned := strings.TrimSpace(strings.NewReplacer("`", "", "*", "").Replace(noList))
		if strings.HasPrefix(cleaned, "Mutants:") {
			nearErr = "write exactly `Mutants: mutants.md`"
		}
	}
	return false, nearErr
}

func splitMutantCells(line string) []string {
	parts := make([]string, 0)
	var buf strings.Builder
	escaped := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if escaped {
			if c == '|' {
				buf.WriteByte('|')
			} else {
				buf.WriteByte('\\')
				buf.WriteByte(c)
			}
			escaped = false
		} else if c == '\\' {
			escaped = true
		} else if c == '|' {
			parts = append(parts, buf.String())
			buf.Reset()
		} else {
			buf.WriteByte(c)
		}
	}
	if escaped {
		buf.WriteByte('\\')
	}
	parts = append(parts, buf.String())
	if len(parts) > 0 && parts[0] == "" {
		parts = parts[1:]
	}
	if len(parts) > 0 && strings.TrimSpace(parts[len(parts)-1]) == "" {
		parts = parts[:len(parts)-1]
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func isMutantSep(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		if !mutantSepCellRe.MatchString(cell) {
			return false
		}
	}
	return true
}

// MutantsRows parses the data rows of mutants.md, skipping header and separator rows.
func MutantsRows(text string) []MutantRow {
	type rawRow struct {
		cells []string
		sep   bool
	}
	rawRows := make([]rawRow, 0)
	norm := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	for _, raw := range strings.Split(norm, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "|") {
			cells := splitMutantCells(line)
			if len(cells) > 0 {
				rawRows = append(rawRows, rawRow{cells: cells, sep: isMutantSep(cells)})
			}
		}
	}
	firstSep := -1
	for i, r := range rawRows {
		if r.sep {
			firstSep = i
			break
		}
	}
	out := make([]MutantRow, 0)
	n := 0
	for i, r := range rawRows {
		if r.sep {
			continue
		}
		if firstSep >= 0 && i < firstSep {
			continue
		}
		if i == 0 && firstSep < 0 && len(r.cells) >= 2 &&
			strings.ToLower(r.cells[0]) == "rule" && strings.ToLower(r.cells[len(r.cells)-1]) == "result" {
			continue
		}
		n++
		if len(r.cells) == 4 {
			out = append(out, MutantRow{
				N:      n,
				Cells:  4,
				Rule:   r.cells[0],
				Case:   r.cells[1],
				Mutant: r.cells[2],
				Result: r.cells[3],
			})
		} else {
			cell := func(idx int) string {
				if idx < len(r.cells) {
					return r.cells[idx]
				}
				return ""
			}
			out = append(out, MutantRow{
				N:      n,
				Cells:  len(r.cells),
				Rule:   cell(0),
				Case:   cell(1),
				Mutant: cell(2),
				Result: "",
			})
		}
	}
	return out
}

// MutantsOwed reports whether at least one changed path is outside .md, *.spec.luau, and .tracker(s)/ segments.
func MutantsOwed(paths []string) bool {
	for _, p := range paths {
		if p == "" ||
			strings.HasSuffix(p, ".md") ||
			strings.HasSuffix(p, ".spec.luau") ||
			strings.Contains("/"+p, "/.tracker/") ||
			strings.Contains("/"+p, "/.trackers/") {
			continue
		}
		return true
	}
	return false
}

// MutantsRefusal enforces c0460's build-time mutant tracking rule for ./zn finish.
func MutantsRefusal(in MutantsInput) error {
	level, _ := query.ParseRiskLevel(in.Risk)
	if level == "easy" {
		return nil
	}
	if !MutantsOwed(in.Paths) {
		return nil
	}
	armed, nearErr := MutantsCarries(in.TestPlan)
	if nearErr != "" {
		return stateutil.CLIFailf("finish: %s Test plan has a misformatted Mutants line: %s (refused before mutants.md check)", in.Name, nearErr)
	}
	if !armed {
		return nil
	}
	if !in.HasFile {
		return stateutil.CLIFailf("finish: %s owes mutants.md: write one row per behavioural rule with result killed", in.Name)
	}
	parsed := MutantsRows(in.File)
	if len(parsed) == 0 {
		return stateutil.CLIFailf("finish: %s owes mutants.md: mutants.md has no table rows", in.Name)
	}
	for _, r := range parsed {
		if r.Cells != 4 {
			return stateutil.CLIFailf("finish: %s owes mutants.md: row %d has %d cells: escape `|` as `\\|`", in.Name, r.N, r.Cells)
		}
		if r.Result != "killed" {
			got := r.Result
			if got == "" {
				got = "empty"
			}
			return stateutil.CLIFailf("finish: %s owes mutants.md: row %d (%s) is %s; write a case under tests/ that kills it and set the row to killed", in.Name, r.N, r.Rule, got)
		}
	}
	return nil
}

// DoneGate returns "promoted" inside a spec run unless PICKMAN_DONE_GATE=1, else "affected".
func DoneGate(env []string) string {
	if cli.EnvLookup(env, "PICKMAN_FENCE_SPECS") == "1" && cli.EnvLookup(env, "PICKMAN_DONE_GATE") != "1" {
		return "promoted"
	}
	return "affected"
}

// EffectiveDoneGate returns the required stageproof gate mode for env and active profile prof.
func EffectiveDoneGate(env []string, prof *workprofile.Profile) stageproof.GateMode {
	if DoneGate(env) == "promoted" {
		return stageproof.GatePromoted
	}
	if prof != nil {
		return stageproof.GateMode(prof.Gate.Done)
	}
	return stageproof.GateAffected
}

// PreflightGate returns "promoted" inside a spec run unless PICKMAN_PREFLIGHT=1, else "affected".
func PreflightGate(env []string) string {
	if cli.EnvLookup(env, "PICKMAN_FENCE_SPECS") == "1" && cli.EnvLookup(env, "PICKMAN_PREFLIGHT") != "1" {
		return "promoted"
	}
	return "affected"
}

// PreflightSteps returns the ordered preflight steps run by ./zn finish; internal/cmd/preflight owns them.
func PreflightSteps() []PreflightStep { return preflight.Steps() }

// PreflightSplit delegates to preflight.Split: specs without the guard specs already green in preflight, and those.
func PreflightSplit(specs, green []string, prefix string) (remaining, satisfied []string) {
	return preflight.Split(specs, green, prefix)
}

// PreflightMergeResults delegates to preflight.MergeResults: resText with the green preflight cases of satisfied added.
func PreflightMergeResults(preText, resText string, satisfied []string) string {
	return preflight.MergeResults(preText, resText, satisfied)
}

// PreflightLabel delegates to preflight.Label.
func PreflightLabel(name, why string) string { return preflight.Label(name, why) }

// PreflightRunGoGuard delegates to preflight.RunGoGuard to execute an in-process Go guard step.
func PreflightRunGoGuard(ctx context.Context, env guardutil.Env, step PreflightStep) int {
	return preflight.RunGoGuard(ctx, env, step)
}

// LifecycleWho delegates to stateutil.Who to resolve the live provenance actor and optional ZN_VIA.
func LifecycleWho(ctx context.Context, env guardutil.Env, opts map[string][]string) (actor, via string, err error) {
	e := env.Normalized()
	return stateutil.Who(ctx, e.RepoRoot, e.Environ, opts)
}

// LifecycleCheck delegates to stateutil.CheckRecord to verify an existing provenance.md before mutating.
func LifecycleCheck(dir, itemDir string) error {
	return stateutil.CheckRecord(dir, itemDir)
}

// LifecycleAppend delegates to stateutil.AppendAndStage to append and stage one provenance.md row.
func LifecycleAppend(ctx context.Context, env guardutil.Env, itemDir, id, event, actor, detail string) error {
	e := env.Normalized()
	return stateutil.AppendAndStage(ctx, e.RepoRoot, e.Environ, itemDir, id, event, actor, detail)
}
