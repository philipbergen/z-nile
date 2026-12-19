package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// tableQueryRe matches a logged git command line (after -C <dir> and any -c pairs) that is in gitx.Recall's table.
var tableQueryRe = regexp.MustCompile(`^(rev-parse (--path-format=absolute )?--(show-toplevel|absolute-git-dir|git-dir|git-common-dir|is-bare-repository|is-inside-work-tree|show-prefix|show-cdup|git-path)\b|remote get-url |ls-remote --get-url |config ((--[a-z-]+|-z) )*(--list|-l|--get|--get-all|--get-regexp)\b)`)

// tableLines are the lines of the log from line from on that run a query in the memo's table.
func tableLines(t *testing.T, log string, from int) ([]string, int) {
	t.Helper()
	text, _ := os.ReadFile(log)
	lines := strings.Split(strings.TrimRight(string(text), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	var hits []string
	for _, line := range lines[min(from, len(lines)):] {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "-C" {
			f = f[2:]
		}
		for len(f) >= 2 && f[0] == "-c" {
			f = f[2:]
		}
		if rest := strings.Join(f, " "); tableQueryRe.MatchString(rest) {
			hits = append(hits, rest)
		}
	}
	return hits, len(lines)
}

// R19 (f0643 step 3): gitPlaces, CheckHost, Open, Locate and an r.effective remote read on one folder, twice through a
// counting stand-in git: the second pass starts no git for a query in the memo's table; an external git config, a new
// include target and a changed $HOME/.gitconfig between passes each give git's fresh answer.
// serial: changes the process's environment (t.Setenv of PATH and HOME)
func TestHostReadsShareTheMemo(t *testing.T) {
	f := newFrontFixture(t)
	real, err := lookGit(readEnv(os.Environ(), ""))
	if err != nil {
		t.Fatal(err)
	}
	bin := realTemp(t)
	log := filepath.Join(realTemp(t), "starts")
	stub := "#!/bin/sh\necho \"$*\" >>'" + log + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := realTemp(t)
	gitconfig := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(gitconfig, []byte("[user]\n\tname = t\n\temail = t@example.invalid\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	trackerDir := filepath.Join(f.host, trackerFolder)
	hooks := filepath.Join(f.host, ".cache", "nohooks")
	pushURL := func() string {
		t.Helper()
		tr, err := Open(trackerDir, trackerDir, filepath.Join(trackerDir, ".cache", "nohooks"))
		if err != nil {
			t.Fatalf("Open the tracker: %v", err)
		}
		out, err := tr.effective("remote", "get-url", "--push", "--all", "origin")
		if err != nil {
			t.Fatalf("the effective push address: %v", err)
		}
		return strings.TrimSpace(out)
	}
	fresh := func() string {
		t.Helper()
		cmd := exec.Command(real, "-C", trackerDir, "remote", "get-url", "--push", "--all", "origin")
		cmd.Env = writeEnv(os.Environ(), "")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("a fresh git: %v", err)
		}
		return strings.TrimSpace(string(out))
	}
	pass := func() string {
		t.Helper()
		if _, _, ok := gitPlaces(f.host); !ok {
			t.Fatal("gitPlaces found no repository")
		}
		if err := CheckHost(f.host); err != nil {
			t.Fatalf("CheckHost: %v", err)
		}
		if _, err := Open(f.host, f.host, hooks); err != nil {
			t.Fatalf("Open: %v", err)
		}
		if _, err := Locate(f.host); err != nil {
			t.Fatalf("Locate: %v", err)
		}
		return pushURL()
	}
	time.Sleep(120 * time.Millisecond) // past the memo's 50 ms rule for the fixture's files
	first := pass()
	ran, mark := tableLines(t, log, 0)
	if len(ran) == 0 {
		t.Fatal("the first pass ran no query of the memo's table through the stand-in git; the test does not see the starts")
	}
	if second := pass(); second != first {
		t.Fatalf("the second pass said %q, the first %q", second, first)
	}
	if again, n := tableLines(t, log, mark); len(again) != 0 {
		t.Errorf("the second pass started git for %d queries in the memo's table:\n%s", len(again), strings.Join(again, "\n"))
	} else {
		mark = n
	}
	changes := []struct {
		name string
		do   func()
	}{
		{"an external git config", func() {
			run(t, trackerDir, "config", "--add", "remote.origin.pushurl", "https://github.com/example/one.git")
		}},
		{"a new include target", func() {
			inc := filepath.Join(realTemp(t), "inc")
			if err := os.WriteFile(inc, []byte("[remote \"origin\"]\n\tpushurl = https://github.com/example/two.git\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			run(t, trackerDir, "config", "include.path", inc)
			pushURL()
			if err := os.WriteFile(inc, []byte("[remote \"origin\"]\n\tpushurl = https://github.com/example/333.git\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"a changed $HOME/.gitconfig", func() {
			if err := os.WriteFile(gitconfig, []byte("[user]\n\tname = t\n\temail = t@example.invalid\n[url \"https://github.com/example/rewritten-\"]\n\tinsteadOf = https://github.com/example/\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range changes {
		before := pushURL()
		c.do()
		got, want := pushURL(), fresh()
		if got != want {
			t.Errorf("after %s the host read %q; a fresh git says %q", c.name, got, want)
		}
		if got == before {
			t.Errorf("%s did not change the answer (%q): the case tests nothing", c.name, got)
		}
	}
	_ = mark
}
