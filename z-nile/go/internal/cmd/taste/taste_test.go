package taste

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestParseArgs(t *testing.T) {
	t.Parallel()
	if got, err := parseArgs([]string{"mine"}); err != nil || got != 30 {
		t.Fatalf("mine: got=%d err=%v", got, err)
	}
	if got, err := parseArgs([]string{"mine", "--last", "5"}); err != nil || got != 5 {
		t.Fatalf("mine --last 5: got=%d err=%v", got, err)
	}
	if got, err := parseArgs([]string{"mine", "--last=12"}); err != nil || got != 12 {
		t.Fatalf("mine --last=12: got=%d err=%v", got, err)
	}
	for _, bad := range [][]string{
		{},
		{"other"},
		{"mine", "extra"},
		{"mine", "--bogus"},
		{"mine", "--last"},
		{"mine", "--last", "0"},
		{"mine", "--last", "-1"},
		{"mine", "--last", "abc"},
		{"mine", "--last", "1", "--last", "2"},
	} {
		if _, err := parseArgs(bad); err == nil {
			t.Errorf("parseArgs(%v) succeeded, want error", bad)
		}
	}
}

func TestRunBadArgsPrintsUsage(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: t.TempDir(), Stdout: &out, Stderr: &errBuf}
	if code := Run(context.Background(), env, []string{"bogus"}); code == 0 {
		t.Fatal("expected non-zero exit")
	}
	if out.Len() != 0 {
		t.Fatalf("expected empty stdout, got %q", out.String())
	}
	if !strings.Contains(errBuf.String(), usage) {
		t.Fatalf("stderr %q missing usage %q", errBuf.String(), usage)
	}
}
