package idea

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/ideawork"
	"znile/internal/workprofile"
)

func TestReviewTextWithBasisAndProfileStamp(t *testing.T) {
	t.Parallel()
	basis := strings.Repeat("a", 64)
	plain := ReviewTextWithBasis([]Finding{{ID: "F1", Text: "Clarify scope."}}, "revise", 1, basis)
	if got := ideawork.ReviewBasis(plain); got != basis {
		t.Fatalf("ReviewBasis(plain) = %q, want %q\n%s", got, basis, plain)
	}
	stamped := workprofile.StampReview(plain, "fast")
	if got := ideawork.ReviewBasis(stamped); got != basis {
		t.Fatalf("ReviewBasis(stamped) = %q, want %q\n%s", got, basis, stamped)
	}
	noBasis := ReviewTextWithBasis(nil, "approve", 1, "")
	if strings.Contains(noBasis, "Basis:") {
		t.Fatalf("empty basis must omit Basis: line:\n%s", noBasis)
	}
}

func TestRefuseOwnerAgent(t *testing.T) {
	t.Parallel()
	for _, kv := range []string{"ZN_DISPATCH=1", "ZN_APPROVE_SESSION=run1", "CLAUDECODE=1"} {
		env := guardutil.Env{Environ: []string{kv}}
		if code := Run(context.Background(), env, []string{"--owner-edit", "f0001", "--hash", strings.Repeat("a", 64)}); code != 3 {
			t.Errorf("--owner-edit with %s exited %d, want 3", kv, code)
		}
		if code := Run(context.Background(), env, []string{"--owner-challenge", "f0001", "--hash", strings.Repeat("a", 64)}); code != 3 {
			t.Errorf("--owner-challenge with %s exited %d, want 3", kv, code)
		}
	}
}

