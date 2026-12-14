package deliveryutil

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/projects"
	"znile/internal/store"
)

// FocusFile is the repo-relative path of the local focus state file.
const FocusFile = ".cache/tracker-focus"

// FileStat records added and removed line counts for one changed path.
type FileStat struct {
	Path    string
	Added   int
	Removed int
}

// SpendShare records one issue's share of a tool commit.
type SpendShare struct {
	ID        string
	Added     int
	Removed   int
	Minutes   float64
	How       string
	HasTokens bool
	Tokens    int64
}

// SpendTotals holds summed line, minute, record, and token totals over spend rows.
type SpendTotals struct {
	Added   int
	Removed int
	Minutes float64
	Records int
	Tokens  int64
}

// PlannedCostFile holds one spend.d TSV file update and its previous contents for rollback.
type PlannedCostFile struct {
	Path     string
	Text     string
	HasPrev  bool
	Previous string
}

// PlannedCost holds a staged spend.d fold and remaining measure.tsv buffer text.
type PlannedCost struct {
	Files          []PlannedCostFile
	BufferText     string
	HasBufPrev     bool
	BufferPrevious string
	Rows           map[string][]model.SpendRow
}

// RecordCommitInput configures RecordAndCommit (matching recording.recordAndCommit).
type RecordCommitInput struct {
	Raft            store.Item
	Message         string
	IssueIDs        []string
	ExplicitMinutes float64
	IsDone          bool
	Phase           string
	HasTokens       bool
	Tokens          int64
	Model           string
	Reading         *guardutil.SessionRead
	Carry           map[string][]model.SpendRow
}

const (
	measureBufferHeader = "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured"
	measureBufferAgeMs  = int64(14 * 24 * 60 * 60 * 1000)
)

var (
	ledgerModelIDRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	ledgerPhases      = []string{"capture", "prep", "design-review", "build", "code-review", "deliver"}
	ledgerAllPhases   = map[string]bool{"capture": true, "prep": true, "design-review": true, "build": true, "code-review": true, "deliver": true, "test": true, "other": true, "idea": true, "idea-challenge": true}
	htmlCommentRe     = regexp.MustCompile(`(?s)<!--.*?-->`)
	touchedHeaderRe   = regexp.MustCompile(`\n#+\s*Touched modules[^\n]*\n`)
	backtickTokRe     = regexp.MustCompile("`([^`]+)`")
	hostCleanRe       = regexp.MustCompile(`[^a-z0-9._-]`)
	watchAcceptSpecRe = regexp.MustCompile(`^(.*/tests/acceptance/[^/]+)/\S+\.spec\.luau$|^((?:tests/acceptance/[^/]+))/\S+\.spec\.luau$`)
	watchRequireDqRe  = regexp.MustCompile(`require\s*\(\s*"([^"]+)"`)
	watchRequireSqRe  = regexp.MustCompile(`require\s*\(\s*'([^']+)'`)
	watchRequireBtRe  = regexp.MustCompile("require\\s*\\(\\s*`([^`]+)`")
	watchAgentMdRe    = regexp.MustCompile(`^\.agents/agents/[^/]+\.md$`)
	watchInterpCmdRe  = regexp.MustCompile(`(?:z-nile/engine/cmd|engine/cmd)/\{[^}]+\}\.luau$`)
	watchInterpLeadRe = regexp.MustCompile(`^\{[^}]+\}/`)
	watchCmdLitDqRe   = regexp.MustCompile(`"([a-z][a-z-]*)"`)
	watchCmdLitSqRe   = regexp.MustCompile(`'([a-z][a-z-]*)'`)
	watchQuoteDqRe    = regexp.MustCompile(`"([^"\n]+)"`)
	watchQuoteSqRe    = regexp.MustCompile(`'([^'\n]+)'`)
	watchQuoteBtRe    = regexp.MustCompile("`([^`\n]+)`")

	watchGameHomes = map[string]bool{
		"arcade": true, "pickman": true, "portal": true, "snake": true, "invaders": true, "asteroids": true,
		"artillery": true,
	}
	watchSharedRoot = map[string]bool{
		"zn": true, ".luaurc": true, "rokit.toml": true, "selene.toml": true, "stylua.toml": true,
	}
	watchWholeEngine = map[string]bool{
		"z-nile/tests/tooling/repo-fence.watch.txt":    true,
		"z-nile/tests/acceptance/c0077/watch.txt":      true,
		"z-nile/tests/acceptance/c0081/watch.txt":      true,
		"z-nile/tests/acceptance/c0191/watch.txt":      true,
		"z-nile/tests/acceptance/d0297/watch.txt":      true,
		"z-nile/tests/meta/architecture.watch.txt":     true,
		"z-nile/tests/meta/scanning-loops.watch.txt":   true,
		"z-nile/tests/tooling/light-publish.watch.txt": true,
	}
	spendFlagOrder = []string{"tokens", "wall", "cpu", "ai", "test"}
)

// IsModelID reports whether s is a valid spend ledger model identifier.
func IsModelID(s string) bool {
	return ledgerModelIDRe.MatchString(s)
}

// IsSpendPhase reports whether s is a valid spend phase.
func IsSpendPhase(s string) bool {
	return ledgerAllPhases[s]
}

// ModelOption extracts and validates --model from parsed flags.
func ModelOption(what string, opts map[string][]string) (string, error) {
	vals, ok := opts["--model"]
	if !ok {
		return "", nil
	}
	if len(vals) != 1 || !IsModelID(vals[0]) {
		return "", stateutil.CLIFailf("%s --model takes one model id (letters, digits, '.', '_' and '-')", what)
	}
	return vals[0], nil
}

// HasUpstream reports whether HEAD has a configured git upstream tracking branch.
func HasUpstream(ctx context.Context, dir string, env []string) bool {
	_, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	return err == nil && code == 0
}

// GitPush pushes the current branch quietly when an upstream is configured.
func GitPush(ctx context.Context, dir string, env []string) error {
	if !HasUpstream(ctx, dir, env) {
		return nil
	}
	gout, stderr, code, err := cli.GitRun(ctx, dir, env, "push", "--quiet")
	if err != nil || code != 0 {
		return GitFailure([]string{"push", "--quiet"}, code, gout, stderr, err)
	}
	return nil
}

// OnGitHub reports whether remote.origin.url contains github.com.
func OnGitHub(ctx context.Context, dir string, env []string) bool {
	out, _, code, err := cli.GitRun(ctx, dir, env, "config", "--get", "remote.origin.url")
	return err == nil && code == 0 && strings.Contains(out, "github.com")
}

// RefuseDirty fails if dir has uncommitted tracked or untracked changes.
func RefuseDirty(ctx context.Context, dir string, env []string, what string) error {
	out, stderr, code, err := cli.GitRun(ctx, dir, env, "status", "--porcelain")
	if err != nil || code != 0 {
		return GitFailure([]string{"status", "--porcelain"}, code, out, stderr, err)
	}
	if strings.TrimSpace(out) != "" {
		return stateutil.CLIFailf("%s: the working tree is not clean", what)
	}
	return nil
}

