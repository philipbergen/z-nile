package stateutil

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// ReworkFile is the canonical filename for owner rework records.
const ReworkFile = guardutil.ReworkFile

// ReworkStages lists the valid stages for a rework.md entry.
var ReworkStages = guardutil.ReworkStages

// ReworkEntry aliases guardutil's canonical parsed rework.md entry.
type ReworkEntry = guardutil.ReworkEntry

// NewReworkEntry aliases guardutil's canonical append-entry input.
type NewReworkEntry = guardutil.NewReworkEntry

// ReworkState summarizes which rework.md entries remain open against an issue's current state.
type ReworkState = trackerfmt.ReworkState

// ParseRework delegates to guardutil.ParseRework (single reader per format).
func ParseRework(text string) ([]ReworkEntry, error) {
	return guardutil.ParseRework(text)
}

// RenderRework delegates to guardutil.RenderRework.
func RenderRework(entries []ReworkEntry) string {
	return guardutil.RenderRework(entries)
}

// AppendRework delegates to guardutil.AppendRework.
func AppendRework(existing string, item NewReworkEntry) (string, int, error) {
	return guardutil.AppendRework(existing, item)
}

// SendbackAppendOnly validates that content strictly appends one entry to existing rework.md and returns its stage.
func SendbackAppendOnly(existing string, hasExisting bool, content string) (string, error) {
	var old []ReworkEntry
	if hasExisting && existing != "" {
		parsed, err := ParseRework(existing)
		if err != nil {
			return "", fmt.Errorf("existing %s does not parse: %s", ReworkFile, err.Error())
		}
		old = parsed
	}
	now, err := ParseRework(content)
	if err != nil {
		return "", fmt.Errorf("new %s does not parse: %s", ReworkFile, err.Error())
	}
	if len(now) != len(old)+1 {
		return "", fmt.Errorf("rework.md must append exactly one entry (had %d, got %d)", len(old), len(now))
	}
	for i := range old {
		if old[i] != now[i] {
			return "", fmt.Errorf("rework.md entry W%d changed: rework.md is append-only", i+1)
		}
	}
	return now[len(now)-1].Stage, nil
}

var (
	reworkNewStampRe = regexp.MustCompile(`^new-[a-z]+-[a-z]+-[a-z]+$`)
	reworkSpecRelRe  = regexp.MustCompile(`^acceptance/.+\.spec\.luau$`)
)

// SendbackDocGuard validates a companion <id>.md edit published alongside an idea/design rework.md append.
func SendbackDocGuard(existing, content string) string {
	if ClosedDoc(existing) {
		return "a closed issue's document is never reworked"
	}
	if ClosedDoc(content) {
		return "a rework never closes an issue"
	}
	before, okB := parseRawFrontParts(existing)
	after, okA := parseRawFrontParts(content)
	if !okB || !okA {
		return "rework document has malformed frontmatter"
	}
	if before.body != after.body {
		return "a rework changes only design: and status: in the frontmatter (body must stay identical)"
	}
	nonStatusDesign := func(lines []string) []string {
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.HasPrefix(line, "status:") || strings.HasPrefix(line, "design:") {
				continue
			}
			kept = append(kept, line)
		}
		return kept
	}
	if !slices.Equal(nonStatusDesign(before.lines), nonStatusDesign(after.lines)) {
		return "a rework changes only design: and status: in the frontmatter"
	}
	if after.keys["design"] != "draft" {
		return fmt.Sprintf("rework must set design: draft, got %q", after.keys["design"])
	}
	prevState, _ := cli.ParseStatus(before.keys["status"])
	nextStatus := after.keys["status"]
	if prevState == "preparing" {
		if nextStatus != before.keys["status"] {
			return "rework must preserve an existing preparing status stamp"
		}
	} else {
		if !reworkNewStampRe.MatchString(nextStatus) {
			return fmt.Sprintf("rework must stamp status: new-<three words>, got %q", nextStatus)
		}
	}
	return ""
}

// MaxIdeaN returns the highest W number among idea-stage rework entries.
func MaxIdeaN(entries []ReworkEntry) (int, bool) {
	return trackerfmt.MaxIdeaN(entries)
}

