package query

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"znile/internal/cmd/cli"
	"znile/internal/live"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/termstyle"
	"znile/internal/trackerindex"
	"znile/internal/where"
	"znile/internal/wire"
)

// ScannedItem describes one tracker item folder discovered by a plain directory scan.
type ScannedItem struct {
	ID   string
	Path string
	Kind string
}

// ItemProblem describes one audit ITEM_CODES problem reported by list.
type ItemProblem struct {
	Level   string
	Code    string
	Path    string
	Message string
}

type scannedDoc struct {
	item      ScannedItem
	relDoc    string
	exists    bool
	key       docStatKey
	fields    [8]string
	legacy    string
	fromCache bool
	readErr   error
}

type listDeps struct {
	now  func() time.Time
	read func(path string) (map[string]string, error)
}

const (
	frontPrefixBytes = 2048
	maxListWorkers   = 8
)

var (
	listStates    = []string{"backlog", "active", "done", "closed", "retired"}
	issueTokenRe  = regexp.MustCompile(`[A-Za-z0-9_-]+`)
	scanKinds     = []struct{ dir, space string }{{"issues", "issue"}, {"rafts", "raft"}}
	scanStateDirs = []string{"", "active/", "done/", "retired/"}
)

func spaceOfID(id string) string {
	if store.IsRaftID(id) {
		return "raft"
	}
	if store.IsIssueID(id) {
		return "issue"
	}
	return ""
}

func stateOfPath(path string) string {
	if strings.Contains(path, "/active/") {
		return "active"
	}
	if strings.Contains(path, "/done/") {
		return "done"
	}
	return "backlog"
}

func workerCount(total int) int {
	w := runtime.GOMAXPROCS(0)
	if w > maxListWorkers {
		w = maxListWorkers
	}
	if w < 1 {
		w = 1
	}
	if total < w {
		w = total
	}
	return w
}

