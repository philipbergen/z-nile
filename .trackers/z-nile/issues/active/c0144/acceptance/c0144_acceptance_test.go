// Package c0144_test verifies the black-box CLI contract for c0144 (colorful CLI output).
// SEQUESTERED: never edit during execution.
package c0144_test

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

var (
	csiRe      = regexp.MustCompile(`\x1b\[([0-9;]*)([A-Za-z])`)
	sgrRe      = regexp.MustCompile(`\x1b\[([0-9;]*)m`)
	osc8FullRe = regexp.MustCompile(`\x1b\]8;;([^\x07\x1b]*)(?:\x07|\x1b\\)`)
	osc8PairRe = regexp.MustCompile(`\x1b\]8;;file://[^\x07\x1b]+(?:\x07|\x1b\\)[^\x1b]+\x1b\]8;;(?:\x07|\x1b\\)`)
	sharedBin  string
	sharedDir  string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if sharedDir != "" {
		_ = os.RemoveAll(sharedDir)
	}
	os.Exit(code)
}

func znBin(t *testing.T) string {
	t.Helper()
	if override := os.Getenv("C0144_ZN_BIN"); override != "" {
		return override
	}
	if sharedBin != "" {
		return sharedBin
	}
	if binDir := os.Getenv("C0144_BIN_DIR"); binDir != "" {
		cached := filepath.Join(binDir, "zn")
		if info, err := os.Stat(cached); err == nil && !info.IsDir() {
			sharedBin = cached
			return sharedBin
		}
		top := os.Getenv("C0144_TOP")
		if top == "" {
			t.Fatal("C0144_TOP (or C0144_ZN_BIN) is required")
		}
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", cached, "./cmd/zn")
		cmd.Dir = filepath.Join(top, "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
		}
		sharedBin = cached
		return sharedBin
	}
	top := os.Getenv("C0144_TOP")
	if top == "" {
		t.Fatal("C0144_TOP (or C0144_ZN_BIN) is required")
	}
	dir, err := os.MkdirTemp("", "c0144-zn-*")
	if err != nil {
		t.Fatalf("mkdtemp: %v", err)
	}
	sharedDir = dir
	bin := filepath.Join(dir, "zn")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(top, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}
	sharedBin = bin
	return bin
}

func cleanPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		norm := filepath.ToSlash(p)
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return "/usr/bin:/bin"
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func realGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, seg := range filepath.SplitList(cleanPath()) {
		cand := filepath.Join(seg, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("git not found")
	return ""
}

func baseEnv(homeDir string, extra ...string) []string {
	env := []string{
		"PATH=" + cleanPath(),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(homeDir, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"ZN_SPEC_CACHE=off",
	}
	return append(env, extra...)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func writeExec(t *testing.T, path, content string) {
	t.Helper()
	writeFile(t, path, content)
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatalf("chmod %s: %v", path, err)
	}
}

func gitExec(t *testing.T, git, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(git, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, stderr.String())
	}
	return string(out)
}

type fixture struct {
	root string
	wt   string
	home string
	env  []string
	long string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	base := t.TempDir()
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := baseEnv(home)
	git := realGit(t)
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wtDir := filepath.Join(base, "wt")

	gitExec(t, git, base, env, "init", "--bare", "-b", "main", bare)
	gitExec(t, git, base, env, "clone", bare, mainDir)
	gitExec(t, git, mainDir, env, "checkout", "-b", "main")

	longTitle := "Extremely long feature title designed specifically to exceed a narrow terminal column width and force clean ellipsis truncation"

	writeFile(t, filepath.Join(mainDir, "z-nile/projects.toml"),
		"[[project]]\nname = \"alpha\"\nroot = \".trackers/alpha\"\n\n"+
			"[[project]]\nname = \"beta\"\nroot = \".trackers/beta\"\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/alpha/tributaries.toml"),
		"[[tributary]]\nname = \"core\"\npurpose = \"Core work\"\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/beta/tributaries.toml"),
		"[[tributary]]\nname = \"ui\"\npurpose = \"UI work\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"),
		"pickman_guarded() { echo unguarded; }\npickman_fence_all() { return 0; }\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/lib/ac.sh"),
		"#!/usr/bin/env bash\n_ac_fail=0\n_ac_tot=0\n"+
			"check() { local lbl=\"$1\"; shift; _ac_tot=$((_ac_tot+1)); if \"$@\" >/dev/null 2>&1; then printf 'PASS  %s\\n' \"$lbl\"; else _ac_fail=$((_ac_fail+1)); printf 'FAIL  %s\\n' \"$lbl\"; fi; }\n"+
			"finish() { printf -- '---- %d/%d criteria passed\\n' \"$((_ac_tot-_ac_fail))\" \"$_ac_tot\"; [[ $_ac_fail -eq 0 ]]; }\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/next"),
		"issue 100 amber-otter-lynx\nraft 100 sunny-copper-falcon\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/settings.toml"),
		"[tracker]\nmode = \"git\"\n\n[gate]\nluau_specs = \"suspended\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/skills/zz-arch/SKILL.md"),
		"---\nname: zz-arch\ndescription: Arch skill\n---\n\n# Arch\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/skills/zz-arch/lessons/check-paths.md"),
		"---\ntitle: Check paths\nwhen: design\ntags: [paths, safety]\ncheck: Did you verify paths?\nfrom: fixture\n---\n\nAlways check paths.\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/skills/zz-arch/lessons/pure-core.md"),
		"---\ntitle: Pure core\nwhen: build\ntags: [paths, purity]\ncheck: Is parsing pure?\nfrom: fixture\n---\n\nKeep parsing pure.\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/skills/graduated.tsv"), "")
	writeFile(t, filepath.Join(mainDir, "z-nile/skills/legacy-lessons.txt"),
		"zz-arch/check-paths\nzz-arch/pure-core\n")

	// alpha items: feature (new, long title), chore (preparing with stamp), defect (prepared), active raft + member
	writeFile(t, filepath.Join(mainDir, ".trackers/alpha/issues/f0010/f0010.md"),
		fmt.Sprintf("---\nid: f0010\ntype: feature\ntitle: %s\nslug: long-feature\nraft: \ndepends_on: []\ntributary: core\ndesign: draft\nstatus: new-amber-otter-lynx\ncreated: 2026-10-01\n---\n\n# f0010\n\n### Touched modules\n- `alpha/a.go`\n", longTitle))
	writeFile(t, filepath.Join(mainDir, ".trackers/alpha/issues/c0011/c0011.md"),
		"---\nid: c0011\ntype: chore\ntitle: Prep chore\nslug: prep-chore\nraft: \ndepends_on: []\ntributary: core\ndesign: draft\nstatus: preparing-crimson-indigo-badger\ncreated: 2026-10-02\n---\n\n# c0011\n\n### Touched modules\n- `alpha/b.go`\n")
	writeExec(t, filepath.Join(mainDir, ".trackers/alpha/issues/c0011/check.sh"),
		"#!/usr/bin/env bash\nsource \"$(git -C \"$(dirname \"$0\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ok\" true\ncheck \"AC2: nope\" false\nfinish\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/alpha/issues/d0012/d0012.md"),
		"---\nid: d0012\ntype: defect\ntitle: Ready defect\nslug: ready-defect\nraft: R0010\ndepends_on: []\ntributary: core\ndesign: ready\nstatus: prepared-brisk-silver-heron\ncreated: 2026-10-03\n---\n\n# d0012\n\n### Touched modules\n- `alpha/c.go`\n\n## Acceptance criteria\n- AC1: ok\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/alpha/issues/c0013/c0013.md"),
		"---\nid: c0013\ntype: chore\ntitle: Parallel chore\nslug: parallel-chore\nraft: R0010\ndepends_on: []\ntributary: core\ndesign: ready\nstatus: prepared-lucky-sunny-marble\ncreated: 2026-10-03\n---\n\n# c0013\n\n### Touched modules\n- `alpha/d.go`\n\n## Acceptance criteria\n- AC1: ok\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/alpha/rafts/R0010/R0010.md"),
		"---\nid: R0010\ntype: chore\ntitle: Alpha raft\nslug: alpha-raft\nissues: [d0012, c0013]\ntributary: core\ndesign: ready\nstatus: prepared-jolly-copper-walrus\ncreated: 2026-10-03\n---\n\n# R0010\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/alpha/issues/done/c0014/c0014.md"),
		"---\nid: c0014\ntype: chore\ntitle: Finished chore\nslug: finished-chore\nraft: \ndepends_on: []\ntributary: core\ndesign: ready\nstatus: done-quiet-silver-lynx\ncreated: 2026-09-20\n---\n\n# c0014\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/alpha/issues/done/c0014/spend.md"),
		"# Spend: c0014\n\n| # | when | commit | +lines | -lines | minutes | attribution | phase | tokens |\n|---|---|---|---|---|---|---|---|---|\n| 1 | 2026-09-20 10:00 | abc1234 | 40 | 10 | 5.0 | spend | build | 100 |\n\n**Total:** +40 / -10 lines, 5.0 agent-minutes, 100 tokens over 1 records\n<!-- totals: added=40 removed=10 minutes=5.0 records=1 tokens=100 -->\n")

	// beta item: active
	writeFile(t, filepath.Join(mainDir, ".trackers/beta/issues/active/f0020/f0020.md"),
		"---\nid: f0020\ntype: feature\ntitle: Active beta feature\nslug: active-beta\nraft: R0020\ndepends_on: []\ntributary: ui\ndesign: ready\nstatus: active-sunny-copper-falcon\ncreated: 2026-10-04\n---\n\n# f0020\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/beta/rafts/active/R0020/R0020.md"),
		"---\nid: R0020\ntype: feature\ntitle: Beta active raft\nslug: beta-active\nissues: [f0020]\ntributary: ui\ndesign: ready\nstatus: active-sunny-copper-falcon\ncreated: 2026-10-04\n---\n\n# R0020\n")

	gitExec(t, git, mainDir, env, "add", ".")
	gitExec(t, git, mainDir, env, "commit", "-m", "tracker: new f0010 c0011 d0012 c0013 c0014 f0020")
	gitExec(t, git, mainDir, env, "push", "-u", "origin", "main")
	gitExec(t, git, mainDir, env, "worktree", "add", "-b", "work", wtDir, "main")

	return fixture{root: mainDir, wt: wtDir, home: home, env: env, long: longTitle}
}

