package deliveryutil

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestParseOpenDraftPRs(t *testing.T) {
	t.Parallel()
	t.Run("empty and null", func(t *testing.T) {
		t.Parallel()
		for _, raw := range []string{"", "   \n", "null", "  null\n"} {
			prs, err := ParseOpenDraftPRs(raw)
			if err != nil {
				t.Fatalf("ParseOpenDraftPRs(%q) unexpected err: %v", raw, err)
			}
			if len(prs) != 0 {
				t.Fatalf("ParseOpenDraftPRs(%q) = %v, want empty", raw, prs)
			}
		}
	})
	t.Run("valid json", func(t *testing.T) {
		t.Parallel()
		raw := `[{"number":12,"isDraft":true,"headRefName":"R0010/1/c0010","title":"One"}]`
		prs, err := ParseOpenDraftPRs(raw)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		want := []OpenDraftPR{{Number: 12, IsDraft: true, HeadRefName: "R0010/1/c0010", Title: "One"}}
		if !reflect.DeepEqual(prs, want) {
			t.Fatalf("got %+v, want %+v", prs, want)
		}
	})
	t.Run("malformed json", func(t *testing.T) {
		t.Parallel()
		if _, err := ParseOpenDraftPRs("{not json"); err == nil {
			t.Fatal("expected error for malformed json")
		}
	})
}

func targetNumbers(targets []ClosePRTarget) []int {
	nums := make([]int, 0, len(targets))
	for _, tgt := range targets {
		nums = append(nums, tgt.Number)
	}
	return nums
}

func TestSelectDoneDraftPRs(t *testing.T) {
	t.Parallel()
	prs := []OpenDraftPR{
		{Number: 1, IsDraft: true, HeadRefName: "R0010/1/c0010", Title: "Landed layer 1"},
		{Number: 2, IsDraft: true, HeadRefName: "R0010/2/c0011", Title: "Unlanded layer 2"},
		{Number: 3, IsDraft: true, HeadRefName: "R0010/extra", Title: "Non-layer branch on landed raft"},
		{Number: 4, IsDraft: true, HeadRefName: "R0010/extra-c0010", Title: "Non-layer branch naming c0010"},
		{Number: 5, IsDraft: true, HeadRefName: "R0005/1/c0010", Title: "Superseded older raft"},
		{Number: 6, IsDraft: true, HeadRefName: "R0005/fix-c0010", Title: "Non-layer branch on old raft"},
		{Number: 7, IsDraft: true, HeadRefName: "R0020/1/c0010", Title: "Active unrelated raft"},
		{Number: 8, IsDraft: true, HeadRefName: "R0020/fix-c0010", Title: "Active unrelated non-layer"},
		{Number: 9, IsDraft: true, HeadRefName: "prep-c0010", Title: "Non-raft branch"},
		{Number: 10, IsDraft: true, HeadRefName: "docs/cleanup", Title: "Notes for c0010"},
		{Number: 11, IsDraft: true, HeadRefName: "prep-c00100", Title: "Follow-up c00100"},
		{Number: 12, IsDraft: true, HeadRefName: "xc0010", Title: "Prefix xc0010"},
		{Number: 13, IsDraft: false, HeadRefName: "R0010/1/c0010", Title: "Human non-draft"},
		{Number: 0, IsDraft: true, HeadRefName: "R0010/1/c0010", Title: "Invalid zero number"},
		{Number: -3, IsDraft: true, HeadRefName: "R0010/1/c0010", Title: "Invalid negative number"},
	}

	t.Run("full landing", func(t *testing.T) {
		t.Parallel()
		got := SelectDoneDraftPRs(DonePRMatchInput{
			LandedRaft:  "R0010",
			LandedIDs:   map[string]bool{"c0010": true},
			ActiveRafts: map[string]bool{"R0020": true},
			Early:       false,
			OpenPRs:     prs,
		})
		want := []int{1, 2, 3, 4, 5, 6, 9, 10}
		if nums := targetNumbers(got); !reflect.DeepEqual(nums, want) {
			t.Fatalf("full landing got %v, want %v", nums, want)
		}
		for _, tgt := range got {
			if tgt.Reason == "" {
				t.Fatalf("empty reason for PR #%d", tgt.Number)
			}
		}
	})

	t.Run("early through landing", func(t *testing.T) {
		t.Parallel()
		got := SelectDoneDraftPRs(DonePRMatchInput{
			LandedRaft:  "R0010",
			LandedIDs:   map[string]bool{"c0010": true},
			ActiveRafts: map[string]bool{"R0020": true},
			Early:       true,
			OpenPRs:     prs,
		})
		want := []int{1, 4, 5, 6, 9, 10}
		if nums := targetNumbers(got); !reflect.DeepEqual(nums, want) {
			t.Fatalf("early landing got %v, want %v", nums, want)
		}
	})
}

