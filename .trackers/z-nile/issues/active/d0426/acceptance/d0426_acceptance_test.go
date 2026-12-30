package d0426_test

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

type kzoneJSON struct {
	Zone      string `json:"zone"`
	Available bool   `json:"available"`
	Count     int64  `json:"count"`
	Warn      int64  `json:"warn"`
	Refuse    int64  `json:"refuse"`
	State     string `json:"state"`
}

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := strings.TrimSpace(os.Getenv("ZN_ROOT")); r != "" {
		return r
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func buildZn(t *testing.T, root string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(root, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn failed: %v\n%s", err, out)
	}
	return bin
}

func buildZnLive(t *testing.T, root string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "znlive")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/znlive")
	cmd.Dir = filepath.Join(root, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/znlive failed: %v\n%s", err, out)
	}
	return bin
}

func writeFakeZprint(t *testing.T, dir string, count string, omitZone bool) string {
	t.Helper()
	bin := filepath.Join(dir, "fakebin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "#!/bin/sh\necho \"zone name elem cur max cur max cur alloc alloc\"\n"
	if omitZone {
		body += "echo \"other.zone 1024 0K 0K 0 0 7 0K 0\"\n"
	} else {
		body += "echo \"data.kalloc.1024 1024 0K 0K 0 0 " + count + " 0K 0\"\n"
	}
	p := filepath.Join(bin, "zprint")
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// binWithoutZprint creates a PATH directory containing symlinks to tools needed by git/shell
// tests (never /usr/bin, which holds the real zprint on macOS). Resolves ZN_REAL_GIT when set
// so dispatched runs do not symlink the z-nile/bin/git bash wrapper without bash/env.
func binWithoutZprint(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	for _, tool := range []string{"git", "sh", "awk"} {
		p := ""
		if tool == "git" {
			p = strings.TrimSpace(os.Getenv("ZN_REAL_GIT"))
		}
		if p == "" {
			if lp, err := exec.LookPath(tool); err == nil {
				p = lp
			}
		}
		if p != "" {
			_ = os.Symlink(p, filepath.Join(bin, tool))
		}
	}
	return bin
}

func envWith(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if _, skip := overrides[k]; !skip {
			out = append(out, kv)
		}
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", name, args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func gitEnv() []string {
	return envWith(os.Environ(), map[string]string{
		"GIT_AUTHOR_NAME":     "Test",
		"GIT_AUTHOR_EMAIL":    "test@example.invalid",
		"GIT_COMMITTER_NAME":  "Test",
		"GIT_COMMITTER_EMAIL": "test@example.invalid",
	})
}

func initFixtureRepo(t *testing.T, settingsTOML string) string {
	t.Helper()
	dir := t.TempDir()
	for _, rel := range []string{"z-nile", ".trackers/z-nile/issues", ".trackers/z-nile/rafts"} {
		if err := os.MkdirAll(filepath.Join(dir, rel), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".trackers", "next"), []byte("issue 1 alpha beta\nraft 1 gamma delta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if settingsTOML != "" {
		if err := os.WriteFile(filepath.Join(dir, "z-nile", "settings.toml"), []byte(settingsTOML), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ge := gitEnv()
	if c, _, se := runCmd(t, dir, ge, "git", "init", "-b", "main"); c != 0 {
		t.Fatalf("git init: %s", se)
	}
	if c, _, se := runCmd(t, dir, ge, "git", "add", "."); c != 0 {
		t.Fatalf("git add: %s", se)
	}
	if c, _, se := runCmd(t, dir, ge, "git", "commit", "-m", "seed"); c != 0 {
		t.Fatalf("git commit: %s", se)
	}
	if c, _, se := runCmd(t, dir, ge, "git", "update-ref", "refs/remotes/origin/main", "HEAD"); c != 0 {
		t.Fatalf("git update-ref: %s", se)
	}
	return dir
}

func decodeKzone(t *testing.T, raw string) kzoneJSON {
	t.Helper()
	var st kzoneJSON
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatalf("parse kzone json %q: %v", raw, err)
	}
	return st
}

func isPurpleHex(hex string) bool {
	if len(hex) != 7 || hex[0] != '#' {
		return false
	}
	rv, err1 := strconv.ParseUint(hex[1:3], 16, 8)
	gv, err2 := strconv.ParseUint(hex[3:5], 16, 8)
	bv, err3 := strconv.ParseUint(hex[5:7], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	r, g, b := float64(rv)/255, float64(gv)/255, float64(bv)/255
	maxV := math.Max(r, math.Max(g, b))
	minV := math.Min(r, math.Min(g, b))
	d := maxV - minV
	if d == 0 {
		return false
	}
	l := (maxV + minV) / 2
	sat := d / (1 - math.Abs(2*l-1))
	var h float64
	switch maxV {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h >= 235 && h <= 322 && sat >= 0.15
}

func assertNoPurpleInCSS(t *testing.T, label, css string) {
	t.Helper()
	blockRe := regexp.MustCompile(`(?is)\.kzone-badge[^{]*\{[^}]*\}`)
	hexRe := regexp.MustCompile(`#[0-9a-fA-F]{6}\b`)
	for _, blk := range blockRe.FindAllString(css, -1) {
		if strings.Contains(strings.ToLower(blk), "purple") || strings.Contains(strings.ToLower(blk), "violet") || strings.Contains(strings.ToLower(blk), "magenta") {
			t.Fatalf("%s .kzone-badge style uses purple keyword: %s", label, blk)
		}
		for _, hx := range hexRe.FindAllString(blk, -1) {
			if isPurpleHex(hx) {
				t.Fatalf("%s .kzone-badge style uses purple hex %s: %s", label, hx, blk)
			}
		}
	}
}

func TestD0426AC1_ReaderThresholdsAndSettings(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	zn := buildZn(t, root)
	fx := initFixtureRepo(t, "[tracker]\nmode = \"in-repo\"\n\n[kzone]\nwarn = 2000\nrefuse = 4000\n")
	// Working-tree-only edit must be ignored; only origin/main applies.
	if err := os.WriteFile(filepath.Join(fx, "z-nile", "settings.toml"), []byte("[tracker]\nmode = \"in-repo\"\n\n[kzone]\nwarn = 10\nrefuse = 20\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeBin := writeFakeZprint(t, t.TempDir(), "2500", false)
	env := envWith(os.Environ(), map[string]string{
		"PATH":            fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"ZN_KZONE_WARN":   "",
		"ZN_KZONE_REFUSE": "",
		"ZN_LIVE":         "off",
	})
	code, out, stderr := runCmd(t, fx, env, zn, "kzone", "--json")
	if code != 0 {
		t.Fatalf("zn kzone --json exit %d: %s %s", code, out, stderr)
	}
	st := decodeKzone(t, out)
	if st.Zone != "data.kalloc.1024" || !st.Available || st.Count != 2500 || st.Warn != 2000 || st.Refuse != 4000 || st.State != "warn" {
		t.Fatalf("unexpected origin/main TOML status: %+v", st)
	}
	// Ok state below warn.
	okBin := writeFakeZprint(t, t.TempDir(), "1500", false)
	code, out, _ = runCmd(t, fx, envWith(env, map[string]string{"PATH": okBin + string(os.PathListSeparator) + os.Getenv("PATH")}), zn, "kzone", "--json")
	st = decodeKzone(t, out)
	if code != 0 || !st.Available || st.Count != 1500 || st.State != "ok" {
		t.Fatalf("ok state failed: code=%d st=%+v", code, st)
	}
	// Env vars override TOML; non-numeric or zero env falls back to TOML.
	code, out, _ = runCmd(t, fx, envWith(env, map[string]string{"ZN_KZONE_WARN": "100", "ZN_KZONE_REFUSE": "2000"}), zn, "kzone", "--json")
	st = decodeKzone(t, out)
	if code != 0 || st.Warn != 100 || st.Refuse != 2000 || st.State != "refuse" {
		t.Fatalf("env override failed: code=%d st=%+v", code, st)
	}
	code, out, _ = runCmd(t, fx, envWith(env, map[string]string{"ZN_KZONE_WARN": "many", "ZN_KZONE_REFUSE": "0"}), zn, "kzone", "--json")
	st = decodeKzone(t, out)
	if code != 0 || st.Warn != 2000 || st.Refuse != 4000 || st.State != "warn" {
		t.Fatalf("bad env should fall back to TOML: code=%d st=%+v", code, st)
	}
	// Default levels when settings.toml has no [kzone].
	fxDef := initFixtureRepo(t, "")
	code, out, _ = runCmd(t, fxDef, env, zn, "kzone", "--json")
	st = decodeKzone(t, out)
	if code != 0 || st.Warn != 5000000 || st.Refuse != 10000000 || st.State != "ok" {
		t.Fatalf("default thresholds failed: code=%d st=%+v", code, st)
	}
	// Missing zprint (while keeping git on PATH) reports unavailable cleanly and keeps TOML levels with count 0.
	code, out, stderr = runCmd(t, fx, envWith(env, map[string]string{"PATH": binWithoutZprint(t)}), zn, "kzone", "--json")
	st = decodeKzone(t, out)
	if code != 0 || st.Available || st.Count != 0 || st.Warn != 2000 || st.Refuse != 4000 || st.State != "unavailable" {
		t.Fatalf("missing zprint failed: code=%d out=%s err=%s st=%+v", code, out, stderr, st)
	}
	// Missing zone row reports unavailable cleanly.
	omitBin := writeFakeZprint(t, t.TempDir(), "0", true)
	code, out, _ = runCmd(t, fx, envWith(env, map[string]string{"PATH": omitBin + string(os.PathListSeparator) + binWithoutZprint(t)}), zn, "kzone", "--json")
	st = decodeKzone(t, out)
	if code != 0 || st.Available || st.Count != 0 || st.State != "unavailable" {
		t.Fatalf("missing zone row failed: code=%d st=%+v", code, st)
	}
	// Malformed origin/main settings.toml fails closed to defaults and writes warning on stderr, never stdout.
	fxBad := initFixtureRepo(t, "[tracker]\nmode = \"in-repo\"\n\n[kzone]\nwarn = 9000\nrefuse = 1000\n")
	code, out, stderr = runCmd(t, fxBad, env, zn, "kzone", "--json")
	st = decodeKzone(t, out)
	if code != 0 || st.Warn != 5000000 || st.Refuse != 10000000 || !strings.Contains(stderr, "settings.toml") {
		t.Fatalf("malformed TOML should warn on stderr and fall back to defaults: code=%d out=%q err=%q st=%+v", code, out, stderr, st)
	}
}

func TestD0426AC2_CLIOutputAndGuard(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	zn := buildZn(t, root)
	fx := initFixtureRepo(t, "")
	baseEnv := envWith(os.Environ(), map[string]string{
		"ZN_KZONE_WARN":   "",
		"ZN_KZONE_REFUSE": "",
		"ZN_LIVE":         "off",
	})
	okBin := writeFakeZprint(t, t.TempDir(), "13203", false)
	envOk := envWith(baseEnv, map[string]string{"PATH": okBin + string(os.PathListSeparator) + os.Getenv("PATH")})
	code, out, stderr := runCmd(t, fx, envOk, zn, "kzone")
	if code != 0 || !strings.Contains(out, "data.kalloc.1024: 13203 (warn 5000000, refuse 10000000)") {
		t.Fatalf("default output mismatch: code=%d out=%q err=%q", code, out, stderr)
	}
	code, out, stderr = runCmd(t, fx, envOk, zn, "kzone", "--guard")
	if code != 0 || out != "" || stderr != "" {
		t.Fatalf("guard below warn must be silent exit 0: code=%d out=%q err=%q", code, out, stderr)
	}
	// Warn level prints warning to stderr and exits 0.
	warnBin := writeFakeZprint(t, t.TempDir(), "5000000", false)
	code, _, stderr = runCmd(t, fx, envWith(baseEnv, map[string]string{"PATH": warnBin + string(os.PathListSeparator) + os.Getenv("PATH")}), zn, "kzone", "--guard")
	if code != 0 || !strings.Contains(stderr, "a reboot is due") || !strings.Contains(stderr, "5000000") || !strings.Contains(stderr, "20764352") {
		t.Fatalf("guard warn mismatch: code=%d err=%q", code, stderr)
	}
	// Refuse level prints refusal to stderr and exits 1.
	refBin := writeFakeZprint(t, t.TempDir(), "10000000", false)
	code, _, stderr = runCmd(t, fx, envWith(baseEnv, map[string]string{"PATH": refBin + string(os.PathListSeparator) + os.Getenv("PATH")}), zn, "kzone", "--guard")
	if code != 1 || !strings.Contains(stderr, "not started") || !strings.Contains(stderr, "reboot") || !strings.Contains(stderr, "10000000") {
		t.Fatalf("guard refuse mismatch: code=%d err=%q", code, stderr)
	}
	// Missing zprint is silent exit 0.
	code, out, stderr = runCmd(t, fx, envWith(baseEnv, map[string]string{"PATH": binWithoutZprint(t)}), zn, "kzone", "--guard")
	if code != 0 || out != "" || stderr != "" {
		t.Fatalf("guard unavailable must be silent exit 0: code=%d out=%q err=%q", code, out, stderr)
	}
	// Non-z-nile git repo and outside any git repo must succeed (never exit 4 from outsideZNile).
	plainRepo := t.TempDir()
	if c, _, se := runCmd(t, plainRepo, gitEnv(), "git", "init", "-b", "main"); c != 0 {
		t.Fatalf("git init plainRepo: %s", se)
	}
	for label, dir := range map[string]string{"plain git repo": plainRepo, "outside repo": t.TempDir()} {
		code, out, stderr = runCmd(t, dir, envOk, zn, "kzone")
		if code != 0 || !strings.Contains(out, "data.kalloc.1024: 13203") {
			t.Fatalf("zn kzone %s failed: code=%d out=%q err=%q", label, code, out, stderr)
		}
	}
}

func TestD0426AC3_SpecRunnerGuard(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	zn := buildZn(t, root)
	runTextBytes := mustRead(t, filepath.Join(root, "z-nile", "tests", "run.luau"))
	runText := string(runTextBytes)
	outerAt := strings.Index(runText, `if process.env.ZN_MEASURED ~= "1" then`)
	guardAt := strings.Index(runText, `"kzone"`)
	execAt := strings.Index(runText, `"--time"`)
	if outerAt < 0 || guardAt < 0 || execAt < 0 || !(outerAt < guardAt && guardAt < execAt) {
		t.Fatalf("z-nile/tests/run.luau must call zn kzone --guard inside outer ZN_MEASURED block before zn run --time 3600 (outer=%d guard=%d exec=%d)", outerAt, guardAt, execAt)
	}
	if !strings.Contains(runText[outerAt:execAt], `"--guard"`) {
		t.Fatalf("z-nile/tests/run.luau outer block must pass --guard to zn kzone")
	}
	if _, err := exec.LookPath("lune"); err != nil {
		t.Fatalf("lune is required on PATH for AC3 runner behavioral verification: %v", err)
	}
	fx := t.TempDir()
	home := filepath.Join(fx, "z-nile")
	if err := os.MkdirAll(filepath.Join(home, "tests", "probe"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{
		{".luaurc", ".luaurc"},
		{"z-nile/.luaurc", "z-nile/.luaurc"},
		{"z-nile/projects.toml", "z-nile/projects.toml"},
		{"z-nile/lib/fence.sh", "z-nile/lib/fence.sh"},
		{"z-nile/tests/run.luau", "z-nile/tests/run.luau"},
	} {
		dst := filepath.Join(fx, filepath.FromSlash(pair[1]))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, mustRead(t, filepath.Join(root, filepath.FromSlash(pair[0]))), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(zn, filepath.Join(fx, "zn")); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cp", "-R", filepath.Join(root, "z-nile", "tests", "lib"), filepath.Join(home, "tests", "lib")).CombinedOutput(); err != nil {
		t.Fatalf("cp tests/lib: %v\n%s", err, out)
	}
	// Exercise refuse (exit 1, no suite), warn (stderr forwarded, exit 0, suite runs), and ok (silent exit 0, suite runs).
	cases := []struct {
		name       string
		script     string
		wantCode   int
		wantStderr string
		wantRan    bool
	}{
		{
			name:       "refuse",
			script:     "#!/bin/sh\nif [ \"$1\" = \"kzone\" ] && [ \"$2\" = \"--guard\" ]; then echo \"gate: not started: refused\" >&2; exit 1; fi\ntouch \"$MARKER\"\nexit 0\n",
			wantCode:   1,
			wantStderr: "not started",
			wantRan:    false,
		},
		{
			name:       "warn",
			script:     "#!/bin/sh\nif [ \"$1\" = \"kzone\" ] && [ \"$2\" = \"--guard\" ]; then echo \"gate: a reboot is due\" >&2; exit 0; fi\ntouch \"$MARKER\"\nexit 0\n",
			wantCode:   0,
			wantStderr: "a reboot is due",
			wantRan:    true,
		},
		{
			name:     "ok",
			script:   "#!/bin/sh\nif [ \"$1\" = \"kzone\" ] && [ \"$2\" = \"--guard\" ]; then exit 0; fi\ntouch \"$MARKER\"\nexit 0\n",
			wantCode: 0,
			wantRan:  true,
		},
	}
	for _, tc := range cases {
		marker := filepath.Join(fx, "ran-"+tc.name)
		fakeZn := filepath.Join(fx, "fake-zn-"+tc.name)
		if err := os.WriteFile(fakeZn, []byte(tc.script), 0o755); err != nil {
			t.Fatal(err)
		}
		env := envWith(os.Environ(), map[string]string{
			"ZN_MEASURED": "",
			"ZN_GO_BIN":   fakeZn,
			"MARKER":      marker,
		})
		code, _, stderr := runCmd(t, home, env, "lune", "run", "tests/run", "--", "tests/probe/none.spec.luau")
		if code != tc.wantCode || (tc.wantStderr != "" && !strings.Contains(stderr, tc.wantStderr)) {
			t.Fatalf("runner %s: code=%d (want %d) err=%q", tc.name, code, tc.wantCode, stderr)
		}
		_, statErr := os.Stat(marker)
		if tc.wantRan && statErr != nil {
			t.Fatalf("runner %s: expected suite to run, marker missing", tc.name)
		}
		if !tc.wantRan && statErr == nil {
			t.Fatalf("runner %s: suite ran despite kzone refusal", tc.name)
		}
	}
	// z-nile/check.sh keeps kzone_guard || exit 1 and z-nile/lib/kzone.sh honors [kzone] from origin/main:z-nile/settings.toml.
	checkText := string(mustRead(t, filepath.Join(root, "z-nile", "check.sh")))
	if !strings.Contains(checkText, "kzone_guard || exit 1") {
		t.Fatalf("z-nile/check.sh must keep kzone_guard || exit 1")
	}
	fxGate := initFixtureRepo(t, "[tracker]\nmode = \"in-repo\"\n\n[kzone]\nwarn = 100\nrefuse = 200\n")
	for _, rel := range []string{"z-nile/check.sh", "z-nile/lib/kzone.sh"} {
		dst := filepath.Join(fxGate, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, mustRead(t, filepath.Join(root, filepath.FromSlash(rel))), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	refBin := writeFakeZprint(t, t.TempDir(), "250", false)
	envGate := envWith(os.Environ(), map[string]string{
		"PATH":            refBin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"ZN_MEASURED":     "",
		"ZN_SCRATCH_DIR":  "",
		"ZN_GO_BIN":       zn,
		"ZN_KZONE_WARN":   "",
		"ZN_KZONE_REFUSE": "",
	})
	code, _, stderr := runCmd(t, fxGate, envGate, "bash", "z-nile/check.sh", "--static")
	if code != 1 || !strings.Contains(stderr, "not started") || !strings.Contains(stderr, "200") {
		t.Fatalf("check.sh must enforce [kzone] TOML refuse=200 via kzone.sh: code=%d err=%q", code, stderr)
	}
}

func TestD0426AC4_WorkerStopMessage(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	zn := buildZn(t, root)
	fx := initFixtureRepo(t, "")
	idir := filepath.Join(fx, ".trackers", "z-nile", "issues", "d0001")
	if err := os.MkdirAll(idir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := "---\nid: d0001\ntype: defect\ntitle: Stub stop\nslug: stub-stop\nraft: \ndepends_on: []\ntributary: gate\nemergent: false\ndesign: draft\nidea: unchallenged\ncreated: 2026-12-22\nstatus: new-alpha-beta-gamma\n---\n\n# d0001: Stub stop\n"
	if err := os.WriteFile(filepath.Join(idir, "d0001.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	ge := gitEnv()
	if c, _, se := runCmd(t, fx, ge, "git", "add", "."); c != 0 {
		t.Fatalf("git add: %s", se)
	}
	if c, _, se := runCmd(t, fx, ge, "git", "commit", "-m", "add d0001"); c != 0 {
		t.Fatalf("git commit: %s", se)
	}
	if c, _, se := runCmd(t, fx, ge, "git", "update-ref", "refs/remotes/origin/main", "HEAD"); c != 0 {
		t.Fatalf("git update-ref: %s", se)
	}
	fakeBin := writeFakeZprint(t, t.TempDir(), "5123456", false)
	env := envWith(os.Environ(), map[string]string{
		"PATH":            fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"ZN_KZONE_WARN":   "5000000",
		"ZN_KZONE_REFUSE": "10000000",
		"ZN_LIVE":         "off",
		"ZN_DISPATCH":     "",
	})
	code, out, stderr := runCmd(t, fx, env, zn, "work", "next", "d0001")
	if code != 0 || !strings.Contains(out, "is not landed yet:") {
		t.Fatalf("expected Stops message: code=%d out=%q err=%q", code, out, stderr)
	}
	if strings.Contains(out, "data.kalloc.1024") {
		t.Fatalf("zn work next stdout must stay pure (kzone line belongs on stderr): out=%q", out)
	}
	if !strings.Contains(stderr, "data.kalloc.1024: 5123456 (warn 5000000, refuse 10000000)") || !strings.Contains(stderr, "reboot") {
		t.Fatalf("Stops message stderr missing kzone line with warning: %q", stderr)
	}
	// Ok state (< warn) must STILL emit the kzone line on stderr with no reboot warning (Option 1 ruled 2026-12-24).
	okBin := writeFakeZprint(t, t.TempDir(), "13203", false)
	code, outOk, stderrOk := runCmd(t, fx, envWith(env, map[string]string{"PATH": okBin + string(os.PathListSeparator) + os.Getenv("PATH")}), zn, "work", "next", "d0001")
	if code != 0 || !strings.Contains(outOk, "is not landed yet:") {
		t.Fatalf("expected ok-state Stops message: code=%d out=%q err=%q", code, outOk, stderrOk)
	}
	if strings.Contains(outOk, "data.kalloc.1024") {
		t.Fatalf("ok-state zn work next stdout must stay pure: out=%q", outOk)
	}
	if !strings.Contains(stderrOk, "data.kalloc.1024: 13203 (warn 5000000, refuse 10000000)") || strings.Contains(strings.ToLower(stderrOk), "reboot") {
		t.Fatalf("ok-state Stops message stderr mismatch: %q", stderrOk)
	}
	// When zprint is unavailable (with git still on PATH), Stops message stays intact and omits kzone line on both stdout and stderr.
	code, outNoZ, stderrNoZ := runCmd(t, fx, envWith(env, map[string]string{"PATH": binWithoutZprint(t)}), zn, "work", "next", "d0001")
	if code != 0 || !strings.Contains(outNoZ, "is not landed yet:") || strings.Contains(outNoZ, "data.kalloc.1024") || strings.Contains(stderrNoZ, "data.kalloc.1024") {
		t.Fatalf("Stops message unavailable mismatch: code=%d out=%q err=%q", code, outNoZ, stderrNoZ)
	}
}

func TestD0426AC5_BoardAndLiveAppReadout(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	zn := buildZn(t, root)
	fx := initFixtureRepo(t, "")
	for _, rel := range []string{"z-nile/templates/board.html", "z-nile/vendor/marked.umd.js"} {
		dst := filepath.Join(fx, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, mustRead(t, filepath.Join(root, filepath.FromSlash(rel))), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fakeBin := writeFakeZprint(t, t.TempDir(), "222333", false)
	env := envWith(os.Environ(), map[string]string{
		"PATH":            fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"ZN_KZONE_WARN":   "5000000",
		"ZN_KZONE_REFUSE": "10000000",
		"ZN_LIVE":         "off",
	})
	outPage := filepath.Join(fx, ".cache", "board.html")
	code, _, stderr := runCmd(t, fx, env, zn, "board", "-O", "--out", outPage)
	if code != 0 {
		t.Fatalf("zn board failed: code=%d err=%q", code, stderr)
	}
	html := string(mustRead(t, outPage))
	if !strings.Contains(html, `"zone":"data.kalloc.1024"`) || !strings.Contains(html, `"count":222333`) || !strings.Contains(html, `"warn":5000000`) || !strings.Contains(html, `"refuse":10000000`) {
		t.Fatalf("static board JSON missing kzone readout")
	}
	if !strings.Contains(html, `id="kzone-badge"`) {
		t.Fatalf("static board template missing #kzone-badge element")
	}
	// Static board omits kzone when zprint is unavailable.
	outPageNoZ := filepath.Join(fx, ".cache", "board-noz.html")
	code, _, stderr = runCmd(t, fx, envWith(env, map[string]string{"PATH": binWithoutZprint(t)}), zn, "board", "-O", "--out", outPageNoZ)
	if code != 0 {
		t.Fatalf("zn board without zprint failed: code=%d err=%q", code, stderr)
	}
	if strings.Contains(string(mustRead(t, outPageNoZ)), `"kzone":`) {
		t.Fatalf("static board JSON must omit kzone when zprint is unavailable")
	}
	// Black-box HTTP GET /api/state check against a short-lived `znlive serve` daemon built directly from ./cmd/znlive
	// (bypasses runLiveLauncher so execution worktrees always test their own web.go + livecmd/appd.go and never write
	// to <mainCheckout>/.cache/bin/znlive).
	znlive := buildZnLive(t, root)
	fetchLiveState := func(label string, pathEnv string) []byte {
		t.Helper()
		stateDir := t.TempDir()
		sockDir, err := os.MkdirTemp("", "znk-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(sockDir) })
		serveEnv := envWith(os.Environ(), map[string]string{
			"PATH":            pathEnv,
			"ZN_KZONE_WARN":   "5000000",
			"ZN_KZONE_REFUSE": "10000000",
			"ZN_LIVE":         "on",
			"ZN_LIVE_ROOT":    "",
			"ZN_LIVE_DIR":     "",
			"ZN_LIVE_BIN":     "",
		})
		cmd := exec.Command(znlive, "serve",
			"--dir", stateDir,
			"--sock-dir", sockDir,
			"--http",
			"--port", "0",
			"--page", filepath.Join(root, "z-nile", "app", "index.html"),
			"--idle-exit", "30s",
		)
		cmd.Env = serveEnv
		var logBuf bytes.Buffer
		cmd.Stdout = &logBuf
		cmd.Stderr = &logBuf
		if err := cmd.Start(); err != nil {
			t.Fatalf("%s: start znlive serve: %v", label, err)
		}
		t.Cleanup(func() {
			sd := exec.Command(znlive, "shutdown", "--dir", stateDir)
			sd.Env = serveEnv
			_ = sd.Run()
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
		httpFile := filepath.Join(stateDir, "http")
		deadline := time.Now().Add(8 * time.Second)
		var addr string
		for time.Now().Before(deadline) {
			if b, err := os.ReadFile(httpFile); err == nil {
				if s := strings.TrimSpace(string(b)); s != "" {
					addr = s
					break
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		if addr == "" {
			t.Fatalf("%s: znlive serve did not write %s: %s", label, httpFile, logBuf.String())
		}
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://" + addr + "/api/state")
		if err != nil {
			t.Fatalf("%s: GET /api/state: %v (log: %s)", label, err, logBuf.String())
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("%s: read /api/state body: %v", label, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: GET /api/state status %d: %s", label, resp.StatusCode, string(body))
		}
		return body
	}
	stateBody := fetchLiveState("fake zprint", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var liveState struct {
		Kzone *kzoneJSON `json:"kzone"`
	}
	if err := json.Unmarshal(stateBody, &liveState); err != nil {
		t.Fatalf("parse /api/state JSON %q: %v", string(stateBody), err)
	}
	if liveState.Kzone == nil || liveState.Kzone.Zone != "data.kalloc.1024" || !liveState.Kzone.Available || liveState.Kzone.Count != 222333 || liveState.Kzone.Warn != 5000000 || liveState.Kzone.Refuse != 10000000 || liveState.Kzone.State != "ok" {
		t.Fatalf("/api/state kzone mismatch: body=%s", string(stateBody))
	}
	stateNoZ := fetchLiveState("without zprint", binWithoutZprint(t))
	var liveStateNoZ map[string]json.RawMessage
	if err := json.Unmarshal(stateNoZ, &liveStateNoZ); err != nil {
		t.Fatalf("parse /api/state (no zprint) JSON %q: %v", string(stateNoZ), err)
	}
	if _, exists := liveStateNoZ["kzone"]; exists {
		t.Fatalf("/api/state must omit kzone when zprint is unavailable: %s", string(stateNoZ))
	}
	// Live app assets: verify real hex hue/sat purple-freedom on .kzone-badge rules, plus live.js behavior via node.
	idx := string(mustRead(t, filepath.Join(root, "z-nile", "app", "index.html")))
	assertNoPurpleInCSS(t, "board.html", html)
	assertNoPurpleInCSS(t, "index.html", idx)
	if !strings.Contains(idx, ".kzone-badge") {
		t.Fatalf("z-nile/app/index.html missing .kzone-badge CSS rules")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatalf("node is required on PATH for AC5 live app behavioral check: %v", err)
	}
	nodeScript := `
import assert from "node:assert/strict";
import { loadPage } from ` + strconv.Quote(filepath.Join(root, "z-nile", "tests", "tooling", "app-page-harness.js")) + `;
const f = loadPage({ protocol: "file:", live: true });
assert.equal(f.all("#kzone-badge").length, 0, "file:// must not mount #kzone-badge inside #top");
const h = loadPage({
  protocol: "http:",
  hash: "#/god",
  live: true,
  facts: {
    "/api/state": { seq: 1, now: 1700000000, workers: [], claims: [], kzone: { zone: "data.kalloc.1024", available: true, count: 222333, warn: 5000000, refuse: 10000000, state: "ok" } },
    "/api/units": { state: "ok", facts: { version: 1, at: 1700000000, commit: "a", sig: "s0", withdrawn_cut: 0, dropped: 0, units: [] } },
    "/api/themes": { state: "ok", facts: { version: 1, at: 1700000000, live: true, approvalsScope: "", commit: "a", dropped: 0, themes: [] } },
    "/api/approvals": { state: "ok", facts: { version: 2, at: 1700000000, run: "", scope: "", themes: [] } },
  },
});
await h.flush();
const b = h.elOf("#kzone-badge");
assert.ok(b, "http: mounts #kzone-badge when kzone is available");
const txt = b.textContent;
assert.ok(txt.includes("222,333") && txt.includes("5,000,000") && txt.includes("10,000,000"), "badge text missing numbers: " + txt);
h.run("renderTop()");
const after = h.elOf("#kzone-badge");
assert.ok(after && after.textContent.includes("222,333"), "#kzone-badge must survive renderTop()");
const u = loadPage({
  protocol: "http:",
  hash: "#/god",
  live: true,
  facts: {
    "/api/state": { seq: 1, now: 1700000000, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: 1700000000, commit: "a", sig: "s0", withdrawn_cut: 0, dropped: 0, units: [] } },
    "/api/themes": { state: "ok", facts: { version: 1, at: 1700000000, live: true, approvalsScope: "", commit: "a", dropped: 0, themes: [] } },
    "/api/approvals": { state: "ok", facts: { version: 2, at: 1700000000, run: "", scope: "", themes: [] } },
  },
});
await u.flush();
assert.equal(u.all("#kzone-badge").length, 0, "http: hides/omits #kzone-badge when kzone is absent");
`
	nodeTest := filepath.Join(t.TempDir(), "kzone_live.mjs")
	if err := os.WriteFile(nodeTest, []byte(nodeScript), 0o644); err != nil {
		t.Fatal(err)
	}
	nodeEnv := envWith(os.Environ(), map[string]string{"ZN_APP_DIR": filepath.Join(root, "z-nile", "app")})
	code, out, stderr := runCmd(t, root, nodeEnv, "node", nodeTest)
	if code != 0 {
		t.Fatalf("live app kzone node check failed: code=%d out=%s err=%s", code, out, stderr)
	}
	// Verify no /api/kzone route was added.
	approvalsText := string(mustRead(t, filepath.Join(root, "z-nile", "go", "internal", "web", "approvals.go")))
	if strings.Contains(approvalsText, "/api/kzone") {
		t.Fatalf("web/approvals.go must not add a /api/kzone route; kzone rides on /api/state")
	}
}

func TestD0426AC6_LeakCheckScript(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	script := filepath.Join(root, "z-nile", "scripts", "kzone-leak-check.sh")
	if info, err := os.Stat(script); err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("missing or non-executable %s: %v", script, err)
	}
	// Verify script defaults (wait=300, limit=1000) via structured assignment match.
	raw := string(mustRead(t, script))
	if !regexp.MustCompile(`KZONE_WAIT_SECONDS:-300\}`).MatchString(raw) || !regexp.MustCompile(`KZONE_LIMIT:-1000\}`).MatchString(raw) {
		t.Fatalf("leak check script must default KZONE_WAIT_SECONDS to 300 and KZONE_LIMIT to 1000")
	}
	tmp := t.TempDir()
	stateFile := filepath.Join(tmp, "count")
	fakeBin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	zprint := "#!/bin/sh\nc=$(cat \"" + stateFile + "\")\necho \"zone name elem cur max cur max cur alloc alloc\"\necho \"data.kalloc.1024 1024 0K 0K 0 0 $c 0K 0\"\n"
	if err := os.WriteFile(filepath.Join(fakeBin, "zprint"), []byte(zprint), 0o755); err != nil {
		t.Fatal(err)
	}
	runsFile := filepath.Join(tmp, "runs")
	makeGate := func(name string, step int, failOn int) string {
		p := filepath.Join(tmp, name)
		body := "#!/bin/sh\necho run >> \"" + runsFile + "\"\nn=$(wc -l < \"" + runsFile + "\" | tr -d ' ')\n"
		if failOn > 0 {
			body += "if [ \"$n\" -eq " + strconv.Itoa(failOn) + " ]; then exit 2; fi\n"
		}
		body += "c=$(cat \"" + stateFile + "\")\necho $((c + " + strconv.Itoa(step) + ")) > \"" + stateFile + "\"\n"
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	baseEnv := envWith(os.Environ(), map[string]string{
		"PATH":               fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"KZONE_WAIT_SECONDS": "0",
		"KZONE_LIMIT":        "1000",
	})
	// Exact pass boundary: 1000 + 300 + 300 + 400 -> simplify with step 333 + wait or 1000 via custom limit 900 (3*300 == 900).
	os.WriteFile(stateFile, []byte("1000\n"), 0o644)
	os.WriteFile(runsFile, nil, 0o644)
	passGate := makeGate("pass-gate.sh", 300, 0)
	// Multi-word KZONE_GATE_CMD verifies proper word splitting/invocation (not quoted as one filename).
	code, out, stderr := runCmd(t, root, envWith(baseEnv, map[string]string{
		"KZONE_GATE_CMD": "sh " + passGate + " --arg",
		"KZONE_LIMIT":    "900",
	}), "bash", script)
	if code != 0 {
		t.Fatalf("leak check exact-limit pass exited %d: out=%q err=%q", code, out, stderr)
	}
	if runs, _ := os.ReadFile(runsFile); len(strings.Split(strings.TrimSpace(string(runs)), "\n")) != 3 {
		t.Fatalf("expected 3 gate runs, got %q", string(runs))
	}
	if !strings.Contains(out, "1000") || !strings.Contains(out, "1900") || !strings.Contains(out, "900") || !strings.Contains(out, "limit 900") {
		t.Fatalf("leak check output missing readings/diff/limit: %q", out)
	}
	// Exact fail boundary: diff == 901 > limit 900 exits non-zero.
	os.WriteFile(stateFile, []byte("1000\n"), 0o644)
	os.WriteFile(runsFile, nil, 0o644)
	overGate := makeGate("over-gate.sh", 300, 0)
	// Make run 3 add 301 by writing a tiny helper.
	overBody := "#!/bin/sh\necho run >> \"" + runsFile + "\"\nn=$(wc -l < \"" + runsFile + "\" | tr -d ' ')\nc=$(cat \"" + stateFile + "\")\nif [ \"$n\" -eq 3 ]; then echo $((c + 301)) > \"" + stateFile + "\"; else echo $((c + 300)) > \"" + stateFile + "\"; fi\n"
	os.WriteFile(overGate, []byte(overBody), 0o755)
	code, out, _ = runCmd(t, root, envWith(baseEnv, map[string]string{
		"KZONE_GATE_CMD": overGate,
		"KZONE_LIMIT":    "900",
	}), "bash", script)
	if code == 0 || !strings.Contains(out, "1901") || !strings.Contains(out, "901") || !strings.Contains(out, "limit 900") {
		t.Fatalf("expected leak check failure at limit+1: code=%d out=%q", code, out)
	}
	// Gate failure on run 2 fails non-zero.
	os.WriteFile(stateFile, []byte("1000\n"), 0o644)
	os.WriteFile(runsFile, nil, 0o644)
	failRun2 := makeGate("fail-run2.sh", 0, 2)
	code, _, _ = runCmd(t, root, envWith(baseEnv, map[string]string{"KZONE_GATE_CMD": failRun2}), "bash", script)
	if code == 0 {
		t.Fatalf("expected non-zero exit when gate run 2 fails")
	}
	// Unreadable zprint (missing binary and missing zone row) exits non-zero.
	code, _, _ = runCmd(t, root, envWith(baseEnv, map[string]string{"PATH": binWithoutZprint(t), "KZONE_GATE_CMD": passGate}), "bash", script)
	if code == 0 {
		t.Fatalf("expected non-zero exit when zprint is missing")
	}
	omitBin := writeFakeZprint(t, t.TempDir(), "0", true)
	code, _, _ = runCmd(t, root, envWith(baseEnv, map[string]string{"PATH": omitBin + string(os.PathListSeparator) + binWithoutZprint(t), "KZONE_GATE_CMD": passGate}), "bash", script)
	if code == 0 {
		t.Fatalf("expected non-zero exit when data.kalloc.1024 row is missing")
	}
}

func TestD0426AC7_SkillGuidanceAndNoLuauAcceptance(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, rel := range []string{"z-nile/skills/zz-execute/SKILL.md", "z-nile/skills/zz-review/SKILL.md"} {
		text := strings.ToLower(string(mustRead(t, filepath.Join(root, filepath.FromSlash(rel)))))
		for _, want := range []string{"one gate at a time", "data.kalloc.1024", "d0426"} {
			if !strings.Contains(text, want) {
				t.Fatalf("%s missing %q", rel, want)
			}
		}
	}
	accDirs := []string{
		filepath.Join(root, "z-nile", "tests", "acceptance", "d0426"),
		filepath.Join(root, ".trackers", "z-nile", "issues", "d0426", "acceptance"),
		filepath.Join(root, ".cache", "plumbing", "d0426", ".trackers", "z-nile", "issues", "d0426", "acceptance"),
	}
	for _, dir := range accDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".luau") {
				t.Fatalf("forbidden .luau file in d0426 acceptance dir %s: %s", dir, e.Name())
			}
		}
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}
