package dispatch

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/dispatch"
	"znile/internal/gittest"
	"znile/internal/modelstep"
	"znile/internal/publish"
	"znile/internal/trackerstate"
)

func TestVetMain(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	r.onGitHub()
	d := r.dispatcher()
	vet := func(name, want string) {
		t.Helper()
		expectWhy(t, name, need[string](t, "vetMain")(d.vetMain()), want)
	}
	r.push(map[string]string{"demo/src/m.luau": "return 2\n"})
	vet("the first main a run fetches, whatever it is", "")
	vet("the same main", "")
	r.push(map[string]string{items + "c0010/notes.md": "x\n"})
	vet("tracker state", "")
	code := r.push(map[string]string{"demo/src/m.luau": "return 3\n"})
	r.push(map[string]string{items + "c0010/notes.md": "y\n"})
	vet("code below tracker state", "is not tracker state, a verified watch-net or bind commit, or a pull request's merge into main")
	vet("a main it did not accept stays refused", "which arrived during this run")
	r.write(r.gh+"/api", `[{"number":3,"merged_at":"2026-01-05T10:00:00Z","merge_commit_sha":"`+code+`","base":{"ref":"main"}}]`)
	vet("code GitHub names as a pull request's merge", "")
	r.push(map[string]string{items + "c0011/check.sh": "true\n"})
	vet("a reviewed check", "which arrived during this run")
	r.git(r.other, "push", "-q", "-f", "origin", code+"^:main")
	vet("a rewritten main", "was rewritten during this run")
	r.git(r.main, "config", "--unset", "url."+r.origin+".insteadOf")
	r.git(r.main, "remote", "set-url", "origin", r.base+"/nowhere.git")
	gone := r.dispatcher()
	expectWhy(t, "no origin", need[string](t, "vetMain")(gone.vetMain()), "could not be fetched (after retries")
	if files := r.read(r.gh + "/log"); !strings.Contains(files, "api ") {
		t.Error("GitHub was never asked about the code commit")
	}
}

func TestTripwire(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		during   func(*rig)
		want     string // "" when the step goes on
		wantCode int
		wantTag  string
		wantOut  string
	}{
		"nothing":               {func(*rig) {}, "", 0, "", ""},
		"tracker state on main": {func(r *rig) { r.push(map[string]string{items + "c0011/notes.md": "x\n"}) }, "", 0, "", ""},
		"the checkout follows main": {func(r *rig) {
			r.push(map[string]string{items + "c0011/notes.md": "x\n"})
			r.git(r.main, "pull", "-q", "--ff-only")
		}, "", 0, "", ""},
		"an ignored file":                {func(r *rig) { r.write(r.main+"/.cache/x", "x\n") }, "", 0, "", ""},
		"code on main":                   {func(r *rig) { r.push(map[string]string{"demo/src/m.luau": "return 2\n"}) }, "which arrived during this run", 6, "PAUSED: ", "paused-main"},
		"an edit in the main checkout":   {func(r *rig) { r.write(r.main+"/demo/src/m.luau", "return 2\n") }, "the main checkout changed during the step", 5, "TRIPWIRE: ", "tripwire"},
		"a new file in it":               {func(r *rig) { r.write(r.main+"/demo/new/m.luau", "return 2\n") }, "demo/new/m.luau", 5, "TRIPWIRE: ", "tripwire"},
		"its HEAD moved back along main": {func(r *rig) { r.git(r.main, "reset", "-q", "--hard", "HEAD~1") }, "off origin's main", 5, "TRIPWIRE: ", "tripwire"},
		"a commit in it":                 {func(r *rig) { r.git(r.main, "commit", "-q", "--allow-empty", "-m", "x") }, "off origin's main", 5, "TRIPWIRE: ", "tripwire"},
		"origin repointed":               {func(r *rig) { r.git(r.main, "remote", "set-url", "origin", r.other) }, "origin's configuration changed", 5, "TRIPWIRE: ", "tripwire"},
		"a second address to push to":    {func(r *rig) { r.git(r.main, "remote", "set-url", "--add", "--push", "origin", r.other) }, "origin's configuration changed", 5, "TRIPWIRE: ", "tripwire"},
		"an address rewritten by a url":  {func(r *rig) { r.git(r.main, "config", "url."+r.other+".insteadOf", r.origin) }, "origin's configuration changed", 5, "TRIPWIRE: ", "tripwire"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, nil)
			r.push(map[string]string{items + "c0010/earlier.md": "x\n"})
			r.git(r.main, "pull", "-q", "--ff-only")
			r.drive = func(modelstep.RunRequest) modelstep.RunResult { c.during(r); return ended("ok", "done", 100) }
			got := r.run("dispatch-not-a-step")
			r.expect(got, 1) // an unknown id, so no step ran
			got = r.run("z-design", "c0010", "--cli", "claude")
			if c.want == "" {
				r.expect(got, 0, "z-design on claude: ok (done)")
				return
			}
			r.expect(got, c.wantCode, c.wantTag, c.want)
			if st := r.state("c0010"); st.Outcome != c.wantOut || len(st.History) != 1 || st.History[0].Tokens != 100 {
				t.Errorf("the state: %+v", st)
			}
			r.drive = nil
			r.expect(r.run("c0010", "--cli", "claude"), c.wantCode) // every later run of the item stops until a person retries it
			if len(r.drove) != 1 {
				t.Errorf("%d steps started", len(r.drove))
			}
		})
	}
}

