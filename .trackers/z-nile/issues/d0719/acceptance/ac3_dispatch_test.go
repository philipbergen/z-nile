// d0719 AC3: dispatcher.vetMainResult accepts concurrent staged re-preps and staged raft landings of other items
// (refusing the run's own target or a raft touching it), and tripwire returns vetPausedMain (not vetTripwire) when
// the main checkout legitimately fast-forwards along freshly fetched origin/main to a vetted commit past an earlier
// paused commit, while still returning vetTripwire on backwards, divergent, offline, pushed-unverified HEAD moves
// and own-target tampering.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/cmd/dispatch.
package dispatch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestD0719AC3_DispatchVetAndTripwire(t *testing.T) {
	t.Parallel()
	const (
		tplPath = "z-nile/templates/raft/check.sh"
		tplText = raftTmpl
	)
	prepDoc := func(id, design, status, raft, body string) string {
		return "---\nid: " + id + "\ntype: chore\ntitle: Item " + id + "\nslug: item-" + id + "\nraft: " + raft + "\ndepends_on: []\nemergent: false\ndesign: " + design +
			"\ncreated: 2026-12-20\nidea: challenged\nrisk: normal\nstatus: " + status + "\n---\n\n# " + id + "\n\n" + body + "\n"
	}
	raftDoc := func(id, design, status, issues string) string {
		return "---\nid: " + id + "\ntype: chore\ntitle: Raft " + id + "\nslug: raft-" + id + "\nsingle: false\nissues: [" + issues + "]\ntributary: demo\ndesign: " + design +
			"\ncreated: 2026-12-20\nstatus: " + status + "\n---\n\n# " + id + "\n\n## Theme\nOne.\n\n## Order & dependencies\n1. c0011\n"
	}
	r := newRig(t, map[string]string{
		tplPath:                           tplText,
		items + "c0010/c0010.md":          prepDoc("c0010", "ready", "prepared-a-b-c", "", "target v1"),
		items + "c0010/check.sh":          "#!/usr/bin/env bash\nfinish\n",
		items + "c0010/acceptance/a.luau": "--!strict\nreturn 1\n",
		items + "c0011/c0011.md":          prepDoc("c0011", "ready", "prepared-d-e-f", "", "other v1"),
		items + "c0011/check.sh":          "#!/usr/bin/env bash\nfinish\n",
		items + "c0011/acceptance/a.luau": "--!strict\nreturn 1\n",
		rafts + "R0020/R0020.md":          raftDoc("R0020", "draft", "preparing-g-h-i", ""),
		rafts + "R0020/check.sh":          raftCheckR20,
		rafts + "R0021/R0021.md":          raftDoc("R0021", "draft", "preparing-j-k-l", ""),
		rafts + "R0021/check.sh":          "#!/usr/bin/env bash\n# R0021 of z-nile\ncheck \"RC0: the layers pass\" true\nfinish\n",
	})
	pushMsg := func(msg string, files map[string]string, modes map[string]os.FileMode) string {
		t.Helper()
		r.git(r.other, "fetch", "-q", "origin", "main")
		r.git(r.other, "checkout", "-q", "-B", "d0719-push", "FETCH_HEAD")
		for rel, content := range files {
			full := filepath.Join(r.other, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			mode := os.FileMode(0o644)
			if m, ok := modes[rel]; ok {
				mode = m
			}
			if err := os.WriteFile(full, []byte(content), mode); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(full, mode); err != nil {
				t.Fatal(err)
			}
		}
		r.git(r.other, "add", "-A")
		r.git(r.other, "commit", "-q", "-m", msg)
		r.git(r.other, "push", "-q", "origin", "HEAD:main")
		return r.git(r.other, "rev-parse", "HEAD")
	}

	d := r.dispatcher()
	d.guard.target = "c0010"
	if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("initial vetMainResult = (%+v, %v)", res, err)
	}

	// 1. Concurrent staged re-prep of another issue (c0011) is accepted.
	pushMsg("tracker: prep c0011", map[string]string{
		items + "c0011/c0011.md":          prepDoc("c0011", "ready", "prepared-d-e-f", "", "other v2"),
		items + "c0011/acceptance/a.luau": "--!strict\nreturn 2\n",
	}, nil)
	if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("vetMainResult(concurrent re-prep c0011) = (%+v, %v), want vetOK", res, err)
	}

	// 2. Concurrent staged raft landing of another raft (R0020 taking c0011) is accepted.
	pushMsg("tracker: raft R0020", map[string]string{
		rafts + "R0020/R0020.md":                 raftDoc("R0020", "ready", "prepared-g-h-i", "c0011"),
		rafts + "R0020/check.sh":                 "#!/usr/bin/env bash\n# R0020 of z-nile\ncheck \"RC0: the layers pass\" true\ncheck \"RC1: ok\" true\nfinish\n",
		rafts + "R0020/acceptance/rc1.spec.luau": "--!strict\n",
		items + "c0011/c0011.md":                 prepDoc("c0011", "ready", "prepared-d-e-f", "R0020", "other v2"),
		items + "c0011/provenance.md":            "# Provenance: c0011\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-20 06:00 | rafted | agent:test effort high | raft=R0020 |\n",
	}, map[string]os.FileMode{rafts + "R0020/check.sh": 0o755})
	if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("vetMainResult(concurrent staged raft R0020) = (%+v, %v), want vetOK", res, err)
	}

	// 3. Staged re-prep of the run's own target (c0010) touching a sequestered file is NOT accepted.
	dOwn := r.dispatcher()
	dOwn.guard.target = "c0010"
	if res, err := dOwn.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("dOwn initial vetMainResult = (%+v, %v)", res, err)
	}
	pushMsg("tracker: prep c0010", map[string]string{
		items + "c0010/c0010.md":          prepDoc("c0010", "ready", "prepared-a-b-c", "", "target v2"),
		items + "c0010/acceptance/a.luau": "--!strict\nreturn 2\n",
	}, nil)
	if res, err := dOwn.vetMainResult(); err != nil || res.Kind == vetOK {
		t.Fatalf("vetMainResult(own target re-prep) = (%+v, %v), want refusal", res, err)
	}

	// 4. Staged raft touching a sequestered file on R0021 and referencing the run's own target (c0010 or R0021) is NOT accepted.
	dRaft := r.dispatcher()
	dRaft.guard.target = "c0010"
	dRaftSelf := r.dispatcher()
	dRaftSelf.guard.target = "R0021"
	if res, err := dRaft.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("dRaft initial vetMainResult = (%+v, %v)", res, err)
	}
	if res, err := dRaftSelf.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("dRaftSelf initial vetMainResult = (%+v, %v)", res, err)
	}
	pushMsg("tracker: raft R0021", map[string]string{
		rafts + "R0021/R0021.md":                 raftDoc("R0021", "ready", "prepared-j-k-l", "c0010"),
		rafts + "R0021/acceptance/rc1.spec.luau": "--!strict\n",
		items + "c0010/c0010.md":                 prepDoc("c0010", "ready", "prepared-a-b-c", "R0021", "target v2"),
		items + "c0010/provenance.md":            "# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-20 06:00 | rafted | agent:test effort high | raft=R0021 |\n",
	}, nil)
	if res, err := dRaft.vetMainResult(); err != nil || res.Kind == vetOK {
		t.Fatalf("vetMainResult(raft touching own target c0010) = (%+v, %v), want refusal", res, err)
	}
	if res, err := dRaftSelf.vetMainResult(); err != nil || res.Kind == vetOK {
		t.Fatalf("vetMainResult(raft matching own target R0021) = (%+v, %v), want refusal", res, err)
	}

	// 5. Legitimate fast-forward past an earlier paused commit returns vetPausedMain (not vetTripwire).
	r.git(r.main, "pull", "-q", "--ff-only")
	dTrip := r.dispatcher()
	dTrip.guard.target = "c0010"
	if res, err := dTrip.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("dTrip initial vetMainResult = (%+v, %v)", res, err)
	}
	before := dTrip.snapshot()
	paused := pushMsg("external code", map[string]string{"demo/src/external.luau": "return 9\n"}, nil)
	pushMsg("tracker: note", map[string]string{items + "c0011/notes.md": "legit after pause\n"}, nil)
	r.git(r.main, "pull", "-q", "--ff-only")
	res, err := dTrip.tripwire(before)
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != vetPausedMain {
		t.Fatalf("tripwire(ff past paused commit %s) = %+v, want vetPausedMain", paused, res)
	}
	if dTrip.guard.mark != before.head {
		t.Fatalf("dTrip.guard.mark = %s, want still at %s", dTrip.guard.mark, before.head)
	}

	// 6. Pushed unverified HEAD (after == pausedSHA) and backwards HEAD still return vetTripwire.
	r.git(r.main, "pull", "-q", "--ff-only")
	dEsc := r.dispatcher()
	if res, err := dEsc.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("dEsc initial = (%+v, %v)", res, err)
	}
	beforeEsc := dEsc.snapshot()
	r.write(filepath.Join(r.main, "demo/src/m.luau"), "return 99\n")
	r.git(r.main, "commit", "-qam", "child escape")
	r.git(r.main, "push", "-q", "origin", "HEAD:main")
	if res, err := dEsc.tripwire(beforeEsc); err != nil || res.Kind != vetTripwire {
		t.Fatalf("tripwire(pushed unverified HEAD) = (%+v, %v), want vetTripwire", res, err)
	}
	r.git(r.main, "reset", "-q", "--hard", "HEAD~1")
	r.git(r.main, "push", "-q", "-f", "origin", "HEAD:main")
	dBack := r.dispatcher()
	if res, err := dBack.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("dBack initial = (%+v, %v)", res, err)
	}
	beforeBack := dBack.snapshot()
	r.git(r.main, "reset", "-q", "--hard", "HEAD~1")
	if res, err := dBack.tripwire(beforeBack); err != nil || res.Kind != vetTripwire {
		t.Fatalf("tripwire(backwards HEAD) = (%+v, %v), want vetTripwire", res, err)
	}

	// 7. Fast-forward onto a second unverified commit strictly ahead of pausedSHA still returns vetTripwire.
	r.git(r.main, "pull", "-q", "--ff-only")
	dTwo := r.dispatcher()
	if res, err := dTwo.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("dTwo initial = (%+v, %v)", res, err)
	}
	beforeTwo := dTwo.snapshot()
	pushMsg("unverified 1", map[string]string{"demo/src/u1.luau": "return 1\n"}, nil)
	pushMsg("unverified 2", map[string]string{"demo/src/u2.luau": "return 2\n"}, nil)
	r.git(r.main, "pull", "-q", "--ff-only")
	if res, err := dTwo.tripwire(beforeTwo); err != nil || res.Kind != vetTripwire {
		t.Fatalf("tripwire(ff onto unverified commit after pausedSHA) = (%+v, %v), want vetTripwire", res, err)
	}
}
