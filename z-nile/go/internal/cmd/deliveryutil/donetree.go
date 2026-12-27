package deliveryutil

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"

	"znile/internal/cmd/guardutil"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/proofcache"
	"znile/internal/store"
	"znile/internal/watchmap"
)

// The done tree's static check: what `./zn done` asks of a raft's merged done tree before it reuses a proof receipt
// (c0613). It is Go (owner ruling on R0319 final-review-001 F6, c0524 G22): Go reads the five tracker formats with its
// one reader of each (frontmatter.Parse, guardutil.ParseProvenance, proofcache.ParseResults, watchmap.Parse and
// LintCheckItem) and performs every rule. The three rules whose owners are the test harness's Luau modules (the
// repository fence, the .cache folders specs may share, a Luau file's requires) are asked of those owners in the tree
// being checked, through proofcache.DoneRulesInTree, about the texts Go read (R0310 final-review-001 F3, F5).

// cacheDirRe is a spec's fixture folder under .cache (Luau's `%.cache/([%w_%-]+)`).
var cacheDirRe = regexp.MustCompile(`\.cache/([A-Za-z0-9_-]+)`)

type readState int

const (
	readOK readState = iota
	readMissing
	readBad
)

// readRegular reads a regular file of at most max bytes, never through a symlink: missing when nothing is there, bad
// when it is a symlink, not a regular file, too large or unreadable.
func readRegular(abs string, max int64) (readState, string) {
	st, err := os.Lstat(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return readMissing, ""
		}
		return readBad, ""
	}
	if !st.Mode().IsRegular() {
		return readBad, ""
	}
	f, err := os.OpenFile(abs, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return readBad, ""
	}
	defer f.Close()
	fst, err := f.Stat()
	if err != nil || !fst.Mode().IsRegular() || fst.Size() > max {
		return readBad, ""
	}
	raw, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(raw)) > max {
		return readBad, ""
	}
	return readOK, string(raw)
}

// pathExists reports whether abs exists on disk (including dangling symlinks) or cannot be lstat'd (fail-closed).
func pathExists(abs string) bool {
	_, err := os.Lstat(abs)
	return !errors.Is(err, fs.ErrNotExist)
}

// collectSpecs adds every *.spec.luau under root/relDir, read as readRegular reads it, to out (keyed root-relative),
// never following symlinks and reporting unreadable directories via add.
func collectSpecs(root, relDir string, out map[string]string, add func(string)) {
	abs := filepath.Join(root, filepath.FromSlash(relDir))
	st, err := os.Lstat(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		add(relDir + ": unreadable tests directory: " + err.Error())
		return
	}
	if st.Mode()&fs.ModeSymlink != 0 || !st.IsDir() {
		return
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		add(relDir + ": unreadable tests directory: " + err.Error())
		return
	}
	for _, e := range entries {
		rel := relDir + "/" + e.Name()
		childAbs := filepath.Join(root, filepath.FromSlash(rel))
		cst, lerr := os.Lstat(childAbs)
		if lerr != nil {
			add(rel + ": unreadable tests entry: " + lerr.Error())
			continue
		}
		if cst.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		if cst.IsDir() {
			collectSpecs(root, rel, out, add)
		} else if strings.HasSuffix(e.Name(), ".spec.luau") {
			if state, text := readRegular(childAbs, 1<<20); state == readOK {
				out[rel] = text
			}
		}
	}
}

// docFront is a tracker document's frontmatter, or why it has none.
func docFront(text string) (*frontmatter.Document, string) {
	if !strings.HasPrefix(text, "---\n") {
		return nil, "missing YAML frontmatter"
	}
	doc, err := frontmatter.Parse(text)
	if err != nil {
		return nil, "invalid frontmatter: " + err.Error()
	}
	return doc, ""
}

func field(doc *frontmatter.Document, key string) string {
	v, _ := doc.Get(key)
	return v
}

func orNil(v string) string {
	if v == "" {
		return "nil"
	}
	return v
}

