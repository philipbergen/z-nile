// Package busy implements the native Go handler for `./zn busy [<path>...]`.
package busy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/skills"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/termstyle"
)

type freezeSpec struct {
	item     string
	mark     string
	roots    map[string]string
	stacked  map[string]bool
	approved map[string]bool
	paths    []string
	pinned   func(ctx context.Context, dir string, env []string) string
	history  bool
}

var (
	revNumRe        = regexp.MustCompile(`^review-(\d+)\.md$`)
	moveCommitRe    = regexp.MustCompile(`\nMove commit: ([0-9a-fA-F]+)`)
	logSHASubjRe    = regexp.MustCompile(`^([0-9a-fA-F]+) (.*)$`)
	ownRaftBranchRe = regexp.MustCompile(`^(R\d{4})-`)
	activeRaftRe    = regexp.MustCompile(`(?:^|/)rafts/active/(R\d{4})/`)
	activeRaftDocRe = regexp.MustCompile(`^(.*/rafts/active/R\d{4}|rafts/active/R\d{4})/`)
	issuesFieldRe   = regexp.MustCompile(`\nissues:[ \t]*\[([^\]]*)\]`)
	wsStripRe       = regexp.MustCompile(`\s+`)
)

func c0120Move(ctx context.Context, dir string, env []string) string {
	out, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "--show-toplevel")
	if err != nil || code != 0 {
		return ""
	}
	top := strings.TrimSpace(out)
	best := -1
	pinned := ""
	dirs := []string{
		".trackers/z-nile/issues/c0120",
		".trackers/z-nile/issues/active/c0120",
		".trackers/z-nile/issues/done/c0120",
		"z-nile/.tracker/issues/c0120",
		"z-nile/.tracker/issues/active/c0120",
		"z-nile/.tracker/issues/done/c0120",
	}
	for _, d := range dirs {
		p := filepath.Join(top, filepath.FromSlash(d))
		if !guardutil.IsDir(p) {
			continue
		}
		entries, rerr := os.ReadDir(p)
		if rerr != nil {
			continue
		}
		for _, e := range entries {
			m := revNumRe.FindStringSubmatch(e.Name())
			if m == nil {
				continue
			}
			n, nerr := strconv.Atoi(m[1])
			if nerr != nil || n <= best {
				continue
			}
			raw, ferr := os.ReadFile(filepath.Join(p, e.Name()))
			if ferr != nil {
				continue
			}
			txt := string(raw)
			if strings.Contains(txt, "\nVerdict: approve") {
				if sm := moveCommitRe.FindStringSubmatch(txt); sm != nil {
					best = n
					pinned = sm[1]
				}
			}
		}
	}
	return pinned
}