func TestRunRefs(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	refs := func() []string {
		return strings.Fields(r.git(r.main, "for-each-ref", "--format=%(refname)", "refs/zn-dispatch/"))
	}
	before := r.git(r.main, "rev-parse", "refs/remotes/origin/main")
	r.push(map[string]string{items + "c0010/notes.md": "x\n"})

	live, lost := r.dispatcher(), "refs/zn-dispatch/run-lost-run/main"
	sha := need[string](t, "freshMain")(live.freshMain())
	if sha == before || sha != r.git(r.origin, "rev-parse", "main") {
		t.Errorf("fetched %s", sha)
	}
	if now := r.git(r.main, "rev-parse", "refs/remotes/origin/main"); now != before {
		t.Error("a fetch moved the tracking ref")
	}
	mine := need[string](t, "runRef")(live.runRef(r.main, "main"))
	r.git(r.main, "update-ref", lost, sha)
	r.git(r.main, "update-ref", "refs/zn-dispatch/kept", sha)

	second := r.dispatcher()
	second.sweepRefs(r.main)
	if got := refs(); !slices.Equal(got, []string{"refs/zn-dispatch/kept", mine}) {
		t.Errorf("after a sweep: %v; a live run's refs stay and a lost run's go", got)
	}
	lock := live.guard.lock.Name()
	if filepath.Dir(lock) != filepath.Join(r.main, ".git", "zn-dispatch-runs") || !modelstep.LockHeld(lock) {
		t.Errorf("the lock %s is not held", lock)
	}
	live.dropRefs(r.main)
	if got := refs(); !slices.Equal(got, []string{"refs/zn-dispatch/kept"}) {
		t.Errorf("after the run ended: %v", got)
	}
	if _, err := os.Stat(lock); err == nil {
		t.Error("the run's lock file stays")
	}

	// the configuration comes from main as it was fetched, never from the working tree
	r.write(r.main+"/.models.toml", strings.ReplaceAll(modelsText, "claude-heavy", "claude-local"))
	r.expect(r.run("z-design", "c0010", "--dry-run", "--cli", "claude"), 0, "claude-heavy")
	r.git(r.main, "checkout", "-q", "--", ".models.toml")
	if got := refs(); !slices.Equal(got, []string{"refs/zn-dispatch/kept"}) {
		t.Errorf("after a dry run: %v", got)
	}

	// an address changed between two runs is read anew
	r.git(r.base, "clone", "-q", "--bare", r.origin, r.base+"/second.git")
	r.git(r.main, "remote", "set-url", "origin", r.base+"/second.git")
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), 0)
}

func TestCredential(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()
	as := func(more ...string) (string, string) {
		d.env.Environ = r.environ
		for _, kv := range more {
			name, value, _ := strings.Cut(kv, "=")
			d.env.Environ = modelstep.WithEnv(d.env.Environ, map[string]string{name: value})
		}
		token, err := d.agentToken()
		if err != nil {
			return token, err.Error()
		}
		return token, ""
	}
	if token, why := as(); token != "agent-token" || why != "" {
		t.Errorf("the named file: %q, %q", token, why)
	}
	home := r.base + "/home"
	r.write(home+"/.config/zn/agent-token", "home-token \n")
	r.write(r.base+"/keys/security", "#!/bin/sh\n[ \"$*\" = 'find-generic-password -s zn-dispatch-agent -w' ] && echo keychain-token\n")
	keys := "PATH=" + r.base + "/keys"
	if token, why := as("ZN_AGENT_TOKEN_FILE="+r.base+"/none", "HOME="+home, keys); token != "" || !strings.Contains(why, r.base+"/none (ZN_AGENT_TOKEN_FILE)") {
		t.Errorf("a named file that is not there is the only place looked at: %q, %q", token, why)
	}
	if token, _ := as("ZN_AGENT_TOKEN_FILE=", "HOME="+home, keys); token != "home-token" {
		t.Errorf("the person's file: %q", token)
	}
	if token, _ := as("ZN_AGENT_TOKEN_FILE=", "HOME="+r.base+"/nobody", keys); token != "keychain-token" {
		t.Errorf("the keychain: %q", token)
	}
	if token, why := as("ZN_AGENT_TOKEN_FILE=", "HOME="+r.base+"/nobody", "PATH="+r.base+"/no-keys"); token != "" || !strings.HasPrefix(why, "no agent credential") {
		t.Errorf("nowhere: %q, %q", token, why)
	}
	got := r.in(r.main, []string{"ZN_AGENT_TOKEN_FILE=" + r.base + "/none"}, "c0010", "--cli", "claude")
	r.expect(got, 1, "no agent credential in ")
	if len(r.drove) != 0 {
		t.Error("a CLI started with no credential")
	}
}