func runZn(t *testing.T, f fixture, extraEnv []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(znBin(t), args...)
	cmd.Dir = f.wt
	base := append(append([]string(nil), f.env...), "ZN_LAUNCHER_TOP="+f.wt)
	cmd.Env = append(base, extraEnv...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return outBuf.String(), errBuf.String(), ee.ExitCode()
		}
		t.Fatalf("exec zn %v: %v", args, err)
	}
	return outBuf.String(), errBuf.String(), 0
}

func hasANSI(s string) bool {
	return strings.Contains(s, "\x1b[") || strings.Contains(s, "\x1b]")
}

func stripANSI(s string) string {
	s = osc8FullRe.ReplaceAllString(s, "")
	s = csiRe.ReplaceAllString(s, "")
	return s
}

func isPurpleRGB(r, g, b int) bool {
	rf, gf, bf := float64(r)/255.0, float64(g)/255.0, float64(b)/255.0
	mx := math.Max(rf, math.Max(gf, bf))
	mn := math.Min(rf, math.Min(gf, bf))
	delta := mx - mn
	if delta == 0 {
		return false
	}
	l := (mx + mn) / 2.0
	sat := delta / (1.0 - math.Abs(2.0*l-1.0))
	if sat < 0.25 {
		return false
	}
	var h float64
	switch mx {
	case rf:
		h = 60.0 * math.Mod((gf-bf)/delta, 6.0)
	case gf:
		h = 60.0 * ((bf-rf)/delta + 2.0)
	default:
		h = 60.0 * ((rf-gf)/delta + 4.0)
	}
	if h < 0 {
		h += 360.0
	}
	return h >= 260.0 && h <= 320.0
}

func cube256ToRGB(n int) (int, int, int) {
	steps := [6]int{0, 95, 135, 175, 215, 255}
	n -= 16
	return steps[n/36], steps[(n%36)/6], steps[n%6]
}

