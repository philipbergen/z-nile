package dispatch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/dispatch"
	"znile/internal/gittest"
	"znile/internal/modelstep"
)

const (
	items = ".trackers/z-nile/issues/"
	rafts = ".trackers/z-nile/rafts/"

	registryText = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n"
	modelsText   = `[dispatch]
auto_merge = ["prep"]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
light = { model = "claude-light", effort = "medium" }
heavy = { model = "claude-heavy", effort = "high" }
[clis.grok]
light = { model = "grok-light", effort = "high" }
[activities.idea]
max_tokens = 500000
all = "light"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
[activities.design-review]
max_tokens = 500000
all = "heavy"
[activities.raft]
max_tokens = 500000
all = "heavy"
[activities.raft-review]
max_tokens = 500000
all = "heavy"
[activities.code]
max_tokens = 500000
all = "heavy"
[activities.final-review]
max_tokens = 500000
all = "heavy"
[activities.approve]
max_tokens = 500000
all = "heavy"
[rounds]
idea = 1
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }
`
	checkText    = "#!/usr/bin/env bash\ncheck \"AC1: it holds\" true\nfinish\n"
	raftTmpl     = "#!/usr/bin/env bash\n# {{ID}} of {{PROJECT}}\ncheck \"RC0: the layers pass\" true\nfinish\n"
	raftCheckR20 = "#!/usr/bin/env bash\n# R0020 of z-nile\ncheck \"RC0: the layers pass\" true\nfinish\n"

	// the checkout's own ./zn, as far as a dispatcher asks it: it makes worktrees, follows main and notes every call
	znStub = `#!/bin/sh
root=$(cd "$(dirname "$0")" && pwd)
echo "$* via=${ZN_VIA:-} actor=${ZN_ACTOR:-}" >> "$ZN_LOG"
case "$1" in
worktree)
  [ ! -f "$ZN_LOG.no-worktree" ] || { echo "no worktree today" >&2; exit 1; }
  [ -d "$root/.worktree/$2" ] || git -C "$root" worktree add -q -b "$2" "$root/.worktree/$2" origin/main || exit 1
  echo "made it"; echo "$root/.worktree/$2" ;;
sync) git -C "$root" fetch -q origin && git -C "$root" merge -q --ff-only origin/main ;;
prompt) [ -f "$root/prompt-$2" ] || exit 1; echo "$root/prompt-$2" ;;
lessons) [ ! -f "$ZN_LOG.uncovered" ] || { cat "$ZN_LOG.uncovered"; exit 1; } ;;
ready) [ ! -f "$ZN_LOG.ready-fails" ] || exit 7 ;;
esac
`
	// GitHub, as far as a dispatcher asks it: what a test put in the folder GH_FAKE answers
	ghStub = `#!/bin/sh
echo "$*" >> "$GH_FAKE/log"
case "$1/$2" in
pr/view) cat "$GH_FAKE/view" 2>/dev/null || exit 1 ;;
pr/merge) [ -f "$GH_FAKE/merge.sh" ] || { echo "cannot merge" >&2; exit 1; }; sh "$GH_FAKE/merge.sh" ;;
api/*) cat "$GH_FAKE/api" 2>/dev/null || echo "[]" ;;
esac
`
)

func issueDoc(id, status, raft, design string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Item %s\nslug: item-%s\nraft: %s\ndepends_on: []\nemergent: false\ndesign: %s\ncreated: 2026-01-02\nidea: challenged\nrisk: normal\nsize: 40\nstatus: %s\n---\n\n# %s: Item %s\n\n## Open to the human\nnone\n",
		id, id, id, raft, design, status, id, id)
}

func raftDoc(id, status, issues string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Raft %s\nslug: raft-%s\nissues: [%s]\ndesign: ready\ncreated: 2026-01-03\nstatus: %s\n---\n\n# %s\n\n## Order & dependencies\n1. %s\n", id, id, id, issues, status, id, issues)
}

