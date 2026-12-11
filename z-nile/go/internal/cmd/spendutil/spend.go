package spendutil

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/fsx"
	"znile/internal/store"
)

// FileStat records added and removed line counts for one repo-relative path.
type FileStat struct {
	Path    string
	Added   int
	Removed int
}

var (
	htmlCommentRe    = regexp.MustCompile(`(?s)<!--.*?-->`)
	touchedSectionRe = regexp.MustCompile(`(?s)\n#+[ \t]*Touched modules[^\n]*\n(.*?)\n#`)
	backtickSpanRe   = regexp.MustCompile("`([^`]+)`")
	wsTailRe         = regexp.MustCompile(`\s+.*$`)
)

func parseNumstat(text string) []FileStat {
	out := make([]FileStat, 0)
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		a, _ := strconv.Atoi(parts[0])
		r, _ := strconv.Atoi(parts[1])
		out = append(out, FileStat{Path: parts[2], Added: a, Removed: r})
	}
	return out
}

// StagedStats computes staged line counts excluding every project root (and promoted acceptance roots when excludeAcceptance is true).
func StagedStats(ctx context.Context, root string, env []string, roots []string, acceptanceRoots []string, excludeAcceptance bool) []FileStat {
	args := []string{"diff", "--cached", "--numstat", "--", "."}
	for _, r := range roots {
		args = append(args, ":(exclude)"+r)
	}
	if excludeAcceptance {
		for _, a := range acceptanceRoots {
			args = append(args, ":(exclude)"+a)
		}
	}
	out, _, code, err := cli.GitRun(ctx, root, env, args...)
	if err != nil || code != 0 {
		return nil
	}
	return parseNumstat(out)
}

// OwnedPaths extracts backticked path prefixes claimed under an issue document's Touched modules heading.
func OwnedPaths(docText string) []string {
	stripped := htmlCommentRe.ReplaceAllString(docText, "")
	m := touchedSectionRe.FindStringSubmatch(stripped)
	if m == nil {
		return nil
	}
	out := make([]string, 0)
	for _, sm := range backtickSpanRe.FindAllStringSubmatch(m[1], -1) {
		p := sm[1]
		if strings.Contains(p, "/") {
			out = append(out, wsTailRe.ReplaceAllString(p, ""))
		}
	}
	return out
}

// PrepStats computes committed origin/main...HEAD line stats across each member's prep paths plus optional raft check.sh.
func PrepStats(ctx context.Context, root string, env []string, items []store.Item, raft *store.Item) ([]FileStat, map[string][]string) {
	owners := make(map[string][]string, len(items))
	paths := make([]string, 0, len(items)*3+1)
	for _, issue := range items {
		owners[issue.ID] = []string{issue.Dir}
		paths = append(paths, issue.Dir+"/check.sh", issue.Dir+"/acceptance", issue.Dir+"/experiments")
	}
	if raft != nil {
		paths = append(paths, raft.Dir+"/check.sh")
	}
	out := make([]FileStat, 0)
	for _, p := range paths {
		stdout, _, code, err := cli.GitRun(ctx, root, env, "diff", "--numstat", "origin/main...HEAD", "--", p)
		if err == nil && code == 0 {
			out = append(out, parseNumstat(stdout)...)
		}
	}
	return out, owners
}

// AutospendPrepStats computes working-tree merge-base diff and untracked file line counts for an issue's prep paths.
func AutospendPrepStats(ctx context.Context, root string, env []string, dir string) (owned []string, stats []FileStat) {
	base := "HEAD"
	if mbOut, _, mbCode, mbErr := cli.GitRun(ctx, root, env, "merge-base", "origin/main", "HEAD"); mbErr == nil && mbCode == 0 {
		if trimmed := strings.TrimSpace(mbOut); trimmed != "" {
			base = trimmed
		}
	}
	targets := []string{dir + "/check.sh", dir + "/acceptance", dir + "/experiments"}
	seen := make(map[string]bool)
	own := func(p string) {
		if !seen[p] {
			seen[p] = true
			owned = append(owned, p)
		}
	}
	diffArgs := append([]string{"diff", "--numstat", base, "--"}, targets...)
	if out, _, code, err := cli.GitRun(ctx, root, env, diffArgs...); err == nil && code == 0 {
		for _, st := range parseNumstat(out) {
			stats = append(stats, st)
			own(st.Path)
		}
	}
	lsArgs := append([]string{"ls-files", "--others", "--exclude-standard", "--"}, targets...)
	if out, _, code, err := cli.GitRun(ctx, root, env, lsArgs...); err == nil && code == 0 {
		for _, p := range strings.Split(out, "\n") {
			if p == "" {
				continue
			}
			full := filepath.Join(root, filepath.FromSlash(p))
			if !guardutil.IsFile(full) {
				continue
			}
			raw, rerr := os.ReadFile(full)
			if rerr != nil {
				continue
			}
			count := 0
			if len(raw) > 0 {
				text := string(raw)
				count = strings.Count(text, "\n")
				if !strings.HasSuffix(text, "\n") {
					count++
				}
			}
			stats = append(stats, FileStat{Path: p, Added: count, Removed: 0})
			own(p)
		}
	}
	return owned, stats
}

