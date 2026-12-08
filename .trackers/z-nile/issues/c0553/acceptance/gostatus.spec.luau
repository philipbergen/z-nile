--!strict
-- c0553 AC3: z-nile/go/internal/cmd/gostatus passes package unit tests and black-box Go
-- acceptance checks covering goreach string/require/runtime-load/alias scanning, pre- and
-- post-c0441 Luau command []string parsing, commands.go []string parsing, dual-command
-- detection, Load error formatting & baseRef rules, arg/flag refusal, unconditional
-- byte-for-byte golden Format parity, and live Luau parity while z-nile/engine exists.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local GOSTATUS_ACCEPTANCE_GO = [==[
package gostatus_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/gostatus"
	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
)

func TestC0553GoStatusAcceptance(t *testing.T) {
	req := "req" + "uire"

	// 1. ScanRequires skips comments and strings, detects static and dynamic requires.
	src := strings.Join([]string{
		"-- " + req + "(\"commented\")",
		"local a = " + req + "(\"./alpha\")",
		"local b = " + req + "(dynamicVar)",
		"local s = \"" + req + "('inside-string')\"",
	}, "\n")
	reqs := gostatus.ScanRequires(src)
	if len(reqs) != 2 || reqs[0].Spec != "./alpha" || reqs[0].Dynamic || !reqs[1].Dynamic {
		t.Fatalf("ScanRequires unexpected result: %+v", reqs)
	}

	// 2. ScanRuntimeLoads(source, isHostileHelper) matches goreach.luau:466-555:
	//    flags dynamic require, engine alias concat/interpolation/string.format, and hostile
	//    non-literal module=, while NEVER flagging luau.load or loadstring.
	if safe := gostatus.ScanRuntimeLoads("local f = luau.load(code)\nlocal g = loadstring(code)\n", false); len(safe) != 0 {
		t.Fatalf("ScanRuntimeLoads falsely flagged luau.load/loadstring: %+v", safe)
	}
	engPref := "@" + "znile/" + "engine/"
	dynSrc := strings.Join([]string{
		"local a = " + req + "(varName)",
		"local b = \"" + engPref + "\" .. name",
		"local c = `" + engPref + "{name}`",
		"local d = string.format(\"" + engPref + "%s\", name)",
	}, "\n")
	dynHits := gostatus.ScanRuntimeLoads(dynSrc, false)
	if len(dynHits) < 4 {
		t.Fatalf("ScanRuntimeLoads expected >=4 hits for dynamic require + concat/interp/format, got %d: %+v", len(dynHits), dynHits)
	}
	hostileSrc := "local h = hostile.run({ module = targetVar })\n"
	if hits := gostatus.ScanRuntimeLoads(hostileSrc, false); len(hits) != 1 {
		t.Fatalf("ScanRuntimeLoads(hostile, false) expected 1 hit, got %+v", hits)
	}
	if hits := gostatus.ScanRuntimeLoads(hostileSrc, true); len(hits) != 0 {
		t.Fatalf("ScanRuntimeLoads(hostile, true) expected 0 hits, got %+v", hits)
	}

	// 3. NamedAliases finds engine alias mentions and ignores non-.luau extensions.
	engineAlias := "@" + "znile/" + "engine/foo"
	shAlias := "@" + "znile/" + "lib/ac.sh"
	aliases := gostatus.NamedAliases("local x = \"" + engineAlias + "\"\nlocal y = \"" + shAlias + "\"\n")
	if len(aliases) != 1 || aliases[0] != engineAlias {
		t.Fatalf("NamedAliases unexpected result: %+v", aliases)
	}

	// 4. ParseLuauCommands returns sorted []string for both pre- and post-c0441 dispatch + bounded.pl.
	pre := "function cmd.beta() end\ncmd[\"alpha-cmd\"] = function() end\n"
	preCmds := gostatus.ParseLuauCommands(pre, true)
	if !slices.Equal(preCmds, []string{"alpha-cmd", "beta", "run"}) {
		t.Fatalf("ParseLuauCommands pre-c0441 = %v", preCmds)
	}
	post := "local cmd = { sync = " + req + "(\"./cmd/sync\"), [\"go-status\"] = " + req + "(\"./cmd/go-status\") }\n"
	postCmds := gostatus.ParseLuauCommands(post, false)
	if !slices.Equal(postCmds, []string{"go-status", "sync"}) {
		t.Fatalf("ParseLuauCommands post-c0441 = %v", postCmds)
	}

	// 5. ParseGoCommands parses var nativeGoCommands = []string{...} (stripping comments) into sorted []string.
	cmdsGo := "package main\nvar nativeGoCommands = []string{\n// \"ignored\",\n\"version\",\n/* \"also\", */\n\"help\",\n}\n"
	goCmds := gostatus.ParseGoCommands(cmdsGo)
	if !slices.Equal(goCmds, []string{"help", "version"}) {
		t.Fatalf("ParseGoCommands = %v", goCmds)
	}

	// 6. Analyze detects dual live command problem and Format prints expected sections.
	mainPath := filepath.Join("z-nile", "engine", "main.luau")
	cmdsGoPath := filepath.Join("z-nile", "go", "cmd", "zn", "commands.go")
	res := gostatus.Analyze(gostatus.AnalysisInput{
		Registry: projects.Registry{
			Projects: []projects.Project{{Name: "z-nile", Root: ".trackers/z-nile", Home: "z-nile"}},
		},
		Files: map[string]string{
			mainPath:   "function cmd.help() end\nfunction cmd.sync() end\n",
			cmdsGoPath: "package main\nvar nativeGoCommands = []string{\"help\"}\n",
		},
		AliasesByHome: map[string]map[string]string{
			"z-nile": {"tests": "tests", "znile": "."},
		},
		HasBoundedPl: false,
	})
	sawDual := false
	for _, p := range res.Problems {
		if strings.Contains(p, "dual live command") && strings.Contains(p, "help") {
			sawDual = true
		}
	}
	if !sawDual {
		t.Fatalf("Analyze failed to flag dual live command 'help': problems=%v", res.Problems)
	}
	formatted := gostatus.Format(res)
	for _, heading := range []string{
		"Commands (",
		"Engine Luau lines:",
		"Specs reaching engine Luau:",
	} {
		if !strings.Contains(formatted, heading) {
			t.Errorf("Format missing heading %q:\n%s", heading, formatted)
		}
	}

	// 7. Run refuses args/flags with exact usage and formats Load errors as "tracker go-status: <err>".
	emptyDir := t.TempDir()
	var out, errOut bytes.Buffer
	env := guardutil.Env{RepoRoot: emptyDir, Stdout: &out, Stderr: &errOut}
	if code := gostatus.Run(context.Background(), env, []string{"extra"}); code != 1 || !strings.Contains(errOut.String(), "usage: ./zn go-status") {
		t.Fatalf("gostatus.Run extra arg: code=%d stderr=%q", code, errOut.String())
	}
	errOut.Reset()
	if code := gostatus.Run(context.Background(), env, []string{"--flag"}); code != 1 || !strings.Contains(errOut.String(), "usage: ./zn go-status") {
		t.Fatalf("gostatus.Run flag: code=%d stderr=%q", code, errOut.String())
	}
	errOut.Reset()
	if code := gostatus.Run(context.Background(), env, nil); code != 1 || !strings.Contains(errOut.String(), "tracker go-status:") {
		t.Fatalf("gostatus.Run missing projects.toml: code=%d stderr=%q", code, errOut.String())
	}

	// 8. Unconditional synthetic golden repo byte-for-byte Format parity (survives c0524 cutover)
	//    + baseRef == "" works without .git, explicit invalid baseRef != "" returns error.
	goldenRepo := os.Getenv("C0553_GOLDEN_REPO")
	goldenNoGit := os.Getenv("C0553_GOLDEN_NOGIT")
	if goldenRepo == "" || goldenNoGit == "" {
		t.Fatal("missing C0553_GOLDEN_REPO or C0553_GOLDEN_NOGIT")
	}
	wantGolden := strings.Join([]string{
		"Commands (2 Go, 1 Luau):",
		"go-status  Luau",
		"help  Go",
		"version  Go",
		"",
		"Engine Luau lines:",
		"z-nile/engine  3 lines (1 files)",
		"z-nile/lib  0 lines (0 files)",
		"scripts  0 lines (0 files)",
		"total  3 lines (1 files)",
		"",
		"Specs reaching engine Luau:",
		"z-nile/tests/tooling  total=1  reaching=0  naming=0  through-helper=0  clean=1",
		"z-nile/tests/acceptance  total=0  reaching=0  naming=0  through-helper=0  clean=0",
		"z-nile/tests/meta  total=0  reaching=0  naming=0  through-helper=0  clean=0",
		".trackers/z-nile  total=0  reaching=0  naming=0  through-helper=0  clean=0",
		"total  total=1  reaching=0  naming=0  through-helper=0  clean=1",
		"",
		"Helpers naming engine Luau (0):",
		"(none)",
	}, "\n") + "\n"
	out.Reset()
	errOut.Reset()
	if code := gostatus.Run(context.Background(), guardutil.Env{RepoRoot: goldenRepo, Stdout: &out, Stderr: &errOut}, nil); code != 0 {
		t.Fatalf("gostatus.Run on golden repo failed (%d): %s", code, errOut.String())
	}
	if out.String() != wantGolden {
		t.Fatalf("golden go-status output mismatch:\n--- GOT ---\n%s\n--- WANT ---\n%s", out.String(), wantGolden)
	}
	if _, err := gostatus.Load(context.Background(), goldenRepo, "HEAD"); err != nil {
		t.Fatalf("gostatus.Load(goldenRepo, HEAD) failed: %v", err)
	}
	if _, err := gostatus.Load(context.Background(), goldenRepo, "nonexistent-ref-c0553"); err == nil {
		t.Fatal("gostatus.Load(goldenRepo, invalid baseRef) expected error")
	}
	if _, err := gostatus.Load(context.Background(), goldenNoGit, ""); err != nil {
		t.Fatalf("gostatus.Load(goldenNoGit, empty baseRef) must succeed without .git: %v", err)
	}
	if _, err := gostatus.Load(context.Background(), goldenNoGit, "HEAD"); err == nil {
		t.Fatal("gostatus.Load(goldenNoGit, explicit baseRef) expected error without .git")
	}

	// 9. When legacy Luau gostatus.luau still exists (pre-c0524), verify exact byte-for-byte parity against Luau.
	parityRepo := os.Getenv("C0553_PARITY_REPO")
	luauOutFile := os.Getenv("C0553_LUAU_OUT")
	if parityRepo != "" && luauOutFile != "" {
		luauBytes, err := os.ReadFile(luauOutFile)
		if err != nil {
			t.Fatalf("read luau output: %v", err)
		}
		out.Reset()
		errOut.Reset()
		if code := gostatus.Run(context.Background(), guardutil.Env{RepoRoot: parityRepo, Stdout: &out, Stderr: &errOut}, nil); code != 0 {
			t.Fatalf("gostatus.Run on parity repo failed (%d): %s", code, errOut.String())
		}
		if out.String() != string(luauBytes) {
			t.Fatalf("go-status stdout differs from Luau:\n--- GO ---\n%s\n--- LUAU ---\n%s", out.String(), string(luauBytes))
		}
	}
}
]==]

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(home)
	return {
		HOME = home,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

local function writeGoldenTree(dir: string)
	local engDir = `{dir}/z-nile/` .. "engine"
	fs.writeDir(engDir)
	fs.writeDir(`{dir}/z-nile/go/cmd/zn`)
	fs.writeDir(`{dir}/z-nile/tests/tooling`)
	fs.writeFile(`{dir}/z-nile/projects.toml`, '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n')
	fs.writeFile(`{engDir}/main.luau`, '--!strict\nlocal cmd = {}\ncmd["go-status"] = function() end\n')
	fs.writeFile(
		`{dir}/z-nile/go/cmd/zn/commands.go`,
		'package main\nvar nativeGoCommands = []string{"help", "version"}\n'
	)
	fs.writeFile(`{dir}/z-nile/tests/tooling/clean.spec.luau`, "--!strict\nreturn {}\n")
end

return t.spec("c0553 AC3 Go go-status", function(it)
	it(
		"z-nile/go/internal/cmd/gostatus passes unit tests and black-box goreach scanning, dual-command, and gostatus formatting parity checks",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			t.assert(fs.isDir(`{goDir}/internal/cmd/gostatus`), "missing z-nile/go/internal/cmd/gostatus")

			local base = freshDir(".cache/c0553-gostatus")
			local env = goEnv(base)

			-- Run package unit tests directly.
			local unitRes = process.exec("go", { "test", "-count=1", "./internal/cmd/gostatus" }, {
				cwd = goDir,
				env = env,
			})
			t.assert(unitRes.ok, `go test gostatus failed:\n{unitRes.stdout}\n{unitRes.stderr}`)

			-- Build self-contained synthetic golden repos (with and without .git) that survive c0524 cutover.
			local goldenRepo = `{base}/golden-repo`
			fs.writeDir(goldenRepo)
			t.assert(
				process.exec("git", { "init", "-q", "-b", "main", goldenRepo }).ok,
				"git init goldenRepo failed"
			)
			fixture.git(goldenRepo, { "config", "user.name", "c0553-golden" })
			fixture.git(goldenRepo, { "config", "user.email", "c0553-golden@example.invalid" })
			writeGoldenTree(goldenRepo)
			fixture.git(goldenRepo, { "add", "-A" })
			fixture.git(goldenRepo, { "commit", "-qm", "seed" })

			local goldenNoGit = `{base}/golden-nogit`
			fs.writeDir(goldenNoGit)
			writeGoldenTree(goldenNoGit)

			env.C0553_GOLDEN_REPO = goldenRepo
			env.C0553_GOLDEN_NOGIT = goldenNoGit

			-- Pre-c0524: while legacy Luau gostatus.luau exists, capture Luau output for live byte-for-byte parity.
			local legacyGoStatus = `{top}/z-nile/` .. "engine/gostatus.luau"
			if fs.isFile(legacyGoStatus) then
				local parityRepo = `{base}/parity-repo`
				fs.writeDir(parityRepo)
				t.assert(
					process.exec("git", { "init", "-q", "-b", "main", parityRepo }).ok,
					"git init parityRepo failed"
				)
				fixture.git(parityRepo, { "config", "user.name", "c0553-gostatus" })
				fixture.git(parityRepo, { "config", "user.email", "c0553-gostatus@example.invalid" })
				t.assert(process.exec("cp", { `{top}/zn`, `{parityRepo}/zn` }).ok, "cp zn failed")
				fs.writeDir(`{parityRepo}/z-nile`)
				for _, sub in { "engine", "lib", "roots.luau" } do
					local cp = process.exec("cp", { "-R", `{top}/z-nile/{sub}`, `{parityRepo}/z-nile/{sub}` })
					t.assert(cp.ok, `cp {sub} failed: {cp.stderr}`)
				end
				if fs.isFile(`{top}/.luaurc`) then
					process.exec("cp", { `{top}/.luaurc`, `{parityRepo}/.luaurc` })
				end
				fs.writeFile(
					`{parityRepo}/z-nile/projects.toml`,
					'[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
				)
				fs.writeDir(`{parityRepo}/z-nile/go/cmd/zn`)
				fs.writeFile(
					`{parityRepo}/z-nile/go/cmd/zn/commands.go`,
					'package main\nvar nativeGoCommands = []string{"help", "version"}\n'
				)
				fs.writeDir(`{parityRepo}/z-nile/tests/tooling`)
				fs.writeFile(`{parityRepo}/z-nile/tests/tooling/clean.spec.luau`, "--!strict\nreturn {}\n")
				fixture.git(parityRepo, { "add", "-A" })
				fixture.git(parityRepo, { "commit", "-qm", "seed" })

				local luauRun = fixture.exec(parityRepo, "bash", { "./zn", "go-status" }, {
					env = { ZN_GO_BIN = "", ZN_LIVE = "off" },
				})
				t.assert(luauRun.ok, `Luau go-status on parityRepo failed: {luauRun.stderr}{luauRun.stdout}`)
				local luauOutFile = `{base}/luau-gostatus.txt`
				fs.writeFile(luauOutFile, luauRun.stdout)
				env.C0553_PARITY_REPO = parityRepo
				env.C0553_LUAU_OUT = luauOutFile
			end

			-- Run black-box Go acceptance tests on a scratch copy of z-nile/go.
			local scratchGo = `{base}/go`
			local cpRes = process.exec("cp", { "-R", goDir, scratchGo })
			t.assert(cpRes.ok, `cp z-nile/go failed: {cpRes.stderr}`)

			fs.writeFile(
				`{scratchGo}/internal/cmd/gostatus/c0553_gostatus_acceptance_test.go`,
				GOSTATUS_ACCEPTANCE_GO
			)
			local accRes = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestC0553GoStatusAcceptance$",
				"./internal/cmd/gostatus",
			}, { cwd = scratchGo, env = env })
			t.assert(
				accRes.ok
					and string.find(accRes.stdout, "--- PASS: TestC0553GoStatusAcceptance", 1, true)
						~= nil,
				`TestC0553GoStatusAcceptance failed:\n{accRes.stdout}\n{accRes.stderr}`
			)
		end
	)
end)
