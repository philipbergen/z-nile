package f0420_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fakeLiveBinary writes a minimal bash fake znlive that logs every call to logPath.
func fakeLiveBinary(t *testing.T, dir, logPath, claimsJSON string) string {
	t.Helper()
	bin := filepath.Join(dir, "fake-znlive")
	if claimsJSON == "" {
		claimsJSON = "[]"
	}
	script := fmt.Sprintf(`#!/usr/bin/env bash
echo "$*" >> %q
case "$1" in
  register)
    if [[ "$*" == *"--account bad!"* ]]; then
      echo '{"ok":false,"refused":"usage","why":"bad account","seq":1}'
      exit 2
    fi
    echo '{"ok":true,"worker":"claude-4121@host","seq":1}'
    ;;
  beat) echo '{"ok":true,"seq":2}' ;;
  workers) echo '{"ok":true,"workers":[{"id":"claude-4121@host","cli":"claude","state":"working"}],"seq":3}' ;;
  claims) echo '{"ok":true,"claims":%s,"seq":3}' ;;
  status) echo '{"ok":true,"workers":[{"id":"claude-4121@host","cli":"claude","state":"working"}],"claims":%s,"seq":3}' ;;
  claim) echo '{"ok":true,"seq":4}' ;;
  release) echo '{"ok":true,"seq":5}' ;;
  *) echo '{"ok":true,"seq":6}' ;;
esac
`, logPath, claimsJSON, claimsJSON)
	writeFile(t, bin, script, 0o755)
	return bin
}

func TestAC40_WorkerRegistersOnceWithIdentityAndAccount(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Draft work", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.commitAll(t, "seed ac40")
	logPath := filepath.Join(f.root, "ac40.log")
	fakeBin := fakeLiveBinary(t, f.root, logPath, "")
	env := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+fakeBin, "ZN_CLI=claude", "ZN_WORKER_PID=4121", "ZN_ACCOUNT=work-1")

	mustRun(t, f.main, env, f.zn, "work", "next")
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read fake live log: %v", err)
	}
	logged := string(raw)
	for _, want := range []string{"register", "--cli claude", "--pid 4121", "--account work-1"} {
		if !strings.Contains(logged, want) {
			t.Fatalf("expected register call to contain %q, got:\n%s", want, logged)
		}
	}
}

func TestAC41_WorkNextBeatsAndClaimsAction(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Draft work", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.commitAll(t, "seed ac41")
	logPath := filepath.Join(f.root, "ac41.log")
	fakeBin := fakeLiveBinary(t, f.root, logPath, "")
	env := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+fakeBin, "ZN_CLI=claude", "ZN_WORKER_PID=4121")

	res := mustRun(t, f.main, env, f.zn, "work", "next")
	if !strings.Contains(res.stdout, "f0010: draft") {
		t.Fatalf("expected f0010: draft, got:\n%s", res.stdout)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read fake live log: %v", err)
	}
	logged := string(raw)
	if !strings.Contains(logged, "beat --worker claude-4121@host") {
		t.Fatalf("expected beat call in log, got:\n%s", logged)
	}
	if !strings.Contains(logged, "claim --worker claude-4121@host --unit f0010 --activity draft") {
		t.Fatalf("expected claim for f0010 draft in log, got:\n%s", logged)
	}
}

