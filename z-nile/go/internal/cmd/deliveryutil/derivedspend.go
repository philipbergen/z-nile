package deliveryutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/spendutil"
	"znile/internal/publish"
	"znile/internal/store"
)

// IsDerivedSpendPath reports whether p is a raft folder's derived spend.md summary file.
func IsDerivedSpendPath(p string) bool {
	if p == "" || strings.Contains(p, "..") {
		return false
	}
	id, rel, _, ok := publish.ItemPath(p)
	if !ok || !store.IsRaftID(id) || rel != "spend.md" {
		return false
	}
	return strings.Contains(p, "/rafts/active/") || strings.Contains(p, "/rafts/done/")
}

// OnlyDerivedSpendConflict reports whether git merge-tree conflict output lists only derived raft spend.md paths.
func OnlyDerivedSpendConflict(detail string) bool {
	found := false
	for _, line := range strings.Split(detail, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if idx := strings.Index(line, "Merge conflict in "); idx >= 0 {
			p := strings.TrimSpace(line[idx+len("Merge conflict in "):])
			if !IsDerivedSpendPath(p) {
				return false
			}
			found = true
			continue
		}
		if m := unmergedRebaseLineRe.FindStringSubmatch(line); m != nil {
			if !IsDerivedSpendPath(m[1]) {
				return false
			}
			found = true
			continue
		}
		if strings.HasPrefix(line, "CONFLICT ") {
			return false
		}
	}
	return found
}

// TakeDerivedSpend settles a stopped merge or rebase when every unmerged path is a derived raft spend.md
// (or accepted by alsoSettled), taking main's side (--ours) and staging it.
// It returns (true, "") when every unmerged path was a derived spend.md and is now resolved,
// (false, "") when at least one unmerged path matched alsoSettled (so the caller should settle those next),
// and (false, reason) without modifying the index when any path is neither.
func TakeDerivedSpend(ctx context.Context, env guardutil.Env, alsoSettled func(string) bool) (bool, string) {
	e := env.Normalized()
	out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-files", "-u")
	if err != nil || code != 0 {
		return false, "could not list unmerged paths"
	}
	spendPaths := make([]string, 0)
	hasOther := false
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		m := unmergedRebaseLineRe.FindStringSubmatch(line)
		p := ""
		if m != nil {
			p = m[1]
		}
		if p == "" {
			return false, fmt.Sprintf("%s is not a derived raft spend.md", line)
		}
		if IsDerivedSpendPath(p) {
			if !slices.Contains(spendPaths, p) {
				spendPaths = append(spendPaths, p)
			}
			continue
		}
		if alsoSettled != nil && alsoSettled(p) {
			hasOther = true
			continue
		}
		return false, fmt.Sprintf("%s is not a derived raft spend.md", p)
	}
	if len(spendPaths) == 0 {
		if hasOther {
			return false, ""
		}
		return false, "no conflict is left to settle"
	}
	for _, p := range spendPaths {
		if _, _, ec, eerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", ":2:"+p); eerr == nil && ec == 0 {
			if _, stderr, cc, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "checkout", "--ours", "--", p); cerr != nil || cc != 0 {
				return false, fmt.Sprintf("could not take main's %s: %s", p, strings.TrimSpace(stderr))
			}
			if _, stderr, ac, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", "--", p); aerr != nil || ac != 0 {
				return false, fmt.Sprintf("could not stage %s: %s", p, strings.TrimSpace(stderr))
			}
		} else {
			if _, stderr, rc, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rm", "-q", "-f", "--ignore-unmatch", "--", p); rerr != nil || rc != 0 {
				return false, fmt.Sprintf("could not remove %s: %s", p, strings.TrimSpace(stderr))
			}
		}
	}
	if hasOther {
		return false, ""
	}
	return true, ""
}