// rig is a throwaway repository: a bare origin, the main checkout the dispatcher runs in, and a second clone that plays everyone else.
type rig struct {
	t                         *testing.T
	base, main, origin, other string
	environ                   []string
	gh                        string // the folder the fake GitHub answers from
	znLog                     string
	drive                     func(modelstep.RunRequest) modelstep.RunResult
	drove                     []modelstep.RunRequest
	killed                    []int
	ids                       atomic.Int64
	changes                   atomic.Int64 // refs/rig/change-<n> of the commits change made
	now                       func() time.Time
	landLimit                 time.Duration // Deps.LandLimit, 0 for its default
}

// rigRewrite are the files of a built rig that name its folders by absolute path: newRig's git steps leave them so.
var rigRewrite = []string{".cache/main/.git/config", ".cache/main/.git/FETCH_HEAD", ".cache/origin.git/config", ".cache/other/.git/config"}

// newRig makes the dispatcher's fixture: main (seeded, with origin as its upstream), origin.git and a second clone, other,
// under <temp>/.cache. Rigs with the same seed are built once per test binary (gittest.Template, f0615) and copied.
func newRig(t *testing.T, more map[string]string) *rig {
	t.Helper()
	seed := rigSeed(more)
	keys := slices.Sorted(maps.Keys(seed))
	sum := sha256.New()
	for _, k := range keys {
		fmt.Fprintf(sum, "%d:%s%d:%s", len(k), k, len(seed[k]), seed[k])
	}
	root := gittest.Template(t, "rig-"+hex.EncodeToString(sum.Sum(nil)), rigRewrite, func(tb testing.TB, dir string) {
		buildRig(tb, dir+"/.cache", seed, keys)
	})
	top, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	base := top + "/.cache" // a check run starts no CLI outside one, and the fixture's worktrees have none of their own
	r := &rig{t: t, base: base, main: base + "/main", origin: base + "/origin.git", other: base + "/other", gh: base + "/gh", znLog: base + "/zn.log", now: time.Now}
	bin := r.main + "/.cache/bin"
	r.environ = modelstep.WithEnv(gittest.Env(t), map[string]string{"PATH": bin + ":" + gittest.CleanPath(), "ZN_AGENT_TOKEN_FILE": base + "/token", "ZN_LIVE": "off",
		"ZN_LOG": r.znLog, "GH_FAKE": r.gh, "ZN_DISPATCH_DIR": "", "ZN_DISPATCH_CLI": "", "ZN_CLI": "", "ZN_PUBLISH_BROKER": "", "ZN_PUBLISH_TOKEN": ""})
	return r
}

// buildRig builds a rig's folders under base: the seed committed in main, the stubs, origin.git and other.
func buildRig(tb testing.TB, base string, seed map[string]string, keys []string) {
	main, origin, other, gh := base+"/main", base+"/origin.git", base+"/other", base+"/gh"
	bin := main + "/.cache/bin"
	write := func(path, text string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			tb.Fatal(err)
		}
	}
	for _, path := range keys {
		if text := seed[path]; text != "-" { // a seeded file this test does without
			write(main+"/"+path, text)
		}
	}
	for _, name := range []string{"claude", "grok"} {
		write(bin+"/"+name, "#!/bin/sh\nexit 0\n")
	}
	write(base+"/token", "agent-token\n")
	write(gh+"/gh", ghStub)
	env := modelstep.WithEnv(gittest.Env(tb), map[string]string{"PATH": bin + ":" + gittest.CleanPath(), "ZN_LIVE": "off"})
	git := func(dir string, args ...string) { gittest.Run(tb, dir, env, args...) }
	git(main, "init", "-q", "-b", "main")
	git(main, "add", "-A")
	git(main, "commit", "-q", "-m", "seed")
	git(base, "clone", "-q", "--bare", main, origin)
	git(main, "remote", "add", "origin", origin)
	git(main, "fetch", "-q", "origin")
	git(main, "branch", "-q", "--set-upstream-to=origin/main", "main")
	git(base, "clone", "-q", origin, other)
}