// PushAndOpenPR pushes branch, records its pushed tip, and opens (or reuses) a GitHub draft PR when origin is on GitHub.
func PushAndOpenPR(ctx context.Context, env guardutil.Env, raft store.Item, members []store.Item, branch, ftitle string, reuse bool, base, prTitle string) error {
	e := env.Normalized()
	if !cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		fmt.Fprintln(e.Stdout, "no origin remote: skipped push and draft PR")
		return nil
	}
	if gout, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "--quiet", "-u", "origin", branch); err != nil || code != 0 {
		return GitFailure([]string{"push", "--quiet", "-u", "origin", branch}, code, gout, stderr, err)
	}
	if shaOut, _, sCode, sErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "refs/heads/"+branch); sErr == nil && sCode == 0 {
		NotePushed(ctx, e, branch, strings.TrimSpace(shaOut))
	}
	if !OnGitHub(ctx, e.RepoRoot, e.Environ) {
		fmt.Fprintln(e.Stdout, "origin is not GitHub: skipped draft PR")
		return nil
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.ID)
	}
	body := fmt.Sprintf("Raft **%s**: %s\n\nIssues: %s\n\nDocuments: `%s/`. Draft until all code is written, every check.sh passes, and the adversarial review is resolved.\n", raft.ID, ftitle, strings.Join(ids, ", "), raft.Dir)
	if reuse {
		out, _, code, err := CaptureCommand(ctx, e.RepoRoot, e.Environ, "gh", "pr", "list", "--head", branch, "--state", "open", "--json", "url", "-q", ".[0].url")
		existing := strings.TrimSpace(out)
		if err == nil && code == 0 && existing != "" && existing != "null" {
			fmt.Fprintf(e.Stdout, "draft PR (already open): %s\n", existing)
			return nil
		}
	}
	heading := prTitle
	if heading == "" {
		heading = fmt.Sprintf("%s: %s", raft.ID, ftitle)
	}
	baseBranch := base
	if baseBranch == "" {
		baseBranch = "main"
	}
	urlOut, urlErr, code, err := CaptureCommand(ctx, e.RepoRoot, e.Environ, "gh", "pr", "create", "--draft", "--base", baseBranch, "--head", branch, "--title", heading, "--body", body)
	if err != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("gh pr create failed: %s", strings.TrimSpace(urlErr)))
	}
	fmt.Fprintf(e.Stdout, "draft PR: %s\n", strings.TrimSpace(urlOut))
	return nil
}

// StagedStats computes per-file added/removed line counts from git diff --cached --numstat.
func StagedStats(ctx context.Context, dir string, env []string, tracker *store.Tracker, excludeAcceptance bool) ([]FileStat, error) {
	args := []string{"diff", "--cached", "--numstat", "--", "."}
	for _, r := range tracker.Roots() {
		args = append(args, ":(exclude)"+r)
	}
	if excludeAcceptance {
		for _, a := range tracker.Registry.AcceptanceRoots() {
			args = append(args, ":(exclude)"+a)
		}
	}
	out, stderr, code, err := cli.GitRun(ctx, dir, env, args...)
	if err != nil || code != 0 {
		return nil, GitFailure(args, code, out, stderr, err)
	}
	stats := make([]FileStat, 0)
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		a, _ := strconv.Atoi(parts[0])
		r, _ := strconv.Atoi(parts[1])
		stats = append(stats, FileStat{Path: parts[2], Added: a, Removed: r})
	}
	return stats, nil
}

// OwnedPaths reads backticked paths with a slash from an issue's Touched modules section.
func OwnedPaths(dir string, issue store.Item) []string {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(issue.Doc)))
	if err != nil {
		return nil
	}
	text := htmlCommentRe.ReplaceAllString(string(raw), "")
	loc := touchedHeaderRe.FindStringIndex(text)
	if loc == nil {
		return nil
	}
	section := text[loc[1]:]
	if end := strings.Index(section, "\n#"); end >= 0 {
		section = section[:end]
	}
	out := make([]string, 0)
	for _, m := range backtickTokRe.FindAllStringSubmatch(section, -1) {
		p := m[1]
		if strings.Contains(p, "/") {
			if sp := strings.IndexAny(p, " \t"); sp >= 0 {
				p = p[:sp]
			}
			out = append(out, p)
		}
	}
	return out
}

func round1(n float64) float64 {
	return math.Floor(n*10+0.5) / 10
}

