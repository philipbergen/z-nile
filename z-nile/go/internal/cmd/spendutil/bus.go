package spendutil

import (
	"context"
	"os"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/statebus"
)

// ItemLifeCut reads the `created:` date (YYYY-MM-DD) from an item's markdown document for current-life scoping.
func ItemLifeCut(docPath string) string {
	if docPath == "" {
		return ""
	}
	raw, err := os.ReadFile(docPath)
	if err != nil {
		return ""
	}
	cut := strings.TrimSpace(cli.LenientFront(string(raw))["created"])
	if len(cut) < 10 {
		return ""
	}
	return cut[:10]
}

// ReadAllBusSpend reads and parses all merged local + remote spend rows from refs/zn/state/spend.
// When fetch is true and origin exists, it fetches refs/zn/state/spend best-effort first.
func ReadAllBusSpend(ctx context.Context, repoRoot string, env []string, fetch bool) (map[string][]Row, error) {
	if repoRoot == "" {
		return map[string][]Row{}, nil
	}
	bus := &statebus.Bus{RepoRoot: repoRoot, Remote: "origin", Env: env}
	if fetch && cli.HasOrigin(ctx, repoRoot, env) {
		_ = bus.FetchRemoteChannels(ctx, statebus.ChannelSpend)
	}
	all, _, err := bus.ReadSpendAll(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]Row, len(all))
	for id, writers := range all {
		wKeys := make([]string, 0, len(writers))
		for w := range writers {
			wKeys = append(wKeys, w)
		}
		sort.Strings(wKeys)
		seen := make(map[string]bool)
		var rows []Row
		for _, w := range wKeys {
			parsed, perr := ParseTSV(writers[w])
			if perr != nil {
				continue
			}
			for _, r := range parsed {
				key := RenderTSVRow(r)
				if seen[key] {
					continue
				}
				seen[key] = true
				rows = append(rows, r)
			}
		}
		if len(rows) > 0 {
			out[id] = rows
		}
	}
	return out, nil
}

// UnionRows unions committed rows (spend.md + spend.d) with operational bus rows from refs/zn/state/spend,
// filtering bus rows older than lifeCut (YYYY-MM-DD) and deduplicating identical TSV rows.
func UnionRows(committed []Row, busRows []Row, lifeCut string) []Row {
	if len(busRows) == 0 {
		return committed
	}
	seen := make(map[string]bool, len(committed)+len(busRows))
	out := make([]Row, 0, len(committed)+len(busRows))
	for _, r := range committed {
		out = append(out, r)
		seen[RenderTSVRow(r)] = true
	}
	for _, r := range busRows {
		if lifeCut != "" && len(r.When) >= len(lifeCut) && r.When[:len(lifeCut)] < lifeCut {
			continue
		}
		key := RenderTSVRow(r)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out
}

// RowsForItem reads committed spend.md + spend.d/*.{tsv,md} under absDir and unions them with
// refs/zn/state/spend rows for itemID (deduplicated and filtered by lifeCut).
func RowsForItem(ctx context.Context, repoRoot string, env []string, itemID, absDir, lifeCut string, fetch bool) ([]Row, error) {
	committed, err := RowsIn(absDir)
	if err != nil {
		return nil, err
	}
	if repoRoot == "" || itemID == "" || strings.HasPrefix(itemID, "R") {
		return committed, nil
	}
	bus := &statebus.Bus{RepoRoot: repoRoot, Remote: "origin", Env: env}
	if fetch && cli.HasOrigin(ctx, repoRoot, env) {
		_ = bus.FetchRemoteChannels(ctx, statebus.ChannelSpend)
	}
	writers, err := bus.ReadSpendForItem(ctx, itemID)
	if err != nil || len(writers) == 0 {
		return committed, nil
	}
	wKeys := make([]string, 0, len(writers))
	for w := range writers {
		wKeys = append(wKeys, w)
	}
	sort.Strings(wKeys)
	var busRows []Row
	for _, w := range wKeys {
		parsed, perr := ParseTSV(writers[w])
		if perr != nil {
			continue
		}
		busRows = append(busRows, parsed...)
	}
	return UnionRows(committed, busRows, lifeCut), nil
}

// WriteBusSpend appends rendered 12-column TSV spend rows per item ID onto local refs/zn/state/spend
// without touching refs/heads/main, HEAD, or spend.d/ files on disk.
func WriteBusSpend(ctx context.Context, repoRoot string, env []string, rowsByID map[string][]Row, msg string) (string, error) {
	if len(rowsByID) == 0 {
		return "", nil
	}
	writer, err := statebus.CanonicalWriterKey(WriterName(repoRoot))
	if err != nil {
		writer = "local"
	}
	writes := make(map[string]map[string]string, len(rowsByID))
	for id, rows := range rowsByID {
		if id == "" || strings.HasPrefix(id, "R") || len(rows) == 0 {
			continue
		}
		writes[id] = map[string]string{
			writer: AppendTSV("", rows),
		}
	}
	if len(writes) == 0 {
		return "", nil
	}
	bus := &statebus.Bus{
		RepoRoot:    repoRoot,
		Remote:      "origin",
		Env:         env,
		BrokerDir:   cli.EnvLookup(env, "ZN_PUBLISH_BROKER"),
		BrokerToken: cli.EnvLookup(env, "ZN_PUBLISH_TOKEN"),
	}
	return bus.AppendLocalSpend(ctx, writes, msg)
}
