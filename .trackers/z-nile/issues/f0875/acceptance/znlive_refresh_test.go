package f0875_acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func goModRootAC3(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func cleanPathAC3(pathEnv string) string {
	var out []string
	for _, p := range filepath.SplitList(pathEnv) {
		sl := filepath.ToSlash(filepath.Clean(p))
		if strings.HasSuffix(sl, "/z-nile/bin") {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func realGitAC3(t *testing.T, cleanPath string) string {
	t.Helper()
	for _, dir := range filepath.SplitList(cleanPath) {
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatalf("could not locate real git binary in %q", cleanPath)
	return "git"
}

func runGitAC3(t *testing.T, gitBin, dir string, env []string, args ...string) {
	t.Helper()
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s failed (%v):\n%s", strings.Join(args, " "), err, out)
	}
}

func TestAC3_ZnliveMainAdvanceRefreshesStats(t *testing.T) {
	t.Parallel()

	goRoot := goModRootAC3(t)
	tmp := t.TempDir()
	znBin := filepath.Join(tmp, "zn")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", znBin, "./cmd/zn")
	build.Dir = goRoot
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}

	cleanPath := cleanPathAC3(os.Getenv("PATH"))
	gitBin := realGitAC3(t, cleanPath)
	var baseEnv []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "ZN_SHIM_TOP=") || strings.HasPrefix(kv, "ZN_LIVE_BIN=") || strings.HasPrefix(kv, "ZN_LIVE_ROOT=") || strings.HasPrefix(kv, "ZN_ROOT=") {
			continue
		}
		if strings.HasPrefix(kv, "PATH=") {
			baseEnv = append(baseEnv, "PATH="+cleanPath)
			continue
		}
		baseEnv = append(baseEnv, kv)
	}
	gitEnv := append(baseEnv,
		"GIT_AUTHOR_NAME=f0875-test",
		"GIT_AUTHOR_EMAIL=f0875-test@example.invalid",
		"GIT_COMMITTER_NAME=f0875-test",
		"GIT_COMMITTER_EMAIL=f0875-test@example.invalid",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
	)
	origin := filepath.Join(tmp, "origin.git")
	c1 := filepath.Join(tmp, "c1")
	c2 := filepath.Join(tmp, "c2")
	runGitAC3(t, gitBin, tmp, gitEnv, "init", "-q", "--bare", "-b", "main", origin)
	runGitAC3(t, gitBin, tmp, gitEnv, "clone", "-q", origin, c1)
	if err := os.MkdirAll(filepath.Join(c1, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c1, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTicket := func(repo, id string) {
		dir := filepath.Join(repo, ".trackers", "z-nile", "issues", id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		doc := "---\nid: " + id + "\ntype: feature\ntitle: T\nslug: s-" + id + "\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-31\nrisk: normal\nstatus: new\n---\n\n# " + id + ": T\n"
		if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeTicket(c1, "f0010")
	runGitAC3(t, gitBin, c1, gitEnv, "add", "-A")
	runGitAC3(t, gitBin, c1, gitEnv, "commit", "-qm", "seed f0010")
	runGitAC3(t, gitBin, c1, gitEnv, "push", "-q", "-u", "origin", "main")
	runGitAC3(t, gitBin, tmp, gitEnv, "clone", "-q", origin, c2)

	stateDir := filepath.Join(tmp, "live-state")
	sockDir := filepath.Join(tmp, "sock")
	if err := os.MkdirAll(sockDir, 0o700); err != nil {
		t.Fatal(err)
	}
	runEnv := append(append([]string(nil), gitEnv...),
		"ZN_LIVE_DIR="+stateDir,
		"ZN_LIVE_SOCKDIR="+sockDir,
		"ZN_LIVE_BUS_SYNC=off",
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveCmd := exec.CommandContext(ctx, znBin, "live", "serve",
		"--dir", stateDir, "--sock-dir", sockDir, "--repo-root", c2, "--bus-sync-every", "5s")
	serveCmd.Dir = tmp
	serveCmd.Env = runEnv
	var serveErr bytes.Buffer
	serveCmd.Stderr = &serveErr
	if err := serveCmd.Start(); err != nil {
		t.Fatalf("start zn live serve: %v", err)
	}
	t.Cleanup(func() {
		shut := exec.Command(znBin, "live", "shutdown", "--dir", stateDir, "--sock-dir", sockDir)
		shut.Dir = tmp
		shut.Env = runEnv
		_ = shut.Run()
		cancel()
		_ = serveCmd.Wait()
	})

	ready := false
	for i := 0; i < 50; i++ {
		stCmd := exec.Command(znBin, "live", "status", "--dir", stateDir, "--sock-dir", sockDir)
		stCmd.Dir = tmp
		stCmd.Env = runEnv
		if stCmd.Run() == nil {
			ready = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("zn live serve did not become ready; stderr:\n%s", serveErr.String())
	}

	type statsSnapshot struct {
		At      float64 `json:"at"`
		Commit  string  `json:"commit"`
		Tickets []struct {
			TicketID string `json:"ticket_id"`
		} `json:"tickets"`
	}
	busSync := func() {
		cmd := exec.Command(znBin, "live", "bus-sync", "--dir", stateDir, "--sock-dir", sockDir)
		cmd.Dir = tmp
		cmd.Env = runEnv
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("bus-sync failed: %v\n%s", err, out)
		}
	}
	readFacts := func() statsSnapshot {
		raw, err := os.ReadFile(filepath.Join(stateDir, "stats.json"))
		if err != nil {
			t.Fatalf("read stats.json: %v (serve stderr: %s)", err, serveErr.String())
		}
		var f statsSnapshot
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatalf("unmarshal stats.json: %v", err)
		}
		return f
	}
	hasTicket := func(f statsSnapshot, id string) bool {
		for _, tk := range f.Tickets {
			if tk.TicketID == id {
				return true
			}
		}
		return false
	}

	// First sync sees initial refs/remotes/origin/main and writes stats.json.
	busSync()
	first := readFacts()
	if !hasTicket(first, "f0010") {
		t.Fatalf("initial stats.json missing f0010: %+v", first.Tickets)
	}

	// Second sync with unchanged mainSHA must not rewrite stats.json.
	time.Sleep(1100 * time.Millisecond)
	busSync()
	second := readFacts()
	if second.At != first.At {
		t.Fatalf("unchanged mainSHA rewrote stats.json: first.At=%v second.At=%v", first.At, second.At)
	}

	// Advance origin/main and pull into c2; next bus-sync must refresh stats.json with f0011.
	writeTicket(c1, "f0011")
	runGitAC3(t, gitBin, c1, gitEnv, "add", "-A")
	runGitAC3(t, gitBin, c1, gitEnv, "commit", "-qm", "add f0011")
	runGitAC3(t, gitBin, c1, gitEnv, "push", "-q", "origin", "main")
	runGitAC3(t, gitBin, c2, gitEnv, "pull", "-q", "--ff-only", "origin", "main")

	busSync()
	third := readFacts()
	if !hasTicket(third, "f0011") || strings.TrimSpace(third.Commit) == strings.TrimSpace(first.Commit) {
		t.Fatalf("after mainSHA advance stats.json did not refresh: commit %q->%q tickets=%+v", first.Commit, third.Commit, third.Tickets)
	}
}
