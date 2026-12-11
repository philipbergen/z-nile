package spendutil

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/fsx"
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
)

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

func histSeconds(ts string) float64 {
	m := histTSRe.FindStringSubmatch(ts)
	if m == nil {
		return 0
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
	return float64(days*86400+hh*3600+mi*60+ss-offset) + frac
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
			it.doneAt = nil
			it.doneDay = ""
			it.activeAt = nil
			it.dLoc = loc
			return
		}
		if loc == "done" && it.dLoc != "done" && it.doneAt == nil {
			s := histSeconds(at)
			it.doneAt = &s
			it.doneDay = on
		} else if loc == "active" && it.dLoc != "active" {
			s := histSeconds(at)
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

	for _, line := range strings.Split(logText, "\n") {
		if m := histCommitRe.FindStringSubmatch(line); m != nil {
			flushCommit()
			when = m[1]
			sha = m[2]
			if len(when) >= 10 {
				day = when[:10]
			} else {
				day = when
			}
			today = day
		} else if when != "" {
			if pm := histDiffGitRe.FindStringSubmatch(line); pm != nil {
				flushFile()
				p := pm[1]
				cur = &fileDiff{path: p}
				if isMap[p] {
					curMap = &mapDiff{path: p}
				} else {
					curMap = nil
				}
			} else if cur != nil {
				if strings.HasPrefix(line, "new file mode") || line == "--- /dev/null" {
					cur.added = true
				} else if strings.HasPrefix(line, "deleted file mode") || line == "+++ /dev/null" {
					cur.deleted = true
				} else if curMap != nil {
					if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++ ") {
						curMap.plus = append(curMap.plus, line[1:])
					} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "--- ") {
						curMap.minus = append(curMap.minus, line[1:])
					}
				} else if cur.plus == "" {
					if sm := histPlusStatusRe.FindStringSubmatch(line); sm != nil {
						if wm := histStateWordRe.FindStringSubmatch(sm[1]); wm != nil {
							cur.plus = wm[1]
						}
					}
				}
			}
		}
	}
	flushCommit()

	res := ParsedHistory{
		Closed:   make(map[string]string),
		Spells:   make(map[string][]Spell),
		Today:    today,
		DoneAt:   make(map[string]float64),
		DoneDay:  make(map[string]string),
		ActiveAt: make(map[string]float64),
		Warnings: warnings,
	}
	for id, it := range items {
		if it.doneAt != nil {
			res.DoneAt[id] = *it.doneAt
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
	return res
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
	logOut, _, lCode, lErr := cli.GitRun(ctx, dir, env, HistoryLogArgs(roots, mainRef)...)
	if lErr != nil || lCode != 0 {
		return nil
	}
	mapReader := func(commitSHA, mapPath string) (string, bool) {
		out, _, code, err := cli.GitRun(ctx, dir, env, "show", commitSHA+":"+mapPath)
		if err != nil || code != 0 {
			return "", false
		}
		return out, true
	}
	days := ParseHistory(strings.TrimSpace(logOut), roots, mapReader).DoneDay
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