func TestStepEnvironment(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	r.write(r.main+"/z-nile/bin/git", "#!/bin/sh\nexec "+gittest.RealGit(t)+" \"$@\"\n")
	r.write(r.main+"/z-nile/bin/gh", "#!/bin/sh\nexit 9\n")
	r.git(r.main, "add", "-A")
	r.git(r.main, "commit", "-qm", "the wrappers")
	r.git(r.main, "push", "-q", "origin", "main")
	path := cli.EnvLookup(r.environ, "PATH")
	got := r.in(r.main, []string{"PATH=" + r.main + "/z-nile/bin:" + path, "SSH_AUTH_SOCK=/tmp/agent", "CLAUDE_CODE_SESSION_ID=mine", "GROK_SESSION_ID=mine", "GH_TOKEN=person",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.hooksPath", "GIT_CONFIG_VALUE_0=/dev/null"}, "z-design", "c0010", "--cli", "claude")
	r.expect(got, 0)
	if strings.Contains(got.out+got.err, "agent-token") || strings.Contains(r.read(r.home("c0010")+"/state.json"), "agent-token") {
		t.Error("the token was printed or kept")
	}
	if len(r.drove) != 1 {
		t.Fatalf("%d steps started", len(r.drove))
	}
	req := r.drove[0]
	home := r.home("c0010")
	for name, want := range map[string]string{
		"PATH": r.main + "/z-nile/bin:" + path, "ZN_DISPATCH": "1", "ZN_HEADLESS": "1", "ZN_DISPATCH_DIR": home, "ZN_DISPATCH_HOME": filepath.Dir(home), "ZN_REAL_GH": r.gh + "/gh",
		"ZN_CLI": "claude", "ZN_DISPATCH_CLI": "claude", "ZN_ACTOR": "agent:claude-heavy effort high", "ZN_PUBLISH_BROKER": home + "/broker",
		"GH_TOKEN": "agent-token", "GITHUB_TOKEN": "agent-token", "GH_CONFIG_DIR": home + "/gh", "GH_PROMPT_DISABLED": "1", "GIT_TERMINAL_PROMPT": "0",
		"SSH_AUTH_SOCK": "", "CLAUDE_CODE_SESSION_ID": "", "GROK_SESSION_ID": "", "KIMI_SESSION_ID": "", "ANTIGRAVITY_CONVERSATION_ID": "",
		"ZN_STAGE_DIR": r.main + "/.cache/plumbing/c0010", "ZN_STAGE_ROOT": r.main,
		"GIT_CONFIG_COUNT": "3", "GIT_CONFIG_KEY_0": "core.hooksPath", "GIT_CONFIG_KEY_1": "credential.helper", "GIT_CONFIG_VALUE_1": "", "GIT_CONFIG_KEY_2": "credential.helper",
	} {
		if value := cli.EnvLookup(req.Env, name); value != want {
			t.Errorf("%s is %q, want %q", name, value, want)
		}
	}
	if real := cli.EnvLookup(req.Env, "ZN_REAL_GIT"); real == "" || strings.Contains(real, "z-nile/bin") {
		t.Errorf("the real git is %q", real)
	}
	if helper := cli.EnvLookup(req.Env, "GIT_CONFIG_VALUE_2"); !strings.Contains(helper, "$ZN_AGENT_GH_TOKEN") || strings.Contains(helper, "agent-token") {
		t.Errorf("git's credential helper is %q", helper)
	}
	if cli.EnvLookup(req.Env, "ZN_PUBLISH_TOKEN") == "" || req.Cwd != r.main || req.Cap != 5000 || req.StallSeconds != 60 {
		t.Errorf("the request: %+v", req)
	}
}

func TestBroker(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sha := strings.Repeat("a", 40)
	write("1.req", `{"token":"run","sha":"`+sha+`"}`)
	write("2.req", `{"token":"another","sha":"`+sha+`"}`)
	write("3.req", `{"token":"run","sha":"main"}`)
	write("4.req", `not json`)
	write("5.tmp", `{"token":"run","sha":"`+sha+`"}`)
	var pushed []string
	push := func(req publish.BrokerRequest) publish.BrokerResult {
		pushed = append(pushed, req.SHA)
		return publish.BrokerResult{OK: true, Message: "pushed"}
	}
	serveBroker(dir, "run", push)
	serveBroker(dir, "run", push) // each request is answered once
	serveBroker(filepath.Join(dir, "none"), "run", push)
	want := map[string]string{
		"1.res": `{"ok":true,"message":"pushed"}`, "2.res": `{"ok":false,"message":"the request is not this dispatcher's (its run token differs)"}`,
		"3.res": `{"ok":false,"message":"the request does not parse"}`, "4.res": `{"ok":false,"message":"the request does not parse"}`,
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != len(want)+1 || !slices.Equal(pushed, []string{sha}) {
		t.Errorf("%d files, pushed %v", len(entries), pushed)
	}
	for name, text := range want {
		if raw, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(raw) != text {
			t.Errorf("%s: %s, %v", name, raw, err)
		}
	}
	write("6.req", `{"token":"","sha":"`+sha+`"}`)
	serveBroker(dir, "", push)
	if len(pushed) != 1 {
		t.Error("a run with no token answered a request with none")
	}

	r := newRig(t, nil)
	d := r.dispatcher()
	ask := func(name, want string, ok bool, sha string) {
		t.Helper()
		r.git(r.main, "fetch", "-q", r.other, sha)
		before := r.git(r.origin, "rev-parse", "main")
		got, said := d.brokerPush(sha)
		if got != ok || !strings.Contains(said, want) {
			t.Errorf("%s: %v %q, want %v %q", name, got, said, ok, want)
		}
		if after := r.git(r.origin, "rev-parse", "main"); (after == sha) != ok || !ok && after != before {
			t.Errorf("%s: main is at %s", name, after)
		}
	}
	old := r.git(r.other, "rev-parse", "origin/main")
	ask("tracker state", "pushed", true, r.change("origin/main", map[string]string{items + "c0010/notes.md": "x\n"}))
	ask("code", "pushes only tracker state to main", false, r.change("origin/main", map[string]string{"demo/src/m.luau": "return 2\n"}))
	ask("a reviewed check", "c0011/check.sh", false, r.change("origin/main", map[string]string{items + "c0011/check.sh": "true\n"}))
	ask("one commit behind main", "is not a fast-forward of main", false, r.change(old, map[string]string{items + "c0010/more.md": "x\n"}))
	below := r.change("origin/main", map[string]string{"demo/src/m.luau": "return 2\n"})
	r.git(r.other, "checkout", "-q", "--detach", below)
	r.write(r.other+"/demo/src/m.luau", "return 1\n")
	r.git(r.other, "commit", "-qam", "undone")
	ask("code a later commit undoes", "commit by commit", false, r.git(r.other, "rev-parse", "HEAD"))
}

func TestVetMainBindCommit(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		".trackers/demo/rafts/active/R0091/R0091.md":  "---\nid: R0091\ntype: chore\ntitle: bind-guard\nslug: bind-guard\nissues: [c0091]\nstatus: active-a-b-c\n---\n",
		".trackers/demo/issues/active/c0091/c0091.md": "---\nid: c0091\ntype: chore\ntitle: Bind guard item\nslug: bind-guard-item\nraft: R0091\nstatus: active-a-b-c\n---\n",
	})
	d := r.dispatcher()
	expectWhy(t, "initial main", need[string](t, "vetMain")(d.vetMain()), "")

	// Valid sibling bind merge commit with post-finish sync merge.
	r.git(r.other, "fetch", "-q", "origin", "main")
	r.git(r.other, "checkout", "-q", "-B", "layer-r0091", "FETCH_HEAD")
	r.write(filepath.Join(r.other, "demo/src/ok.luau"), "return 1\n")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "c0091: Bind guard item")
	finSHA := r.git(r.other, "rev-parse", "HEAD")
	r.write(filepath.Join(r.other, ".trackers/demo/rafts/active/R0091/trace.md"), "# Trace\n\nCommit: "+finSHA+"\n")
	r.write(filepath.Join(r.other, ".trackers/demo/rafts/active/R0091/final-review-001.md"), "# Final\n\nVerdict: approve\n")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "R0091: trace and review")
	topSHA := r.git(r.other, "rev-parse", "HEAD")

	r.git(r.other, "checkout", "-q", "-B", "main", "FETCH_HEAD")
	r.git(r.other, "merge", "-q", "--no-ff", "--no-commit", topSHA)
	if err := os.MkdirAll(filepath.Join(r.other, ".trackers/demo/issues/done"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(r.other, ".trackers/demo/rafts/done"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.git(r.other, "mv", ".trackers/demo/issues/active/c0091", ".trackers/demo/issues/done/c0091")
	r.git(r.other, "mv", ".trackers/demo/rafts/active/R0091", ".trackers/demo/rafts/done/R0091")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "R0091: bind c0091\n\nVerdict: approve\nTrace: .trackers/demo/rafts/done/R0091/trace.md\n")
	r.git(r.other, "push", "-q", "origin", "HEAD:main")
	expectWhy(t, "valid sibling bind", need[string](t, "vetMain")(d.vetMain()), "")

	// 1-parent direct push with bind subject still trips.
	r.write(filepath.Join(r.other, "demo/src/rogue.luau"), "return 2\n")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "R0091: bind c0091\n\nVerdict: approve\nTrace: .trackers/demo/rafts/done/R0091/trace.md\n")
	r.git(r.other, "push", "-q", "origin", "HEAD:main")
	expectWhy(t, "forged 1-parent bind", need[string](t, "vetMain")(d.vetMain()), "is not tracker state")
}