// NextISO steps a YYYY-MM-DDTHH:MM:SSZ UTC timestamp forward by one second.
func NextISO(iso string) string {
	return trackerfmt.NextISO(iso)
}

// AfterISO returns a UTC timestamp strictly greater than floor when floor is non-empty.
func AfterISO(now, floor string) string {
	return trackerfmt.AfterISO(now, floor)
}

// EntryOpen reports whether one rework entry remains open against the item's design, 3-section contract hash, 5-section design-rework hash, and layer state.
func EntryOpen(entry ReworkEntry, designReady bool, contractHash string, hasContractHash bool, designHash string, hasDesignHash bool, layerState, finishPatchID string) bool {
	return trackerfmt.EntryOpen(entry, designReady, contractHash, hasContractHash, designHash, hasDesignHash, layerState, finishPatchID)
}

// LastApprovalWhen returns the UTC timestamp of the newest approval.md row, or "" when absent or unparseable.
func LastApprovalWhen(approvalText string) string {
	return trackerfmt.LastApprovalWhen(approvalText)
}

// EvalReworkState evaluates all rework.md entries against current design, 3-section contract hash, 5-section design-rework hash, layer state, and latest approval.
func EvalReworkState(entries []ReworkEntry, designReady bool, contractHash string, hasContractHash bool, designHash string, hasDesignHash bool, layerState, finishPatchID, lastApprovalWhen string) ReworkState {
	return trackerfmt.EvalReworkState(entries, designReady, contractHash, hasContractHash, designHash, hasDesignHash, layerState, finishPatchID, lastApprovalWhen)
}

// FormatReworkSummary formats one rework entry for user-facing refusal or status output.
func FormatReworkSummary(entry ReworkEntry) string {
	return trackerfmt.FormatReworkSummary(entry)
}

// FormatReworkOpenList formats all open rework entries separated by "; ".
func FormatReworkOpenList(entries []ReworkEntry) string {
	return trackerfmt.FormatReworkOpenList(entries)
}

func treePartsWith(ctx context.Context, cwd string, env []string, id, itemDir string, paths []string, read func(string) (string, bool, error), build func(doc, checkSh string, specs map[string]string, guessesText string) (map[string]string, error)) (map[string]string, error) {
	folder := TreeFolderFiles(paths, read, itemDir)
	specs := make(map[string]string)
	for rel, body := range folder {
		if reworkSpecRelRe.MatchString(rel) {
			specs[strings.TrimPrefix(rel, "acceptance/")] = body
		}
	}
	if len(specs) == 0 {
		if reg, err := projects.AtEnv(ctx, cwd, env, "origin/main"); err == nil {
			if root, _, ok := projects.RootOf(itemDir, reg.Roots()); ok {
				dest := reg.PromotedDir(root, id)
				for rel, body := range TreeFolderFiles(paths, read, dest) {
					if strings.HasSuffix(rel, ".spec.luau") {
						specs[rel] = body
					}
				}
			}
		}
	}
	doc := folder[id+".md"]
	checkSh := folder["check.sh"]
	guessesText := folder[query.GuessesFile]
	if guessesText != "" {
		if _, err := query.ParseGuesses(guessesText); err != nil {
			return nil, fmt.Errorf("%s/%s: %s", itemDir, query.GuessesFile, err.Error())
		}
	}
	return build(doc, checkSh, specs, guessesText)
}

// TreeParts builds canonical 3-section approval contract parts for an issue folder inside a publish snapshot.
func TreeParts(ctx context.Context, cwd string, env []string, id, itemDir string, paths []string, read func(string) (string, bool, error)) (map[string]string, error) {
	return treePartsWith(ctx, cwd, env, id, itemDir, paths, read, query.BuildContract)
}

// TreeDesignReworkParts builds 5-section design-rework contract parts for an issue folder inside a publish snapshot.
func TreeDesignReworkParts(ctx context.Context, cwd string, env []string, id, itemDir string, paths []string, read func(string) (string, bool, error)) (map[string]string, error) {
	return treePartsWith(ctx, cwd, env, id, itemDir, paths, read, query.BuildDesignReworkContract)
}

