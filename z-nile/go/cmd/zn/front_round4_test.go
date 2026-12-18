package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fourth review round of f0428 step 4 (review-003.md): each test names the finding it guards.

// P4, P7: the terminal filter escapes every control (C0 but newline and tab, DEL, C1, invalid and over-long bytes, bidi
// and line separators), keeps a sequence split across two writes whole, and escapes a tail still held at Flush.
func TestTheTerminalFilter(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		writes []string
		want   string
	}{
		{[]string{"plain text\twith tab\nand newline\n"}, "plain text\twith tab\nand newline\n"},
		{[]string{"a\x1b[2Jb\x07c\x01\r"}, `a\x1b[2Jb\x07c\x01\x0d`},
		{[]string{"del\x7f"}, `del\x7f`},
		{[]string{"c1 \u009b31m \u0085"}, `c1 \u009b31m \u0085`},
		{[]string{"bad \xff and over-long \xc0\x80"}, `bad \xff and over-long \xc0\x80`},
		{[]string{"caf\xc3", "\xa9 ok"}, "café ok"},
		{[]string{"split c1 \xc2", "\x9b31m"}, `split c1 \u009b31m`},
		{[]string{"bidi \u202eevil\u2069 \u2028"}, `bidi \u202eevil\u2069 \u2028`},
		{[]string{"joiner \U0001F468\u200d\U0001F469"}, "joiner \U0001F468\u200d\U0001F469"},
		{[]string{"tail \xe2\x82"}, `tail \xe2\x82`},
	} {
		var b bytes.Buffer
		f := newTerminalFilter(&b)
		for _, w := range c.writes {
			if n, err := f.Write([]byte(w)); err != nil || n != len(w) {
				t.Errorf("Write(%q) = %d, %v", w, n, err)
			}
		}
		f.Flush()
		if b.String() != c.want {
			t.Errorf("%q: got %q, want %q", c.writes, b.String(), c.want)
		}
	}
}

// P4, N1: status remembers the claim from the commit it published, not from the worktree's file (which still holds
// the old stamp while the front door has not moved the worktree).
func TestStatusRemembersThePublishedClaim(t *testing.T) {
	t.Parallel()
	f, hostDir, bare, _ := hostWithEngine(t)
	f.step(t, "new", "issue", "f", "claimed", "--desc", "x")
	other := filepath.Join(resolved(t), "edit")
	gitOut(t, filepath.Dir(other), "clone", "-q", bare, other)
	doc := filepath.Join(other, ".trackers", "up", "issues", "f0001", "f0001.md")
	b, _ := os.ReadFile(doc)
	os.WriteFile(doc, []byte(strings.Replace(string(b), "idea: unchallenged", "idea: challenged", 1)), 0o644)
	os.WriteFile(filepath.Join(filepath.Dir(doc), "idea-review-001.md"), []byte("# Idea review 001\n\nVerdict: approve\n"), 0o644)
	gitOut(t, other, "add", "-A")
	gitOut(t, other, "commit", "-q", "-m", "the idea was challenged")
	gitOut(t, other, "push", "-q", "origin", "main")
	f.step(t, "status", "f0001", "preparing")
	claim := filepath.Join(hostDir, ".trackers", ".worktree", "zn", ".cache", "tracker-claim-f0001")
	got, err := os.ReadFile(claim)
	if err != nil || !strings.HasPrefix(string(got), "preparing") {
		t.Errorf("the remembered claim is %q (%v), want the published preparing stamp", got, err)
	}
}

// P8(b): in a host, status <id> prepared is refused before it runs (it edits tracked files in the standing
// worktree), with what to do instead.
func TestStatusPreparedIsRefusedInAHost(t *testing.T) {
	t.Parallel()
	f, _, _, _ := hostWithEngine(t)
	f.step(t, "new", "issue", "f", "x", "--desc", "x")
	f.errOut.Reset()
	if code := run([]string{"status", "f0001", "prepared"}, f.d); code != exitRefused {
		t.Errorf("exit %d", code)
	}
	if !strings.Contains(f.errOut.String(), "prepared") || !strings.Contains(f.errOut.String(), "not yet available in a host repository") {
		t.Errorf("stderr %q", f.errOut.String())
	}
	if code := run([]string{"status", "f0001"}, f.d); code != 0 {
		t.Errorf("status f0001: exit %d", code)
	}
}

// P8(c): status with the tracker unreachable says why without naming the remote.
func TestOfflineStatusNamesNoRemote(t *testing.T) {
	t.Parallel()
	f, _, bare, _ := hostWithEngine(t)
	f.step(t, "new", "issue", "f", "offline", "--desc", "x")
	if err := os.Rename(bare, bare+".away"); err != nil {
		t.Fatal(err)
	}
	f.out.Reset()
	f.errOut.Reset()
	run([]string{"status", "f0001"}, f.d)
	all := f.out.String() + f.errOut.String()
	if strings.Contains(all, bare) || strings.Contains(all, filepath.Base(bare)) {
		t.Errorf("the remote's address is printed: %q", all)
	}
}
