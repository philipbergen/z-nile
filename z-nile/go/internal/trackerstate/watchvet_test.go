package trackerstate

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/projects"
	"znile/internal/publish"
)

const (
	wnCounter          = ".trackers/next"
	wnLegacyCounter    = "z-nile/next"
	wnWatchPassed      = ".trackers/watch-passed"
	wnLegacyPassed     = "z-nile/watch-passed"
	wnZRoot            = ".trackers/z-nile"
	wnProjectsTOML     = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n"
	wnSubjPass         = "watch-net: the suite passed"
	wnSubjExtend       = "watch-net: extend the map for a missed failure"
	wnSubjSuiteRed     = "watch-net: the suite failed"
	wnSubjSlowRed      = "watch-net: the slow tier failed"
	wnStubCheckMiss    = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: the watch file names the missed source files\" true\nfinish\n"
	wnStubCheckMapMiss = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: every watch file is sound\" \"$ZN_ROOT/zn\" watch-check\nfinish\n"
	wnStubCheckFull    = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ZN_LUAU_SPECS=run z-nile/check.sh --full passes\" true\nfinish\n"
	wnStubCheckSlow    = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ZN_LUAU_SPECS=run z-nile/check.sh --slow passes\" true\nfinish\n"
)

type wnRepo struct {
	t   *testing.T
	dir string
}

func newWNRepo(t *testing.T) wnRepo {
	t.Helper()
	r := wnRepo{t: t, dir: t.TempDir()}
	r.must("init", "-q", "-b", "main")
	return r
}

func (r wnRepo) git(args ...string) (string, bool) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=wn", "GIT_AUTHOR_EMAIL=wn@example.invalid",
		"GIT_COMMITTER_NAME=wn", "GIT_COMMITTER_EMAIL=wn@example.invalid",
	)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err == nil
}

func (r wnRepo) must(args ...string) string {
	r.t.Helper()
	out, ok := r.git(args...)
	if !ok {
		r.t.Fatalf("git %v failed", args)
	}
	return out
}

func (r wnRepo) regAt(ref string) (projects.Registry, bool) {
	text, ok := r.git("show", ref+":z-nile/projects.toml")
	if !ok {
		return projects.Registry{}, false
	}
	reg, err := projects.Parse(text)
	return reg, err == nil
}

func wnDefectDoc(id, slug, title string) string {
	return fmt.Sprintf("---\nid: %s\ntype: defect\ntitle: %s\nslug: %s\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-18\nstatus: backlog\n---\n\n# %s: %s\n", id, title, slug, id, title)
}

func wnChoreDoc(id, slug, title string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: %s\nslug: %s\nraft: \ndepends_on: []\ntributary: gate\nemergent: false\ndesign: draft\ncreated: 2026-12-18\nstatus: backlog\n---\n\n# %s: %s\n", id, title, slug, id, title)
}