func seedOwnerRepo(t *testing.T) (repo, origin string, docs map[string]string) {
	t.Helper()
	base := t.TempDir()
	origin = filepath.Join(base, "origin.git")
	repo = filepath.Join(base, "repo")
	baseEnv := []string{
		"PATH=" + gittest.CleanPath(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
	}
	git := func(dir string, args ...string) {
		t.Helper()
		gittest.Run(t, dir, baseEnv, args...)
	}
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(base, "init", "--bare", "-b", "main", origin)
	git(base, "init", "-b", "main", repo)
	git(repo, "remote", "add", "origin", origin)
	git(repo, "config", "user.name", "Owner")
	git(repo, "config", "user.email", "owner@example.invalid")

	write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")

	docs = map[string]string{
		"f0001": "---\nid: f0001\ntype: feature\ntitle: Draft challenged\nslug: draft-challenged\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: challenged\ndesign: draft\nstatus: new-a-b-c\n---\n\n# f0001: Draft challenged\n\n## Problem\n- old problem\n\n## Solution\n- old solution\n\n## Non-goals\n- none\n",
		"f0002": "---\nid: f0002\ntype: feature\ntitle: Closed\nslug: closed\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: challenged\ndesign: draft\nstatus: closed-a-b-c\nwont_do: obsolete\n---\n\n# f0002: Closed\n\n## Problem\n- p\n",
		"f0003": "---\nid: f0003\ntype: feature\ntitle: Ready\nslug: ready\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: challenged\ndesign: ready\nstatus: prepared-a-b-c\n---\n\n# f0003: Ready\n\n## Problem\n- p\n",
	}
	for id, body := range docs {
		write(".trackers/z-nile/issues/"+id+"/"+id+".md", body)
	}
	git(repo, "add", "-A")
	git(repo, "commit", "-q", "-m", "seed")
	git(repo, "push", "-q", "-u", "origin", "main")
	return repo, origin, docs
}

func shaHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestRunOwnerEditAndChallengeExitCodes(t *testing.T) {
	t.Parallel()
	repo, _, docs := seedOwnerRepo(t)
	runCmd := func(stdin string, args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		env := guardutil.Env{
			RepoRoot: repo,
			Stdin:    strings.NewReader(stdin),
			Stdout:   &out,
			Stderr:   &errBuf,
			Environ: []string{
				"PATH=" + gittest.CleanPath(),
				"PICKMAN_PUBLISH=1",
				"ZN_LIVE=off",
				"GIT_CONFIG_GLOBAL=/dev/null",
				"GIT_CONFIG_NOSYSTEM=1",
				"GIT_AUTHOR_NAME=Owner", "GIT_AUTHOR_EMAIL=owner@example.invalid",
				"GIT_COMMITTER_NAME=Owner", "GIT_COMMITTER_EMAIL=owner@example.invalid",
			},
		}
		code := Run(context.Background(), env, args)
		return code, out.String(), errBuf.String()
	}

	// Input errors -> exit 2 (HTTP 400).
	if code, _, _ := runCmd("", "--owner-edit", "f0001", "--hash", "bad"); code != 2 {
		t.Fatalf("invalid --hash exited %d, want 2", code)
	}
	if code, _, _ := runCmd("{not json", "--owner-edit", "f0001", "--hash", shaHex(docs["f0001"])); code != 2 {
		t.Fatalf("bad JSON exited %d, want 2", code)
	}
	if code, _, errS := runCmd(`{"tributary":"unsorted"}`, "--owner-edit", "f0001", "--hash", shaHex(docs["f0001"])); code != 2 || !strings.Contains(errS, "unknown tributary") {
		t.Fatalf("unknown tributary got code=%d stderr=%q, want 2", code, errS)
	}
	if code, _, errS := runCmd(`{"problem":"changed"}`, "--owner-edit", "f0001", "--hash", shaHex(docs["f0001"])); code != 2 || !strings.Contains(strings.ToLower(errS), "scope decision") {
		t.Fatalf("missing scopeDecision got code=%d stderr=%q, want 2", code, errS)
	}

	// State conflicts -> exit 3 (HTTP 409).
	if code, _, errS := runCmd(`{"problem":"x","scopeDecision":"s"}`, "--owner-edit", "f0001", "--hash", strings.Repeat("0", 64)); code != 3 || !strings.Contains(errS, "hash mismatch") {
		t.Fatalf("stale hash got code=%d stderr=%q, want 3", code, errS)
	}
	for _, id := range []string{"f0002", "f0003"} {
		if code, _, _ := runCmd(`{"problem":"x","scopeDecision":"s"}`, "--owner-edit", id, "--hash", shaHex(docs[id])); code != 3 {
			t.Fatalf("--owner-edit on %s exited %d, want 3", id, code)
		}
		if code, _, _ := runCmd("", "--owner-challenge", id, "--hash", shaHex(docs[id])); code != 3 {
			t.Fatalf("--owner-challenge on %s exited %d, want 3", id, code)
		}
	}

	// Accepted edit -> exit 0 + new hash.
	code, outS, errS := runCmd(`{"problem":"- updated problem","scopeDecision":"Clarified"}`, "--owner-edit", "f0001", "--hash", shaHex(docs["f0001"]))
	if code != 0 {
		t.Fatalf("valid --owner-edit failed (%d): %s", code, errS)
	}
	var editResp struct {
		OK           bool   `json:"ok"`
		Hash         string `json:"hash"`
		ScopeChanged bool   `json:"scopeChanged"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(outS)), &editResp); err != nil || !editResp.OK || !editResp.ScopeChanged || len(editResp.Hash) != 64 {
		t.Fatalf("unexpected --owner-edit response: %q (err=%v)", outS, err)
	}

	// Accepted re-challenge -> exit 0 + idea: queued.
	code, outS, errS = runCmd("", "--owner-challenge", "f0001", "--hash", editResp.Hash)
	if code != 0 {
		t.Fatalf("valid --owner-challenge failed (%d): %s", code, errS)
	}
	if !strings.Contains(outS, `"idea":"queued"`) {
		t.Fatalf("unexpected --owner-challenge response: %q", outS)
	}
}
