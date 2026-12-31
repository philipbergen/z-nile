package spendutil

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/projects"
)

// Spell represents one continuous time interval an issue spent in a tracker state.
type Spell struct {
	State string `json:"state"`
	From  string `json:"from"`
	To    string `json:"to,omitempty"`
}

// ParsedHistory holds closed dates, state spells, done/active timestamps, done days, and compaction warnings.
type ParsedHistory struct {
	Closed   map[string]string
	Spells   map[string][]Spell
	Today    string
	DoneAt   map[string]float64
	FirstAt  map[string]float64 // the commit that first added the item's document in its current life; none for a life a compaction cut
	DoneDay  map[string]string
	ActiveAt map[string]float64
	Warnings []string
}

var (
	histCommitRe      = regexp.MustCompile(`^@@C\s+(\S+)\s*([0-9a-fA-F]*)`)
	histDiffGitRe     = regexp.MustCompile(`^diff --git a/.+? b/(.+)$`)
	histPlusStatusRe  = regexp.MustCompile(`^\+status:\s*(\S+)`)
	histStateWordRe   = regexp.MustCompile(`^([^-]+)`)
	histRaftBackRe    = regexp.MustCompile(`^rafts/(R\d{4})/(.+\.md)$`)
	histRaftAreaRe    = regexp.MustCompile(`^rafts/([^/]+)/(R\d{4})/(.+\.md)$`)
	histIssueBackRe   = regexp.MustCompile(`^issues/([fdc]\d{4})/(.+\.md)$`)
	histIssueAreaRe   = regexp.MustCompile(`^issues/([^/]+)/([fdc]\d{4})/(.+\.md)$`)
	histTSRe          = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(.*)$`)
	histFracOffsetRe  = regexp.MustCompile(`^(\.\d*)([+-])(\d{2}):(\d{2})$`)
	histPlainOffsetRe = regexp.MustCompile(`^([+-])(\d{2}):(\d{2})$`)

	histPrefixCommit     = []byte("@@C")
	histPrefixDiffGit    = []byte("diff --git a/")
	histPrefixNewFile    = []byte("new file mode")
	histPrefixDelFile    = []byte("deleted file mode")
	histLineDevNullOld   = []byte("--- /dev/null")
	histLineDevNullNew   = []byte("+++ /dev/null")
	histPrefixPlusHdr    = []byte("+++ ")
	histPrefixMinusHdr   = []byte("--- ")
	histPrefixPlusStatus = []byte("+status:")
)

const (
	historyGitTimeout = 30 * time.Second
	historyStderrMax  = 64 * 1024
)

type limitedWriter struct {
	buf bytes.Buffer
	max int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if rem := w.max - w.buf.Len(); rem > 0 {
		if len(p) <= rem {
			_, _ = w.buf.Write(p)
		} else {
			_, _ = w.buf.Write(p[:rem])
		}
	}
	return len(p), nil
}

// HistoryLogArgs builds the git log arguments reading item documents and compaction maps under roots.
func HistoryLogArgs(roots []string, mainLine string) []string {
	args := []string{"log"}
	if mainLine != "" {
		args = append(args, "-m", "--first-parent", mainLine)
	}
	args = append(args, "--reverse", "--format=@@C %cI %H", "-p", "--unified=0", "--no-renames", "--")
	for _, r := range roots {
		args = append(args, ":(glob)"+r+"/issues/**/[fdc][0-9][0-9][0-9][0-9]*.md")
		args = append(args, ":(glob)"+r+"/rafts/**/R[0-9][0-9][0-9][0-9]*.md")
	}
	args = append(args, guardutil.MapFiles...)
	return args
}

func histDaysFromCivil(y, m, d int64) int64 {
	yy := y
	if m <= 2 {
		yy--
	}
	era := yy / 400
	if yy < 0 && yy%400 != 0 {
		era--
	}
	yoe := yy - era*400
	moy := m + 9
	if m > 2 {
		moy = m - 3
	}
	doy := (153*moy+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// ParseISOSeconds returns the absolute seconds of an ISO timestamp, by the offset written on it; ok is false when ts is not a timestamp.
func ParseISOSeconds(ts string) (float64, bool) {
	m := histTSRe.FindStringSubmatch(ts)
	if m == nil {
		return 0, false
	}
	y, _ := strconv.ParseInt(m[1], 10, 64)
	mo, _ := strconv.ParseInt(m[2], 10, 64)
	d, _ := strconv.ParseInt(m[3], 10, 64)
	hh, _ := strconv.ParseInt(m[4], 10, 64)
	mi, _ := strconv.ParseInt(m[5], 10, 64)
	ss, _ := strconv.ParseInt(m[6], 10, 64)
	rest := m[7]
	var offset int64
	var frac float64
	if fm := histFracOffsetRe.FindStringSubmatch(rest); fm != nil {
		if fm[1] != "" {
			frac, _ = strconv.ParseFloat(fm[1], 64)
		}
		oh, _ := strconv.ParseInt(fm[3], 10, 64)
		om, _ := strconv.ParseInt(fm[4], 10, 64)
		offset = (oh*60 + om) * 60
		if fm[2] == "-" {
			offset = -offset
		}
	} else if rest != "Z" && rest != "z" && rest != "" {
		if pm := histPlainOffsetRe.FindStringSubmatch(rest); pm != nil {
			oh, _ := strconv.ParseInt(pm[2], 10, 64)
			om, _ := strconv.ParseInt(pm[3], 10, 64)
			offset = (oh*60 + om) * 60
			if pm[1] == "-" {
				offset = -offset
			}
		}
	}
	days := histDaysFromCivil(y, mo, d)
	return float64(days*86400+hh*3600+mi*60+ss-offset) + frac, true
}

// ISOSeconds returns the absolute seconds of an ISO timestamp, by the offset written on it; 0 when ts is none.
func ISOSeconds(ts string) float64 {
	s, _ := ParseISOSeconds(ts)
	return s
}

func classifyHistoryPath(p string, roots []string) (id, area string) {
	_, rest, ok := projects.RootOf(p, roots)
	if !ok {
		return "", ""
	}
	if m := histRaftBackRe.FindStringSubmatch(rest); m != nil && strings.HasPrefix(m[2], m[1]) {
		return m[1], "backlog"
	}
	if m := histRaftAreaRe.FindStringSubmatch(rest); m != nil && (m[1] == "active" || m[1] == "done") && strings.HasPrefix(m[3], m[2]) {
		return m[2], m[1]
	}
	if m := histIssueBackRe.FindStringSubmatch(rest); m != nil && strings.HasPrefix(m[2], m[1]) {
		return m[1], "backlog"
	}
	if m := histIssueAreaRe.FindStringSubmatch(rest); m != nil && (m[1] == "active" || m[1] == "done") && strings.HasPrefix(m[3], m[2]) {
		return m[2], m[1]
	}
	return "", ""
}

// ParseHistory parses git log patch output produced by HistoryLogArgs into ParsedHistory matching history.luau:parse.
func ParseHistory(logText string, roots []string, readMap func(sha, path string) (string, bool)) ParsedHistory {
	parsed, _ := ParseHistoryReader(strings.NewReader(logText), roots, readMap)
	return parsed
}

// ParseHistoryReader streams git log patch output from r into ParsedHistory without buffering the full log in memory.
func ParseHistoryReader(r io.Reader, roots []string, readMap func(sha, path string) (string, bool)) (ParsedHistory, error) {
	within := roots
	if len(within) == 0 {
		within = []string{projects.Legacy}
	}
	type touch struct {
		area    string
		added   bool
		deleted bool
		plus    string
	}
	type itemState struct {
		stamp    string
		loc      string
		openIdx  int // -1 when none
		spells   []Spell
		closed   string
		doneAt   *float64
		firstAt  *float64
		firstCut bool
		doneDay  string
		activeAt *float64
		dLoc     string
		raft     bool
		seen     bool
	}
	type fileDiff struct {
		path    string
		added   bool
		deleted bool
		plus    string
	}
	type mapDiff struct {
		path    string
		added   bool
		deleted bool
		plus    []string
		minus   []string
	}

	isMap := make(map[string]bool, len(guardutil.MapFiles))
	for _, f := range guardutil.MapFiles {
		isMap[f] = true
	}

	items := make(map[string]*itemState)
	pending := make(map[string][]touch)
	var (
		when     string
		day      string
		today    string
		sha      string
		cur      *fileDiff
		curMap   *mapDiff
		maps     []mapDiff
		warnings []string
	)

	endOpen := func(it *itemState, at string) {
		if it.openIdx >= 0 && it.openIdx < len(it.spells) {
			it.spells[it.openIdx].To = at
			it.openIdx = -1
		}
	}
	startSpell := func(it *itemState, state, at string) {
		it.spells = append(it.spells, Spell{State: state, From: at})
		it.openIdx = len(it.spells) - 1
	}

	applyTouches := func(it *itemState, touches []touch, at, on string) {
		var add *touch
		modPlus := ""
		for i := range touches {
			t := &touches[i]
			if t.added {
				add = t
			} else if t.plus != "" {
				modPlus = t.plus
			}
		}
		if !it.seen {
			if add == nil {
				return
			}
			if add.area == "done" {
				it.closed = on
				it.stamp = add.plus
				it.loc = "done"
				it.seen = true
			} else {
				it.seen = true
				it.loc = add.area
				it.stamp = add.plus
				if add.plus != "" {
					startSpell(it, add.plus, at)
				}
			}
			return
		}
		if it.closed != "" {
			if add != nil {
				it.loc = add.area
				if add.plus != "" {
					it.stamp = add.plus
				}
			}
			return
		}
		loc := it.loc
		if add != nil {
			loc = add.area
		}
		stamp := modPlus
		if add != nil {
			stamp = add.plus
		}
		if loc == "done" {
			endOpen(it, at)
			it.closed = on
			it.loc = "done"
			if stamp != "" {
				it.stamp = stamp
			}
		} else if stamp != "" && stamp != it.stamp {
			endOpen(it, at)
			startSpell(it, stamp, at)
			it.stamp = stamp
			if loc != "" {
				it.loc = loc
			}
		} else if loc == "active" && it.loc != "active" {
			endOpen(it, at)
			startSpell(it, "active", at)
			it.loc = "active"
		} else if loc != "" {
			it.loc = loc
		}
	}

	dateTouches := func(it *itemState, touches []touch, at string, cut bool, on string) {
		var add *touch
		deleted := false
		for i := range touches {
			t := &touches[i]
			if t.added {
				add = t
			} else if t.deleted {
				deleted = true
			}
		}
		loc := it.dLoc
		if add != nil {
			loc = add.area
		} else if deleted {
			loc = ""
		}
		if cut {
			it.firstAt, it.firstCut = nil, true
			it.doneAt = nil
			it.doneDay = ""
			it.activeAt = nil
			it.dLoc = loc
			return
		}
		if add != nil && it.firstAt == nil && !it.firstCut {
			s := ISOSeconds(at)
			it.firstAt = &s
		}
		if loc == "done" && it.dLoc != "done" && it.doneAt == nil {
			s := ISOSeconds(at)
			it.doneAt = &s
			it.doneDay = on
		} else if loc == "active" && it.dLoc != "active" {
			s := ISOSeconds(at)
			it.activeAt = &s
		}
		it.dLoc = loc
	}

	isCut := func(mList []mapDiff) bool {
		gone := make(map[string]bool)
		for _, m := range mList {
			if m.deleted {
				gone[strings.Join(m.minus, "\n")] = true
			}
		}
		for _, m := range mList {
			if m.added {
				if !gone[strings.Join(m.plus, "\n")] {
					return true
				}
			} else if !m.deleted {
				return true
			}
		}
		return false
	}

	renamedIDs := func(mList []mapDiff, commitSHA string) (map[string]bool, bool) {
		out := make(map[string]bool)
		for _, m := range mList {
			if m.deleted {
				continue
			}
			if readMap == nil || commitSHA == "" {
				return nil, false
			}
			text, ok := readMap(commitSHA, m.path)
			if !ok {
				return nil, false
			}
			parsed, pok := guardutil.ParseMap(text)
			if !pok {
				return nil, false
			}
			for oldID, newID := range parsed {
				if oldID != newID {
					out[oldID] = true
					out[newID] = true
				}
			}
		}
		return out, true
	}

	flushFile := func() {
		file := cur
		cur = nil
		if file != nil && isMap[file.path] {
			if curMap != nil {
				curMap.added = file.added
				curMap.deleted = file.deleted
				maps = append(maps, *curMap)
				curMap = nil
			}
			return
		}
		if file == nil {
			return
		}
		id, area := classifyHistoryPath(file.path, within)
		if id == "" || (area != "backlog" && area != "active" && area != "done") {
			return
		}
		pending[id] = append(pending[id], touch{
			area:    area,
			added:   file.added,
			deleted: file.deleted,
			plus:    file.plus,
		})
	}

	flushCommit := func() {
		flushFile()
		at, on := when, day
		cut := isCut(maps)
		var renamed map[string]bool
		hasRenamed := false
		if cut {
			renamed, hasRenamed = renamedIDs(maps, sha)
			if !hasRenamed {
				label := at
				if label == "" {
					label = "?"
				}
				warnings = append(warnings, fmt.Sprintf("%s: a compaction map could not be read or a line of it does not parse; every item the commit touches is undated", label))
			}
		}
		if at != "" && on != "" {
			for id, touches := range pending {
				it := items[id]
				if it == nil {
					it = &itemState{openIdx: -1, raft: strings.HasPrefix(id, "R")}
					items[id] = it
				}
				kept := make([]touch, 0, len(touches))
				for _, t := range touches {
					if !t.deleted {
						kept = append(kept, t)
					}
				}
				if len(kept) > 0 {
					applyTouches(it, kept, at, on)
				}
				dateTouches(it, touches, at, cut && (!hasRenamed || renamed[id]), on)
			}
		}
		pending = make(map[string][]touch)
		maps = nil
	}

	br := bufio.NewReaderSize(r, 64*1024)
	var scratch []byte
	for {
		frag, rerr := br.ReadSlice('\n')
		if rerr == bufio.ErrBufferFull {
			scratch = append(scratch, frag...)
			continue
		}
		if rerr != nil && rerr != io.EOF {
			return ParsedHistory{}, rerr
		}
		var line []byte
		if len(scratch) > 0 {
			scratch = append(scratch, frag...)
			line = scratch
			scratch = scratch[:0]
		} else {
			line = frag
		}
		if len(line) > 0 && line[len(line)-1] == '\n' {
			line = line[:len(line)-1]
		}
		if len(line) > 0 {
			if bytes.HasPrefix(line, histPrefixCommit) {
				if m := histCommitRe.FindSubmatch(line); m != nil {
					flushCommit()
					when = string(m[1])
					sha = string(m[2])
					if len(when) >= 10 {
						day = when[:10]
					} else {
						day = when
					}
					today = day
				}
			} else if when != "" {
				if bytes.HasPrefix(line, histPrefixDiffGit) {
					if pm := histDiffGitRe.FindSubmatch(line); pm != nil {
						flushFile()
						p := string(pm[1])
						cur = &fileDiff{path: p}
						if isMap[p] {
							curMap = &mapDiff{path: p}
						} else {
							curMap = nil
						}
					}
				} else if cur != nil {
					if bytes.HasPrefix(line, histPrefixNewFile) || bytes.Equal(line, histLineDevNullOld) {
						cur.added = true
					} else if bytes.HasPrefix(line, histPrefixDelFile) || bytes.Equal(line, histLineDevNullNew) {
						cur.deleted = true
					} else if curMap != nil {
						if line[0] == '+' && !bytes.HasPrefix(line, histPrefixPlusHdr) {
							curMap.plus = append(curMap.plus, string(line[1:]))
						} else if line[0] == '-' && !bytes.HasPrefix(line, histPrefixMinusHdr) {
							curMap.minus = append(curMap.minus, string(line[1:]))
						}
					} else if cur.plus == "" && bytes.HasPrefix(line, histPrefixPlusStatus) {
						if sm := histPlusStatusRe.FindSubmatch(line); sm != nil {
							if wm := histStateWordRe.FindSubmatch(sm[1]); wm != nil {
								cur.plus = string(wm[1])
							}
						}
					}
				}
			}
		}
		if rerr == io.EOF {
			break
		}
	}
	flushCommit()

	res := ParsedHistory{
		Closed:   make(map[string]string),
		Spells:   make(map[string][]Spell),
		Today:    today,
		DoneAt:   make(map[string]float64),
		FirstAt:  make(map[string]float64),
		DoneDay:  make(map[string]string),
		ActiveAt: make(map[string]float64),
		Warnings: warnings,
	}
	for id, it := range items {
		if it.doneAt != nil {
			res.DoneAt[id] = *it.doneAt
		}
		if it.firstAt != nil {
			res.FirstAt[id] = *it.firstAt
		}
		if it.doneDay != "" {
			res.DoneDay[id] = it.doneDay
		}
		if it.activeAt != nil {
			res.ActiveAt[id] = *it.activeAt
		}
		if it.raft {
			continue
		}
		if it.closed != "" {
			res.Closed[id] = it.closed
		}
		res.Spells[id] = it.spells
	}
	return res, nil
}

func streamHistory(ctx context.Context, dir string, env []string, args []string, roots []string, readMap func(sha, path string) (string, bool)) (ParsedHistory, bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, historyGitTimeout)
		defer cancel()
	}
	if ctx.Err() != nil {
		return ParsedHistory{}, false
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	lookupEnv := env
	if lookupEnv == nil {
		lookupEnv = os.Environ()
	}
	gitPath, err := gitx.LookGitInEnv(dir, lookupEnv)
	if err != nil {
		return ParsedHistory{}, false
	}
	cmd := exec.CommandContext(runCtx, gitPath, args...)
	if len(cmd.Args) > 0 {
		cmd.Args[0] = "git"
	}
	if dir != "" {
		cmd.Dir = dir
	}
	if env != nil {
		cmd.Env = env
	}
	cmd.Stderr = &limitedWriter{max: historyStderrMax}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return ParsedHistory{}, false
	}
	if err := cmd.Start(); err != nil {
		return ParsedHistory{}, false
	}
	parsed, perr := ParseHistoryReader(stdout, roots, readMap)
	if perr != nil {
		cancel()
		_, _ = io.Copy(io.Discard, stdout)
		_ = cmd.Wait()
		return ParsedHistory{}, false
	}
	if err := cmd.Wait(); err != nil {
		return ParsedHistory{}, false
	}
	return parsed, true
}

// AtTop reports whether dir is the physical top level of its own git repository.
func AtTop(ctx context.Context, dir string, env []string) bool {
	topOut, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "--show-toplevel")
	if err != nil || code != 0 {
		return false
	}
	topPhys, err1 := cli.PhysicalDir(strings.TrimSpace(topOut))
	dirPhys, err2 := cli.PhysicalDir(dir)
	return err1 == nil && err2 == nil && topPhys != "" && topPhys == dirPhys
}

type doneDayCacheFile struct {
	SHA  string            `json:"sha"`
	Days map[string]string `json:"days"`
}

// HistoryDoneDays returns the local YYYY-MM-DD day each item first reached done/ on origin/main (or HEAD), caching in .cache/tracker-doneday.json.
func HistoryDoneDays(ctx context.Context, root string, env []string) map[string]string {
	dir := root
	if dir == "" {
		dir = "."
	}
	if !AtTop(ctx, dir, env) {
		return nil
	}
	shallow, _, sCode, sErr := cli.GitRun(ctx, dir, env, "rev-parse", "--is-shallow-repository")
	if sErr != nil || sCode != 0 || strings.TrimSpace(shallow) == "true" {
		return nil
	}
	headOut, _, hCode, hErr := cli.GitRun(ctx, dir, env, "rev-parse", "HEAD")
	if hErr != nil || hCode != 0 {
		return nil
	}
	reg, regErr := projects.Load(dir)
	if regErr != nil {
		return nil
	}
	roots := reg.AllRoots()
	mainRef := "HEAD"
	mainSHA := strings.TrimSpace(headOut)
	if oOut, _, oCode, oErr := cli.GitRun(ctx, dir, env, "rev-parse", "--verify", "-q", "origin/main"); oErr == nil && oCode == 0 {
		if trimmed := strings.TrimSpace(oOut); trimmed != "" {
			mainRef = "origin/main"
			mainSHA = trimmed
		}
	}
	cacheKey := "d1 " + mainSHA + " " + strings.Join(roots, ",")
	cachePath := ""
	if guardutil.IsDir(filepath.Join(dir, ".cache")) {
		cachePath = filepath.Join(dir, ".cache", "tracker-doneday.json")
	}
	if cachePath != "" && guardutil.IsFile(cachePath) {
		if raw, err := os.ReadFile(cachePath); err == nil {
			var cached doneDayCacheFile
			if json.Unmarshal(raw, &cached) == nil && cached.SHA == cacheKey && cached.Days != nil {
				return cached.Days
			}
		}
	}
	mapReader := func(commitSHA, mapPath string) (string, bool) {
		out, _, code, err := cli.GitRun(ctx, dir, env, "show", commitSHA+":"+mapPath)
		if err != nil || code != 0 {
			return "", false
		}
		return out, true
	}
	parsed, ok := streamHistory(ctx, dir, env, HistoryLogArgs(roots, mainRef), roots, mapReader)
	if !ok {
		return nil
	}
	days := parsed.DoneDay
	if days == nil {
		days = make(map[string]string)
	}
	if cachePath != "" {
		if payload, err := json.Marshal(doneDayCacheFile{SHA: cacheKey, Days: days}); err == nil {
			_ = fsx.ReplaceFile(cachePath, payload, 0o644)
		}
	}
	return days
}

// histParsedFile is ParsedHistory as the cache file holds it: the keys the Luau engine writes, with `{}` read as an empty list.
type histParsedFile struct {
	Closed   map[string]string        `json:"closed"`
	Spells   map[string]histSpellList `json:"spells"`
	Today    string                   `json:"today"`
	DoneAt   map[string]float64       `json:"doneAt"`
	FirstAt  map[string]float64       `json:"firstAt"`
	ActiveAt map[string]float64       `json:"activeAt"`
	Warnings histTextList             `json:"warnings"`
}

type histCacheFile struct {
	SHA    string          `json:"sha"`
	Parsed *histParsedFile `json:"parsed"`
}

type histSpellList []Spell

// UnmarshalJSON reads a list, or the empty object Luau's encoder writes for an empty one.
func (l *histSpellList) UnmarshalJSON(b []byte) error {
	return unmarshalLuauList(b, (*[]Spell)(l))
}

type histTextList []string

// UnmarshalJSON reads a list, or the empty object Luau's encoder writes for an empty one.
func (l *histTextList) UnmarshalJSON(b []byte) error {
	return unmarshalLuauList(b, (*[]string)(l))
}

func unmarshalLuauList[T any](b []byte, into *[]T) error {
	var obj map[string]json.RawMessage
	if json.Unmarshal(b, &obj) == nil {
		if len(obj) != 0 {
			return errors.New("a list was written as a non-empty object")
		}
		*into = []T{}
		return nil
	}
	return json.Unmarshal(b, into)
}

func loadHistoryCache(path, key string) *ParsedHistory {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var cached histCacheFile
	if json.Unmarshal(raw, &cached) != nil || cached.SHA != key || cached.Parsed == nil {
		return nil
	}
	p := cached.Parsed
	if p.Closed == nil || p.Spells == nil {
		return nil
	}
	out := &ParsedHistory{
		Closed:   p.Closed,
		Spells:   make(map[string][]Spell, len(p.Spells)),
		Today:    p.Today,
		DoneAt:   p.DoneAt,
		FirstAt:  p.FirstAt,
		ActiveAt: p.ActiveAt,
		Warnings: p.Warnings,
	}
	for id, spells := range p.Spells {
		out.Spells[id] = spells
	}
	return out
}

func storeHistoryCache(path, key string, parsed *ParsedHistory) error {
	file := histCacheFile{SHA: key, Parsed: &histParsedFile{
		Closed:   parsed.Closed,
		Spells:   make(map[string]histSpellList, len(parsed.Spells)),
		Today:    parsed.Today,
		DoneAt:   parsed.DoneAt,
		FirstAt:  parsed.FirstAt,
		ActiveAt: parsed.ActiveAt,
		Warnings: append([]string{}, parsed.Warnings...),
	}}
	for id, spells := range parsed.Spells {
		file.Parsed.Spells[id] = append([]Spell{}, spells...)
	}
	payload, err := json.Marshal(file)
	if err != nil {
		return err
	}
	return fsx.ReplaceFile(path, payload, 0o644)
}

// HistoryRead returns the item history of the checkout dir on HEAD, cached in .cache/tracker-history.json by HEAD and the roots read
// (the file and key history.luau uses). It is nil when dir has no git, is not the top of its own repository, or that repository is
// shallow. DoneDay is left out: the day of this log is a branch's, and HistoryDoneDays reads the day an item reached main.
func HistoryRead(ctx context.Context, dir string, env []string) *ParsedHistory {
	if dir == "" {
		dir = "."
	}
	if !AtTop(ctx, dir, env) {
		return nil
	}
	shallow, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "--is-shallow-repository")
	if err != nil || code != 0 || strings.TrimSpace(shallow) == "true" {
		return nil
	}
	headOut, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "HEAD")
	if err != nil || code != 0 {
		return nil
	}
	reg, err := projects.Load(dir)
	if err != nil {
		return nil
	}
	roots := reg.AllRoots()
	key := "v8 " + strings.TrimSpace(headOut) + " " + strings.Join(roots, ",")
	cachePath := ""
	if guardutil.IsDir(filepath.Join(dir, ".cache")) {
		cachePath = filepath.Join(dir, ".cache", "tracker-history.json")
		if hit := loadHistoryCache(cachePath, key); hit != nil {
			return hit
		}
	}
	parsed, ok := streamHistory(ctx, dir, env, HistoryLogArgs(roots, ""), roots, func(sha, path string) (string, bool) {
		out, _, code, err := cli.GitRun(ctx, dir, env, "show", sha+":"+path)
		return out, err == nil && code == 0
	})
	if !ok {
		return nil
	}
	parsed.DoneDay = nil
	if cachePath != "" {
		// a cache that cannot be written costs the next read its time and nothing else
		_ = storeHistoryCache(cachePath, key, &parsed)
	}
	return &parsed
}
