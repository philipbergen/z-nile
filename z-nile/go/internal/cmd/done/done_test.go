package done

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestDoneRefusesListModeAndMissingUsage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var out, errBuf bytes.Buffer
	code := Run(ctx, guardutil.Env{
		RepoRoot: t.TempDir(),
		Environ:  []string{"AC_LIST=1"},
		Stdout:   &out,
		Stderr:   &errBuf,
	}, []string{"R0001"})
	if code != 1 || !strings.Contains(errBuf.String(), "AC_LIST is set") {
		t.Fatalf("expected AC_LIST refusal, got code=%d err=%q", code, errBuf.String())
	}

	errBuf.Reset()
	code = Run(ctx, guardutil.Env{
		RepoRoot: t.TempDir(),
		Environ:  []string{"ZN_LIVE=off"},
		Stdout:   &out,
		Stderr:   &errBuf,
	}, nil)
	if code != 1 || !strings.Contains(errBuf.String(), "usage: done <R-id>") {
		t.Fatalf("expected usage refusal, got code=%d err=%q", code, errBuf.String())
	}
}
