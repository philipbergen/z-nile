package talk

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestParseAddressAllKindsAndRefusals(t *testing.T) {
	t.Parallel()
	valid := []struct {
		raw  string
		kind Kind
		fmt  string
		cmd  string
	}{
		{"f0432", KindTicket, "f0432", "zn talk f0432"},
		{"c0001", KindTicket, "c0001", "zn talk c0001"},
		{"d0020", KindTicket, "d0020", "zn talk d0020"},
		{"R0050", KindRaft, "R0050", "zn talk R0050"},
		{"f0432:G1", KindGuess, "f0432:G1", "zn talk f0432:G1"},
		{"theme:z-nile/board-and-provenance", KindTheme, "theme:z-nile/board-and-provenance", "zn talk theme:z-nile/board-and-provenance"},
		{"worker:claude-1", KindWorker, "worker:claude-1", "zn talk worker:claude-1"},
		{"queue:R0050", KindQueue, "queue:R0050", "zn talk queue:R0050"},
		{"queue:f0432:design", KindQueue, "queue:f0432:design", "zn talk queue:f0432:design"},
		{"stat:opened/all/month", KindStat, "stat:opened/all/month", "zn talk stat:opened/all/month"},
		{"stat:rounds/z-nile/90d", KindStat, "stat:rounds/z-nile/90d", "zn talk stat:rounds/z-nile/90d"},
		{"event:42", KindEvent, "event:42", "zn talk event:42"},
	}
	for _, tc := range valid {
		a, err := ParseAddress(tc.raw)
		if err != nil {
			t.Errorf("ParseAddress(%q) unexpected error: %v", tc.raw, err)
			continue
		}
		if a.Kind != tc.kind || FormatAddress(a) != tc.fmt || CommandText(a) != tc.cmd {
			t.Errorf("ParseAddress(%q) = (%s, %s, %s), want (%s, %s, %s)", tc.raw, a.Kind, FormatAddress(a), CommandText(a), tc.kind, tc.fmt, tc.cmd)
		}
	}

	invalid := []string{
		"",
		"../etc/passwd",
		"f043",
		"x0001",
		"f0432:G0",
		"f0432:G-1",
		"theme:z-nile/BadName",
		"theme:z-nile/",
		"worker:bad;rm",
		"queue:bad space",
		"queue:f0432:",
		"stat:bogus/all/month",
		"stat:opened/bogus/month",
		"stat:opened/all/999d",
		"stat:rounds/z-nile/month",
		"event:0",
		"event:-5",
		"event:abc",
	}
	for _, raw := range invalid {
		if _, err := ParseAddress(raw); err == nil {
			t.Errorf("ParseAddress(%q) expected error, got nil", raw)
		}
	}
}

func TestValidateNoteAndBuildPrompt(t *testing.T) {
	t.Parallel()
	exact := strings.Repeat("a", MaxNoteLen)
	got, err := ValidateNote(exact + "\n")
	if err != nil || got != exact {
		t.Fatalf("ValidateNote(300) = (%q, %v)", got, err)
	}
	for name, bad := range map[string]string{
		"empty":     "\n",
		"over300":   strings.Repeat("b", MaxNoteLen+1),
		"multiline": "a\nb",
		"cr":        "a\rb",
		"tab":       "a\tb",
		"ctrl":      "a\x07b",
		"nul":       "a\x00b",
	} {
		if _, err := ValidateNote(bad); err == nil {
			t.Errorf("ValidateNote(%s) expected error", name)
		}
	}

	addr, _ := ParseAddress("f0432")
	prompt, err := BuildPrompt(addr, "/tmp/ctx-1.md", "Why does it wait?")
	if err != nil {
		t.Fatalf("BuildPrompt error: %v", err)
	}
	if !strings.Contains(prompt, "ticket f0432") || !strings.Contains(prompt, "/tmp/ctx-1.md") || !strings.Contains(prompt, "Owner's question: Why does it wait?") {
		t.Fatalf("unexpected prompt: %q", prompt)
	}
	if _, err := BuildPrompt(addr, "/tmp/../evil.md", ""); err == nil {
		t.Fatal("BuildPrompt must refuse traversal in ctxPath")
	}

	pack := RenderContextPack(addr, []ContextSection{{Heading: "Problem", Body: "HOSTILE"}})
	if !strings.Contains(pack, fenceStart) || !strings.Contains(pack, fenceEnd) || !strings.Contains(pack, "HOSTILE") {
		t.Fatalf("unexpected context pack: %q", pack)
	}
}

