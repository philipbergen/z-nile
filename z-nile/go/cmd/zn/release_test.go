package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"znile/internal/payload"
)

func TestClassifyReleaseArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{}, true},
		{[]string{"--dry-run"}, true},
		{[]string{"--tag", "zn-1234", "--repo", "o/r", "--out-dir", "/tmp/out"}, true},
		{[]string{"--help"}, true},
		{[]string{"-h"}, true},
		{[]string{"R0010"}, false},
		{[]string{"R0010", "--force"}, false},
		{[]string{"--force"}, false},
		{[]string{"f0010"}, false},
		{[]string{"d0426"}, false},
		{[]string{"c0116"}, false},
	}
	for _, tc := range cases {
		if got := ClassifyReleaseArgs(tc.args); got != tc.want {
			t.Errorf("ClassifyReleaseArgs(%v) = %v, want %v", tc.args, got, tc.want)
		}
		if got := isGitHubReleaseArgs(tc.args); got != tc.want {
			t.Errorf("isGitHubReleaseArgs(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestReleaseCommandRoutingAndFlags(t *testing.T) {
	t.Parallel()
	f := newFake(t, true)
	if code := run([]string{"release", "--help"}, f.d); code != 0 {
		t.Fatalf("release --help exit %d: %s", code, f.errOut.String())
	}
	if len(f.execs) != 0 {
		t.Fatal("release --help started engine")
	}

	f.out.Reset()
	f.errOut.Reset()
	if code := run([]string{"release", "--bogus"}, f.d); code != 2 {
		t.Fatalf("release --bogus exit %d, want 2", code)
	}

	badFlagCases := [][]string{
		{"release", "--repo", ""},
		{"release", "--repo="},
		{"release", "--repo", "   "},
		{"release", "--tag", ""},
		{"release", "--tag="},
		{"release", "--out-dir", ""},
		{"release", "--out-dir="},
		{"release", "--tag", "--dry-run"},
		{"release", "--repo", "--dry-run"},
		{"release", "--out-dir", "--dry-run"},
		{"release", "--tag=--dry-run"},
		{"release", "--repo", "a/b", "--repo", "c/d"},
		{"release", "--repo", "a/b", "--repo=c/d"},
		{"release", "--tag", "t1", "--tag", "t2"},
		{"release", "--out-dir", "d1", "--out-dir", "d2"},
	}
	for _, args := range badFlagCases {
		f.out.Reset()
		f.errOut.Reset()
		if code := run(args, f.d); code != 2 {
			t.Errorf("%v: exit %d, want 2 (stderr: %q)", args, code, f.errOut.String())
		}
	}

	f.out.Reset()
	f.errOut.Reset()
	if code := run([]string{"release", "--out-dir", "./-dir"}, f.d); code != exitRefused {
		t.Fatalf("release --out-dir ./-dir exit %d, want %d (stderr: %q)", code, exitRefused, f.errOut.String())
	}

	f.out.Reset()
	f.errOut.Reset()
	// Tracker `release R0010` dispatches natively in Go (not GitHub release, not Lune engine).
	if code := run([]string{"release", "R0010"}, f.d); code != 1 {
		t.Fatalf("release R0010 exit %d, want 1: %s", code, f.errOut.String())
	}
	if len(f.execs) != 0 {
		t.Fatalf("expected native Go dispatch for release R0010, got %d execs", len(f.execs))
	}
	if !strings.Contains(f.errOut.String(), "origin remote") {
		t.Fatalf("expected tracker release refusal for missing origin remote, got %q", f.errOut.String())
	}
}

func TestReleaseStandaloneIgnoresInheritedZNTop(t *testing.T) {
	t.Parallel()
	validTop := resolved(t)
	for _, rel := range []string{"z-nile/lib/znbuild.sh", "z-nile/go/cmd/zn/main.go"} {
		p := filepath.Join(validTop, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitOut(t, validTop, "init", "-q", "-b", "main")

	nonCheckout := resolved(t)
	f := newFake(t, true)
	f.d.cwd = func() (string, error) { return nonCheckout, nil }
	f.d.env = append(f.d.env, "ZN_TOP="+validTop, "ZN_CALLER_CWD="+validTop)

	code := run([]string{"release", "--dry-run"}, f.d)
	if code != exitRefused {
		t.Fatalf("exit %d, want %d (stderr: %q)", code, exitRefused, f.errOut.String())
	}
	if !strings.Contains(f.errOut.String(), "pickman/z-nile checkout") {
		t.Fatalf("expected checkout refusal, got %q", f.errOut.String())
	}
}

func TestReleaseWrapperScript(t *testing.T) {
	t.Parallel()
	root := engineRoot(t)
	base := resolved(t)
	origin := filepath.Join(base, "origin.git")
	gitOut(t, base, "init", "--bare", "-q", "-b", "main", origin)

	repo := filepath.Join(base, "repo")
	gitOut(t, base, "clone", "-q", origin, repo)
	gitOut(t, repo, "config", "user.name", "f0486-test")
	gitOut(t, repo, "config", "user.email", "f0486-test@example.invalid")

	copyFile := func(src, dst string, mode fs.FileMode) {
		t.Helper()
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, b, mode); err != nil {
			t.Fatal(err)
		}
	}
	copyTree := func(srcRoot, dstRoot string) {
		t.Helper()
		err := filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(srcRoot, path)
			if err != nil {
				return err
			}
			if d.IsDir() {
				if rel == "internal/payload/embedded" || d.Name() == ".git" {
					return filepath.SkipDir
				}
				return os.MkdirAll(filepath.Join(dstRoot, rel), 0o755)
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			copyFile(path, filepath.Join(dstRoot, rel), info.Mode()&fs.ModePerm)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	copyFile(filepath.Join(root, "zn"), filepath.Join(repo, "zn"), 0o755)
	for _, rel := range []string{"z-nile/lib/goenv.sh", "z-nile/lib/znbuild.sh", "z-nile/lib/cpu.sh"} {
		copyFile(filepath.Join(root, rel), filepath.Join(repo, rel), 0o755)
	}
	copyTree(filepath.Join(root, "z-nile", "go"), filepath.Join(repo, "z-nile", "go"))
	stubEngine := "local process = require(\"@lune/process\")\nprint(\"engine:\" .. table.concat(process.args, \" \"))\n"
	writeStub := func(rel, body string) {
		p := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeStub("z-nile/engine/main.luau", stubEngine)
	writeStub("z-nile/vendor/v.js", "")
	writeStub("z-nile/templates/t.md", "")
	writeStub("z-nile/roots.luau", "return {}\n")
	writeStub("z-nile/affected.luau", "return {}\n")
	writeStub("z-nile/app/index.html", "<h1>app</h1>\n")
	writeStub("z-nile/app/live.js", "")

	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-q", "-m", "seed tooling")
	gitOut(t, repo, "push", "-q", "origin", "main")

	fakeHome := filepath.Join(base, "home")
	if err := os.MkdirAll(filepath.Join(fakeHome, ".rokit", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	luneBin, hasLune := findLune()
	if hasLune {
		copyFile(luneBin, filepath.Join(fakeHome, ".rokit", "bin", "lune"), 0o755)
		copyFile(luneBin, filepath.Join(fakeHome, ".rokit", "tool-storage", "lune-org", "lune", "0.10.5", "lune"), 0o755)
	} else {
		stubLune := "#!/bin/sh\necho \"engine:$*\"\n"
		if err := os.WriteFile(filepath.Join(fakeHome, ".rokit", "bin", "lune"), []byte(stubLune), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	var filteredPath []string
	for _, dir := range filepath.SplitList(startPath) {
		if dir == "" || strings.HasSuffix(filepath.Clean(dir), string(filepath.Separator)+"z-nile"+string(filepath.Separator)+"bin") {
			continue
		}
		filteredPath = append(filteredPath, dir)
	}
	childPath := filepath.Join(fakeHome, ".rokit", "bin") + string(os.PathListSeparator) + strings.Join(filteredPath, string(os.PathListSeparator))

	var childEnv []string
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		switch {
		case k == "HOME" || k == "PATH":
			continue
		case strings.HasPrefix(k, "ZN_") || strings.HasPrefix(k, "PICKMAN_"):
			continue
		case strings.HasPrefix(k, "GIT_"):
			continue
		}
		childEnv = append(childEnv, e)
	}
	childEnv = append(childEnv, "HOME="+fakeHome, "PATH="+childPath)
	if gc := os.Getenv("GOCACHE"); gc != "" {
		childEnv = append(childEnv, "GOCACHE="+gc)
	}

	runZn := func(cwd string, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, filepath.Join(repo, "zn"), args...)
		cmd.Dir = cwd
		cmd.Env = childEnv
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	if out, err := runZn(repo, "release", "--help"); err != nil || !strings.Contains(out, "usage: zn release") {
		t.Fatalf("./zn release --help failed (%v): %s", err, out)
	}

	if out, err := runZn(repo, "release", "R0010"); err != nil || !strings.Contains(out, "engine:") || !strings.Contains(out, "release R0010") {
		t.Fatalf("./zn release R0010 failed (%v): %s", err, out)
	}

	if !hasLune {
		t.Skip("pinned lune not found; skipping ./zn release --dry-run build subcase")
	}
	if !luneIsDarwinPin(luneBin) {
		t.Skip("this machine's Lune is not the darwin-aarch64 binary lune.sum pins; zn release --dry-run embeds that binary")
	}

	subDir := filepath.Join(repo, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := runZn(subDir, "release", "--dry-run", "--out-dir", "rel-out")
	if err != nil {
		t.Fatalf("./zn release --dry-run --out-dir rel-out failed (%v):\n%s", err, out)
	}
	builtBin := filepath.Join(subDir, "rel-out", "zn-darwin-arm64")
	info, err := os.Stat(builtBin)
	if err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty built binary at %s: err=%v info=%v", builtBin, err, info)
	}
	if _, err := os.Stat(filepath.Join(subDir, "rel-out", "SHA256SUMS")); err != nil {
		t.Fatalf("missing SHA256SUMS in caller out-dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, "z-nile", "go", "rel-out")); err == nil {
		t.Fatal("wrapper wrote rel-out inside z-nile/go/ instead of caller cwd")
	}
}

func TestUpgradeCommandWithoutPayloadOrCheckout(t *testing.T) {
	t.Parallel()
	f := newFake(t, false)
	if code := run([]string{"upgrade", "--help"}, f.d); code != 0 {
		t.Fatalf("upgrade --help exit %d: %s", code, f.errOut.String())
	}
	if len(f.execs) != 0 {
		t.Fatal("upgrade --help started engine")
	}

	f.errOut.Reset()
	if code := run([]string{"upgrade", "--force"}, f.d); code != 2 {
		t.Fatalf("upgrade --force exit %d, want 2", code)
	}

	f.errOut.Reset()
	if code := run([]string{"upgrade"}, f.d); code != exitRefused {
		t.Fatalf("upgrade with empty znileCommit exit %d, want %d: %s", code, exitRefused, f.errOut.String())
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		if !strings.Contains(f.errOut.String(), "unsupported platform "+runtime.GOOS+"/"+runtime.GOARCH) {
			t.Fatalf("expected the platform refusal, got %q", f.errOut.String())
		}
		return
	}
	if !strings.Contains(f.errOut.String(), "zn install") {
		t.Fatalf("expected zn install hint, got %q", f.errOut.String())
	}
}

func TestUpgradeCommandSucceedsWithMockServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
	}))
	defer srv.Close()

	dir := resolved(t)
	exe := filepath.Join(dir, "zn")
	if err := os.WriteFile(exe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	orig := znileCommit
	znileCommit = strings.Repeat("a", 40)
	defer func() { znileCommit = orig }()

	f := newFake(t, false)
	f.d.executable = func() (string, error) { return exe, nil }
	f.d.getuid = func() int { return os.Getuid() }
	f.d.env = append(f.d.env, "ZN_GITHUB_API="+srv.URL)

	code := run([]string{"upgrade"}, f.d)
	if code != exitRefused {
		t.Fatalf("exit %d, want %d: %s", code, exitRefused, f.errOut.String())
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		if !strings.Contains(f.errOut.String(), "unsupported platform "+runtime.GOOS+"/"+runtime.GOARCH) {
			t.Fatalf("expected the platform refusal, got %q", f.errOut.String())
		}
		return
	}
	if !strings.Contains(strings.ToLower(f.errOut.String()), "no release") {
		t.Fatalf("expected no release message, got %q", f.errOut.String())
	}
}

// luneIsDarwinPin reports whether path is the darwin-aarch64 binary cmd/zn/lune.sum pins. zn release
// embeds that binary; a Linux Lune that matches the zip pin is a different file.
func luneIsDarwinPin(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	got := fmt.Sprintf("%x", sha256.Sum256(b))
	text, err := os.ReadFile("lune.sum")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(text), "\n") {
		f := strings.Fields(line)
		if len(f) == 4 && f[0] == "bin" && f[1] == "darwin-aarch64" {
			return got == f[2]
		}
	}
	return false
}

func TestResolveBuildLunePrefersEmbeddedOverPath(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("darwin/arm64 only")
	}
	home := t.TempDir()
	pathDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(pathDir, "lune"), []byte("unpinned"), 0o755); err != nil {
		t.Fatal(err)
	}
	wantLune := []byte("pinned-lune-bytes")
	d := deps{
		env: []string{"HOME=" + home, "PATH=" + pathDir},
		embedded: func() (payload.Payload, bool) {
			return payload.Payload{Lune: wantLune}, true
		},
	}
	cleanup, lunePath := resolveBuildLune(d)
	defer cleanup()
	if lunePath == "" {
		t.Fatal("expected extracted embedded lune path even when PATH has lune")
	}
	got, err := os.ReadFile(lunePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(wantLune) {
		t.Fatalf("extracted lune = %q, want %q", got, wantLune)
	}
}