// AttributeSpend splits staged lines, minutes, and optional tokens across issues (matching spend.attribute).
func AttributeSpend(dir string, issues []store.Item, stats []FileStat, minutes float64, how string, hasTokens bool, tokens int64) []SpendShare {
	type acc struct {
		id      string
		added   float64
		removed float64
		addInt  int
		remInt  int
		minutes float64
		how     string
		tokens  int64
	}
	shares := make(map[string]*acc, len(issues))
	order := make([]string, 0, len(issues))
	for _, issue := range issues {
		shares[issue.ID] = &acc{id: issue.ID, how: how}
		order = append(order, issue.ID)
	}
	owned := make(map[string][]string, len(issues))
	if len(issues) > 1 {
		for _, issue := range issues {
			owned[issue.ID] = OwnedPaths(dir, issue)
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
	type fracItem struct {
		id   string
		frac float64
	}
	apportion := func(addedField bool, total int) {
		floors := 0
		rest := make([]fracItem, 0, len(order))
		for _, id := range order {
			v := shares[id].removed
			if addedField {
				v = shares[id].added
			}
			fl := int(math.Floor(v))
			floors += fl
			rest = append(rest, fracItem{id: id, frac: v - float64(fl)})
			if addedField {
				shares[id].addInt = fl
			} else {
				shares[id].remInt = fl
			}
		}
		sort.Slice(rest, func(i, j int) bool {
			if rest[i].frac == rest[j].frac {
				return rest[i].id < rest[j].id
			}
			return rest[i].frac > rest[j].frac
		})
		for i := 0; i < total-floors && i < len(rest); i++ {
			if addedField {
				shares[rest[i].id].addInt++
			} else {
				shares[rest[i].id].remInt++
			}
		}
	}

	tokenParts := make([]fracItem, 0, len(order))
	var tokenFloors int64
	for _, id := range order {
		s := shares[id]
		weight := 1.0 / float64(len(order))
		if totalAdded > 0 {
			weight = s.added / totalAdded
		}
		s.minutes = round1(minutes * weight)
		if hasTokens {
			exact := float64(tokens) * weight
			fl := int64(math.Floor(exact))
			tokenFloors += fl
			s.tokens = fl
			tokenParts = append(tokenParts, fracItem{id: id, frac: exact - float64(fl)})
		}
	}
	if hasTokens {
		sort.Slice(tokenParts, func(i, j int) bool {
			if tokenParts[i].frac == tokenParts[j].frac {
				return tokenParts[i].id < tokenParts[j].id
			}
			return tokenParts[i].frac > tokenParts[j].frac
		})
		for i := int64(0); i < tokens-tokenFloors && int(i) < len(tokenParts); i++ {
			shares[tokenParts[i].id].tokens++
		}
	}
	apportion(true, sumAdded)
	apportion(false, sumRemoved)

	out := make([]SpendShare, 0, len(order))
	for _, id := range order {
		s := shares[id]
		h := s.how
		if len(order) > 1 && how != "explicit" {
			h = how + "+proportional"
		}
		out = append(out, SpendShare{
			ID:        s.id,
			Added:     s.addInt,
			Removed:   s.remInt,
			Minutes:   s.minutes,
			How:       h,
			HasTokens: hasTokens,
			Tokens:    s.tokens,
		})
	}
	return out
}

// CommitSpendRows builds the measured spend rows for one tool commit (matching ledger.commitRows).
func CommitSpendRows(message, when, phase string, shares []SpendShare, modelName string, reading *guardutil.SessionRead, readingFlags string) []model.SpendRow {
	subject := message
	if nl := strings.IndexByte(subject, '\n'); nl >= 0 {
		subject = subject[:nl]
	}
	rows := make([]model.SpendRow, 0, len(shares))
	for i, share := range shares {
		var mine *guardutil.SessionRead
		if i == 0 {
			mine = reading
		}
		var tok *int64
		var ai *float64
		unmeasured := "tokens,wall,cpu,ai"
		mName := modelName
		if mine != nil {
			if mine.HasTokens {
				v := mine.Tokens
				tok = &v
			}
			if mine.HasAI {
				v := mine.AI
				ai = &v
			}
			if mName == "" {
				mName = mine.Model
			}
			unmeasured = readingFlags
		}
		rows = append(rows, model.SpendRow{
			When:       when,
			Subject:    subject,
			Added:      share.Added,
			Removed:    share.Removed,
			Minutes:    0,
			How:        "measured",
			Phase:      phase,
			Tokens:     tok,
			Model:      mName,
			AI:         ai,
			Unmeasured: unmeasured,
		})
	}
	return rows
}

// CommitSpendTrailers formats the Issue: and Session: trailers for a tool commit (matching ledger.commitTrailers).
func CommitSpendTrailers(phase string, shares []SpendShare, rows []model.SpendRow, note string) []string {
	lines := make([]string, 0, len(shares)+1)
	for i, share := range shares {
		row := rows[i]
		line := fmt.Sprintf("Issue: %s +%d/-%d %.1fm", share.ID, share.Added, share.Removed, share.Minutes)
		if phase != "build" {
			line += " " + phase
		}
		if row.Tokens != nil {
			line += fmt.Sprintf(" %d tokens", *row.Tokens)
		} else if share.HasTokens {
			line += fmt.Sprintf(" %d tokens", share.Tokens)
		}
		if row.Model != "" {
			line += " " + row.Model
		}
		lines = append(lines, line)
	}
	if note != "" {
		lines = append(lines, "Session: "+note)
	}
	return lines
}

// SumSpend sums lines, minutes, records, and tokens over rows (matching ledger.sum).
func SumSpend(rows []model.SpendRow) SpendTotals {
	t := SpendTotals{Records: len(rows)}
	tm := 0
	for _, r := range rows {
		t.Added += r.Added
		t.Removed += r.Removed
		tm += int(math.Floor(r.Minutes*10 + 0.5))
		if r.Tokens != nil {
			t.Tokens += *r.Tokens
		}
	}
	t.Minutes = float64(tm) / 10.0
	return t
}

// SpendByPhase groups rows by phase and returns per-phase totals.
func SpendByPhase(rows []model.SpendRow) map[string]SpendTotals {
	groups := make(map[string][]model.SpendRow)
	for _, p := range ledgerPhases {
		groups[p] = nil
	}
	for _, r := range rows {
		groups[r.Phase] = append(groups[r.Phase], r)
	}
	out := make(map[string]SpendTotals, len(groups))
	for p, g := range groups {
		out[p] = SumSpend(g)
	}
	return out
}

// WriteRaftSpend writes the raft spend.md summary from its members' spend files (matching spend.writeRaft).
func WriteRaftSpend(dir string, tracker *store.Tracker, raft store.Item) error {
	raftRaw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc)))
	raftTitle := cli.LenientFront(string(raftRaw))["title"]
	lines := []string{
		fmt.Sprintf("# Spend: %s %s", raft.ID, raftTitle),
		"",
		"| issue | type | emergent | +lines | -lines | minutes | tokens |",
		"|---|---|---|---|---|---|---|",
	}
	members, err := tracker.Members(raft.ID)
	if err != nil {
		return err
	}
	all := make([]model.SpendRow, 0)
	for _, issue := range members {
		rows, rerr := model.ReadSpendRows(filepath.Join(dir, filepath.FromSlash(issue.Dir)))
		if rerr != nil {
			return rerr
		}
		t := SumSpend(rows)
		mRaw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(issue.Doc)))
		em := ""
		if cli.LenientFront(string(mRaw))["emergent"] == "true" {
			em = "yes"
		}
		itype, terr := tracker.TypeOf(issue)
		if terr != nil {
			return terr
		}
		lines = append(lines, fmt.Sprintf("| %s | %s | %s | %d | %d | %.1f | %d |", issue.ID, itype, em, t.Added, t.Removed, t.Minutes, t.Tokens))
		all = append(all, rows...)
	}
	sum := SumSpend(all)
	lines = append(lines, fmt.Sprintf("\n**Total:** +%d / -%d lines, %.1f agent-minutes, %d tokens over %d records", sum.Added, sum.Removed, sum.Minutes, sum.Tokens, sum.Records))
	lines = append(lines, fmt.Sprintf("<!-- totals: added=%d removed=%d minutes=%.1f records=%d tokens=%d -->", sum.Added, sum.Removed, sum.Minutes, sum.Records, sum.Tokens))
	lines = append(lines, "", "| phase | +lines | -lines | minutes | tokens |", "|---|---|---|---|---|")
	by := SpendByPhase(all)
	for _, p := range ledgerPhases {
		t := by[p]
		if t.Records > 0 {
			lines = append(lines, fmt.Sprintf("| %s | %d | %d | %.1f | %d |", p, t.Added, t.Removed, t.Minutes, t.Tokens))
		}
	}
	return os.WriteFile(filepath.Join(dir, filepath.FromSlash(raft.Dir), "spend.md"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func cleanTSVCell(s string) string {
	return strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(s)
}

func canonicalSpendFlags(s string) string {
	if s == "" {
		return ""
	}
	have := make(map[string]bool)
	for _, p := range strings.Split(s, ",") {
		if p != "" {
			have[p] = true
		}
	}
	out := make([]string, 0, len(spendFlagOrder))
	for _, name := range spendFlagOrder {
		if have[name] {
			out = append(out, name)
		}
	}
	return strings.Join(out, ",")
}

func hasSpendFlag(flags, name string) bool {
	return flags != "" && strings.Contains(","+flags+",", ","+name+",")
}

func parseMeasureLines(text string) []model.BufferLine {
	out := make([]model.BufferLine, 0)
	for _, raw := range strings.Split(text, "\n") {
		if raw == "" {
			continue
		}
		p := strings.Split(raw, "\t")
		if len(p) < 14 {
			continue
		}
		msVal, err := strconv.ParseFloat(p[0], 64)
		if err != nil {
			continue
		}
		optFloat := func(s string) *float64 {
			if s == "" {
				return nil
			}
			v, perr := strconv.ParseFloat(s, 64)
			if perr != nil {
				return nil
			}
			return &v
		}
		optInt := func(s string) *int64 {
			if s == "" {
				return nil
			}
			if v, perr := strconv.ParseInt(s, 10, 64); perr == nil {
				return &v
			}
			if f, perr := strconv.ParseFloat(s, 64); perr == nil {
				v := int64(math.Floor(f))
				return &v
			}
			return nil
		}
		out = append(out, model.BufferLine{
			MS:         int64(msVal),
			Kind:       p[1],
			Phase:      p[2],
			Subject:    p[3],
			Wall:       optFloat(p[4]),
			CPU:        optFloat(p[5]),
			AI:         optFloat(p[6]),
			Test:       optFloat(p[7]),
			Tokens:     optInt(p[8]),
			Model:      p[9],
			Unmeasured: canonicalSpendFlags(p[10]),
			ID:         p[11],
			Branch:     p[12],
			Head:       p[13],
		})
	}
	return out
}

func renderMeasureLines(lines []model.BufferLine) string {
	if len(lines) == 0 {
		return ""
	}
	fmtF := func(v *float64) string {
		if v == nil {
			return ""
		}
		return fmt.Sprintf("%.3f", *v)
	}
	fmtI := func(v *int64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatInt(*v, 10)
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, strings.Join([]string{
			strconv.FormatInt(l.MS, 10),
			cleanTSVCell(l.Kind),
			cleanTSVCell(l.Phase),
			cleanTSVCell(l.Subject),
			fmtF(l.Wall),
			fmtF(l.CPU),
			fmtF(l.AI),
			fmtF(l.Test),
			fmtI(l.Tokens),
			cleanTSVCell(l.Model),
			cleanTSVCell(canonicalSpendFlags(l.Unmeasured)),
			cleanTSVCell(l.ID),
			cleanTSVCell(l.Branch),
			cleanTSVCell(l.Head),
		}, "\t"))
	}
	return strings.Join(out, "\n") + "\n"
}

func appendCostTSV(existing string, hasExisting bool, rows []model.SpendRow) string {
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		flags := canonicalSpendFlags(r.Unmeasured)
		shownF := func(name string, v *float64) string {
			if hasSpendFlag(flags, name) || v == nil {
				return ""
			}
			return fmt.Sprintf("%.3f", *v)
		}
		shownI := func(name string, v *int64) string {
			if hasSpendFlag(flags, name) || v == nil {
				return ""
			}
			return strconv.FormatInt(*v, 10)
		}
		lines = append(lines, strings.Join([]string{
			cleanTSVCell(r.When),
			cleanTSVCell(r.Subject),
			strconv.Itoa(r.Added),
			strconv.Itoa(r.Removed),
			cleanTSVCell(r.Phase),
			shownI("tokens", r.Tokens),
			cleanTSVCell(r.Model),
			shownF("wall", r.Wall),
			shownF("cpu", r.CPU),
			shownF("ai", r.AI),
			shownF("test", r.Test),
			cleanTSVCell(flags),
		}, "\t"))
	}
	chunk := strings.Join(lines, "\n")
	if chunk != "" {
		chunk += "\n"
	}
	if !hasExisting || existing == "" {
		return measureBufferHeader + "\n" + chunk
	}
	if !strings.HasSuffix(existing, "\n") {
		existing += "\n"
	}
	return existing + chunk
}