// ScanItems scans every registered project root for issue and raft folders, sorted by repo-relative Path.
func ScanItems(dir string, reg projects.Registry) []ScannedItem {
	type slot struct {
		rel   string
		abs   string
		space string
	}
	roots := reg.Roots()
	slots := make([]slot, 0, len(roots)*len(scanKinds)*len(scanStateDirs))
	for _, root := range roots {
		for _, kind := range scanKinds {
			for _, st := range scanStateDirs {
				rel := root + "/" + kind.dir + "/" + st
				slots = append(slots, slot{
					rel:   rel,
					abs:   filepath.Join(dir, filepath.FromSlash(rel)),
					space: kind.space,
				})
			}
		}
	}
	if len(slots) == 0 {
		return make([]ScannedItem, 0)
	}

	perSlot := make([][]ScannedItem, len(slots))
	scanOne := func(idx int) {
		s := slots[idx]
		entries, err := os.ReadDir(s.abs)
		if err != nil {
			return
		}
		var found []ScannedItem
		for _, e := range entries {
			name := e.Name()
			if spaceOfID(name) == "" {
				continue
			}
			ft := e.Type()
			dirOK := false
			if ft.IsDir() {
				dirOK = true
			} else if ft == fs.ModeSymlink || ft == 0 {
				dirOK = isDir(filepath.Join(s.abs, name))
			}
			if dirOK {
				found = append(found, ScannedItem{
					ID:   name,
					Path: s.rel + name,
					Kind: s.space,
				})
			}
		}
		perSlot[idx] = found
	}

	nw := workerCount(len(slots))
	if nw <= 1 {
		for i := range slots {
			scanOne(i)
		}
	} else {
		ch := make(chan int, len(slots))
		for i := range slots {
			ch <- i
		}
		close(ch)
		var wg sync.WaitGroup
		wg.Add(nw)
		for w := 0; w < nw; w++ {
			go func() {
				defer wg.Done()
				for idx := range ch {
					scanOne(idx)
				}
			}()
		}
		wg.Wait()
	}

	total := 0
	for _, s := range perSlot {
		total += len(s)
	}
	out := make([]ScannedItem, 0, total)
	for _, s := range perSlot {
		out = append(out, s...)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

func readDocFront(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var buf [frontPrefixBytes]byte
	n, rerr := io.ReadFull(f, buf[:])
	if rerr != nil && rerr != io.EOF && rerr != io.ErrUnexpectedEOF {
		_ = f.Close()
		return nil, rerr
	}
	prefix := string(buf[:n])
	isWhole := rerr == io.EOF || rerr == io.ErrUnexpectedEOF
	if isWhole {
		_ = f.Close()
		return cli.LenientFront(prefix), nil
	}
	if _, closeEnd, found := cli.FrontBlock(prefix); found && closeEnd < n && prefix[closeEnd] == '\n' {
		_ = f.Close()
		return cli.LenientFront(prefix), nil
	}
	rest, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		return nil, err
	}
	full := make([]byte, n+len(rest))
	copy(full, buf[:n])
	copy(full[n:], rest)
	return cli.LenientFront(string(full)), nil
}

func loadScannedDocs(dir string, items []ScannedItem, cache *frontCache, readFn func(string) (map[string]string, error)) ([]scannedDoc, bool) {
	if readFn == nil {
		readFn = readDocFront
	}
	docs := make([]scannedDoc, len(items))
	loadOne := func(i int) {
		it := items[i]
		relDoc := it.Path + "/" + it.ID + ".md"
		absDir := filepath.Join(dir, filepath.FromSlash(it.Path))
		absDoc := filepath.Join(absDir, it.ID+".md")
		d := scannedDoc{
			item:   it,
			relDoc: relDoc,
		}
		st, err := os.Stat(absDoc)
		if err == nil && !st.IsDir() {
			d.exists = true
			ino, size, mtimeNs, ctimeNs, ok := fileKey(st)
			d.key = docStatKey{ino: ino, size: size, mtimeNs: mtimeNs, ctimeNs: ctimeNs, ok: ok}
			if cache != nil && cache.valid && ok {
				if ce, hit := cache.entries[relDoc]; hit && ce.key == d.key {
					d.fields = ce.fields
					d.fromCache = true
					docs[i] = d
					return
				}
			}
			fm, rerr := readFn(absDoc)
			if rerr != nil {
				d.readErr = rerr
			} else {
				d.fields = fieldsFromMap(fm)
			}
			docs[i] = d
			return
		}
		if entries, rerr := os.ReadDir(absDir); rerr == nil {
			prefix := it.ID + "-"
			for _, e := range entries {
				name := e.Name()
				if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".md") && len(name) > len(prefix)+len(".md") {
					d.legacy = name
				}
			}
		}
		docs[i] = d
	}

	if len(items) <= 16 {
		for i := range items {
			loadOne(i)
		}
	} else {
		nw := workerCount(len(items))
		ch := make(chan int, len(items))
		for i := range items {
			ch <- i
		}
		close(ch)
		var wg sync.WaitGroup
		wg.Add(nw)
		for w := 0; w < nw; w++ {
			go func() {
				defer wg.Done()
				for i := range ch {
					loadOne(i)
				}
			}()
		}
		wg.Wait()
	}

	dirty := cache == nil || !cache.valid
	if !dirty {
		liveCount := 0
		for i := range docs {
			if !docs[i].exists {
				continue
			}
			liveCount++
			if !docs[i].fromCache {
				dirty = true
				break
			}
		}
		if !dirty && len(cache.entries) != liveCount {
			dirty = true
		}
	}
	return docs, dirty
}

func checkItemCodesFromDocs(docs []scannedDoc) []ItemProblem {
	problems := make([]ItemProblem, 0)
	byID := make(map[string][]string, len(docs))
	byIDOrder := make([]string, 0, len(docs))

	for i := range docs {
		d := &docs[i]
		f := d.item
		key := f.Kind + ":" + f.ID
		if _, exists := byID[key]; !exists {
			byIDOrder = append(byIDOrder, key)
		}
		byID[key] = append(byID[key], f.Path)

		if d.exists {
			if d.fields[0] == "" { // slug
				problems = append(problems, ItemProblem{
					Level:   "error",
					Code:    "no-slug",
					Path:    f.Path,
					Message: fmt.Sprintf("%s.md has no slug:", f.ID),
				})
			}
		} else if d.legacy != "" {
			problems = append(problems, ItemProblem{
				Level:   "error",
				Code:    "legacy-name",
				Path:    f.Path,
				Message: fmt.Sprintf("%s uses the legacy name; run tracker.sh migrate", d.legacy),
			})
		} else {
			problems = append(problems, ItemProblem{
				Level:   "error",
				Code:    "no-document",
				Path:    f.Path,
				Message: fmt.Sprintf("no %s.md", f.ID),
			})
		}
	}

	for _, key := range byIDOrder {
		paths := byID[key]
		if len(paths) > 1 {
			for _, p := range paths {
				others := make([]string, 0, len(paths)-1)
				for _, q := range paths {
					if q != p {
						others = append(others, q)
					}
				}
				problems = append(problems, ItemProblem{
					Level:   "error",
					Code:    "duplicate",
					Path:    p,
					Message: "the same id is also at " + strings.Join(others, ", "),
				})
			}
		}
	}

	sort.Slice(problems, func(i, j int) bool {
		if problems[i].Path != problems[j].Path {
			return problems[i].Path < problems[j].Path
		}
		return problems[i].Code < problems[j].Code
	})
	return problems
}