// ValidateDoneTree runs the done tree's static check over input.Root (relative to dir unless absolute), asking the
// harness's rule owners from dir. It reports whether the tree passed and its problems, one per line, sorted; a check
// that cannot ask the rule owners fails closed. run nil means proofcache.RunLune.
func ValidateDoneTree(ctx context.Context, dir string, environ []string, input proofcache.DoneValidateInput, run proofcache.LuneRunner) (bool, string) {
	ruleRoot := input.Root
	if ruleRoot == "" {
		ruleRoot = "."
	}
	root := ruleRoot
	if !filepath.IsAbs(root) {
		root = filepath.Join(dir, filepath.FromSlash(root))
	}
	abs := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	problems := []string{}
	add := func(p string) { problems = append(problems, p) }

	// 1. the moved raft's done/ folder and frontmatter
	raftDocRel := input.Raft.DoneDir + "/" + input.Raft.ID + ".md"
	if pathExists(abs(input.Raft.ActiveDir)) {
		add(input.Raft.ActiveDir + ": active raft directory still exists")
	}
	raftListed := map[string]bool{}
	if state, text := readRegular(abs(raftDocRel), 1<<20); state != readOK {
		add(raftDocRel + ": missing or non-regular done raft document")
	} else if fm, why := docFront(text); fm == nil {
		add(raftDocRel + ": " + why)
	} else {
		if field(fm, "id") != input.Raft.ID || field(fm, "type") == "" || field(fm, "slug") == "" {
			add(raftDocRel + ": invalid frontmatter (id/type/slug)")
		}
		if d := field(fm, "design"); d != "ready" {
			add(raftDocRel + ": raft design must be ready (got " + orNil(d) + ")")
		}
		if ids, err := frontmatter.ParseIDList(field(fm, "issues")); err != nil {
			add(raftDocRel + ": invalid issues: " + err.Error())
		} else {
			for _, id := range ids {
				raftListed[id] = true
			}
		}
	}

	// 2. the moved members' done/ folders, emergent-aware frontmatter and provenance.md
	movedIDs := []string{input.Raft.ID}
	nonEmergent := map[string]bool{}
	lintMembers := []CheckLintTarget{}
	for _, m := range input.Members {
		movedIDs = append(movedIDs, m.ID)
		lintMembers = append(lintMembers, CheckLintTarget{Dir: m.DoneDir, ID: m.ID, Kind: store.KindIssue, State: store.StateActive})
		if pathExists(abs(m.ActiveDir)) {
			add(m.ActiveDir + ": active member directory still exists")
		}
		mDocRel := m.DoneDir + "/" + m.ID + ".md"
		if state, text := readRegular(abs(mDocRel), 1<<20); state != readOK {
			add(mDocRel + ": missing or non-regular done issue document")
		} else if fm, why := docFront(text); fm == nil {
			add(mDocRel + ": " + why)
		} else {
			if field(fm, "id") != m.ID || field(fm, "type") == "" || field(fm, "slug") == "" {
				add(mDocRel + ": invalid frontmatter (id/type/slug)")
			}
			design := field(fm, "design")
			if field(fm, "emergent") == "true" {
				if design != "ready" && design != "draft" {
					add(mDocRel + ": emergent member design must be ready or draft (got " + orNil(design) + ")")
				}
				if r := field(fm, "raft"); r != input.Raft.ID {
					add(mDocRel + ": emergent member raft must be " + input.Raft.ID + " (got " + r + ")")
				}
			} else {
				nonEmergent[m.ID] = true
				if design != "ready" {
					add(mDocRel + ": non-emergent member design must be ready (got " + orNil(design) + ")")
				}
				if !raftListed[m.ID] {
					add(mDocRel + ": non-emergent member missing from " + raftDocRel + " issues:")
				}
			}
		}
		provRel := m.DoneDir + "/provenance.md"
		if state, text := readRegular(abs(provRel), 1<<20); state != readOK {
			add(provRel + ": missing or non-regular provenance.md")
		} else if _, err := guardutil.ParseProvenance(text); err != nil {
			add(provRel + ": " + err.Error())
		}
	}
	for id := range raftListed {
		if !nonEmergent[id] {
			add(raftDocRel + ": issues: lists " + id + ", which is missing from moved non-emergent members")
		}
	}

	// what the rule owners are asked about, one entry per text, and what each answer is applied to
	reg, regErr := projects.Load(root)
	ruleIn := proofcache.DoneRuleInput{Root: ruleRoot, Roots: []string{}}
	if regErr == nil {
		ruleIn.Roots = reg.Roots()
	}
	ask := func(path, text string, requires bool) int {
		ruleIn.Files = append(ruleIn.Files, proofcache.DoneRuleFile{Path: path, Text: text, Fence: true, Requires: requires})
		return len(ruleIn.Files) - 1
	}

	// 3. the moved check.sh files: stale active/ paths, the lint (as an active item, so done/ is not exempt), the fence
	type checkTarget struct {
		target  CheckLintTarget
		members []CheckLintTarget
	}
	targets := []checkTarget{{CheckLintTarget{Dir: input.Raft.DoneDir, ID: input.Raft.ID, Kind: store.KindRaft, State: store.StateActive}, lintMembers}}
	for _, m := range input.Members {
		targets = append(targets, checkTarget{CheckLintTarget{Dir: m.DoneDir, ID: m.ID, Kind: store.KindIssue, State: store.StateActive}, nil})
	}
	fenceOnly := []int{}
	for _, ct := range targets {
		chkRel := ct.target.Dir + "/check.sh"
		state, text := readRegular(abs(chkRel), 1<<20)
		if state == readBad {
			add(chkRel + ": non-regular or symlinked check.sh")
			continue
		}
		if state != readOK {
			continue
		}
		for _, id := range movedIDs {
			if strings.Contains(text, "/active/"+id) {
				add(chkRel + ": stale active/ path for " + id)
			}
		}
		lint, err := LintCheckItem(root, ct.target, ct.members)
		if err != nil {
			add(chkRel + ": checkpaths lint error: " + err.Error())
		}
		for _, p := range lint {
			add(chkRel + ": " + p)
		}
		fenceOnly = append(fenceOnly, ask(chkRel, text, false))
	}

	// 4. the promoted acceptance files, spec isolation, results.txt and watch.txt
	allSpecs := map[string]string{}
	if regErr == nil {
		seen := map[string]bool{}
		for _, p := range reg.Projects {
			relTests := p.Home + "/tests"
			if p.Home == "." {
				relTests = "tests"
			}
			if !seen[relTests] {
				seen[relTests] = true
				collectSpecs(root, relTests, allSpecs, add)
			}
		}
	} else {
		relTests := input.Home + "/tests"
		if input.Home == "." {
			relTests = "tests"
		}
		collectSpecs(root, relTests, allSpecs, add)
	}

	type promotedFile struct {
		rel, name, text string
		verdict         int
	}
	type promotedTarget struct {
		doneDir        string
		activeDir      string
		promotedDir    string
		requireResults bool
	}
	type promotedDir struct {
		target promotedTarget
		files  []promotedFile
		specs  []string
		watch  bool
	}
	promotedTargets := make([]promotedTarget, 0, len(input.Members)+1)
	if input.Raft.PromotedDir != "" {
		promotedTargets = append(promotedTargets, promotedTarget{
			doneDir:        input.Raft.DoneDir,
			activeDir:      input.Raft.ActiveDir,
			promotedDir:    input.Raft.PromotedDir,
			requireResults: false,
		})
	}
	for _, m := range input.Members {
		if m.PromotedDir != "" {
			promotedTargets = append(promotedTargets, promotedTarget{
				doneDir:        m.DoneDir,
				activeDir:      m.ActiveDir,
				promotedDir:    m.PromotedDir,
				requireResults: true,
			})
		}
	}
	dirs := []promotedDir{}
	for _, pt := range promotedTargets {
		st, err := os.Lstat(abs(pt.promotedDir))
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			add(pt.promotedDir + ": unreadable promoted directory: " + err.Error())
			continue
		}
		if st.Mode()&fs.ModeSymlink != 0 || !st.IsDir() {
			add(pt.promotedDir + ": non-directory or symlinked promoted directory")
			continue
		}
		pd := promotedDir{target: pt}
		entries, err := os.ReadDir(abs(pt.promotedDir))
		if err != nil {
			add(pt.promotedDir + ": unreadable promoted directory: " + err.Error())
			continue
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		sort.Strings(names)
		for _, name := range names {
			rel := pt.promotedDir + "/" + name
			if name == "watch.txt" {
				pd.watch = true
				state, text := readRegular(abs(rel), 256<<10)
				if state != readOK {
					add(rel + ": unreadable or symlinked watch.txt")
					continue
				}
				paths, why := watchmap.Parse(text)
				switch {
				case why != "":
					add(rel + ": invalid watch.txt: " + why)
				case len(paths) == 0:
					add(rel + ": empty watch.txt")
				default:
					for _, target := range paths {
						if s, _ := readRegular(abs(target), 4<<20); s != readOK {
							add(rel + ": watch.txt names missing path " + target)
						}
					}
				}
				continue
			}
			state, text := readRegular(abs(rel), 1<<20)
			if state != readOK {
				add(rel + ": non-regular or symlinked promoted file")
				continue
			}
			isLuau := strings.HasSuffix(name, ".luau")
			pf := promotedFile{rel: rel, name: name, text: text, verdict: -1}
			// the fence reads a .luau, .sh or extensionless file; graph reads a .luau file's requires
			if isLuau || strings.HasSuffix(name, ".sh") || !strings.Contains(name[1:], ".") {
				pf.verdict = ask(rel, text, isLuau)
			}
			if isLuau && !strings.HasPrefix(text, "--!strict") {
				add(rel + ": missing --!strict header")
			}
			if strings.HasSuffix(name, ".spec.luau") {
				pd.specs = append(pd.specs, name)
			}
			pd.files = append(pd.files, pf)
		}
		dirs = append(dirs, pd)
	}

	facts, err := proofcache.DoneRulesInTree(ctx, dir, environ, ruleIn, run)
	if err != nil {
		return false, err.Error()
	}
	shared := map[string]bool{}
	for _, d := range facts.SharedCacheDirs {
		shared[d] = true
	}
	for _, i := range fenceOnly {
		problems = append(problems, facts.Files[i].Fence...)
	}

	cacheUsers := map[string]map[string]bool{}
	for path, text := range allSpecs {
		for _, m := range cacheDirRe.FindAllStringSubmatch(text, -1) {
			if !shared[m[1]] {
				if cacheUsers[m[1]] == nil {
					cacheUsers[m[1]] = map[string]bool{}
				}
				cacheUsers[m[1]][path] = true
			}
		}
	}

	for _, pd := range dirs {
		for _, pf := range pd.files {
			if pf.verdict >= 0 {
				v := facts.Files[pf.verdict]
				problems = append(problems, v.Fence...)
				for _, spec := range v.Unresolved {
					how := "relative "
					if strings.HasPrefix(spec, "@") {
						how = ""
					}
					add(pf.rel + ": unresolved " + how + "require(\"" + spec + "\"): no such module in the done tree (a promoted spec's requires resolve through its home's .luaurc aliases, as @tests/lib/<helper> does)")
				}
				if v.Dynamic {
					add(pf.rel + ": dynamic require (not a string literal) is disallowed")
				}
			}
			if !strings.HasSuffix(pf.name, ".spec.luau") {
				continue
			}
			for _, m := range cacheDirRe.FindAllStringSubmatch(pf.text, -1) {
				if shared[m[1]] || cacheUsers[m[1]] == nil {
					continue
				}
				others := []string{}
				for user := range cacheUsers[m[1]] {
					if user != pf.rel {
						others = append(others, user)
					}
				}
				if len(others) > 0 {
					sort.Strings(others)
					add(pf.rel + ": fixture dir " + m[1] + " collides with " + strings.Join(others, ", "))
				}
			}
		}
		if len(pd.specs) == 0 {
			continue
		}
		if !pd.watch {
			add(pd.target.promotedDir + "/watch.txt: missing watch.txt for promoted specs")
		}
		if !input.CheckResults || !pd.target.requireResults {
			continue
		}
		resRel := pd.target.doneDir + "/results.txt"
		state, text := readRegular(abs(resRel), 2<<20)
		if state != readOK {
			add(resRel + ": missing or non-regular results.txt")
			continue
		}
		results, err := proofcache.ParseResults(text)
		if err != nil {
			add(resRel + ": invalid results.txt: " + err.Error())
			continue
		}
		for _, name := range pd.specs {
			cases := results[pd.target.activeDir+"/acceptance/"+name]
			if cases == nil {
				cases = results[pd.target.promotedDir+"/"+name]
			}
			if len(cases) == 0 {
				add(resRel + ": missing green results.txt entry for " + name)
			}
		}
	}

	sort.Strings(problems)
	return len(problems) == 0, strings.Join(problems, "\n")
}
