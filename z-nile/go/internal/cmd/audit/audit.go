package audit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/escalation"
	"znile/internal/gitx"
	"znile/internal/outcomes"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/termstyle"
	"znile/internal/trackerfmt"
	"znile/internal/tributaryplan"
)

// DirEntry is one direct child of a directory in a Tree.
type DirEntry struct {
	Name  string
	IsDir bool
}

// Tree abstracts the read operations RunAuditTree and MembershipTree need.
type Tree struct {
	Root        string
	ReadFile    func(rel string) ([]byte, bool)
	ReadDir     func(rel string) ([]DirEntry, bool)
	IsFile      func(rel string) bool
	IsDir       func(rel string) bool
	FilesUnder  func(dir string) []string
	PreSplitDoc func(id string) (string, bool)
}

var (
	auditScanKinds     = []struct{ dir, space string }{{"issues", "issue"}, {"rafts", "raft"}}
	auditScanStateDirs = []string{"", "active/", "done/", "retired/"}
)

func diskTree(ctx context.Context, root string, env []string) Tree {
	base := root
	if base == "" {
		base = "."
	}
	return Tree{
		Root: root,
		ReadFile: func(rel string) ([]byte, bool) {
			rel = strings.TrimSuffix(rel, "/")
			raw, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(rel)))
			if err != nil {
				return nil, false
			}
			return raw, true
		},
		ReadDir: func(rel string) ([]DirEntry, bool) {
			rel = strings.TrimSuffix(rel, "/")
			abs := filepath.Join(base, filepath.FromSlash(rel))
			entries, err := os.ReadDir(abs)
			if err != nil {
				return nil, false
			}
			out := make([]DirEntry, 0, len(entries))
			for _, e := range entries {
				ft := e.Type()
				dirOK := ft.IsDir()
				if !dirOK && (ft == fs.ModeSymlink || ft == 0) {
					dirOK = guardutil.IsDir(filepath.Join(abs, e.Name()))
				}
				out = append(out, DirEntry{Name: e.Name(), IsDir: dirOK})
			}
			return out, true
		},
		IsFile: func(rel string) bool {
			rel = strings.TrimSuffix(rel, "/")
			return guardutil.IsFile(filepath.Join(base, filepath.FromSlash(rel)))
		},
		IsDir: func(rel string) bool {
			rel = strings.TrimSuffix(rel, "/")
			return guardutil.IsDir(filepath.Join(base, filepath.FromSlash(rel)))
		},
		FilesUnder: func(dir string) []string {
			return filesUnder(ctx, base, strings.TrimSuffix(dir, "/"), env)
		},
		PreSplitDoc: func(id string) (string, bool) {
			reg, err := projects.Load(base)
			if err != nil {
				return "", false
			}
			return preSplitDocFromGit(ctx, base, env, reg.Roots(), id)
		},
	}
}

