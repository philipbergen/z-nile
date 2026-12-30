package kzone

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseZprint(t *testing.T) {
	t.Parallel()
	sample := strings.Join([]string{
		"zone name elem cur max cur max cur alloc alloc",
		"data.kalloc.512 512 0K 0K 0 0 42 0K 0",
		"data.kalloc.1024 1024 0K 0K 0 0 1137652 0K 0",
		"data.kalloc.1024 1024 0K 0K 0 0 9999999 0K 0",
	}, "\n")
	got, ok := ParseZprint(sample)
	if !ok || got != 1137652 {
		t.Fatalf("ParseZprint = (%d, %v), want (1137652, true)", got, ok)
	}
	for _, bad := range []struct {
		name string
		out  string
	}{
		{"empty", ""},
		{"missing zone", "other.zone 1024 0K 0K 0 0 123 0K 0\n"},
		{"too few fields", "data.kalloc.1024 1024 0K 0K 0 0\n"},
		{"non-numeric col 7", "data.kalloc.1024 1024 0K 0K 0 0 abc 0K 0\n"},
		{"negative col 7", "data.kalloc.1024 1024 0K 0K 0 0 -5 0K 0\n"},
		{"prefix mismatch", "data.kalloc.10240 10240 0K 0K 0 0 500 0K 0\n"},
	} {
		t.Run(bad.name, func(t *testing.T) {
			t.Parallel()
			if n, ok := ParseZprint(bad.out); ok {
				t.Fatalf("ParseZprint(%s) = (%d, true), want false", bad.name, n)
			}
		})
	}
}

func TestResolveThresholds(t *testing.T) {
	t.Parallel()
	w, r := ResolveThresholds(nil, nil)
	if w != DefaultWarn || r != DefaultRefuse {
		t.Fatalf("defaults = (%d, %d), want (%d, %d)", w, r, DefaultWarn, DefaultRefuse)
	}
	w, r = ResolveThresholds(nil, &Config{Warn: 2000, Refuse: 4000})
	if w != 2000 || r != 4000 {
		t.Fatalf("cfg = (%d, %d), want (2000, 4000)", w, r)
	}
	// Zero config fields keep defaults.
	w, r = ResolveThresholds(nil, &Config{Warn: 2000, Refuse: 0})
	if w != 2000 || r != DefaultRefuse {
		t.Fatalf("partial cfg = (%d, %d), want (2000, %d)", w, r, DefaultRefuse)
	}
	// Valid env overrides cfg.
	w, r = ResolveThresholds([]string{"ZN_KZONE_WARN=100", "ZN_KZONE_REFUSE=300"}, &Config{Warn: 2000, Refuse: 4000})
	if w != 100 || r != 300 {
		t.Fatalf("env = (%d, %d), want (100, 300)", w, r)
	}
	// Invalid/zero/negative/empty env falls back to cfg.
	for _, env := range [][]string{
		{"ZN_KZONE_WARN=many", "ZN_KZONE_REFUSE=0"},
		{"ZN_KZONE_WARN=-1", "ZN_KZONE_REFUSE=10.5"},
		{"ZN_KZONE_WARN=", "ZN_KZONE_REFUSE=+20"},
		{"ZN_KZONE_WARN=1_000", "ZN_KZONE_REFUSE=999999999999999999999999"},
	} {
		w, r = ResolveThresholds(env, &Config{Warn: 2000, Refuse: 4000})
		if w != 2000 || r != 4000 {
			t.Fatalf("invalid env %v = (%d, %d), want (2000, 4000)", env, w, r)
		}
	}
}