func c0115Move(ctx context.Context, dir string, env []string) string {
	out, _, code, err := cli.GitRun(ctx, dir, env, "log", "--format=%H %s", "refs/remotes/origin/main..refs/remotes/origin/impl-c0115", "--")
	if err != nil || code != 0 {
		return ""
	}
	found := make([]string, 0)
	for _, line := range strings.Split(out, "\n") {
		if m := logSHASubjRe.FindStringSubmatch(line); m != nil {
			if strings.HasPrefix(m[2], "c0115: move the skills") {
				found = append(found, m[1])
			}
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return ""
}

func allFreezes() []freezeSpec {
	return []freezeSpec{
		{
			item:  "c0120",
			mark:  "tracker/rafts/done/R0001/check.sh",
			roots: map[string]string{"prep-c0120": "stacked on its prep"},
			stacked: map[string]bool{
				"prep-c0115": true,
				"prep-c0116": true,
				"prep-c0117": true,
				"prep-c0118": true,
			},
			approved: map[string]bool{
				"proto-linux-jail":      true,
				"proto-r0260":           true,
				"prep-guard-follow-ups": true,
				"proto-c0117":           true,
				"proto-c0118":           true,
				"prep-c0121":            true,
				"proto-c0121":           true,
				"impl-c0120":            true,
			},
			paths:   []string{"tracker", "src", "tests", "pickman", ".trackers/pickman"},
			pinned:  c0120Move,
			history: true,
		},
		{
			item:  "c0115",
			mark:  skills.MoveMark(),
			roots: map[string]string{"prep-c0115": "stacked on its prep", "impl-c0115": "stacked on its implementation"},
			stacked: map[string]bool{
				"prep-c0116": true,
				"prep-c0117": true,
				"prep-c0118": true,
				"prep-c0121": true,
				"impl-c0116": true,
				"impl-c0117": true,
				"impl-c0118": true,
				"impl-c0121": true,
			},
			approved: map[string]bool{
				"proto-c0116": true,
				"proto-c0117": true,
				"proto-c0118": true,
				"proto-c0121": true,
			},
			paths:   []string{".claude/skills", "z-nile/skills", "pickman/skills"},
			pinned:  c0115Move,
			history: false,
		},
	}
}

func ignoredBy(ctx context.Context, dir string, env []string, fr freezeSpec, ref string) string {
	name := ref
	if s, ok := strings.CutPrefix(ref, "refs/remotes/origin/"); ok {
		name = s
	} else if s, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
		name = s
	}
	if fr.approved[name] {
		return "approved by name"
	}
	if why, ok := fr.roots[name]; ok {
		return why
	}
	if fr.stacked[name] {
		return "stacked on its prep"
	}
	if fr.pinned != nil {
		if pinned := fr.pinned(ctx, dir, env); pinned != "" {
			if _, _, code, err := cli.GitRun(ctx, dir, env, "merge-base", "--is-ancestor", pinned, ref); err == nil && code == 0 {
				return "holds its move"
			}
		}
	}
	if !fr.history {
		return ""
	}
	for _, root := range guardutil.SortedKeys(fr.roots) {
		remote := "refs/remotes/origin/" + root
		if _, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "--verify", "-q", remote); err == nil && code == 0 {
			mbOut, _, mbCode, mbErr := cli.GitRun(ctx, dir, env, "merge-base", ref, remote)
			base := ""
			if mbErr == nil && mbCode == 0 {
				base = strings.TrimSpace(mbOut)
			}
			if base != "" {
				if _, _, ancCode, ancErr := cli.GitRun(ctx, dir, env, "merge-base", "--is-ancestor", base, "refs/remotes/origin/main"); ancErr != nil || ancCode != 0 {
					return fr.roots[root]
				}
			}
		}
	}
	return ""
}

