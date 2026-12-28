package query

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// Guesses and approval file name constants.
const (
	GuessesFile  = trackerfmt.GuessesFile
	ApprovalFile = trackerfmt.ApprovalFile
)

// Guess describes one recorded entry in an issue's guesses.md file.
type Guess = trackerfmt.Guess

// ApprovalRow describes one recorded approval row in approval.md.
type ApprovalRow = trackerfmt.ApprovalRow

// ApprovalVerdict summarizes whether an issue's latest approval.md row still matches its contract.
type ApprovalVerdict = trackerfmt.ApprovalVerdict

// OrderMember describes a raft member and its depends_on IDs for stack ordering.
type OrderMember = trackerfmt.OrderMember

var (
	approvalHexRe  = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	approvalHeader = trackerfmt.ApprovalHeader
)

// ParseGuesses parses and validates an issue's guesses.md text matching guesses.luau.
func ParseGuesses(text string) ([]Guess, error) {
	return trackerfmt.ParseGuesses(text)
}

// RenderGuesses serializes list into the canonical guesses.md format.
func RenderGuesses(list []Guess) string {
	return trackerfmt.RenderGuesses(list)
}

// AppendGuess validates and appends one guess entry to existing guesses.md text, returning the updated file and assigned ID.
func AppendGuess(existing, step, when, open, chose, why string) (text string, id string, err error) {
	return trackerfmt.AppendGuess(existing, step, when, open, chose, why)
}

// AppendSubstitutionGuess appends a deduplicated model-substitution guess for (step, needed, standInAlias, modelID).
func AppendSubstitutionGuess(existing, step, when, activity, needed, standInAlias, modelID string) (text string, id string, added bool, err error) {
	return trackerfmt.AppendSubstitutionGuess(existing, step, when, activity, needed, standInAlias, modelID)
}

// ActiveGuesses returns only guesses whose MovedTo field is empty.
func ActiveGuesses(list []Guess) []Guess {
	return trackerfmt.ActiveGuesses(list)
}

// CountActiveGuesses returns the number of guesses whose MovedTo field is empty.
func CountActiveGuesses(list []Guess) int {
	return trackerfmt.CountActiveGuesses(list)
}

// GuessesExtend reports whether after preserves every guess in before unchanged (allowing MovedTo "" -> target only).
func GuessesExtend(before, after []Guess) (ok bool, lostID string) {
	return trackerfmt.GuessesExtend(before, after)
}

// NormalizeContractText normalizes CR/CRLF line endings to LF and ensures a trailing LF on non-empty text.
func NormalizeContractText(text string) string {
	return trackerfmt.NormalizeContractText(text)
}

// CanonCheckSh normalizes check.sh text and strips lifecycle state segments from tracker paths.
func CanonCheckSh(text string) string {
	return trackerfmt.CanonCheckSh(text)
}

func sortContractNames(names []string) {
	trackerfmt.SortContractNames(names)
}

// ContractHeads lists the three document sections the approval contract hashes, in order.
func ContractHeads() []string {
	return trackerfmt.ContractHeads()
}

// DisplayHeads lists the five displayed document sections used for UI rendering, fenced-heading checks, and design-rework detection.
func DisplayHeads() []string {
	return trackerfmt.DisplayHeads()
}

// ContractSection returns the body of the `## heading` section of doc (normalized), by the contract's own rule: up to the next line that starts with `## `.
func ContractSection(doc, heading string) string {
	return trackerfmt.ContractSection(doc, heading)
}

// BuildContract constructs the canonical approval contract parts map using the three hashed sections (Problem, Solution, Acceptance criteria).
func BuildContract(doc, checkSh string, specs map[string]string, guessesText string) (map[string]string, error) {
	return trackerfmt.BuildContract(doc, checkSh, specs, guessesText)
}

// BuildDesignReworkContract constructs the 5-section parts map (DisplayHeads) used only for --stage design rework detection.
func BuildDesignReworkContract(doc, checkSh string, specs map[string]string, guessesText string) (map[string]string, error) {
	return trackerfmt.BuildDesignReworkContract(doc, checkSh, specs, guessesText)
}

// HashContract computes the canonical SHA-256 hex digest over all contract parts.
func HashContract(parts map[string]string) string {
	return trackerfmt.HashContract(parts)
}

// PartHashes returns the SHA-256 hex digest of each individual part in parts.
func PartHashes(parts map[string]string) map[string]string {
	return trackerfmt.PartHashes(parts)
}

func decodeApprovalParts(cell string) (map[string]string, error) {
	rows, err := trackerfmt.ParseApproval(trackerfmt.ApprovalHeader + "2026-01-01T00:00:00Z\tx\t" + strings.Repeat("0", 64) + "\t" + cell + "\n")
	if err != nil {
		return nil, err
	}
	return rows[0].Parts, nil
}

// ParseApproval parses an approval.md file into its ordered approval rows.
func ParseApproval(text string) ([]ApprovalRow, error) {
	return trackerfmt.ParseApproval(text)
}

