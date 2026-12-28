// Package model implements the native Go handler for `./zn model` and its automatic spend recording.
package model

import (
	"context"
	"fmt"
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
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/store"
	"znile/internal/workprofile"
)

// SpendRow aliases spendutil.Row as the single canonical spend row type.
type SpendRow = spendutil.Row

// BufferLine aliases spendutil.BufferLine as the single canonical .cache/measure.tsv line type.
type BufferLine = spendutil.BufferLine

var (
	filedLineRe     = regexp.MustCompile(`^dispatch: the review is .*/([^/]+)\.md$`)
	designRevFileRe = regexp.MustCompile(`^(design-review-\d+)\.md$`)
	designRefFileRe = regexp.MustCompile(`^(design-refute-\d+)\.md$`)
)

// ReadSpendRows reads spend.md and every spend.d/*.{tsv,md} file in dir via spendutil.RowsIn.
func ReadSpendRows(dir string) ([]SpendRow, error) {
	return spendutil.RowsIn(dir)
}

func parseBufferLines(text string) []BufferLine {
	return spendutil.ParseBuffer(text)
}

func parseOptInt(s string) *int64 {
	if s == "" {
		return nil
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return &v
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		v := int64(math.Floor(f))
		return &v
	}
	return nil
}

func renderTotalsSubject(totals map[string]int64) string {
	keys := guardutil.SortedKeys(totals)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		var b strings.Builder
		for i := 0; i < len(k); i++ {
			c := k[i]
			if c == '%' || c == ';' || c == '=' || c == '\t' {
				fmt.Fprintf(&b, "%%%02X", c)
			} else {
				b.WriteByte(c)
			}
		}
		parts = append(parts, fmt.Sprintf("%s=%d", b.String(), totals[k]))
	}
	return "totals " + strings.Join(parts, ";")
}

func parseTotalsSubject(text string) map[string]int64 {
	out := make(map[string]int64)
	body, ok := strings.CutPrefix(text, "totals ")
	if !ok {
		return out
	}
	for _, part := range strings.Split(body, ";") {
		if part == "" {
			continue
		}
		idx := strings.LastIndexByte(part, '=')
		if idx < 0 {
			continue
		}
		kRaw, vRaw := part[:idx], part[idx+1:]
		n, err := strconv.ParseInt(vRaw, 10, 64)
		if err != nil || n < 0 {
			continue
		}
		var b strings.Builder
		for i := 0; i < len(kRaw); i++ {
			if kRaw[i] == '%' && i+2 < len(kRaw) {
				if hx, herr := strconv.ParseUint(kRaw[i+1:i+3], 16, 8); herr == nil {
					b.WriteByte(byte(hx))
					i += 2
					continue
				}
			}
			b.WriteByte(kRaw[i])
		}
		out[b.String()] = n
	}
	return out
}

func autospendKey(file, raftID string) string {
	if file == "" {
		return ""
	}
	if raftID != "" {
		return spendutil.RaftSubject(raftID, file)
	}
	return file
}

func autospendCovered(rows []SpendRow, phase, key string) bool {
	for _, r := range rows {
		if r.Phase == phase {
			if key == "" || r.Subject == key || strings.HasPrefix(r.Subject, key+" ") {
				return true
			}
		}
	}
	return false
}

func autospendDispatchFiled(trail, file string) bool {
	for _, line := range strings.Split(trail, "\n") {
		if m := filedLineRe.FindStringSubmatch(line); m != nil && m[1] == file {
			return true
		}
	}
	return false
}