// rigSeed is the rig's seeded tree: the standing files with more laid over them ("-" drops a file).
func rigSeed(more map[string]string) map[string]string {
	seed := map[string]string{
		"zn": znStub, ".gitignore": ".cache/\n.worktree/\n", ".models.toml": modelsText, "z-nile/projects.toml": registryText,
		"z-nile/templates/raft/check.sh": raftTmpl, "z-nile/lib/x.sh": "# x\n", "demo/src/m.luau": "return 1\n",
		".trackers/next": "issue 30 amber-walrus-copper\nraft 30 brisk-otter-quiet\n", ".trackers/demo/issues/.gitkeep": "",
		items + "c0010/c0010.md": issueDoc("c0010", "new-amber-walrus-copper", "", "draft"), items + "c0010/check.sh": checkText,
		items + "c0011/c0011.md": issueDoc("c0011", "prepared-quiet-lucky-otter", "", "ready"), items + "c0011/check.sh": checkText,
		items + "c0011/acceptance/ok.spec.luau": "--!strict\n",
		items + "c0012/c0012.md":                issueDoc("c0012", "prepared-jolly-indigo-mellow", "R0013", "ready"), items + "c0012/check.sh": checkText,
		rafts + "R0013/R0013.md": raftDoc("R0013", "prepared-sunny-heron-crimson", "c0012"), rafts + "R0013/check.sh": strings.NewReplacer("{{ID}}", "R0013", "{{PROJECT}}", "z-nile").Replace(raftTmpl),
	}
	maps.Copy(seed, more)
	return seed
}

func (r *rig) write(path, text string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) read(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}

func (r *rig) git(dir string, args ...string) string {
	r.t.Helper()
	return gittest.Run(r.t, dir, r.environ, args...)
}

