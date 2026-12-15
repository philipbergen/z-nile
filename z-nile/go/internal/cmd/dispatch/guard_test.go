package dispatch

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/gittest"
	"znile/internal/modelstep"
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
	vet("code below tracker state", "is not tracker state or a pull request's merge into main")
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
		during func(*rig)
		want   string // "" when the step goes on
	}{
		"nothing":               {func(*rig) {}, ""},
		"tracker state on main": {func(r *rig) { r.push(map[string]string{items + "c0011/notes.md": "x\n"}) }, ""},
		"the checkout follows main": {func(r *rig) {
			r.push(map[string]string{items + "c0011/notes.md": "x\n"})
			r.git(r.main, "pull", "-q", "--ff-only")
		}, ""},
		"an ignored file":                {func(r *rig) { r.write(r.main+"/.cache/x", "x\n") }, ""},
		"code on main":                   {func(r *rig) { r.push(map[string]string{"demo/src/m.luau": "return 2\n"}) }, "which arrived during this run"},
		"an edit in the main checkout":   {func(r *rig) { r.write(r.main+"/demo/src/m.luau", "return 2\n") }, "the main checkout changed during the step"},
		"a new file in it":               {func(r *rig) { r.write(r.main+"/demo/new/m.luau", "return 2\n") }, "demo/new/m.luau"},
		"its HEAD moved back along main": {func(r *rig) { r.git(r.main, "reset", "-q", "--hard", "HEAD~1") }, "off origin's main"},
		"a commit in it":                 {func(r *rig) { r.git(r.main, "commit", "-q", "--allow-empty", "-m", "x") }, "off origin's main"},
		"origin repointed":               {func(r *rig) { r.git(r.main, "remote", "set-url", "origin", r.other) }, "origin's configuration changed"},
		"a second address to push to":    {func(r *rig) { r.git(r.main, "remote", "set-url", "--add", "--push", "origin", r.other) }, "origin's configuration changed"},
		"an address rewritten by a url":  {func(r *rig) { r.git(r.main, "config", "url."+r.other+".insteadOf", r.origin) }, "origin's configuration changed"},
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
			r.expect(got, 5, "TRIPWIRE: ", c.want)
			if st := r.state("c0010"); st.Outcome != "tripwire" || len(st.History) != 1 || st.History[0].Tokens != 100 {
				t.Errorf("the state: %+v", st)
			}
			r.drive = nil
			r.expect(r.run("c0010", "--cli", "claude"), 5) // every later run of the item stops until a person retries it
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
	r.write(r.main+"/z-nile/engine/wrap.luau", "")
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
	if cli.EnvLookup(req.Env, "ZN_PUBLISH_TOKEN") == "" || req.Cwd != r.main+"/.worktree/prep-item-c0010" || req.Cap != 5000 || req.StallSeconds != 60 {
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
	push := func(sha string) (bool, string) { pushed = append(pushed, sha); return true, "pushed" }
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
