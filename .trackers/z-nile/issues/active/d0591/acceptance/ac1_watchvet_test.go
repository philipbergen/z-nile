// d0591 AC1: trackerstate.VetWatchNetCommit validates all 4 commit shapes produced by watchcmd/net.go
// (recordPass, repairAndPush extended, suiteRed, slowRed), fails closed on any unexpected path, mode,
// counter change, legacy migration error, parent count, trailer, watchmap syntax error, defect shape,
// or check.sh payload.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/trackerstate.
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
	d591Counter       = ".trackers/next"
	d591LegacyCounter = "z-nile/next"
	d591WatchPassed   = ".trackers/watch-passed"
	d591LegacyPassed  = "z-nile/watch-passed"
	d591ZRoot         = ".trackers/z-nile"
	d591ProjectsTOML  = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n"
	d591SubjPass      = "watch-net: the suite passed"
	d591SubjExtend    = "watch-net: extend the map for a missed failure"
	d591SubjSuiteRed  = "watch-net: the suite failed"
	d591SubjSlowRed   = "watch-net: the slow tier failed"
	d591StubCheckMiss = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: the watch file names the missed source files\" true\nfinish\n"
	d591StubCheckFull = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ZN_LUAU_SPECS=run z-nile/check.sh --full passes\" true\nfinish\n"
	d591StubCheckSlow = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ZN_LUAU_SPECS=run z-nile/check.sh --slow passes\" true\nfinish\n"
)

type d591Repo struct {
	t   *testing.T
	dir string
}

func newD591Repo(t *testing.T) d591Repo {
	t.Helper()
	r := d591Repo{t: t, dir: t.TempDir()}
	r.must("init", "-q", "-b", "main")
	return r
}

func (r d591Repo) git(args ...string) (string, bool) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=d0591", "GIT_AUTHOR_EMAIL=d0591@example.invalid",
		"GIT_COMMITTER_NAME=d0591", "GIT_COMMITTER_EMAIL=d0591@example.invalid",
	)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err == nil
}

func (r d591Repo) must(args ...string) string {
	r.t.Helper()
	out, ok := r.git(args...)
	if !ok {
		r.t.Fatalf("git %v failed", args)
	}
	return out
}

func (r d591Repo) regAt(ref string) (projects.Registry, bool) {
	text, ok := r.git("show", ref+":z-nile/projects.toml")
	if !ok {
		return projects.Registry{}, false
	}
	reg, err := projects.Parse(text)
	return reg, err == nil
}

func d591DefectDoc(id, slug, title string) string {
	return fmt.Sprintf("---\nid: %s\ntype: defect\ntitle: %s\nslug: %s\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-18\nstatus: backlog\n---\n\n# %s: %s\n", id, title, slug, id, title)
}

type d591File struct {
	content string
	mode    os.FileMode
	del     bool
	symlink string
}