func assertNoPurple(t *testing.T, label, s string) {
	t.Helper()
	for _, m := range sgrRe.FindAllStringSubmatch(s, -1) {
		if m[1] == "" {
			continue
		}
		parts := strings.Split(m[1], ";")
		for i := 0; i < len(parts); i++ {
			n, err := strconv.Atoi(parts[i])
			if err != nil {
				continue
			}
			switch n {
			case 35, 45, 95, 105:
				t.Fatalf("%s emitted purple/magenta SGR code %d in %q", label, n, m[0])
			case 38, 48:
				if i+2 < len(parts) && parts[i+1] == "5" {
					idx, err := strconv.Atoi(parts[i+2])
					if err == nil {
						if idx == 5 || idx == 13 {
							t.Fatalf("%s emitted purple 256-color index %d in %q", label, idx, m[0])
						}
						if idx >= 16 && idx <= 231 {
							r, g, b := cube256ToRGB(idx)
							if isPurpleRGB(r, g, b) {
								t.Fatalf("%s emitted purple 256-color rgb(%d,%d,%d) index %d", label, r, g, b, idx)
							}
						}
					}
					i += 2
				} else if i+4 < len(parts) && parts[i+1] == "2" {
					r, errR := strconv.Atoi(parts[i+2])
					g, errG := strconv.Atoi(parts[i+3])
					b, errB := strconv.Atoi(parts[i+4])
					if errR == nil && errG == nil && errB == nil && isPurpleRGB(r, g, b) {
						t.Fatalf("%s emitted purple truecolor rgb(%d,%d,%d)", label, r, g, b)
					}
					i += 4
				}
			}
		}
	}
}

func firstSGRBefore(s, token string) string {
	idx := strings.Index(s, token)
	if idx < 0 {
		return ""
	}
	matches := sgrRe.FindAllStringIndex(s[:idx], -1)
	if len(matches) == 0 {
		return ""
	}
	last := matches[len(matches)-1]
	return s[last[0]:last[1]]
}

func TestC0144AC1_PlainAndColorFlags(t *testing.T) {
	f := newFixture(t)

	// Piped output must stay plain with zero ANSI escapes across commands.
	for _, tc := range []struct {
		args []string
		want int
		sub  string
	}{
		{[]string{"status"}, 0, "f0010 new "},
		{[]string{"status", "f0010"}, 0, "new"},
		{[]string{"list"}, 0, "f0010"},
		{[]string{"members", "R0010"}, 0, "d0012"},
		{[]string{"busy"}, 1, "R0020"},
		{[]string{"audit"}, 0, "audit:"},
		{[]string{"workstreams", "R0010"}, 0, "parallel: yes"},
		{[]string{"lessons"}, 0, "zz-arch/check-paths"},
		{[]string{"capture", "f0010"}, 0, "capture "},
	} {
		out, errOut, code := runZn(t, f, nil, tc.args...)
		if code != tc.want {
			t.Fatalf("piped zn %v: exit %d want %d (stderr=%q)", tc.args, code, tc.want, errOut)
		}
		if hasANSI(out) {
			t.Fatalf("piped zn %v emitted ANSI escapes: %q", tc.args, out)
		}
		if !strings.Contains(out, tc.sub) {
			t.Fatalf("piped zn %v missing %q in %q", tc.args, tc.sub, out)
		}
	}
	if out, _, code := runZn(t, f, nil, "status", "f0010"); code != 0 || strings.TrimSpace(out) != "new" {
		t.Fatalf("piped zn status f0010 = %q (exit %d), want bare %q", out, code, "new")
	}

	// NO_COLOR, --no-color, --color=never suppress escapes; --color=always enables escapes even piped.
	if out, _, code := runZn(t, f, []string{"NO_COLOR=1"}, "status"); code != 0 || hasANSI(out) {
		t.Fatalf("NO_COLOR=1 status emitted ANSI or failed: code=%d out=%q", code, out)
	}
	if out, _, code := runZn(t, f, nil, "status", "--no-color"); code != 0 || hasANSI(out) {
		t.Fatalf("--no-color status emitted ANSI or failed: code=%d out=%q", code, out)
	}
	if out, _, code := runZn(t, f, nil, "status", "--color=never"); code != 0 || hasANSI(out) {
		t.Fatalf("--color=never status emitted ANSI or failed: code=%d out=%q", code, out)
	}
	if out, _, code := runZn(t, f, []string{"NO_COLOR=1"}, "status", "--color=always"); code != 0 || !strings.Contains(out, "\x1b[") {
		t.Fatalf("--color=always must override piped and NO_COLOR: code=%d out=%q", code, out)
	}

	// Invalid --color mode fails closed with exit 2 naming valid values.
	_, errOut, code := runZn(t, f, nil, "status", "--color=bogus")
	if code != 2 {
		t.Fatalf("invalid --color=bogus exit %d, want 2 (stderr=%q)", code, errOut)
	}
	if !strings.Contains(errOut, "auto") || !strings.Contains(errOut, "always") || !strings.Contains(errOut, "never") {
		t.Fatalf("invalid --color stderr should name valid modes: %q", errOut)
	}
}