// CheckItemCodes checks scanned items for audit.ITEM_CODES errors (no-slug, legacy-name, no-document, duplicate).
func CheckItemCodes(dir string, found []ScannedItem) []ItemProblem {
	docs, _ := loadScannedDocs(dir, found, nil, readDocFront)
	return checkItemCodesFromDocs(docs)
}

// RunList lists tracker rafts and issues with optional state, tributary, and project filters and audits item codes.
func RunList(ctx context.Context, pos []string, flagOpts map[string][]string, opts Options) error {
	return runListWith(ctx, pos, flagOpts, opts, listDeps{
		now:  time.Now,
		read: readDocFront,
	})
}

func tryHotList(ctx context.Context, opts Options, reg projects.Registry, only, stateWord, tributary string) (bool, error) {
	if cli.EnvLookup(opts.Env, "ZN_LIVE") == "off" {
		return false, nil
	}
	// Resolve worktree gitdir/commondir and verify checkout HEAD == target main without spawning git.
	gitDir, commonDir, wtRoot := trackerindex.ResolveGitDirs(opts.Dir, cli.EnvLookup(opts.Env, "GIT_CEILING_DIRECTORIES"))
	if gitDir == "" || commonDir == "" || wtRoot == "" {
		return false, nil
	}
	headSHA, okH := trackerindex.ReadWorktreeHEADFast(gitDir, commonDir)
	targetMainSHA, okM := trackerindex.ReadTargetMainFast(commonDir, "origin")
	if !okH || !okM || headSHA != targetMainSHA {
		return false, nil
	}
	// Dial znlive BEFORE checking working-tree cleanliness so clean runs without a daemon spawn zero git subprocesses.
	liveDirEnv := cli.EnvLookup(opts.Env, "ZN_LIVE_DIR")
	if liveDirEnv != "" && !filepath.IsAbs(liveDirEnv) {
		return false, nil
	}
	stateDir, err := where.StateDir("", liveDirEnv, wtRoot)
	if err != nil {
		return false, nil
	}
	if where.IsDefaultDir(stateDir, wtRoot) && cli.EnvLookup(opts.Env, "ZN_LIVE_ALLOW_DEFAULT") != "1" {
		for _, m := range []string{"PICKMAN_FENCE_SPECS", "PICKMAN_TEST_FENCE", "ZN_BOUNDED_DEADLINE"} {
			if cli.EnvLookup(opts.Env, m) != "" {
				return false, nil
			}
		}
	}
	realDir, err := filepath.EvalSymlinks(stateDir)
	if err != nil {
		return false, nil
	}
	conn, err := wire.Dial(where.ClientSocket(realDir), filepath.Join(realDir, "lock"))
	if err != nil {
		return false, nil
	}
	// Verify working tree has no dirty/untracked files under registered project roots.
	args := append([]string{"status", "--porcelain", "--"}, reg.Roots()...)
	porcelain, _, code, gerr := cli.GitRun(ctx, wtRoot, opts.Env, args...)
	if gerr != nil || code != 0 || strings.TrimSpace(porcelain) != "" {
		_ = conn.Close()
		return false, nil
	}
	absPaths := cli.EnvLookup(opts.Env, "ZN_ABSOLUTE_PATHS") == "1"
	req := live.Request{
		Op:       "index-list",
		Dir:      realDir,
		Proto:    live.Proto,
		Tags:     live.Tags{Project: only, Tributary: tributary},
		State:    stateWord,
		AbsPaths: absPaths,
		RepoRoot: wtRoot,
	}
	res, err := wire.Call(conn, req, 2*time.Second, nil)
	if err != nil || res.Reply == nil || !res.Reply.OK() {
		return false, nil
	}
	bw := bufio.NewWriter(opts.Stdout)
	if rawLines, ok := res.Reply["lines"].([]any); ok {
		for _, l := range rawLines {
			if s, ok := l.(string); ok {
				_, _ = bw.WriteString(s)
				_ = bw.WriteByte('\n')
			}
		}
	}
	if err := bw.Flush(); err != nil {
		return true, engineErr(err)
	}
	if rawProbs, ok := res.Reply["problems"].([]any); ok && len(rawProbs) > 0 {
		for _, rp := range rawProbs {
			if pm, ok := rp.(map[string]any); ok {
				lvl, _ := pm["level"].(string)
				code, _ := pm["code"].(string)
				pPath, _ := pm["path"].(string)
				msg, _ := pm["message"].(string)
				fmt.Fprintf(opts.Stderr, "%s %s %s: %s\n", lvl, code, pPath, msg)
			}
		}
		return true, silentFailError{}
	}
	if rawWarns, ok := res.Reply["warnings"].([]any); ok {
		for _, rw := range rawWarns {
			if s, ok := rw.(string); ok {
				fmt.Fprintln(opts.Stderr, s)
			}
		}
	}
	return true, nil
}