func costWriterName(top string) string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "host"
	} else {
		host = strings.Fields(host)[0]
	}
	host = hostCleanRe.ReplaceAllString(strings.ToLower(host), "-")
	var sum uint64
	for i := 0; i < len(top); i++ {
		sum = (sum*33 + uint64(top[i])) % 4294967296
	}
	return fmt.Sprintf("%s-%08x", host, sum)
}

func foldMeasureBuffer(lines []model.BufferLine, ids []string, branch, head string, nowMs int64, takeBegins bool) (map[string][]model.SpendRow, []model.BufferLine) {
	want := make(map[string]bool)
	issues := make([]string, 0)
	all := make([]string, 0)
	for _, id := range ids {
		if id == "" {
			continue
		}
		want[id] = true
		all = append(all, id)
		if !strings.HasPrefix(id, "R") {
			issues = append(issues, id)
		}
	}
	sort.Strings(issues)
	sort.Strings(all)
	home := ""
	if len(issues) > 0 {
		home = issues[0]
	} else if len(all) > 0 {
		home = all[0]
	}
	mine := func(l model.BufferLine) bool {
		if l.ID != "" {
			return want[l.ID]
		}
		if home == "" {
			return false
		}
		if l.Branch != "" {
			return l.Branch == branch
		}
		return l.Head != "" && l.Head == head
	}
	kept := make([]model.BufferLine, 0)
	taken := make([]model.BufferLine, 0)
	for _, l := range lines {
		if l.Kind == "mark" || l.Kind == "piece" {
			kept = append(kept, l)
		} else if nowMs-l.MS <= measureBufferAgeMs {
			if mine(l) && (l.Kind != "begin" || takeBegins) {
				taken = append(taken, l)
			} else {
				kept = append(kept, l)
			}
		}
	}
	dest := func(l model.BufferLine) string {
		if l.ID != "" && want[l.ID] && !strings.HasPrefix(l.ID, "R") {
			return l.ID
		}
		if home != "" {
			return home
		}
		return l.ID
	}
	stageOf := func(l model.BufferLine) string {
		stage := ""
		for _, m := range taken {
			if m.Kind == "begin" && m.MS <= l.MS && mine(m) {
				stage = m.Phase
			}
		}
		for _, m := range kept {
			if m.Kind == "begin" && m.MS <= l.MS && mine(m) {
				stage = m.Phase
			}
		}
		return stage
	}
	rows := make(map[string][]model.SpendRow)
	addRow := func(id string, r model.SpendRow) {
		if id == "" || strings.HasPrefix(id, "R") {
			return
		}
		rows[id] = append(rows[id], r)
	}
	type grp struct {
		n     int
		wall  float64
		cpu   float64
		ms    int64
		id    string
		stage string
	}
	groups := make(map[string]*grp)
	order := make([]string, 0)
	whenOf := func(ms int64) string {
		return time.Unix(ms/1000, 0).UTC().Format("2006-01-02 15:04")
	}
	for _, l := range taken {
		if l.Kind == "run" {
			stage := stageOf(l)
			id := dest(l)
			key := id + "\t" + stage
			g, ok := groups[key]
			if !ok {
				g = &grp{ms: l.MS, id: id, stage: stage}
				groups[key] = g
				order = append(order, key)
			}
			g.n++
			if l.Wall != nil {
				g.wall += *l.Wall
			}
			if l.CPU != nil {
				g.cpu += *l.CPU
			}
			if l.MS > g.ms {
				g.ms = l.MS
			}
		} else if l.Kind == "test" || l.Kind == "row" {
			phase := l.Phase
			if phase == "" {
				phase = "test"
			}
			addRow(dest(l), model.SpendRow{
				When:       whenOf(l.MS),
				Subject:    l.Subject,
				How:        "measured",
				Phase:      phase,
				Tokens:     l.Tokens,
				Model:      l.Model,
				Wall:       l.Wall,
				CPU:        l.CPU,
				AI:         l.AI,
				Test:       l.Test,
				Unmeasured: canonicalSpendFlags(l.Unmeasured),
			})
		}
	}
	for _, key := range order {
		g := groups[key]
		subj := fmt.Sprintf("%d runs", g.n)
		if g.n == 1 {
			subj = "1 run"
		}
		if g.stage != "" {
			subj += " " + g.stage
		}
		w, c := g.wall, g.cpu
		addRow(g.id, model.SpendRow{
			When:       whenOf(g.ms),
			Subject:    subj,
			How:        "measured",
			Phase:      "other",
			Wall:       &w,
			CPU:        &c,
			Unmeasured: "tokens,ai",
		})
	}
	return rows, kept
}

