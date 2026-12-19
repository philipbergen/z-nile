package gitx

import (
	"container/list"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// R12: what the table holds, and what always runs.
func TestRecallTable(t *testing.T) {
	t.Parallel()
	in := map[string]queryKind{
		"rev-parse --show-toplevel":                                                                                   queryLocation,
		"rev-parse --path-format=absolute --show-toplevel --git-common-dir":                                           queryLocation,
		"rev-parse --is-bare-repository --is-inside-work-tree --show-prefix --show-cdup --git-dir --absolute-git-dir": queryLocation,
		"rev-parse --path-format=absolute --git-path config.worktree":                                                 queryLocation,
		"-c core.x=1 -c a.b=c rev-parse --show-toplevel":                                                              queryLocation,
		"remote get-url origin":                                                                                       queryRemote,
		"remote get-url --push --all origin":                                                                          queryRemote,
		"ls-remote --get-url origin":                                                                                  queryRemote,
		"config --list":                                                                                               queryConfig,
		"config -l":                                                                                                   queryConfig,
		"config --local --includes --show-origin --show-scope -z --type=bool --get a.b":                               queryConfig,
		"config --global --null --bool --get-all a.b":                                                                 queryConfig,
		"config --get-regexp ^remote":                                                                                 queryConfig,
		"config --worktree --path --get a.b":                                                                          queryConfig,
	}
	for line, kind := range in {
		q, ok := tableQuery(strings.Fields(line))
		if !ok || q.kind != kind {
			t.Errorf("%q: %v, %v; want kind %v", line, q, ok, kind)
		}
	}
	if q, _ := tableQuery(strings.Fields("remote get-url --all up")); q.remote != "up" {
		t.Errorf("remote name = %q", q.remote)
	}
	out := []string{
		"", "rev-parse", "rev-parse --show-toplevel --show-toplevel", "rev-parse --show-toplevel --path-format=absolute",
		"rev-parse --verify HEAD", "rev-parse --show-superproject-working-tree", "rev-parse --path-format=relative --show-toplevel",
		"rev-parse --path-format=absolute --git-path config", "-C /x rev-parse --show-toplevel", "--git-dir=/x rev-parse --git-dir",
		"-c include.path=/x config --list", "-c INCLUDEIF.onbranch:x.path=/x rev-parse --show-toplevel", "-c",
		"remote get-url", "remote get-url -x", "remote get-url --push --push origin", "remote get-url origin extra",
		"remote set-url origin x", "ls-remote origin", "ls-remote --get-url", "ls-remote --get-url -x", "worktree list --porcelain",
		"config --get", "config --get -x", "config --list --get a", "config --list -l", "config --get a.b --get c.d", "config a.b", "config --list a.b", "config --local --global --list",
		"config --file x --list", "config --get a.b c", "config --includes", "config --type= --list", "config --bool --int --list", "config -z -z --list",
		"config --includes --includes --list", "config --unset a.b", "status --porcelain",
	}
	for _, line := range out {
		if q, ok := tableQuery(strings.Fields(line)); ok {
			t.Errorf("%q is in the table as %v; it always runs", line, q)
		}
	}
}

// R13: GIT_CONFIG_COUNT's pairs are read as -c pairs are.
func TestRecallEnvConfigPairs(t *testing.T) {
	t.Parallel()
	for vars, want := range map[string]bool{
		"":                   true,
		"GIT_CONFIG_COUNT=":  true,
		"GIT_CONFIG_COUNT=0": true,
		"GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=credential.helper GIT_CONFIG_VALUE_0=x": true,
		"GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=Include.path GIT_CONFIG_VALUE_0=x":      false,
		"GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=includeif.x.path GIT_CONFIG_VALUE_0=x":  false,
		"GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=a.b":                                    false,
		"GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_0=a.b GIT_CONFIG_VALUE_0=x":               false,
		"GIT_CONFIG_COUNT=x":  false,
		"GIT_CONFIG_COUNT=-1": false,
		"GIT_CONFIG_COUNT=01": false,
	} {
		m := lastValues(strings.Fields(vars))
		if got := envConfigPairsOK(m); got != want {
			t.Errorf("%q: %v, want %v", vars, got, want)
		}
	}
}

// R13: a variable set twice counts as its last value, and order does not matter.
func TestEnvKey(t *testing.T) {
	t.Parallel()
	if envKey([]string{"A=1", "B=2", "A=3"}) != envKey([]string{"B=2", "A=3"}) {
		t.Error("a variable set twice did not count as its last value")
	}
	if envKey([]string{"A=1"}) == envKey([]string{"A=2"}) {
		t.Error("two environments shared a key")
	}
}

// R14: includes are found in every section form, quoted, escaped, continued and after a header on its line; anything
// else is not read.
func TestConfigIncludes(t *testing.T) {
	t.Parallel()
	text := "# c\n[core]\n\tbare = false ; x\n[include]\n\tpath = one\n[includeIf \"onbranch:a\"]\n\tPATH = \"two \\\"q\\\"\" # c\n" +
		"[INCLUDE] path = three\n[include.x]\npath = fo\\\nur\n[remote \"o\"]\n\turl = x\n\tpath = no\n[include]\n\tpath =\n\tpath = five  \n"
	got, err := configIncludes([]byte(text))
	want := []string{"one", `two "q"`, "three", "four", "five"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("configIncludes = %q, %v; want %q", got, err, want)
	}
	for _, bad := range []string{"[include\npath = x\n", "path = x\n", "[include]\npath\n", "[include]\npath = \"x\n", "[include]\npath = \\q\n", "[include]\npath = x\\\n", "[bad!]\n", "[include]\n=x\n"} {
		if _, err := configIncludes([]byte(bad)); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

// R14: an include is relative to its file's folder, "~/" is HOME, and other forms are not remembered.
func TestIncludeTarget(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"HOME": "/h"}
	for inc, want := range map[string]string{"x": "/c/x", "../y": "/y", "/abs": "/abs", "~/z": "/h/z", os.DevNull: ""} {
		if got, err := includeTarget(inc, "/c/config", vars); err != nil || got != want {
			t.Errorf("%q: %q, %v; want %q", inc, got, err, want)
		}
	}
	for _, inc := range []string{"~user/x", "%(prefix)/x"} {
		if _, err := includeTarget(inc, "/c/config", vars); err == nil {
			t.Errorf("%q resolved", inc)
		}
	}
	if _, err := includeTarget("~/x", "/c/config", map[string]string{}); err == nil {
		t.Error("~/ without HOME resolved")
	}
}

// R15: a finished answer is remembered, exit codes included; a start failure, a timeout or a signal never is.
func TestRememberable(t *testing.T) {
	t.Parallel()
	exit2 := exec.Command("sh", "-c", "exit 2").Run()
	killed := exec.Command("sh", "-c", "kill -TERM $$").Run()
	for i, c := range []struct {
		code int
		err  error
		want bool
	}{{0, nil, true}, {2, nil, true}, {-1, nil, false}, {2, exit2, true}, {-1, killed, false}, {-1, context.DeadlineExceeded, false}, {-1, errors.New("start"), false}} {
		if got := rememberable(c.code, c.err); got != c.want {
			t.Errorf("case %d (%d, %v): %v, want %v", i, c.code, c.err, got, c.want)
		}
	}
}

// memoRepo is a repository under a fresh folder with only its own config, and the environment to read it.
func memoRepo(t *testing.T) (string, []string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "GIT_CONFIG_GLOBAL=", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_COUNT=")
	cmd := exec.Command("git", "init", "-q", dir)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return dir, env
}

// counter is a run function that counts its calls and answers what it is given.
func counter(n *int, out string) func() (string, string, int, error) {
	return func() (string, string, int, error) { *n++; return out, "", 0, nil }
}

// R15: a racy file is answered at once by its digest, a same-size in-place rewrite at the same time is seen, and a file
// found settled with an equal digest becomes stat-only; a file that changes while the query runs is not remembered.
func TestRecallRacyAndSettled(t *testing.T) {
	t.Parallel()
	dir, env := memoRepo(t)
	config := filepath.Join(dir, ".git", "config")
	future := time.Now().Add(time.Hour) // racy for as long as the test runs
	write := func(text string, at time.Time) {
		t.Helper()
		if err := os.WriteFile(config, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(config, at, at); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	args := []string{"config", "--get", "memo.racy"}
	write("[memo]\n\tracy = 1\n", future)
	Recall(dir, env, args, counter(&n, "1"))
	Recall(dir, env, args, counter(&n, "1"))
	if n != 1 {
		t.Fatalf("a racy unchanged file ran %d times; want 1", n)
	}
	if _, e := onlyEntry(t, dir, env, args); !depStamp(t, e, config).racy {
		t.Fatal("a file written in the future was not racy")
	}
	write("[memo]\n\tracy = 2\n", future) // same size, same time: only the digest can tell
	if out, _, _, _ := Recall(dir, env, args, counter(&n, "2")); out != "2" || n != 2 {
		t.Errorf("a same-size rewrite at the same time gave %q after %d runs", out, n)
	}
	// Settling: a stamp taken while the file was racy, then asked again once it is not.
	settled := false
	for try := 0; try < 5 && !settled; try++ {
		write("[memo]\n\tracy = 3\n", time.Now())
		Recall(dir, env, args, counter(&n, "3"))
		_, e := onlyEntry(t, dir, env, args)
		if !depStamp(t, e, config).racy {
			continue // the machine took longer than the window between the write and the stamp
		}
		time.Sleep(2 * racyWindow)
		before := n
		Recall(dir, env, args, counter(&n, "3"))
		if n != before {
			t.Fatalf("a settled unchanged file ran again")
		}
		settled = !depStamp(t, e, config).racy
		if !settled {
			t.Error("a settled file with an equal digest is still digested")
		}
	}
	if !settled {
		t.Error("never caught the file racy within five tries")
	}
	// A file written while the query runs is not remembered.
	args2 := []string{"config", "--get", "memo.during"}
	during := func() (string, string, int, error) {
		n++
		write("[memo]\n\tduring = 1\n", time.Now().Add(-time.Hour).Add(time.Duration(n)*time.Second))
		return "1", "", 0, nil
	}
	before := n
	Recall(dir, env, args2, during)
	Recall(dir, env, args2, during)
	if n-before != 2 {
		t.Errorf("a query whose file changed while it ran was remembered (%d runs for two asks)", n-before)
	}
}

// onlyEntry is the memo's entry for one query.
func onlyEntry(t *testing.T, dir string, env, args []string) (string, *memoEntry) {
	t.Helper()
	cdir, _ := canonicalDir(dir)
	g, _ := LookGitInEnv(dir, env)
	key := memoKey(cdir, env, args, g)
	memo.mu.Lock()
	defer memo.mu.Unlock()
	e := memo.entries[key]
	if e == nil {
		t.Fatalf("no entry for %v", args)
	}
	return key, e
}

func depStamp(t *testing.T, e *memoEntry, path string) stamp {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, d := range e.deps {
		if d.path == path {
			return d.st
		}
	}
	t.Fatalf("%s is not a dependency", path)
	return stamp{}
}

// R14: an include named with ~/ is a dependency, a %(prefix) include, a .git link and a folder that looks bare are
// never remembered; the blocking variables always run.
func TestRecallWhatItCannotName(t *testing.T) {
	t.Parallel()
	dir, env := memoRepo(t)
	home := t.TempDir()
	env = append(env, "HOME="+home)
	if err := os.WriteFile(filepath.Join(home, "inc"), []byte("[memo]\n\tx = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, ".git", "config")
	appendFile(t, config, "[include]\n\tpath = ~/inc\n")
	time.Sleep(2 * racyWindow)
	n := 0
	args := []string{"config", "--get", "memo.x"}
	Recall(dir, env, args, counter(&n, "1"))
	Recall(dir, env, args, counter(&n, "1"))
	if n != 1 {
		t.Fatalf("an unchanged ~/ include ran %d times", n)
	}
	if err := os.WriteFile(filepath.Join(home, "inc"), []byte("[memo]\n\tx = 22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, _, _, _ := Recall(dir, env, args, counter(&n, "22")); out != "22" {
		t.Errorf("a changed ~/ include gave %q", out)
	}
	for name, setup := range map[string]func(t *testing.T) (string, []string){
		"prefix include": func(t *testing.T) (string, []string) {
			d, e := memoRepo(t)
			appendFile(t, filepath.Join(d, ".git", "config"), "[include]\n\tpath = %(prefix)/etc/x\n")
			return d, e
		},
		"a .git link": func(t *testing.T) (string, []string) {
			d, e := memoRepo(t)
			other := t.TempDir()
			if err := os.Symlink(filepath.Join(d, ".git"), filepath.Join(other, ".git")); err != nil {
				t.Fatal(err)
			}
			return other, e
		},
		"a folder that looks bare": func(t *testing.T) (string, []string) {
			d, e := memoRepo(t)
			for _, sub := range []string{"objects", "refs"} {
				if err := os.Mkdir(filepath.Join(d, "x", sub), 0o755); err != nil && !os.IsExist(err) {
					if err := os.MkdirAll(filepath.Join(d, "x", sub), 0o755); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := os.WriteFile(filepath.Join(d, "x", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return filepath.Join(d, "x"), e
		},
		"GIT_DIR": func(t *testing.T) (string, []string) { d, e := memoRepo(t); return d, append(e, "GIT_DIR=.git") },
		"GIT_CONFIG_PARAMETERS": func(t *testing.T) (string, []string) {
			d, e := memoRepo(t)
			return d, append(e, "GIT_CONFIG_PARAMETERS='a.b'='c'")
		},
		"inside .git": func(t *testing.T) (string, []string) { d, e := memoRepo(t); return filepath.Join(d, ".git"), e },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d, e := setup(t)
			time.Sleep(2 * racyWindow)
			n := 0
			for i := 0; i < 2; i++ {
				Recall(d, e, []string{"rev-parse", "--show-toplevel"}, counter(&n, "x"))
			}
			if n != 2 {
				t.Errorf("%s was remembered (%d runs for two asks)", name, n)
			}
		})
	}
}

func appendFile(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

// R14: `git var` is asked once per git program, HOME and XDG_CONFIG_HOME, and a git that cannot answer means no memo.
func TestRecallGitVar(t *testing.T) {
	t.Parallel()
	dir, env := memoRepo(t)
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "log")
	global := filepath.Join(t.TempDir(), "global")
	if err := os.WriteFile(global, []byte("[memo]\n\tg = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\necho \"$*\" >>'" + log + "'\nif [ \"$1\" = var ]; then case \"$2\" in GIT_CONFIG_GLOBAL) echo '" + global + "';; *) echo /nonexistent/system;; esac; exit 0; fi\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, "GIT_CONFIG_GLOBAL=") && !strings.HasPrefix(kv, "GIT_CONFIG_NOSYSTEM=") && !strings.HasPrefix(kv, "PATH=") && !strings.HasPrefix(kv, "HOME=") {
			kept = append(kept, kv)
		}
	}
	home := t.TempDir()
	stubEnv := append(kept, "PATH="+bin+":/usr/bin:/bin", "HOME="+home)
	time.Sleep(2 * racyWindow)
	n := 0
	for i := 0; i < 3; i++ {
		Recall(dir, stubEnv, []string{"config", "--get", "memo.g"}, counter(&n, "1"))
		Recall(dir, stubEnv, []string{"config", "--list"}, counter(&n, "1"))
	}
	if n != 2 {
		t.Errorf("two queries asked three times ran %d times; want 2", n)
	}
	text, _ := os.ReadFile(log)
	if got := strings.Count(string(text), "var GIT_CONFIG_GLOBAL"); got != 1 {
		t.Errorf("git var GIT_CONFIG_GLOBAL ran %d times; want once", got)
	}
	if got := strings.Count(string(text), "var GIT_CONFIG_SYSTEM"); got != 1 {
		t.Errorf("git var GIT_CONFIG_SYSTEM ran %d times; want once", got)
	}
	if err := os.WriteFile(global, []byte("[memo]\n\tg = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	Recall(dir, stubEnv, []string{"config", "--get", "memo.g"}, counter(&n, "2"))
	if n != 3 {
		t.Errorf("a changed global file was not seen (%d runs)", n)
	}
	// A git with no `git var` for the files: never remembered.
	bin2 := t.TempDir()
	stub2 := "#!/bin/sh\nif [ \"$1\" = var ]; then echo 'usage: git var' >&2; exit 129; fi\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin2, "git"), []byte(stub2), 0o755); err != nil {
		t.Fatal(err)
	}
	oldEnv := append(kept, "PATH="+bin2+":/usr/bin:/bin", "HOME="+home)
	m := 0
	for i := 0; i < 2; i++ {
		Recall(dir, oldEnv, []string{"config", "--list"}, counter(&m, "1"))
	}
	if m != 2 {
		t.Errorf("a git without git var was remembered (%d runs)", m)
	}
}

// R15: at most memoCapacity answers, the least recently used dropped first.
func TestMemoCapacity(t *testing.T) {
	t.Parallel()
	m := &memoTable{entries: map[string]*memoEntry{}}
	m.order = list.New()
	for i := 0; i < memoCapacity+10; i++ {
		m.put(strconv.Itoa(i), &memoEntry{})
		if i == memoCapacity-1 {
			m.lookup("0") // used: kept
		}
	}
	if len(m.entries) != memoCapacity || m.order.Len() != memoCapacity {
		t.Fatalf("%d entries, %d in order; want %d", len(m.entries), m.order.Len(), memoCapacity)
	}
	if _, ok := m.entries["0"]; !ok {
		t.Error("the recently used entry was dropped")
	}
	if _, ok := m.entries["1"]; ok {
		t.Error("the least recently used entry was kept")
	}
}

// R16: RunEnv with standard input, or with a context already done, always runs.
func TestRunEnvBypassesTheMemo(t *testing.T) {
	t.Parallel()
	dir, env := memoRepo(t)
	log := filepath.Join(t.TempDir(), "log")
	real, _ := exec.LookPath("git")
	bin := t.TempDir()
	stub := "#!/bin/sh\necho \"$*\" >>'" + log + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	env = append(env, "PATH="+bin+":/usr/bin:/bin")
	time.Sleep(2 * racyWindow)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, _, err := RunEnv(ctx, dir, env, []byte{}, "rev-parse", "--show-toplevel"); err != nil {
			t.Fatal(err)
		}
	}
	text, _ := os.ReadFile(log)
	if got := strings.Count(string(text), "rev-parse --show-toplevel"); got != 2 {
		t.Errorf("a query given standard input asked twice started %d times; want 2", got)
	}
	RunEnv(ctx, dir, env, nil, "rev-parse", "--show-toplevel")
	done, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := RunEnv(done, dir, env, nil, "rev-parse", "--show-toplevel"); !errors.Is(err, context.Canceled) {
		t.Errorf("a remembered query with a done context gave %v; want its error", err)
	}
}

// f0643: for a compiled git, what Recall knows `git var` would say is what it says, for each HOME and XDG_CONFIG_HOME.
func TestKnownGitVarIsWhatGitSays(t *testing.T) {
	t.Parallel()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	real = PreferRealGit(real)
	if z := os.Getenv("ZN_REAL_GIT"); gitWrapper(real) && filepath.IsAbs(z) && nativeGit(z) {
		real = z // under ./zn dispatch the z-nile wrapper is first on PATH: ask the git it runs
	}
	if !nativeGit(real) {
		t.Skip("no compiled git on PATH")
	}
	home := t.TempDir()
	for _, xdg := range []string{"", filepath.Join(home, "xdg")} {
		vars := map[string]string{"HOME": home, "XDG_CONFIG_HOME": xdg}
		for _, name := range []string{"GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM"} {
			known, ok := knownGitVar(real, vars, name)
			if !ok {
				t.Fatalf("%s (XDG_CONFIG_HOME %q): not known", name, xdg)
			}
			cmd := exec.Command(real, "var", name)
			cmd.Dir, cmd.Env = home, []string{"HOME=" + home, "XDG_CONFIG_HOME=" + xdg, "PATH=/usr/bin:/bin"}
			out, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			if want := strings.Fields(string(out)); strings.Join(known, " ") != strings.Join(want, " ") {
				t.Errorf("%s (XDG_CONFIG_HOME %q): known %v, git var says %v", name, xdg, known, want)
			}
		}
	}
	if _, ok := knownGitVar(real, map[string]string{"HOME": "relative"}, "GIT_CONFIG_GLOBAL"); ok {
		t.Error("a relative HOME was known")
	}
}