func TestVetMainBindMultiOrderAndEmergent(t *testing.T) {
	t.Parallel()
	seed := map[string]string{
		".trackers/demo/rafts/active/R0092/R0092.md":  "---\nid: R0092\ntype: chore\ntitle: order-raft\nslug: order-raft\nissues: [c0092, c0093]\nstatus: active-a-b-c\n---\n",
		".trackers/demo/issues/active/c0092/c0092.md": "---\nid: c0092\ntype: chore\ntitle: Order first\nslug: order-first\nraft: R0092\nstatus: active-a-b-c\n---\n",
		".trackers/demo/issues/active/c0093/c0093.md": "---\nid: c0093\ntype: chore\ntitle: Order second\nslug: order-second\nraft: R0092\nstatus: active-a-b-c\n---\n",
		".trackers/demo/rafts/active/R0093/R0093.md":  "---\nid: R0093\ntype: chore\ntitle: em-after\nslug: em-after\nissues: [c0094]\nstatus: active-a-b-c\n---\n",
		".trackers/demo/issues/active/c0094/c0094.md": "---\nid: c0094\ntype: chore\ntitle: Base after\nslug: base-after\nraft: R0093\nstatus: active-a-b-c\n---\n",
		".trackers/demo/rafts/active/R0094/R0094.md":  "---\nid: R0094\ntype: chore\ntitle: em-before\nslug: em-before\nissues: [c0095]\nstatus: active-a-b-c\n---\n",
		".trackers/demo/issues/active/c0095/c0095.md": "---\nid: c0095\ntype: chore\ntitle: Base before\nslug: base-before\nraft: R0094\nstatus: active-a-b-c\n---\n",
		".trackers/demo/rafts/active/R0095/R0095.md":  "---\nid: R0095\ntype: chore\ntitle: foreign-raft\nslug: foreign-raft\nissues: [c0096]\nstatus: active-a-b-c\n---\n",
		".trackers/demo/issues/active/c0096/c0096.md": "---\nid: c0096\ntype: chore\ntitle: Own item\nslug: own-item\nraft: R0095\nstatus: active-a-b-c\n---\n",
		".trackers/demo/issues/active/c0097/c0097.md": "---\nid: c0097\ntype: chore\ntitle: Foreign item\nslug: foreign-item\nraft: R0099\nemergent: true\nstatus: active-a-b-c\n---\n",
	}

	type member struct {
		id, title, src string
		createDoc      string
	}
	pushBind := func(t *testing.T, r *rig, raftID string, members []member) {
		t.Helper()
		r.git(r.other, "fetch", "-q", "origin", "main")
		r.git(r.other, "checkout", "-q", "-B", "layer-"+raftID, "FETCH_HEAD")
		var ids []string
		for _, m := range members {
			ids = append(ids, m.id)
			if m.createDoc != "" {
				r.write(filepath.Join(r.other, ".trackers/demo/issues/active/"+m.id+"/"+m.id+".md"), m.createDoc)
			}
			r.write(filepath.Join(r.other, m.src), "return 1\n")
			r.git(r.other, "add", "-A")
			r.git(r.other, "commit", "-q", "-m", m.id+": "+m.title)
		}
		finSHA := r.git(r.other, "rev-parse", "HEAD")
		r.write(filepath.Join(r.other, ".trackers/demo/rafts/active/"+raftID+"/trace.md"), "# Trace\n\nCommit: "+finSHA+"\n")
		r.write(filepath.Join(r.other, ".trackers/demo/rafts/active/"+raftID+"/final-review-001.md"), "# Final\n\nVerdict: approve\n")
		r.git(r.other, "add", "-A")
		r.git(r.other, "commit", "-q", "-m", raftID+": trace and review")
		topSHA := r.git(r.other, "rev-parse", "HEAD")

		r.git(r.other, "checkout", "-q", "-B", "main", "FETCH_HEAD")
		r.git(r.other, "merge", "-q", "--no-ff", "--no-commit", topSHA)
		if err := os.MkdirAll(filepath.Join(r.other, ".trackers/demo/issues/done"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(r.other, ".trackers/demo/rafts/done"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, m := range members {
			r.git(r.other, "mv", ".trackers/demo/issues/active/"+m.id, ".trackers/demo/issues/done/"+m.id)
		}
		r.git(r.other, "mv", ".trackers/demo/rafts/active/"+raftID, ".trackers/demo/rafts/done/"+raftID)
		r.git(r.other, "add", "-A")
		msg := raftID + ": bind " + strings.Join(ids, ", ") + "\n\nVerdict: approve\nTrace: .trackers/demo/rafts/done/" + raftID + "/trace.md\n"
		r.git(r.other, "commit", "-q", "-m", msg)
		r.git(r.other, "push", "-q", "origin", "HEAD:main")
	}

	cases := []struct {
		name    string
		raftID  string
		members []member
		want    string
	}{
		{
			name:   "subject order differs from issues",
			raftID: "R0092",
			members: []member{
				{id: "c0093", title: "Order second", src: "demo/src/o2.luau"},
				{id: "c0092", title: "Order first", src: "demo/src/o1.luau"},
			},
		},
		{
			name:   "emergent member after listed",
			raftID: "R0093",
			members: []member{
				{id: "c0094", title: "Base after", src: "demo/src/ea1.luau"},
				{id: "d0094", title: "Emergent after", src: "demo/src/ea2.luau",
					createDoc: "---\nid: d0094\ntype: defect\ntitle: Emergent after\nslug: em-a\nraft: R0093\nemergent: true\nstatus: active-a-b-c\n---\n"},
			},
		},
		{
			name:   "emergent member before listed",
			raftID: "R0094",
			members: []member{
				{id: "d0095", title: "Emergent before", src: "demo/src/eb1.luau",
					createDoc: "---\nid: d0095\ntype: defect\ntitle: Emergent before\nslug: em-b\nraft: R0094\nemergent: true\nstatus: active-a-b-c\n---\n"},
				{id: "c0095", title: "Base before", src: "demo/src/eb2.luau"},
			},
		},
		{
			name:   "member naming another raft",
			raftID: "R0095",
			members: []member{
				{id: "c0096", title: "Own item", src: "demo/src/f1.luau"},
				{id: "c0097", title: "Foreign item", src: "demo/src/f2.luau"},
			},
			want: "is not tracker state",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, seed)
			d := r.dispatcher()
			expectWhy(t, "initial main", need[string](t, "vetMain")(d.vetMain()), "")
			pushBind(t, r, tc.raftID, tc.members)
			expectWhy(t, tc.name, need[string](t, "vetMain")(d.vetMain()), tc.want)
		})
	}
}

func TestBrokerRefusesValidBindCommit(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		".trackers/demo/rafts/active/R0091/R0091.md":  "---\nid: R0091\ntype: chore\ntitle: bind-broker\nslug: bind-broker\nissues: [c0091]\nstatus: active-a-b-c\n---\n",
		".trackers/demo/issues/active/c0091/c0091.md": "---\nid: c0091\ntype: chore\ntitle: Bind broker item\nslug: bind-broker-item\nraft: R0091\nstatus: active-a-b-c\n---\n",
	})
	d := r.dispatcher()
	beforeMain := r.git(r.origin, "rev-parse", "main")

	// Build a verifier-valid 2-parent bind commit in r.other without pushing it to origin.
	r.git(r.other, "fetch", "-q", "origin", "main")
	r.git(r.other, "checkout", "-q", "-B", "layer-r0091", "FETCH_HEAD")
	r.write(filepath.Join(r.other, "demo/src/broker_bind.luau"), "return 1\n")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "c0091: Bind broker item")
	finSHA := r.git(r.other, "rev-parse", "HEAD")
	r.write(filepath.Join(r.other, ".trackers/demo/rafts/active/R0091/trace.md"), "# Trace\n\nCommit: "+finSHA+"\n")
	r.write(filepath.Join(r.other, ".trackers/demo/rafts/active/R0091/final-review-001.md"), "# Final\n\nVerdict: approve\n")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "R0091: trace and review")
	topSHA := r.git(r.other, "rev-parse", "HEAD")

	r.git(r.other, "checkout", "-q", "-B", "main", "FETCH_HEAD")
	r.git(r.other, "merge", "-q", "--no-ff", "--no-commit", topSHA)
	if err := os.MkdirAll(filepath.Join(r.other, ".trackers/demo/issues/done"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(r.other, ".trackers/demo/rafts/done"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.git(r.other, "mv", ".trackers/demo/issues/active/c0091", ".trackers/demo/issues/done/c0091")
	r.git(r.other, "mv", ".trackers/demo/rafts/active/R0091", ".trackers/demo/rafts/done/R0091")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "R0091: bind c0091\n\nVerdict: approve\nTrace: .trackers/demo/rafts/done/R0091/trace.md\n")
	bindSHA := r.git(r.other, "rev-parse", "HEAD")

	// Fetch bindSHA into r.main and prove VetBindCommit accepts it while brokerPush still refuses it.
	r.git(r.main, "fetch", "-q", r.other, bindSHA)
	if okBind, why := trackerstate.VetBindCommit(d.inMain, bindSHA, d.registryAt); !okBind {
		t.Fatalf("expected bind commit to be verifier-valid, got: %s", why)
	}
	okPush, said := d.brokerPush(bindSHA)
	if okPush {
		t.Fatalf("brokerPush accepted a valid bind commit: %s", said)
	}
	if !strings.Contains(said, "pushes only tracker state to main") {
		t.Errorf("unexpected broker refusal: %q", said)
	}
	if afterMain := r.git(r.origin, "rev-parse", "main"); afterMain != beforeMain {
		t.Fatalf("origin/main moved from %s to %s", beforeMain, afterMain)
	}
}

func TestNestedDispatchSkipsWrappersWithoutLegacyMarker(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	r.write(r.main+"/z-nile/bin/git", "#!/usr/bin/env bash\n# git (z-nile wrapper)\nexec "+gittest.RealGit(t)+" \"$@\"\n")
	r.write(r.main+"/z-nile/bin/gh", "#!/usr/bin/env bash\n# gh (z-nile wrapper)\nexit 9\n")
	r.git(r.main, "add", "-A")
	r.git(r.main, "commit", "-qm", "post-cutover wrappers without engine dir")
	r.git(r.main, "push", "-q", "origin", "main")

	symBin := filepath.Join(r.base, "sym-bin")
	if err := os.Symlink(filepath.Join(r.main, "z-nile", "bin"), symBin); err != nil {
		t.Fatal(err)
	}
	sharedBin := filepath.Join(r.base, "shared-bin")
	if err := os.MkdirAll(sharedBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(r.main, "z-nile", "bin", "git"), filepath.Join(sharedBin, "git")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(r.main, "z-nile", "bin", "gh"), filepath.Join(sharedBin, "gh")); err != nil {
		t.Fatal(err)
	}

	path := cli.EnvLookup(r.environ, "PATH")
	got := r.in(r.main, []string{
		"PATH=" + filepath.Join(r.main, "z-nile", "bin") + ":" + symBin + ":" + sharedBin + ":" + path,
	}, "z-design", "c0010", "--cli", "claude")
	r.expect(got, 0)
	if len(r.drove) != 1 {
		t.Fatalf("%d steps started, want 1", len(r.drove))
	}
	req := r.drove[0]
	if realGit := cli.EnvLookup(req.Env, "ZN_REAL_GIT"); realGit == "" || strings.Contains(realGit, "z-nile/bin") || strings.Contains(realGit, "shared-bin") {
		t.Errorf("ZN_REAL_GIT = %q, want real git outside wrappers", realGit)
	}
	if realGH := cli.EnvLookup(req.Env, "ZN_REAL_GH"); realGH != filepath.Join(r.gh, "gh") {
		t.Errorf("ZN_REAL_GH = %q, want %q", realGH, filepath.Join(r.gh, "gh"))
	}
	if stepPath := cli.EnvLookup(req.Env, "PATH"); !strings.Contains(stepPath, sharedBin) || strings.Contains(stepPath, symBin) {
		t.Errorf("step PATH = %q: must keep sharedBin and strip symBin", stepPath)
	}
}

func TestVetMainResultPrefixAdvanceAndLatches(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()
	// Initial fetch sets mark.
	if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("initial vetMainResult = (%+v, %v)", res, err)
	}
	before := d.snapshot()
	// Push one valid tracker commit, pull main to it, then push an unverified external commit.
	good := r.push(map[string]string{items + "c0010/prefix.md": "ok\n"})
	r.git(r.main, "pull", "-q", "--ff-only")
	r.push(map[string]string{"demo/src/external.luau": "return 9\n"})

	// tripwire advances d.guard.mark across good, accepts HEAD at good, and returns vetPausedMain (not vetTripwire).
	res, err := d.tripwire(before)
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != vetPausedMain {
		t.Fatalf("tripwire = %+v, want vetPausedMain", res)
	}
	if d.guard.mark != good {
		t.Fatalf("d.guard.mark = %s, want %s", d.guard.mark, good)
	}

	// Ensure begin() does not overwrite outcomeLost when origin is unreachable.
	offline := r.origin + ".offline"
	if err := os.Rename(r.origin, offline); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Rename(offline, r.origin) }()
	st := &State{ID: "c0010", Dir: r.home("c0010"), Outcome: outcomeLost, Detail: "its dispatcher died mid-step"}
	code, stopped, err := d.begin(st)
	if err != nil || !stopped || code != 1 {
		t.Fatalf("begin(lost) = (%d, %v, %v), want (1, true, nil)", code, stopped, err)
	}
	if st.Outcome != outcomeLost || st.Detail != "its dispatcher died mid-step" {
		t.Fatalf("begin(lost) mutated state: %+v", st)
	}
}