// PlanCostRows prepares spend.d/<writer>.tsv updates and the remaining measure.tsv buffer (matching costrow.plan).
func PlanCostRows(ctx context.Context, top string, env []string, homes map[string]string, extra map[string][]model.SpendRow, takeBegins bool) PlannedCost {
	bufPath := filepath.Join(top, ".cache", "measure.tsv")
	hasPrev := false
	prev := ""
	if raw, err := os.ReadFile(bufPath); err == nil {
		hasPrev = true
		prev = string(raw)
	}
	lines := parseMeasureLines(prev)
	bOut, _, bCode, bErr := cli.GitRun(ctx, top, env, "rev-parse", "--abbrev-ref", "HEAD")
	hOut, _, hCode, hErr := cli.GitRun(ctx, top, env, "rev-parse", "HEAD")
	branch := ""
	if bErr == nil && bCode == 0 {
		branch = strings.TrimSpace(bOut)
		if branch == "HEAD" {
			branch = ""
		}
	}
	head := ""
	if hErr == nil && hCode == 0 {
		head = strings.TrimSpace(hOut)
	}
	ids := guardutil.SortedKeys(homes)
	byID, kept := foldMeasureBuffer(lines, ids, branch, head, time.Now().UnixMilli(), takeBegins)
	took := make(map[string][]model.SpendRow, len(byID))
	for id, list := range byID {
		cp := make([]model.SpendRow, len(list))
		copy(cp, list)
		took[id] = cp
	}
	for id, more := range extra {
		byID[id] = append(byID[id], more...)
	}
	writer := costWriterName(top)
	files := make([]PlannedCostFile, 0)
	for _, id := range guardutil.SortedKeys(byID) {
		list := byID[id]
		relDir := homes[id]
		if relDir == "" || len(list) == 0 || strings.HasPrefix(id, "R") {
			continue
		}
		relFile := relDir + "/spend.d/" + writer + ".tsv"
		absFile := filepath.Join(top, filepath.FromSlash(relFile))
		hadPrev := false
		had := ""
		if raw, err := os.ReadFile(absFile); err == nil {
			hadPrev = true
			had = string(raw)
		}
		files = append(files, PlannedCostFile{
			Path:     relFile,
			Text:     appendCostTSV(had, hadPrev, list),
			HasPrev:  hadPrev,
			Previous: had,
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return PlannedCost{
		Files:          files,
		BufferText:     renderMeasureLines(kept),
		HasBufPrev:     hasPrev,
		BufferPrevious: prev,
		Rows:           took,
	}
}

// WriteCostFiles writes the planned spend.d files relative to top and returns their relative paths.
func WriteCostFiles(top string, planned PlannedCost) ([]string, error) {
	paths := make([]string, 0, len(planned.Files))
	for _, f := range planned.Files {
		abs := filepath.Join(top, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(abs, []byte(f.Text), 0o644); err != nil {
			return nil, err
		}
		paths = append(paths, f.Path)
	}
	return paths, nil
}

// RestoreCostFiles reverts any spend.d files written by WriteCostFiles.
func RestoreCostFiles(top string, planned PlannedCost) {
	for _, f := range planned.Files {
		abs := filepath.Join(top, filepath.FromSlash(f.Path))
		if !f.HasPrev {
			_ = os.Remove(abs)
		} else {
			_ = os.WriteFile(abs, []byte(f.Previous), 0o644)
		}
	}
}

// WriteCostBuffer persists the folded measure.tsv buffer, preserving lines appended concurrently.
func WriteCostBuffer(top string, planned PlannedCost) error {
	bufPath := filepath.Join(top, ".cache", "measure.tsv")
	text := planned.BufferText
	if planned.HasBufPrev {
		if raw, err := os.ReadFile(bufPath); err == nil {
			cur := string(raw)
			if strings.HasPrefix(cur, planned.BufferPrevious) && len(cur) > len(planned.BufferPrevious) {
				text += cur[len(planned.BufferPrevious):]
			}
		}
	}
	if text == "" {
		if guardutil.IsFile(bufPath) {
			return os.Remove(bufPath)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(bufPath), 0o755); err != nil {
		return err
	}
	return fsx.ReplaceFile(bufPath, []byte(text), 0o644)
}

// RecordAndCommit stages all changes, records spend rows and raft spend, updates watch files, commits, emits live events, and pushes.
func RecordAndCommit(ctx context.Context, env guardutil.Env, tracker *store.Tracker, in RecordCommitInput) (map[string][]model.SpendRow, error) {
	e := env.Normalized()
	phase := in.Phase
	if phase == "" {
		phase = "build"
	}
	unmerged, err := Git(ctx, e.RepoRoot, e.Environ, "ls-files", "-u")
	if err != nil {
		return nil, err
	}
	if unmerged != "" {
		return nil, stateutil.CLIFail("unmerged paths: resolve the merge first")
	}
	if gout, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", "-A"); err != nil || code != 0 {
		return nil, GitFailure([]string{"add", "-A"}, code, gout, stderr, err)
	}
	emitter := DefaultEmitter()
	filedReviews := emitter.StagedReviews(ctx, e)

	issues := make([]store.Item, 0)
	how := ""
	if len(in.IssueIDs) > 0 {
		how = "explicit"
		for _, id := range in.IssueIDs {
			it, gerr := tracker.Get(id)
			if gerr != nil {
				return nil, stateutil.EngineErr(gerr)
			}
			issues = append(issues, *it)
		}
	} else {
		focusPath := filepath.Join(e.RepoRoot, filepath.FromSlash(FocusFile))
		var focusItem *store.Item
		if raw, ferr := os.ReadFile(focusPath); ferr == nil {
			if fid := strings.TrimSpace(string(raw)); fid != "" {
				if found, err := tracker.Find(fid); err == nil && found != nil {
					focusItem = found
				}
			}
		}
		if focusItem != nil {
			how = "focus"
			issues = append(issues, *focusItem)
		} else {
			how = "raft"
			var merr error
			issues, merr = tracker.Members(in.Raft.ID)
			if merr != nil {
				return nil, stateutil.EngineErr(merr)
			}
		}
	}

	stats, err := StagedStats(ctx, e.RepoRoot, e.Environ, tracker, in.IsDone)
	if err != nil {
		return nil, err
	}
	shares := AttributeSpend(e.RepoRoot, issues, stats, in.ExplicitMinutes, how, in.HasTokens, in.Tokens)
	foldHomes := make(map[string]string, len(shares))
	extraRows := make(map[string][]model.SpendRow)
	if in.Reading != nil {
		fmt.Fprintf(e.Stdout, "session: %s\n", in.Reading.Note)
	}
	kept := make([]SpendShare, 0, len(shares))
	for _, share := range shares {
		issue, gerr := tracker.Get(share.ID)
		if gerr != nil {
			return nil, stateutil.EngineErr(gerr)
		}
		foldHomes[share.ID] = issue.Dir
		var tok int64
		if share.HasTokens {
			tok = share.Tokens
		}
		if phase == "build" && share.Added+share.Removed == 0 && share.Minutes < 0.1 && tok == 0 {
			continue
		}
		kept = append(kept, share)
	}
	keptAny := len(kept) > 0
	flags := ""
	note := ""
	if in.Reading != nil {
		flags = guardutil.SessionFlags(*in.Reading)
		note = in.Reading.Note
	}
	when := time.Now().UTC().Format("2006-01-02 15:04")
	rows := CommitSpendRows(in.Message, when, phase, kept, in.Model, in.Reading, flags)
	for i, share := range kept {
		extraRows[share.ID] = append(extraRows[share.ID], rows[i])
	}
	for id, carriedRows := range in.Carry {
		extraRows[id] = append(extraRows[id], carriedRows...)
	}
	trailers := CommitSpendTrailers(phase, kept, rows, note)
	topOut, _, topCode, topErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--show-toplevel")
	top := e.RepoRoot
	if topErr == nil && topCode == 0 && strings.TrimSpace(topOut) != "" {
		top = strings.TrimSpace(topOut)
	}
	planned := PlanCostRows(ctx, top, e.Environ, foldHomes, extraRows, false)
	took := make(map[string][]model.SpendRow)
	for id, cr := range in.Carry {
		took[id] = append(took[id], cr...)
	}
	for id, pr := range planned.Rows {
		took[id] = append(took[id], pr...)
	}
	folded, werr := WriteCostFiles(top, planned)
	if werr != nil {
		RestoreCostFiles(top, planned)
		return nil, stateutil.EngineErr(werr)
	}
	if keptAny && len(folded) == 0 {
		return nil, stateutil.CLIFail("could not write the measured row")
	}
	if err := WriteRaftSpend(e.RepoRoot, tracker, in.Raft); err != nil {
		RestoreCostFiles(top, planned)
		return nil, stateutil.EngineErr(err)
	}
	for _, r := range tracker.Roots() {
		if guardutil.IsDir(filepath.Join(e.RepoRoot, filepath.FromSlash(r))) {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", "-A", r)
		}
	}
	if err := WatchUpkeep(ctx, e); err != nil {
		RestoreCostFiles(top, planned)
		return nil, err
	}
	if gout, stderr, code, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "--quiet", "-m", in.Message, "-m", strings.Join(trailers, "\n")); cerr != nil || code != 0 {
		RestoreCostFiles(top, planned)
		return nil, GitFailure([]string{"commit", "--quiet", "-m", in.Message, "-m", strings.Join(trailers, "\n")}, code, gout, stderr, cerr)
	}
	_ = WriteCostBuffer(top, planned)
	fmt.Fprintf(e.Stdout, "committed: %s\n  %s\n", in.Message, strings.Join(trailers, "\n  "))
	emitter.ReviewsFiled(ctx, e, filedReviews)
	for i, share := range kept {
		var tok int64
		if share.HasTokens {
			tok = share.Tokens
		}
		var ai float64
		if i == 0 && in.Reading != nil && in.Reading.HasAI {
			ai = in.Reading.AI
		}
		emitter.Spent(ctx, e, share.ID, phase, rows[i].Model, tok, ai, 0)
	}
	if err := GitPush(ctx, e.RepoRoot, e.Environ); err != nil {
		return nil, err
	}
	return took, nil
}

// ReviewNoteFor returns the same-model review note when modelName matches a writer spend row of item in phase.
func ReviewNoteFor(dir string, tracker *store.Tracker, item store.Item, phase, modelName string) string {
	owners := []store.Item{item}
	if item.Kind == store.KindRaft && phase == "build" {
		if members, err := tracker.Members(item.ID); err == nil {
			owners = members
		}
	}
	writers := make([]string, 0)
	seen := make(map[string]bool)
	for _, owner := range owners {
		rows, err := model.ReadSpendRows(filepath.Join(dir, filepath.FromSlash(owner.Dir)))
		if err != nil {
			return ""
		}
		for _, r := range rows {
			if r.Phase == phase && r.Model != "" && !seen[r.Model] {
				seen[r.Model] = true
				writers = append(writers, r.Model)
			}
		}
	}
	for _, w := range writers {
		if guardutil.SameModel(modelName, w) {
			return fmt.Sprintf("(same-model: reviewed on %s's model, which wrote the text)", w)
		}
	}
	return ""
}

// --- Watch map helpers (port of watch.luau, watchrewrite.luau, watchcmd.capture, watchcmd.upkeep) ---

// WatchIsWatch reports whether path is a watch.txt or *.watch.txt file.
func WatchIsWatch(path string) bool {
	return path == "watch.txt" || strings.HasSuffix(path, ".watch.txt") || strings.HasSuffix(path, "/watch.txt")
}

// WatchFileFor returns the watch file path covering spec.
func WatchFileFor(spec string) string {
	if m := watchAcceptSpecRe.FindStringSubmatch(spec); m != nil {
		dir := m[1]
		if dir == "" {
			dir = m[2]
		}
		return dir + "/watch.txt"
	}
	if strings.HasSuffix(spec, ".spec.luau") {
		return strings.TrimSuffix(spec, ".spec.luau") + ".watch.txt"
	}
	return spec + ".watch.txt"
}

// WatchIsSource reports whether path is a source file a watch list may name.
func WatchIsSource(path string) bool {
	if path == "" || strings.HasPrefix(path, "/") {
		return false
	}
	if strings.Contains(path, "/.tracker/") || strings.HasPrefix(path, ".tracker/") ||
		strings.Contains(path, "/.trackers/") || strings.HasPrefix(path, ".trackers/") {
		return false
	}
	if strings.HasSuffix(path, ".md") && !watchAgentMdRe.MatchString(path) {
		return false
	}
	if strings.Contains(path, "/skills/") || strings.HasPrefix(path, "skills/") {
		return false
	}
	if strings.Contains(path, "/lessons/") || strings.HasPrefix(path, "lessons/") {
		return false
	}
	if strings.HasSuffix(path, ".spec.luau") || WatchIsWatch(path) {
		return false
	}
	switch path {
	case "z-nile/next", "z-nile/compaction.txt", "z-nile/watch-passed",
		".trackers/next", ".trackers/compaction.txt", ".trackers/watch-passed":
		return false
	}
	return true
}

// WatchUnique returns a sorted deduplicated slice of paths.
func WatchUnique(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// WatchRender formats paths as a sorted watch file body.
func WatchRender(paths []string) string {
	list := WatchUnique(paths)
	if len(list) == 0 {
		return ""
	}
	return strings.Join(list, "\n") + "\n"
}

// WatchParse parses and validates a watch file body.
func WatchParse(text string) ([]string, error) {
	out := make([]string, 0)
	prev := ""
	lines := strings.Split(text, "\n")
	for idx, line := range lines {
		n := idx + 1
		if line == "" {
			continue
		}
		if line != strings.TrimSpace(line) || strings.ContainsAny(line, " \t\r") {
			return nil, fmt.Errorf("line %d: a path has whitespace", n)
		}
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "/") {
			return nil, fmt.Errorf("line %d: %s is not a repository-relative path", n, line)
		}
		for _, comp := range strings.Split(line, "/") {
			if comp == ".." || comp == "." {
				return nil, fmt.Errorf("line %d: %s contains %s", n, line, comp)
			}
		}
		if strings.HasSuffix(line, "/") {
			return nil, fmt.Errorf("line %d: %s is a directory", n, line)
		}
		if prev != "" && line == prev {
			return nil, fmt.Errorf("line %d: %s is duplicated", n, line)
		}
		if prev != "" && line < prev {
			return nil, fmt.Errorf("line %d: %s is out of order", n, line)
		}
		prev = line
		out = append(out, line)
	}
	return out, nil
}

// WatchForSuite filters paths to those belonging to spec's suite.
func WatchForSuite(spec string, paths []string, reg *projects.Registry) []string {
	tooling := strings.HasPrefix(spec, "z-nile/") || strings.HasPrefix(spec, ".trackers/z-nile/")
	catchAll := strings.HasPrefix(spec, "tests/") || strings.HasPrefix(spec, ".trackers/__root__/")
	namedHomes := watchGameHomes
	if reg != nil {
		namedHomes = make(map[string]bool)
		for _, p := range reg.Projects {
			if p.Home != "." {
				namedHomes[p.Home] = true
			}
		}
	}
	specProject := ""
	if rest, ok := strings.CutPrefix(spec, ".trackers/"); ok {
		if sl := strings.IndexByte(rest, '/'); sl > 0 {
			specProject = rest[:sl]
		}
	} else if sl := strings.IndexByte(spec, '/'); sl > 0 {
		specProject = spec[:sl]
	}
	customNamed := !tooling && !catchAll && reg != nil && specProject != "" && !watchGameHomes[specProject]
	hasArcade := false
	if reg != nil {
		_, hasArcade = reg.Named("arcade")
	}
	out := make([]string, 0)
	for _, p := range paths {
		home := ""
		if sl := strings.IndexByte(p, '/'); sl > 0 {
			home = p[:sl]
		}
		keep := false
		switch {
		case tooling:
			keep = home == "" || home == "z-nile" || home == "scripts" || home == ".agents" || home == ".claude" || strings.HasPrefix(p, ".github/")
		case catchAll:
			keep = !watchSharedRoot[p] && p != ".trackers" && p != ".tracker" &&
				home != ".trackers" && home != ".tracker" && home != "z-nile" &&
				home != "scripts" && home != ".agents" && home != ".claude" &&
				home != ".github" && !namedHomes[home]
		case customNamed:
			keep = home == specProject || (hasArcade && home == "arcade")
		default:
			keep = watchGameHomes[home]
		}
		if keep {
			out = append(out, p)
		}
	}
	return WatchUnique(out)
}

// WatchSourceOf returns sorted unique source paths from paths.
func WatchSourceOf(paths []string) []string {
	out := make([]string, 0)
	for _, p := range paths {
		if WatchIsSource(p) {
			out = append(out, p)
		}
	}
	return WatchUnique(out)
}

// WatchRewrite applies renames and deletes to a watch path list.
func WatchRewrite(paths []string, renames map[string]string, deletes map[string]bool) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if deletes[p] {
			continue
		}
		if next, ok := renames[p]; ok {
			out = append(out, next)
		} else {
			out = append(out, p)
		}
	}
	return WatchUnique(out)
}

// WatchUpkeep rewrites tracked watch files when staged renames or deletes touch watched paths (matching watchcmd.upkeep).
func WatchUpkeep(ctx context.Context, env guardutil.Env) error {
	e := env.Normalized()
	status, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "diff", "--cached", "--find-renames", "--name-status", "HEAD")
	if err != nil || code != 0 {
		return GitFailure([]string{"diff", "--cached", "--find-renames", "--name-status", "HEAD"}, code, status, stderr, err)
	}
	renames := make(map[string]string)
	deletes := make(map[string]bool)
	any := false
	for _, line := range strings.Split(status, "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) >= 2 && parts[0] == "D" {
			deletes[parts[1]] = true
			any = true
		} else if len(parts) >= 3 && strings.HasPrefix(parts[0], "R") {
			renames[parts[1]] = parts[2]
			any = true
		}
	}
	if !any {
		return nil
	}
	listed, _, lCode, lErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-files", "-z")
	if lErr != nil || lCode != 0 {
		return nil
	}
	for _, p := range strings.Split(listed, "\x00") {
		if p == "" || !WatchIsWatch(p) || deletes[p] || renames[p] != "" {
			continue
		}
		abs := filepath.Join(e.RepoRoot, filepath.FromSlash(p))
		if !guardutil.IsFile(abs) {
			continue
		}
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			continue
		}
		paths, perr := WatchParse(string(raw))
		if perr != nil {
			fmt.Fprintf(e.Stderr, "watch: %s: %s\n", p, perr.Error())
			continue
		}
		nextp := WatchRewrite(paths, renames, deletes)
		if strings.Join(nextp, "\n") != strings.Join(paths, "\n") {
			if werr := os.WriteFile(abs, []byte(WatchRender(nextp)), 0o644); werr != nil {
				return stateutil.EngineErr(werr)
			}
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", "--", p)
			fmt.Fprintf(e.Stdout, "watch: rewrote %s\n", p)
		}
	}
	return nil
}

