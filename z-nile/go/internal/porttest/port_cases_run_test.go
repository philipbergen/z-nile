package porttest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// c0693: exact pre-d0591 and post-d0591 detail strings for dispatch/tripwire-main.
var (
	tripwireMainOldRE  = regexp.MustCompile(`main has (?:[0-9a-f]{40}|[0-9a-f]{64}): z-nile/lib/x\.sh is not tracker state \(not under a project root's folder or \.trackers/next\), which arrived during this run and is not tracker state or a pull request's merge into main`)
	tripwireMainHeadRE = regexp.MustCompile(`the main checkout's HEAD moved from (?:[0-9a-f]{40}|[0-9a-f]{64}) to (?:[0-9a-f]{40}|[0-9a-f]{64}), off origin's main`)
)

// portEngine is a small engine for the commands that read one: go-status and watch-trace, and reach-check, which refuses it.
var portEngine = map[string]string{
	"z-nile/engine/main.luau":             "--!strict\nlocal DISPATCH: { [string]: any } = {\n\tlist = require(\"./cmd/list\"),\n\tversion = require(\"./cmd/version\"),\n}\nreturn DISPATCH\n",
	"z-nile/engine/cmd/list.luau":         "--!strict\nreturn function() end\n",
	"z-nile/engine/cmd/version.luau":      "--!strict\nreturn function() end\n",
	"z-nile/go/cmd/zn/commands.go":        "package main\n\nvar nativeGoCommands = []string{\n\t\"version\",\n}\n",
	"z-nile/tests/tooling/list.spec.luau": "--!strict\nlocal list = require(\"@engine/cmd/list\")\nreturn list\n",
	"z-nile/tests/tooling/list.watch.txt": "z-nile/engine/main.luau\nz-nile/tests/tooling/list.spec.luau\n",
	".luaurc":                             "{ \"aliases\": { \"engine\": \"z-nile/engine\", \"tests\": \"z-nile/tests\" } }\n",
	"z-nile/.luaurc":                      "{ \"aliases\": { \"engine\": \"engine\", \"tests\": \"tests\" } }\n",
}

// portRunner is a spec runner that passes every file, writes the results file and, when asked, a trace.
const portRunner = `--!strict
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local files = {}
local out: string? = nil
local i = 1
while i <= #process.args do
	local a = process.args[i]
	if a == "--trace-out" then
		out = process.args[i + 1]
		i += 1
	elseif a ~= "--" then
		table.insert(files, { file = a, loaded = true, cases = { { name = "holds", ok = not string.find(a, "red") } }, detail = "", seconds = 0 })
	end
	i += 1
end
if out then
	local lines = {}
	for _, f in files do
		table.insert(lines, "z-nile/" .. f.file .. "\tlist\n")
	end
	pcall(fs.writeDir, ".cache")
	fs.writeFile(out, table.concat(lines))
end
local results = process.env.PICKMAN_RESULTS
if results then
	fs.writeFile(results, serde.encode("json", { files = files }))
end
print(` + "`ran {#files} spec files`" + `)
for _, f in files do
	if not f.cases[1].ok then
		process.exit(1)
	end
end
`

func hook(command string, background bool) string {
	b, err := json.Marshal(map[string]any{"tool_name": "Bash", "cwd": "/", "tool_input": map[string]any{"command": command, "run_in_background": background}})
	if err != nil {
		panic(err)
	}
	return string(b)
}