func TestVetMainResultAcceptsLiveWatchMapMissChoreAndBrokerRefuses(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		".trackers/next": "issue 655 copper-walrus\nraft 330 copper-walrus\n",
	})
	d := r.dispatcher()
	if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("initial vetMainResult = (%+v, %v)", res, err)
	}
	stubMapMiss := "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: every watch file is sound\" \"$ZN_ROOT/zn\" watch-check\nfinish\n"
	choreDoc := "---\nid: c0655\ntype: chore\ntitle: Watch map missed source files\nslug: watch-map-miss\nraft: \ndepends_on: []\ntributary: gate\nemergent: false\ndesign: draft\ncreated: 2026-12-19\nstatus: backlog\n---\n\n# c0655: Watch map missed source files\n"
	r.git(r.other, "fetch", "-q", "origin", "main")
	r.git(r.other, "checkout", "-q", "-B", "wn-live", "FETCH_HEAD")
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
	write(items+"c0655/c0655.md", choreDoc, 0o644)
	write(items+"c0655/check.sh", stubMapMiss, 0o755)
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "watch-net: extend the map for a missed failure")
	sha := r.git(r.other, "rev-parse", "HEAD")

	// Broker still refuses the live watch-net repair commit.
	r.git(r.main, "fetch", "-q", r.other, sha)
	if okPush, said := d.brokerPush(sha); okPush || !strings.Contains(said, "pushes only tracker state to main") {
		t.Fatalf("brokerPush = (%v, %q), want refusal", okPush, said)
	}
	// vetMainResult accepts it once it arrives on origin/main.
	r.git(r.other, "push", "-q", "origin", "HEAD:main")
	if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("vetMainResult(live watch-map-miss) = (%+v, %v), want vetOK", res, err)
	}
}

