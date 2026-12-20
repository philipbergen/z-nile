package statebus

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"znile/internal/gitx"
)

var (
	tributaryNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	weekPeriodRe    = regexp.MustCompile(`^([0-9]{4})-W([0-9]{2})$`)
	monthPeriodRe   = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})$`)
)

// ValidTributaryName reports whether name is a safe tributary path segment for refs/zn/state/budget.
func ValidTributaryName(name string) bool {
	return tributaryNameRe.MatchString(name)
}

// ValidBudgetPeriod reports whether p is a valid ISO week (YYYY-Www, 01..53) or UTC month (YYYY-MM, 01..12) string.
func ValidBudgetPeriod(p string) bool {
	if m := weekPeriodRe.FindStringSubmatch(p); m != nil {
		w, err := strconv.Atoi(m[2])
		return err == nil && w >= 1 && w <= 53
	}
	if m := monthPeriodRe.FindStringSubmatch(p); m != nil {
		mo, err := strconv.Atoi(m[2])
		return err == nil && mo >= 1 && mo <= 12
	}
	return false
}

// ValidateBudgetRow validates one 10-column budget TSV row against expectedTributary.
func ValidateBudgetRow(expectedTributary, line string) error {
	fields := strings.Split(line, "\t")
	if len(fields) != 10 {
		return fmt.Errorf("expected 10 tab-separated fields, got %d", len(fields))
	}
	when, trib, period := fields[0], fields[1], fields[2]
	if _, err := time.Parse(time.RFC3339, when); err != nil {
		return fmt.Errorf("invalid RFC3339 timestamp %q: %w", when, err)
	}
	if expectedTributary != "" && trib != expectedTributary {
		return fmt.Errorf("tributary %q does not match path tributary %q", trib, expectedTributary)
	}
	if !ValidTributaryName(trib) {
		return fmt.Errorf("invalid tributary %q", trib)
	}
	if !ValidBudgetPeriod(period) {
		return fmt.Errorf("invalid period %q (expected YYYY-Www or YYYY-MM)", period)
	}
	cost, err := strconv.ParseFloat(fields[7], 64)
	if err != nil || math.IsNaN(cost) || math.IsInf(cost, 0) || cost < 0 {
		return fmt.Errorf("invalid cost_usd %q (expected finite number >= 0)", fields[7])
	}
	toks, err := strconv.ParseInt(fields[8], 10, 64)
	if err != nil || toks < 0 {
		return fmt.Errorf("invalid tokens %q (expected integer >= 0)", fields[8])
	}
	return nil
}

// MergeBudgetTSV validates and append-only merges budget TSV rows from existing and incoming, deduplicating exact lines.
func MergeBudgetTSV(expectedTributary, existing, incoming string) (string, error) {
	seen := make(map[string]bool)
	var rows []string
	consume := func(text string) error {
		normalized := strings.ReplaceAll(text, "\r\n", "\n")
		if strings.TrimSpace(normalized) == "" {
			return nil
		}
		lines := strings.Split(normalized, "\n")
		sawHeader := false
		for idx, raw := range lines {
			line := strings.TrimRight(raw, "\r\n")
			if strings.TrimSpace(line) == "" {
				continue
			}
			if !sawHeader {
				if line != BudgetHeader {
					return fmt.Errorf("line %d: expected budget TSV header %q, got %q", idx+1, BudgetHeader, line)
				}
				sawHeader = true
				continue
			}
			if err := ValidateBudgetRow(expectedTributary, line); err != nil {
				return fmt.Errorf("line %d: %w", idx+1, err)
			}
			if !seen[line] {
				seen[line] = true
				rows = append(rows, line)
			}
		}
		return nil
	}
	if err := consume(existing); err != nil {
		return "", err
	}
	if err := consume(incoming); err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return BudgetHeader + "\n", nil
	}
	return BudgetHeader + "\n" + strings.Join(rows, "\n") + "\n", nil
}

func parseBudgetEntries(entries map[string][]byte) (map[string]map[string]string, error) {
	out := make(map[string]map[string]string)
	for p, raw := range entries {
		parts := strings.Split(p, "/")
		if len(parts) != 3 || parts[0] != "tributaries" || !strings.HasSuffix(parts[2], ".tsv") {
			continue
		}
		trib := parts[1]
		writer := strings.TrimSuffix(parts[2], ".tsv")
		if out[trib] == nil {
			out[trib] = make(map[string]string)
		}
		out[trib][writer] = string(raw)
	}
	return out, nil
}

func mergeBudgetMaps(remote, local map[string]map[string]string) (map[string]map[string]string, error) {
	allTribs := make(map[string]bool, len(remote)+len(local))
	for t := range remote {
		allTribs[t] = true
	}
	for t := range local {
		allTribs[t] = true
	}
	out := make(map[string]map[string]string, len(allTribs))
	for t := range allTribs {
		rW := remote[t]
		lW := local[t]
		allW := make(map[string]bool, len(rW)+len(lW))
		for w := range rW {
			allW[w] = true
		}
		for w := range lW {
			allW[w] = true
		}
		out[t] = make(map[string]string, len(allW))
		for w := range allW {
			merged, err := MergeBudgetTSV(t, rW[w], lW[w])
			if err != nil {
				return nil, err
			}
			out[t][w] = merged
		}
	}
	return out, nil
}

// ReadBudgetAll reads and merges local and remote refs/zn/state/budget TSV blobs keyed by tributary and writer stem.
func (b *Bus) ReadBudgetAll(ctx context.Context) (map[string]map[string]string, string, error) {
	lref, _ := LocalRef(ChannelBudget)
	rref, _ := RemoteRef(b.remoteName(), ChannelBudget)
	lEntries, lSHA, err := b.readChannelRef(ctx, ChannelBudget, lref)
	if err != nil {
		return nil, "", err
	}
	rEntries, rSHA, err := b.readChannelRef(ctx, ChannelBudget, rref)
	if err != nil {
		return nil, "", err
	}
	lMap, err := parseBudgetEntries(lEntries)
	if err != nil {
		return nil, "", err
	}
	rMap, err := parseBudgetEntries(rEntries)
	if err != nil {
		return nil, "", err
	}
	merged, err := mergeBudgetMaps(rMap, lMap)
	if err != nil {
		return nil, "", err
	}
	return merged, compositeSHA(lSHA, rSHA), nil
}

// AppendLocalBudget appends validated budget TSV rows for one writer onto local refs/zn/state/budget.
func (b *Bus) AppendLocalBudget(ctx context.Context, writer string, byTributary map[string][]string, msg string) (string, error) {
	canon, err := CanonicalWriterKey(writer)
	if err != nil {
		return "", err
	}
	lref, _ := LocalRef(ChannelBudget)
	prevEntries, baseSHA, err := b.readChannelRef(ctx, ChannelBudget, lref)
	if err != nil {
		return "", err
	}
	nextEntries := make(map[string][]byte, len(prevEntries)+len(byTributary))
	for k, v := range prevEntries {
		nextEntries[k] = v
	}
	for trib, rows := range byTributary {
		if len(rows) == 0 {
			continue
		}
		if !ValidTributaryName(trib) {
			return "", fmt.Errorf("channel budget: invalid tributary name %q", trib)
		}
		path := "tributaries/" + trib + "/" + canon + ".tsv"
		existing := string(nextEntries[path])
		incoming := BudgetHeader + "\n" + strings.Join(rows, "\n") + "\n"
		merged, merr := MergeBudgetTSV(trib, existing, incoming)
		if merr != nil {
			return "", fmt.Errorf("channel budget: %s: %w", path, merr)
		}
		nextEntries[path] = []byte(merged)
	}
	if msg == "" {
		msg = "statebus: append budget"
	}
	sha, changed, err := b.commitChannelEntries(ctx, ChannelBudget, baseSHA, prevEntries, nextEntries, msg)
	if err != nil {
		return "", err
	}
	if !changed {
		return sha, nil
	}
	oldLocal := baseSHA
	if oldLocal == "" {
		oldLocal = gitx.ZeroOID
	}
	if err := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lref, sha, oldLocal); err != nil {
		return "", err
	}
	return sha, nil
}