func TestSelectClosedIssueDraftPRs(t *testing.T) {
	t.Parallel()
	prs := []OpenDraftPR{
		{Number: 1, IsDraft: true, HeadRefName: "R0009/1/c0010", Title: "Closed raft layer"},
		{Number: 2, IsDraft: true, HeadRefName: "R0009/notes-c0010", Title: "Closed raft non-layer"},
		{Number: 3, IsDraft: true, HeadRefName: "R0030/1/c0010", Title: "Open raft layer"},
		{Number: 4, IsDraft: true, HeadRefName: "R0030/notes-c0010", Title: "Open raft non-layer"},
		{Number: 5, IsDraft: true, HeadRefName: "prep-c0010", Title: "Non-raft branch"},
		{Number: 6, IsDraft: true, HeadRefName: "docs/cleanup", Title: "Fix c0010 later"},
		{Number: 7, IsDraft: true, HeadRefName: "prep-c00100", Title: "Follow-up c00100"},
		{Number: 8, IsDraft: false, HeadRefName: "c0010-human", Title: "Human non-draft"},
		{Number: 0, IsDraft: true, HeadRefName: "prep-c0010", Title: "Zero PR"},
		{Number: 9, IsDraft: true, HeadRefName: "R0009/1/c0099", Title: "Different issue on closed raft"},
		{Number: 10, IsDraft: true, HeadRefName: "R0009/unrelated", Title: "Non-layer without id token"},
	}

	got := SelectClosedIssueDraftPRs(ClosePRMatchInput{
		IssueID:   "c0010",
		Reason:    "superseded",
		OpenRafts: map[string]bool{"R0030": true},
		OpenPRs:   prs,
	})
	want := []int{1, 2, 5, 6}
	if nums := targetNumbers(got); !reflect.DeepEqual(nums, want) {
		t.Fatalf("got %v, want %v", nums, want)
	}
	for _, tgt := range got {
		if !strings.Contains(tgt.Reason, "c0010") || !strings.Contains(tgt.Reason, "superseded") {
			t.Fatalf("unexpected reason for PR #%d: %q", tgt.Number, tgt.Reason)
		}
	}
}

func TestContainsIDToken(t *testing.T) {
	t.Parallel()
	cases := []struct {
		text, id string
		want     bool
	}{
		{"c0010", "c0010", true},
		{"prep-c0010", "c0010", true},
		{"R0010/1/c0010", "c0010", true},
		{"fix c0010: done", "c0010", true},
		{"c00100", "c0010", false},
		{"xc0010", "c0010", false},
		{"c0010a", "c0010", false},
		{"9c0010", "c0010", false},
		{"c00100 and c0010", "c0010", true},
		{"anything", "", false},
	}
	for _, tc := range cases {
		if got := containsIDToken(tc.text, tc.id); got != tc.want {
			t.Errorf("containsIDToken(%q, %q) = %v, want %v", tc.text, tc.id, got, tc.want)
		}
	}
}

func setupGitHubStubRepo(t *testing.T, ghScript string) (repo string, env []string, ghLog string) {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin-github.com", "x", "y.git")
	repo = filepath.Join(tmp, "repo")
	bin := filepath.Join(tmp, "bin")
	ghLog = filepath.Join(tmp, "gh.log")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(origin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ghLog, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(ghScript, "__GH_LOG__", "'"+strings.ReplaceAll(ghLog, "'", "'\"'\"'")+"'")
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	env = gittest.Env(t, "ZN_LIVE=off", "PATH="+bin+":/usr/bin:/bin")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)
	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/z-nile/rafts/active/R0020/R0020.md", "---\nid: R0020\ntype: chore\ntitle: Other\nslug: other\nissues: [c0020]\ndesign: ready\ncreated: 2026-12-27\nstatus: active\n---\n")
	writeFile(".trackers/z-nile/issues/active/c0020/c0020.md", "---\nid: c0020\ntype: chore\ntitle: Other\nslug: other\nraft: R0020\ndesign: ready\ncreated: 2026-12-27\nstatus: active\n---\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")
	return repo, env, ghLog
}

func TestCloseDoneDraftPRs_PartialFailureContinuesAndUsesLimit500(t *testing.T) {
	t.Parallel()
	ghScript := `#!/bin/sh
printf '%s\n' "$*" >> __GH_LOG__
case "$1 $2" in
  "pr list")
    printf '%s\n' '[{"number":10,"isDraft":true,"headRefName":"R0010/1/c0010","title":"One"},{"number":11,"isDraft":true,"headRefName":"prep-c0010","title":"Prep"}]'
    exit 0 ;;
  "pr close")
    if [ "$3" = "10" ]; then
      echo "HTTP 502" >&2
      exit 1
    fi
    exit 0 ;;
esac
exit 0
`
	repo, env, ghLog := setupGitHubStubRepo(t, ghScript)
	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	CloseDoneDraftPRs(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errBuf}, tracker, "R0010", []string{"c0010"}, false)
	raw, _ := os.ReadFile(ghLog)
	logStr := string(raw)
	if !strings.Contains(logStr, "pr list --state open --limit 500 --json number,isDraft,headRefName,title") {
		t.Fatalf("expected --limit 500 pr list call, got:\n%s", logStr)
	}
	if !strings.Contains(logStr, "pr close 10 --comment") || !strings.Contains(logStr, "pr close 11 --comment") {
		t.Fatalf("expected both PR 10 and PR 11 close attempts, got:\n%s", logStr)
	}
	if strings.Contains(logStr, "--delete-branch") || strings.Contains(logStr, " -d ") {
		t.Fatalf("must never delete branch, got:\n%s", logStr)
	}
	if !strings.Contains(errBuf.String(), "warning:") || !strings.Contains(errBuf.String(), "#10") {
		t.Fatalf("expected warning for failed PR #10, got stderr=%q", errBuf.String())
	}
	if !strings.Contains(out.String(), "closed draft PR #11 (prep-c0010)") {
		t.Fatalf("expected success line for PR #11, got stdout=%q", out.String())
	}
}