// IdeaRecaptured reports whether the newest idea rework in entries has been re-captured on head (default origin/main).
func IdeaRecaptured(ctx context.Context, dir string, env []string, id string, entries []ReworkEntry, originDesignReady bool, originContractHash string, hasHash bool, head string) (bool, int, bool) {
	maxIdeaN, ok := MaxIdeaN(entries)
	if !ok {
		return true, 0, false
	}
	var maxEntry *ReworkEntry
	for i := range entries {
		if entries[i].N == maxIdeaN {
			cp := entries[i]
			maxEntry = &cp
			break
		}
	}
	if maxEntry == nil {
		return true, 0, false
	}
	ref := head
	if ref == "" {
		ref = "origin/main"
	}
	commits, _, okTrail := guardutil.ReadTrail(ctx, dir, env, "issues", id, func(name string) bool {
		return name == id+".md" || name == ReworkFile
	}, ref, nil, false)
	if okTrail && len(commits) > 0 {
		reworkSubj := fmt.Sprintf("tracker: rework %s idea W%d", id, maxIdeaN)
		for _, c := range commits {
			if c.Status != "D" && slices.Contains(guardutil.NamedIDs(c.Subject), id) {
				return true, maxIdeaN, true
			}
			if c.Subject == reworkSubj {
				return false, maxIdeaN, true
			}
		}
	}
	return !EntryOpen(*maxEntry, originDesignReady, originContractHash, hasHash, "", false, "backlog", ""), maxIdeaN, true
}

// ReadOriginRework reads and parses rework.md for id across origin/main's roots (active and backlog).
func ReadOriginRework(ctx context.Context, dir string, env []string, id, ref string) ([]ReworkEntry, string, error) {
	atRef := ref
	if atRef == "" {
		atRef = "origin/main"
	}
	var roots []string
	if reg, err := projects.AtEnv(ctx, dir, env, atRef); err == nil {
		roots = reg.Roots()
	} else if localReg, lerr := projects.Load(dir); lerr == nil {
		roots = localReg.Roots()
	}
	for _, r := range roots {
		for _, st := range []store.State{store.StateActive, store.StateBacklog} {
			d := store.DirFor(store.KindIssue, st, id, r)
			shown, _, code, err := cli.GitRun(ctx, dir, env, "show", atRef+":"+d+"/"+ReworkFile)
			if err == nil && code == 0 {
				entries, perr := ParseRework(shown)
				if perr != nil {
					return nil, "", CLIFailf("%s: %s does not parse: %s", id, ReworkFile, perr.Error())
				}
				return entries, shown, nil
			}
		}
	}
	return nil, "", nil
}

var contractHashRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ResealRework moves idea entries rejecting oldContractHash to newContractHash and design entries rejecting oldDesignHash to
// newDesignHash, after a rewrite that changed only ids. Each stage is checked independently so a Design-only rewrite still reseals
// design entries when the 3-section contract hash is unchanged. It returns false when nothing changed. Code entries stay untouched.
func ResealRework(text, oldContractHash, newContractHash, oldDesignHash, newDesignHash string) (string, bool) {
	contractOK := oldContractHash != "" && oldContractHash != newContractHash && contractHashRe.MatchString(newContractHash)
	designOK := oldDesignHash != "" && oldDesignHash != newDesignHash && contractHashRe.MatchString(newDesignHash)
	if !contractOK && !designOK {
		return "", false
	}
	entries, err := ParseRework(text)
	if err != nil {
		return "", false
	}
	changed := false
	for i := range entries {
		e := &entries[i]
		if e.Stage == "idea" && contractOK && e.Rejected == oldContractHash {
			e.Rejected = newContractHash
			changed = true
		} else if e.Stage == "design" && designOK && e.Rejected == oldDesignHash {
			e.Rejected = newDesignHash
			changed = true
		}
	}
	if !changed {
		return "", false
	}
	return RenderRework(entries), true
}