func TestClassifyAndFormat(t *testing.T) {
	t.Parallel()
	// Check refuse BEFORE warn even if warn >= refuse.
	if got := Classify(500, 600, 500); got != "refuse" {
		t.Fatalf("Classify(500, 600, 500) = %q, want refuse", got)
	}
	if got := Classify(499, 500, 1000); got != "ok" {
		t.Fatalf("Classify(499) = %q, want ok", got)
	}
	if got := Classify(500, 500, 1000); got != "warn" {
		t.Fatalf("Classify(500) = %q, want warn", got)
	}
	if got := Classify(1000, 500, 1000); got != "refuse" {
		t.Fatalf("Classify(1000) = %q, want refuse", got)
	}

	unavail := Status{Zone: ZoneName, Available: false, Warn: 5000000, Refuse: 10000000, State: "unavailable"}
	if got := FormatLine(unavail); got != "data.kalloc.1024: unavailable (warn 5000000, refuse 10000000)" {
		t.Fatalf("FormatLine(unavailable) = %q", got)
	}
	if msg, code := GuardMessage(unavail); msg != "" || code != 0 {
		t.Fatalf("GuardMessage(unavailable) = (%q, %d), want empty 0", msg, code)
	}

	okSt := Status{Zone: ZoneName, Available: true, Count: 13203, Warn: 5000000, Refuse: 10000000, State: "ok"}
	if got := FormatLine(okSt); got != "data.kalloc.1024: 13203 (warn 5000000, refuse 10000000)" {
		t.Fatalf("FormatLine(ok) = %q", got)
	}
	if msg, code := GuardMessage(okSt); msg != "" || code != 0 {
		t.Fatalf("GuardMessage(ok) = (%q, %d), want empty 0", msg, code)
	}

	warnSt := Status{Zone: ZoneName, Available: true, Count: 5000000, Warn: 5000000, Refuse: 10000000, State: "warn"}
	if got := FormatLine(warnSt); !strings.Contains(got, "a reboot is due") || !strings.Contains(got, "20764352") {
		t.Fatalf("FormatLine(warn) = %q", got)
	}
	if msg, code := GuardMessage(warnSt); code != 0 || !strings.Contains(msg, "a reboot is due") || !strings.Contains(msg, "20764352") {
		t.Fatalf("GuardMessage(warn) = (%q, %d)", msg, code)
	}

	refSt := Status{Zone: ZoneName, Available: true, Count: 10000000, Warn: 5000000, Refuse: 10000000, State: "refuse"}
	if got := FormatLine(refSt); !strings.Contains(got, "not started: reboot now") || !strings.Contains(got, "20764352") {
		t.Fatalf("FormatLine(refuse) = %q", got)
	}
	if msg, code := GuardMessage(refSt); code != 1 || !strings.Contains(msg, "not started") || !strings.Contains(msg, "reboot") {
		t.Fatalf("GuardMessage(refuse) = (%q, %d)", msg, code)
	}
}

