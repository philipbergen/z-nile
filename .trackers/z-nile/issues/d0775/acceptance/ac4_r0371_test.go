package d0775_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const r0371SpecSHA256 = "046b8dcca37aadb2c5f76f2c5968b9fd8ca047778c54b8342a76aeb2e3b67ff5"

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("D0775_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate z-nile/projects.toml above %s", dir)
		}
		dir = parent
	}
}

func TestD0775AC4_R0371PromotedAndAuditsClean(t *testing.T) {
	t.Parallel()
	top := repoTop(t)

	oldAcc := filepath.Join(top, ".trackers", "z-nile", "rafts", "done", "R0371", "acceptance")
	if ents, err := os.ReadDir(oldAcc); err == nil && len(ents) > 0 {
		t.Fatalf("R0371 acceptance/ still has %d unpromoted entries under %s", len(ents), oldAcc)
	} else if err != nil && !os.IsNotExist(err) {
		t.Fatalf("stat %s: %v", oldAcc, err)
	}

	promotedSpec := filepath.Join(top, "z-nile", "tests", "acceptance", "R0371", "rc1-cluster-approval.spec.luau")
	raw, err := os.ReadFile(promotedSpec)
	if err != nil {
		t.Fatalf("missing promoted R0371 spec at %s: %v", promotedSpec, err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != r0371SpecSHA256 {
		t.Fatalf("promoted R0371 spec sha256 = %s, want %s", got, r0371SpecSHA256)
	}

	watchPath := filepath.Join(top, "z-nile", "tests", "acceptance", "R0371", "watch.txt")
	watchRaw, err := os.ReadFile(watchPath)
	if err != nil || strings.TrimSpace(string(watchRaw)) == "" {
		t.Fatalf("missing or empty %s: err=%v", watchPath, err)
	}

	binDir := t.TempDir()
	znBin := filepath.Join(binDir, "zn")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", znBin, "./cmd/zn")
	build.Dir = filepath.Join(top, "z-nile", "go")
	build.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}

	runZN := func(args ...string) (int, string) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, znBin, args...)
		cmd.Dir = top
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off", "ZN_LIVE=off")
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		err := cmd.Run()
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return ee.ExitCode(), out.String()
			}
			return 1, fmt.Sprintf("%v\n%s", err, out.String())
		}
		return 0, out.String()
	}

	if code, out := runZN("watch-check"); code != 0 {
		t.Fatalf("zn watch-check failed (exit %d):\n%s", code, out)
	}

	auditCode, auditOut := runZN("audit")
	if (auditCode != 0 && auditCode != 1) || !strings.Contains(auditOut, "audit: ") {
		t.Fatalf("zn audit did not complete cleanly (exit %d):\n%s", auditCode, auditOut)
	}
	for _, line := range strings.Split(auditOut, "\n") {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "error ") && strings.Contains(line, "R0371") {
			t.Fatalf("zn audit still reports an error for R0371:\n%s", line)
		}
	}
}