func TestCloseDoneDraftPRs_MalformedJSONWarns(t *testing.T) {
	t.Parallel()
	ghScript := `#!/bin/sh
printf '%s\n' "$*" >> __GH_LOG__
if [ "$1 $2" = "pr list" ]; then
  printf '{broken\n'
  exit 0
fi
exit 0
`
	repo, env, _ := setupGitHubStubRepo(t, ghScript)
	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	CloseDoneDraftPRs(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errBuf}, tracker, "R0010", []string{"c0010"}, false)
	if !strings.Contains(errBuf.String(), "warning:") {
		t.Fatalf("expected warning for malformed JSON, got stderr=%q", errBuf.String())
	}
}

func TestCloseClosedIssueDraftPRs_OpenRaftsReadFailureFailsClosed(t *testing.T) {
	t.Parallel()
	ghScript := `#!/bin/sh
printf '%s\n' "$*" >> __GH_LOG__
case "$1 $2" in
  "pr list")
    printf '%s\n' '[{"number":21,"isDraft":true,"headRefName":"R0030/1/c0010","title":"Raft PR"},{"number":22,"isDraft":true,"headRefName":"prep-c0010","title":"Non-raft PR"}]'
    exit 0 ;;
  "pr close")
    exit 0 ;;
esac
exit 0
`
	repo, env, ghLog := setupGitHubStubRepo(t, ghScript)
	// Remove origin/main ref so reading open rafts from origin/main fails.
	gittest.Run(t, repo, env, "update-ref", "-d", "refs/remotes/origin/main")
	var out, errBuf bytes.Buffer
	CloseClosedIssueDraftPRs(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errBuf}, "c0010", "obsolete")
	raw, _ := os.ReadFile(ghLog)
	logStr := string(raw)
	if strings.Contains(logStr, "pr close 21") {
		t.Fatalf("must skip R0030 raft PR when origin/main cannot be read, got:\n%s", logStr)
	}
	if !strings.Contains(logStr, "pr close 22 --comment") {
		t.Fatalf("non-raft PR #22 should still be closed, got:\n%s", logStr)
	}
	if !strings.Contains(errBuf.String(), "warning:") {
		t.Fatalf("expected warning when origin/main cannot be read, got stderr=%q", errBuf.String())
	}
}

func TestCloseDoneDraftPRs_NilTrackerFailsClosed(t *testing.T) {
	t.Parallel()
	ghScript := `#!/bin/sh
printf '%s\n' "$*" >> __GH_LOG__
case "$1 $2" in
  "pr list")
    printf '%s\n' '[{"number":31,"isDraft":true,"headRefName":"R0010/1/c0010","title":"Landed raft PR"},{"number":32,"isDraft":true,"headRefName":"R0020/1/c0010","title":"Other raft layer PR"},{"number":33,"isDraft":true,"headRefName":"R0020/fix-c0010","title":"Other raft non-layer PR"},{"number":34,"isDraft":true,"headRefName":"prep-c0010","title":"Non-raft PR"}]'
    exit 0 ;;
  "pr close")
    exit 0 ;;
esac
exit 0
`
	repo, env, ghLog := setupGitHubStubRepo(t, ghScript)
	var out, errBuf bytes.Buffer
	CloseDoneDraftPRs(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errBuf}, nil, "R0010", []string{"c0010"}, false)
	raw, _ := os.ReadFile(ghLog)
	logStr := string(raw)
	if !strings.Contains(logStr, "pr close 31 --comment") {
		t.Fatalf("landed raft PR #31 should still close, got:\n%s", logStr)
	}
	if strings.Contains(logStr, "pr close 32") || strings.Contains(logStr, "pr close 33") {
		t.Fatalf("must skip unrelated raft PRs #32 and #33 when tracker is nil, got:\n%s", logStr)
	}
	if !strings.Contains(logStr, "pr close 34 --comment") {
		t.Fatalf("non-raft PR #34 should still close, got:\n%s", logStr)
	}
	if !strings.Contains(errBuf.String(), "warning:") {
		t.Fatalf("expected warning on stderr when tracker is nil, got stderr=%q", errBuf.String())
	}
}
