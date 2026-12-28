package d0724_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func cleanPathWithoutDispatchWrapper() string {
	var out []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" || strings.HasSuffix(filepath.ToSlash(filepath.Clean(dir)), "/z-nile/bin") {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func realGitPath() string {
	for _, dir := range filepath.SplitList(cleanPathWithoutDispatchWrapper()) {
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func isolatedEnv(t *testing.T, base []string, fakeHome string, overrides map[string]string) []string {
	t.Helper()
	xdg := filepath.Join(fakeHome, ".cache")
	if err := os.MkdirAll(xdg, 0o755); err != nil {
		t.Fatal(err)
	}
	m := map[string]string{
		"PATH":                cleanPathWithoutDispatchWrapper(),
		"HOME":                fakeHome,
		"XDG_CACHE_HOME":      xdg,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_CONFIG_GLOBAL":   "/dev/null",
		"ZN_DISPATCH":         "",
		"ZN_DISPATCH_DIR":     "",
		"ZN_DISPATCH_HOME":    "",
		"ZN_DISPATCHER_PID":   "",
		"ZN_PUBLISH_BROKER":   "",
		"ZN_PUBLISH_TOKEN":    "",
		"ZN_AGENT_GH_TOKEN":   "",
		"ZN_PREBUILT_ZN":      "",
		"ZN_GO_BIN":           "",
		"ZN_LIVE":             "off",
	}
	for k, v := range overrides {
		m[k] = v
	}
	out := make([]string, 0, len(base)+len(m))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok {
			if _, drop := m[k]; drop {
				continue
			}
		}
		out = append(out, kv)
	}
	for k, v := range m {
		if v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGitPath(), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func runCmd(dir string, env []string, name string, args ...string) (int, string, string) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = -1
			stderr.WriteString(err.Error())
		}
	}
	return code, stdout.String(), stderr.String()
}

func repoTop(t *testing.T) string {
	t.Helper()
	top := os.Getenv("D0724_REPO_TOP")
	if top != "" {
		return top
	}
	return runGit(t, ".", "rev-parse", "--show-toplevel")
}

func copyFile(t *testing.T, src, dst string, mode os.FileMode) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(dst), err)
	}
	if err := os.WriteFile(dst, b, mode); err != nil {
		t.Fatalf("write %s: %v", dst, err)
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("readdir %s: %v", src, err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dst, err)
	}
	for _, e := range entries {
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			copyDir(t, sp, dp)
			continue
		}
		info, err := e.Info()
		if err != nil {
			t.Fatalf("stat %s: %v", sp, err)
		}
		copyFile(t, sp, dp, info.Mode().Perm())
	}
}

func physDir(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatalf("eval symlinks %s: %v", p, err)
	}
	return r
}

func assertNoPath(t *testing.T, label, p string) {
	t.Helper()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("%s wrote forbidden path %s (err=%v)", label, p, err)
	}
}