func scriptCases() []portCase {
	return []portCase{
		{name: "affected/paths", run: func(f *fx) {
			f.zn(one("affected", "--", "z-nile/lib/x.sh"))
			f.zn(one("affected", "--", "demo/src/m.luau", "z-nile/projects.toml"))
			f.zn(one("affected", "--", "no/such/file"))
			f.zn(one("affected", "--explain", "--", "z-nile/lib/x.sh"))
			f.worktree("job")
			f.write(f.main+"/"+tree+"/demo/src/m.luau", "--!strict\nreturn 2\n")
			f.zn(within(tree, "affected"))
			f.zn(within(tree, "affected", "--static"))
			f.zn(within(tree, "affected", "--graph-only"))
			f.zn(within(tree, "affected", "--project", "demo"))
			f.zn(within(tree, "affected", "--project", "nope"))
			f.zn(within(tree, "affected", "--touches", "demo/src"))
			f.zn(within(tree, "affected", "--touches", "z-nile/go"))
			f.zn(one("affected", "--base", "HEAD"))
			f.zn(one("affected", "--base", "nope"))
		}},
		{name: "affected/own-acceptance", run: func(f *fx) {
			f.seed(readyRaft())
			wt := f.worktree("R0013/1/c0013")
			f.write(wt+"/demo/src/m.luau", "--!strict\nreturn 3\n")
			f.zn(within(".worktree/R0013/1/c0013", "affected"))
			f.zn(within(".worktree/R0013/1/c0013", "affected", "--own-acceptance"))
		}},
		{name: "roots/lists", run: func(f *fx) {
			for _, args := range [][]string{{"roots"}, {"roots", "--projects"}, {"roots", "--luau-dirs"}, {"roots", "--luau-dirs", "demo"}, {"roots", "--all"}, {"roots", "demo"}, {"roots", "nope"}} {
				f.zn(step{args: args})
			}
		}},
		{name: "local-limit/over-and-under", run: func(f *fx) {
			f.seed(map[string]string{"z-nile/engine/ok.luau": "local a = 1\nreturn a\n", "z-nile/engine/wide.luau": strings.Repeat("local a = 1\n", 12) + "return 1\n"})
			f.zn(one("local-limit"))
			f.zn(one("local-limit", "--max", "10"))
			f.zn(one("local-limit", "--dir", "demo/src", "--max", "1"))
			f.zn(one("local-limit", "--dir", "no-such"))
			f.zn(one("local-limit", "--max", "x"))
			f.zn(one("local-limit", "--bogus"))
		}},
		{name: "reach-check/sound-and-dual", run: func(f *fx) { // c0524: the permanent cutover gate (the dual-command check went with the engine)
			f.zn(one("reach-check"))
			f.seed(portEngine)
			f.seed(map[string]string{"z-nile/lib/old.pl": "1;\n", "z-nile/roots.luau": "return {}\n", "scripts/old.luau": "return {}\n",
				"demo/tests/n.spec.luau": "--!strict\nlocal cli = require(\"@znile/engine/cli\")\nreturn cli\n"})
			f.zn(one("reach-check"))
			f.zn(one("reach-check", "--base", "HEAD~1"))
			f.zn(one("reach-check", "--root", "z-nile"))
			f.zn(one("reach-check", "--root", f.other))
			f.zn(one("reach-check", "--bogus"))
		}},
		{name: "watch-check/sound-and-broken", run: func(f *fx) {
			f.zn(one("watch-check"))
			f.write(f.main+"/z-nile/tests/b.spec.luau", "--!strict\n")
			f.write(f.main+"/z-nile/tests/c.watch.txt", "z-nile/gone.luau\n")
			f.zn(one("watch-check"))
		}},
		{name: "watch-trace/dry-and-written", lune: true, run: func(f *fx) {
			f.seed(portEngine)
			f.seed(map[string]string{"z-nile/tests/run.luau": portRunner,
				"z-nile/tests/tooling/list.watch.txt": "z-nile/engine/cmd/list.luau\nz-nile/engine/cmd/version.luau\nz-nile/engine/main.luau\nz-nile/tests/tooling/list.spec.luau\n",
				"z-nile/tests/tooling/red.spec.luau":  "--!strict\n", "z-nile/tests/tooling/red.watch.txt": "z-nile/engine/main.luau\nz-nile/tests/tooling/red.spec.luau\n"})
			const live = "z-nile/tests/tooling/list.watch.txt"
			f.zn(one("watch-trace", "--dry-run", "--watch", live))
			f.show(live)
			f.zn(one("watch-trace", "--watch", live))
			f.show(live)
			f.zn(one("watch-trace"))
			f.zn(one("watch-trace", "--watch", "z-nile/tests/a.watch.txt"))
			f.show("z-nile/tests/a.watch.txt")
			f.zn(one("watch-trace", "--bogus"))
		}},
		{name: "vacuous-exempt/write-and-check", run: func(f *fx) {
			f.copyFiles("z-nile", func(name string) bool { return name == "vacuous-exempt.luau" })
			f.copyFiles("z-nile/engine", func(name string) bool { return strings.HasSuffix(name, ".luau") })
			f.copyFiles("z-nile/tests/lib", func(name string) bool { return strings.HasSuffix(name, ".luau") })
			f.copyFiles("z-nile/lib", func(name string) bool { return strings.HasSuffix(name, ".luau") })
			f.write(f.main+"/z-nile/.luaurc", `{ "aliases": { "engine": "engine", "tests": "tests" } }`+"\n")
			f.zn(one("vacuous-exempt"))
			f.zn(one("vacuous-exempt", "--check"))
			f.zn(one("vacuous-exempt", "--write"))
			f.zn(one("vacuous-exempt", "--check"))
			f.zn(one("vacuous-exempt", "--gate-needed", "HEAD", "HEAD"))
			f.zn(one("vacuous-exempt", "--gate-needed", "HEAD"))
			f.zn(one("vacuous-exempt", "--gate-needed", "nope", "HEAD"))
		}},
		{name: "guard-bash/verdicts", run: func(f *fx) {
			env := []string{"ZN_CHECKOUT=" + f.main}
			for _, in := range []string{hook("ls -la", false), hook("lune run probe", false), hook("while true; do date; done", false),
				hook("sleep 900 &", false), hook("make watch", true), hook("./zn run --time 60 -- lune run probe", true),
				hook("tail -f log", false), hook("bash z-nile/check.sh --affected", false), "not json", "{}"} {
				f.out.WriteString("< " + in + "\n")
				f.zn(step{env: env, stdin: in, args: []string{"guard-bash"}})
			}
		}},
		{name: "specs/scope-and-run", lune: true, run: func(f *fx) {
			f.seed(map[string]string{"z-nile/tests/run.luau": portRunner, "z-nile/tests/red.spec.luau": "--!strict\n", "z-nile/tests/red.watch.txt": "z-nile/tests/red.spec.luau\n"})
			f.zn(one("specs", "run", "--project", "z-nile", "--out", "out.tsv", "--", "tests/a.spec.luau"))
			f.show("out.tsv")
			f.zn(one("specs", "run", "--project", "z-nile", "--", "tests/red.spec.luau"))
			f.zn(one("specs", "run", "--project", "z-nile", "--all"))
			f.zn(one("specs", "run", "--project", "z-nile", "--slow"))
			f.zn(one("specs", "run", "--project", "nope"))
			f.zn(one("specs", "run"))
			f.zn(one("specs", "nope"))
			f.worktree("job")
			f.write(f.main+"/"+tree+"/demo/src/m.luau", "--!strict\nreturn 2\n")
			f.zn(within(tree, "specs", "scope"))
		}},
	}
}