func allInside(pos, inside []string) bool {
	for _, p := range pos {
		n := strings.TrimPrefix(p, "./")
		n = strings.TrimRight(n, "/")
		if n == ".." || strings.Contains("/"+n+"/", "/../") {
			return false
		}
		ok := false
		for _, top := range inside {
			if n == top || strings.HasPrefix(n, top+"/") {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func freezesOn(ctx context.Context, dir string, env []string, pos []string) []freezeSpec {
	if len(pos) == 0 {
		return nil
	}
	on := make([]freezeSpec, 0)
	for _, fr := range allFreezes() {
		if allInside(pos, fr.paths) {
			if _, _, code, err := cli.GitRun(ctx, dir, env, "cat-file", "-e", "refs/remotes/origin/main:"+fr.mark); err == nil && code == 0 {
				on = append(on, fr)
			}
		}
	}
	return on
}

func frozenOut(ctx context.Context, dir string, env []string, freezes []freezeSpec, ref string) (string, string) {
	for _, fr := range freezes {
		if why := ignoredBy(ctx, dir, env, fr, ref); why != "" {
			return fr.item, why
		}
	}
	return "", ""
}

func originTree(ctx context.Context, dir string, env []string) ([]string, bool) {
	lsOut, _, lsCode, lsErr := cli.GitRun(ctx, dir, env, "ls-tree", "--name-only", "origin/main", "--", projects.File)
	if lsErr != nil || lsCode != 0 || strings.TrimSpace(lsOut) == "" {
		return nil, false
	}
	showOut, _, showCode, showErr := cli.GitRun(ctx, dir, env, "show", "origin/main:"+projects.File)
	if showErr != nil || showCode != 0 {
		return nil, false
	}
	reg, err := projects.Parse(showOut)
	if err != nil {
		return nil, false
	}
	args := []string{"ls-tree", "-r", "--name-only", "--full-tree", "origin/main", "--"}
	for _, r := range reg.Roots() {
		args = append(args, r+"/")
	}
	out, _, code, err := cli.GitRun(ctx, dir, env, args...)
	if err != nil || code != 0 {
		return nil, false
	}
	return strings.Split(out, "\n"), true
}

func guardedPaths(dir string) ([]string, error) {
	reg, err := projects.Load(dir)
	if err != nil {
		return nil, err
	}
	out := reg.AcceptanceRoots()
	out = append(out, reg.Roots()...)
	return out, nil
}

func shortRef(ref string) string {
	if s, ok := strings.CutPrefix(ref, "refs/remotes/"); ok {
		return s
	}
	if s, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
		return s
	}
	return ref
}

func busyRefNames(ctx context.Context, dir string, env []string, current string, within []string) ([]string, error) {
	refsOut, stderr, code, err := cli.GitRun(ctx, dir, env, "for-each-ref", "--format=%(refname)", "refs/remotes/origin", "refs/heads")
	if err != nil || code != 0 {
		return nil, fmt.Errorf("git for-each-ref failed: %s", strings.TrimSpace(stderr))
	}
	out := make([]string, 0)
	for _, ref := range strings.Split(refsOut, "\n") {
		if ref == "" {
			continue
		}
		if ref == "refs/remotes/origin/main" ||
			ref == "refs/remotes/origin/HEAD" ||
			ref == "refs/heads/main" ||
			ref == "refs/heads/"+current ||
			ref == "refs/remotes/origin/"+current {
			continue
		}
		args := []string{"diff", "--name-only", "origin/main..." + ref, "--"}
		args = append(args, within...)
		dOut, _, dCode, dErr := cli.GitRun(ctx, dir, env, args...)
		if dErr != nil || dCode != 0 || strings.TrimSpace(dOut) != "" {
			out = append(out, ref)
		}
	}
	return out, nil
}

// BusyRefs gives the branches, but main and current, that change one of within since they left origin/main, by the names people write.
// With no within it is every project root and every project's promoted specs: what a compaction renumbers.
func BusyRefs(ctx context.Context, dir string, env []string, current string, within []string) ([]string, error) {
	if within == nil {
		var err error
		if within, err = guardedPaths(dir); err != nil {
			return nil, err
		}
	}
	names, err := busyRefNames(ctx, dir, env, current, within)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, shortRef(name))
	}
	return out, nil
}

func dirtyWorktrees(ctx context.Context, dir string, env []string, self string, paths []string) ([]string, error) {
	listOut, stderr, code, err := cli.GitRun(ctx, dir, env, "worktree", "list", "--porcelain")
	if err != nil || code != 0 {
		return nil, fmt.Errorf("git worktree list failed: %s", strings.TrimSpace(stderr))
	}
	out := make([]string, 0)
	for _, line := range strings.Split(listOut, "\n") {
		wtPath, ok := strings.CutPrefix(line, "worktree ")
		if !ok || wtPath == "" || wtPath == self {
			continue
		}
		args := []string{"--no-optional-locks", "-C", wtPath, "status", "--porcelain", "--"}
		args = append(args, paths...)
		rOut, _, rCode, rErr := cli.GitRun(ctx, dir, env, args...)
		if rErr == nil && rCode == 0 && strings.TrimSpace(rOut) != "" {
			out = append(out, wtPath)
		}
	}
	return out, nil
}

// Run executes `./zn busy [<path>...]` and returns 0 when clear, 1 when anything holds the paths or on error.
func Run(ctx context.Context, pos []string, _ map[string][]string, opts query.Options) int {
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
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	fail := func(msg string) int {
		fmt.Fprintln(stderr, msg)
		return 1
	}

	curOut, _, _, _ := cli.GitRun(ctx, dir, opts.Env, "branch", "--show-current")
	current := strings.TrimSpace(curOut)
	own := ""
	if m := ownRaftBranchRe.FindStringSubmatch(current); m != nil {
		own = m[1]
	}

	paths := pos
	if len(paths) == 0 {
		var err error
		paths, err = guardedPaths(dir)
		if err != nil {
			return fail("tracker busy: " + err.Error())
		}
	}

	tree, ok := originTree(ctx, dir, opts.Env)
	if !ok {
		return fail("busy: cannot read origin/main (git fetch origin main)")
	}

	p := opts.TermProfile()
	if p.Layout {
		fmt.Fprintf(stdout, "%s %s\n", p.Accent("busy"), p.Dim("checking "+strings.Join(paths, ", ")))
		fmt.Fprintln(stdout, p.Rule(p.Width))
	}
	freezes := freezesOn(ctx, dir, opts.Env, pos)
	found := 0
	seen := make(map[string]bool)
	for _, ep := range tree {
		m := activeRaftRe.FindStringSubmatch(ep)
		if m == nil {
			continue
		}
		r := m[1]
		if r == own || seen[r] {
			continue
		}
		seen[r] = true
		docPrefix := ""
		if dm := activeRaftDocRe.FindStringSubmatch(ep); dm != nil {
			docPrefix = dm[1]
		}
		txt, _, _, _ := cli.GitRun(ctx, dir, opts.Env, "show", fmt.Sprintf("refs/remotes/origin/main:%s/%s.md", docPrefix, r))
		inner := ""
		if im := issuesFieldRe.FindStringSubmatch(txt); im != nil {
			inner = wsStripRe.ReplaceAllString(im[1], "")
		}
		members := "," + inner + ","
		ownOf := ""
		for _, fr := range freezes {
			if strings.Contains(members, ","+fr.item+",") {
				ownOf = fr.item
				break
			}
		}
		if ownOf != "" {
			fmt.Fprintf(stderr, "ignored for %s's freeze: raft %s (%s's own)\n", ownOf, r, ownOf)
		} else {
			if p.Layout {
				fmt.Fprintf(stdout, "%s  raft %s is active\n", p.StateStyle("ACTIVE"), p.Bold(r))
			} else {
				fmt.Fprintf(stdout, "raft %s is active\n", r)
			}
			found++
		}
	}

	refs, err := busyRefNames(ctx, dir, opts.Env, current, paths)
	if err != nil {
		return fail("tracker busy: " + err.Error())
	}
	for _, ref := range refs {
		short := shortRef(ref)
		item, why := frozenOut(ctx, dir, opts.Env, freezes, ref)
		if item != "" {
			fmt.Fprintf(stderr, "ignored for %s's freeze: %s (%s)\n", item, short, why)
		} else {
			if p.Layout {
				fmt.Fprintf(stdout, "%s  branch %s %s\n", p.Amber("BRANCH"), p.Bold(short), p.Dim("changes "+strings.Join(paths, ", ")))
			} else {
				fmt.Fprintf(stdout, "branch %s changes %s\n", short, strings.Join(paths, ", "))
			}
			found++
		}
	}

	here, err := cli.PhysicalDir(dir)
	if err != nil {
		here = dir
	}
	wts, err := dirtyWorktrees(ctx, dir, opts.Env, here, paths)
	if err != nil {
		return fail("tracker busy: " + err.Error())
	}
	for _, wt := range wts {
		onOut, _, _, _ := cli.GitRun(ctx, dir, opts.Env, "-C", wt, "branch", "--show-current")
		on := strings.TrimSpace(onOut)
		item, why := "", ""
		if on != "" {
			item, why = frozenOut(ctx, dir, opts.Env, freezes, "refs/heads/"+on)
		}
		if item != "" {
			fmt.Fprintf(stderr, "ignored for %s's freeze: worktree %s on %s (%s)\n", item, wt, on, why)
		} else {
			if p.Layout {
				fmt.Fprintf(stdout, "%s  worktree %s %s\n", p.Teal("WORKTREE"), p.Hyperlink(termstyle.FileURL(wt), wt), p.Dim("uncommitted changes under "+strings.Join(paths, ", ")))
			} else {
				fmt.Fprintf(stdout, "worktree %s has uncommitted changes under %s\n", wt, strings.Join(paths, ", "))
			}
			found++
		}
	}

	if p.Layout {
		if found > 0 {
			plural := "blockers"
			if found == 1 {
				plural = "blocker"
			}
			fmt.Fprintf(stdout, "%s %s\n", p.Bold("busy:"), p.Amber(fmt.Sprintf("%d %s", found, plural)))
		} else {
			fmt.Fprintln(stdout, p.Green("clean"))
		}
	}
	if found > 0 {
		return 1
	}
	return 0
}
