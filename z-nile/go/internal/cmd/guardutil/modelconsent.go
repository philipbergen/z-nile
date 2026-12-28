package guardutil

import (
	"fmt"
	"strings"

	"znile/internal/trackerfmt"
)

// ConsentFile and ConsentTitle identify the model consent ledger on main.
const (
	ConsentFile  = trackerfmt.ConsentFile
	ConsentTitle = trackerfmt.ConsentTitle
)

// ConsentHeader lists the tab-separated column names of model-consent.md.
var ConsentHeader = trackerfmt.ConsentHeader

// ConsentRow describes one recorded human consent row from model-consent.md.
type ConsentRow = trackerfmt.ConsentRow

// ConsentGap describes one missing alias tier on a CLI and whether a one-step-down stand-in is eligible.
type ConsentGap struct {
	CLI          string
	Kind         string
	Needed       string
	StandInAlias string
	StandInIDs   []string
	Eligible     bool
	Reason       string
}

// ParseConsent parses and validates model-consent.md text against the canonical TSV schema.
func ParseConsent(text, path string) ([]ConsentRow, error) {
	return trackerfmt.ParseConsent(text, path)
}

// RenderConsent renders rows into canonical model-consent.md TSV text.
func RenderConsent(rows []ConsentRow) (string, error) {
	return trackerfmt.RenderConsent(rows)
}

// LatestConsent returns the newest ConsentRow matching cliName, kind, and needed, or nil when none matches.
func LatestConsent(rows []ConsentRow, cliName, kind, needed string) *ConsentRow {
	return trackerfmt.LatestConsent(rows, cliName, kind, needed)
}

// ValidateConsentEdit enforces append-only, non-empty, no-CR, and optional CLI-scoped ledger updates.
func ValidateConsentEdit(oldText string, hasOld bool, newText, path, requireCLI string) error {
	return trackerfmt.ValidateConsentEdit(oldText, hasOld, newText, path, requireCLI)
}

// LoadConsentAt reads and parses model-consent.md via read; missing returns an empty slice, malformed fails closed.
func LoadConsentAt(read func(rel string) (string, bool)) ([]ConsentRow, error) {
	text, ok := read(ConsentFile)
	if !ok {
		return []ConsentRow{}, nil
	}
	return ParseConsent(text, ConsentFile)
}

// ComputeGaps lists every missing alias tier for cliName in deterministic order (writing then review, xlight..ultra).
func ComputeGaps(layers []ModelsLayer, cliName string) ([]ConsentGap, error) {
	cfg, err := Config(layers)
	if err != nil {
		return nil, err
	}
	if cfg.Legacy {
		return []ConsentGap{}, nil
	}
	var defPtr *CliDef
	if d, ok := cfg.CLIs[cliName]; ok {
		defPtr = &d
	}
	gaps := make([]ConsentGap, 0)
	for _, kind := range []string{"writing", "review"} {
		isReview := kind == "review"
		for _, needed := range Aliases {
			if levelOf(cliName, defPtr, cfg.Catalog, Setting{Alias: needed}, isReview) != nil {
				continue
			}
			gap := ConsentGap{
				CLI:    cliName,
				Kind:   kind,
				Needed: needed,
			}
			switch {
			case !SessionReadCLIs[cliName]:
				gap.Reason = fmt.Sprintf("%s has no verified session-file reader and cannot use consented substitutes", cliName)
			case aliasRank[needed] <= 1:
				gap.Reason = "xlight has no lower tier"
			default:
				standInAlias := Aliases[aliasRank[needed]-2]
				gap.StandInAlias = standInAlias
				lower := levelOf(cliName, defPtr, cfg.Catalog, Setting{Alias: standInAlias}, isReview)
				if lower == nil {
					gap.Reason = fmt.Sprintf("missing intermediate tier %s (no multi-tier jumps)", standInAlias)
				} else {
					entries := EntriesOf(*lower)
					ids := make([]string, 0, len(entries))
					for _, e := range entries {
						ids = append(ids, entryID(e))
					}
					gap.StandInIDs = ids
					gap.Eligible = true
				}
			}
			gaps = append(gaps, gap)
		}
	}
	return gaps, nil
}

// EligibleStandIn returns the eligible one-step-down ConsentGap for (cliName, activity, level), or nil.
func EligibleStandIn(layers []ModelsLayer, cliName, activity, level string) (*ConsentGap, error) {
	act, err := settingActivity(activity)
	if err != nil {
		return nil, err
	}
	if act == "final-review" || !SessionReadCLIs[cliName] {
		return nil, nil
	}
	cfg, err := Config(layers)
	if err != nil {
		return nil, err
	}
	if cfg.Legacy {
		return nil, nil
	}
	lvl, prob := checkedLevel(level)
	if lvl == "" {
		return nil, fmt.Errorf("%s", prob)
	}
	setting, ok := settingAt(cfg, act, lvl)
	if !ok || setting.Alias == "" {
		return nil, nil
	}
	gaps, err := ComputeGaps(layers, cliName)
	if err != nil {
		return nil, err
	}
	kind := "writing"
	if reviewAct[act] {
		kind = "review"
	}
	for i := range gaps {
		g := &gaps[i]
		if g.Kind == kind && g.Needed == setting.Alias {
			if g.Eligible {
				cp := *g
				cp.StandInIDs = append([]string(nil), g.StandInIDs...)
				return &cp, nil
			}
			return nil, nil
		}
	}
	return nil, nil
}

// ActivityForSpend maps a spend/commit phase and flags to its model activity name, or "" when unmapped.
func ActivityForSpend(phase string, isRaft, addsReview bool) string {
	switch phase {
	case "prep":
		if isRaft {
			return "raft"
		}
		return "design"
	case "design-review":
		if isRaft {
			return "raft-review"
		}
		return "design-review"
	case "build":
		return "code"
	case "code-review":
		if addsReview {
			return "final-review"
		}
		return "code"
	case "idea":
		return "idea"
	case "idea-challenge":
		return "idea-challenge"
	default:
		return ""
	}
}

// SubstitutionNote formats the spend/commit annotation for a substituted spec, or "" when not substituted.
func SubstitutionNote(spec Spec) string {
	if !spec.Substituted {
		return ""
	}
	return fmt.Sprintf("(substituted: %s for %s via %s)", SpecID(spec), spec.SubstitutedFrom, spec.StandInAlias)
}

// FormatGapPrompt formats the interactive prompt describing a missing tier, its eligible stand-in, and the consent command.
func FormatGapPrompt(gap ConsentGap) string {
	return fmt.Sprintf("  %s (%s) is missing on %s; eligible one-step-down stand-in: %s (%s). To consent, run: ./zn model --consent %s",
		gap.Needed, gap.Kind, gap.CLI, gap.StandInAlias, strings.Join(gap.StandInIDs, ", "), gap.CLI)
}