func guardCases() []portCase {
	return []portCase{
		{name: "guard/foreign-git-dir", run: func(f *fx) {
			f.worktree("job")
			env := []string{"GIT_DIR=" + f.other + "/.git"}
			for _, args := range [][]string{{"sync"}, {"land"}, {"approve", "c0011"}, {"renumber", "c0010"}, {"compact"}, {"remap"}, {"migrate"}, {"work"}, {"idea", "c0010"},
				{"watch-bootstrap"}, {"watch-kick"}, {"watch-net"}, {"dispatch", "c0010"}} {
				f.zn(step{in: tree, env: env, args: args})
			}
			f.showGit("", "log", "--format=%s", "--all")
			f.showGit("", "status", "--short")
		}},
	}
}

func workCases() []portCase {
	return []portCase{
		{name: "work/nothing-ready", run: func(f *fx) {
			f.zn(one("work"))
			f.zn(one("work", "next"))
			f.zn(one("work", "status"))
			f.zn(one("work", "R0099"))
			f.zn(one("work", "--nope"))
			f.zn(one("work", "--ui"))
			f.zn(one("work", "stream"))
			f.zn(one("work", "next", "stream"))
			f.zn(one("work", "next", "--released", "0"))
			f.zn(one("work", "next", "--released", "x"))
			f.zn(one("work", "queue", "--ui"))
		}},
		{name: "work/takes-a-ready-raft", run: func(f *fx) {
			f.seed(readyRaft())
			f.approve("c0013")
			env := []string{"ZN_CLI=claude", "CLAUDE_CODE_SESSION_ID=port-session"}
			for _, args := range [][]string{{"work", "R0013"}, {"work", "queue"}, {"work", "graph", "R0013"}, {"work", "next", "R0013"}, {"work", "status"}, {"work", "next", "--gave", "R0013", "--one"}} {
				f.zn(step{env: env, args: args})
			}
			f.remote()
		}},
	}
}

func watchCases() []portCase {
	return []portCase{
		{name: "watch-bootstrap/adds-watch-files", run: func(f *fx) {
			f.zn(one("watch-bootstrap"))
			f.showGit("", "status", "--short")
			f.seed(map[string]string{"z-nile/tests/lib/y.luau": "--!strict\nreturn {}\n",
				"z-nile/tests/b.spec.luau": "--!strict\nlocal y = require(\"./lib/y\")\nlocal p = \"z-nile/lib/x.sh\"\nreturn y\n"})
			f.zn(one("watch-bootstrap"))
			f.show("z-nile/tests/b.watch.txt")
			f.seed(map[string]string{"z-nile/tests/bare.spec.luau": "--!strict\n"})
			f.zn(one("watch-bootstrap"))
		}},
		{name: "watch-kick/starts-nothing", run: func(f *fx) {
			f.zn(one("watch-kick"))
			on := "PICKMAN_WATCH_NET=on"
			f.zn(step{cpu: 600, env: []string{on}, args: []string{"watch-kick"}})
			f.zn(step{env: []string{on, "ZN_DISPATCH=1"}, args: []string{"watch-kick"}})
			f.show(".cache/watch-net")
		}},
		{name: "watch-kick/off-and-on", run: func(f *fx) {
			var lim syscall.Rlimit
			if err := syscall.Getrlimit(syscall.RLIMIT_CPU, &lim); err != nil || lim.Max < 1200 {
				f.t.Skipf("a kick starts no net under a hard CPU limit below 1200 s (here %d, %v): run this under ./zn run --time 1500 or more", lim.Max, err)
			}
			f.zn(one("watch-kick"))
			f.zn(step{env: []string{"PICKMAN_WATCH_NET=on"}, args: []string{"watch-kick", "--wait", "75", "--start", "60", "--limit", "90"}})
			f.netLog()
		}},
		{name: "watch-net/off-and-on", run: func(f *fx) {
			f.zn(one("watch-net"))
			f.zn(step{env: []string{"PICKMAN_WATCH_NET=on"}, args: []string{"watch-net", "--ready", ".cache/ready.txt", "--start", "60", "--limit", "90"}})
			f.show(".cache/ready.txt")
		}},
	}
}

// github gives origin a URL that names GitHub, still a path in the fixture, so a command asks the fake gh.
func (f *fx) github() {
	f.t.Helper()
	dir := filepath.Join(f.base, "github.com")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Symlink(f.origin, filepath.Join(dir, "port.git")); err != nil {
		f.t.Fatal(err)
	}
	f.git(f.main, "remote", "set-url", "origin", filepath.Join(dir, "port.git"))
}