// IsSpendTSVPath reports whether p is an active or done item's append-only spend.d/<writer>.tsv file.
func IsSpendTSVPath(p string) bool {
	if p == "" || strings.Contains(p, "..") {
		return false
	}
	_, rel, _, ok := publish.ItemPath(p)
	if !ok || !strings.HasPrefix(rel, "spend.d/") {
		return false
	}
	name := strings.TrimPrefix(rel, "spend.d/")
	if name == "" || strings.Contains(name, "/") || !strings.HasSuffix(name, ".tsv") {
		return false
	}
	return strings.Contains(p, "/issues/active/") ||
		strings.Contains(p, "/issues/done/") ||
		strings.Contains(p, "/rafts/active/") ||
		strings.Contains(p, "/rafts/done/")
}

// OnlySpendConflict reports whether git merge-tree conflict output lists only derived raft spend.md
// or append-only spend.d/*.tsv paths.
func OnlySpendConflict(detail string) bool {
	found := false
	for _, line := range strings.Split(detail, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if idx := strings.Index(line, "Merge conflict in "); idx >= 0 {
			p := strings.TrimSpace(line[idx+len("Merge conflict in "):])
			if !IsDerivedSpendPath(p) && !IsSpendTSVPath(p) {
				return false
			}
			found = true
			continue
		}
		if m := unmergedRebaseLineRe.FindStringSubmatch(line); m != nil {
			if !IsDerivedSpendPath(m[1]) && !IsSpendTSVPath(m[1]) {
				return false
			}
			found = true
			continue
		}
		if strings.HasPrefix(line, "CONFLICT ") {
			return false
		}
	}
	return found
}

// UnionSpendTSV validates both spend.d/*.tsv texts and returns their header-preserving, deduplicated row union.
func UnionSpendTSV(ours, theirs string) (string, bool) {
	if ours != "" {
		if _, err := spendutil.ParseTSV(ours); err != nil {
			return "", false
		}
	}
	if theirs != "" {
		if _, err := spendutil.ParseTSV(theirs); err != nil {
			return "", false
		}
	}
	if ours == "" && theirs == "" {
		return "", false
	}
	targetCols := 12
	seen := make(map[string]bool)
	rows := make([]string, 0)
	addRows := func(text string) {
		first := true
		for _, line := range strings.Split(text, "\n") {
			if line == "" {
				continue
			}
			if first {
				first = false
				switch line {
				case spendutil.ExtendedBufferHeader:
					targetCols = 22
				case spendutil.ProfileBufferHeader:
					if targetCols < 13 {
						targetCols = 13
					}
				}
				continue
			}
			parts := strings.Split(line, "\t")
			key := line
			// Trim trailing empty optional columns for deduplication parity across 12/13/22-col lines.
			trimmed := len(parts)
			for trimmed > 12 && parts[trimmed-1] == "" {
				trimmed--
			}
			if trimmed == 12 {
				key = strings.Join(parts[:12], "\t")
			} else if trimmed == 13 {
				key = strings.Join(parts[:13], "\t")
				if targetCols < 13 {
					targetCols = 13
				}
			} else if trimmed > 13 {
				key = strings.Join(parts[:trimmed], "\t")
				targetCols = 22
			}
			if !seen[key] {
				seen[key] = true
				rows = append(rows, key)
			}
		}
	}
	addRows(ours)
	addRows(theirs)
	var b strings.Builder
	switch targetCols {
	case 22:
		b.WriteString(spendutil.ExtendedBufferHeader)
	case 13:
		b.WriteString(spendutil.ProfileBufferHeader)
	default:
		b.WriteString(spendutil.BufferHeader)
	}
	b.WriteByte('\n')
	for _, row := range rows {
		b.WriteString(row)
		cur := len(strings.Split(row, "\t"))
		if cur < targetCols {
			b.WriteString(strings.Repeat("\t", targetCols-cur))
		}
		b.WriteByte('\n')
	}
	return b.String(), true
}