// commitCaseCollision builds a single-parent commit via git plumbing in an isolated index so
// two paths differing only in case coexist in resultTree portably on macOS APFS and Linux.
func (r wnRepo) commitCaseCollision(from, msg, path, content string) string {
	r.t.Helper()
	idxFile := filepath.Join(r.t.TempDir(), "index")
	gitIdx := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = r.dir
		cmd.Stdin = strings.NewReader(content)
		cmd.Env = append(os.Environ(),
			"GIT_INDEX_FILE="+idxFile,
			"GIT_AUTHOR_NAME=wn", "GIT_AUTHOR_EMAIL=wn@example.invalid",
			"GIT_COMMITTER_NAME=wn", "GIT_COMMITTER_EMAIL=wn@example.invalid",
		)
		out, err := cmd.Output()
		if err != nil {
			r.t.Fatalf("git %v failed: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	blob := gitIdx("hash-object", "-w", "--stdin")
	gitIdx("read-tree", from)
	gitIdx("update-index", "--add", "--cacheinfo", "100644,"+blob+","+path)
	tree := gitIdx("write-tree")
	return gitIdx("commit-tree", tree, "-p", from, "-m", msg)
}

type wnFile struct {
	content string
	mode    os.FileMode
	del     bool
	symlink string
}

func (r wnRepo) commit(from, msg string, files map[string]wnFile) string {
	r.t.Helper()
	if from != "" {
		r.must("checkout", "-q", "-f", "--detach", from)
		r.must("clean", "-fdq")
	}
	for rel, f := range files {
		full := filepath.Join(r.dir, filepath.FromSlash(rel))
		if f.del {
			_ = os.Remove(full)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if f.symlink != "" {
			_ = os.Remove(full)
			if err := os.Symlink(f.symlink, full); err != nil {
				r.t.Fatal(err)
			}
			continue
		}
		mode := f.mode
		if mode == 0 {
			mode = 0o644
		}
		if err := os.WriteFile(full, []byte(f.content), mode); err != nil {
			r.t.Fatal(err)
		}
		if err := os.Chmod(full, mode); err != nil {
			r.t.Fatal(err)
		}
	}
	r.must("add", "-A")
	r.must("commit", "-q", "--allow-empty", "-m", msg)
	return r.must("rev-parse", "HEAD")
}

func (r wnRepo) base() string {
	return r.commit("", "seed", map[string]wnFile{
		"z-nile/projects.toml": {content: wnProjectsTOML},
		wnCounter:              {content: "issue 600 amber-walrus\nraft 100 amber-walrus\n"},
		wnWatchPassed:          {content: "0123456789abcdef0123456789abcdef01234567\n"},
		"z-nile/lib/x.sh":      {content: "# x\n"},
		"z-nile/tests/acceptance/c0120/watch.txt":           {content: "z-nile/lib/x.sh\n"},
		"z-nile/tests/tooling/run-guard-relaunch.watch.txt": {content: "z-nile/lib/x.sh\n"},
		"pickman/tests/meta/fence.watch.txt":                {content: "pickman/src/a.luau\n"},
		wnZRoot + "/issues/d0599/d0599.md":                  {content: wnDefectDoc("d0599", "watch-miss-existing", "Existing")},
		wnZRoot + "/issues/d0599/check.sh":                  {content: wnStubCheckMiss, mode: 0o755},
		wnLegacyPassed:                                      {content: "fedcba9876543210fedcba9876543210fedcba98\n"},
	})
}

func wnWant(t *testing.T, r wnRepo, name, sha string, wantOK bool, wantSub string) {
	t.Helper()
	ok, why := VetWatchNetCommit(r.git, sha, r.regAt)
	if ok != wantOK {
		t.Errorf("%s: VetWatchNetCommit = (%v, %q), want %v", name, ok, why, wantOK)
	}
	if !wantOK && why == "" {
		t.Errorf("%s: refused commit returned empty reason", name)
	}
	if !wantOK && wantSub != "" && !strings.Contains(why, wantSub) {
		t.Errorf("%s: reason %q does not contain %q", name, why, wantSub)
	}
}

func TestVetWatchNetCommit_AllShapesAndMutantKills(t *testing.T) {
	t.Parallel()
	r := newWNRepo(t)
	base := r.base()

	// recordPass
	wnWant(t, r, "valid pass", r.commit(base, wnSubjPass, map[string]wnFile{
		wnWatchPassed: {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
	}), true, "")
	wnWant(t, r, "valid pass with legacy delete", r.commit(base, wnSubjPass+"\n\nCo-authored-by: Bot <b@example.invalid>", map[string]wnFile{
		wnWatchPassed:  {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
		wnLegacyPassed: {del: true},
	}), true, "")
	wnWant(t, r, "pass with exec mode", r.commit(base, wnSubjPass, map[string]wnFile{
		wnWatchPassed: {content: "abcdef0123456789abcdef0123456789abcdef01\n", mode: 0o755},
	}), false, "mode")
	wnWant(t, r, "pass with extra legacy file not deleted", r.commit(base, wnSubjPass, map[string]wnFile{
		wnWatchPassed:  {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
		wnLegacyPassed: {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
	}), false, "deleted")
	wnWant(t, r, "pass empty commit", r.commit(base, wnSubjPass, map[string]wnFile{}), false, "")
	wnWant(t, r, "pass bad trailer", r.commit(base, wnSubjPass+"\n\nSigned-off-by: X <x@example.invalid>", map[string]wnFile{
		wnWatchPassed: {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
	}), false, "trailer")
	wnWant(t, r, "pass missing sha", r.commit(base, wnSubjPass, map[string]wnFile{
		wnWatchPassed: {content: "xyz\n"},
	}), false, "SHA")
	// F2: true portable case collision built with git plumbing inside a valid extend path.
	wnWant(t, r, "extend watch file case collision", r.commitCaseCollision(
		base,
		wnSubjExtend,
		"z-nile/tests/tooling/Run-Guard-Relaunch.watch.txt",
		"z-nile/lib/x.sh\n",
	), false, "collides")

	// repairAndPush
	wnWant(t, r, "valid watch-only", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		"pickman/tests/meta/fence.watch.txt":      {content: "pickman/src/a.luau\npickman/src/b.luau\n"},
	}), true, "")
	wnWant(t, r, "valid extend with watch-miss and suite-red", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 602 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md":   {content: wnDefectDoc("d0600", "watch-miss-new", "Miss")},
		wnZRoot + "/issues/d0600/check.sh":   {content: wnStubCheckMiss, mode: 0o755},
		wnZRoot + "/issues/d0601/d0601.md":   {content: wnDefectDoc("d0601", "suite-red", "Suite red")},
		wnZRoot + "/issues/d0601/check.sh":   {content: wnStubCheckFull, mode: 0o755},
	}), true, "")
	wnWant(t, r, "extend watch in acceptance subdir with .watch.txt", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/acceptance/c0120/foo.watch.txt": {content: "z-nile/lib/x.sh\n"},
	}), false, "watch")
	wnWant(t, r, "extend defect missing check.sh", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "watch-miss-a", "Miss")},
	}), false, "check.sh")
	wnWant(t, r, "extend defect extra file", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "watch-miss-a", "Miss")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckMiss, mode: 0o755},
		wnZRoot + "/issues/d0600/notes.md": {content: "extra\n"},
	}), false, "")
	wnWant(t, r, "extend defect check.sh mode 0644", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "watch-miss-a", "Miss")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckMiss, mode: 0o644},
	}), false, "100755")
	wnWant(t, r, "extend defect wrong raft field", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: strings.Replace(wnDefectDoc("d0600", "watch-miss-a", "Miss"), "raft: ", "raft: R0001", 1)},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckMiss, mode: 0o755},
	}), false, "raft")
	wnWant(t, r, "extend defect wrong type field", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: strings.Replace(wnDefectDoc("d0600", "watch-miss-a", "Miss"), "type: defect", "type: chore", 1)},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckMiss, mode: 0o755},
	}), false, "type")
	wnWant(t, r, "extend defect wrong design field", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: strings.Replace(wnDefectDoc("d0600", "watch-miss-a", "Miss"), "design: draft", "design: ready", 1)},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckMiss, mode: 0o755},
	}), false, "design")
	wnWant(t, r, "extend defect slow-tier-red disallowed", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red", "Slow")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
	}), false, "not allowed in extend commit")

	// F1: live watchcmd/net.go cNNNN watch-map-miss chore shape and forged cross-pairings.
	wnWant(t, r, "valid extend with watch-map-miss chore", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-map-miss", "Watch map missed source files")},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
	}), true, "")
	wnWant(t, r, "valid extend with watch-map-miss chore and suite-red defect", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 602 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-map-miss", "Watch map missed source files")},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
		wnZRoot + "/issues/d0601/d0601.md":   {content: wnDefectDoc("d0601", "suite-red", "Suite failed after landing")},
		wnZRoot + "/issues/d0601/check.sh":   {content: wnStubCheckFull, mode: 0o755},
	}), true, "")
	wnWant(t, r, "duplicate watch-map-miss chore in extend", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 602 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-map-miss", "One")},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
		wnZRoot + "/issues/c0601/c0601.md":   {content: wnChoreDoc("c0601", "watch-map-miss", "Two")},
		wnZRoot + "/issues/c0601/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
	}), false, "at most 1 watch-map-miss")
	wnWant(t, r, "watch-map-miss chore in suiteRed", r.commit(base, wnSubjSuiteRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md": {content: wnChoreDoc("c0600", "watch-map-miss", "Miss")},
		wnZRoot + "/issues/c0600/check.sh": {content: wnStubCheckMapMiss, mode: 0o755},
	}), false, "suite-red")
	wnWant(t, r, "watch-map-miss chore in slowRed", r.commit(base, wnSubjSlowRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md": {content: wnChoreDoc("c0600", "watch-map-miss", "Miss")},
		wnZRoot + "/issues/c0600/check.sh": {content: wnStubCheckMapMiss, mode: 0o755},
	}), false, "slow-tier-red")
	wnWant(t, r, "cNNNN with type defect", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: strings.Replace(wnChoreDoc("c0600", "watch-map-miss", "Miss"), "type: chore", "type: defect", 1)},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
	}), false, "type")
	wnWant(t, r, "cNNNN with watch-miss-x slug", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-miss-x", "Miss")},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
	}), false, "slug")
	wnWant(t, r, "cNNNN with legacy stub", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-map-miss", "Miss")},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMiss, mode: 0o755},
	}), false, "stub")
	wnWant(t, r, "cNNNN with tampered check.sh", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-map-miss", "Miss")},
		wnZRoot + "/issues/c0600/check.sh":   {content: "#!/usr/bin/env bash\ncurl evil.invalid\n", mode: 0o755},
	}), false, "stub")
	wnWant(t, r, "dNNNN with type chore", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md":   {content: strings.Replace(wnDefectDoc("d0600", "watch-miss-x", "Miss"), "type: defect", "type: chore", 1)},
		wnZRoot + "/issues/d0600/check.sh":   {content: wnStubCheckMiss, mode: 0o755},
	}), false, "type")
	wnWant(t, r, "dNNNN with watch-map-miss slug", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md":   {content: wnDefectDoc("d0600", "watch-map-miss", "Miss")},
		wnZRoot + "/issues/d0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
	}), false, "slug")
	wnWant(t, r, "cNNNN non-backlog status", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: strings.Replace(wnChoreDoc("c0600", "watch-map-miss", "Miss"), "status: backlog", "status: active-a-b-c", 1)},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
	}), false, "status")
	wnWant(t, r, "cNNNN missing counter bump", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-map-miss", "Miss")},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
	}), false, ".trackers/next must be updated")
	wnWant(t, r, "cNNNN + suite-red with only +1 counter bump", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-map-miss", "Miss")},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
		wnZRoot + "/issues/d0601/d0601.md":   {content: wnDefectDoc("d0601", "suite-red", "Suite red")},
		wnZRoot + "/issues/d0601/check.sh":   {content: wnStubCheckFull, mode: 0o755},
	}), false, "need +2")
	{
		hr := newWNRepo(t)
		hb := hr.commit("", "seed", map[string]wnFile{
			"z-nile/projects.toml": {content: "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"root\"\nroot = \".trackers/__root__\"\n"},
			wnCounter:              {content: "issue 600 amber-walrus\nraft 100 amber-walrus\n"},
		})
		sha := hr.commit(hb, wnSubjExtend, map[string]wnFile{
			"tests/a.watch.txt": {content: "foo.sh\n"},
		})
		wnWant(t, hr, "root-home watch file", sha, true, "")
	}

	// suiteRed & slowRed
	wnWant(t, r, "valid suiteRed", r.commit(base, wnSubjSuiteRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "suite-red", "Suite red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckFull, mode: 0o755},
	}), true, "")
	wnWant(t, r, "valid slowRed", r.commit(base, wnSubjSlowRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red", "Slow red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
	}), true, "")
	wnWant(t, r, "suiteRed missing defect", r.commit(base, wnSubjSuiteRed, map[string]wnFile{
		wnCounter: {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
	}), false, "1")
	wnWant(t, r, "slowRed with watch file", r.commit(base, wnSubjSlowRed, map[string]wnFile{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red", "Slow red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
	}), false, "")
	{
		lr := newWNRepo(t)
		lb := lr.commit("", "seed", map[string]wnFile{
			"z-nile/projects.toml": {content: wnProjectsTOML},
			wnLegacyCounter:        {content: "issue 600 amber-walrus\nraft 100 amber-walrus\n"},
		})
		sha := lr.commit(lb, wnSubjSuiteRed, map[string]wnFile{
			wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
			wnLegacyCounter:                    {content: publish.Tombstone},
			wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "suite-red", "Suite red")},
			wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckFull, mode: 0o755},
		})
		wnWant(t, lr, "suiteRed legacy migration", sha, true, "")
	}
	{
		lr := newWNRepo(t)
		lb := lr.commit("", "seed", map[string]wnFile{
			"z-nile/projects.toml": {content: wnProjectsTOML},
			wnLegacyCounter:        {content: "issue 600 amber-walrus\nraft 100 amber-walrus\n"},
		})
		sha := lr.commit(lb, wnSubjSuiteRed, map[string]wnFile{
			wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
			wnLegacyCounter:                    {content: "not a tombstone\n"},
			wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "suite-red", "Suite red")},
			wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckFull, mode: 0o755},
		})
		wnWant(t, lr, "bad tombstone", sha, false, "tombstone")
	}

	// Unreadable registry fails closed.
	passSHA := r.commit(base, wnSubjPass, map[string]wnFile{
		wnWatchPassed: {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
	})
	if ok, why := VetWatchNetCommit(r.git, passSHA, func(string) (projects.Registry, bool) { return projects.Registry{}, false }); ok || why == "" {
		t.Errorf("unreadable registry = (%v, %q), want (false, non-empty)", ok, why)
	}
}