func watchNormalizePath(path string) string {
	parts := make([]string, 0)
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			if len(parts) == 0 || parts[len(parts)-1] == ".." {
				parts = append(parts, "..")
			} else {
				parts = parts[:len(parts)-1]
			}
		} else {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

func watchResolvedRequires(repoRoot, spec, text string) []string {
	reqSet := make(map[string]bool)
	reqs := make([]string, 0)
	for _, re := range []*regexp.Regexp{watchRequireDqRe, watchRequireSqRe, watchRequireBtRe} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if !reqSet[m[1]] {
				reqSet[m[1]] = true
				reqs = append(reqs, m[1])
			}
		}
	}
	aliases := loadLuaurcAliases(repoRoot, filepath.Dir(filepath.FromSlash(spec)))
	out := make([]string, 0)
	for _, req := range reqs {
		p := resolveLuauRequire(repoRoot, spec, req, aliases)
		if p != "" && p != spec && !WatchIsWatch(p) && guardutil.IsFile(filepath.Join(repoRoot, filepath.FromSlash(p))) {
			if WatchIsSource(p) || strings.HasPrefix(p, "tests/lib/") || strings.Contains(p, "/tests/lib/") || p == "tests/run.luau" || strings.HasSuffix(p, "/tests/run.luau") {
				out = append(out, p)
			}
		}
	}
	return WatchUnique(out)
}

