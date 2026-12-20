// d0591 AC2: dispatcher.vetMain accepts all 4 watch-net commit shapes (recordPass, repairAndPush, suiteRed,
// slowRed) without pausing or tripping, while brokerPush and the wrapper's CheckEach rule keep refusing them.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/cmd/dispatch.
package dispatch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/modelstep"
	"znile/internal/trackerstate"
)

const (
	d591StubMiss = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: the watch file names the missed source files\" true\nfinish\n"
	d591StubFull = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ZN_LUAU_SPECS=run z-nile/check.sh --full passes\" true\nfinish\n"
	d591StubSlow = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ZN_LUAU_SPECS=run z-nile/check.sh --slow passes\" true\nfinish\n"
)

func d591Def(id, slug, title string) string {
	return fmt.Sprintf("---\nid: %s\ntype: defect\ntitle: %s\nslug: %s\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-18\nstatus: backlog\n---\n\n# %s: %s\n", id, title, slug, id, title)
}

func d591PushMsg(r *rig, msg string, files map[string]string, execPaths ...string) string {
	r.t.Helper()
	execSet := map[string]bool{}
	for _, p := range execPaths {
		execSet[p] = true
	}
	r.git(r.other, "fetch", "-q", "origin", "main")
	r.git(r.other, "checkout", "-q", "-B", "wn", "FETCH_HEAD")
	for rel, content := range files {
		full := filepath.Join(r.other, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			r.t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if execSet[rel] {
			mode = 0o755
		}
		if err := os.WriteFile(full, []byte(content), mode); err != nil {
			r.t.Fatal(err)
		}
		if err := os.Chmod(full, mode); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", msg)
	r.git(r.other, "push", "-q", "origin", "HEAD:main")
	return r.git(r.other, "rev-parse", "HEAD")
}

func TestD0591AC2_VetMainAcceptsAllFourWatchNetShapes(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		".trackers/next": "issue 655 copper-walrus\nraft 330 copper-walrus\n",
	})
	cases := []struct {
		name  string
		msg   string
		files map[string]string
		execs []string
	}{
		{
			name: "recordPass",
			msg:  "watch-net: the suite passed",
			files: map[string]string{
				".trackers/watch-passed": "17c5a6d6d98afebcdef1edd16a8a7cd825e61d65\n",
			},
		},
		{
			name: "repairAndPush",
			msg:  "watch-net: extend the map for a missed failure\n\nCo-authored-by: Phil <phil@example.invalid>",
			files: map[string]string{
				".trackers/next": "issue 656 copper-walrus\nraft 330 copper-walrus\n",
				"z-nile/tests/acceptance/c0120/watch.txt":           "z-nile/lib/x.sh\n",
				"z-nile/tests/tooling/run-guard-relaunch.watch.txt": "z-nile/lib/x.sh\n",
				items + "d0655/d0655.md":                            d591Def("d0655", "watch-miss-run-guard", "Watch map missed run-guard"),
				items + "d0655/check.sh":                            d591StubMiss,
			},
			execs: []string{items + "d0655/check.sh"},
		},
		{
			name: "suiteRed",
			msg:  "watch-net: the suite failed",
			files: map[string]string{
				".trackers/next":         "issue 657 copper-walrus\nraft 330 copper-walrus\n",
				items + "d0656/d0656.md": d591Def("d0656", "suite-red", "Suite failed after landing"),
				items + "d0656/check.sh": d591StubFull,
			},
			execs: []string{items + "d0656/check.sh"},
		},
		{
			name: "slowRed",
			msg:  "watch-net: the slow tier failed",
			files: map[string]string{
				".trackers/next":         "issue 658 copper-walrus\nraft 330 copper-walrus\n",
				items + "d0657/d0657.md": d591Def("d0657", "slow-tier-red", "Slow tier failed"),
				items + "d0657/check.sh": d591StubSlow,
			},
			execs: []string{items + "d0657/check.sh"},
		},
	}
	r.drive = func(modelstep.RunRequest) modelstep.RunResult {
		for _, tc := range cases {
			d591PushMsg(r, tc.msg, tc.files, tc.execs...)
		}
		return ended("ok", "done", 100)
	}
	got := r.run("z-design", "c0010", "--cli", "claude")
	r.expect(got, 0, "z-design on claude: ok (done)")
	if st := r.state("c0010"); st.Outcome != "ok" {
		t.Fatalf("outcome = %q, want ok (detail: %s)", st.Outcome, st.Detail)
	}
}

func TestD0591AC2_BrokerAndWrapperStillRefuseWatchNet(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		".trackers/next": "issue 655 copper-walrus\nraft 330 copper-walrus\n",
	})
	d := r.dispatcher()
	beforeMain := r.git(r.origin, "rev-parse", "main")

	// Build a valid repairAndPush commit in r.other without pushing to origin.
	r.git(r.other, "fetch", "-q", "origin", "main")
	r.git(r.other, "checkout", "-q", "-B", "wn-broker", "FETCH_HEAD")
	write := func(rel, content string, mode os.FileMode) {
		full := filepath.Join(r.other, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(full, mode); err != nil {
			t.Fatal(err)
		}
	}
	write(".trackers/next", "issue 656 copper-walrus\nraft 330 copper-walrus\n", 0o644)
	write("z-nile/tests/tooling/run-guard-relaunch.watch.txt", "z-nile/lib/x.sh\n", 0o644)
	write(items+"d0655/d0655.md", d591Def("d0655", "watch-miss-run-guard", "Miss"), 0o644)
	write(items+"d0655/check.sh", d591StubMiss, 0o755)
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "watch-net: extend the map for a missed failure")
	sha := r.git(r.other, "rev-parse", "HEAD")

	r.git(r.main, "fetch", "-q", r.other, sha)
	if ok, why := trackerstate.VetWatchNetCommit(d.inMain, sha, d.registryAt); !ok {
		t.Fatalf("expected watch-net commit to be valid, got: %s", why)
	}
	if okPush, said := d.brokerPush(sha); okPush {
		t.Fatalf("brokerPush accepted a watch-net commit: %s", said)
	} else if !strings.Contains(said, "pushes only tracker state to main") {
		t.Errorf("unexpected broker refusal: %q", said)
	}
	if why := trackerstate.CheckEach(d.inMain, beforeMain, sha, d.rootsAt, trackerstate.Options{Sequestered: true}, nil); why == "" {
		t.Error("wrapper's bare trackerstate.CheckEach accepted a watch-net commit")
	}
	if after := r.git(r.origin, "rev-parse", "main"); after != beforeMain {
		t.Fatalf("origin/main moved from %s to %s", beforeMain, after)
	}
}