func TestStagedRePrepAndRaftAndFastForwardPastPause(t *testing.T) {
	t.Parallel()
	prepDoc := func(id, design, status, raft, body string) string {
		return "---\nid: " + id + "\ntype: chore\ntitle: Item " + id + "\nslug: item-" + id + "\nraft: " + raft +
			"\ndepends_on: []\nemergent: false\ndesign: " + design + "\ncreated: 2026-12-20\nidea: challenged\nrisk: normal\nstatus: " + status +
			"\n---\n\n# " + id + "\n\n" + body + "\n"
	}
	raftDoc := func(id, design, status, issues string) string {
		return "---\nid: " + id + "\ntype: chore\ntitle: Raft " + id + "\nslug: raft-" + id + "\nsingle: false\nissues: [" + issues +
			"]\ntributary: demo\ndesign: " + design + "\ncreated: 2026-12-20\nstatus: " + status +
			"\n---\n\n# " + id + "\n\n## Theme\nOne.\n\n## Order & dependencies\n1. first\n"
	}
	seed := map[string]string{
		"z-nile/templates/raft/check.sh":  raftTmpl,
		items + "c0010/c0010.md":          prepDoc("c0010", "ready", "prepared-a-b-c", "", "target"),
		items + "c0010/check.sh":          "#!/usr/bin/env bash\nfinish\n",
		items + "c0010/acceptance/a.luau": "--!strict\nreturn 1\n",
		items + "c0011/c0011.md":          prepDoc("c0011", "ready", "prepared-d-e-f", "", "other"),
		items + "c0011/check.sh":          "#!/usr/bin/env bash\nfinish\n",
		items + "c0011/acceptance/a.luau": "--!strict\nreturn 1\n",
		rafts + "R0020/R0020.md":          raftDoc("R0020", "draft", "preparing-g-h-i", ""),
		rafts + "R0020/check.sh":          raftCheckR20,
	}
	pushMsg := func(t *testing.T, r *rig, msg string, files map[string]string, modes map[string]os.FileMode) string {
		t.Helper()
		r.git(r.other, "fetch", "-q", "origin", "main")
		r.git(r.other, "checkout", "-q", "-B", "d0719-unit", "FETCH_HEAD")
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

	t.Run("concurrent staged re-prep and raft", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, seed)
		d := r.dispatcher()
		d.guard.target = "c0010"
		if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
			t.Fatalf("initial = (%+v, %v)", res, err)
		}
		pushMsg(t, r, "tracker: prep c0011", map[string]string{
			items + "c0011/c0011.md":          prepDoc("c0011", "ready", "prepared-d-e-f", "", "other v2"),
			items + "c0011/acceptance/a.luau": "--!strict\nreturn 2\n",
		}, nil)
		if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
			t.Fatalf("re-prep c0011 = (%+v, %v), want vetOK", res, err)
		}
		pushMsg(t, r, "tracker: raft R0020", map[string]string{
			rafts + "R0020/R0020.md":                 raftDoc("R0020", "ready", "prepared-g-h-i", "c0011"),
			rafts + "R0020/check.sh":                 "#!/usr/bin/env bash\n# R0020 of z-nile\ncheck \"RC0: the layers pass\" true\ncheck \"RC1: ok\" true\nfinish\n",
			rafts + "R0020/acceptance/rc1.spec.luau": "--!strict\n",
			items + "c0011/c0011.md":                 prepDoc("c0011", "ready", "prepared-d-e-f", "R0020", "other v2"),
			items + "c0011/provenance.md":            "# Provenance: c0011\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-20 06:00 | rafted | agent:test effort high | raft=R0020 |\n",
		}, map[string]os.FileMode{rafts + "R0020/check.sh": 0o755})
		if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
			t.Fatalf("raft R0020 = (%+v, %v), want vetOK", res, err)
		}
	})

	t.Run("fast-forward past paused commit", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, seed)
		d := r.dispatcher()
		if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
			t.Fatalf("initial = (%+v, %v)", res, err)
		}
		before := d.snapshot()
		paused := pushMsg(t, r, "unverified", map[string]string{"demo/src/bad.luau": "return 9\n"}, nil)
		pushMsg(t, r, "tracker: note", map[string]string{items + "c0011/notes.md": "ok\n"}, nil)
		r.git(r.main, "pull", "-q", "--ff-only")
		res, err := d.tripwire(before)
		if err != nil {
			t.Fatal(err)
		}
		if res.Kind != vetPausedMain || res.pausedSHA != paused || d.guard.mark != before.head {
			t.Fatalf("tripwire = %+v (mark=%s), want vetPausedMain at %s with mark=%s", res, d.guard.mark, paused, before.head)
		}
	})

	t.Run("side-branch second-parent HEAD rejected", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, seed)
		dSide := r.dispatcher()
		if res, err := dSide.vetMainResult(); err != nil || res.Kind != vetOK {
			t.Fatalf("dSide initial = (%+v, %v)", res, err)
		}
		beforeSide := dSide.snapshot()
		pausedSide := pushMsg(t, r, "unverified side base", map[string]string{"demo/src/bad2.luau": "return 10\n"}, nil)
		r.git(r.other, "checkout", "-q", "-B", "side-branch", pausedSide)
		r.write(filepath.Join(r.other, items+"c0011/side.md"), "side tracker\n")
		r.git(r.other, "add", "-A")
		r.git(r.other, "commit", "-q", "-m", "tracker: side")
		sideCommit := r.git(r.other, "rev-parse", "HEAD")
		r.git(r.other, "checkout", "-q", "-B", "main-next", pausedSide)
		r.write(filepath.Join(r.other, items+"c0011/main-next.md"), "main tracker\n")
		r.git(r.other, "add", "-A")
		r.git(r.other, "commit", "-q", "-m", "tracker: main next")
		r.git(r.other, "merge", "-q", "--no-ff", "-m", "merge side", sideCommit)
		r.git(r.other, "push", "-q", "origin", "HEAD:main")
		r.git(r.main, "fetch", "-q", "origin", sideCommit)
		r.git(r.main, "checkout", "-q", "--detach", sideCommit)
		if res, err := dSide.tripwire(beforeSide); err != nil || res.Kind != vetTripwire {
			t.Fatalf("side-branch second-parent HEAD = (%+v, %v), want vetTripwire", res, err)
		}
	})

	t.Run("offline local forward HEAD rejected", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, seed)
		offline := r.origin + ".offline"
		if err := os.Rename(r.origin, offline); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Rename(offline, r.origin) }()
		dOff := r.dispatcher()
		beforeOff := dOff.snapshot()
		r.write(filepath.Join(r.main, "demo/src/local.luau"), "return 1\n")
		r.git(r.main, "add", "-A")
		r.git(r.main, "commit", "-qm", "local while offline")
		if res, err := dOff.tripwire(beforeOff); err != nil || res.Kind != vetTripwire {
			t.Fatalf("offline local HEAD = (%+v, %v), want vetTripwire", res, err)
		}
	})
}

