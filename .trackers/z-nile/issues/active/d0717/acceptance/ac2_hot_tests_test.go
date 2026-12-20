package d0717_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestD0717AC2_HotTestsIgnoreInheritedLiveEnv(t *testing.T) {
	top := os.Getenv("D0717_TOP")
	if top == "" {
		t.Fatal("D0717_TOP must be set to the repository root")
	}
	goDir := filepath.Join(top, "z-nile", "go")

	tmp := t.TempDir()
	decoyLive := filepath.Join(tmp, "decoy-live")
	decoyRoot := filepath.Join(tmp, "decoy-root")

	env := make([]string, 0, len(os.Environ())+4)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if k == "ZN_LIVE" || k == "ZN_LIVE_DIR" || k == "ZN_LIVE_ROOT" || k == "GOTELEMETRY" {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"GOTELEMETRY=off",
		"ZN_LIVE=off",
		"ZN_LIVE_DIR="+decoyLive,
		"ZN_LIVE_ROOT="+decoyRoot,
	)

	cases := []struct {
		pkg  string
		name string
	}{
		{"./internal/cmd/query", "TestHotListFallsBackInCleanDivergedLinkedWorktree"},
		{"./internal/cmd/work", "TestCollectHotParityWithCollect"},
	}

	for _, tc := range cases {
		cmd := exec.Command("go", "test", "-count=1", "-v", "-timeout", "120s", "-run", "^"+tc.name+"$", tc.pkg)
		cmd.Dir = goDir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		text := string(out)
		if err != nil {
			t.Errorf("%s %s failed under decoy ZN_LIVE_DIR/ZN_LIVE_ROOT: %v\n%s", tc.pkg, tc.name, err, text)
			continue
		}
		if !strings.Contains(text, "--- PASS: "+tc.name) || strings.Contains(text, "--- SKIP: "+tc.name) || strings.Contains(text, "--- FAIL:") {
			t.Errorf("%s %s did not pass cleanly under decoy ZN_LIVE_DIR/ZN_LIVE_ROOT:\n%s", tc.pkg, tc.name, text)
		}
	}
}
