package query

import (
	"bufio"
	"bytes"
	"context"
	"errors"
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
	"syscall"

	"znile/internal/cmd/cli"
	"znile/internal/projects"
	"znile/internal/store"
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

type listFront struct {
	slug      string
	title     string
	docType   string
	raft      string
	tributary string
	status    string
	wontDo    string
	issues    string
}

type scannedDoc struct {
	exists bool
	fm     listFront
	legacy string
	err    error
}

const (
	listMaxWorkers  = 8
	frontPrefixSize = 2048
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

func listWorkerCount(jobs int) int {
	nw := runtime.GOMAXPROCS(0)
	if nw < 1 {
		nw = 1
	}
	if nw > listMaxWorkers {
		nw = listMaxWorkers
	}
	if jobs < nw {
		nw = jobs
	}
	return nw
}

type scanSlot struct {
	rel   string
	abs   string
	space string
}

// ScanItems scans every registered project root for issue and raft folders, sorted by repo-relative Path.
func ScanItems(dir string, reg projects.Registry) []ScannedItem {
	roots := reg.Roots()
	slots := make([]scanSlot, 0, len(roots)*len(scanKinds)*len(scanStateDirs))
	for _, root := range roots {
		for _, kind := range scanKinds {
			for _, st := range scanStateDirs {
				rel := root + "/" + kind.dir + "/" + st
				slots = append(slots, scanSlot{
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
		var items []ScannedItem
		for _, e := range entries {
			name := e.Name()
			if spaceOfID(name) == "" {
				continue
			}
			typ := e.Type()
			dirOK := typ.IsDir()
			if !dirOK && (typ == 0 || typ&fs.ModeSymlink != 0) {
				dirOK = isDir(filepath.Join(s.abs, name))
			}
			if dirOK {
				items = append(items, ScannedItem{
					ID:   name,
					Path: s.rel + name,
					Kind: s.space,
				})
			}
		}
		perSlot[idx] = items
	}

	nw := listWorkerCount(len(slots))
	if nw <= 1 {
		for i := range slots {
			scanOne(i)
		}
	} else {
		var wg sync.WaitGroup
		chunk := (len(slots) + nw - 1) / nw
		for w := 0; w < nw; w++ {
			start := w * chunk
			if start >= len(slots) {
				break
			}
			end := start + chunk
			if end > len(slots) {
				end = len(slots)
			}
			wg.Add(1)
			go func(lo, hi int) {
				defer wg.Done()
				for idx := lo; idx < hi; idx++ {
					scanOne(idx)
				}
			}(start, end)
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

func hasCompleteFrontmatter(prefix []byte, complete bool) bool {
	if !bytes.HasPrefix(prefix, []byte("---\n")) {
		return true
	}
	rest := prefix[len("---\n"):]
	if bytes.HasPrefix(rest, []byte("---\n")) || bytes.HasPrefix(rest, []byte("---\r")) || (complete && bytes.Equal(rest, []byte("---"))) {
		return true
	}
	search := rest
	for {
		idx := bytes.Index(search, []byte("\n---"))
		if idx < 0 {
			return false
		}
		after := idx + len("\n---")
		if after == len(search) {
			return complete
		}
		if search[after] == '\n' || search[after] == '\r' {
			return true
		}
		search = search[idx+1:]
	}
}

func trimSpacesTabs(b []byte) string {
	start := 0
	for start < len(b) && (b[start] == ' ' || b[start] == '\t') {
		start++
	}
	end := len(b)
	for end > start && (b[end-1] == ' ' || b[end-1] == '\t') {
		end--
	}
	if start == end {
		return ""
	}
	return string(b[start:end])
}

func parseListFront(raw []byte) listFront {
	var out listFront
	if !bytes.HasPrefix(raw, []byte("---\n")) {
		return out
	}
	rest := raw[len("---\n"):]
	var block []byte
	found := false
	if bytes.Equal(rest, []byte("---")) || bytes.HasPrefix(rest, []byte("---\n")) {
		found = true
	} else {
		search := rest
		offset := 0
		for {
			idx := bytes.Index(search, []byte("\n---"))
			if idx < 0 {
				break
			}
			after := idx + len("\n---")
			if after == len(search) || search[after] == '\n' {
				block = rest[:offset+idx]
				found = true
				break
			}
			offset += idx + 1
			search = rest[offset:]
		}
	}
	if !found || len(block) == 0 {
		return out
	}
	for len(block) > 0 {
		nl := bytes.IndexByte(block, '\n')
		var line []byte
		if nl < 0 {
			line = block
			block = nil
		} else {
			line = block[:nl]
			block = block[nl+1:]
		}
		colon := bytes.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := line[:colon]
		val := line[colon+1:]
		switch string(key) {
		case "slug":
			out.slug = trimSpacesTabs(val)
		case "title":
			out.title = trimSpacesTabs(val)
		case "type":
			out.docType = trimSpacesTabs(val)
		case "raft":
			out.raft = trimSpacesTabs(val)
		case "tributary":
			out.tributary = trimSpacesTabs(val)
		case "status":
			out.status = trimSpacesTabs(val)
		case "wont_do":
			out.wontDo = trimSpacesTabs(val)
		case "issues":
			out.issues = trimSpacesTabs(val)
		}
	}
	return out
}

func readFrontPrefixBytes(path string, buf []byte) ([]byte, bool, error) {
	fh, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer fh.Close()
	n, rerr := fh.Read(buf)
	if rerr != nil && rerr != io.EOF {
		if errors.Is(rerr, syscall.EISDIR) {
			return nil, false, nil
		}
		return nil, true, rerr
	}
	complete := rerr == io.EOF || n < len(buf)
	if hasCompleteFrontmatter(buf[:n], complete) {
		return buf[:n], true, nil
	}
	rest, err := io.ReadAll(fh)
	if err != nil {
		return nil, true, err
	}
	full := make([]byte, n+len(rest))
	copy(full, buf[:n])
	copy(full[n:], rest)
	return full, true, nil
}

func loadOneDoc(dir string, f ScannedItem, buf []byte) scannedDoc {
	abs := filepath.Join(dir, filepath.FromSlash(f.Path))
	doc := filepath.Join(abs, f.ID+".md")
	raw, exists, err := readFrontPrefixBytes(doc, buf)
	if exists {
		if err != nil {
			return scannedDoc{exists: true, err: err}
		}
		return scannedDoc{exists: true, fm: parseListFront(raw)}
	}
	legacy := ""
	if entries, rerr := os.ReadDir(abs); rerr == nil {
		prefix := f.ID + "-"
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".md") && len(name) > len(prefix)+len(".md") {
				legacy = name
			}
		}
	}
	return scannedDoc{exists: false, legacy: legacy, err: err}
}

func loadScannedDocs(dir string, items []ScannedItem) []scannedDoc {
	docs := make([]scannedDoc, len(items))
	if len(items) == 0 {
		return docs
	}
	if len(items) <= 16 {
		buf := make([]byte, frontPrefixSize)
		for i, f := range items {
			docs[i] = loadOneDoc(dir, f, buf)
		}
		return docs
	}
	nw := listWorkerCount(len(items))
	var wg sync.WaitGroup
	chunk := (len(items) + nw - 1) / nw
	for w := 0; w < nw; w++ {
		start := w * chunk
		if start >= len(items) {
			break
		}
		end := start + chunk
		if end > len(items) {
			end = len(items)
		}
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			buf := make([]byte, frontPrefixSize)
			for idx := lo; idx < hi; idx++ {
				docs[idx] = loadOneDoc(dir, items[idx], buf)
			}
		}(start, end)
	}
	wg.Wait()
	return docs
}

func checkItemCodesFromDocs(found []ScannedItem, docs []scannedDoc) []ItemProblem {
	problems := make([]ItemProblem, 0)
	byID := make(map[string][]string, len(found))
	byIDOrder := make([]string, 0, len(found))

	for i, f := range found {
		key := f.Kind + ":" + f.ID
		if _, exists := byID[key]; !exists {
			byIDOrder = append(byIDOrder, key)
		}
		byID[key] = append(byID[key], f.Path)

		d := docs[i]
		if d.exists {
			if d.fm.slug == "" {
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
	docs := loadScannedDocs(dir, found)
	return checkItemCodesFromDocs(found, docs)
}

// RunList lists tracker rafts and issues with optional state, tributary, and project filters and audits item codes.
func RunList(_ context.Context, pos []string, flagOpts map[string][]string, opts Options) error {
	opts = opts.normalized()
	reg, err := projects.Load(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	only, hasOnly, err := cli.ListedRoot(opts.Dir, opts.Env, flagOpts, reg)
	if err != nil {
		return cliFail(err.Error())
	}

	fullFound := ScanItems(opts.Dir, reg)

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

	docs := loadScannedDocs(opts.Dir, fullFound)

	raftIDs := make(map[string]bool)
	for _, f := range fullFound {
		if f.Kind == "raft" && !strings.Contains(f.Path+"/", "/rafts/retired/") {
			raftIDs[f.ID] = true
		}
	}

	indices := make([]int, 0, len(fullFound))
	if hasOnly {
		prefix := only + "/"
		for i, f := range fullFound {
			if strings.HasPrefix(f.Path, prefix) {
				indices = append(indices, i)
			}
		}
	} else {
		for i := range fullFound {
			indices = append(indices, i)
		}
	}

	sort.Slice(indices, func(a, b int) bool {
		ia, ib := fullFound[indices[a]], fullFound[indices[b]]
		if ia.ID == ib.ID {
			return ia.Path < ib.Path
		}
		return ia.ID < ib.ID
	})

	var lineOf map[string]string
	if tributary != "" {
		lineOf = make(map[string]string)
		for _, idx := range indices {
			f := fullFound[idx]
			if f.Kind != "issue" {
				continue
			}
			d := docs[idx]
			if d.exists && d.err == nil {
				lineOf[f.ID] = d.fm.tributary
			}
		}
	}

	bw := bufio.NewWriter(opts.Stdout)
	for _, kind := range []string{"raft", "issue"} {
		for _, idx := range indices {
			f := fullFound[idx]
			d := docs[idx]
			if f.Kind != kind || spaceOfID(f.ID) != kind || !d.exists {
				continue
			}
			if d.err != nil {
				_ = bw.Flush()
				return engineErr(d.err)
			}
			state := stateOfPath(f.Path + "/")
			if strings.Contains(f.Path+"/", "/rafts/retired/") {
				state = "retired"
			}
			fm := d.fm
			if kind == "issue" && state == "backlog" {
				if parsedSt, ok := cli.ParseStatus(fm.status); ok && parsedSt == "closed" {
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
					unit = state != "closed" && !raftIDs[fm.raft]
				}
				own := TributaryNameOf(fm.tributary, state == "done")
				names := []string{own}
				if kind == "raft" {
					members := issueTokenRe.FindAllString(fm.issues, -1)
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
				} else if fm.docType != "" {
					ftype = fm.docType
				}
				label := fm.title
				if label == "" {
					label = fm.slug
				}
				suffix := ""
				if state == "closed" {
					suffix = fmt.Sprintf("  (won't do: %s)", strings.TrimSpace(fm.wontDo))
				}
				fmt.Fprintf(bw, "%-6s %-8s %-8s %-7s %s%s\n", f.ID, state, ftype, fm.raft, label, suffix)
			}
		}
	}
	if err := bw.Flush(); err != nil {
		return engineErr(err)
	}

	probs := checkItemCodesFromDocs(fullFound, docs)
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

	// Shared 4-digit issue number warnings computed directly from fullFound (reusing docs[i].exists).
	seenIssue := make(map[string]bool)
	issueIDs := make([]string, 0)
	for i, f := range fullFound {
		if f.Kind != "issue" || !store.IsIssueID(f.ID) || strings.Contains(f.Path+"/", "/retired/") {
			continue
		}
		if seenIssue[f.ID] {
			continue
		}
		if docs[i].exists {
			seenIssue[f.ID] = true
			issueIDs = append(issueIDs, f.ID)
		}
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