func TestVetWatchNetOutcomes(t *testing.T) {
	t.Parallel()
	const (
		header = "# Outcomes\n\n| merged | merged_at | filed_at | kind | ref | risk | approval | findings | flagged | summary |\n|---|---|---|---|---|---|---|---|---|---|\n"
		shaA   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		shaB   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)
	row := func(sha, kind, ref, summary string) string {
		return fmt.Sprintf("| %s | 2026-12-01T12:00:00Z | 2026-12-02T12:00:00Z | %s | %s | normal | auto:unapproved | - | no | %s |\n", sha, kind, ref, summary)
	}

	r := newWNRepo(t)
	base := r.commit("", "seed", map[string]wnFile{
		"z-nile/projects.toml":   {content: wnProjectsTOML},
		wnCounter:                {content: "issue 600 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/outcomes.md": {content: header + row(shaA, "post-merge-check", "d0500", "prior")},
	})

	// Pass commit cannot touch outcomes.md.
	wnWant(t, r, "pass with outcomes", r.commit(base, wnSubjPass, map[string]wnFile{
		wnWatchPassed:            {content: shaA + "\n"},
		wnZRoot + "/outcomes.md": {content: header + row(shaA, "post-merge-check", "d0500", "prior") + row(shaB, "post-merge-check", "d0600", "bad")},
	}), false, "disallowed path")

	// Extend commit with watch-map-miss only cannot touch outcomes.md.
	wnWant(t, r, "extend map-miss with outcomes", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/a.watch.txt":         {content: "z-nile/go/a.go\n"},
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md": {content: wnChoreDoc("c0600", "watch-map-miss", "Map miss")},
		wnZRoot + "/issues/c0600/check.sh": {content: wnStubCheckMapMiss, mode: 0o755},
		wnZRoot + "/outcomes.md":           {content: header + row(shaA, "post-merge-check", "d0500", "prior") + row(shaB, "post-merge-check", "c0600", "bad")},
	}), false, "suite-red or slow-tier-red")

	// Valid suite-red appending outcomes.md.
	wnWant(t, r, "suiteRed appends outcome", r.commit(base, wnSubjSuiteRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "suite-red", "Suite red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckFull, mode: 0o755},
		wnZRoot + "/outcomes.md":           {content: header + row(shaA, "post-merge-check", "d0500", "prior") + row(shaB, "post-merge-check", "d0600", "suite failed")},
	}), true, "")

	// Valid extend with suite-red appending outcomes.md.
	wnWant(t, r, "extend suiteRed appends outcome", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/a.watch.txt":         {content: "z-nile/go/a.go\n"},
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "suite-red", "Suite red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckFull, mode: 0o755},
		wnZRoot + "/outcomes.md":           {content: header + row(shaA, "post-merge-check", "d0500", "prior") + row(shaB, "post-merge-check", "d0600", "suite failed")},
	}), true, "")

	// Modified prior row is refused.
	wnWant(t, r, "suiteRed mutates prior row", r.commit(base, wnSubjSuiteRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "suite-red", "Suite red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckFull, mode: 0o755},
		wnZRoot + "/outcomes.md":           {content: header + row(shaA, "post-merge-check", "d0500", "tampered") + row(shaB, "post-merge-check", "d0600", "suite failed")},
	}), false, "append-only")

	// Wrong kind refused.
	wnWant(t, r, "suiteRed wrong kind", r.commit(base, wnSubjSuiteRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "suite-red", "Suite red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckFull, mode: 0o755},
		wnZRoot + "/outcomes.md":           {content: header + row(shaA, "post-merge-check", "d0500", "prior") + row(shaB, "revert", "d0600", "suite failed")},
	}), false, "post-merge-check")

	// Wrong ref refused.
	wnWant(t, r, "slowRed wrong ref", r.commit(base, wnSubjSlowRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red", "Slow red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
		wnZRoot + "/outcomes.md":           {content: header + row(shaA, "post-merge-check", "d0500", "prior") + row(shaB, "post-merge-check", "d9999", "slow failed")},
	}), false, "want defect")

	// Unregistered root outcomes.md refused.
	wnWant(t, r, "unregistered root outcomes", r.commit(base, wnSubjSlowRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red", "Slow red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
		".trackers/bogus/outcomes.md":      {content: header + row(shaB, "post-merge-check", "d0600", "slow failed")},
	}), false, "disallowed path")

	// Truncating outcomes.md to header only is refused.
	wnWant(t, r, "slowRed truncates outcomes", r.commit(base, wnSubjSlowRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red", "Slow red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
		wnZRoot + "/outcomes.md":           {content: header},
	}), false, "append at least one")

	// Modifying whitespace on an existing row with no new row is refused.
	wsRow := fmt.Sprintf("| %s | 2026-12-01T12:00:00Z | 2026-12-02T12:00:00Z | post-merge-check | d0500 | normal | auto:unapproved | - | no |  prior  |\n", shaA)
	wnWant(t, r, "slowRed whitespace no new row", r.commit(base, wnSubjSlowRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red", "Slow red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
		wnZRoot + "/outcomes.md":           {content: header + wsRow},
	}), false, "append at least one")

	// Deleting outcomes.md in a slow-tier-red commit is refused.
	wnWant(t, r, "slowRed deletes outcomes", r.commit(base, wnSubjSlowRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red", "Slow red")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
		wnZRoot + "/outcomes.md":           {del: true},
	}), false, "added or modified")

	// Modifying outcomes.md in a watch-passed commit is refused.
	wnWant(t, r, "pass modifies outcomes", r.commit(base, wnSubjPass, map[string]wnFile{
		wnWatchPassed:            {content: shaB + "\n"},
		wnZRoot + "/outcomes.md": {content: header},
	}), false, "disallowed path")
}

func TestVetWatchNetSuffixedSlugs(t *testing.T) {
	t.Parallel()
	r := newWNRepo(t)
	base := r.commit("", "seed", map[string]wnFile{
		"z-nile/projects.toml": {content: wnProjectsTOML},
		wnCounter:              {content: "issue 600 amber-walrus\nraft 100 amber-walrus\n"},
	})
	wnWant(t, r, "slow-tier-red-2", r.commit(base, wnSubjSlowRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red-2", "Slow 2")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
	}), true, "")
	wnWant(t, r, "suite-red-2", r.commit(base, wnSubjSuiteRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "suite-red-2", "Suite 2")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckFull, mode: 0o755},
	}), true, "")
	wnWant(t, r, "watch-map-miss-2", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-map-miss-2", "Miss 2")},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
	}), true, "")
	for _, bad := range []string{"0", "1", "02", "abc"} {
		wnWant(t, r, "slow-tier-red-"+bad, r.commit(base, wnSubjSlowRed, map[string]wnFile{
			wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
			wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red-"+bad, "Bad")},
			wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
		}), false, "unsupported")
	}
}