func TestC0144AC2_StatusColumnsColorsGroupingAndWidth(t *testing.T) {
	f := newFixture(t)
	env := []string{"COLUMNS=72", "LC_ALL=en_US.UTF-8", "COLORTERM=truecolor"}
	out, errOut, code := runZn(t, f, env, "status", "--color=always")
	if code != 0 {
		t.Fatalf("status --color=always failed: code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(out, "\x1b[") {
		t.Fatalf("status --color=always produced no ANSI SGR codes: %q", out)
	}
	assertNoPurple(t, "status", out)

	plain := stripANSI(out)
	// Must include project grouping, item fields (id, type, state, raft, claim stamp), and summary count.
	for _, token := range []string{"alpha", "beta", "f0010", "c0011", "d0012", "f0020", "R0010", "R0020", "feature", "chore", "defect", "new", "preparing", "prepared", "active", "crimson-indigo-badger"} {
		if !strings.Contains(plain, token) {
			t.Fatalf("styled status missing %q in:\n%s", token, plain)
		}
	}
	// Project headings appear before their items.
	if idxAlpha, idxF10 := strings.Index(plain, "alpha"), strings.Index(plain, "f0010"); idxAlpha < 0 || idxF10 < 0 || idxAlpha > idxF10 {
		t.Fatalf("expected alpha heading before f0010 in:\n%s", plain)
	}
	if idxBeta, idxF20 := strings.Index(plain, "beta"), strings.Index(plain, "f0020"); idxBeta < 0 || idxF20 < 0 || idxBeta > idxF20 {
		t.Fatalf("expected beta heading before f0020 in:\n%s", plain)
	}
	// Done items stay excluded.
	if strings.Contains(plain, "c0014") {
		t.Fatalf("styled status must exclude done item c0014:\n%s", plain)
	}
	// Distinct colors across types and states.
	featCol := firstSGRBefore(out, "feature")
	choreCol := firstSGRBefore(out, "chore")
	defectCol := firstSGRBefore(out, "defect")
	if featCol == choreCol || choreCol == defectCol || featCol == defectCol {
		t.Fatalf("expected distinct type colors, got feature=%q chore=%q defect=%q", featCol, choreCol, defectCol)
	}
	// Terminal width respected and long title truncated with UTF-8 ellipsis.
	if !strings.Contains(plain, "…") {
		t.Fatalf("expected UTF-8 ellipsis truncation for long title under COLUMNS=72:\n%s", plain)
	}
	for _, line := range strings.Split(plain, "\n") {
		if w := utf8.RuneCountInString(line); w > 72 {
			t.Fatalf("visible line width %d exceeds COLUMNS=72: %q", w, line)
		}
	}
	// Single-item styled status.
	singleOut, singleErr, singleCode := runZn(t, f, env, "status", "f0010", "--color=always")
	if singleCode != 0 || !strings.Contains(singleOut, "\x1b[") || !strings.Contains(stripANSI(singleOut), "f0010") || !strings.Contains(stripANSI(singleOut), "new") {
		t.Fatalf("styled status f0010 unexpected: code=%d stderr=%q out=%q", singleCode, singleErr, singleOut)
	}
}

func TestC0144AC3_OtherCommandsStyled(t *testing.T) {
	f := newFixture(t)
	env := []string{"COLUMNS=100", "LC_ALL=en_US.UTF-8", "COLORTERM=truecolor"}

	cases := []struct {
		name string
		args []string
		want int
		subs []string
	}{
		{"list", []string{"list", "--color=always"}, 0, []string{"f0010", "R0010", "alpha", "beta"}},
		{"members", []string{"members", "R0010", "--color=always"}, 0, []string{"R0010", "d0012", "c0013"}},
		{"busy", []string{"busy", "--color=always"}, 1, []string{"R0020"}},
		{"audit", []string{"audit", "--color=always"}, 0, []string{"audit:"}},
		{"check", []string{"check", "c0011", "--color=always"}, 1, []string{"PASS", "FAIL", "1/2"}},
		{"metrics", []string{"metrics", "--color=always"}, 0, []string{"c0014", "rework"}},
		{"lessons-index", []string{"lessons", "--color=always"}, 0, []string{"zz-arch/check-paths", "design", "build"}},
		{"lessons-tags", []string{"lessons", "--tags", "--color=always"}, 0, []string{"paths", "2"}},
		{"lessons-check", []string{"lessons", "--check", "--color=always"}, 0, []string{"ok"}},
		{"workstreams", []string{"workstreams", "R0010", "--color=always"}, 0, []string{"R0010", "wave 1", "parallel: yes"}},
		{"capture", []string{"capture", "f0010", "--color=always"}, 0, []string{"capture", "f0010"}},
		{"spend", []string{"spend", "c0011", "--phase", "deliver", "--color=always"}, 0, []string{"c0011", "deliver", "measured"}},
	}

	for _, tc := range cases {
		out, errOut, code := runZn(t, f, env, tc.args...)
		if code != tc.want {
			t.Fatalf("%s: exit %d want %d (stderr=%q out=%q)", tc.name, code, tc.want, errOut, out)
		}
		if !strings.Contains(out, "\x1b[") {
			t.Fatalf("%s: expected ANSI SGR codes under --color=always, got %q", tc.name, out)
		}
		assertNoPurple(t, tc.name, out)
		plain := stripANSI(out)
		for _, sub := range tc.subs {
			if !strings.Contains(strings.ToLower(plain), strings.ToLower(sub)) {
				t.Fatalf("%s: missing %q in:\n%s", tc.name, sub, plain)
			}
		}
	}
}

func TestC0144AC4_TerminalFeaturesAndFallbacks(t *testing.T) {
	f := newFixture(t)

	// OSC 8 hyperlinks enabled on modern terminal envs.
	oscOut, oscErr, oscCode := runZn(t, f, []string{"COLUMNS=100", "LC_ALL=en_US.UTF-8", "COLORTERM=truecolor", "ZN_HYPERLINKS=1"}, "status", "--color=always")
	if oscCode != 0 {
		t.Fatalf("status OSC8 failed: code=%d stderr=%q", oscCode, oscErr)
	}
	if !osc8PairRe.MatchString(oscOut) {
		t.Fatalf("expected well-formed OSC 8 file:// hyperlink pair in:\n%q", oscOut)
	}

	// ZN_HYPERLINKS=0 disables OSC 8 while keeping SGR colors.
	noLinkOut, _, noLinkCode := runZn(t, f, []string{"COLUMNS=100", "LC_ALL=en_US.UTF-8", "COLORTERM=truecolor", "ZN_HYPERLINKS=0"}, "status", "--color=always")
	if noLinkCode != 0 || !strings.Contains(noLinkOut, "\x1b[") || strings.Contains(noLinkOut, "\x1b]8;;") {
		t.Fatalf("ZN_HYPERLINKS=0 unexpected: code=%d out=%q", noLinkCode, noLinkOut)
	}

	// TERM=dumb disables OSC 8 and Unicode glyphs cleanly, falling back to ASCII ellipsis.
	dumbOut, _, dumbCode := runZn(t, f, []string{"TERM=dumb", "COLUMNS=72", "LC_ALL=en_US.UTF-8"}, "status", "--color=always")
	if dumbCode != 0 {
		t.Fatalf("TERM=dumb status failed: code=%d", dumbCode)
	}
	if strings.Contains(dumbOut, "\x1b]8;;") {
		t.Fatalf("TERM=dumb must not emit OSC 8 hyperlinks: %q", dumbOut)
	}
	dumbPlain := stripANSI(dumbOut)
	if strings.ContainsAny(dumbPlain, "…█░─•—") {
		t.Fatalf("TERM=dumb must fall back to ASCII glyphs, got:\n%s", dumbPlain)
	}
	if !strings.Contains(dumbPlain, "...") {
		t.Fatalf("TERM=dumb should truncate long title with ASCII '...':\n%s", dumbPlain)
	}

	// Non-UTF-8 locale (LC_ALL=C) falls back to ASCII glyphs.
	asciiOut, _, asciiCode := runZn(t, f, []string{"COLUMNS=72", "LC_ALL=C", "LANG=C"}, "status", "--color=always")
	if asciiCode != 0 {
		t.Fatalf("LC_ALL=C status failed: code=%d", asciiCode)
	}
	asciiPlain := stripANSI(asciiOut)
	if strings.ContainsAny(asciiPlain, "…█░─•—") {
		t.Fatalf("LC_ALL=C must fall back to ASCII glyphs, got:\n%s", asciiPlain)
	}
}