func TestBuildCLIArgvFixedTable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		spec HarnessSpec
		want string
	}{
		{HarnessSpec{CLI: "claude", Model: "claude-opus-5-5", Effort: "high"}, "claude --model claude-opus-5-5 --permission-mode plan --effort high PROMPT"},
		{HarnessSpec{CLI: "grok", Model: "grok-4.7", Effort: "high"}, "grok -m grok-4.7 --reasoning-effort high --cwd /repo PROMPT"},
		{HarnessSpec{CLI: "agy", Model: "gemini-4-neon-high"}, "agy --model gemini-4-neon-high PROMPT"},
		{HarnessSpec{CLI: "kimi", Model: "kimi-code-k3.1-pro"}, "kimi -m k3.1-pro PROMPT"},
		{HarnessSpec{CLI: "agent", Model: "claude-opus-5-5", Effort: "high"}, "agent --model claude-opus-5-5[effort=high] --workspace /repo PROMPT"},
	}
	for _, tc := range cases {
		argv, err := BuildCLIArgv(tc.spec, "/repo", "PROMPT")
		if err != nil {
			t.Fatalf("BuildCLIArgv(%s) error: %v", tc.spec.CLI, err)
		}
		got := strings.Join(argv, " ")
		if got != tc.want {
			t.Errorf("BuildCLIArgv(%s) = %q, want %q", tc.spec.CLI, got, tc.want)
		}
	}
	if _, err := BuildCLIArgv(HarnessSpec{CLI: "bash", Model: "x"}, "/repo", "P"); err == nil {
		t.Fatal("unknown CLI must fail closed")
	}
}

func TestWindowHelpers(t *testing.T) {
	t.Parallel()
	addr, _ := ParseAddress("f0432")
	script, err := BuildCommandScript("/tmp/repo", addr, "/tmp/state/talk/1.note", "claude")
	if err != nil {
		t.Fatalf("BuildCommandScript error: %v", err)
	}
	if !strings.HasPrefix(script, "#!/bin/sh\nrm -f -- \"$0\"\n") || !strings.Contains(script, "exec ./zn talk f0432 --cli claude --note-file '/tmp/state/talk/1.note'") {
		t.Fatalf("unexpected script:\n%s", script)
	}
	if _, err := BuildCommandScript("/tmp/my repo", addr, "", ""); err == nil {
		t.Fatal("repoRoot with space must be refused")
	}
	mac, err := MacOpenArgv("iTerm", "/tmp/state/talk/1.command")
	if err != nil || strings.Join(mac, " ") != "open -a iTerm /tmp/state/talk/1.command" {
		t.Fatalf("MacOpenArgv = (%v, %v)", mac, err)
	}
	if _, err := MacOpenArgv("Alacritty", "/tmp/state/talk/1.command"); err == nil {
		t.Fatal("invalid terminal must be refused")
	}
	linux, err := LinuxTerminalArgv(func(name string) (string, error) {
		if name == "gnome-terminal" {
			return "/usr/bin/gnome-terminal", nil
		}
		return "", os.ErrNotExist
	}, "/tmp/repo/zn", "/tmp/repo", addr, "", "")
	if err != nil || strings.Join(linux, " ") != "/usr/bin/gnome-terminal -- /tmp/repo/zn talk f0432" {
		t.Fatalf("LinuxTerminalArgv = (%v, %v)", linux, err)
	}
	if _, err := LinuxTerminalArgv(func(string) (string, error) { return "", os.ErrNotExist }, "/tmp/repo/zn", "/tmp/repo", addr, "", ""); err == nil {
		t.Fatal("missing Linux terminal must return error")
	}
}