func TestD0724AC1_CheckPlanWriteNothingAndScratchValidation(t *testing.T) {
	top := repoTop(t)
	tmp := t.TempDir()
	fakeHome := filepath.Join(tmp, "home")
	repo := filepath.Join(tmp, "repo")
	scratch := filepath.Join(tmp, "scratch")
	if err := os.MkdirAll(filepath.Join(scratch, ".fseventsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	noLog := filepath.Join(scratch, ".fseventsd", "no_log")
	if err := os.WriteFile(noLog, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	copyFile(t, filepath.Join(top, "zn"), filepath.Join(repo, "zn"), 0o755)
	copyFile(t, filepath.Join(top, "z-nile", "check.sh"), filepath.Join(repo, "z-nile", "check.sh"), 0o755)
	copyFile(t, filepath.Join(top, "z-nile", "projects.toml"), filepath.Join(repo, "z-nile", "projects.toml"), 0o644)
	copyFile(t, filepath.Join(top, "z-nile", "settings.toml"), filepath.Join(repo, "z-nile", "settings.toml"), 0o644)
	copyDir(t, filepath.Join(top, "z-nile", "lib"), filepath.Join(repo, "z-nile", "lib"))

	// Minimal Go module with cmd/zn and cmd/goaffected (exercises go_in go run ./cmd/goaffected fallback).
	goMod := "module znile\n\ngo 1.24\n"
	goMain := `package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "roots" {
		fmt.Println("z-nile\tz-nile\t.trackers/z-nile")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "affected" {
		for _, a := range os.Args[2:] {
			if a == "--go" {
				fmt.Println("./internal/publish")
				return
			}
		}
		fmt.Println("z-nile")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "run" {
		for i, a := range os.Args[2:] {
			if a == "--" && i+3 < len(os.Args) {
				cmd := exec.Command(os.Args[i+3], os.Args[i+4:]...)
				cmd.Stdout = os.Stdout
				cmd.Stderr = os.Stderr
				cmd.Stdin = os.Stdin
				if err := cmd.Run(); err != nil {
					if ee, ok := err.(*exec.ExitError); ok {
						os.Exit(ee.ExitCode())
					}
					os.Exit(1)
				}
				return
			}
		}
	}
}
`
	goAff := `package main

import "fmt"

func main() {
	fmt.Println("./internal/publish")
}
`
	for rel, body := range map[string]string{
		"z-nile/go/go.mod":                 goMod,
		"z-nile/go/cmd/zn/main.go":         goMain,
		"z-nile/go/cmd/goaffected/main.go": goAff,
	} {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "-c", "user.name=d0724", "-c", "user.email=d0724@example.invalid", "add", "-A")
	runGit(t, repo, "-c", "user.name=d0724", "-c", "user.email=d0724@example.invalid", "commit", "-qm", "seed")

	// Symlinked XDG_CACHE_HOME deterministically forces go_shared_cache to fall back to <repo>/.cache/go-build
	// whenever GOCACHE is left unset (z-nile/lib/goenv.sh:45).
	realCache := filepath.Join(fakeHome, ".cache")
	if err := os.MkdirAll(realCache, 0o755); err != nil {
		t.Fatal(err)
	}
	symCache := filepath.Join(tmp, "xdg-cache-link")
	if err := os.Symlink(realCache, symCache); err != nil {
		t.Fatal(err)
	}

	physScratch := physDir(t, scratch)
	baseEnv := isolatedEnv(t, os.Environ(), fakeHome, map[string]string{
		"XDG_CACHE_HOME": symCache,
		"ZN_MEASURED":    "",
		"ZN_SCRATCH_DIR": scratch,
		"GOCACHE":        "",
	})

	checkNoWrites := func(label string) {
		assertNoPath(t, label, filepath.Join(repo, ".cache"))
		assertNoPath(t, label, filepath.Join(scratch, "tmp"))
		assertNoPath(t, label, filepath.Join(scratch, "go-build"))
	}
	assertGoAffectedOK := func(label, out, errOut string) {
		if strings.Contains(errOut, "goaffected failed") {
			t.Fatalf("%s: cmd/goaffected failed:\nstdout=%s\nstderr=%s", label, out, errOut)
		}
		if want := "go test: pickman_signal_jail -- go test ./internal/publish in z-nile/go"; !strings.Contains(out, want) {
			t.Fatalf("%s: plan output missing %q:\nstdout=%s\nstderr=%s", label, want, out, errOut)
		}
	}

	// 1. Missing .cache/bin/zn, GOCACHE unset, cmd/goaffected present, no_log: yes.
	code, out, errOut := runCmd(repo, baseEnv, "bash", "z-nile/check.sh", "--project", "z-nile", "--plan")
	if code != 0 {
		t.Fatalf("plan (missing bin, no_log=yes) failed (%d):\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if want := fmt.Sprintf("scratch: %s (no_log: yes)", physScratch); !strings.Contains(out, want) {
		t.Fatalf("plan output missing %q:\n%s", want, out)
	}
	assertGoAffectedOK("plan (missing bin, no_log=yes)", out, errOut)
	checkNoWrites("plan (missing bin, no_log=yes)")

	// 2. Flag order: --plan --full must also write nothing.
	code, out, errOut = runCmd(repo, baseEnv, "bash", "z-nile/check.sh", "--project", "z-nile", "--plan", "--full")
	if code != 0 {
		t.Fatalf("plan (--plan --full) failed (%d):\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	checkNoWrites("plan (--plan --full)")

	// 3. ZN_MEASURED=1 inner entry must also write nothing.
	measuredEnv := isolatedEnv(t, os.Environ(), fakeHome, map[string]string{
		"XDG_CACHE_HOME": symCache,
		"ZN_MEASURED":    "1",
		"ZN_SCRATCH_DIR": scratch,
		"GOCACHE":        "",
	})
	code, out, errOut = runCmd(repo, measuredEnv, "bash", "z-nile/check.sh", "--project", "z-nile", "--plan")
	if code != 0 {
		t.Fatalf("plan (ZN_MEASURED=1) failed (%d):\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	assertGoAffectedOK("plan (ZN_MEASURED=1)", out, errOut)
	checkNoWrites("plan (ZN_MEASURED=1)")

	// 4. Stale .cache/bin/zn (missing .id, then newer main.go) must not overwrite .cache/bin/zn or write go-build.
	staleBin := filepath.Join(repo, ".cache", "bin", "zn")
	if err := os.MkdirAll(filepath.Dir(staleBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staleBin, []byte("#!/bin/sh\nexit 99\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCmd(repo, baseEnv, "bash", "z-nile/check.sh", "--project", "z-nile", "--plan")
	if code != 0 {
		t.Fatalf("plan (stale bin without .id) failed (%d):\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if b, err := os.ReadFile(staleBin); err != nil || string(b) != "#!/bin/sh\nexit 99\n" {
		t.Fatalf("check.sh --plan overwrote stale bin: err=%v body=%q", err, string(b))
	}
	assertGoAffectedOK("plan (stale bin without .id)", out, errOut)
	assertNoPath(t, "plan (stale bin without .id)", filepath.Join(repo, ".cache", "bin", "zn.id"))
	assertNoPath(t, "plan (stale bin without .id)", filepath.Join(repo, ".cache", "go-build"))
	assertNoPath(t, "plan (stale bin without .id)", filepath.Join(scratch, "tmp"))
	assertNoPath(t, "plan (stale bin without .id)", filepath.Join(scratch, "go-build"))

	// Seed an older zn.id so main.go is newer than zn.id.
	staleID := filepath.Join(repo, ".cache", "bin", "zn.id")
	if err := os.WriteFile(staleID, []byte("old123456789\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(staleID, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCmd(repo, baseEnv, "bash", "z-nile/check.sh", "--project", "z-nile", "--plan")
	if code != 0 {
		t.Fatalf("plan (stale bin older .id) failed (%d):\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if b, err := os.ReadFile(staleID); err != nil || string(b) != "old123456789\n" {
		t.Fatalf("check.sh --plan modified stale zn.id: err=%v body=%q", err, string(b))
	}
	assertGoAffectedOK("plan (stale bin older .id)", out, errOut)
	assertNoPath(t, "plan (stale bin older .id)", filepath.Join(repo, ".cache", "go-build"))
	assertNoPath(t, "plan (stale bin older .id)", filepath.Join(scratch, "tmp"))
	assertNoPath(t, "plan (stale bin older .id)", filepath.Join(scratch, "go-build"))
	if err := os.RemoveAll(filepath.Join(repo, ".cache")); err != nil {
		t.Fatal(err)
	}

	// 4b. Prebuilt/fresh zn with GOCACHE unset and symlinked XDG_CACHE_HOME (unmeasured and ZN_MEASURED=1)
	// must isolate GOCACHE/GOTMPDIR so go_in go run ./cmd/goaffected never creates <repo>/.cache/go-build.
	planZNStub := filepath.Join(tmp, "prebuilt-zn")
	planZNBody := "#!/bin/sh\ncase \"$1\" in\n  roots) if [ \"$2\" = --projects ]; then printf 'z-nile\\tz-nile\\t.trackers/z-nile\\n'; else echo z-nile; fi; exit 0 ;;\n  affected) for a in \"$@\"; do [ \"$a\" = --go ] && { echo ./internal/publish; exit 0; }; done; echo z-nile; exit 0 ;;\n  run) while [ $# -gt 0 ] && [ \"$1\" != -- ]; do shift; done; shift; exec \"$@\" ;;\n  *) exit 0 ;;\nesac\n"
	if err := os.WriteFile(planZNStub, []byte(planZNBody), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		label    string
		measured string
		prebuilt bool
	}{
		{label: "plan (prebuilt zn, GOCACHE unset)", measured: "", prebuilt: true},
		{label: "plan (prebuilt zn, ZN_MEASURED=1, GOCACHE unset)", measured: "1", prebuilt: true},
		{label: "plan (fresh .cache/bin/zn, GOCACHE unset)", measured: "", prebuilt: false},
		{label: "plan (fresh .cache/bin/zn, ZN_MEASURED=1, GOCACHE unset)", measured: "1", prebuilt: false},
	} {
		envOverrides := map[string]string{
			"XDG_CACHE_HOME": symCache,
			"ZN_MEASURED":    tc.measured,
			"ZN_SCRATCH_DIR": scratch,
			"GOCACHE":        "",
			"GOTMPDIR":       "",
		}
		if tc.prebuilt {
			envOverrides["ZN_PREBUILT_ZN"] = planZNStub
		} else {
			if err := os.MkdirAll(filepath.Join(repo, ".cache", "bin"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, ".cache", "bin", "zn"), []byte(planZNBody), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, ".cache", "bin", "zn.id"), []byte("fresh123456789\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			future := time.Now().Add(time.Minute)
			if err := os.Chtimes(filepath.Join(repo, ".cache", "bin", "zn.id"), future, future); err != nil {
				t.Fatal(err)
			}
		}
		tcEnv := isolatedEnv(t, os.Environ(), fakeHome, envOverrides)
		code, out, errOut = runCmd(repo, tcEnv, "bash", "z-nile/check.sh", "--project", "z-nile", "--plan")
		if code != 0 {
			t.Fatalf("%s failed (%d):\nstdout=%s\nstderr=%s", tc.label, code, out, errOut)
		}
		assertGoAffectedOK(tc.label, out, errOut)
		if tc.prebuilt {
			checkNoWrites(tc.label)
		} else {
			assertNoPath(t, tc.label, filepath.Join(repo, ".cache", "go-build"))
			assertNoPath(t, tc.label, filepath.Join(scratch, "tmp"))
			assertNoPath(t, tc.label, filepath.Join(scratch, "go-build"))
			if err := os.RemoveAll(filepath.Join(repo, ".cache")); err != nil {
				t.Fatal(err)
			}
		}
	}

	// 5. Without .fseventsd/no_log reports no_log: no and writes nothing.
	if err := os.Remove(noLog); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCmd(repo, baseEnv, "bash", "z-nile/check.sh", "--project", "z-nile", "--plan")
	if code != 0 {
		t.Fatalf("plan (no_log=no) failed (%d):\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if want := fmt.Sprintf("scratch: %s (no_log: no)", physScratch); !strings.Contains(out, want) {
		t.Fatalf("plan output missing %q:\n%s", want, out)
	}
	assertGoAffectedOK("plan (no_log=no)", out, errOut)
	checkNoWrites("plan (no_log=no)")

	// 5b. Without ZN_SCRATCH_DIR (default --plan invocation, both unmeasured and ZN_MEASURED=1),
	// check.sh --plan must not crash on unbound _zn_here, must omit scratch:, succeed on cmd/goaffected,
	// and write nothing to <repo>/.cache.
	for _, measured := range []string{"", "1"} {
		label := "plan (no ZN_SCRATCH_DIR, ZN_MEASURED=" + measured + ")"
		noScratchEnv := isolatedEnv(t, os.Environ(), fakeHome, map[string]string{
			"XDG_CACHE_HOME": symCache,
			"ZN_MEASURED":    measured,
			"ZN_SCRATCH_DIR": "",
			"GOCACHE":        "",
			"GOTMPDIR":       "",
		})
		code, out, errOut = runCmd(repo, noScratchEnv, "bash", "z-nile/check.sh", "--project", "z-nile", "--plan")
		if code != 0 {
			t.Fatalf("%s failed (%d):\nstdout=%s\nstderr=%s", label, code, out, errOut)
		}
		if strings.Contains(out, "scratch:") {
			t.Fatalf("%s unexpectedly printed scratch line:\n%s", label, out)
		}
		assertGoAffectedOK(label, out, errOut)
		checkNoWrites(label)
	}

	// 6. Invalid ZN_SCRATCH_DIR values fail closed (exit 2) and write nothing.
	symScratch := filepath.Join(tmp, "scratch-link")
	if err := os.Symlink(scratch, symScratch); err != nil {
		t.Fatal(err)
	}
	insideRepo := filepath.Join(repo, "inside-scratch")
	if err := os.MkdirAll(insideRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	repoAlias := filepath.Join(tmp, "repo-alias")
	if err := os.Symlink(repo, repoAlias); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"relative/scratch",
		filepath.Join(tmp, "missing-scratch"),
		symScratch,
		insideRepo,
		filepath.Join(repoAlias, "inside-scratch"),
	} {
		badEnv := isolatedEnv(t, os.Environ(), fakeHome, map[string]string{
			"ZN_MEASURED":    "",
			"ZN_SCRATCH_DIR": bad,
			"GOCACHE":        "",
		})
		code, out, errOut = runCmd(repo, badEnv, "bash", "z-nile/check.sh", "--project", "z-nile", "--plan")
		if code != 2 || !strings.Contains(errOut, "ZN_SCRATCH_DIR") {
			t.Fatalf("invalid ZN_SCRATCH_DIR=%q: code=%d want=2 stdout=%q stderr=%q", bad, code, out, errOut)
		}
		checkNoWrites("invalid ZN_SCRATCH_DIR=" + bad)
	}

	// 7. check.sh --static routes GOCACHE, GOTMPDIR, and TMPDIR into <scratch>/{go-build,tmp} and stamps both.
	// Emit ./internal/publish from cmd/goaffected so go_checks=1 and check.sh runs `go_in go vet ./...` directly
	// (independent of gobuild.sh, which sets scratch dirs on its own).
	goLog := filepath.Join(tmp, "go-env.log")
	stubBin := filepath.Join(tmp, "stub-bin")
	if err := os.MkdirAll(stubBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fakeHome, ".lune", ".typedefs", "0.10.5"), 0o755); err != nil {
		t.Fatal(err)
	}
	goStub := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = version ]; then echo \"go version go1.24.0 darwin/arm64\"; exit 0; fi\nif [ \"$1\" = env ] && [ \"$2\" = GOVERSION ]; then echo \"go1.24.0\"; exit 0; fi\nif [ \"$1\" = run ] && [ \"$2\" = ./cmd/goaffected ]; then echo \"./internal/publish\"; exit 0; fi\nprintf 'CMD=%%s GOCACHE=%%s GOTMPDIR=%%s TMPDIR=%%s\\n' \"$1\" \"$GOCACHE\" \"$GOTMPDIR\" \"$TMPDIR\" >> %q\nexit 0\n", goLog)
	if err := os.WriteFile(filepath.Join(stubBin, "go"), []byte(goStub), 0o755); err != nil {
		t.Fatal(err)
	}
	znStub := "#!/bin/sh\ncase \"$1\" in\n  roots) if [ \"$2\" = --projects ]; then printf 'z-nile\\tz-nile\\t.trackers/z-nile\\n'; else echo z-nile; fi; exit 0 ;;\n  affected) for a in \"$@\"; do [ \"$a\" = --go ] && { echo ./internal/publish; exit 0; }; done; echo no; exit 0 ;;\n  *) exit 0 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(stubBin, "zn"), []byte(znStub), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"stylua", "selene", "luau-lsp", "curl", "lune"} {
		body := "#!/bin/sh\nexit 0\n"
		if tool == "curl" {
			body = "#!/bin/sh\no=; while [ $# -gt 0 ]; do [ \"$1\" = -o ] && o=$2; shift; done; [ -n \"$o\" ] && echo '-- defs' > \"$o\"; exit 0\n"
		} else if tool == "lune" {
			body = "#!/bin/sh\nif [ \"$1\" = --version ]; then echo \"lune 0.10.5\"; fi\nexit 0\n"
		}
		if err := os.WriteFile(filepath.Join(stubBin, tool), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	staticEnv := isolatedEnv(t, os.Environ(), fakeHome, map[string]string{
		"PATH":           stubBin + string(os.PathListSeparator) + cleanPathWithoutDispatchWrapper(),
		"ZN_GO_BIN":      filepath.Join(stubBin, "zn"),
		"ZN_MEASURED":    "1",
		"ZN_SCRATCH_DIR": scratch,
		"GOCACHE":        "",
	})
	code, out, errOut = runCmd(repo, staticEnv, "bash", "z-nile/check.sh", "--project", "z-nile", "--static")
	if code != 0 {
		t.Fatalf("check.sh --static with ZN_SCRATCH_DIR failed (%d):\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	logged, err := os.ReadFile(goLog)
	if err != nil {
		t.Fatalf("read go-env.log: %v", err)
	}
	ls := string(logged)
	wantVet := fmt.Sprintf(
		"CMD=vet GOCACHE=%s GOTMPDIR=%s TMPDIR=%s",
		filepath.Join(physScratch, "go-build"),
		filepath.Join(physScratch, "tmp"),
		filepath.Join(physScratch, "tmp"),
	)
	if !strings.Contains(ls, wantVet) {
		t.Fatalf("static go env missing go_in vet line %q:\n%s", wantVet, ls)
	}
	for _, sub := range []string{"tmp", "go-build"} {
		marker := filepath.Join(physScratch, sub, ".metadata_never_index")
		if info, err := os.Lstat(marker); err != nil || info.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("expected plain marker %s (err=%v)", marker, err)
		}
	}
	assertNoPath(t, "static with ZN_SCRATCH_DIR", filepath.Join(repo, ".cache", "go-build"))
}

func TestD0724AC3_HotZnliveWireContractAndBusSync(t *testing.T) {
	bin := os.Getenv("D0724_ZNLIVE_BIN")
	if bin == "" {
		t.Fatal("missing D0724_ZNLIVE_BIN")
	}
	tmp := t.TempDir()
	fakeHome := filepath.Join(tmp, "home")
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	stateDir := filepath.Join(tmp, "live")
	sockDir := strings.TrimRight(os.TempDir(), "/")
	if strings.HasPrefix(sockDir, "/private/var/") {
		sockDir = strings.TrimPrefix(sockDir, "/private")
	}
	runGit(t, tmp, "init", "-q", "--bare", "-b", "main", origin)
	runGit(t, tmp, "clone", "-q", origin, repo)
	runGit(t, repo, "config", "user.name", "d0724")
	runGit(t, repo, "config", "user.email", "d0724@example.invalid")

	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile("z-nile/app/index.html", "<!doctype html><title>app</title>")
	writeFile("z-nile/app/live.js", "// live")
	writeFile(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"velocity\"\npurpose = \"Speed.\"\n")
	for i := 1; i <= 220; i++ {
		id := fmt.Sprintf("c%04d", i)
		writeFile(".trackers/z-nile/issues/"+id+"/"+id+".md", fmt.Sprintf(
			"---\nid: %s\ntype: chore\ntitle: Item %d\nslug: item-%d\nraft: \ndepends_on: []\ntributary: velocity\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-15\nstatus: prepared-a-b-c\n---\n\n# %s\n",
			id, i, i, id,
		))
	}
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "seed 220 items")
	runGit(t, repo, "push", "-q", "-u", "origin", "main")
	mainBefore := runGit(t, origin, "rev-parse", "refs/heads/main")

	wtPrep := filepath.Join(repo, ".worktree", "prep-waiting-item")
	runGit(t, repo, "worktree", "add", "-q", "-b", "prep-waiting-item", wtPrep, "origin/main")
	wtIssueDir := filepath.Join(wtPrep, ".trackers", "z-nile", "issues", "c0221")
	if err := os.MkdirAll(wtIssueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtIssueDir, "c0221.md"), []byte(
		"---\nid: c0221\ntype: chore\ntitle: Waiting Design\nslug: waiting-item\nraft: \ndepends_on: []\ntributary: velocity\nrisk: normal\nsize: 30\nemergent: false\ndesign: ready\ncreated: 2026-12-15\nstatus: prepared-a-b-c\n---\n\n# c0221: Waiting Design\n\n## Problem\nWaiting problem.\n\n## Non-goals\nnone\n\n## Solution\nWaiting solution.\n\n## Design\nWaiting design details.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- check.sh :: AC1 -> AC1\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: passes\n\n## Open to the human\nnone\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtIssueDir, "check.sh"), []byte(
		"#!/usr/bin/env bash\ncheck() { :; }\nfinish() { :; }\ncheck \"AC1: passes\" true\nfinish\n",
	), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtIssueDir, "guesses.md"), []byte(
		"# guesses\n- G1 (design, 2026-12-15): which port Chose: ephemeral Why: no clashes\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	srvEnv := isolatedEnv(t, os.Environ(), fakeHome, map[string]string{
		"ZN_LIVE":         "",
		"ZN_LIVE_SOCKDIR": sockDir,
	})
	srv := exec.Command(bin, "serve", "--dir", stateDir, "--repo-root", repo, "--sock-dir", sockDir, "--http", "--port", "0", "--bus-sync-every", "200ms", "--lost-after", "60s")
	srv.Env = srvEnv
	var srvErr bytes.Buffer
	srv.Stderr = &srvErr
	if err := srv.Start(); err != nil {
		t.Fatalf("start znlive serve: %v", err)
	}
	t.Cleanup(func() {
		_ = srv.Process.Signal(os.Interrupt)
		_ = srv.Wait()
	})

	var httpAddr string
	httpFile := filepath.Join(stateDir, "http")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(httpFile); err == nil && strings.TrimSpace(string(b)) != "" {
			httpAddr = strings.TrimSpace(string(b))
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if httpAddr == "" {
		t.Fatalf("znlive serve did not write http addr within 5s: stderr=%s", srvErr.String())
	}

	callOp := func(args ...string) map[string]any {
		full := append([]string{args[0], "--dir", stateDir}, args[1:]...)
		code, out, errOut := runCmd(repo, srvEnv, bin, full...)
		if code != 0 {
			t.Fatalf("znlive %v failed (%d): stdout=%s stderr=%s", args, code, out, errOut)
		}
		var rep map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &rep); err != nil {
			t.Fatalf("znlive %v invalid json %q: %v", args, out, err)
		}
		return rep
	}

	callOp("index-list")
	for _, op := range []string{"index-list", "index-status", "index-work"} {
		rep := callOp(op)
		if hit, _ := rep["hit"].(bool); !hit {
			t.Fatalf("op %s did not return warm hit=true: %+v", op, rep)
		}
	}

	client := &http.Client{Timeout: 5 * time.Second}
	bodies := map[string][]byte{}
	for _, path := range []string{"/api/units", "/api/themes", "/api/approvals", "/api/state"} {
		resp, err := client.Get("http://" + httpAddr + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 || !json.Valid(b) {
			t.Fatalf("GET %s status=%d err=%v valid=%v", path, resp.StatusCode, err, json.Valid(b))
		}
		bodies[path] = b
	}

	var unitsEnv struct {
		State string `json:"state"`
		Facts struct {
			Version int              `json:"version"`
			Units   []map[string]any `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(bodies["/api/units"], &unitsEnv); err != nil || unitsEnv.State != "ok" || unitsEnv.Facts.Version != 1 || len(unitsEnv.Facts.Units) < 220 {
		t.Fatalf("/api/units schema mismatch: err=%v state=%q version=%d count=%d", err, unitsEnv.State, unitsEnv.Facts.Version, len(unitsEnv.Facts.Units))
	}
	var themesEnv struct {
		State string `json:"state"`
		Facts struct {
			Version int              `json:"version"`
			Themes  []map[string]any `json:"themes"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(bodies["/api/themes"], &themesEnv); err != nil || themesEnv.State != "ok" || themesEnv.Facts.Version != 1 || len(themesEnv.Facts.Themes) == 0 {
		t.Fatalf("/api/themes schema mismatch: err=%v state=%q version=%d count=%d", err, themesEnv.State, themesEnv.Facts.Version, len(themesEnv.Facts.Themes))
	}
	var apEnv struct {
		State string `json:"state"`
		Facts struct {
			Version int `json:"version"`
			Themes  []struct {
				Rafts []struct {
					Tickets []struct {
						ID      string           `json:"id"`
						Hash    string           `json:"hash"`
						Why     string           `json:"why"`
						Guesses []map[string]any `json:"guesses"`
					} `json:"tickets"`
				} `json:"rafts"`
			} `json:"themes"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(bodies["/api/approvals"], &apEnv); err != nil || apEnv.State != "ok" || apEnv.Facts.Version != 2 {
		t.Fatalf("/api/approvals schema mismatch: err=%v state=%q version=%d", err, apEnv.State, apEnv.Facts.Version)
	}
	foundWaiting := false
	for _, th := range apEnv.Facts.Themes {
		for _, rf := range th.Rafts {
			for _, tk := range rf.Tickets {
				if tk.ID == "c0221" && tk.Hash != "" && tk.Why != "" && len(tk.Guesses) >= 1 {
					foundWaiting = true
				}
			}
		}
	}
	if !foundWaiting {
		t.Fatalf("/api/approvals missing .worktree/prep-waiting-item c0221: %s", string(bodies["/api/approvals"]))
	}
	var stateEnv struct {
		Seq     *int64           `json:"seq"`
		Now     *float64         `json:"now"`
		Workers []map[string]any `json:"workers"`
		Claims  []map[string]any `json:"claims"`
	}
	if err := json.Unmarshal(bodies["/api/state"], &stateEnv); err != nil || stateEnv.Seq == nil || stateEnv.Now == nil || *stateEnv.Now <= 0 || stateEnv.Workers == nil || stateEnv.Claims == nil {
		t.Fatalf("/api/state schema mismatch: err=%v body=%s", err, string(bodies["/api/state"]))
	}

	callOp("register", "--worker", "w1", "--cli", "claude", "--pid", fmt.Sprint(os.Getpid()))
	callOp("claim", "--worker", "w1", "--unit", "c0001", "--activity", "design")
	_, _, _ = runCmd(repo, srvEnv, bin, "bus-sync", "--dir", stateDir)
	syncDeadline := time.Now().Add(10 * time.Second)
	var claimsSHA, beatsSHA string
	for time.Now().Before(syncDeadline) {
		cCode, cOut, _ := runCmd(origin, srvEnv, realGitPath(), "rev-parse", "--verify", "refs/zn/state/claims")
		bCode, bOut, _ := runCmd(origin, srvEnv, realGitPath(), "rev-parse", "--verify", "refs/zn/state/heartbeats")
		if cCode == 0 && bCode == 0 {
			claimsSHA = strings.TrimSpace(cOut)
			beatsSHA = strings.TrimSpace(bOut)
			if len(claimsSHA) >= 40 && len(beatsSHA) >= 40 {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(claimsSHA) < 40 {
		t.Fatalf("origin missing refs/zn/state/claims after async sync: %q (stderr=%s)", claimsSHA, srvErr.String())
	}
	if len(beatsSHA) < 40 {
		t.Fatalf("origin missing refs/zn/state/heartbeats after async sync: %q (stderr=%s)", beatsSHA, srvErr.String())
	}
	if gotMain := runGit(t, origin, "rev-parse", "refs/heads/main"); gotMain != mainBefore {
		t.Fatalf("refs/heads/main moved during live sync: before=%s after=%s", mainBefore, gotMain)
	}

	outerRepo := filepath.Join(tmp, "outer-repo")
	runGit(t, tmp, "init", "-q", "-b", "main", outerRepo)
	runGit(t, outerRepo, "config", "user.name", "Outer")
	runGit(t, outerRepo, "config", "user.email", "outer@example.invalid")
	if err := os.WriteFile(filepath.Join(outerRepo, "README.md"), []byte("outer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, outerRepo, "add", "README.md")
	runGit(t, outerRepo, "commit", "-qm", "outer seed")

	isoState := filepath.Join(tmp, "iso-live")
	if err := os.MkdirAll(isoState, 0o700); err != nil {
		t.Fatal(err)
	}
	isoEnv := isolatedEnv(t, os.Environ(), fakeHome, map[string]string{
		"ZN_LIVE":         "",
		"ZN_LIVE_ROOT":    outerRepo,
		"ZN_LIVE_SOCKDIR": sockDir,
	})
	iso := exec.Command(bin, "serve", "--dir", isoState, "--sock-dir", sockDir, "--bus-sync-every", "200ms", "--lost-after", "60s")
	iso.Env = isoEnv
	if err := iso.Start(); err != nil {
		t.Fatalf("start isolated znlive serve: %v", err)
	}
	t.Cleanup(func() {
		_ = iso.Process.Signal(os.Interrupt)
		_ = iso.Wait()
	})
	isoDeadline := time.Now().Add(5 * time.Second)
	registered := false
	for time.Now().Before(isoDeadline) {
		code, _, _ := runCmd(tmp, isoEnv, bin, "register", "--dir", isoState, "--worker", "w-iso", "--cli", "claude", "--pid", fmt.Sprint(os.Getpid()))
		if code == 0 {
			registered = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !registered {
		t.Fatal("failed to register worker against isolated znlive daemon")
	}
	time.Sleep(350 * time.Millisecond)
	if refs := runGit(t, outerRepo, "for-each-ref", "--format=%(refname)", "refs/zn/state"); refs != "" {
		t.Fatalf("named --dir daemon leaked state refs into ZN_LIVE_ROOT without --repo-root: %s", refs)
	}
}