// change commits files in the second clone on top of from; "-" as a text removes the file. One git fast-import makes the
// commit (f0643: no checkout, add or commit), kept under refs/rig/ so it stays reachable; the clone's HEAD, index and
// files are left as they are.
func (r *rig) change(from string, files map[string]string) string {
	r.t.Helper()
	r.git(r.other, "fetch", "-q", "origin")
	vars := map[string]string{}
	for _, kv := range r.environ {
		k, v, _ := strings.Cut(kv, "=")
		vars[k] = v
	}
	quote := func(p string) string {
		var b strings.Builder
		b.WriteByte('"')
		for _, c := range []byte(p) {
			switch c {
			case '"', '\\':
				b.WriteByte('\\')
				b.WriteByte(c)
			case '\n':
				b.WriteString(`\n`)
			default:
				b.WriteByte(c)
			}
		}
		b.WriteByte('"')
		return b.String()
	}
	when := fmt.Sprintf("%d +0000", time.Now().Unix()) // the clock git commit reads, not the dispatcher's
	msg := "a change\n"
	var in strings.Builder
	fmt.Fprintf(&in, "commit refs/rig/change-%d\nmark :1\n", r.changes.Add(1))
	fmt.Fprintf(&in, "author %s <%s> %s\n", vars["GIT_AUTHOR_NAME"], vars["GIT_AUTHOR_EMAIL"], when)
	fmt.Fprintf(&in, "committer %s <%s> %s\n", vars["GIT_COMMITTER_NAME"], vars["GIT_COMMITTER_EMAIL"], when)
	fmt.Fprintf(&in, "data %d\n%s\nfrom %s\n", len(msg), msg, from)
	for _, path := range slices.Sorted(maps.Keys(files)) {
		if files[path] == "-" {
			fmt.Fprintf(&in, "D %s\n", quote(path))
			continue
		}
		fmt.Fprintf(&in, "M 100755 inline %s\ndata %d\n%s\n", quote(path), len(files[path]), files[path])
	}
	in.WriteString("\nget-mark :1\n")
	cmd := exec.Command(gittest.RealGit(r.t), "fast-import", "--quiet")
	var stderr strings.Builder
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stderr = r.other, r.environ, strings.NewReader(in.String()), &stderr
	out, err := cmd.Output()
	if err != nil {
		r.t.Fatalf("git fast-import: %v\n%s", err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// push puts a change on origin's main.
func (r *rig) push(files map[string]string) string {
	r.t.Helper()
	sha := r.change("origin/main", files)
	r.git(r.other, "push", "-q", "origin", sha+":refs/heads/main")
	return sha
}

// onGitHub makes origin a GitHub address that still leads to the bare repository.
func (r *rig) onGitHub() {
	r.t.Helper()
	r.git(r.main, "config", "url."+r.origin+".insteadOf", "https://github.com/someone/something.git")
	r.git(r.main, "remote", "set-url", "origin", "https://github.com/someone/something.git")
}

func (r *rig) deps() Deps {
	return Deps{
		Now:   func() time.Time { return r.now() },
		NewID: func() string { return fmt.Sprintf("%08x-0000-4000-8000-%012x", os.Getpid(), r.ids.Add(1)) },
		Drive: func(_ context.Context, req modelstep.RunRequest) (modelstep.RunResult, string) {
			r.drove = append(r.drove, req)
			if req.OnStart != nil {
				req.OnStart(modelstep.Identity{PGID: 4242, LockFile: filepath.Join(req.StateDir, "run.lock")})
			}
			res := ended(dispatch.OutcomeOK, "done", 100)
			if r.drive != nil {
				res = r.drive(req)
			}
			return res, ""
		},
		GH:        r.gh + "/gh",
		Kill:      func(pgid int) { r.killed = append(r.killed, pgid) },
		LandLimit: r.landLimit,
	}
}

func ended(outcome modelstep.RunOutcome, detail string, tokens int) modelstep.RunResult {
	wall, cpu := 2.5, 0.5
	return modelstep.RunResult{Outcome: outcome, Detail: detail, Tokens: tokens, Wall: &wall, CPU: &cpu}
}

type said struct {
	code     int
	out, err string
}

// in runs the command in dir, with more on top of the rig's environment.
func (r *rig) in(dir string, more []string, args ...string) said {
	r.t.Helper()
	var out, err strings.Builder
	environ := r.environ
	for _, kv := range more {
		name, value, _ := strings.Cut(kv, "=")
		environ = modelstep.WithEnv(environ, map[string]string{name: value})
	}
	code := Run(context.Background(), guardutil.Env{RepoRoot: dir, Environ: environ, Stdout: &out, Stderr: &err}, args, r.deps())
	return said{code: code, out: out.String(), err: err.String()}
}

func (r *rig) run(args ...string) said { r.t.Helper(); return r.in(r.main, nil, args...) }

// expect fails the test unless the run ended with code and said each of words.
func (r *rig) expect(got said, code int, words ...string) {
	r.t.Helper()
	if got.code != code {
		r.t.Errorf("exit %d, want %d\n%s%s", got.code, code, got.out, got.err)
	}
	for _, w := range words {
		if !strings.Contains(got.out+got.err, w) {
			r.t.Errorf("%q was not said:\n%s%s", w, got.out, got.err)
		}
	}
}

func (r *rig) home(id string) string { return filepath.Join(r.main, ".cache", "dispatch", id) }

func (r *rig) state(id string) *State { return loadAt(id, r.home(id)) }

// hold takes a lock as another live process would. A program another test is starting right now holds a copy of every open file until it runs,
// so a lock just given back may take a moment.
func (r *rig) hold(path string) {
	r.t.Helper()
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if held, ok := modelstep.HoldLock(path); ok {
			r.t.Cleanup(func() { _ = held.Close() })
			return
		}
		if time.Now().After(end) {
			r.t.Fatal("no lock on " + path)
		}
	}
}

// dispatcher is one to call a part of, in the main checkout.
func (r *rig) dispatcher() *dispatcher {
	r.t.Helper()
	env := guardutil.Env{RepoRoot: r.main, Environ: r.environ, Stdout: &strings.Builder{}, Stderr: &strings.Builder{}}.Normalized()
	d := &dispatcher{ctx: context.Background(), env: env, deps: r.deps().withDefaults(), root: r.main, main: r.main,
		home: filepath.Join(r.main, ".cache", "dispatch"), locks: map[string]*os.File{}}
	r.t.Cleanup(d.end)
	return d
}

func need[T any](t *testing.T, what string) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		return v
	}
}
