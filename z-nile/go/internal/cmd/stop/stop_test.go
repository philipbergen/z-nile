package stop

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestStopUsageAndInvalidID(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: t.TempDir(), Stdout: &out, Stderr: &errBuf}
	if code := Run(context.Background(), env, nil); code == 0 {
		t.Fatal("expected usage failure with no args")
	}
	errBuf.Reset()
	if code := Run(context.Background(), env, []string{"not-an-id"}); code == 0 {
		t.Fatal("expected refusal for invalid id")
	}
	if !strings.Contains(errBuf.String(), "neither a raft nor an issue") {
		t.Fatalf("unexpected stderr: %q", errBuf.String())
	}
}
