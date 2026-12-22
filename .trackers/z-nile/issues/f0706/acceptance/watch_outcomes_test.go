package watchcmd

// f0706 AC6 (sequestered): black-box RunNet checks verifying watch-net records post-merge-check outcomes against the
// newest qualifying commit in passedAt..head (even when tracker-only commits sit at origin/main tip), covers both
// suite-red and slow-tier-red, skips watch-map-miss-only and tracker-only ranges, and produces commits accepted by
// trackerstate.VetWatchNetCommit.

import (
	"os/exec"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/outcomes"
	"znile/internal/projects"
	"znile/internal/trackerstate"
)

func TestF0706AC6_WatchNetOutcomes(t *testing.T) {
	t.Parallel()
	vetHead := func(t *testing.T, f *fixture) {
		t.Helper()
		head := f.git(f.main, "rev-parse", "origin/main")
		gitFn := func(args ...string) (string, bool) {
			cmd := exec.Command(gittest.RealGit(t), args...)
			cmd.Dir, cmd.Env = f.main, f.env.Environ
			out, err := cmd.Output()
			return strings.TrimSpace(string(out)), err == nil
		}
		regAt := func(ref string) (projects.Registry, bool) {
			raw, ok := gitFn("show", ref+":"+projects.File)
			if !ok {
				return projects.Registry{}, false
			}
			reg, err := projects.Parse(raw)
			return reg, err == nil
		}
		if ok, why := trackerstate.VetWatchNetCommit(gitFn, head, regAt); !ok {
			t.Fatalf("VetWatchNetCommit rejected watch-net commit %s: %s", head, why)
		}
	}
	hasOnMain := func(t *testing.T, f *fixture, rel string) bool {
		t.Helper()
		cmd := exec.Command(gittest.RealGit(t), "cat-file", "-e", "origin/main:"+rel)
		cmd.Dir, cmd.Env = f.main, f.env.Environ
		return cmd.Run() == nil
	}

	t.Run("suite-red after trailing tracker commit records qualifying sha and passes watchvet", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.write("z-nile/go/internal/qual/qual.go", "package qual\n// v1\n")
		f.write("z-nile/tests/a.watch.txt", "z-nile/go/internal/qual/qual.go\n")
		f.land("seed qual")
		f.net(0) // record pass at seed qual
		f.write("z-nile/go/internal/qual/qual.go", "package qual\n// v2\n")
		f.land("R0101: bind f0101")
		qualSHA := f.git(f.main, "rev-parse", "origin/main")
		// Stack a tracker-only commit above the qualifying commit.
		f.write(".trackers/z-nile/issues/c0201/c0201.md", "---\nid: c0201\ntype: chore\ntitle: C\nslug: c\nstatus: new-a-b-c\n---\n")
		f.land("tracker: prep c0201")
		f.gate("full", 1, "FAIL z-nile/tests/a.spec.luau\n")
		f.net(0)
		vetHead(t, f)
		recs, err := outcomes.Parse(f.onMain(".trackers/z-nile/outcomes.md"))
		if err != nil {
			t.Fatalf("Parse outcomes.md: %v", err)
		}
		if len(recs) != 1 || recs[0].Merged != qualSHA || recs[0].Kind != "post-merge-check" || !strings.HasPrefix(recs[0].Ref, "d") {
			t.Fatalf("want 1 post-merge-check row for %s, got %+v", qualSHA, recs)
		}
	})

	t.Run("slow-tier-red on qualifying commit records post-merge-check and passes watchvet", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.net(0) // seed pass
		f.write("z-nile/go/internal/slow/slow.go", "package slow\n")
		f.land("R0102: bind f0102")
		qualSHA := f.git(f.main, "rev-parse", "origin/main")
		f.gate("full", 0, "")
		f.gate("slow", 1, "FAIL z-nile/tests/slow.spec.luau\n")
		f.net(0)
		vetHead(t, f)
		recs, err := outcomes.Parse(f.onMain(".trackers/z-nile/outcomes.md"))
		if err != nil {
			t.Fatalf("Parse outcomes.md: %v", err)
		}
		if len(recs) != 1 || recs[0].Merged != qualSHA || recs[0].Kind != "post-merge-check" || !strings.HasPrefix(recs[0].Ref, "d") {
			t.Fatalf("want 1 slow-tier post-merge-check row for %s, got %+v", qualSHA, recs)
		}
	})

	t.Run("watch-map-miss-only commit writes no outcomes.md", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.net(0)
		f.write("z-nile/go/internal/miss/miss.go", "package miss\n")
		f.land("R0103: bind f0103")
		f.gate("full", 1, "FAIL z-nile/tests/a.spec.luau\n")
		f.net(0)
		if hasOnMain(t, f, ".trackers/z-nile/outcomes.md") {
			t.Fatal("watch-map-miss-only must not write outcomes.md on origin/main")
		}
	})

	t.Run("non-qualifying range with failing slow tier writes no outcomes.md", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.net(0)
		f.write("z-nile/lib/old.luau", "non-qualifying tweak\n")
		f.write(".trackers/z-nile/issues/c0301/c0301.md", "---\nid: c0301\ntype: chore\ntitle: C\nslug: c\nstatus: new-a-b-c\n---\n")
		f.land("tracker: new c0301 C")
		f.gate("full", 0, "")
		f.gate("slow", 1, "FAIL z-nile/tests/slow.spec.luau\n")
		f.net(0)
		if hasOnMain(t, f, ".trackers/z-nile/outcomes.md") {
			t.Fatal("non-qualifying range must not write outcomes.md on origin/main")
		}
	})
}