func loadLuaurcAliases(repoRoot, relDir string) map[string]string {
	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		absRoot = repoRoot
	}
	start := filepath.Clean(filepath.Join(absRoot, relDir))
	folders := make([]string, 0)
	at := start
	for {
		folders = append([]string{at}, folders...)
		parent := filepath.Dir(at)
		if parent == at {
			break
		}
		at = parent
	}
	out := make(map[string]string)
	for _, folder := range folders {
		rc := filepath.Join(folder, ".luaurc")
		raw, rerr := os.ReadFile(rc)
		if rerr != nil {
			continue
		}
		var cfg struct {
			Aliases map[string]string `json:"aliases"`
		}
		if json.Unmarshal(raw, &cfg) != nil {
			continue
		}
		for k, v := range cfg.Aliases {
			if strings.HasPrefix(v, "~") {
				continue
			}
			target := v
			if !filepath.IsAbs(target) {
				target = filepath.Join(folder, v)
			}
			if rel, relErr := filepath.Rel(absRoot, filepath.Clean(target)); relErr == nil {
				out[strings.ToLower(k)] = watchNormalizePath(filepath.ToSlash(rel))
			}
		}
	}
	return out
}

func resolveLuauRequire(repoRoot, from, spec string, aliases map[string]string) string {
	if strings.HasPrefix(spec, "@lune/") || strings.HasPrefix(spec, "@game/") {
		return ""
	}
	base := ""
	isInit := from == "init.luau" || strings.HasSuffix(from, "/init.luau")
	dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(from)))
	if strings.HasPrefix(spec, "@self/") || spec == "@self" {
		selfDir := strings.TrimSuffix(from, ".luau")
		if isInit {
			selfDir = dir
		}
		base = selfDir + strings.TrimPrefix(spec, "@self")
	} else if strings.HasPrefix(spec, "@") {
		rest := spec[1:]
		alias := rest
		tail := ""
		if sl := strings.IndexByte(rest, '/'); sl >= 0 {
			alias = rest[:sl]
			tail = rest[sl:]
		}
		target, ok := aliases[strings.ToLower(alias)]
		if !ok {
			return ""
		}
		base = target + tail
	} else {
		d := dir
		if isInit {
			d = filepath.ToSlash(filepath.Dir(filepath.FromSlash(d)))
		}
		base = d + "/" + spec
	}
	base = watchNormalizePath(base)
	if guardutil.IsFile(filepath.Join(repoRoot, filepath.FromSlash(base+".luau"))) {
		return base + ".luau"
	}
	if guardutil.IsFile(filepath.Join(repoRoot, filepath.FromSlash(base+"/init.luau"))) {
		return base + "/init.luau"
	}
	return ""
}

