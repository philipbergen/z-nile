package ready

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/publish"
)

func TestReadyUsageAndFlags(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: t.TempDir(), Stdout: &out, Stderr: &errBuf}

	if code := Run(context.Background(), env, nil); code == 0 {
		t.Fatal("expected usage failure with no args")
	}
	errBuf.Reset()
	if code := Run(context.Background(), env, []string{"R0001", "--bogus", "x"}); code == 0 {
		t.Fatal("expected refusal for unknown option")
	}
	errBuf.Reset()
	envDispatch := guardutil.Env{RepoRoot: t.TempDir(), Environ: []string{"ZN_DISPATCH=1"}, Stdout: &out, Stderr: &errBuf}
	if code := Run(context.Background(), envDispatch, []string{"R0001", "--on", "R0002"}); code == 0 {
		t.Fatal("expected refusal for --on under ZN_DISPATCH")
	}
	if got := errBuf.String(); got != "--on is not for ./zn dispatch\n" {
		t.Fatalf("unexpected stderr: %q", got)
	}
	errBuf.Reset()
	if code := Run(context.Background(), env, []string{"R0001", "--optimistic"}); code == 0 || !strings.Contains(errBuf.String(), "--optimistic requires --on") {
		t.Fatalf("expected --optimistic without --on refused, got code=%d stderr=%q", code, errBuf.String())
	}
}

// F3 (final-review-001, M3): the single claim's push guard checks the moved issue document with the light-claim rules.
func TestSingleClaimGuardChecksTheMovedIssue(t *testing.T) {
	t.Parallel()
	g := singleClaimGuard()
	if g.ValidateMovedDoc == nil {
		t.Fatal("the single claim publishes with no moved-document check")
	}
	old := "---\nid: c0001\nraft: R0002\nstatus: prepared\n---\n# c0001\n"
	moved := publish.Change{
		From:    ".trackers/pickman/issues/c0001/c0001.md",
		Path:    ".trackers/pickman/issues/active/c0001/c0001.md",
		Content: "---\nid: c0001\nraft: R0003\nstatus: active\n---\n# c0001\n",
	}
	handled, err := g.ValidateMovedDoc(moved, old, []publish.Change{moved}, nil, nil)
	if !handled || err == nil || !strings.Contains(err.Error(), "already names R0002") {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
}

// F3 (final-review-001): a raft a person readies carries "Lands: approved", the line done's approval wait reads
// (done/guards_test.go TestDoneWaitsForApprovalWhenTheClaimSaysLandsApproved); a dispatched ready does not.
func TestClaimTrailersCarryTheApprovalRule(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dispatched, omit bool
		on, want         string
	}{
		{false, false, "", "\n\nLands: approved"},
		{false, false, "R0002", "\n\nLands: approved\nOn: R0002"},
		{false, true, "", ""},
		{false, true, "R0002", "\n\nOn: R0002"},
		{true, false, "", ""},
	} {
		if got := claimTrailers(c.dispatched, c.on, c.omit); got != c.want {
			t.Errorf("claimTrailers(%v, %q, %v) = %q, want %q", c.dispatched, c.on, c.omit, got, c.want)
		}
	}
}