func scanItemsTree(t Tree, reg projects.Registry) []query.ScannedItem {
	out := make([]query.ScannedItem, 0)
	for _, root := range reg.Roots() {
		for _, kind := range auditScanKinds {
			for _, st := range auditScanStateDirs {
				rel := root + "/" + kind.dir + "/" + st
				entries, ok := t.ReadDir(strings.TrimSuffix(rel, "/"))
				if !ok {
					continue
				}
				for _, e := range entries {
					if !store.IsRaftID(e.Name) && !store.IsIssueID(e.Name) {
						continue
					}
					if e.IsDir {
						out = append(out, query.ScannedItem{
							ID:   e.Name,
							Path: rel + e.Name,
							Kind: kind.space,
						})
					}
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// Problem describes one error or warning reported by the whole-tree tracker audit.
type Problem struct {
	Level   string
	Code    string
	Path    string
	Message string
}

var (
	auditFrontKeyRe   = regexp.MustCompile(`^([A-Za-z0-9_]+):[ \t]*(.*?)[ \t]*$`)
	memberWordRe      = regexp.MustCompile(`[A-Za-z0-9]+`)
	auditRaftIDRe     = regexp.MustCompile(`^R\d{4}$`)
	auditIssueTokenRe = regexp.MustCompile(`[fdc]\d{4}`)
	auditAnyIDTokenRe = regexp.MustCompile(`[fdcR]\d{4}`)
)

// Front parses YAML frontmatter keys matching audit.luau's lenient reader (alphanumeric and underscore keys).
func Front(text string) map[string]string {
	out := make(map[string]string)
	if !strings.HasPrefix(text, "---\n") {
		return out
	}
	rest := text[len("---\n"):]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return out
	}
	block := rest[:idx]
	for _, line := range strings.Split(block, "\n") {
		if line == "" {
			continue
		}
		m := auditFrontKeyRe.FindStringSubmatch(line)
		if m != nil {
			out[m[1]] = m[2]
		}
	}
	return out
}

// RaftHolds reports whether an active issue is held by its named active raft.
func RaftHolds(issueFront map[string]string, raftDir, raftStatus string) bool {
	r := issueFront["raft"]
	if !auditRaftIDRe.MatchString(r) || raftDir == "" {
		return false
	}
	if !strings.Contains(raftDir+"/", "/rafts/active/") {
		return false
	}
	if issueFront["emergent"] == "true" {
		return true
	}
	return raftStatus != "" && strings.HasPrefix(raftStatus, "active-") && issueFront["status"] == raftStatus
}

func auditRiskLevel(val string) (string, string) {
	if val == "" || val == "easy" || val == "normal" || val == "risky" {
		if val == "" {
			return "normal", ""
		}
		return val, ""
	}
	return "", fmt.Sprintf("risk is %s: easy, normal or risky", val)
}

func filesUnder(ctx context.Context, root, dir string, env []string) []string {
	stdout, _, code, err := cli.GitRun(ctx, root, env, "ls-files", "--", dir)
	if err == nil && code == 0 {
		out := make([]string, 0)
		for _, line := range strings.Split(stdout, "\n") {
			if line != "" {
				out = append(out, line)
			}
		}
		return out
	}
	out := make([]string, 0)
	base := filepath.Join(root, filepath.FromSlash(dir))
	if !guardutil.IsDir(base) && !guardutil.IsFile(base) {
		return out
	}
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if !d.IsDir() {
			if rel, rerr := filepath.Rel(root, p); rerr == nil {
				out = append(out, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	return out
}

func leftoversTree(t Tree, found []query.ScannedItem, reg projects.Registry) []Problem {
	out := make([]Problem, 0)
	for _, r := range reg.Retired {
		for _, f := range t.FilesUnder(r) {
			if !slices.Contains(guardutil.LegacyCounters, f) {
				out = append(out, Problem{
					Level:   "error",
					Code:    "old-root",
					Path:    f,
					Message: fmt.Sprintf("%s is a retired root: it holds nothing but legacy counter tombstones (see %s)", r, projects.File),
				})
			}
		}
	}
	homeByID := make(map[string]string, len(found))
	for _, f := range found {
		homeByID[f.ID] = reg.HomeOf(f.Path)
	}
	for _, f := range found {
		acc := f.Path + "/acceptance"
		if strings.Contains(f.Path, "/done/") && t.IsDir(acc) {
			entries, ok := t.ReadDir(acc)
			if ok && len(entries) > 0 {
				home := homeByID[f.ID]
				if home == "" {
					home = "."
				}
				promoted := "tests/acceptance/" + f.ID
				if home != "." {
					promoted = home + "/tests/acceptance/" + f.ID
				}
				msg := fmt.Sprintf("%s is done: its specs belong in %s, where done promotes them", f.ID, promoted)
				if t.IsDir(promoted) {
					msg = fmt.Sprintf("%s is done: its specs are both in %s and promoted in %s: keep the promoted ones", f.ID, acc, promoted)
				}
				out = append(out, Problem{
					Level:   "error",
					Code:    "spec-not-promoted",
					Path:    acc,
					Message: msg,
				})
			}
		}
	}
	for _, p := range reg.Projects {
		acc := "tests/acceptance"
		if p.Home != "." {
			acc = p.Home + "/tests/acceptance"
		}
		if !t.IsDir(acc) {
			continue
		}
		entries, ok := t.ReadDir(acc)
		if !ok {
			continue
		}
		for _, e := range entries {
			name := e.Name
			home, exists := homeByID[name]
			if exists && home != p.Home && t.IsDir(acc+"/"+name) {
				want := "tests/acceptance"
				if home != "." {
					want = home + "/tests/acceptance"
				}
				out = append(out, Problem{
					Level:   "error",
					Code:    "misplaced-spec",
					Path:    acc + "/" + name,
					Message: fmt.Sprintf("%s's project keeps its promoted specs in %s/%s", name, want, name),
				})
			}
		}
	}
	return out
}

func whereState(path string) string {
	switch {
	case strings.Contains(path, "/retired/"):
		return "retired"
	case strings.Contains(path, "/done/"):
		return "done"
	case strings.Contains(path, "/active/"):
		return "active"
	default:
		return "backlog"
	}
}

// RunAudit executes the whole-tree tracker audit (matching audit.run in audit.luau) over root.
func RunAudit(ctx context.Context, root string, env []string) []Problem {
	return RunAuditTree(diskTree(ctx, root, env))
}

// RunAuditTree executes the whole-tree tracker audit over an abstract read-only Tree.
func RunAuditTree(t Tree) []Problem {
	problems := make([]Problem, 0)
	add := func(level, code, path, msg string) {
		problems = append(problems, Problem{Level: level, Code: code, Path: path, Message: msg})
	}
	root := t.Root
	if root == "" {
		root = "."
	}
	regRaw, ok := t.ReadFile(projects.File)
	if !ok {
		add("error", "registry", projects.File, fmt.Sprintf("no %s in %s: the tracker refuses to guess the project roots", projects.File, root))
		return problems
	}
	reg, regErr := projects.Parse(string(regRaw))
	if regErr != nil {
		add("error", "registry", projects.File, regErr.Error())
		return problems
	}
	roots := reg.Roots()
	found := scanItemsTree(t, reg)

	// Cache frontmatter reads by repo-relative doc path to avoid repeated reads while preserving identical behavior.
	docText := make(map[string]string)
	docFront := make(map[string]map[string]string)
	readDoc := func(relDoc string) (string, map[string]string, bool) {
		if fm, ok := docFront[relDoc]; ok {
			return docText[relDoc], fm, true
		}
		if !t.IsFile(relDoc) {
			return "", nil, false
		}
		raw, ok := t.ReadFile(relDoc)
		if !ok {
			return "", nil, false
		}
		txt := string(raw)
		fm := Front(txt)
		docText[relDoc] = txt
		docFront[relDoc] = fm
		return txt, fm, true
	}

	byID := make(map[string][]string)
	byIDOrder := make([]string, 0)
	used := make([]string, 0, len(found))
	slugged := make([]trackerfmt.Slugged, 0, len(found))

	for _, f := range found {
		key := f.Kind + ":" + f.ID
		if _, exists := byID[key]; !exists {
			byIDOrder = append(byIDOrder, key)
		}
		byID[key] = append(byID[key], f.Path)
		used = append(used, f.ID)

		if sp, _ := guardutil.SpaceOf(f.ID); sp != f.Kind {
			add("error", "wrong-kind", f.Path, fmt.Sprintf("%s is not a %s id", f.ID, f.Kind))
		}
		relDoc := f.Path + "/" + f.ID + ".md"
		if _, fm, ok := readDoc(relDoc); ok {
			slugged = append(slugged, trackerfmt.Slugged{
				Kind: f.Kind,
				Slug: fm["slug"],
				ID:   f.ID,
				Path: f.Path,
			})
			if fm["id"] != "" && fm["id"] != f.ID {
				add("error", "id-mismatch", f.Path, fmt.Sprintf("%s.md says id: %s", f.ID, fm["id"]))
			}
			if fm["slug"] == "" {
				add("error", "no-slug", f.Path, fmt.Sprintf("%s.md has no slug:", f.ID))
			}
			if f.Kind == "raft" && fm["risk"] != "" {
				add("error", "risk", f.Path, fmt.Sprintf("%s.md: a raft's risk is its members' highest", f.ID))
			} else if f.Kind == "issue" {
				if _, riskProb := auditRiskLevel(fm["risk"]); riskProb != "" {
					add("error", "risk", f.Path, fmt.Sprintf("%s.md: %s", f.ID, riskProb))
				}
			}
			if f.Kind == "raft" && fm["approval"] != "" {
				add("error", "approval", f.Path, fmt.Sprintf("%s.md: a raft's approval is its members' strictest", f.ID))
			} else if f.Kind == "issue" && fm["approval"] != "" {
				if _, appErr := trackerfmt.ParseApprovalMode(fm["approval"]); appErr != nil {
					add("error", "approval", f.Path, fmt.Sprintf("%s.md: %s", f.ID, appErr.Error()))
				}
			}
			if f.Kind == "issue" && fm["assignees"] != "" {
				if _, aerr := trackerfmt.ParseAssignees(fm["assignees"]); aerr != nil {
					add("error", "assignees", f.Path, fmt.Sprintf("%s.md: assignees: %s", f.ID, aerr.Error()))
				}
			}
			if f.Kind == "raft" && fm["light"] != "" {
				if fm["light"] != "true" {
					add("error", "light", f.Path, fmt.Sprintf("%s.md: light: is true or absent, not %s", f.ID, fm["light"]))
				} else if fm["single"] != "true" {
					add("error", "light", f.Path, fmt.Sprintf("%s.md says light: true but is not single: true", f.ID))
				} else {
					for _, other := range found {
						if other.Kind != "issue" {
							continue
						}
						if _, ofm, ok := readDoc(other.Path + "/" + other.ID + ".md"); ok && ofm["raft"] == f.ID {
							if ofm["risk"] != "easy" {
								gotRisk := ofm["risk"]
								if gotRisk == "" {
									gotRisk = "normal"
								}
								add("warning", "light", f.Path, fmt.Sprintf("%s.md says light: true but its ticket %s has risk: %s, not easy", f.ID, other.ID, gotRisk))
							}
						}
					}
				}
			}
		} else {
			legacy := ""
			if entries, ok := t.ReadDir(f.Path); ok {
				prefix := f.ID + "-"
				for _, e := range entries {
					name := e.Name
					if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".md") && len(name) > len(prefix)+len(".md") {
						legacy = name
					}
				}
			}
			if legacy != "" {
				add("error", "legacy-name", f.Path, fmt.Sprintf("%s uses the legacy name; run tracker.sh migrate", legacy))
			} else {
				add("error", "no-document", f.Path, fmt.Sprintf("no %s.md", f.ID))
			}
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
				add("error", "duplicate", p, "the same id is also at "+strings.Join(others, ", "))
			}
		}
	}

	for _, c := range trackerfmt.SlugClashes(slugged) {
		hint := "edit slug: in all but one; branch and worktree names need not follow"
		if c.Kind == "raft" {
			hint = "edit slug: in all but one, never in a raft that has its <id>-<slug> branch (one cut before layer branches): the branch name is derived from it"
		}
		add("error", "slug-duplicate", c.Paths[0], fmt.Sprintf("%s %s: %s (%s)", c.Kind, c.Slug, strings.Join(c.IDs, ", "), hint))
	}

	type itemInfo struct {
		path string
		top  string
		fm   map[string]string
		txt  string
	}
	first := make(map[string]itemInfo)
	for _, f := range found {
		key := f.Kind + ":" + f.ID
		if _, exists := first[key]; exists {
			continue
		}
		if txt, fm, ok := readDoc(f.Path + "/" + f.ID + ".md"); ok {
			top, _, _ := projects.RootOf(f.Path, roots)
			first[key] = itemInfo{path: f.Path, top: top, fm: fm, txt: txt}
		}
	}

	keys := guardutil.SortedKeys(first)
	for _, key := range keys {
		r := first[key]
		rid, isRaft := strings.CutPrefix(key, "raft:")
		if !isRaft || strings.Contains(r.path, "/done/") {
			continue
		}
		members := make(map[string]bool)
		for _, id := range auditIssueTokenRe.FindAllString(r.fm["issues"], -1) {
			members[id] = true
		}
		for _, k := range keys {
			if iid, ok := strings.CutPrefix(k, "issue:"); ok && first[k].fm["raft"] == rid {
				members[iid] = true
			}
		}
		for _, id := range guardutil.SortedKeys(members) {
			if m, ok := first["issue:"+id]; ok && m.top != r.top {
				add("error", "raft-spans-projects", r.path, fmt.Sprintf("%s is in %s, not %s: a raft lives in its members' project", id, m.top, r.top))
			}
		}
	}

	closedIDs := make(map[string]bool)
	for _, key := range keys {
		it := first[key]
		colon := strings.IndexByte(key, ':')
		kind, id := key[:colon], key[colon+1:]
		isClosed := cli.IsClosed(it.fm)
		_, carries := it.fm["wont_do"]
		if kind == "issue" {
			if isClosed {
				closedIDs[id] = true
			}
			if (carries && !isClosed) || (isClosed && cli.CloseReason(it.fm) == "") {
				add("error", "closed-mismatch", it.path, fmt.Sprintf(`%s: wont_do: and a closed status go together, and only zn close writes them: restore both lines from origin/main, or close it with zn close %s --reason "<why>"`, id, id))
			}
		}
		if (isClosed || carries) && (kind == "raft" || whereState(it.path) != "backlog") {
			add("error", "closed-not-backlog", it.path, fmt.Sprintf("%s is closed outside the backlog: only a backlog issue is closed; restore its document by pull request", id))
		}
		effSt := cli.EffectiveStatus(it.fm, whereState(it.path))
		blkReason := strings.TrimSpace(it.fm["blocked"])
		if effSt == "blocked" {
			if blkReason == "" {
				add("error", "blocked-no-reason", it.path, fmt.Sprintf("%s is blocked without a blocked: reason: re-file with ./zn block %s <reason>", id, id))
			} else if !escalation.IsReason(blkReason) {
				add("error", "blocked-bad-reason", it.path, fmt.Sprintf("%s has unknown blocked: reason %q: resolve with ./zn resolve %s <decision>", id, blkReason, id))
			}
			noteRel := it.path + "/" + escalation.FileName
			rawNote, hasNote := t.ReadFile(noteRel)
			if !hasNote {
				add("error", "blocked-no-note", it.path, fmt.Sprintf("%s is blocked without %s: re-file with ./zn block %s <reason>", id, escalation.FileName, id))
			} else if parsed, perr := escalation.Parse(string(rawNote)); perr != nil || escalation.Check(parsed, kind == "raft") != nil {
				add("error", "blocked-bad-note", it.path, fmt.Sprintf("%s is blocked without a readable unresolved %s: re-file with ./zn block %s <reason>", id, escalation.FileName, id))
			}
		} else if blkReason != "" {
			add("error", "blocked-stale-reason", it.path, fmt.Sprintf("%s carries blocked: %s while %s: clear it with ./zn resolve %s <decision>", id, blkReason, effSt, id))
		}
	}

	inRaft := make(map[string]bool)
	heldBy := func(id, raft string) {
		k := id + ">" + raft
		if inRaft[k] {
			return
		}
		inRaft[k] = true
		p := id
		if it, ok := first["issue:"+id]; ok {
			p = it.path
		}
		add("error", "closed-in-raft", p, fmt.Sprintf("%s is closed but %s holds it: empty its raft: line and drop it from %s's issues: by pull request", id, raft, raft))
	}

	for _, key := range keys {
		it := first[key]
		colon := strings.IndexByte(key, ':')
		kind, id := key[:colon], key[colon+1:]
		state := whereState(it.path)
		if kind == "issue" && closedIDs[id] && it.fm["raft"] != "" {
			heldBy(id, it.fm["raft"])
		}
		if kind == "raft" && state != "done" && state != "retired" {
			for _, member := range auditIssueTokenRe.FindAllString(it.fm["issues"], -1) {
				if closedIDs[member] {
					heldBy(member, id)
				}
			}
		}
		if (state == "backlog" || state == "active") && !cli.IsClosed(it.fm) {
			for _, dep := range auditIssueTokenRe.FindAllString(it.fm["depends_on"], -1) {
				if closedIDs[dep] {
					add("error", "closed-dependency", it.path, fmt.Sprintf("%s depends on %s, which is closed (won't do): drop %s from %s's depends_on by pull request", id, dep, dep, id))
				}
			}
		}
	}

	for _, key := range keys {
		it := first[key]
		id, ok := strings.CutPrefix(key, "issue:")
		if !ok {
			continue
		}
		for _, fixed := range auditAnyIDTokenRe.FindAllString(it.fm["fixes"], -1) {
			_, hasIssue := first["issue:"+fixed]
			_, hasRaft := first["raft:"+fixed]
			if !hasIssue && !hasRaft {
				add("error", "unknown-fixes", it.path, fmt.Sprintf("%s fixes %s, which is no issue or raft: name what it fixes in fixes: (an id that exists)", id, fixed))
			}
		}
	}

	for _, key := range keys {
		it := first[key]
		id, ok := strings.CutPrefix(key, "issue:")
		if !ok {
			continue
		}
		if shippedVal, hasShipped := it.fm["shipped"]; hasShipped {
			if !IsRuled(it.fm, it.txt) {
				msg := fmt.Sprintf(`%s has shipped: %s: shipped: must be no (the only value read) and needs the keyed Ruled line; it is ignored`, id, shippedVal)
				if shippedVal == "no" {
					msg = fmt.Sprintf(`%s has shipped: no with no line Ruled (user, YYYY-MM-DD), shipped: no: "<the owner's words>" outside a code fence: the key is ignored; only the owner's ruling, quoted on that line, drops a defect from rework`, id)
				}
				add("error", "unhonoured-shipped", it.path, msg)
			}
		}
		if it.fm["type"] == "defect" {
			for _, fixed := range auditAnyIDTokenRe.FindAllString(it.fm["fixes"], -1) {
				if fixed == id || (fixed == it.fm["raft"] && it.fm["emergent"] != "true") {
					add("error", "self-fixes", it.path, fmt.Sprintf("%s fixes %s, which is itself or the raft that fixes it: fixes: names the earlier work the defect repairs (only an emergent defect fixes the open raft it was found in)", id, fixed))
				}
			}
		}
	}

	byNumber := make(map[int][]query.ScannedItem)
	seenIssue := make(map[string]bool)
	for _, f := range found {
		if sp, _ := guardutil.SpaceOf(f.ID); sp == "issue" && f.Kind == "issue" && !seenIssue[f.ID] {
			seenIssue[f.ID] = true
			if n, ok := guardutil.NumberOf(f.ID); ok {
				byNumber[n] = append(byNumber[n], f)
			}
		}
	}
	nums := make([]int, 0, len(byNumber))
	for n := range byNumber {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	for _, n := range nums {
		list := byNumber[n]
		if len(list) > 1 {
			sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
			names := make([]string, 0, len(list))
			for _, f := range list {
				names = append(names, f.ID)
			}
			add("warning", "shared-number", list[0].Path, "one number for "+strings.Join(names, ", "))
		}
	}

	named := make(map[string]bool)
	for _, f := range found {
		if f.Kind == "issue" {
			if _, fm, ok := readDoc(f.Path + "/" + f.ID + ".md"); ok && fm["raft"] != "" {
				named[fm["raft"]] = true
			}
		}
	}

	raftAt := make(map[string]string)
	raftPath := make(map[string]string)
	for _, f := range found {
		if f.Kind == "raft" {
			retiredOne := strings.Contains(f.Path, "/retired/")
			if retiredOne {
				raftAt[f.ID] = "retired"
			} else {
				raftAt[f.ID] = "live"
				raftPath[f.ID] = f.Path
			}
		}
	}

	for _, f := range found {
		if f.Kind != "issue" || strings.Contains(f.Path, "/done/") {
			continue
		}
		_, fm, ok := readDoc(f.Path + "/" + f.ID + ".md")
		if !ok {
			continue
		}
		r, hasRawRaft := fm["raft"]
		active := strings.Contains(f.Path, "/active/")
		stopMsg := fmt.Sprintf("give it back with zn stop %s", f.ID)
		if !active {
			fixMsg := fmt.Sprintf("clear it with zn unfold %s %s", r, f.ID)
			if r != "" && raftAt[r] == "retired" {
				add("error", "dead-raft", f.Path, fmt.Sprintf("%s's raft %s is retired: %s", f.ID, r, fixMsg))
			} else if r != "" && raftAt[r] == "" {
				add("error", "dead-raft", f.Path, fmt.Sprintf("%s's raft %s does not exist: %s", f.ID, r, fixMsg))
			}
		} else if hasRawRaft {
			rp := raftPath[r]
			rs := ""
			if rp != "" {
				if _, rfm, rok := readDoc(rp + "/" + r + ".md"); rok {
					rs = rfm["status"]
				}
			}
			if !RaftHolds(fm, rp, rs) {
				if r == "" {
					add("error", "raftless-active", f.Path, fmt.Sprintf("%s is in active/ with no raft: %s", f.ID, stopMsg))
				} else if raftAt[r] == "retired" {
					add("error", "dead-raft", f.Path, fmt.Sprintf("%s's raft %s is retired: %s", f.ID, r, stopMsg))
				} else if raftAt[r] == "" {
					add("error", "dead-raft", f.Path, fmt.Sprintf("%s's raft %s does not exist: %s", f.ID, r, stopMsg))
				} else {
					add("error", "stray-active", f.Path, fmt.Sprintf("%s is in active/, but its raft %s doesn't hold it (not an active raft whose claim it carries): %s", f.ID, r, stopMsg))
				}
			}
		}
	}

	for _, f := range found {
		retired := strings.Contains(f.Path, "/retired/")
		backlog := !retired && !strings.Contains(f.Path, "/active/") && !strings.Contains(f.Path, "/done/")
		_, fm, hasDoc := readDoc(f.Path + "/" + f.ID + ".md")
		if retired && f.Kind != "raft" {
			add("error", "retired-raft", f.Path, fmt.Sprintf("%s is in retired/: only a raft is retired", f.ID))
		} else if retired && hasDoc && fm["retired"] == "" {
			add("error", "retired-raft", f.Path, fmt.Sprintf("%s is in retired/ without retired: <keeper> (only recombine retires a raft)", f.ID))
		}
		if f.Kind == "raft" && backlog && !named[f.ID] && hasDoc {
			st := fm["status"]
			if st == "new" || strings.HasPrefix(st, "new-") || st == "prepared" || strings.HasPrefix(st, "prepared-") {
				add("warning", "orphan-raft", f.Path, fmt.Sprintf("%s is a raft with no member (given back, or emptied by unfold): retire it with zn recombine <a raft of its project and type> %s", f.ID, f.ID))
			}
		}
	}

	for _, f := range found {
		recRel := f.Path + "/provenance.md"
		if t.IsFile(recRel) {
			if raw, ok := t.ReadFile(recRel); ok {
				// Match audit.luau:582 (root == "."): display "./<path>/provenance.md" in provenance diagnostics.
				recPath := "./" + recRel
				for _, why := range ProvenanceProblems(recPath, string(raw)) {
					add("error", "provenance", f.Path, why)
				}
			}
		}
	}

	for _, r := range roots {
		outRel := r + "/" + outcomes.FileName
		if t.IsFile(outRel) {
			if raw, ok := t.ReadFile(outRel); ok {
				if _, oerr := outcomes.Parse(string(raw)); oerr != nil {
					add("error", "bad-outcomes", outRel, oerr.Error())
				}
			}
		}
	}

	problems = append(problems, leftoversTree(t, found, reg)...)

	liveFile := guardutil.CounterFile
	if t.IsFile(guardutil.CounterFile) {
		for _, legacy := range guardutil.LegacyCounters {
			if t.IsFile(legacy) {
				if raw, ok := t.ReadFile(legacy); ok {
					if _, parsed := guardutil.ParseCounter(string(raw)); parsed {
						add("error", "old-counter", legacy, fmt.Sprintf("parses as a counter; it must stay a tombstone (the counter is %s)", guardutil.CounterFile))
					}
				}
			}
		}
	} else {
		foundLegacy := ""
		for _, legacy := range guardutil.LegacyCounters {
			if t.IsFile(legacy) {
				if raw, ok := t.ReadFile(legacy); ok {
					if _, parsed := guardutil.ParseCounter(string(raw)); parsed {
						if foundLegacy == "" {
							foundLegacy = legacy
							liveFile = legacy
							if t.IsFile(projects.File) {
								add("warning", "counter-unmigrated", legacy, fmt.Sprintf("is still the counter: the first publish on an origin/main with %s moves it to %s", projects.File, guardutil.CounterFile))
							}
						} else {
							add("error", "old-counter", legacy, fmt.Sprintf("parses as a counter; it must stay a tombstone (the counter is %s)", foundLegacy))
						}
					}
				}
			}
		}
	}
	if !t.IsFile(liveFile) {
		add("error", "next-missing", guardutil.CounterFile, "no counter file: ids fall back to the next multiple of 10")
	} else {
		raw, okRead := t.ReadFile(liveFile)
		c, ok := guardutil.Counter{}, false
		if okRead {
			c, ok = guardutil.ParseCounter(string(raw))
		}
		if !ok {
			add("error", "next-malformed", liveFile, "expected `issue <n> <phrase>` and `raft <n> <phrase>`")
		} else {
			if high := guardutil.Highest("issue", used); high >= c.Issue {
				add("warning", "next-behind", liveFile, fmt.Sprintf("issue counter %d is not above %d, in use", c.Issue, high))
			}
			if high := guardutil.Highest("raft", used); high >= c.Raft {
				add("warning", "next-behind", liveFile, fmt.Sprintf("raft counter %d is not above %d, in use", c.Raft, high))
			}
		}
	}

	auditSplits(t, found, readDoc, add)
	auditMovedGuesses(t, found, add)

	sort.Slice(problems, func(i, j int) bool {
		if problems[i].Path != problems[j].Path {
			return problems[i].Path < problems[j].Path
		}
		return problems[i].Code < problems[j].Code
	})
	return problems
}

// RunTributaries validates every project root's tributaries.toml and every unit's tributary: line.
func RunTributaries(root string) []Problem {
	problems := make([]Problem, 0)
	add := func(path, msg string) {
		problems = append(problems, Problem{Level: "error", Code: "tributaries", Path: path, Message: msg})
	}
	reg, err := projects.Load(root)
	if err != nil {
		return problems
	}
	roots := reg.Roots()
	type itemInfo struct {
		path string
		top  string
		fm   map[string]string
	}
	first := make(map[string]itemInfo)
	for _, f := range query.ScanItems(root, reg) {
		key := f.Kind + ":" + f.ID
		if _, exists := first[key]; exists {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(f.Path), f.ID+".md")
		if guardutil.IsFile(abs) {
			if raw, rerr := os.ReadFile(abs); rerr == nil {
				top, _, _ := projects.RootOf(f.Path, roots)
				first[key] = itemInfo{path: f.Path, top: top, fm: Front(string(raw))}
			}
		}
	}
	keys := guardutil.SortedKeys(first)
	for _, base := range roots {
		file := base + "/" + query.TributariesFile
		absFile := filepath.Join(root, filepath.FromSlash(file))
		var list []query.Tributary
		if guardutil.IsFile(absFile) {
			raw, rerr := os.ReadFile(absFile)
			if rerr != nil {
				add(file, rerr.Error())
				continue
			}
			parsed, perr := query.ParseTributaries(string(raw))
			if perr != nil {
				add(file, perr.Error())
				continue
			}
			list = parsed
			for _, msg := range query.CheckTributaries(list) {
				add(file, msg)
			}
		}
		for _, key := range keys {
			it := first[key]
			colon := strings.IndexByte(key, ':')
			kind, id := key[:colon], key[colon+1:]
			if it.top != base || strings.Contains(it.path, "/retired/") {
				continue
			}
			isUnit := kind == "raft"
			if kind == "issue" && !cli.IsClosed(it.fm) {
				owner, hasOwner := first["raft:"+it.fm["raft"]]
				isUnit = !hasOwner || strings.Contains(owner.path, "/retired/")
			}
			if isUnit {
				if msg := query.CheckTributaryUnit(list, id, it.fm["tributary"]); msg != "" {
					add(it.path+"/"+id+".md", msg)
				}
			}
		}
	}
	sort.Slice(problems, func(i, j int) bool {
		if problems[i].Path != problems[j].Path {
			return problems[i].Path < problems[j].Path
		}
		return problems[i].Message < problems[j].Message
	})
	return problems
}

// RunPlans validates every project root's plans/*.toml against tributaries.toml, the plan TOML schema, and tracker IDs.
func RunPlans(root string) []Problem {
	problems := make([]Problem, 0)
	add := func(path, msg string) {
		problems = append(problems, Problem{Level: "error", Code: "plan", Path: path, Message: msg})
	}
	reg, err := projects.Load(root)
	if err != nil {
		return problems
	}
	roots := reg.Roots()
	trackerIDs := make(map[string]bool)
	for _, f := range query.ScanItems(root, reg) {
		if strings.Contains(f.Path, "/retired/") {
			continue
		}
		trackerIDs[f.ID] = true
	}
	for _, base := range roots {
		plansDir := filepath.Join(root, filepath.FromSlash(base), tributaryplan.PlansDir)
		entries, err := os.ReadDir(plansDir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			add(base+"/"+tributaryplan.PlansDir, err.Error())
			continue
		}
		defined := make(map[string]bool)
		tFile := base + "/" + query.TributariesFile
		if raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(tFile))); rerr == nil {
			if list, perr := query.ParseTributaries(string(raw)); perr == nil {
				for _, tr := range list {
					defined[tr.Name] = true
				}
			}
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".toml") {
				continue
			}
			relPath := base + "/" + tributaryplan.PlansDir + "/" + ent.Name()
			_, trib, ok := tributaryplan.ParsePlanPath(relPath, roots)
			if !ok {
				add(relPath, "invalid plan filename (expected <tributary>.toml with lowercase hyphenated non-reserved name)")
				continue
			}
			if !defined[trib] {
				add(relPath, fmt.Sprintf("tributary %s is not defined in %s", trib, query.TributariesFile))
			}
			raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(relPath)))
			if rerr != nil {
				add(relPath, rerr.Error())
				continue
			}
			parsed, perr := tributaryplan.Parse(string(raw))
			if perr != nil {
				add(relPath, perr.Error())
				continue
			}
			for _, id := range parsed.Order {
				if !trackerIDs[id] {
					add(relPath, fmt.Sprintf("id %s does not exist in the tracker", id))
				}
			}
		}
	}
	sort.Slice(problems, func(i, j int) bool {
		if problems[i].Path != problems[j].Path {
			return problems[i].Path < problems[j].Path
		}
		return problems[i].Message < problems[j].Message
	})
	return problems
}

// Membership says where each raft of ids and the issues whose raft: line names it disagree, in order: the rule ./zn ready holds a raft to.
func Membership(root string, ids []string) ([]string, error) {
	return MembershipTree(diskTree(context.Background(), root, nil), ids)
}

// MembershipTree checks raft membership consistency over an abstract read-only Tree.
func MembershipTree(t Tree, ids []string) ([]string, error) {
	root := t.Root
	if root == "" {
		root = "."
	}
	regRaw, ok := t.ReadFile(projects.File)
	if !ok {
		return nil, fmt.Errorf("no %s in %s: the tracker refuses to guess the project roots", projects.File, root)
	}
	reg, err := projects.Parse(string(regRaw))
	if err != nil {
		return nil, err
	}
	listed, members := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, id := range ids {
		listed[id], members[id] = map[string]bool{}, map[string]bool{}
	}
	for _, f := range scanItemsTree(t, reg) {
		raw, ok := t.ReadFile(f.Path + "/" + f.ID + ".md")
		if !ok {
			continue
		}
		front := Front(string(raw))
		if f.Kind == "raft" && listed[f.ID] != nil {
			for _, id := range memberWordRe.FindAllString(front["issues"], -1) {
				listed[f.ID][id] = true
			}
		} else if f.Kind == "issue" && members[front["raft"]] != nil {
			members[front["raft"]][f.ID] = true
		}
	}
	out := make([]string, 0)
	for raft := range listed {
		for id := range listed[raft] {
			if !members[raft][id] {
				out = append(out, fmt.Sprintf("raft %[1]s lists %[2]s, whose raft: line does not name %[1]s", raft, id))
			}
		}
		for id := range members[raft] {
			if !listed[raft][id] {
				out = append(out, fmt.Sprintf("%s's raft: line names %s, which does not list it", id, raft))
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// Format formats one audit problem line.
func Format(p Problem) string {
	return fmt.Sprintf("%s %s %s: %s", p.Level, p.Code, p.Path, p.Message)
}

// CountErrors returns the number of error-level problems in problems.
func CountErrors(problems []Problem) int {
	n := 0
	for _, p := range problems {
		if p.Level == "error" {
			n++
		}
	}
	return n
}

// Run executes the `./zn audit` command and returns its exit code (0 clean, 1 on errors).
func Run(ctx context.Context, _ []string, _ map[string][]string, opts query.Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	problems := RunAudit(ctx, dir, opts.Env)
	problems = append(problems, RunTributaries(dir)...)
	problems = append(problems, RunPlans(dir)...)
	problems = append(problems, RunConflicts(ctx, dir, opts.Env)...)
	absPaths := cli.EnvLookup(opts.Env, "ZN_ABSOLUTE_PATHS") == "1"
	tp := opts.TermProfile()
	for i := range problems {
		p := problems[i]
		if absPaths {
			p.Path = cli.CallerPath(dir, opts.Env, p.Path)
		}
		if tp.Layout {
			badge := tp.Amber("WARN")
			if p.Level == "error" {
				badge = tp.BrightRed("ERROR")
			}
			absPath := p.Path
			if !filepath.IsAbs(absPath) {
				absPath = filepath.Join(dir, filepath.FromSlash(p.Path))
			}
			fmt.Fprintf(stdout, "%s  %s  %s: %s\n", badge, tp.Dim(p.Code), tp.Hyperlink(termstyle.FileURL(absPath), p.Path), p.Message)
			continue
		}
		fmt.Fprintln(stdout, Format(p))
	}
	errs := CountErrors(problems)
	warns := len(problems) - errs
	if tp.Layout {
		errTxt := fmt.Sprintf("%d errors", errs)
		if errs > 0 {
			errTxt = tp.BrightRed(errTxt)
		} else {
			errTxt = tp.Green(errTxt)
		}
		warnTxt := fmt.Sprintf("%d warnings", warns)
		if warns > 0 {
			warnTxt = tp.Amber(warnTxt)
		} else {
			warnTxt = tp.Dim(warnTxt)
		}
		okBar := tp.Bar(1, 1, 8)
		if errs > 0 {
			okBar = tp.Bar(0, 1, 8)
		}
		fmt.Fprintf(stdout, "%s %s, %s  %s\n", tp.Bold("audit:"), errTxt, warnTxt, okBar)
	} else {
		fmt.Fprintf(stdout, "audit: %d errors, %d warnings\n", errs, warns)
	}
	if errs > 0 {
		return 1
	}
	return 0
}