func runListWith(ctx context.Context, pos []string, flagOpts map[string][]string, opts Options, deps listDeps) error {
	opts = opts.normalized()
	if deps.now == nil {
		deps.now = time.Now
	}
	if deps.read == nil {
		deps.read = readDocFront
	}

	reg, err := projects.Load(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	only, hasOnly, err := cli.ListedRoot(opts.Dir, opts.Env, flagOpts, reg)
	if err != nil {
		return cliFail(err.Error())
	}

	stateWord := ""
	tributary := ""
	if len(pos) > 0 {
		known, err := ListTributaries(opts.Dir, reg, only)
		if err != nil {
			return cliFail(err.Error())
		}
		for _, word := range pos {
			if slices.Contains(listStates, word) && stateWord == "" {
				stateWord = word
			} else if slices.Contains(known, word) && tributary == "" {
				tributary = word
			} else {
				return cliFail(fmt.Sprintf(
					"list: %s is not a state or a tributary here, or repeats one; states: backlog, active, done, closed, retired; tributaries: %s",
					word,
					strings.Join(known, ", "),
				))
			}
		}
	}

	p := opts.TermProfile()
	if !p.Layout {
		if handled, herr := tryHotList(ctx, opts, reg, only, stateWord, tributary); handled {
			return herr
		}
	}

	fullFound := ScanItems(opts.Dir, reg)

	start := deps.now()
	cache := readFrontCache(opts.Dir)
	docs, dirty := loadScannedDocs(opts.Dir, fullFound, cache, deps.read)
	if dirty {
		writeFrontCache(opts.Dir, docs, start)
	}

	raftIDs := make(map[string]bool)
	for i := range fullFound {
		f := fullFound[i]
		if f.Kind == "raft" && !strings.Contains(f.Path+"/", "/rafts/retired/") {
			raftIDs[f.ID] = true
		}
	}

	order := make([]int, 0, len(docs))
	if hasOnly {
		prefix := only + "/"
		for i := range docs {
			if strings.HasPrefix(docs[i].item.Path, prefix) {
				order = append(order, i)
			}
		}
	} else {
		for i := range docs {
			order = append(order, i)
		}
	}

	isBlockedDoc := func(d *scannedDoc) bool {
		if !d.exists {
			return false
		}
		base, ok := cli.ParseStatus(d.fields[5])
		return ok && base == "blocked"
	}
	sort.Slice(order, func(i, j int) bool {
		da, db := &docs[order[i]], &docs[order[j]]
		ba, bb := isBlockedDoc(da), isBlockedDoc(db)
		if ba != bb {
			return ba
		}
		a, b := da.item, db.item
		if a.ID == b.ID {
			return a.Path < b.Path
		}
		return a.ID < b.ID
	})

	var lineOf map[string]string
	if tributary != "" {
		lineOf = make(map[string]string)
		for _, idx := range order {
			d := &docs[idx]
			if d.item.Kind != "issue" || !d.exists || d.readErr != nil {
				continue
			}
			lineOf[d.item.ID] = d.fields[4] // tributary
		}
	}

	type listRow struct {
		project string
		id      string
		state   string
		ftype   string
		raft    string
		title   string
		suffix  string
		docPath string
	}
	var styledRows []listRow
	bw := bufio.NewWriter(opts.Stdout)
	for _, kind := range []string{"raft", "issue"} {
		for _, idx := range order {
			d := &docs[idx]
			f := d.item
			if f.Kind != kind || spaceOfID(f.ID) != kind || !d.exists {
				continue
			}
			if d.readErr != nil {
				_ = bw.Flush()
				return engineErr(d.readErr)
			}
			state := stateOfPath(f.Path + "/")
			if strings.Contains(f.Path+"/", "/rafts/retired/") {
				state = "retired"
			}
			// listKeys order: 0=slug, 1=title, 2=type, 3=raft, 4=tributary, 5=status, 6=wont_do, 7=issues
			slugVal := d.fields[0]
			titleVal := d.fields[1]
			typeVal := d.fields[2]
			raftVal := d.fields[3]
			tribVal := d.fields[4]
			statusVal := d.fields[5]
			wontDoVal := d.fields[6]
			issuesVal := d.fields[7]

			if kind == "issue" && state == "backlog" {
				if base, ok := cli.ParseStatus(statusVal); ok && base == "closed" {
					state = "closed"
				}
			}
			show := state != "closed"
			if stateWord != "" {
				show = state == stateWord
			}
			if show && tributary != "" {
				var unit bool
				if kind == "raft" {
					unit = state != "retired"
				} else {
					unit = state != "closed" && !raftIDs[raftVal]
				}
				own := TributaryNameOf(tribVal, state == "done")
				names := []string{own}
				if kind == "raft" {
					members := issueTokenRe.FindAllString(issuesVal, -1)
					lines := make([]string, 0, len(members))
					for _, m := range members {
						lines = append(lines, lineOf[m])
					}
					names = TributaryThemesOf(own, lines)
				}
				show = unit && slices.Contains(names, tributary)
			}
			if show {
				ftype := "?"
				if kind == "issue" {
					if t, ok := store.TypeForPrefix(f.ID[:1]); ok {
						ftype = t
					}
				} else if typeVal != "" {
					ftype = typeVal
				}
				label := titleVal
				if label == "" {
					label = slugVal
				}
				suffix := ""
				if state == "closed" {
					suffix = fmt.Sprintf("  (won't do: %s)", strings.TrimSpace(wontDoVal))
				} else if kind == "issue" && (state == "active" || state == "backlog") {
					if raw, rerr := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(d.relDoc))); rerr == nil {
						fm := cli.LenientFront(string(raw))
						if fm["waits"] == "approval" {
							appPath := filepath.Join(opts.Dir, filepath.FromSlash(filepath.Dir(d.relDoc)), ApprovalFile)
							if _, serr := os.Stat(appPath); serr != nil {
								if fnd := strings.TrimSpace(fm["found"]); fnd != "" {
									suffix = fmt.Sprintf("  waits (%s)", fnd)
								} else {
									suffix = "  waits"
								}
							}
						}
					}
				}
				if p.Layout {
					proj := "default"
					if top, _, ok := projects.RootOf(f.Path, reg.Roots()); ok {
						if pr, ok := reg.ProjectOf(top); ok && pr.Name != "" {
							proj = pr.Name
						}
					}
					styledRows = append(styledRows, listRow{
						project: proj,
						id:      f.ID,
						state:   state,
						ftype:   ftype,
						raft:    raftVal,
						title:   label,
						suffix:  suffix,
						docPath: d.relDoc,
					})
					continue
				}
				writePadded(bw, f.ID, 6)
				_ = bw.WriteByte(' ')
				writePadded(bw, state, 8)
				_ = bw.WriteByte(' ')
				writePadded(bw, ftype, 8)
				_ = bw.WriteByte(' ')
				writePadded(bw, raftVal, 7)
				_ = bw.WriteByte(' ')
				_, _ = bw.WriteString(label)
				if suffix != "" {
					_, _ = bw.WriteString(suffix)
				}
				_ = bw.WriteByte('\n')
			}
		}
	}
	if p.Layout {
		cols := []termstyle.Column{
			{Header: "ID", MinWidth: 5},
			{Header: "STATE", MinWidth: 7},
			{Header: "TYPE", MinWidth: 7},
			{Header: "RAFT", MinWidth: 5},
			{Header: "TITLE", MinWidth: 8, Flex: true},
		}
		byProj := make(map[string][]listRow)
		projOrder := make([]string, 0)
		for _, r := range styledRows {
			if _, ok := byProj[r.project]; !ok {
				projOrder = append(projOrder, r.project)
			}
			byProj[r.project] = append(byProj[r.project], r)
		}
		sort.Strings(projOrder)
		for pi, proj := range projOrder {
			if pi > 0 {
				_ = bw.WriteByte('\n')
			}
			group := byProj[proj]
			if len(projOrder) > 1 || !hasOnly {
				plural := "items"
				if len(group) == 1 {
					plural = "item"
				}
				fmt.Fprintf(bw, "%s  %s\n", p.Accent(proj), p.Dim(fmt.Sprintf("%d %s", len(group), plural)))
				fmt.Fprintln(bw, p.Rule(p.Width))
			}
			trows := make([][]string, 0, len(group))
			for _, r := range group {
				absDoc := filepath.Join(opts.Dir, filepath.FromSlash(r.docPath))
				idCell := p.Hyperlink(termstyle.FileURL(absDoc), r.id)
				raftCell := r.raft
				if raftCell == "" {
					raftCell = p.Dash()
				}
				titleCell := r.title
				if r.suffix != "" {
					titleCell += p.Dim(r.suffix)
				}
				trows = append(trows, []string{
					idCell,
					p.StateStyle(r.state),
					p.TypeStyle(r.ftype),
					raftCell,
					titleCell,
				})
			}
			_, _ = bw.WriteString(p.RenderTable(cols, trows))
		}
		if len(styledRows) > 0 {
			fmt.Fprintln(bw, p.Dim(fmt.Sprintf("total %d items", len(styledRows))))
		} else {
			fmt.Fprintln(bw, p.Dim("no matching items"))
		}
	}
	if err := bw.Flush(); err != nil {
		return engineErr(err)
	}
	for i := range docs {
		if docs[i].readErr != nil {
			return engineErr(docs[i].readErr)
		}
	}

	probs := checkItemCodesFromDocs(docs)
	if len(probs) > 0 {
		absPaths := cli.EnvLookup(opts.Env, "ZN_ABSOLUTE_PATHS") == "1"
		for _, p := range probs {
			pPath := p.Path
			if absPaths {
				pPath = cli.CallerPath(opts.Dir, opts.Env, p.Path)
			}
			fmt.Fprintf(opts.Stderr, "%s %s %s: %s\n", p.Level, p.Code, pPath, p.Message)
		}
		return silentFailError{}
	}

	seenIssue := make(map[string]bool)
	issueIDs := make([]string, 0)
	for i := range docs {
		d := &docs[i]
		f := d.item
		if f.Kind != "issue" || !store.IsIssueID(f.ID) || strings.Contains(f.Path+"/", "/retired/") {
			continue
		}
		if seenIssue[f.ID] || !d.exists {
			continue
		}
		seenIssue[f.ID] = true
		issueIDs = append(issueIDs, f.ID)
	}
	sort.Strings(issueIDs)
	byNumber := make(map[string][]string)
	for _, id := range issueIDs {
		num := id[1:]
		byNumber[num] = append(byNumber[num], id)
	}
	shared := make([]string, 0)
	for num, ids := range byNumber {
		if len(ids) > 1 {
			shared = append(shared, num)
		}
	}
	sort.Strings(shared)
	for _, num := range shared {
		fmt.Fprintf(opts.Stderr, "warning: number %s is used by %s\n", num, strings.Join(byNumber[num], ", "))
	}
	return nil
}

func writePadded(bw *bufio.Writer, s string, width int) {
	_, _ = bw.WriteString(s)
	n := utf8.RuneCountInString(s)
	if n < width {
		const pad = "        "
		_, _ = bw.WriteString(pad[:width-n])
	}
}