// ChangedParts returns the part names whose hashes differ from row, in canonical contract order.
func ChangedParts(row ApprovalRow, parts map[string]string) []string {
	return trackerfmt.ChangedParts(row, parts)
}

// walkSpecs reads every *.spec.luau under dir/rel into out, keyed by its path under rel, and returns their paths under dir, sorted.
func walkSpecs(dir, rel string, out map[string]string) ([]string, error) {
	base := filepath.Join(dir, filepath.FromSlash(rel))
	if !isDir(base) {
		return nil, nil
	}
	var paths []string
	var walk func(prefix string) error
	walk = func(prefix string) error {
		entries, err := os.ReadDir(filepath.Join(base, filepath.FromSlash(prefix)))
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := path.Join(prefix, e.Name())
			full := filepath.Join(base, filepath.FromSlash(name))
			switch {
			case isDir(full):
				if err := walk(name); err != nil {
					return err
				}
			case isFile(full) && strings.HasSuffix(e.Name(), specSuffix):
				raw, err := os.ReadFile(full)
				if err != nil {
					return err
				}
				out[name] = string(raw)
				paths = append(paths, rel+"/"+name)
			}
		}
		return nil
	}
	err := walk("")
	return paths, err
}

func readIfFile(path string) (text string, ok bool, err error) {
	if !isFile(path) {
		return "", false, nil
	}
	raw, err := os.ReadFile(path)
	return string(raw), err == nil, err
}

func collectContractInputs(dir string, reg projects.Registry, item store.Item) (doc, checkSh string, specs map[string]string, guessText string, paths []string, err error) {
	at := func(rel string) string { return filepath.Join(dir, filepath.FromSlash(rel)) }
	paths = []string{item.Doc}
	doc, _, err = readIfFile(at(item.Doc))
	if err != nil {
		return "", "", nil, "", paths, err
	}
	checkRel := item.Dir + "/check.sh"
	var ok bool
	checkSh, ok, err = readIfFile(at(checkRel))
	if err != nil {
		return "", "", nil, "", paths, err
	}
	if ok {
		paths = append(paths, checkRel)
	}
	specs = make(map[string]string)
	found, err := walkSpecs(dir, item.Dir+"/acceptance", specs)
	if err == nil && len(specs) == 0 {
		found, err = walkSpecs(dir, reg.PromotedDir(item.Root, item.ID), specs)
	}
	paths = append(paths, found...)
	if err != nil {
		return "", "", nil, "", paths, err
	}
	guessRel := item.Dir + "/" + GuessesFile
	guessText, ok, err = readIfFile(at(guessRel))
	if err != nil {
		return "", "", nil, "", paths, err
	}
	if ok {
		paths = append(paths, guessRel)
		if _, err := ParseGuesses(guessText); err != nil {
			return "", "", nil, "", paths, fmt.Errorf("%s: %w", guessRel, err)
		}
	}
	return doc, checkSh, specs, guessText, paths, nil
}

// CollectContract reads item's contract from the checkout at dir: its parts, and the repo-relative paths of the files that make
// them, which are returned also when the parts cannot be built.
func CollectContract(dir string, reg projects.Registry, item store.Item) (parts map[string]string, paths []string, err error) {
	doc, checkSh, specs, guessText, paths, err := collectContractInputs(dir, reg, item)
	if err != nil {
		return nil, paths, err
	}
	parts, err = BuildContract(doc, checkSh, specs, guessText)
	return parts, paths, err
}

// CollectContracts reads item's 3-section approval contract and 5-section design-rework contract in one fail-closed pass.
func CollectContracts(dir string, reg projects.Registry, item store.Item) (parts, designParts map[string]string, paths []string, err error) {
	doc, checkSh, specs, guessText, paths, err := collectContractInputs(dir, reg, item)
	if err != nil {
		return nil, nil, paths, err
	}
	parts, err = BuildContract(doc, checkSh, specs, guessText)
	if err != nil {
		return nil, nil, paths, err
	}
	designParts, err = BuildDesignReworkContract(doc, checkSh, specs, guessText)
	if err != nil {
		return nil, nil, paths, err
	}
	return parts, designParts, paths, nil
}

// CheckApproval evaluates item's approval.md against its on-disk contract parts.
func CheckApproval(dir string, reg projects.Registry, item store.Item) (*ApprovalVerdict, error) {
	parts, _, err := CollectContract(dir, reg, item)
	if err != nil {
		return nil, err
	}
	rawApproval, ok, err := readIfFile(filepath.Join(dir, filepath.FromSlash(item.Dir), ApprovalFile))
	if err != nil {
		return nil, err
	}
	v := trackerfmt.EvalApproval(rawApproval, ok, parts)
	return &v, nil
}

// OrderSection returns the trimmed body of the `## Order & dependencies` section of doc.
func OrderSection(doc string) string {
	return trackerfmt.OrderSection(doc)
}

