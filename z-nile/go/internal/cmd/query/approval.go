package query

import (
	"errors"
	"fmt"
	"strings"

	"znile/internal/trackerfmt"
)

// How the last row of an approval.md stands against an issue's contract now.
const (
	// ApprovalHolds is the whole contract as it was approved.
	ApprovalHolds = "holds"
	// ApprovalGuesses is a contract that differs only in its guesses: one was recorded since the approval.
	ApprovalGuesses = "guesses"
	// ApprovalStale is any other difference, or a text that does not parse.
	ApprovalStale = "stale"
)

const specSuffix = ".spec.luau"

func partsOf(id string, files, promoted map[string]string, build func(string, string, map[string]string, string) (map[string]string, error)) (map[string]string, error) {
	specs := make(map[string]string)
	for rel, text := range files {
		if name, ok := strings.CutPrefix(rel, "acceptance/"); ok && strings.HasSuffix(name, specSuffix) && name != specSuffix {
			specs[name] = text
		}
	}
	if len(specs) == 0 {
		for rel, text := range promoted {
			if strings.HasSuffix(rel, specSuffix) {
				specs[rel] = text
			}
		}
	}
	if text, ok := files[GuessesFile]; ok {
		if _, err := ParseGuesses(text); err != nil {
			return nil, fmt.Errorf("%s: %w", GuessesFile, err)
		}
	}
	return build(files[id+".md"], files["check.sh"], specs, files[GuessesFile])
}

// PartsOf builds an issue's 3-section approval contract from the files of its folder (path relative to it -> text). Its specs are the
// ones under acceptance/, or, when it has none there, the promoted .spec.luau files.
func PartsOf(id string, files, promoted map[string]string) (map[string]string, error) {
	return partsOf(id, files, promoted, BuildContract)
}

// DesignReworkPartsOf builds an issue's 5-section design-rework contract from the files of its folder, filtering promoted files to
// .spec.luau and validating guesses.md identically to PartsOf.
func DesignReworkPartsOf(id string, files, promoted map[string]string) (map[string]string, error) {
	return partsOf(id, files, promoted, BuildDesignReworkContract)
}

// ApprovalStanding is how the last row of an approval.md stands against parts.
func ApprovalStanding(text string, parts map[string]string) string {
	rows, err := ParseApproval(text)
	if err != nil {
		return ApprovalStale
	}
	diff := ChangedParts(rows[len(rows)-1], parts)
	switch {
	case len(diff) == 0:
		return ApprovalHolds
	case len(diff) == 1 && diff[0] == "guesses":
		return ApprovalGuesses
	}
	return ApprovalStale
}

// EncodePartHashes writes the hashes of a contract's parts as one cell, in contract order.
func EncodePartHashes(hashes map[string]string) (string, error) {
	if len(hashes) == 0 {
		return "", errors.New("parts is empty")
	}
	names := sortedMapKeys(hashes)
	sortContractNames(names)
	cells := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" || strings.ContainsAny(name, "=;\r\n") {
			return "", fmt.Errorf("part name cannot be written: %q", name)
		}
		if !approvalHexRe.MatchString(hashes[name]) {
			return "", fmt.Errorf("part %s has no sha256", name)
		}
		cells = append(cells, name+"="+hashes[name])
	}
	return strings.Join(cells, ";"), nil
}

// DecodePartHashes reads what EncodePartHashes wrote.
func DecodePartHashes(cell string) (map[string]string, error) { return decodeApprovalParts(cell) }

// DifferentParts names the parts whose hashes differ between was and now, in contract order.
func DifferentParts(was, now map[string]string) []string {
	return trackerfmt.DifferentParts(was, now)
}

// RenderApproval writes approval rows as an approval.md.
func RenderApproval(rows []ApprovalRow) (string, error) {
	var b strings.Builder
	b.WriteString(approvalHeader)
	for _, row := range rows {
		cell, err := EncodePartHashes(row.Parts)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\n", row.When, row.Who, row.Hash, cell)
	}
	return b.String(), nil
}