// netLog waits for the net a kick started to end, and records its log.
func (f *fx) netLog() {
	f.t.Helper()
	dir := filepath.Join(f.main, ".cache", "watch-net")
	for i := 0; i < 1800; i++ {
		ends, err := filepath.Glob(filepath.Join(dir, "*.exit"))
		if err != nil {
			f.t.Fatal(err)
		}
		if len(ends) > 0 {
			for _, end := range ends {
				for _, p := range []string{end, strings.TrimSuffix(end, ".exit") + ".log"} {
					text, err := os.ReadFile(p)
					if err != nil {
						f.t.Fatal(err)
					}
					f.out.WriteString("--- net" + filepath.Ext(p) + "\n" + portLines(string(text)))
				}
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	f.t.Fatal("the net a kick started did not end in 90 s")
}

// portReview is a review the dispatcher can file.
const portReview = "# Review\n\n| # | Severity | Finding |\n|---|---|---|\n| F1 | med | The plan is thin |\n\nVerdict: changes required\n"

// riskyDraft stages a risky draft of c0010 (f0618: a design works in its stage) and returns the stage's folder,
// relative to the main checkout.
func riskyDraft(f *fx) string {
	f.t.Helper()
	f.zn(one("stage", "c0010", "--kind", "prep"))
	f.write(f.main+"/.cache/plumbing/c0010/"+portItems+"c0010/c0010.md", strings.Replace(portDoc("c0010", "First chore", "first-chore", "preparing-amber-walrus-copper", "draft", "tributary: stream"), "risk: normal", "risk: risky", 1))
	return ".cache/plumbing/c0010"
}

// staged runs zn in the main checkout with id's stage named, as a staged step's commands run (f0618).
func (f *fx) staged(id string, args ...string) step {
	return step{env: []string{"ZN_STAGE_DIR=" + f.main + "/.cache/plumbing/" + id, "ZN_STAGE_ROOT=" + f.main}, args: args}
}

// read is the text of a file of the fixture.
func (f *fx) read(path string) string {
	f.t.Helper()
	f.inside(path)
	text, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	return string(text)
}

// tail records the first n lines of a file from the first that holds mark.
func (f *fx) tail(path, mark string, n int) {
	lines, on := strings.Split(f.read(filepath.Join(f.main, path)), "\n"), false
	f.out.WriteString("--- from " + mark + "\n")
	for _, l := range lines {
		if on = on || strings.Contains(l, mark); on && n > 0 {
			f.out.WriteString(l + "\n")
			n--
		}
	}
}

// readyRaft is a raft of one prepared chore.
func readyRaft() map[string]string {
	doc := strings.Replace(portDoc("c0013", "Ready chore", "ready-chore", "prepared-sunny-heron-crimson", "ready", "tributary: stream"), "raft: ", "raft: R0013", 1)
	return map[string]string{
		portItems + "c0013/c0013.md":                doc,
		portItems + "c0013/check.sh":                portCheck,
		portItems + "c0013/acceptance/ok.spec.luau": "--!strict\n",
		portRafts + "R0013/R0013.md":                portRaftDoc("R0013", "Ready raft", "ready-raft", "prepared-sunny-heron-crimson", "c0013"),
		portRafts + "R0013/check.sh":                "#!/usr/bin/env bash\ncheck \"RC0: the layers pass\" true\nfinish\n",
	}
}

func dispatchCases() []portCase {
	// a design edits its stage and lands it through the run's broker (f0618)
	designScript := `set -ex
./zn status c0010 preparing
d="$ZN_STAGE_DIR/` + portItems + `c0010"
sed -i.bak -e 's/^design: draft/design: ready/' "$d/c0010.md"; rm -f "$d/c0010.md.bak"
mkdir -p "$d/acceptance"; echo '--!strict' > "$d/acceptance/ok.spec.luau"
./zn status c0010 prepared
./zn publish --prep c0010 -m "tracker: prep c0010 First chore"
`
	// a design that opened its prep pull request before f0618, which the chain still gates
	legacyScript := `set -ex
./zn status c0010 preparing
unset ZN_STAGE_DIR ZN_STAGE_ROOT
git worktree add -q -b prep-first-chore .worktree/prep-first-chore origin/main; cd .worktree/prep-first-chore
doc=` + portItems + `c0010/c0010.md
sed -i.bak -e 's/^design: draft/design: ready/' "$doc"; rm -f "$doc.bak"
mkdir -p ` + portItems + `c0010/acceptance; echo '--!strict' > ` + portItems + `c0010/acceptance/ok.spec.luau
./zn status c0010 prepared
git add -A; git commit -qm "tracker: prep c0010 First chore"; git push -q origin HEAD HEAD:refs/pull/7/head
`
	worker := func(f *fx, mode string) {
		doc := strings.Replace(portDoc("c0010", "First chore", "first-chore", "new-amber-walrus-copper", "draft", "tributary: stream"), "\n## Design\n", "\n## Steelman\nSimpler: none simpler.\n\n## Design\n", 1)
		f.seed(map[string]string{
			portItems + "c0010/c0010.md":           doc,
			portItems + "c0010/idea-review-001.md": "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n",
		})
		f.write(f.fake+"/branch", "prep-first-chore\n")
		f.write(f.fake+"/mode", mode)
		f.write(f.fake+"/script.sh", designScript)
	}
	legacy := func(f *fx) {
		worker(f, "script")
		f.write(f.fake+"/script.sh", legacyScript)
	}
	state := func(f *fx, id string) {
		f.show(".cache/dispatch/"+id+"/state.json", ".cache/dispatch/"+id+"/questions.md")
		f.remote()
	}
	return []portCase{
		{name: "dispatch/refused", run: func(f *fx) {
			for _, args := range [][]string{{"dispatch"}, {"dispatch", "c0999"}, {"dispatch", "z-nope", "c0010"}, {"dispatch", "zz-execute", "c0010"}, {"dispatch", "new"},
				{"dispatch", "vet"}, {"dispatch", "zz-review", "c0010"}, {"dispatch", "z-design", "c0010", "--cli", "nothere"}, {"dispatch", "z-design", "c0010", "--bogus"},
				{"dispatch", "stop", "c0010"}, {"dispatch", "retry", "c0010"}, {"dispatch", "status", "c0010"}} {
				f.zn(step{args: args})
			}
		}},
		{name: "dispatch/dry-run", run: func(f *fx) {
			f.zn(one("dispatch", "c0010", "--dry-run"))
			f.zn(one("dispatch", "c0010", "--dry-run", "--cli", "claude"))
			f.zn(one("dispatch", "c0011", "--dry-run"))
			f.seed(readyRaft())
			f.zn(one("dispatch", "R0013", "--dry-run"))
			f.show(".cache/dispatch/c0010/state.json")
		}},
		{name: "dispatch/no-token", run: func(f *fx) {
			f.worktree("job")
			f.zn(step{in: tree, env: []string{"ZN_AGENT_TOKEN_FILE=/nonexistent/token"}, args: []string{"dispatch", "z-design", "c0010", "--cli", "claude"}})
			f.show("../fakes/log")
		}},
		{name: "dispatch/design-step", run: func(f *fx) {
			worker(f, "script")
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			f.show("../fakes/log")
			state(f, "c0010")
			f.zn(one("dispatch", "status", "c0010"))
		}},
		{name: "dispatch/fails", run: func(f *fx) {
			worker(f, "fail")
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			state(f, "c0010")
		}},
		{name: "dispatch/quota", run: func(f *fx) {
			worker(f, "quota")
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			state(f, "c0010")
		}},
		{name: "dispatch/cap", run: func(f *fx) {
			worker(f, "cap")
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			state(f, "c0010")
		}},
		{name: "dispatch/questions", run: func(f *fx) {
			f.write(f.fake+"/mode", "script")
			f.write(f.fake+"/script.sh", "printf '## Q1\nWhich?\n' > \"$ZN_DISPATCH_DIR/questions.md\"\n")
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			state(f, "c0010")
			f.zn(one("dispatch", "status", "c0010"))
			f.write(f.main+"/.cache/dispatch/c0010/questions.md", "## Q1\nWhich?\nAnswer: the first.\n")
			f.write(f.fake+"/mode", "ok")
			f.zn(one("dispatch", "retry", "c0010", "--cli", "claude"))
			f.show(".cache/dispatch/c0010/questions.md", ".cache/dispatch/c0010/answered-1.md")
		}},
		{name: "dispatch/tripwire-main", run: func(f *fx) {
			f.write(f.fake+"/mode", "script")
			f.write(f.fake+"/script.sh", "echo '# stray' >> z-nile/lib/x.sh; git commit -qam stray; git push -q origin HEAD:main\n")
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			f.zn(one("dispatch", "c0010", "--cli", "claude"))
			f.zn(one("dispatch", "retry", "c0010", "--dry-run", "--cli", "claude"))
			state(f, "c0010")
			// c0693: normalize only the exact pre-d0591 and post-d0591 tripwire-main detail messages.
			out := tripwireMainOldRE.ReplaceAllString(f.out.String(), "<TRIPWIRE_MAIN_DETAIL>")
			out = tripwireMainHeadRE.ReplaceAllString(out, "<TRIPWIRE_MAIN_DETAIL>")
			f.out.Reset()
			f.out.WriteString(out)
		}},
		{name: "dispatch/new", run: func(f *fx) {
			f.write(f.fake+"/mode", "ok")
			f.zn(one("dispatch", "new", "a small thing", "--cli", "claude"))
			f.show("../fakes/log")
		}},
		{name: "dispatch/new-in-a-project", run: func(f *fx) {
			f.write(f.fake+"/mode", "ok")
			f.zn(one("dispatch", "new", "a small thing", "--project", "nope", "--dry-run", "--cli", "claude"))
			f.zn(one("dispatch", "new", "a small thing", "--project", "demo", "--cli", "claude"))
			f.show("../fakes/log")
		}},
		{name: "dispatch/chain-ready", run: func(f *fx) {
			f.seed(readyRaft())
			f.approve("c0013")
			f.github()
			f.write(f.fake+"/mode", "ok")
			f.zn(one("dispatch", "R0013", "--cli", "claude"))
			state(f, "R0013")
		}},
		{name: "dispatch/tripwire", run: func(f *fx) {
			f.write(f.fake+"/mode", "script")
			f.write(f.fake+"/script.sh", "echo stray > \""+f.main+"/z-nile/lib/x.sh\"\n")
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			state(f, "c0010")
		}},
		{name: "dispatch/chain-design", run: func(f *fx) {
			f.github()
			worker(f, "script")
			f.zn(one("dispatch", "c0010", "--cli", "claude"))
			f.show("../fakes/log")
			state(f, "c0010")
		}},
		{name: "dispatch/gate-refuses", run: func(f *fx) {
			f.github()
			legacy(f)
			f.write(f.fake+"/script.sh", strings.Replace(legacyScript, "git add -A;", "echo '# stray' >> z-nile/lib/x.sh; git add -A;", 1))
			f.zn(one("dispatch", "c0010", "--cli", "claude"))
			f.remote()
		}},
		{name: "dispatch/second-run-and-stop", run: func(f *fx) { // while the step runs, a person starts another run and stops it
			f.write(f.fake+"/mode", "script")
			f.write(f.fake+"/script.sh", `cd "$FAKE_DIR/../main"; unset ZN_DISPATCH ZN_DISPATCH_DIR ZN_HEADLESS ZN_CLI
PATH=$(printf %s "$PATH" | tr ':' '\n' | grep -v 'z-nile/bin$' | paste -sd: -)
for a in "z-design c0010 --cli claude" "c0010 --cli claude" "retry c0010 --cli claude" "stop c0010"; do ./zn dispatch $a > "$FAKE_DIR/second" 2>&1; echo "$a: exit $?"; cat "$FAKE_DIR/second"; done
sleep 20
`)
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			f.tail("../fakes/log", ": exit", 6)
			state(f, "c0010")
			f.zn(one("dispatch", "stop", "c0010"))
		}},
		{name: "dispatch/nested-review", run: func(f *fx) { // the design step starts its own review
			wt := riskyDraft(f)
			f.write(f.fake+"/mode", "script")
			f.write(f.fake+"/script.sh", `if [ -f "$FAKE_DIR/nested" ]; then cp "$FAKE_DIR/review.md" "$ZN_DISPATCH_DIR/review.md"; exit 0; fi
touch "$FAKE_DIR/nested"
./zn dispatch zz-review c0010 --mode design --cli claude > "$FAKE_DIR/second" 2>&1; echo "nested: exit $?"; cat "$FAKE_DIR/second"
`)
			f.write(f.fake+"/review.md", portReview)
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			f.tail("../fakes/log", "nested: exit", 12)
			f.show(wt + "/" + portItems + "c0010/design-review-001.md")
			f.showGit("", "for-each-ref", "--format=%(refname)", "refs/zn-dispatch")
			state(f, "c0010")
		}},
		{name: "dispatch/unfilable-review", run: func(f *fx) {
			wt := riskyDraft(f)
			f.write(f.fake+"/mode", "ok") // no review.md at all
			f.zn(f.staged("c0010", "dispatch", "zz-review", "c0010", "--mode", "design", "--cli", "claude"))
			f.write(f.fake+"/mode", "script")
			f.write(f.fake+"/script.sh", "printf 'It looks fine to me.\n' > \"$ZN_DISPATCH_DIR/review.md\"\n")
			f.zn(f.staged("c0010", "dispatch", "zz-review", "c0010", "--mode", "design", "--cli", "claude"))
			f.write(f.fake+"/script.sh", "cp \"$FAKE_DIR/review.md\" \"$ZN_DISPATCH_DIR/review.md\"; mkdir -p \"$ZN_DISPATCH_DIR/review.d\"; rm \"$ZN_DISPATCH_DIR/review.md\"; ln -s \"$FAKE_DIR/review.md\" \"$ZN_DISPATCH_DIR/review.md\"\n")
			f.write(f.fake+"/review.md", portReview)
			f.zn(f.staged("c0010", "dispatch", "zz-review", "c0010", "--mode", "design", "--cli", "claude"))
			f.zn(f.staged("c0010", "dispatch", "zz-review", "c0010", "--mode", "nope", "--cli", "claude"))
			f.zn(one("dispatch", "zz-review", "c0010", "--mode", "design", "--cli", "claude"))
			f.show(wt + "/" + portItems + "c0010/design-review-001.md")
			state(f, "c0010")
		}},
		{name: "dispatch/other-review-modes", run: func(f *fx) {
			f.seed(readyRaft())
			f.approve("c0013")
			f.zn(one("ready", "R0013"))
			wt := f.worktree("R0013/1/c0013")
			in := ".worktree/R0013/1/c0013"
			f.write(wt+"/z-nile/lib/x.sh", "# changed\n")
			f.git(wt, "commit", "-qam", "c0013: Ready chore")
			f.write(f.fake+"/mode", "script")
			f.write(f.fake+"/script.sh", "cp \"$FAKE_DIR/review.md\" \"$ZN_DISPATCH_DIR/review.md\"\ncp \"$FAKE_DIR/trace.md\" \"$ZN_DISPATCH_DIR/trace.md\"\n")
			f.write(f.fake+"/review.md", portReview)
			f.write(f.fake+"/trace.md", "# Trace\n")
			f.zn(within(in, "dispatch", "zz-review", "R0013", "--mode", "raft", "--cli", "claude"))
			f.zn(within(in, "dispatch", "zz-review", "R0013", "--mode", "final", "--cli", "claude"))
			f.showGit(in, "status", "--short")
			f.tail("../fakes/log", "cli=", 8)
		}},
		{name: "dispatch/refs-are-swept", run: func(f *fx) {
			f.git(f.main, "update-ref", "refs/zn-dispatch/run-lost-1/main", "HEAD") // a lost run's leftover
			f.write(f.fake+"/mode", "ok")
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			f.showGit("", "for-each-ref", "--format=%(refname)", "refs/zn-dispatch")
		}},
		{name: "dispatch/head-moved", run: func(f *fx) { // GitHub names another head than the one the pull request's ref holds
			f.github()
			legacy(f)
			f.write(f.fake+"/shown", strings.Repeat("1", 40)+"\n")
			f.zn(one("dispatch", "c0010", "--cli", "claude"))
			f.remote()
		}},
		{name: "dispatch/conflict", run: func(f *fx) {
			f.github()
			legacy(f)
			f.write(f.fake+"/script.sh", legacyScript+`cd "$FAKE_DIR/../other"; git pull -q --ff-only
sed -i.bak -e 's/^size: 40/size: 41/' -e 's/^design: draft/design: draft # x/' `+portItems+`c0010/c0010.md; rm -f `+portItems+`c0010/c0010.md.bak
git commit -qam "main moves on"; git push -q origin HEAD:refs/heads/aside
`)
			f.zn(one("dispatch", "z-design", "c0010", "--cli", "claude"))
			f.git(f.origin, "update-ref", "refs/heads/main", "refs/heads/aside") // a person's merge, between two runs
			f.git(f.origin, "update-ref", "-d", "refs/heads/aside")
			f.zn(one("dispatch", "c0010", "--cli", "claude"))
			f.remote()
		}},
		{name: "dispatch/rafting-gate", run: func(f *fx) {
			f.github()
			f.seed(map[string]string{".models.toml": strings.Replace(portModels, `["prep"]`, `["prep", "raft"]`, 1)})
			f.approve("c0011")
			wt := f.worktree("raft-c0011")
			doc := f.read(wt + "/" + portItems + "c0011/c0011.md")
			f.write(wt+"/"+portItems+"c0011/c0011.md", strings.Replace(doc, "raft: \n", "raft: R0020\n", 1))
			f.write(wt+"/"+portRafts+"R0020/R0020.md", portRaftDoc("R0020", "Second raft", "second-raft", "prepared-brisk-otter-quiet", "c0011"))
			f.write(wt+"/"+portRafts+"R0020/check.sh", f.read(f.main+"/z-nile/templates/raft/check.sh"))
			f.git(wt, "add", "-A")
			f.git(wt, "commit", "-qm", "tracker: raft c0011")
			f.git(wt, "push", "-q", "origin", "HEAD", "HEAD:refs/pull/7/head")
			f.write(f.fake+"/branch", "raft-c0011\n")
			f.write(f.fake+"/mode", "ok")
			f.zn(one("dispatch", "c0011", "--cli", "claude"))
			f.remote()
			f.zn(one("dispatch", "status", "c0011"))
		}},
		{name: "dispatch/flushes-a-run-row", run: func(f *fx) { // the run's spend waits for the raft to be done, and the next run writes it
			f.seed(readyRaft())
			f.approve("c0013")
			f.github()
			f.write(f.fake+"/mode", "ok")
			f.zn(one("dispatch", "R0013", "--cli", "claude"))
			f.zn(one("dispatch", "status", "R0013"))
			f.git(f.other, "pull", "-q", "--ff-only")
			for _, mv := range [][2]string{{portItems + "active/c0013", portItems + "done/c0013"}, {portRafts + "active/R0013", portRafts + "done/R0013"}} {
				f.write(f.other+"/"+filepath.Dir(mv[1])+"/.gitkeep", "")
				f.git(f.other, "mv", mv[0], mv[1])
			}
			f.git(f.other, "add", "-A")
			f.git(f.other, "commit", "-qm", "tracker: done R0013")
			f.git(f.other, "push", "-q", "origin", "HEAD:main")
			f.git(f.main, "pull", "-q", "--ff-only")
			f.zn(one("dispatch", "R0013", "--cli", "claude"))
			f.show(".cache/dispatch/R0013/state.json")
			f.remote()
		}},
		{name: "dispatch/files-a-review", run: func(f *fx) {
			wt := riskyDraft(f)
			f.write(f.fake+"/mode", "script")
			f.write(f.fake+"/script.sh", "printf '# Review\n\n| # | Severity | Finding |\n|---|---|---|\n| F1 | med | The plan is thin |\n\nVerdict: changes required\n' > \"$ZN_DISPATCH_DIR/review.md\"\n")
			f.zn(f.staged("c0010", "dispatch", "zz-review", "c0010", "--mode", "design", "--cli", "claude"))
			f.showGit("", "status", "--short")
			f.show(wt+"/"+portItems+"c0010/design-review-001.md", "../fakes/log")
			state(f, "c0010")
		}},
	}
}

// portSettings is an origin/main z-nile/settings.toml that relaxes two [gate] switches and leaves the rest guarded.
const portSettings = "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\ngo_test_cache = \"on\"\n"

// portParityGate is a gate-affected key input (internal/cmd/proofcache pins its key).
const portParityGate = `{"kind":"gate-affected","pickedProjects":["z-nile","demo"],"blastDigest":"` + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + `","trackerLuauSha":"` +
	"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" + `","luauScopeSha":"` + "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee" +
	`","baseEngineSha":"` + "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff" + `","toolPins":{"os":"darwin","lune":"lune 0.10.5","stylua":"stylua 2.5.2",` +
	`"selene":"selene 0.31.0","luauLsp":"1.70.1","rojo":"Rojo 7.7.1","goVersion":"go version go1.27.4 darwin/arm64","nodeVersion":"v22.0.0","rokitSha":"` +
	"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc" + `","globalTypesSha":"` + "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd" +
	`"},"gateState":{"luauSpecs":"suspended","goTestCache":"on","mutants":"suspended","lessonsHarvest":"suspended","preCodeApproval":"off",` +
	`"envOverrides":{"ZN_LUAU_SPECS":"","ZN_GO_TEST_CACHE":"","ZN_MUTANTS":"","ZN_LESSONS_HARVEST":"","ZN_PRE_CODE_APPROVAL":""}},` +
	`"selectedSpecs":["z-nile:tests/a.spec.luau","demo:tests/m.spec.luau"],"goChecks":true,"appPageWanted":false}`

// portVerdict is the last "<MISS|HIT> <key>[ <head> <blast>]" line a cache command printed.
var portVerdict = regexp.MustCompile(`(?m)^(?:MISS|HIT) ([0-9a-f]{64})(?: ([0-9a-f]{40}) ([0-9a-f]{64}))?$`)

// verdict is the fields of the last verdict line in the record so far, or nil.
func (f *fx) verdict() []string {
	all := portVerdict.FindAllStringSubmatch(f.out.String(), -1)
	if len(all) == 0 {
		f.t.Fatalf("no verdict line in:\n%s", f.out.String())
	}
	return all[len(all)-1][1:]
}

// showDir records the names in a folder of the fixture, or that it is absent.
func (f *fx) showDir(dir string) {
	names, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(&f.out, "--- dir %s: absent\n", dir)
		return
	}
	fmt.Fprintf(&f.out, "--- dir %s\n", dir)
	for _, n := range names {
		fmt.Fprintln(&f.out, n.Name())
	}
}

// cacheCases are the gate's own tooling that c0524 moved into zn: settings, proof-cache and static-cache. Their goldens
// were captured from the Luau forms (z-nile/{settings,proof-cache,static-cache}.luau, E9); each usage line reads
// `zn <command> ...` where the Luau form printed `lune run z-nile/<command> -- ...`.
func cacheCases() []portCase {
	return []portCase{
		{name: "settings/gate-keys", run: func(f *fx) {
			keys := []string{"luau_specs", "go_test_cache", "mutants", "lessons_harvest", "pre_code_approval"}
			for _, k := range keys { // no settings.toml on origin/main: the guarded defaults
				f.zn(one("settings", "--gate", k))
			}
			f.seed(map[string]string{"z-nile/settings.toml": portSettings})
			for _, k := range keys {
				f.zn(one("settings", "--gate", k))
			}
			for _, args := range [][]string{{"settings"}, {"settings", "--gate"}, {"settings", "--gate", ""}, {"settings", "--gate", "mutants", "--gate", "luau_specs"},
				{"settings", "--gate", "nope"}, {"settings", "--gate", "mutants", "--x"}, {"settings", "mutants"}} {
				f.zn(step{args: args})
			}
		}},
		{name: "proof-cache/keys-and-usage", lune: true, run: func(f *fx) { // the item key reads lune's version
			proofs := f.base + "/proofs"
			env := []string{"ZN_PROOF_CACHE_DIR=" + proofs}
			for _, args := range [][]string{{"proof-cache"}, {"proof-cache", "nope"}, {"proof-cache", "check-gate"}, {"proof-cache", "check-gate", "--projects", " , ,"},
				{"proof-cache", "check-gate", "--projects", "z-nile", "--go-checks", "2"}, {"proof-cache", "check-gate", "--projects", "z-nile", "--app-page"},
				{"proof-cache", "record-gate"}, {"proof-cache", "record-gate", "--key", "abc", "--head", "def", "--blast-sha", "123"}, {"proof-cache", "record-item", "--nope"},
				{"proof-cache", "check-item"}, {"proof-cache", "check-item", "--script", ""}, {"proof-cache", "validate-done"},
				{"proof-cache", "validate-done", "--json", "no-such.json"}, {"proof-cache", "parity-key"}, {"proof-cache", "parity-key", "--json", "no-such.json"}} {
				f.zn(step{env: env, args: args})
			}
			f.write(f.base+"/pk/bad.json", "{bad\n")
			f.write(f.base+"/pk/unknown.json", `{"kind":"nope"}`+"\n")
			f.write(f.base+"/pk/gate.json", portParityGate+"\n")
			for _, name := range []string{"bad", "unknown", "gate"} {
				f.zn(step{env: env, args: []string{"proof-cache", "parity-key", "--json", f.base + "/pk/" + name + ".json"}})
			}
			off := append([]string{"ZN_PROOF_CACHE=off"}, env...)
			f.zn(step{env: off, args: []string{"proof-cache", "check-gate", "--projects", "z-nile"}})
			f.zn(step{env: off, args: []string{"proof-cache", "check-item", "--script", portItems + "c0010/check.sh"}})
			head := f.git(f.main, "rev-parse", "HEAD")
			key, blast := strings.Repeat("a", 64), strings.Repeat("b", 64)
			f.zn(step{env: off, args: []string{"proof-cache", "record-gate", "--key", key, "--head", head, "--blast-sha", blast}})
			f.showDir(proofs)
			f.zn(step{env: env, args: []string{"proof-cache", "record-gate", "--key", key, "--head", head, "--blast-sha", blast}})
			f.showDir(proofs)
			f.zn(step{env: env, args: []string{"proof-cache", "check-item", "--script", portItems + "c0010/check.sh"}})
			got := f.verdict()
			f.zn(step{env: env, args: []string{"proof-cache", "record-item", "--key", got[0], "--head", got[1], "--blast-sha", got[2]}})
			f.zn(step{env: env, args: []string{"proof-cache", "check-item", "--script", portItems + "c0010/check.sh"}})
		}},
		{name: "static-cache/targets-and-usage", lune: true, run: func(f *fx) { // check reads lune's version
			env := []string{"ZN_STATIC_CACHE_DIR=" + f.base + "/pass"}
			for _, args := range [][]string{{"static-cache"}, {"static-cache", "nope"}, {"static-cache", "luau-targets"}, {"static-cache", "luau-targets", "--mode", "affected"},
				{"static-cache", "luau-targets", "--mode"}, {"static-cache", "luau-targets", "--x"}, {"static-cache", "check"}, {"static-cache", "check", "--kind", "nope", "--home", "x"},
				{"static-cache", "check", "--kind", "build"}, {"static-cache", "check", "--kind", "build", "--home", ""}, {"static-cache", "record", "--kind", "lune", "--home", "demo"},
				{"static-cache", "record", "--kind", "lune", "--home", "demo", "--key", strings.Repeat("A", 64)}} {
				f.zn(step{env: env, args: args})
			}
			off := append([]string{"ZN_STATIC_CACHE=off"}, env...)
			f.zn(step{env: off, args: []string{"static-cache", "check", "--kind", "lune", "--home", "demo"}})
			f.zn(step{env: off, args: []string{"static-cache", "record", "--kind", "lune", "--home", "demo", "--key", strings.Repeat("a", 64)}})
			f.showDir(f.base + "/pass")
			dirs := []string{"--dirs", "demo/src", "demo/tests"}
			f.zn(step{env: env, args: append([]string{"static-cache", "luau-targets", "--mode", "affected"}, dirs...)})
			f.zn(step{env: env, args: append([]string{"static-cache", "luau-targets", "--mode", "full"}, dirs...)})
			f.zn(step{env: env, args: []string{"static-cache", "check", "--kind", "lune", "--home", "demo"}})
			f.write(f.main+"/demo/src/m.luau", "--!strict\nreturn 10\n")
			f.write(f.main+"/demo/src/n.luau", "--!strict\nreturn 30\n")
			f.zn(step{env: env, args: append([]string{"static-cache", "luau-targets", "--mode", "affected"}, dirs...)})
			f.zn(step{env: env, args: []string{"static-cache", "luau-targets", "--mode", "affected", "--base", "HEAD", "--dirs", "demo/src"}})
			f.zn(step{env: env, args: []string{"static-cache", "check", "--kind", "lune", "--home", "demo"}})
			got := f.verdict()
			f.zn(step{env: env, args: []string{"static-cache", "record", "--kind", "lune", "--home", "demo", "--key", got[0]}})
			f.zn(step{env: env, args: []string{"static-cache", "check", "--kind", "lune", "--home", "demo"}})
		}},
	}
}