func TestAC42_TwoWorkersDoNotDoubleClaimHeldUnit(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Held work", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.addIssue(t, "f0020", "feature", "Free work", "", "", "pipeline", "- `b.txt`", "new-d-e-f", "draft", "normal")
	f.commitAll(t, "seed ac42")
	logPath := filepath.Join(f.root, "ac42.log")
	heldFlag := filepath.Join(f.root, "ac42-held")
	writeFile(t, heldFlag, "1\n", 0o644)
	fakeBin := filepath.Join(f.root, "fake-znlive-ac42")
	script := fmt.Sprintf(`#!/usr/bin/env bash
echo "$*" >> %q
case "$1" in
  register) echo '{"ok":true,"worker":"claude-4121@host","seq":1}' ;;
  beat) echo '{"ok":true,"seq":2}' ;;
  workers) echo '{"ok":true,"workers":[{"id":"other-999@host","cli":"claude","state":"working"},{"id":"claude-4121@host","cli":"claude","state":"idle"}],"seq":3}' ;;
  claims)
    if [[ -f %q ]]; then
      echo '{"ok":true,"claims":[{"unit":"f0010","activity":"draft","worker":"other-999@host"}],"seq":3}'
    else
      echo '{"ok":true,"claims":[],"seq":4}'
    fi
    ;;
  status)
    if [[ -f %q ]]; then
      echo '{"ok":true,"workers":[{"id":"other-999@host","cli":"claude","state":"working"}],"claims":[{"unit":"f0010","activity":"draft","worker":"other-999@host"}],"seq":3}'
    else
      echo '{"ok":true,"workers":[],"claims":[],"seq":4}'
    fi
    ;;
  claim) echo '{"ok":true,"seq":5}' ;;
  release) echo '{"ok":true,"seq":6}' ;;
  *) echo '{"ok":true,"seq":7}' ;;
esac
`, logPath, heldFlag, heldFlag)
	writeFile(t, fakeBin, script, 0o755)
	env := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+fakeBin, "ZN_CLI=claude", "ZN_WORKER_PID=4121")

	// 1. Named held unit answers wait naming the holder.
	held := mustRun(t, f.main, env, f.zn, "work", "next", "f0010")
	if !strings.Contains(held.stdout, "wait") || !strings.Contains(held.stdout, "other-999@host") {
		t.Fatalf("expected wait naming holder other-999@host, got:\n%s", held.stdout)
	}
	// 2. Unnamed pick skips held f0010 and picks unheld f0020.
	other := mustRun(t, f.main, env, f.zn, "work", "next")
	if !strings.Contains(other.stdout, "f0020: draft") {
		t.Fatalf("expected unnamed pick to skip held f0010 and pick f0020, got:\n%s", other.stdout)
	}
	// 3. After f0010 is released, the second worker takes f0010.
	if err := os.Remove(heldFlag); err != nil {
		t.Fatalf("remove held flag: %v", err)
	}
	taken := mustRun(t, f.main, env, f.zn, "work", "next")
	if !strings.Contains(taken.stdout, "f0010: draft") {
		t.Fatalf("expected second worker to take f0010 after release, got:\n%s", taken.stdout)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read fake live log: %v", err)
	}
	if !strings.Contains(string(raw), "claim --worker claude-4121@host --unit f0010 --activity draft") {
		t.Fatalf("expected claim for f0010 after release, got:\n%s", string(raw))
	}
}

func TestAC43_ClaimEndsOnNextActionAndStop(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Draft one", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.commitAll(t, "seed ac43")
	logPath := filepath.Join(f.root, "ac43.log")
	claims := `[{"unit":"f0009","activity":"draft","worker":"claude-4121@host"}]`
	fakeBin := fakeLiveBinary(t, f.root, logPath, claims)
	env := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+fakeBin, "ZN_CLI=claude", "ZN_WORKER_PID=4121")

	mustRun(t, f.main, env, f.zn, "work", "next")
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read fake live log: %v", err)
	}
	if !strings.Contains(string(raw), "release --worker claude-4121@host") {
		t.Fatalf("expected previous claim release before new claim, got:\n%s", string(raw))
	}
}