func TestTripwireStateIsolationAndViolations(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()
	if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("initial vetMainResult = (%+v, %v)", res, err)
	}

	// 1. Jailed step with external dirtiness and zero violations warns distinctly and continues.
	stateDir := filepath.Join(r.base, "state-jailed")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	before := d.snapshot()
	start := time.Now().UTC()
	r.write(filepath.Join(r.main, "demo/src/external.luau"), "return 9\n")
	res, err := d.tripwireState(before, stateDir, start, true)
	if err != nil || res.Kind != vetOK {
		t.Fatalf("jailed external dirtiness = (%+v, %v), want vetOK", res, err)
	}
	trail := r.read(filepath.Join(stateDir, trailFile))
	if !strings.Contains(trail, "external main-checkout change observed during jailed step") {
		t.Errorf("trail missing distinct external dirtiness warning: %q", trail)
	}
	_ = os.Remove(filepath.Join(r.main, "demo/src/external.luau"))

	// 2. Unjailed step with external dirtiness fails closed.
	r.write(filepath.Join(r.main, "demo/src/external.luau"), "return 9\n")
	if res, err := d.tripwireState(before, stateDir, start, false); err != nil || res.Kind != vetTripwire {
		t.Fatalf("unjailed external dirtiness = (%+v, %v), want vetTripwire", res, err)
	}
	_ = os.Remove(filepath.Join(r.main, "demo/src/external.luau"))

	// 3. Self-reverting violation with clean status trips.
	if err := dispatch.AppendViolation(stateDir, dispatch.Violation{Source: "post-edit", Action: "edit", Path: "/main/victim.txt"}); err != nil {
		t.Fatal(err)
	}
	if res, err := d.tripwireState(before, stateDir, start, true); err != nil || res.Kind != vetTripwire || !strings.Contains(res.Detail, "post-edit") {
		t.Fatalf("self-reverting violation = (%+v, %v), want vetTripwire naming post-edit", res, err)
	}

	// 4. Nested child violation trips parent; gh/ and broker/ are skipped.
	nestedDir := filepath.Join(stateDir, "nested", "zz-review")
	if err := dispatch.AppendViolation(nestedDir, dispatch.Violation{Source: "wrap-git", Action: "reset", Path: "/main"}); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(stateDir, dispatch.ViolationsFile))
	if res, err := d.tripwireState(before, stateDir, start, true); err != nil || res.Kind != vetTripwire || !strings.Contains(res.Detail, "wrap-git") {
		t.Fatalf("nested violation = (%+v, %v), want vetTripwire naming wrap-git", res, err)
	}

	// 5. Malformed JSON and empty/unparseable timestamp fail closed.
	clearViolations(stateDir)
	r.write(filepath.Join(stateDir, dispatch.ViolationsFile), "{corrupt\n")
	if res, err := d.tripwireState(before, stateDir, start, true); err != nil || res.Kind != vetTripwire {
		t.Fatalf("malformed violations.jsonl = (%+v, %v), want vetTripwire", res, err)
	}
	clearViolations(stateDir)
	r.write(filepath.Join(stateDir, dispatch.ViolationsFile), `{"when":"","source":"post-edit","action":"edit","path":"/x"}`+"\n")
	if res, err := d.tripwireState(before, stateDir, start, true); err != nil || res.Kind != vetTripwire {
		t.Fatalf("empty when timestamp = (%+v, %v), want vetTripwire", res, err)
	}
	clearViolations(stateDir)
	r.write(filepath.Join(stateDir, dispatch.ViolationsFile), `{"when":"not-a-time","source":"post-edit","action":"edit","path":"/x"}`+"\n")
	if res, err := d.tripwireState(before, stateDir, start, true); err != nil || res.Kind != vetTripwire {
		t.Fatalf("bad when timestamp = (%+v, %v), want vetTripwire", res, err)
	}

	// 6. Old record strictly before attemptStart is ignored.
	clearViolations(stateDir)
	old := start.Add(-10 * time.Second).UTC().Format(time.RFC3339Nano)
	if err := dispatch.AppendViolation(stateDir, dispatch.Violation{When: old, Source: "post-edit", Action: "edit", Path: "/old"}); err != nil {
		t.Fatal(err)
	}
	if res, err := d.tripwireState(before, stateDir, start, true); err != nil || res.Kind != vetOK {
		t.Fatalf("stale violation before attemptStart = (%+v, %v), want vetOK", res, err)
	}

	// 7. clearViolations removes nested corrupt files but skips gh/ and broker/.
	r.write(filepath.Join(nestedDir, dispatch.ViolationsFile), "{stale\n")
	r.write(filepath.Join(stateDir, "gh", dispatch.ViolationsFile), "keep\n")
	r.write(filepath.Join(stateDir, "broker", dispatch.ViolationsFile), "keep\n")
	clearViolations(stateDir)
	if _, err := os.Stat(filepath.Join(nestedDir, dispatch.ViolationsFile)); !os.IsNotExist(err) {
		t.Error("nested stale violations.jsonl was not cleared")
	}
	if _, err := os.Stat(filepath.Join(stateDir, "gh", dispatch.ViolationsFile)); err != nil {
		t.Error("gh/violations.jsonl should have been preserved")
	}
	if _, err := os.Stat(filepath.Join(stateDir, "broker", dispatch.ViolationsFile)); err != nil {
		t.Error("broker/violations.jsonl should have been preserved")
	}

	// 8. Jailed step with external dirtiness still checks originConfig and HEAD.
	r.write(filepath.Join(r.main, "demo/src/external.luau"), "return 9\n")
	r.git(r.main, "remote", "set-url", "origin", r.other)
	if res, err := d.tripwireState(before, stateDir, start, true); err != nil || res.Kind != vetTripwire || !strings.Contains(res.Detail, "origin's configuration") {
		t.Fatalf("jailed step skipped originConfig check: (%+v, %v)", res, err)
	}
}