func TestLookInPathSkipsEmptyAndNonExec(t *testing.T) {
	t.Parallel()
	emptySegDir := t.TempDir()
	// Put a directory named zprint and a non-executable zprint in first dir.
	dir1 := filepath.Join(emptySegDir, "d1")
	dir2 := filepath.Join(emptySegDir, "d2")
	if err := os.MkdirAll(filepath.Join(dir1, "zprint"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir2, 0o755); err != nil {
		t.Fatal(err)
	}
	nonExec := filepath.Join(dir2, "zprint")
	if err := os.WriteFile(nonExec, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Empty segments must never resolve to CWD (./zprint).
	if p, ok := lookInPath("zprint", ":"+dir1+string(os.PathListSeparator)+dir2+":"); ok {
		t.Fatalf("lookInPath returned %q, want not found", p)
	}
	// Valid executable regular file in dir3 succeeds.
	dir3 := filepath.Join(emptySegDir, "d3")
	if err := os.MkdirAll(dir3, 0o755); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(dir3, "zprint")
	if err := os.WriteFile(good, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, ok := lookInPath("zprint", dir1+string(os.PathListSeparator)+dir2+string(os.PathListSeparator)+dir3)
	if !ok || p != good {
		t.Fatalf("lookInPath = (%q, %v), want (%q, true)", p, ok, good)
	}
}

func TestReadWithWarningFromOriginSettings(t *testing.T) {
	t.Parallel()
	// Malformed origin/main settings.toml fails closed to defaults and returns warning.
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "settings.toml"), []byte("[tracker]\nmode = \"in-repo\"\n\n[kzone]\nwarn = 9000\nrefuse = 1000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@example.invalid",
	}
	gitBin := strings.TrimSpace(os.Getenv("ZN_REAL_GIT"))
	if gitBin == "" {
		gitBin = "git"
	}
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"add", "."},
		{"commit", "-m", "seed"},
		{"update-ref", "refs/remotes/origin/main", "HEAD"},
	} {
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = repo
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	fakeBin := t.TempDir()
	if err := os.WriteFile(filepath.Join(fakeBin, "zprint"), []byte("#!/bin/sh\necho \"data.kalloc.1024 1024 0K 0K 0 0 2500 0K 0\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	realGit := gitBin
	if !filepath.IsAbs(realGit) {
		if lp, err := exec.LookPath(realGit); err == nil {
			realGit = lp
		}
	}
	if err := os.Symlink(realGit, filepath.Join(fakeBin, "git")); err != nil {
		t.Fatal(err)
	}
	readEnv := append([]string{"PATH=" + fakeBin}, env[1:]...)
	st, warn := ReadWithWarning(context.Background(), readEnv, repo)
	if !st.Available || st.Count != 2500 || st.Warn != DefaultWarn || st.Refuse != DefaultRefuse || st.State != "ok" {
		t.Fatalf("unexpected status: %+v", st)
	}
	if !strings.Contains(warn, "settings.toml") {
		t.Fatalf("expected settings.toml warning, got %q", warn)
	}
}

func TestKzoneGuardFromOutsideRepo(t *testing.T) {
	t.Parallel()
	znBin := filepath.Join(t.TempDir(), "zn")
	build := exec.Command("go", "build", "-o", znBin, "znile/cmd/zn")
	build.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build zn: %v\n%s", err, out)
	}
	repo := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	settings := "[tracker]\nmode = \"in-repo\"\n\n[kzone]\nwarn = 100\nrefuse = 200\n"
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "settings.toml"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	gitBin := strings.TrimSpace(os.Getenv("ZN_REAL_GIT"))
	if gitBin == "" {
		gitBin = "git"
	}
	realGit := gitBin
	if !filepath.IsAbs(realGit) {
		if lp, err := exec.LookPath(realGit); err == nil {
			realGit = lp
		}
	}
	gitEnv := []string{
		"PATH=" + os.Getenv("PATH"),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@example.invalid",
	}
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"add", "."},
		{"commit", "-m", "seed"},
		{"update-ref", "refs/remotes/origin/main", "HEAD"},
	} {
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = repo
		cmd.Env = gitEnv
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	fakeBin := t.TempDir()
	if err := os.WriteFile(filepath.Join(fakeBin, "zprint"), []byte("#!/bin/sh\necho \"data.kalloc.1024 1024 0K 0K 0 0 250 0K 0\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realGit, filepath.Join(fakeBin, "git")); err != nil {
		t.Fatal(err)
	}
	// Resolve kzone.sh from this package directory (../../lib/kzone.sh).
	// affected: z-nile/lib/kzone.sh
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// affected: z-nile/lib/kzone.sh
	kzoneSH := filepath.Clean(filepath.Join(wd, "..", "..", "..", "lib", "kzone.sh"))
	// Run kzone_guard from outside $repo with ZN_GO_BIN pointing at the built zn.
	cmd := exec.Command("bash", "-c", `source "$1"; root="$2"; kzone_guard`, "--", kzoneSH, repo)
	cmd.Dir = outside
	cmd.Env = []string{
		"PATH=" + fakeBin + ":/usr/bin:/bin",
		"ZN_GO_BIN=" + znBin,
	}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("kzone_guard from outside repo exited 0 (out=%q), want refuse exit 1", out)
	}
	if !strings.Contains(string(out), "refuse level 200") {
		t.Fatalf("kzone_guard output = %q, want refuse level 200", out)
	}
	// A directory set as ZN_GO_BIN must be skipped (not treated as runnable binary).
	dirBin := t.TempDir()
	cmd2 := exec.Command("bash", "-c", `source "$1"; root="$2"; kzone_guard`, "--", kzoneSH, repo)
	cmd2.Dir = outside
	cmd2.Env = []string{
		"PATH=" + fakeBin + ":/usr/bin:/bin",
		"ZN_GO_BIN=" + dirBin,
		"ZN_PREBUILT_ZN=" + znBin,
	}
	out2, err2 := cmd2.CombinedOutput()
	if err2 == nil || !strings.Contains(string(out2), "refuse level 200") {
		t.Fatalf("kzone_guard with dir ZN_GO_BIN: err=%v out=%q, want fallback to ZN_PREBUILT_ZN refusing at 200", err2, out2)
	}
}