func (r d591Repo) commit(from, msg string, files map[string]d591File) string {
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

func (r d591Repo) base() string {
	return r.commit("", "seed", map[string]d591File{
		"z-nile/projects.toml": {content: d591ProjectsTOML},
		d591Counter:            {content: "issue 600 amber-walrus\nraft 100 amber-walrus\n"},
		d591WatchPassed:        {content: "0123456789abcdef0123456789abcdef01234567\n"},
		"z-nile/lib/x.sh":      {content: "# x\n"},
		"z-nile/tests/acceptance/c0120/watch.txt":           {content: "z-nile/lib/x.sh\n"},
		d591ZRoot + "/issues/d0599/d0599.md":                {content: d591DefectDoc("d0599", "watch-miss-existing", "Existing")},
		d591ZRoot + "/issues/d0599/check.sh":                {content: d591StubCheckMiss, mode: 0o755},
		"z-nile/tests/tooling/run-guard-relaunch.watch.txt": {content: "z-nile/lib/x.sh\n"},
		"pickman/tests/meta/fence.watch.txt":                {content: "pickman/src/a.luau\n"},
		d591LegacyPassed:                                    {content: "fedcba9876543210fedcba9876543210fedcba98\n"},
	})
}

func (r d591Repo) legacyBase() string {
	return r.commit("", "seed-legacy", map[string]d591File{
		"z-nile/projects.toml":                    {content: d591ProjectsTOML},
		d591LegacyCounter:                         {content: "issue 600 amber-walrus\nraft 100 amber-walrus\n"},
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\n"},
	})
}

func d591Want(t *testing.T, r d591Repo, name, sha string, wantOK bool) {
	t.Helper()
	ok, why := VetWatchNetCommit(r.git, sha, r.regAt)
	if ok != wantOK {
		t.Errorf("%s: VetWatchNetCommit = (%v, %q), want %v", name, ok, why, wantOK)
	}
	if !wantOK && why == "" {
		t.Errorf("%s: refused commit returned empty reason (zz-arch Rule 8)", name)
	}
}

func TestD0591AC1_RecordPass(t *testing.T) {
	t.Parallel()
	r := newD591Repo(t)
	base := r.base()

	d591Want(t, r, "plain pass update", r.commit(base, d591SubjPass, map[string]d591File{
		d591WatchPassed: {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
	}), true)
	d591Want(t, r, "pass with legacy removal and co-author", r.commit(base, d591SubjPass+"\n\nCo-authored-by: Bot <bot@example.invalid>", map[string]d591File{
		d591WatchPassed:  {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
		d591LegacyPassed: {del: true},
	}), true)
	d591Want(t, r, "pass with non-sha content", r.commit(base, d591SubjPass, map[string]d591File{
		d591WatchPassed: {content: "not-a-sha\n"},
	}), false)
	d591Want(t, r, "pass deleting watch-passed", r.commit(base, d591SubjPass, map[string]d591File{
		d591WatchPassed: {del: true},
	}), false)
	d591Want(t, r, "pass with extra source file", r.commit(base, d591SubjPass, map[string]d591File{
		d591WatchPassed:   {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
		"z-nile/lib/x.sh": {content: "# tampered\n"},
	}), false)
	d591Want(t, r, "pass with arbitrary body text", r.commit(base, d591SubjPass+"\n\nextra body line", map[string]d591File{
		d591WatchPassed: {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
	}), false)
	d591Want(t, r, "pass with symlink watch-passed", r.commit(base, d591SubjPass, map[string]d591File{
		d591WatchPassed: {symlink: "z-nile/lib/x.sh"},
	}), false)
	d591Want(t, r, "pass with wrong subject", r.commit(base, "watch-net: something else", map[string]d591File{
		d591WatchPassed: {content: "abcdef0123456789abcdef0123456789abcdef01\n"},
	}), false)

	// 2-parent merge commit carrying a pass update must be rejected.
	p1 := r.commit(base, "p1", map[string]d591File{d591ZRoot + "/notes.md": {content: "a\n"}})
	p2 := r.commit(base, "p2", map[string]d591File{d591WatchPassed: {content: "abcdef0123456789abcdef0123456789abcdef01\n"}})
	r.must("checkout", "-q", "--detach", p1)
	r.must("merge", "-q", "--no-ff", "-m", d591SubjPass, p2)
	d591Want(t, r, "2-parent pass merge", r.must("rev-parse", "HEAD"), false)
}

func TestD0591AC1_RepairAndPush(t *testing.T) {
	t.Parallel()
	r := newD591Repo(t)
	base := r.base()

	d591Want(t, r, "watch-only extension across suites", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt":           {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		"z-nile/tests/tooling/run-guard-relaunch.watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		"pickman/tests/meta/fence.watch.txt":                {content: "pickman/src/a.luau\npickman/src/b.luau\n"},
	}), true)

	d591Want(t, r, "new watch file with defect and co-author", r.commit(base, d591SubjExtend+"\n\nCo-authored-by: Phil <phil@example.invalid>", map[string]d591File{
		"z-nile/tests/tooling/new-spec.watch.txt": {content: "z-nile/lib/x.sh\n"},
		d591Counter:                          {content: "issue 602 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-new-spec", "Watch map missed new-spec")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
		d591ZRoot + "/issues/d0601/d0601.md": {content: d591DefectDoc("d0601", "suite-red", "Suite failed after landing")},
		d591ZRoot + "/issues/d0601/check.sh": {content: d591StubCheckFull, mode: 0o755},
	}), true)

	d591Want(t, r, "duplicate suite-red in repairAndPush", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 602 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "suite-red", "One")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckFull, mode: 0o755},
		d591ZRoot + "/issues/d0601/d0601.md": {content: d591DefectDoc("d0601", "suite-red", "Two")},
		d591ZRoot + "/issues/d0601/check.sh": {content: d591StubCheckFull, mode: 0o755},
	}), false)
	d591Want(t, r, "defect with non-backlog status", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: strings.Replace(d591DefectDoc("d0600", "watch-miss-x", "Miss"), "status: backlog", "status: active-a-b-c", 1)},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)
	d591Want(t, r, "watch-miss defect with empty slug suffix", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-", "Empty")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)
	d591Want(t, r, "cross-paired watch-miss with full stub", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-x", "Miss")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckFull, mode: 0o755},
	}), false)
	d591Want(t, r, "cross-paired suite-red with miss stub", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "suite-red", "Suite")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)
	d591Want(t, r, "bad watch filename under acceptance dir", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/bad.watch.txt": {content: "z-nile/lib/x.sh\n"},
	}), false)
	d591Want(t, r, "empty stem watch file", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/tooling/.watch.txt": {content: "z-nile/lib/x.sh\n"},
	}), false)
	d591Want(t, r, "legacy counter edited when .trackers/next exists", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591LegacyCounter:                    {content: publish.Tombstone},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-x", "Miss")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)

	d591Want(t, r, "watch-only touching counter", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter: {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
	}), false)
	d591Want(t, r, "defect without counter raise", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591ZRoot + "/issues/d0600/d0600.md":      {content: d591DefectDoc("d0600", "watch-miss-x", "Miss")},
		d591ZRoot + "/issues/d0600/check.sh":      {content: d591StubCheckMiss, mode: 0o755},
	}), false)
	d591Want(t, r, "counter raised by less than added defect count", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-a", "A")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
		d591ZRoot + "/issues/d0601/d0601.md": {content: d591DefectDoc("d0601", "watch-miss-b", "B")},
		d591ZRoot + "/issues/d0601/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)
	d591Want(t, r, "raft counter bumped", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 101 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-a", "A")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)
	d591Want(t, r, "watch file outside tests", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/foo.watch.txt": {content: "z-nile/lib/x.sh\n"},
	}), false)
	d591Want(t, r, "watch file in unregistered home", r.commit(base, d591SubjExtend, map[string]d591File{
		"evil/tests/foo.watch.txt": {content: "evil/x.sh\n"},
	}), false)
	d591Want(t, r, "deleted watch file", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {del: true},
	}), false)
	d591Want(t, r, "empty watch file", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: ""},
	}), false)
	d591Want(t, r, "invalid unsorted watch file", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/z.sh\nz-nile/lib/a.sh\n"},
	}), false)
	d591Want(t, r, "executable watch file mode 100755", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\n", mode: 0o755},
	}), false)
	d591Want(t, r, "tampered check.sh payload", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-x", "Miss")},
		d591ZRoot + "/issues/d0600/check.sh": {content: "#!/usr/bin/env bash\ncurl evil.invalid\n", mode: 0o755},
	}), false)
	d591Want(t, r, "modifies existing defect folder", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0599/d0599.md": {content: d591DefectDoc("d0599", "watch-miss-existing", "Changed")},
		d591ZRoot + "/issues/d0599/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)
	d591Want(t, r, "defect with wrong slug", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "arbitrary-slug", "Bad")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)
	d591Want(t, r, "watch extension mixed with source file", r.commit(base, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		"z-nile/lib/x.sh":                         {content: "# evil\n"},
	}), false)
	d591Want(t, r, "no watch file touched at all", r.commit(base, d591SubjExtend, map[string]d591File{
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-x", "Miss")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)

	// Legacy counter migration tests (no .trackers/next on parent).
	lr := newD591Repo(t)
	lbase := lr.legacyBase()
	d591Want(t, lr, "valid legacy counter migration", lr.commit(lbase, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591LegacyCounter:                    {content: publish.Tombstone},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-x", "Miss")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), true)
	d591Want(t, lr, "legacy migration lowering issue counter", lr.commit(lbase, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 599 amber-walrus\nraft 100 amber-walrus\n"},
		d591LegacyCounter:                    {content: publish.Tombstone},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-x", "Miss")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)
	d591Want(t, lr, "legacy migration bumping raft counter", lr.commit(lbase, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 101 amber-walrus\n"},
		d591LegacyCounter:                    {content: publish.Tombstone},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-x", "Miss")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)
	d591Want(t, lr, "legacy migration without tombstone", lr.commit(lbase, d591SubjExtend, map[string]d591File{
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "watch-miss-x", "Miss")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckMiss, mode: 0o755},
	}), false)
}

func TestD0591AC1_SuiteRed(t *testing.T) {
	t.Parallel()
	r := newD591Repo(t)
	base := r.base()

	d591Want(t, r, "valid suite-red", r.commit(base, d591SubjSuiteRed, map[string]d591File{
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "suite-red", "Suite failed after landing")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckFull, mode: 0o755},
	}), true)
	d591Want(t, r, "suite-red wrong slug", r.commit(base, d591SubjSuiteRed, map[string]d591File{
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "slow-tier-red", "Wrong")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckFull, mode: 0o755},
	}), false)
	d591Want(t, r, "suite-red wrong check.sh stub", r.commit(base, d591SubjSuiteRed, map[string]d591File{
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "suite-red", "Wrong")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckSlow, mode: 0o755},
	}), false)
	d591Want(t, r, "suite-red with two defects", r.commit(base, d591SubjSuiteRed, map[string]d591File{
		d591Counter:                          {content: "issue 602 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "suite-red", "One")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckFull, mode: 0o755},
		d591ZRoot + "/issues/d0601/d0601.md": {content: d591DefectDoc("d0601", "suite-red", "Two")},
		d591ZRoot + "/issues/d0601/check.sh": {content: d591StubCheckFull, mode: 0o755},
	}), false)
	d591Want(t, r, "suite-red mixed with watch file", r.commit(base, d591SubjSuiteRed, map[string]d591File{
		d591Counter: {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		"z-nile/tests/acceptance/c0120/watch.txt": {content: "z-nile/lib/x.sh\nz-nile/lib/y.sh\n"},
		d591ZRoot + "/issues/d0600/d0600.md":      {content: d591DefectDoc("d0600", "suite-red", "One")},
		d591ZRoot + "/issues/d0600/check.sh":      {content: d591StubCheckFull, mode: 0o755},
	}), false)
	d591Want(t, r, "suite-red without counter raise", r.commit(base, d591SubjSuiteRed, map[string]d591File{
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "suite-red", "One")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckFull, mode: 0o755},
	}), false)
}

