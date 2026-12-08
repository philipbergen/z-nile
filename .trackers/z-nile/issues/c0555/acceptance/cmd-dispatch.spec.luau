--!strict
-- c0555 AC4: cmd/zn dispatches all 13 Wave D1 commands natively without Lune or Perl on all
-- 10 pure-Go commands (prepending embedded lune for all 3 Lune-spawning commands watch-net,
-- specs, and preflight, and supporting work --ui from empty git repos with ZN_LIVE_BIN),
-- enforces GuardRepoRoot on the 5 non-READ_ONLY commands vs exemption on all 8 gate/hook
-- commands, enforces ZN_SPEC_TRACE exit 2 and host-repo exit-4 refusal, and keeps TestWorkUI green.
-- Cutover-safe: adapts automatically after c0524 retires internal/payload (F1, F5).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local DISPATCH_PRE_CUTOVER_GO = [==[
package main

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/livecmd"
	"znile/internal/payload"
)

func packWaveD1HostPayload(t *testing.T) payload.Payload {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	files := []string{
		"z-nile/engine/main.luau",
		"z-nile/lib/placeholder.txt",
		"z-nile/vendor/placeholder.txt",
		"z-nile/templates/placeholder.txt",
		"z-nile/app/index.html",
		"z-nile/app/live.js",
		"z-nile/roots.luau",
		"z-nile/affected.luau",
	}
	for _, name := range files {
		body := "-- placeholder\n"
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	lune := []byte("#!/bin/sh\nexit 97\n")
	tarBytes := b.Bytes()
	return payload.Payload{Lune: lune, Tar: tarBytes, ID: payload.ID(lune, tarBytes)}
}

func TestC0555DispatchAcceptance(t *testing.T) {
	allCmds := []string{
		"work", "idea", "watch-net", "watch-kick", "watch-bootstrap",
		"affected", "roots", "guard-bash", "watch-check", "preflight",
		"reach-check", "vacuous-exempt", "specs",
	}

	t.Run("R1_GuardRepoRoot_5_guarded_vs_8_exempt", func(t *testing.T) {
		bareRepo := filepath.Join(resolved(t), "bareRepo")
		if err := os.MkdirAll(filepath.Join(bareRepo, "z-nile"), 0o755); err != nil {
			t.Fatal(err)
		}
		gitOut(t, bareRepo, "init", "-q", "--bare", "-b", "main")
		toml := "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
		if err := os.WriteFile(filepath.Join(bareRepo, "z-nile", "projects.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}

		guarded := []string{"work", "idea", "watch-net", "watch-kick", "watch-bootstrap"}
		for _, name := range guarded {
			f := newFake(t, false)
			starts := 0
			f.d.exec = func(string, []string, []string) error { starts++; return nil }
			f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }
			f.d.cwd = func() (string, error) { return bareRepo, nil }
			f.d.env = append(f.d.env, "ZN_LIVE=off")
			code := run([]string{name}, f.d)
			if code != 1 || !strings.Contains(f.errOut.String(), "refusing to run:") || starts != 0 {
				t.Errorf("guarded %s in bare repo: code=%d starts=%d stderr=%q", name, code, starts, f.errOut.String())
			}
		}

		// All 8 gate/hook commands are READ_ONLY (exempt from GuardRepoRoot).
		exemptChecks := [][]string{
			{"affected", "--touches", "z-nile/go", "z-nile/go/go.mod"},
			{"roots", "--projects"},
			{"guard-bash"},
			{"watch-check"},
			{"preflight", "--list"},
			{"reach-check", "--bogus"},
			{"vacuous-exempt", "--bogus"},
			{"specs", "bogus"},
		}
		for _, argv := range exemptChecks {
			f := newFake(t, false)
			starts := 0
			f.d.exec = func(string, []string, []string) error { starts++; return nil }
			f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }
			f.d.cwd = func() (string, error) { return bareRepo, nil }
			f.d.stdin = strings.NewReader("not-json")
			f.d.env = append(f.d.env, "ZN_LIVE=off")
			_ = run(argv, f.d)
			if strings.Contains(f.errOut.String(), "refusing to run:") || starts != 0 {
				t.Errorf("exempt %v hit GuardRepoRoot or child: starts=%d stderr=%q", argv, starts, f.errOut.String())
			}
		}
	})

	t.Run("R1_SpecTrace_invalid_refused_exit2", func(t *testing.T) {
		repo := resolved(t)
		gitOut(t, repo, "init", "-q", "-b", "main")
		f := newFake(t, false)
		starts := 0
		f.d.exec = func(string, []string, []string) error { starts++; return nil }
		f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }
		f.d.cwd = func() (string, error) { return repo, nil }
		f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_SPEC_TRACE=/nonexistent/bad-trace")
		code := run([]string{"roots"}, f.d)
		if code != 2 || starts != 0 {
			t.Fatalf("invalid ZN_SPEC_TRACE: expected exit 2 starts 0, got code=%d starts=%d err=%q", code, starts, f.errOut.String())
		}
	})

	t.Run("R10_HostRefusal_exit4_all_13_cmds", func(t *testing.T) {
		_, hostDir, _ := initedHost(t)
		for _, withPayload := range []bool{false, true} {
			for _, name := range allCmds {
				f := newFake(t, withPayload)
				if withPayload {
					p := packWaveD1HostPayload(t)
					f.d.embedded = func() (payload.Payload, bool) { return p, true }
				}
				starts := 0
				f.d.exec = func(string, []string, []string) error { starts++; return nil }
				f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }
				f.d.cwd = func() (string, error) { return hostDir, nil }
				f.d.env = append(f.d.env, "ZN_LIVE=off")
				code := run([]string{name}, f.d)
				if code != exitRefused || starts != 0 {
					t.Errorf("host refusal (payload=%v) %s: expected exit %d starts 0, got code=%d starts=%d err=%q", withPayload, name, exitRefused, code, starts, f.errOut.String())
				}
			}
		}
	})

	t.Run("G4_10_PureGo_skip_extraction_and_3_Lune_spawners_extract", func(t *testing.T) {
		repo := filepath.Join(resolved(t), "pureGoRepo")
		if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
			t.Fatal(err)
		}
		gitOut(t, repo, "init", "-q", "-b", "main")
		toml := "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
		if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}
		// All 10 pure-Go commands must never attempt payload extraction.
		pureGo := [][]string{
			{"work", "--unknown"},
			{"idea"},
			{"watch-kick"},
			{"watch-bootstrap"},
			{"affected", "--touches", "z-nile/go", "z-nile/go/go.mod"},
			{"roots", "--projects"},
			{"guard-bash"},
			{"watch-check"},
			{"reach-check", "--bogus"},
			{"vacuous-exempt", "--bogus"},
		}
		for _, argv := range pureGo {
			if waveD1NeedsEmbeddedLune(argv[0]) {
				t.Errorf("pure-Go command %q unexpectedly flagged waveD1NeedsEmbeddedLune=true", argv[0])
			}
			f := newFake(t, true)
			p := packWaveD1HostPayload(t)
			f.d.embedded = func() (payload.Payload, bool) { return p, true }
			f.d.cwd = func() (string, error) { return repo, nil }
			f.d.stdin = strings.NewReader("not-json")
			f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_CACHE=relative-must-not-extract", "PICKMAN_WATCH_NET=off")
			code := run(argv, f.d)
			if code == exitRefused || strings.Contains(f.errOut.String(), "ZN_CACHE") {
				t.Errorf("pure-Go %v unexpectedly attempted payload extraction: code=%d err=%q", argv, code, f.errOut.String())
			}
		}

		// All 3 Lune-spawning commands must extract payload when embedded is ok (proving with relative ZN_CACHE refusal).
		for _, name := range []string{"watch-net", "specs", "preflight"} {
			if !waveD1NeedsEmbeddedLune(name) {
				t.Errorf("Lune-spawning command %q must have waveD1NeedsEmbeddedLune=true", name)
			}
			f := newFake(t, true)
			p := packWaveD1HostPayload(t)
			f.d.embedded = func() (payload.Payload, bool) { return p, true }
			f.d.cwd = func() (string, error) { return repo, nil }
			f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_CACHE=relative-triggers-extract")
			code := run([]string{name}, f.d)
			if code != exitRefused || !strings.Contains(f.errOut.String(), "ZN_CACHE") {
				t.Errorf("Lune-spawning %s did not attempt payload extraction: code=%d err=%q", name, code, f.errOut.String())
			}
		}
	})

	t.Run("F2_WorkUI_from_empty_git_repo_without_znile_succeeds", func(t *testing.T) {
		emptyRepo := filepath.Join(resolved(t), "emptyWorkRepo")
		if err := os.MkdirAll(emptyRepo, 0o755); err != nil {
			t.Fatal(err)
		}
		gitOut(t, emptyRepo, "init", "-q", "-b", "main")

		// 1. With ZN_LIVE=off: succeeds printing # Work and warning on stderr.
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return emptyRepo, nil }
		f.d.env = append(f.d.env, "ZN_LIVE=off")
		if code := run([]string{"work", "--ui"}, f.d); code != 0 || !strings.Contains(f.out.String(), "# Work") || !strings.Contains(f.errOut.String(), "ZN_LIVE=off") {
			t.Fatalf("empty-repo work --ui (ZN_LIVE=off): code=%d out=%q err=%q", code, f.out.String(), f.errOut.String())
		}

		// 2. With live enabled and embedded payload: extracts appRoot, calls runApp, prints # Work.
		g := newFake(t, true)
		p := packWaveD1HostPayload(t)
		g.d.embedded = func() (payload.Payload, bool) { return p, true }
		g.d.cwd = func() (string, error) { return emptyRepo, nil }
		cacheDir := filepath.Join(resolved(t), "zn-cache")
		g.d.env = append(g.d.env, "ZN_CACHE="+cacheDir)
		var gotAppRoot string
		g.d.runApp = func(args []string, opts livecmd.Options) int {
			gotAppRoot = opts.AppRoot
			return 0
		}
		if code := run([]string{"work", "--ui"}, g.d); code != 0 || !strings.Contains(g.out.String(), "# Work") || gotAppRoot == "" {
			t.Fatalf("empty-repo work --ui (live embedded): code=%d appRoot=%q out=%q err=%q", code, gotAppRoot, g.out.String(), g.errOut.String())
		}

		// 3. Without embedded payload and d.runApp == nil (f0483/work-ui.spec.luau under ZN_GO_BIN / post-c0524):
		// derives appRoot from ZN_LIVE_BIN (<fakeCheckout>/.cache/bin/znlive) and invokes ZN_LIVE_BIN subprocess.
		fakeCheckout := filepath.Join(resolved(t), "fakeCheckout")
		if err := os.MkdirAll(filepath.Join(fakeCheckout, "z-nile", "app"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(fakeCheckout, ".cache", "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		expectedPage := filepath.Join(fakeCheckout, "z-nile", "app", "index.html")
		if err := os.WriteFile(expectedPage, []byte("<html></html>\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		argvLog := filepath.Join(resolved(t), "znlive-argv.txt")
		fakeLiveBin := filepath.Join(fakeCheckout, ".cache", "bin", "znlive")
		liveScript := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"" + argvLog + "\"\nexit 0\n"
		if err := os.WriteFile(fakeLiveBin, []byte(liveScript), 0o755); err != nil {
			t.Fatal(err)
		}
		h := newFake(t, false)
		h.d.runApp = nil
		h.d.cwd = func() (string, error) { return emptyRepo, nil }
		h.d.env = append(h.d.env, "ZN_LIVE_BIN="+fakeLiveBin)
		if code := run([]string{"work", "--ui"}, h.d); code != 0 || !strings.Contains(h.out.String(), "# Work") {
			t.Fatalf("empty-repo work --ui (ZN_LIVE_BIN): code=%d out=%q err=%q", code, h.out.String(), h.errOut.String())
		}
		loggedBytes, err := os.ReadFile(argvLog)
		if err != nil {
			t.Fatalf("fake ZN_LIVE_BIN was not invoked: %v", err)
		}
		wantCall := "app --open --url-stderr --page " + expectedPage
		if !strings.Contains(string(loggedBytes), wantCall) {
			t.Fatalf("fake ZN_LIVE_BIN argv mismatch: want substring %q in %q", wantCall, string(loggedBytes))
		}
	})
}
]==]

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function goEnv(base: string): ({ [string]: string }, string)
	local home = `{base}/home`
	-- Place TMPDIR/GOTMPDIR under tests/run's writable per-run TMPDIR outside `<checkout>`
	-- so Go's t.TempDir() bareRepo has zero `.trackers` ancestors (avoiding host.Locate exit 4, F1).
	local runTmp = (string.gsub(process.env.TMPDIR or "/tmp", "/+$", ""))
	local tmp = `{runTmp}/c0555-dispatch-tmp`
	if fs.isDir(tmp) then
		fs.removeDir(tmp)
	end
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	},
		tmp