func round1(n float64) float64 {
	return math.Floor(n*10+0.5) / 10.0
}

// Attribute splits line counts, minutes, and optional tokens across issues using largest-remainder apportionment.
func Attribute(root string, issues []store.Item, stats []FileStat, minutes float64, how string, tokens *int64, owners map[string][]string) []Share {
	type workShare struct {
		id      string
		added   float64
		removed float64
		addedI  int
		remI    int
		minutes float64
		how     string
		tokens  *int64
	}
	shares := make(map[string]*workShare, len(issues))
	order := make([]string, 0, len(issues))
	for _, issue := range issues {
		shares[issue.ID] = &workShare{id: issue.ID, how: how}
		order = append(order, issue.ID)
	}
	owned := make(map[string][]string, len(issues))
	if owners != nil {
		for _, issue := range issues {
			owned[issue.ID] = owners[issue.ID]
		}
	} else if len(issues) > 1 {
		for _, issue := range issues {
			if issue.Doc != "" {
				if raw, err := os.ReadFile(resolveUnderRoot(root, issue.Doc)); err == nil {
					owned[issue.ID] = OwnedPaths(string(raw))
				}
			}
		}
	}
	for _, st := range stats {
		who := make([]string, 0)
		if len(issues) > 1 {
			for _, id := range order {
				for _, prefix := range owned[id] {
					if strings.HasPrefix(st.Path, prefix) {
						who = append(who, id)
						break
					}
				}
			}
		}
		if len(who) == 0 {
			who = order
		}
		denom := float64(len(who))
		for _, id := range who {
			shares[id].added += float64(st.Added) / denom
			shares[id].removed += float64(st.Removed) / denom
		}
	}
	totalAdded := 0.0
	for _, id := range order {
		totalAdded += shares[id].added
	}
	sumAdded, sumRemoved := 0, 0
	for _, st := range stats {
		sumAdded += st.Added
		sumRemoved += st.Removed
	}
	type remPart struct {
		id   string
		frac float64
	}
	tokenParts := make([]remPart, 0, len(order))
	var tokenFloors int64
	for _, id := range order {
		s := shares[id]
		weight := 0.0
		if totalAdded > 0 {
			weight = s.added / totalAdded
		} else if len(order) > 0 {
			weight = 1.0 / float64(len(order))
		}
		s.minutes = round1(minutes * weight)
		if tokens != nil {
			exact := float64(*tokens) * weight
			fl := int64(math.Floor(exact))
			tokenFloors += fl
			v := fl
			s.tokens = &v
			tokenParts = append(tokenParts, remPart{id: id, frac: exact - float64(fl)})
		}
	}
	if tokens != nil {
		sort.Slice(tokenParts, func(i, j int) bool {
			if tokenParts[i].frac == tokenParts[j].frac {
				return tokenParts[i].id < tokenParts[j].id
			}
			return tokenParts[i].frac > tokenParts[j].frac
		})
		rem := int(*tokens - tokenFloors)
		for i := 0; i < rem && i < len(tokenParts); i++ {
			id := tokenParts[i].id
			v := *shares[id].tokens + 1
			shares[id].tokens = &v
		}
	}
	apportion := func(isAdded bool, total int) {
		floors := 0
		rest := make([]remPart, 0, len(order))
		for _, id := range order {
			s := shares[id]
			v := s.removed
			if isAdded {
				v = s.added
			}
			fl := int(math.Floor(v))
			floors += fl
			rest = append(rest, remPart{id: id, frac: v - float64(fl)})
			if isAdded {
				s.addedI = fl
			} else {
				s.remI = fl
			}
		}
		sort.Slice(rest, func(i, j int) bool {
			if rest[i].frac == rest[j].frac {
				return rest[i].id < rest[j].id
			}
			return rest[i].frac > rest[j].frac
		})
		for i := 0; i < total-floors && i < len(rest); i++ {
			if isAdded {
				shares[rest[i].id].addedI++
			} else {
				shares[rest[i].id].remI++
			}
		}
	}
	apportion(true, sumAdded)
	apportion(false, sumRemoved)
	out := make([]Share, 0, len(order))
	for _, id := range order {
		s := shares[id]
		h := s.how
		if len(order) > 1 && how != "explicit" {
			h = how + "+proportional"
		}
		out = append(out, Share{
			ID:      s.id,
			Added:   s.addedI,
			Removed: s.remI,
			Minutes: s.minutes,
			How:     h,
			Tokens:  s.tokens,
		})
	}
	return out
}