func listLuauFiles(repoRoot, relDir string) []string {
	abs := filepath.Join(repoRoot, filepath.FromSlash(relDir))
	if !guardutil.IsDir(abs) {
		return nil
	}
	out := make([]string, 0)
	_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".luau") {
			if rel, rerr := filepath.Rel(repoRoot, p); rerr == nil {
				out = append(out, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func watchEngineRefs(specText string, engineFiles map[string]bool) []string {
	out := make([]string, 0)
	hasInterp := false
	checkLit := func(lit string) {
		if watchInterpCmdRe.MatchString(lit) {
			hasInterp = true
			return
		}
		norm := watchInterpLeadRe.ReplaceAllString(lit, "")
		if strings.HasPrefix(norm, "engine/") {
			norm = "z-nile/" + norm
		}
		if engineFiles[norm] {
			out = append(out, norm)
		}
	}
	for _, re := range []*regexp.Regexp{watchQuoteDqRe, watchQuoteSqRe, watchQuoteBtRe} {
		for _, m := range re.FindAllStringSubmatch(specText, -1) {
			checkLit(m[1])
		}
	}
	if hasInterp {
		for _, re := range []*regexp.Regexp{watchCmdLitDqRe, watchCmdLitSqRe} {
			for _, m := range re.FindAllStringSubmatch(specText, -1) {
				cand := "z-nile/engine/cmd/" + m[1] + ".luau"
				if engineFiles[cand] {
					out = append(out, cand)
				}
			}
		}
	}
	return WatchUnique(out)
}

func filterMultiCmdSources(watchPath string, existing, sources []string, allowedCmds map[string]bool, totalCmds int) []string {
	const cmdPrefix = "z-nile/engine/cmd/"
	cmdCount := 0
	for _, s := range sources {
		if strings.HasPrefix(s, cmdPrefix) {
			cmdCount++
		}
	}
	if cmdCount <= 1 || cmdCount*2 <= totalCmds || watchWholeEngine[watchPath] || watchPath == "watch.txt" || strings.HasSuffix(watchPath, "/watch.txt") {
		return sources
	}
	existingSet := make(map[string]bool, len(existing))
	for _, p := range existing {
		existingSet[p] = true
	}
	out := make([]string, 0, len(sources))
	for _, s := range sources {
		if !strings.HasPrefix(s, cmdPrefix) || existingSet[s] || allowedCmds[s] {
			out = append(out, s)
		}
	}
	return out
}

// WatchCapture writes and stages watch files for one finished layer's diff (matching watchcmd.capture).
func WatchCapture(ctx context.Context, env guardutil.Env, memberID, memberDest string, all []string) error {
	e := env.Normalized()
	var regPtr *projects.Registry
	if reg, err := projects.Load(e.RepoRoot); err == nil {
		regPtr = &reg
	}
	changed := make([]string, 0, len(all))
	for _, p := range all {
		if guardutil.IsFile(filepath.Join(e.RepoRoot, filepath.FromSlash(p))) {
			changed = append(changed, p)
		}
	}
	sources := WatchSourceOf(changed)
	stageList := func(file string, paths []string) (bool, error) {
		if len(paths) == 0 {
			return false, nil
		}
		abs := filepath.Join(e.RepoRoot, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return false, err
		}
		if err := os.WriteFile(abs, []byte(WatchRender(paths)), 0o644); err != nil {
			return false, err
		}
		_, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", "--", file)
		if err != nil || code != 0 {
			return false, fmt.Errorf("git add -- %s failed: %s", file, strings.TrimSpace(stderr))
		}
		return true, nil
	}
	kept := func(spec string, paths []string) []string {
		filtered := WatchForSuite(spec, paths, regPtr)
		if len(filtered) > 0 {
			return filtered
		}
		abs := filepath.Join(e.RepoRoot, filepath.FromSlash(spec))
		raw, err := os.ReadFile(abs)
		if err != nil {
			return filtered
		}
		return WatchForSuite(spec, watchResolvedRequires(e.RepoRoot, spec, string(raw)), regPtr)
	}

	destAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(memberDest))
	if guardutil.IsDir(destAbs) {
		specs := make([]string, 0)
		if entries, err := os.ReadDir(destAbs); err == nil {
			for _, ent := range entries {
				if strings.HasSuffix(ent.Name(), ".spec.luau") {
					specs = append(specs, memberDest+"/"+ent.Name())
				}
			}
			sort.Strings(specs)
		}
		standIn := memberDest + "/stand.spec.luau"
		if len(specs) > 0 {
			standIn = specs[0]
		}
		paths := WatchForSuite(standIn, sources, regPtr)
		if len(paths) == 0 && len(specs) > 0 {
			req := make([]string, 0)
			for _, sp := range specs {
				if raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(sp))); rerr == nil {
					req = append(req, watchResolvedRequires(e.RepoRoot, sp, string(raw))...)
				}
			}
			paths = WatchForSuite(specs[0], req, regPtr)
		}
		file := memberDest + "/watch.txt"
		ok, err := stageList(file, paths)
		if err != nil {
			return stateutil.EngineErr(err)
		}
		if ok {
			fmt.Fprintf(e.Stdout, "watch: %s %s (%d)\n", memberID, file, len(paths))
		} else {
			fmt.Fprintf(e.Stdout, "watch: %s lists no source files and its specs require none (%s)\n", memberID, file)
		}
	}

	seen := make(map[string]bool)
	specs := make([]string, 0)
	for _, f := range changed {
		underTests := strings.Contains(f, "/tests/") || strings.HasPrefix(f, "tests/")
		if strings.HasSuffix(f, ".spec.luau") && underTests && !strings.Contains(f, "/tests/acceptance/") && !strings.HasPrefix(f, "tests/acceptance/") {
			if !seen[f] {
				seen[f] = true
				specs = append(specs, f)
			}
		}
	}
	sort.Strings(specs)

	var engineFileSet map[string]bool
	cmdInSources, cmdTotal := 0, 0
	for _, s := range sources {
		if strings.HasPrefix(s, "z-nile/engine/cmd/") {
			cmdInSources++
		}
	}
	if cmdInSources > 1 {
		engineFileSet = make(map[string]bool)
		for _, f := range listLuauFiles(e.RepoRoot, "z-nile/engine") {
			engineFileSet[f] = true
			if strings.HasPrefix(f, "z-nile/engine/cmd/") {
				cmdTotal++
			}
		}
	}
	for _, sp := range specs {
		file := WatchFileFor(sp)
		var existing []string
		if raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(file))); rerr == nil {
			parsed, perr := WatchParse(string(raw))
			if perr != nil {
				return stateutil.CLIFailf("watch: %s: %s", file, perr.Error())
			}
			existing = parsed
		}
		specSources := sources
		if engineFileSet != nil {
			allowedCmds := make(map[string]bool)
			if raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(sp))); rerr == nil {
				text := string(raw)
				for _, p := range watchResolvedRequires(e.RepoRoot, sp, text) {
					if strings.HasPrefix(p, "z-nile/engine/cmd/") {
						allowedCmds[p] = true
					}
				}
				for _, p := range watchEngineRefs(text, engineFileSet) {
					if strings.HasPrefix(p, "z-nile/engine/cmd/") {
						allowedCmds[p] = true
					}
				}
			}
			specSources = filterMultiCmdSources(file, existing, sources, allowedCmds, cmdTotal)
		}
		union := WatchUnique(append(append([]string(nil), existing...), WatchForSuite(sp, specSources, regPtr)...))
		paths := kept(sp, union)
		ok, err := stageList(file, paths)
		if err != nil {
			return stateutil.EngineErr(err)
		}
		if ok {
			fmt.Fprintf(e.Stdout, "watch: %s %s (%d)\n", sp, file, len(paths))
		} else {
			fmt.Fprintf(e.Stdout, "watch: %s lists no source files and requires none (%s)\n", sp, file)
		}
	}
	return nil
}