// SettleDoneSpendConflicts settles a stopped done merge when every unmerged path is either a derived raft
// spend.md (taking main's side, regenerated by WriteRaftSpend) or a valid spend.d/*.tsv (union-merged).
// It validates every unmerged path and TSV payload before modifying any file or index entry.
func SettleDoneSpendConflicts(ctx context.Context, env guardutil.Env) (bool, string) {
	e := env.Normalized()
	out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-files", "-u")
	if err != nil || code != 0 {
		return false, "could not list unmerged paths"
	}
	spendMD := make([]string, 0)
	spendTSV := make([]string, 0)
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		m := unmergedRebaseLineRe.FindStringSubmatch(line)
		p := ""
		if m != nil {
			p = m[1]
		}
		if p == "" {
			return false, fmt.Sprintf("%s is not a spend path", line)
		}
		switch {
		case IsDerivedSpendPath(p):
			if !slices.Contains(spendMD, p) {
				spendMD = append(spendMD, p)
			}
		case IsSpendTSVPath(p):
			if !slices.Contains(spendTSV, p) {
				spendTSV = append(spendTSV, p)
			}
		default:
			return false, fmt.Sprintf("%s is not a spend path", p)
		}
	}
	if len(spendMD) == 0 && len(spendTSV) == 0 {
		return false, "no conflict is left to settle"
	}
	type tsvPlan struct {
		path    string
		content string
		hasOurs bool
		remove  bool
	}
	plans := make([]tsvPlan, 0, len(spendTSV))
	for _, p := range spendTSV {
		oursText, _, oursCode, oursErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", ":2:"+p)
		theirsText, _, theirsCode, theirsErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", ":3:"+p)
		hasOurs := oursErr == nil && oursCode == 0
		hasTheirs := theirsErr == nil && theirsCode == 0
		switch {
		case hasOurs && hasTheirs:
			merged, ok := UnionSpendTSV(oursText, theirsText)
			if !ok {
				return false, fmt.Sprintf("%s is not a valid spend.d TSV on both sides", p)
			}
			plans = append(plans, tsvPlan{path: p, content: merged, hasOurs: true})
		case hasOurs:
			plans = append(plans, tsvPlan{path: p, hasOurs: true})
		case hasTheirs:
			plans = append(plans, tsvPlan{path: p, content: theirsText})
		default:
			plans = append(plans, tsvPlan{path: p, remove: true})
		}
	}
	for _, p := range spendMD {
		if _, _, ec, eerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", ":2:"+p); eerr == nil && ec == 0 {
			if _, stderr, cc, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "checkout", "--ours", "--", p); cerr != nil || cc != 0 {
				return false, fmt.Sprintf("could not take main's %s: %s", p, strings.TrimSpace(stderr))
			}
			if _, stderr, ac, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", "--", p); aerr != nil || ac != 0 {
				return false, fmt.Sprintf("could not stage %s: %s", p, strings.TrimSpace(stderr))
			}
		} else {
			if _, stderr, rc, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rm", "-q", "-f", "--ignore-unmatch", "--", p); rerr != nil || rc != 0 {
				return false, fmt.Sprintf("could not remove %s: %s", p, strings.TrimSpace(stderr))
			}
		}
	}
	for _, pl := range plans {
		if pl.remove {
			if _, stderr, rc, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rm", "-q", "-f", "--ignore-unmatch", "--", pl.path); rerr != nil || rc != 0 {
				return false, fmt.Sprintf("could not remove %s: %s", pl.path, strings.TrimSpace(stderr))
			}
			continue
		}
		if pl.content == "" && pl.hasOurs {
			if _, stderr, cc, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "checkout", "--ours", "--", pl.path); cerr != nil || cc != 0 {
				return false, fmt.Sprintf("could not take main's %s: %s", pl.path, strings.TrimSpace(stderr))
			}
		} else {
			abs := filepath.Join(e.RepoRoot, filepath.FromSlash(pl.path))
			if mkErr := os.MkdirAll(filepath.Dir(abs), 0o755); mkErr != nil {
				return false, fmt.Sprintf("could not create dir for %s: %v", pl.path, mkErr)
			}
			if werr := os.WriteFile(abs, []byte(pl.content), 0o644); werr != nil {
				return false, fmt.Sprintf("could not write %s: %v", pl.path, werr)
			}
		}
		if _, stderr, ac, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", "--", pl.path); aerr != nil || ac != 0 {
			return false, fmt.Sprintf("could not stage %s: %s", pl.path, strings.TrimSpace(stderr))
		}
	}
	return true, ""
}