end

return t.spec("c0555 AC4: cmd/zn Wave D1 dispatch wiring", function(it)
	it(
		"cmd/zn dispatches all 13 Wave D1 commands natively, enforces GuardRepoRoot, host refusal, pure-Go no-payload-extract, and keeps TestWorkUI green",
		function()
			local here = checkout()
			local base = `{fixture.physical(".")}/.cache/c0555-dispatch`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local hasPayload = fs.isDir(`{godir}/internal/payload`)
			local env, tmp = goEnv(base)
			local ok, err = pcall(function(): any
				if hasPayload then
					t.expect(fs.isFile(`{godir}/cmd/zn/wave_d1.go`)).toBe(true)
					t.expect(fs.isFile(`{godir}/cmd/zn/wave_d1_test.go`)).toBe(true)
					fs.writeFile(`{godir}/cmd/zn/c0555_dispatch_acceptance_test.go`, DISPATCH_PRE_CUTOVER_GO)

					local r = process.exec("go", {
						"test",
						"-count=1",
						"-v",
						"-run",
						"TestC0555DispatchAcceptance|TestWaveD1|TestWorkUI",
						"./cmd/zn",
					}, { cwd = godir, env = env })
					if not r.ok then
						error(`go test ./cmd/zn AC4 failed ({r.code}):\n{r.stdout}\n{r.stderr}`, 0)
					end
					t.expect(has(r.stdout, "--- PASS: TestC0555DispatchAcceptance")).toBe(true)
					t.expect(has(r.stdout, "--- PASS: TestWaveD1")).toBe(true)
					t.expect(has(r.stdout, "--- PASS: TestWorkUI")).toBe(true)
					return nil
				end

				-- Post-c0524 cutover path (internal/payload retired): run TestWorkUI plus black-box checks
				-- against compiled ./cmd/zn with zero dependency on unexported package main internals (F1).
				local uiTest = process.exec("go", {
					"test",
					"-count=1",
					"-v",
					"-run",
					"TestWorkUI",
					"./cmd/zn",
				}, { cwd = godir, env = env })
				if not uiTest.ok then
					error(
						`go test -run TestWorkUI ./cmd/zn failed ({uiTest.code}):\n{uiTest.stdout}\n{uiTest.stderr}`,
						0
					)
				end
				t.expect(has(uiTest.stdout, "--- PASS: TestWorkUI")).toBe(true)

				local znBin = `{base}/zn`
				local build = process.exec(
					"go",
					{ "build", "-o", znBin, "./cmd/zn" },
					{ cwd = godir, env = env }
				)
				if not build.ok then
					error(`go build ./cmd/zn failed ({build.code}):\n{build.stdout}\n{build.stderr}`, 0)
				end

				-- bareRepo lives under `{tmp}` outside `<checkout>` so host.Locate does not hit `<checkout>/.trackers`
				-- (fixture.exec requires `<home>/.cache/` paths, so bareRepo uses process.exec directly, F1).
				local bareRepo = `{tmp}/bareRepo`
				fs.writeDir(`{bareRepo}/z-nile`)
				t.expect(process.exec("git", { "init", "-q", "--bare", "-b", "main", bareRepo }).ok)
					.toBe(true)
				fs.writeFile(
					`{bareRepo}/z-nile/projects.toml`,
					'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
				)
				for _, name in { "work", "idea", "watch-net", "watch-kick", "watch-bootstrap" } do
					local res = process.exec(znBin, { name }, { cwd = bareRepo, env = env })
					t.expect(res.code).toBe(1)
					t.expect(has(res.stderr, "refusing to run:")).toBe(true)
				end
				local exemptChecks: { { string } } = {
					{ "affected", "--touches", "z-nile/go", "z-nile/go/go.mod" },
					{ "roots", "--projects" },
					{ "guard-bash" },
					{ "watch-check" },
					{ "preflight", "--list" },
					{ "reach-check", "--bogus" },
					{ "vacuous-exempt", "--bogus" },
					{ "specs", "bogus" },
				}
				for _, argv in exemptChecks do
					local res = process.exec(
						znBin,
						argv,
						{ cwd = bareRepo, env = env, stdio = { stdin = "not-json" } }
					)
					t.expect(has(res.stderr, "refusing to run:")).toBe(false)
				end

				local emptyRepo = `{base}/emptyRepo`
				fs.writeDir(emptyRepo)
				t.expect(process.exec("git", { "init", "-q", "-b", "main", emptyRepo }).ok).toBe(true)

				local traceEnv = table.clone(env)
				traceEnv.ZN_SPEC_TRACE = "/nonexistent/bad-trace"
				local traceRes = fixture.exec(emptyRepo, znBin, { "roots" }, { env = traceEnv })
				t.expect(traceRes.code).toBe(2)

				local hostRepo = `{base}/hostRepo`
				fs.writeDir(`{hostRepo}/.trackers`)
				t.expect(process.exec("git", { "init", "-q", "-b", "main", hostRepo }).ok).toBe(true)
				for _, name in { "work", "idea", "watch-net", "watch-kick", "watch-bootstrap", "preflight" } do
					local res = fixture.exec(hostRepo, znBin, { name }, { env = env })
					t.expect(res.code).toBe(4)
				end

				local workUI = fixture.exec(emptyRepo, znBin, { "work", "--ui" }, { env = env })
				t.expect(workUI.code).toBe(0)
				t.expect(has(workUI.stdout, "# Work")).toBe(true)
				t.expect(has(workUI.stderr, "ZN_LIVE=off")).toBe(true)
				return nil
			end)
			if fs.isDir(tmp) then
				fs.removeDir(tmp)
			end
			if not ok then
				error(err, 0)
			end
		end
	)
end)