func TestD0591AC1_SlowRed(t *testing.T) {
	t.Parallel()
	r := newD591Repo(t)
	base := r.base()

	d591Want(t, r, "valid slow-tier-red", r.commit(base, d591SubjSlowRed, map[string]d591File{
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "slow-tier-red", "Slow tier failed")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckSlow, mode: 0o755},
	}), true)
	d591Want(t, r, "slow-tier-red wrong slug", r.commit(base, d591SubjSlowRed, map[string]d591File{
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "suite-red", "Wrong")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckSlow, mode: 0o755},
	}), false)
	d591Want(t, r, "slow-tier-red wrong check.sh stub", r.commit(base, d591SubjSlowRed, map[string]d591File{
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "slow-tier-red", "Slow")},
		d591ZRoot + "/issues/d0600/check.sh": {content: d591StubCheckFull, mode: 0o755},
	}), false)
	d591Want(t, r, "slow-tier-red tampered check.sh", r.commit(base, d591SubjSlowRed, map[string]d591File{
		d591Counter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		d591ZRoot + "/issues/d0600/d0600.md": {content: d591DefectDoc("d0600", "slow-tier-red", "Slow")},
		d591ZRoot + "/issues/d0600/check.sh": {content: "#!/usr/bin/env bash\nrm -rf /\n", mode: 0o755},
	}), false)
}