func TestPrewarmTestPoolGuards(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	marker := filepath.Join(r.base, "znlive.called")
	fakeZnlive := filepath.Join(r.main, ".cache", "bin", "znlive")
	r.write(fakeZnlive, "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '"+marker+"'\nexit 0\n")
	if err := os.Chmod(fakeZnlive, 0o755); err != nil {
		t.Fatal(err)
	}
	r.write(filepath.Join(r.main, "z-nile", "lib", "fence.sh"), "pickman_checking() { if [ -n \"${PICKMAN_TEST_JAIL:-}\" ]; then echo jailed; else echo free; fi; }\n")

	makeRun := func(extra ...string) *modelRun {
		d := r.dispatcher()
		d.env.Environ = append(append([]string{}, r.environ...), extra...)
		return &modelRun{dispatcher: d}
	}

	if got := makeRun().shouldPrewarmTestPool(""); got {
		t.Error("empty profile should skip pre-warm")
	}
	if got := makeRun("ZN_LIVE=off").shouldPrewarmTestPool("(version 1)(allow default)"); got {
		t.Error("ZN_LIVE=off should skip pre-warm")
	}
	if got := makeRun("ZN_TEST_POOL=off").shouldPrewarmTestPool("(version 1)(allow default)"); got {
		t.Error("ZN_TEST_POOL=off should skip pre-warm")
	}
	if got := makeRun("PICKMAN_TEST_JAIL=1").shouldPrewarmTestPool("(version 1)(allow default)"); got {
		t.Error("doctor.Checking (PICKMAN_TEST_JAIL=1) should skip pre-warm")
	}

	if runtime.GOOS != "darwin" {
		if got := makeRun("ZN_LIVE=on", "ZN_TEST_POOL=on").shouldPrewarmTestPool("(version 1)(allow default)"); got {
			t.Error("non-darwin should skip pre-warm")
		}
		return
	}

	// Build a clean env without ZN_LIVE/ZN_TEST_POOL=off or PICKMAN_TEST_JAIL/check-run markers.
	var cleanEnv []string
	for _, kv := range r.environ {
		if strings.HasPrefix(kv, "ZN_LIVE=") || strings.HasPrefix(kv, "ZN_TEST_POOL=") ||
			strings.HasPrefix(kv, "PICKMAN_TEST_JAIL=") || strings.HasPrefix(kv, "PICKMAN_TEST_FENCE=") {
			continue
		}
		cleanEnv = append(cleanEnv, kv)
	}
	d := r.dispatcher()
	d.env.Environ = cleanEnv
	mr := &modelRun{dispatcher: d}
	if !mr.shouldPrewarmTestPool("(version 1)(allow default)") {
		t.Fatalf("expected macOS eligible run to pre-warm test pool")
	}
	mr.prewarmTestPool()
	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("fake znlive was not invoked: %v", err)
	}
	if strings.TrimSpace(string(got)) != "pool-status --autostart" {
		t.Fatalf("fake znlive args = %q, want %q", strings.TrimSpace(string(got)), "pool-status --autostart")
	}
}

func TestVetMainAcceptsApprovalRulesCommit(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()
	if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("initial vetMainResult = (%+v, %v)", res, err)
	}
	validTOML := "version = 1\n\n[[rule]]\nid = \"chore-easy\"\nstatus = \"approved\"\ntype = [\"chore\"]\nrisk = [\"easy\"]\napproved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"\n"
	root := filepath.Dir(strings.TrimSuffix(items, "/"))
	rulesPath := filepath.Join(r.other, root, "approval-rules.toml")
	r.write(rulesPath, validTOML)
	if err := os.Chmod(rulesPath, 0o644); err != nil {
		t.Fatal(err)
	}
	r.git(r.other, "add", root+"/approval-rules.toml")
	r.git(r.other, "commit", "-qm", "tracker: approve-rule chore-easy approve")
	r.git(r.other, "push", "-q", "origin", "main")
	if res, err := d.vetMainResult(); err != nil || res.Kind != vetOK {
		t.Fatalf("valid approval-rules commit paused main: (%+v, %v)", res, err)
	}

	r.write(rulesPath, "version = 9\n")
	if err := os.Chmod(rulesPath, 0o644); err != nil {
		t.Fatal(err)
	}
	r.git(r.other, "add", root+"/approval-rules.toml")
	r.git(r.other, "commit", "-qm", "tracker: approve-rule chore-easy approve")
	r.git(r.other, "push", "-q", "origin", "main")
	if res, err := d.vetMainResult(); err != nil || res.Kind != vetPausedMain {
		t.Fatalf("invalid approval-rules commit should pause main, got (%+v, %v)", res, err)
	}
}