// OrderProblem validates a raft's Order & dependencies text for non-member IDs, repeated IDs, and bad dep order.
func OrderProblem(raftID, orderSection string, members []OrderMember) error {
	return trackerfmt.OrderProblem(raftID, orderSection, members)
}

// OrderMembers validates a raft's Order section and orders all members matching stack.luau:order.
func OrderMembers(raftID, orderSection string, members []OrderMember) ([]string, error) {
	return trackerfmt.OrderMembers(raftID, orderSection, members)
}

// RunGuesses prints each target issue's guesses and approval state, or validates guesses.md syntax with --check.
func RunGuesses(ctx context.Context, pos []string, flagOpts map[string][]string, opts Options) error {
	opts = opts.normalized()
	for _, k := range sortedMapKeys(flagOpts) {
		if k != "--check" {
			return cliFail(fmt.Sprintf("usage: guesses <issue-id|R-id> [--check] (unknown option %s)", k))
		}
	}
	if len(pos) != 1 {
		return cliFail("usage: guesses <issue-id|R-id> [--check]")
	}
	tracker, err := store.OpenTracker(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	target, err := tracker.Get(pos[0])
	if err != nil {
		return engineErr(err)
	}

	var issues []store.Item
	if target.Kind == store.KindRaft {
		members, err := tracker.Members(target.ID)
		if err != nil {
			return engineErr(err)
		}
		byID := make(map[string]store.Item, len(members))
		specs := make([]OrderMember, 0, len(members))
		for _, m := range members {
			byID[m.ID] = m
			raw, rerr := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(m.Doc)))
			if rerr != nil {
				return engineErr(rerr)
			}
			fm := cli.LenientFront(string(raw))
			specs = append(specs, OrderMember{
				ID:        m.ID,
				DependsOn: frontmatter.IDList(fm["depends_on"]),
			})
		}
		raftRaw, err := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(target.Doc)))
		if err != nil {
			return engineErr(err)
		}
		orderSec := trackerfmt.OrderSection(string(raftRaw))
		orderedIDs, oerr := OrderMembers(target.ID, orderSec, specs)
		if oerr != nil {
			return cliFail(oerr.Error())
		}
		issues = make([]store.Item, 0, len(orderedIDs))
		for _, id := range orderedIDs {
			if it, ok := byID[id]; ok {
				issues = append(issues, it)
			}
		}
	} else {
		issues = []store.Item{*target}
	}

	checkOnly := len(flagOpts["--check"]) > 0
	absPaths := cli.EnvLookup(opts.Env, "ZN_ABSOLUTE_PATHS") == "1"
	bad := false

	for _, issue := range issues {
		relPath := issue.Dir + "/" + GuessesFile
		fullPath := filepath.Join(opts.Dir, filepath.FromSlash(relPath))
		var text string
		hasFile := isFile(fullPath)
		var list []Guess
		var problem string
		if hasFile {
			raw, err := os.ReadFile(fullPath)
			if err != nil {
				return engineErr(err)
			}
			text = string(raw)
			parsed, perr := ParseGuesses(text)
			if perr != nil {
				problem = perr.Error()
			} else {
				list = parsed
			}
		}
		if checkOnly {
			if problem != "" {
				shown := relPath
				if absPaths {
					shown = cli.CallerPath(opts.Dir, opts.Env, relPath)
				}
				fmt.Fprintf(opts.Stderr, "%s: %s\n", shown, problem)
				bad = true
			}
			continue
		}

		state := "not approved"
		if problem != "" {
			state = fmt.Sprintf("unreadable (%s)", problem)
		} else {
			verdict, _ := CheckApproval(opts.Dir, tracker.Registry, issue)
			if verdict != nil {
				switch verdict.State {
				case "holds":
					state = "approved"
				case "changed":
					state = fmt.Sprintf("changed since approval (%s)", strings.Join(verdict.Changed, ", "))
				}
			}
		}
		activeCount := CountActiveGuesses(list)
		movedCount := len(list) - activeCount
		if movedCount > 0 {
			fmt.Fprintf(opts.Stdout, "%s: %d guesses (%d moved), %s\n", issue.ID, activeCount, movedCount, state)
		} else {
			fmt.Fprintf(opts.Stdout, "%s: %d guesses, %s\n", issue.ID, activeCount, state)
		}
		if hasFile && problem == "" {
			for _, line := range strings.Split(text, "\n") {
				if strings.HasPrefix(line, "- ") {
					fmt.Fprintln(opts.Stdout, line)
				}
			}
		}
		if issue.State == store.StateActive {
			if sum, revName, serr := CollectAcceptanceSummary(ctx, opts.Dir, opts.Env, tracker, issue, "", "HEAD", 0); serr == nil {
				for _, line := range trackerfmt.FormatAcceptanceSummary(sum, revName) {
					fmt.Fprintln(opts.Stdout, line)
				}
			}
		}
	}

	if bad {
		return silentFailError{}
	}
	return nil
}