// RowsIn reads spend.md plus every spend.d/*.{tsv,md} file in dir, failing closed on parse errors.
func RowsIn(dir string) ([]Row, error) {
	rows := make([]Row, 0)
	mdPath := filepath.Join(dir, "spend.md")
	shown := strings.TrimRight(filepath.ToSlash(dir), "/") + "/spend.md"
	if guardutil.IsFile(mdPath) {
		raw, err := os.ReadFile(mdPath)
		if err != nil {
			return nil, fmt.Errorf("%s does not parse: %s", shown, err.Error())
		}
		parsed, perr := ParseLedger(string(raw))
		if perr != nil {
			return nil, fmt.Errorf("%s does not parse: %s", shown, perr.Error())
		}
		rows = append(rows, parsed.Rows...)
	}
	measured, err := ReadMeasured(dir)
	if err != nil {
		return nil, err
	}
	rows = append(rows, measured...)
	return rows, nil
}

// WriteRaft writes the summary spend.md for raft aggregating all member issues' spend rows.
func WriteRaft(root string, tr *store.Tracker, raft store.Item) error {
	title := ""
	if fm, err := tr.ReadFront(raft.Doc); err == nil {
		title, _ = fm.Get("title")
	}
	lines := []string{
		fmt.Sprintf("# Spend: %s %s", raft.ID, title),
		"",
		"| issue | type | emergent | +lines | -lines | minutes | tokens |",
		"|---|---|---|---|---|---|---|",
	}
	members, err := tr.Members(raft.ID)
	if err != nil {
		return err
	}
	all := make([]Row, 0)
	for _, issue := range members {
		rows, rerr := RowsIn(resolveUnderRoot(root, issue.Dir))
		if rerr != nil {
			return rerr
		}
		t := SumLedger(rows)
		emergent := ""
		if fm, ferr := tr.ReadFront(issue.Doc); ferr == nil {
			if ev, _ := fm.Get("emergent"); ev == "true" {
				emergent = "yes"
			}
		}
		ty, terr := tr.TypeOf(issue)
		if terr != nil {
			ty = "?"
		}
		lines = append(lines, fmt.Sprintf("| %s | %s | %s | %d | %d | %.1f | %d |",
			issue.ID, ty, emergent, t.Added, t.Removed, t.Minutes, t.Tokens))
		all = append(all, rows...)
	}
	sum := SumLedger(all)
	lines = append(lines, fmt.Sprintf("\n**Total:** +%d / -%d lines, %.1f agent-minutes, %d tokens over %d records",
		sum.Added, sum.Removed, sum.Minutes, sum.Tokens, sum.Records))
	lines = append(lines, fmt.Sprintf("<!-- totals: added=%d removed=%d minutes=%.1f records=%d tokens=%d -->",
		sum.Added, sum.Removed, sum.Minutes, sum.Records, sum.Tokens))
	lines = append(lines, "", "| phase | +lines | -lines | minutes | tokens |", "|---|---|---|---|---|")
	by := ByPhase(all)
	for _, phase := range Phases {
		t := by[phase]
		if t.Records > 0 {
			lines = append(lines, fmt.Sprintf("| %s | %d | %d | %.1f | %d |", phase, t.Added, t.Removed, t.Minutes, t.Tokens))
		}
	}
	outPath := filepath.Join(resolveUnderRoot(root, raft.Dir), "spend.md")
	return fsx.ReplaceFile(outPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// ModelOption validates the optional --model flag for commit/spend matching recording.modelOption.
func ModelOption(what string, opts map[string][]string) (string, error) {
	vals := opts["--model"]
	if len(vals) == 0 {
		return "", nil
	}
	if len(vals) > 1 || !IsModel(vals[0]) {
		return "", fmt.Errorf("%s --model takes one model id (letters, digits, '.', '_' and '-')", what)
	}
	return vals[0], nil
}

// RaftSubject prefixes file with "<raftID> " once matching autospend.raftSubject.
func RaftSubject(raftID, file string) string {
	if strings.HasPrefix(file, raftID+" ") {
		return file
	}
	return raftID + " " + file
}

// DeclaredNote returns "(declared)" when model was supplied in a non-dispatched CLI whose session file z-nile does not read.
func DeclaredNote(model string, env []string) string {
	envMap := guardutil.EnvMap(env)
	if model == "" || envMap["ZN_DISPATCH"] != "" {
		return ""
	}
	cliName, errMsg := guardutil.CLIOf("", envMap)
	if errMsg != "" || cliName == "" || !slices.Contains(guardutil.CLIs, cliName) || guardutil.SessionReadCLIs[cliName] {
		return ""
	}
	return "(declared)"
}