func autospendUnrowed(files []string, rows []SpendRow, trail, raftID string) []string {
	names := make([]string, 0)
	for _, f := range files {
		if m := designRevFileRe.FindStringSubmatch(f); m != nil {
			name := m[1]
			if !autospendCovered(rows, "design-review", autospendKey(name, raftID)) && !autospendDispatchFiled(trail, name) {
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil
	}
	return []string{names[len(names)-1]}
}

func autospendReplaceMark(lines []BufferLine, id string, mark BufferLine) []BufferLine {
	out := make([]BufferLine, 0, len(lines)+1)
	for _, l := range lines {
		if !(l.Kind == "mark" && l.ID == id) {
			out = append(out, l)
		}
	}
	out = append(out, mark)
	return out
}

func autospendLastMark(lines []BufferLine, id string) *BufferLine {
	var best *BufferLine
	for i := range lines {
		l := &lines[i]
		if l.Kind == "mark" && l.ID == id {
			if best == nil || l.MS >= best.MS {
				best = l
			}
		}
	}
	return best
}

type autoSpendRunner struct {
	ctx     context.Context
	dir     string // the checkout the command runs in: its git, its measure buffer and its sessions
	items   string // where the item's own files are read: dir, or its stage's view (f0618); "" is dir
	staged  bool   // the item's files are its stage's, which no git diff of dir sees
	env     []string
	envMap  map[string]string
	stderr  func(string)
	mainWhy string
	tracker *store.Tracker
	close   func()
}

// mainCheckoutWhy is what a command run in the main checkout says for an item with no stage there: main's copy of the
// item is not the work, so nothing is recorded.
const mainCheckoutWhy = "spend: not recorded (main checkout: run it in the item's worktree)"

// openRunner is the runner of a command run in env's checkout for id. When id has an open stage (f0618: the one
// ZN_STAGE_DIR names, or the main checkout's), the item's files are read from the stage, as the command left them;
// in the main checkout with no stage for id it records nothing and says why. tracker is the checkout's own.
func openRunner(ctx context.Context, env guardutil.Env, tracker *store.Tracker, id string) *autoSpendRunner {
	a := &autoSpendRunner{
		ctx:     ctx,
		dir:     env.RepoRoot,
		env:     env.Environ,
		envMap:  guardutil.EnvMap(env.Environ),
		stderr:  func(s string) { fmt.Fprint(env.Stderr, s) },
		tracker: tracker,
	}
	st, found, err := stateutil.FindStaged(ctx, env, id)
	switch {
	case err != nil:
		a.mainWhy = fmt.Sprintf("spend: not recorded (%s)", err.Error())
	case found:
		view, verr := stateutil.OpenStageView(ctx, env.Environ, st)
		if verr != nil {
			a.mainWhy = fmt.Sprintf("spend: not recorded (%s)", verr.Error())
			break
		}
		a.tracker, a.items, a.staged, a.close = view.Tracker, view.Dir, true, view.Close
	case stateutil.InMain(ctx, env):
		a.mainWhy = mainCheckoutWhy
	}
	return a
}

// done removes a throwaway stage view the runner read.
func (a *autoSpendRunner) done() {
	if a.close != nil {
		a.close()
	}
}

// itemsDir is the folder the item's paths are read under.
func (a *autoSpendRunner) itemsDir() string {
	if a.items != "" {
		return a.items
	}
	return a.dir
}

func (a *autoSpendRunner) topDir() string {
	out, _, code, err := cli.GitRun(a.ctx, a.dir, a.env, "rev-parse", "--show-toplevel")
	if err == nil && code == 0 {
		if t := strings.TrimSpace(out); t != "" {
			return t
		}
	}
	if abs, err := filepath.Abs(a.dir); err == nil {
		return abs
	}
	return a.dir
}

func (a *autoSpendRunner) readBuffer(top string) ([]BufferLine, string) {
	p := spendutil.BufferFile(top)
	if !guardutil.IsFile(p) {
		return nil, ""
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, ""
	}
	txt := string(raw)
	return spendutil.ParseBuffer(txt), txt
}

func (a *autoSpendRunner) writeBuffer(top string, lines []BufferLine) error {
	p := spendutil.BufferFile(top)
	txt := spendutil.RenderBufferLines(lines)
	if txt == "" {
		if guardutil.IsFile(p) {
			return os.Remove(p)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return fsx.ReplaceFile(p, []byte(txt), 0o644)
}

func (a *autoSpendRunner) makeMark(top, id string) BufferLine {
	branch, head := spendutil.BranchOf(a.ctx, top, a.env)
	totals := spendutil.KimiTotals(a.dir, a.env)
	profile, _ := workprofile.RawFromEnv(a.env)
	return BufferLine{
		MS:          time.Now().UnixMilli(),
		Kind:        "mark",
		Phase:       "mark",
		Subject:     renderTotalsSubject(totals),
		ID:          id,
		Branch:      branch,
		Head:        head,
		WorkProfile: profile,
	}
}

func (a *autoSpendRunner) readSpanFromMark(lines []BufferLine, id string) (tokens *int64, ai *float64, modelName, note, unmeasured string) {
	mark := autospendLastMark(lines, id)
	if mark == nil {
		return nil, nil, "", "", "wall,cpu,tokens,ai"
	}
	var atMark map[string]int64
	if strings.HasPrefix(mark.Subject, "totals ") {
		atMark = parseTotalsSubject(mark.Subject)
	}
	sec := mark.MS / 1000
	stamped := time.Unix(sec, 0).UTC().Format("2006-01-02T15:04:05") + ".000Z"
	untilSec := time.Now().UTC().Unix()
	untilIso := time.Unix(untilSec, 0).UTC().Format("2006-01-02T15:04:05") + ".999Z"
	agySpan := guardutil.AgySession(a.envMap)
	reading := spendutil.SessionSpan(a.dir, stamped, float64(sec), untilIso, float64(untilSec), a.env, agySpan, true, atMark)
	m := reading.Model
	if m == "" && agySpan {
		m, _ = guardutil.AgyModel(a.envMap)
	}
	var tokPtr *int64
	if reading.HasTokens {
		v := reading.Tokens
		tokPtr = &v
	}
	var aiPtr *float64
	if reading.HasAI {
		v := reading.AI
		aiPtr = &v
	}
	return tokPtr, aiPtr, m, reading.Note, spendutil.SessionFlags(reading)
}

func (a *autoSpendRunner) readFiledLog(id string) string {
	out, _, code, err := cli.GitRun(a.ctx, a.dir, a.env, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || code != 0 {
		return ""
	}
	mainDir := strings.TrimSuffix(strings.TrimSpace(out), "/.git")
	logPath := filepath.Join(mainDir, ".cache", "dispatch", id, "filed.log")
	if !guardutil.IsFile(logPath) {
		return ""
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	return string(raw)
}

func (a *autoSpendRunner) readItemRows(item store.Item) ([]SpendRow, error) {
	absDir := filepath.Join(a.itemsDir(), filepath.FromSlash(item.Dir))
	lifeCut := spendutil.ItemLifeCut(filepath.Join(a.itemsDir(), filepath.FromSlash(item.Doc)))
	return spendutil.RowsForItem(a.ctx, a.dir, a.env, item.ID, absDir, lifeCut, false)
}

func (a *autoSpendRunner) writeRows(top string, homes map[string]string, extra map[string][]SpendRow) error {
	planned, err := spendutil.PlanFold(a.ctx, top, a.env, homes, extra, true)
	if err != nil {
		return err
	}
	if _, err := spendutil.WriteBusSpend(a.ctx, a.dir, a.env, planned.AllRows, "tracker: autospend"); err != nil {
		return err
	}
	if err := spendutil.WritePlannedBuffer(top, planned); err != nil {
		return err
	}
	stateutil.DefaultEmitter().Poke(a.ctx, guardutil.Env{RepoRoot: a.dir, Environ: a.env}, "bus:spend", "")
	return nil
}

func (a *autoSpendRunner) prepStats(itemDir string) (added, removed int) {
	if a.staged {
		return a.stagePrepStats(itemDir)
	}
	_, stats := spendutil.AutospendPrepStats(a.ctx, a.dir, a.env, itemDir)
	for _, st := range stats {
		added += st.Added
		removed += st.Removed
	}
	return added, removed
}

// prepTargets are the paths under an item's folder whose lines a prep row counts.
func prepTargets(itemDir string) []string {
	return []string{itemDir + "/check.sh", itemDir + "/acceptance", itemDir + "/experiments"}
}

// stagePrepStats counts the lines the stage's check.sh, acceptance/ and experiments/ add and remove against
// origin/main: both sides are copied into a throwaway folder and compared there by git diff --no-index, so neither
// the main checkout nor its index is touched.
func (a *autoSpendRunner) stagePrepStats(itemDir string) (added, removed int) {
	tmp, err := os.MkdirTemp("", "zn-prep-lines-")
	if err != nil {
		return 0, 0
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	was, now := filepath.Join(tmp, "was"), filepath.Join(tmp, "now")
	put := func(top, rel string, content []byte) bool {
		p := filepath.Join(top, filepath.FromSlash(rel))
		return os.MkdirAll(filepath.Dir(p), 0o755) == nil && os.WriteFile(p, content, 0o644) == nil
	}
	if os.MkdirAll(was, 0o755) != nil || os.MkdirAll(now, 0o755) != nil {
		return 0, 0
	}
	targets := prepTargets(itemDir)
	listed, _, code, err := cli.GitRun(a.ctx, a.dir, a.env, append([]string{"ls-tree", "-r", "--name-only", "--full-tree", "origin/main", "--"}, targets...)...)
	if err == nil && code == 0 {
		for _, p := range strings.Split(listed, "\n") {
			if p == "" {
				continue
			}
			if text, _, c, gerr := cli.GitRun(a.ctx, a.dir, a.env, "cat-file", "blob", "origin/main:"+p); gerr == nil && c == 0 && !put(was, p, []byte(text)) {
				return 0, 0
			}
		}
	}
	for _, target := range targets {
		_ = filepath.WalkDir(filepath.Join(a.itemsDir(), filepath.FromSlash(target)), func(p string, d os.DirEntry, werr error) error {
			if werr != nil || !d.Type().IsRegular() {
				return nil
			}
			rel, rerr := filepath.Rel(a.itemsDir(), p)
			if rerr != nil {
				return nil
			}
			if raw, rerr := os.ReadFile(p); rerr == nil {
				put(now, filepath.ToSlash(rel), raw)
			}
			return nil
		})
	}
	// --no-index exits 1 when the sides differ, which is the answer, not a failure
	out, _, code, _ := cli.GitRun(a.ctx, tmp, a.env, "diff", "--no-index", "--no-renames", "--numstat", "--", "was", "now")
	if code != 0 && code != 1 {
		return 0, 0
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) < 3 {
			continue
		}
		plus, _ := strconv.Atoi(f[0])
		minus, _ := strconv.Atoi(f[1])
		added += plus
		removed += minus
	}
	return added, removed
}

func (a *autoSpendRunner) readDirNames(itemDir string) []string {
	entries, err := os.ReadDir(filepath.Join(a.itemsDir(), filepath.FromSlash(itemDir)))
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func (a *autoSpendRunner) substitutionNote(item store.Item, phase, stage, modelName string) string {
	cliName, _ := guardutil.CLIOf("", a.envMap)
	if cliName == "" {
		return ""
	}
	isRaft := item.Kind == store.KindRaft
	var activity string
	switch {
	case phase == "prep" || stage == "design-refute":
		activity = guardutil.ActivityForSpend("prep", isRaft, false)
	case stage == "design-review":
		activity = guardutil.ActivityForSpend("design-review", isRaft, false)
	default:
		activity = guardutil.ActivityForSpend(phase, isRaft, false)
	}
	if activity == "" {
		return ""
	}
	layers, err := layersAtOrigin(a.ctx, a.dir, a.env, item.Dir)
	if err != nil {
		return ""
	}
	consent, err := consentAtOrigin(a.ctx, a.dir, a.env)
	if err != nil {
		a.stderr(fmt.Sprintf("spend: %s\n", err.Error()))
		return ""
	}
	level, lerr := query.ItemRiskLevel(a.itemsDir(), a.tracker, &item)
	if lerr != nil {
		level = "normal"
	}
	turn, _ := query.TurnFor(a.itemsDir(), a.tracker, &item, activity)
	spec, _, rerr := guardutil.ResolveReviewWithConsent(layers, cliName, activity, level, nil, "", turn, consent)
	if rerr != nil || spec == nil || !spec.Substituted {
		return ""
	}
	if modelName != "" && modelName != spec.Model && modelName != guardutil.SpecID(*spec) {
		return ""
	}
	return guardutil.SubstitutionNote(*spec)
}

func (a *autoSpendRunner) record(id, phase, key string) {
	if a.mainWhy != "" {
		a.stderr(a.mainWhy + "\n")
		return
	}
	top := a.topDir()
	if phase == "prep-piece" {
		if a.envMap["ZN_DISPATCH"] != "" {
			return
		}
		lines, _ := a.readBuffer(top)
		tok, ai, modelName, _, unmeasured := a.readSpanFromMark(lines, id)
		branch, head := spendutil.BranchOf(a.ctx, top, a.env)
		subj := ""
		if tok != nil {
			subj = strconv.FormatInt(*tok, 10)
		}
		profile, _ := workprofile.RawFromEnv(a.env)
		piece := BufferLine{
			MS:          time.Now().UnixMilli(),
			Kind:        "piece",
			Phase:       "prep",
			Subject:     subj,
			AI:          ai,
			Tokens:      tok,
			Model:       modelName,
			Unmeasured:  unmeasured,
			ID:          id,
			Branch:      branch,
			Head:        head,
			WorkProfile: profile,
		}
		updated := autospendReplaceMark(lines, id, a.makeMark(top, id))
		updated = append(updated, piece)
		if err := a.writeBuffer(top, updated); err != nil {
			a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", err.Error()))
		}
		return
	}
	item, err := a.tracker.Find(id)
	if err != nil || item == nil || item.State == store.StateDone {
		return
	}
	if phase == "prep" {
		files := a.readDirNames(item.Dir)
		filed := a.readFiledLog(id)
		var existing []SpendRow
		raftID := ""
		if item.Kind == store.KindRaft {
			raftID = id
			if mItems, merr := a.tracker.Members(id); merr == nil {
				for _, m := range mItems {
					if rows, rerr := a.readItemRows(m); rerr == nil {
						existing = append(existing, rows...)
					}
				}
			}
		} else {
			if rows, rerr := a.readItemRows(*item); rerr == nil {
				existing = rows
			}
		}
		pendingReviews := autospendUnrowed(files, existing, filed, raftID)
		if len(pendingReviews) > 0 {
			a.record(id, "design-review", pendingReviews[0])
		}
		latestRefute := ""
		for _, f := range files {
			if m := designRefFileRe.FindStringSubmatch(f); m != nil {
				if latestRefute == "" || m[1] > latestRefute {
					latestRefute = m[1]
				}
			}
		}
		if latestRefute != "" {
			a.record(id, "design-review", latestRefute)
		}
		if item.Kind == store.KindIssue {
			rows, rerr := a.readItemRows(*item)
			if rerr != nil {
				a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", rerr.Error()))
				return
			}
			lines, _ := a.readBuffer(top)
			if !autospendCovered(rows, "prep", "") {
				added, removed := a.prepStats(item.Dir)
				when := time.Now().UTC().Format("2006-01-02 15:04")
				if a.envMap["ZN_DISPATCH"] != "" {
					homes := map[string]string{id: item.Dir}
					profile, _ := workprofile.RawFromEnv(a.env)
					extra := map[string][]SpendRow{id: {{
						When:        when,
						Subject:     "prep lines; measure in dispatch row",
						Added:       added,
						Removed:     removed,
						How:         "measured",
						Phase:       "prep",
						Unmeasured:  "tokens,wall,cpu,ai",
						WorkProfile: profile,
					}}}
					if werr := a.writeRows(top, homes, extra); werr != nil {
						a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", werr.Error()))
					}
				} else {
					var pieceTokSum int64
					var pieceAISum float64
					sawPieceTok, sawPieceAI := false, false
					pieceModel := ""
					for _, l := range lines {
						if l.Kind == "piece" && l.ID == id {
							if l.Tokens != nil {
								pieceTokSum += *l.Tokens
								sawPieceTok = true
							} else if v := parseOptInt(l.Subject); v != nil {
								pieceTokSum += *v
								sawPieceTok = true
							}
							if l.AI != nil {
								pieceAISum += *l.AI
								sawPieceAI = true
							}
							if l.Model != "" && pieceModel == "" {
								pieceModel = l.Model
							}
						}
					}
					tailTok, tailAI, tailModel, tailNote, _ := a.readSpanFromMark(lines, id)
					var totalTok *int64
					if sawPieceTok || tailTok != nil {
						v := pieceTokSum
						if tailTok != nil {
							v += *tailTok
						}
						totalTok = &v
					}
					var totalAI *float64
					if sawPieceAI || tailAI != nil {
						v := pieceAISum
						if tailAI != nil {
							v += *tailAI
						}
						totalAI = &v
					}
					flags := []string{"wall", "cpu"}
					if totalTok == nil {
						flags = append(flags, "tokens")
					}
					if totalAI == nil {
						flags = append(flags, "ai")
					}
					subj := "prep"
					if tailNote != "" {
						subj = "prep " + tailNote
					}
					mName := tailModel
					if mName == "" {
						mName = pieceModel
					}
					if subNote := a.substitutionNote(*item, "prep", "", mName); subNote != "" {
						subj = subj + " " + subNote
					}
					homes := map[string]string{id: item.Dir}
					profile, _ := workprofile.RawFromEnv(a.env)
					extra := map[string][]SpendRow{id: {{
						When:        when,
						Subject:     subj,
						Added:       added,
						Removed:     removed,
						How:         "measured",
						Phase:       "prep",
						Tokens:      totalTok,
						Model:       mName,
						AI:          totalAI,
						Unmeasured:  spendutil.BufferFlags(strings.Join(flags, ",")),
						WorkProfile: profile,
					}}}
					if werr := a.writeRows(top, homes, extra); werr != nil {
						a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", werr.Error()))
					}
				}
			}
		}
		after, _ := a.readBuffer(top)
		kept := make([]BufferLine, 0, len(after))
		for _, l := range after {
			if !(l.ID == id && (l.Kind == "piece" || l.Kind == "mark")) {
				kept = append(kept, l)
			}
		}
		if werr := a.writeBuffer(top, kept); werr != nil {
			a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", werr.Error()))
		}
		return
	}
	if a.envMap["ZN_DISPATCH"] != "" {
		return
	}
	if phase != "design-review" {
		return
	}
	stage := "design-review"
	if strings.Contains(key, "design-refute-") {
		stage = "design-refute"
	}
	var existing []SpendRow
	var members []string
	memberDirs := make(map[string]string)
	raftID := ""
	if item.Kind == store.KindRaft {
		raftID = id
		mItems, merr := a.tracker.Members(id)
		if merr != nil {
			a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", merr.Error()))
			return
		}
		for _, m := range mItems {
			members = append(members, m.ID)
			memberDirs[m.ID] = m.Dir
			rows, rerr := a.readItemRows(m)
			if rerr != nil {
				a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", rerr.Error()))
				return
			}
			existing = append(existing, rows...)
		}
	} else {
		rows, rerr := a.readItemRows(*item)
		if rerr != nil {
			a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", rerr.Error()))
			return
		}
		existing = rows
	}

	fullKey := autospendKey(key, raftID)
	if autospendCovered(existing, "design-review", fullKey) {
		return
	}
	if stage == "design-review" && autospendDispatchFiled(a.readFiledLog(id), key) {
		return
	}
	lines, _ := a.readBuffer(top)
	tok, ai, modelName, note, unmeasured := a.readSpanFromMark(lines, id)
	when := time.Now().UTC().Format("2006-01-02 15:04")
	subj := fullKey
	if note != "" {
		subj = fullKey + " " + note
	}
	if subNote := a.substitutionNote(*item, phase, stage, modelName); subNote != "" {
		subj = subj + " " + subNote
	}
	if raftID != "" {
		if len(members) == 0 {
			return
		}
		sort.Strings(members)
		homes := make(map[string]string)
		extra := make(map[string][]SpendRow)
		for i, mid := range members {
			mdir := memberDirs[mid]
			if mdir == "" {
				continue
			}
			homes[mid] = mdir
			flags := unmeasured
			if flags == "" {
				flags = "wall,cpu"
			}
			var rTok *int64
			var rAI *float64
			rSubj := autospendKey(key, raftID)
			if i == 0 {
				rTok = tok
				rAI = ai
				if note != "" {
					rSubj = rSubj + " " + note
				}
			} else {
				flags = spendutil.BufferFlags(flags + ",tokens,ai")
				if flags == "" {
					flags = "tokens,ai"
				}
			}
			if subNote := a.substitutionNote(*item, phase, stage, modelName); subNote != "" {
				rSubj = rSubj + " " + subNote
			}
			profile, _ := workprofile.RawFromEnv(a.env)
			extra[mid] = []SpendRow{{
				When:        when,
				Subject:     rSubj,
				How:         "measured",
				Phase:       "design-review",
				Tokens:      rTok,
				Model:       modelName,
				AI:          rAI,
				Unmeasured:  flags,
				WorkProfile: profile,
			}}
		}
		if len(homes) > 0 {
			if err := a.writeRows(top, homes, extra); err != nil {
				a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", err.Error()))
				return
			}
		}
	} else {
		homes := map[string]string{id: item.Dir}
		profile, _ := workprofile.RawFromEnv(a.env)
		extra := map[string][]SpendRow{id: {{
			When:        when,
			Subject:     subj,
			How:         "measured",
			Phase:       "design-review",
			Tokens:      tok,
			Model:       modelName,
			AI:          ai,
			Unmeasured:  unmeasured,
			WorkProfile: profile,
		}}}
		if err := a.writeRows(top, homes, extra); err != nil {
			a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", err.Error()))
			return
		}
	}
	afterLines, _ := a.readBuffer(top)
	if err := a.writeBuffer(top, autospendReplaceMark(afterLines, id, a.makeMark(top, id))); err != nil {
		a.stderr(fmt.Sprintf("spend: not recorded (%s)\n", err.Error()))
	}
}

// newAutoSpendRunner is openRunner with the checkout's own tracker; done() releases it.
func newAutoSpendRunner(ctx context.Context, env guardutil.Env, id string) (*autoSpendRunner, error) {
	env = env.Normalized()
	tracker, err := store.OpenTracker(env.RepoRoot)
	if err != nil {
		return nil, err
	}
	return openRunner(ctx, env, tracker, id), nil
}

// CaptureRow is the row a capture of id adds to its spend: what the session spent since id's last mark. It is nil when there is nothing
// to add: the dispatcher records the step, the ticket is not open, or it has a capture row.
func CaptureRow(ctx context.Context, env guardutil.Env, id string) (*SpendRow, error) {
	env = env.Normalized()
	a, err := newAutoSpendRunner(ctx, env, id)
	if err != nil {
		return nil, err
	}
	defer a.done()
	if a.envMap["ZN_DISPATCH"] != "" {
		return nil, nil
	}
	item, err := a.tracker.Find(id)
	if err != nil || item == nil || item.State == store.StateDone {
		return nil, err
	}
	rows, err := a.readItemRows(*item)
	if err != nil || autospendCovered(rows, "capture", "") {
		return nil, err
	}
	lines, _ := a.readBuffer(a.topDir())
	profile, _ := workprofile.RawFromEnv(a.env)
	row := SpendRow{When: time.Now().UTC().Format("2006-01-02 15:04"), Subject: "capture", How: "measured", Phase: "capture", WorkProfile: profile}
	note := ""
	row.Tokens, row.AI, row.Model, note, row.Unmeasured = a.readSpanFromMark(lines, id)
	if note != "" {
		row.Subject += " " + note
	}
	return &row, nil
}

// AutospendMark writes a fresh span mark for id in the checkout's measure buffer; fails soft. The main checkout takes
// one too: its callers (status preparing, new issue, new raft, land --capture) are the claims and captures that run
// there since f0618, and the buffer is ignored state under .cache.
func AutospendMark(ctx context.Context, env guardutil.Env, id string) {
	env = env.Normalized()
	runner := &autoSpendRunner{
		ctx:    ctx,
		dir:    env.RepoRoot,
		env:    env.Environ,
		envMap: guardutil.EnvMap(env.Environ),
		stderr: func(s string) { fmt.Fprint(env.Stderr, s) },
	}
	top := runner.topDir()
	lines, _ := runner.readBuffer(top)
	if err := runner.writeBuffer(top, autospendReplaceMark(lines, id, runner.makeMark(top, id))); err != nil {
		fmt.Fprintf(env.Stderr, "spend: not recorded (%s)\n", err.Error())
	}
}

// AutospendRow writes an automatic spend row for id, phase, and key; fails soft.
func AutospendRow(ctx context.Context, env guardutil.Env, id, phase, key string) {
	env = env.Normalized()
	runner, err := newAutoSpendRunner(ctx, env, id)
	if err != nil {
		fmt.Fprintf(env.Stderr, "spend: not recorded (%s)\n", err.Error())
		return
	}
	defer runner.done()
	runner.record(id, phase, key)
}