func TestReadNoteFileRejectsSymlinkAndDeletesRegular(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	note := filepath.Join(dir, "ok.note")
	if err := os.WriteFile(note, []byte("hello owner\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readNoteFile(note, true)
	if err != nil || got != "hello owner" {
		t.Fatalf("readNoteFile = (%q, %v)", got, err)
	}
	if _, err := os.Stat(note); !os.IsNotExist(err) {
		t.Fatalf("expected note file to be deleted, stat err=%v", err)
	}
	link := filepath.Join(dir, "sym.note")
	target := filepath.Join(dir, "target.note")
	_ = os.WriteFile(target, []byte("ok\n"), 0o600)
	if err := os.Symlink(target, link); err == nil {
		if _, err := readNoteFile(link, true); err == nil {
			t.Fatal("symlinked note file must be refused")
		}
		if _, err := os.Stat(target); err != nil {
			t.Fatal("symlink refusal must not delete target")
		}
	}
}

func TestRunHelpAndBadArgs(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	env := guardutil.Env{RepoRoot: t.TempDir(), Stdout: &stdout, Stderr: &stderr}
	if code := Run(context.Background(), env, []string{"--help"}, Deps{}); code != 0 {
		t.Fatalf("--help = %d, want 0", code)
	}
	stderr.Reset()
	if code := Run(context.Background(), env, []string{}, Deps{}); code != 2 {
		t.Fatalf("no args = %d, want 2", code)
	}
	stderr.Reset()
	if code := Run(context.Background(), env, []string{"../bad"}, Deps{}); code != 2 {
		t.Fatalf("bad addr = %d, want 2", code)
	}
}

func TestReadSpendReadsTSVAndCountsReviewRounds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "spend.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	tsv := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n2026-12-26 10:00\tf0432: test\t42\t7\tcode\t12345\tclaude-opus-5-5\t210.0\t10.0\t200.0\t10.0\t\n"
	if err := os.WriteFile(filepath.Join(dir, "spend.d", "host-1.tsv"), []byte(tsv), 0o644); err != nil {
		t.Fatal(err)
	}
	out := readSpend(dir)
	if !strings.Contains(out, "12345") || !strings.Contains(out, "claude-opus-5-5") || !strings.Contains(out, "+42/-7") {
		t.Fatalf("readSpend did not include spend.d/*.tsv row: %s", out)
	}

	_ = os.WriteFile(filepath.Join(dir, "design-review-001.md"), []byte("ok\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "final-review-001.md"), []byte("ok\n"), 0o644)
	d, c := countReviewRounds(dir)
	if d != 1 || c != 1 {
		t.Fatalf("countReviewRounds = (%d, %d), want (1, 1)", d, c)
	}
}

func TestRunWindowCleansUpCommandOnExecFailure(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	state := filepath.Join(repo, ".cache", "live")
	talkDir := filepath.Join(state, "talk")
	addr, err := ParseAddress("f0432")
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	env := guardutil.Env{RepoRoot: repo, Stdout: &stdout, Stderr: &stderr}
	code := runWindow(context.Background(), env, addr, HarnessSpec{CLI: "claude", Terminal: "Terminal"}, talkDir, "", "", "darwin", nil,
		func(context.Context, string, []string, []string, io.Reader, io.Writer, io.Writer) error {
			return errors.New("open failed")
		})
	if code != 1 {
		t.Fatalf("runWindow = %d, want 1", code)
	}
	entries, err := os.ReadDir(talkDir)
	if err != nil {
		t.Fatalf("ReadDir(talkDir): %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".command") {
			t.Fatalf("orphaned .command script left on disk: %s", e.Name())
		}
	}
	if !strings.Contains(stdout.String(), "zn talk f0432") {
		t.Fatalf("expected copyable command on stdout, got %q", stdout.String())
	}
}

func TestCollectRaftAndThemeAndStatSlice(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	_ = os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte(""), 0o644)
	mustWrite := func(rel, body string) {
		t.Helper()
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	mustWrite(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI work\"\n")
	mustWrite(".trackers/z-nile/rafts/active/R0001/R0001.md", "---\nid: R0001\ntype: feature\ntitle: Raft One\nslug: raft-one\ntributary: ui\n---\n# R0001\n")
	mustWrite(".trackers/z-nile/rafts/active/R0001/spend.d/w1.tsv", "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n2026-12-26 10:00\tR0001: test\t10\t2\tcode\t500\tclaude-opus-5-5\t120.0\t5.0\t115.0\t5.0\t\n")
	mustWrite(".trackers/z-nile/issues/active/f0001/f0001.md", "---\nid: f0001\ntype: feature\ntitle: Ticket One\nslug: ticket-one\nraft: R0001\ntributary: ui\nrisk: normal\ncreated: 2026-12-20\n---\n# f0001\n")
	mustWrite(".trackers/z-nile/issues/active/f0001/spend.d/w1.tsv", "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n2026-12-26 10:00\tf0001: test\t5\t1\tcode\t200\tclaude-opus-5-5\t60.0\t2.0\t58.0\t2.0\t\n")
	mustWrite(".trackers/z-nile/issues/d0002/d0002.md", "---\nid: d0002\ntype: defect\ntitle: Defect Two\nslug: defect-two\ntributary: ui\ndesign: draft\ncreated: 2026-12-22\n---\n# d0002\n")

	rSecs, err := collectRaft(repo, "R0001")
	if err != nil {
		t.Fatalf("collectRaft error: %v", err)
	}
	rAll := RenderContextPack(Address{Kind: KindRaft, ID: "R0001"}, rSecs)
	if !strings.Contains(rAll, "f0001") || !strings.Contains(rAll, "500") {
		t.Fatalf("collectRaft missing member or TSV spend: %s", rAll)
	}

	tSecs, err := collectTheme(repo, "z-nile", "ui")
	if err != nil {
		t.Fatalf("collectTheme error: %v", err)
	}
	tAll := RenderContextPack(Address{Kind: KindTheme, Project: "z-nile", Theme: "ui"}, tSecs)
	if !strings.Contains(tAll, "R0001") || !strings.Contains(tAll, "d0002") || !strings.Contains(tAll, "Counts:") {
		t.Fatalf("collectTheme missing counts/items: %s", tAll)
	}

	env := guardutil.Env{RepoRoot: repo}
	dStat, err := ParseAddress("stat:opened/defect/month")
	if err != nil {
		t.Fatal(err)
	}
	sSecs, err := collectStat(context.Background(), env, dStat)
	if err != nil {
		t.Fatalf("collectStat error: %v", err)
	}
	sAll := RenderContextPack(dStat, sSecs)
	if !strings.Contains(sAll, "Slice: defect") {
		t.Fatalf("collectStat missing slice header: %s", sAll)
	}
	ratStat, _ := ParseAddress("stat:ratios/all/month")
	ratSecs, err := collectStat(context.Background(), env, ratStat)
	if err != nil || !strings.Contains(ratSecs[0].Body, "Defect Count %") {
		t.Fatalf("collectStat ratios = (%v, %v)", ratSecs, err)
	}
	durStat, _ := ParseAddress("stat:durations/all/month")
	durSecs, err := collectStat(context.Background(), env, durStat)
	if err != nil || !strings.Contains(durSecs[0].Body, "| State |") {
		t.Fatalf("collectStat durations = (%v, %v)", durSecs, err)
	}
}