// ResealApproval records the last row of an approval.md again for parts, after a rewrite that changed only ids: when and who stay.
// standing is how the row stood before it. A row that held gets every new hash. One that differed in its guesses keeps the hash it
// has for them and for the whole, so the guess that was never approved still reads as a difference.
func ResealApproval(text string, parts map[string]string, standing string) (string, error) {
	rows, err := ParseApproval(text)
	if err != nil {
		return "", err
	}
	last := &rows[len(rows)-1]
	hashes := PartHashes(parts)
	if standing == ApprovalGuesses {
		if was, ok := last.Parts["guesses"]; ok {
			hashes["guesses"] = was
		} else {
			delete(hashes, "guesses")
		}
	} else {
		last.Hash = HashContract(parts)
	}
	last.Parts = hashes
	return RenderApproval(rows)
}

// ApprovalModeOrder re-exports trackerfmt.ApprovalModeOrder.
var ApprovalModeOrder = trackerfmt.ApprovalModeOrder

// ApprovalWaitInput re-exports trackerfmt.ApprovalWaitInput.
type ApprovalWaitInput = trackerfmt.ApprovalWaitInput

// ApprovalWaitVerdict re-exports trackerfmt.ApprovalWaitVerdict.
type ApprovalWaitVerdict = trackerfmt.ApprovalWaitVerdict

// ZeroApprovalMember re-exports trackerfmt.ZeroApprovalMember.
type ZeroApprovalMember = trackerfmt.ZeroApprovalMember

// ZeroApprovalDigest re-exports trackerfmt.ZeroApprovalDigest.
type ZeroApprovalDigest = trackerfmt.ZeroApprovalDigest

// ParseApprovalMode re-exports trackerfmt.ParseApprovalMode.
func ParseApprovalMode(value string) (string, error) {
	return trackerfmt.ParseApprovalMode(value)
}

// ApprovalRank re-exports trackerfmt.ApprovalRank.
func ApprovalRank(mode string) int {
	return trackerfmt.ApprovalRank(mode)
}

// DefaultApprovalMode re-exports trackerfmt.DefaultApprovalMode.
func DefaultApprovalMode(risk, issueType string) string {
	return trackerfmt.DefaultApprovalMode(risk, issueType)
}

// ResolveApprovalMode re-exports trackerfmt.ResolveApprovalMode.
func ResolveApprovalMode(explicit, risk, issueType string, preCodeOff bool) (string, error) {
	return trackerfmt.ResolveApprovalMode(explicit, risk, issueType, preCodeOff)
}

// StrictestApproval re-exports trackerfmt.StrictestApproval.
func StrictestApproval(modes []string) string {
	return trackerfmt.StrictestApproval(modes)
}

// EffectiveApprovalFloor re-exports trackerfmt.EffectiveApprovalFloor.
func EffectiveApprovalFloor(originMode, localMode string) string {
	return trackerfmt.EffectiveApprovalFloor(originMode, localMode)
}

// IsBuiltLayer re-exports trackerfmt.IsBuiltLayer.
func IsBuiltLayer(onlyStart bool, commits int) bool {
	return trackerfmt.IsBuiltLayer(onlyStart, commits)
}

// ApprovalDowngradeProblem re-exports trackerfmt.ApprovalDowngradeProblem.
func ApprovalDowngradeProblem(id, oldMode, newMode, doc string) string {
	return trackerfmt.ApprovalDowngradeProblem(id, oldMode, newMode, doc)
}

// ApprovalRaisedBy re-exports trackerfmt.ApprovalRaisedBy.
func ApprovalRaisedBy(reviews []string, currentModes map[string]string) (map[string]string, string) {
	return trackerfmt.ApprovalRaisedBy(reviews, currentModes)
}

// EvalApprovalWaiting re-exports trackerfmt.EvalApprovalWaiting.
func EvalApprovalWaiting(in ApprovalWaitInput) ApprovalWaitVerdict {
	return trackerfmt.EvalApprovalWaiting(in)
}

// FormatZeroApprovalDigest re-exports trackerfmt.FormatZeroApprovalDigest.
func FormatZeroApprovalDigest(d ZeroApprovalDigest) string {
	return trackerfmt.FormatZeroApprovalDigest(d)
}