func TestAC44_LayerOffAbsentOrRefusingMatchesPlain(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Draft work", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.commitAll(t, "seed ac44")

	envOff := fixtureEnv(os.Environ(), "ZN_LIVE=off", "ZN_CLI=claude", "ZN_WORKER_PID=4121")
	off := runCmd(t, f.main, envOff, f.zn, "work", "next")

	missing := filepath.Join(f.root, "no-such-znlive")
	envMissing := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+missing, "ZN_CLI=claude", "ZN_WORKER_PID=4121")
	miss := runCmd(t, f.main, envMissing, f.zn, "work", "next")

	logPath := filepath.Join(f.root, "ac44-refuse.log")
	refusing := filepath.Join(f.root, "refuse-znlive")
	writeFile(t, refusing, fmt.Sprintf("#!/usr/bin/env bash\necho \"$*\" >> %q\nexit 1\n", logPath), 0o755)
	envRefuse := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+refusing, "ZN_CLI=claude", "ZN_WORKER_PID=4121")
	ref := runCmd(t, f.main, envRefuse, f.zn, "work", "next")

	if off.code != miss.code || off.stdout != miss.stdout || off.stderr != miss.stderr {
		t.Fatalf("off vs missing mismatch:\noff=%+v\nmiss=%+v", off, miss)
	}
	if off.code != ref.code || off.stdout != ref.stdout || off.stderr != ref.stderr {
		t.Fatalf("off vs refusing mismatch:\noff=%+v\nref=%+v", off, ref)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read refusing log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected refusing layer to be called once, got %d:\n%s", len(lines), string(raw))
	}
}

func TestAC45_UnsafeAccountNotSent(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Draft work", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.commitAll(t, "seed ac45")
	logPath := filepath.Join(f.root, "ac45.log")
	fakeBin := fakeLiveBinary(t, f.root, logPath, "")
	env := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+fakeBin, "ZN_CLI=claude", "ZN_WORKER_PID=4121", "ZN_ACCOUNT=bad!acct@evil")

	mustRun(t, f.main, env, f.zn, "work", "next")
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read fake live log: %v", err)
	}
	if strings.Contains(string(raw), "--account") {
		t.Fatalf("expected unsafe ZN_ACCOUNT to be omitted, got:\n%s", string(raw))
	}

	// Default-state-folder refusal: under ZN_BOUNDED_DEADLINE with ZN_LIVE_DIR unset, znlive refuses to register or create .cache/live.
	znlive := os.Getenv("F0420_ZNLIVE")
	if znlive == "" {
		t.Fatal("F0420_ZNLIVE must point to the znlive binary under test")
	}
	envDefault := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+znlive, "ZN_LIVE_ROOT="+f.main, "ZN_CLI=claude", "ZN_WORKER_PID=4121", "ZN_BOUNDED_DEADLINE=9999999999")
	mustRun(t, f.main, envDefault, f.zn, "work", "next")
	if _, err := os.Stat(filepath.Join(f.main, ".cache", "live")); err == nil {
		t.Fatalf("expected no default .cache/live state folder to be created inside bounded check run")
	}
}

func TestAC46_WorkerLiveReadsNoCredentials(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	var srcPath string
	for dir := wd; ; dir = filepath.Dir(dir) {
		cand := filepath.Join(dir, "z-nile", "go", "internal", "cmd", "work", "workerlive.go")
		if _, serr := os.Stat(cand); serr == nil {
			srcPath = cand
			break
		}
		if dir == filepath.Dir(dir) {
			t.Fatal("could not locate z-nile/go/internal/cmd/work/workerlive.go")
		}
	}
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("read workerlive.go: %v", err)
	}
	text := string(raw)
	for _, banned := range []string{"os.ReadFile", "os.Open", "os.Getenv", "OPENAI_", "ANTHROPIC_", "GH_TOKEN", "GITHUB_TOKEN", ".credentials", "keychain"} {
		if strings.Contains(text, banned) {
			t.Fatalf("workerlive.go contains disallowed token %q", banned)
		}
	}
	envLookupRe := regexp.MustCompile(`EnvLookup\([^,]+,\s*"([^"]+)"\)`)
	allowed := map[string]bool{
		"ZN_CLI": true, "ZN_ACCOUNT": true, "ZN_WORKER_PID": true, "ZN_DISPATCH": true, "ZN_LIVE_NO_START": true,
	}
	for _, m := range envLookupRe.FindAllStringSubmatch(text, -1) {
		if !allowed[m[1]] {
			t.Fatalf("workerlive.go reads unexpected env var %q", m[1])
		}
	}
}
