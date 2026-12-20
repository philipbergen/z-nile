package d0717_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestD0717AC1_TestExecOmitsDefaultLiveEnv(t *testing.T) {
	top := os.Getenv("D0717_TOP")
	if top == "" {
		t.Fatal("D0717_TOP must be set to the repository root")
	}
	goDir := filepath.Join(top, "z-nile", "go")

	tmp := t.TempDir()
	znBin := filepath.Join(tmp, "zn")
	build := exec.Command("go", "build", "-o", znBin, "./cmd/zn")
	build.Dir = goDir
	build.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}

	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if realRepo, err := filepath.EvalSymlinks(repo); err == nil {
		repo = realRepo
	}

	stub := filepath.Join(tmp, "znlive-stub")
	stubScript := "#!/bin/sh\n" +
		"printf 'ARGS=%s\\n' \"$*\"\n" +
		"printf 'ROOT_SET=%s\\n' \"${ZN_LIVE_ROOT+yes}\"\n" +
		"printf 'ROOT=%s\\n' \"${ZN_LIVE_ROOT-}\"\n" +
		"printf 'DIR_SET=%s\\n' \"${ZN_LIVE_DIR+yes}\"\n" +
		"printf 'DIR=%s\\n' \"${ZN_LIVE_DIR-}\"\n"
	if err := os.WriteFile(stub, []byte(stubScript), 0o755); err != nil {
		t.Fatal(err)
	}

	baseEnv := func(extra ...string) []string {
		out := make([]string, 0, len(os.Environ())+len(extra)+2)
		for _, kv := range os.Environ() {
			k, _, _ := strings.Cut(kv, "=")
			if k == "ZN_LIVE_ROOT" || k == "ZN_LIVE_DIR" || k == "ZN_LIVE_BIN" || k == "ZN_LAUNCHER_TOP" {
				continue
			}
			out = append(out, kv)
		}
		out = append(out, "ZN_LAUNCHER_TOP="+repo, "ZN_LIVE_BIN="+stub)
		return append(out, extra...)
	}

	run := func(name string, env []string, args ...string) map[string]string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		cmd := exec.Command(znBin, args...)
		cmd.Dir = repo
		cmd.Env = env
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s (%v): %v\nstdout:\n%s\nstderr:\n%s", name, args, err, stdout.String(), stderr.String())
		}
		got := map[string]string{}
		for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				got[k] = v
			}
		}
		return got
	}

	// 1. test-exec with ZN_LIVE_ROOT and ZN_LIVE_DIR unset must not inject either variable.
	gotExec := run("test-exec-unset", baseEnv(), "live", "test-exec", "--cpu", "5", "--", "true")
	if gotExec["ROOT_SET"] != "" || gotExec["DIR_SET"] != "" {
		t.Fatalf("zn live test-exec injected live env: ROOT_SET=%q ROOT=%q DIR_SET=%q DIR=%q",
			gotExec["ROOT_SET"], gotExec["ROOT"], gotExec["DIR_SET"], gotExec["DIR"])
	}

	// 2. Non-test-exec op (status) without --dir or ZN_LIVE_DIR must still export both defaults.
	gotStatus := run("status-unset", baseEnv(), "live", "status")
	wantDir := filepath.Join(repo, ".cache", "live")
	if gotStatus["ROOT_SET"] != "yes" || gotStatus["ROOT"] != repo || gotStatus["DIR_SET"] != "yes" || gotStatus["DIR"] != wantDir {
		t.Fatalf("zn live status lost default live env: got=%v want ROOT=%q DIR=%q", gotStatus, repo, wantDir)
	}

	// 3. Explicit caller-supplied ZN_LIVE_DIR on test-exec is left untouched and does not inject ZN_LIVE_ROOT.
	customDir := filepath.Join(tmp, "custom-live")
	gotCustom := run("test-exec-explicit", baseEnv("ZN_LIVE_DIR="+customDir), "live", "test-exec", "--cpu", "5", "--", "true")
	if gotCustom["ROOT_SET"] != "" || gotCustom["DIR_SET"] != "yes" || gotCustom["DIR"] != customDir {
		t.Fatalf("zn live test-exec altered explicit ZN_LIVE_DIR: got=%v want ROOT_SET=\"\" DIR=%q", gotCustom, customDir)
	}
}
