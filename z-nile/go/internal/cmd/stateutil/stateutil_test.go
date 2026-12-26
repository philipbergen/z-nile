package stateutil

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/gitx"
	"znile/internal/store"
)

func cleanTestPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return gitx.PreferRealGitPath("/usr/bin:/bin")
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

func cleanTestEnv(t *testing.T) []string {
	t.Helper()
	base := t.TempDir()
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return []string{
		"PATH=" + cleanTestPath(),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
	}
}

func findRealGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return gitx.PreferRealGit(rg)
	}
	for _, seg := range filepath.SplitList(cleanTestPath()) {
		cand := filepath.Join(seg, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return gitx.PreferRealGit(cand)
		}
	}
	t.Fatal("could not find real git binary on PATH")
	return ""
}

func runGitTest(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(findRealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v failed: %v\nstderr: %s", args, err, errBuf.String())
	}
	return string(out)
}

func TestProvenanceRulesAndUnion(t *testing.T) {
	t.Parallel()
	base, err := RecordProvenance("", false, "c0010", "unblocked", "human:alice", "", "2026-12-01 10:00")
	if err != nil {
		t.Fatalf("RecordProvenance base: %v", err)
	}
	ours, err := RecordProvenance(base, true, "c0010", "confirmed", "human:bob", "ok", "2026-12-01 10:01")
	if err != nil {
		t.Fatalf("RecordProvenance ours: %v", err)
	}
	theirs, err := RecordProvenance(base, true, "c0010", "ranked", "human:carol", "p1", "2026-12-01 10:02")
	if err != nil {
		t.Fatalf("RecordProvenance theirs: %v", err)
	}
	if reason := ProvenancePublishProblem(base, true, ours, "c0010", ProvenancePublishedEvents); reason != "" {
		t.Fatalf("expected valid publish, got %q", reason)
	}
	rafted, _ := RecordProvenance(base, true, "c0010", "rafted", "human:bob", "raft=R0010", "2026-12-01 10:03")
	if reason := ProvenancePublishProblem(base, true, rafted, "c0010", ProvenancePublishedEvents); !strings.Contains(reason, "not published here") {
		t.Fatalf("expected rafted publish refusal, got %q", reason)
	}

	action, united, prob := ProvenanceSettle(base, true, ours, true, theirs, true, false)
	if prob != "" || action != "write" {
		t.Fatalf("ProvenanceSettle failed: action=%q prob=%q", action, prob)
	}
	rows, err := ParseProvenance(united)
	if err != nil || len(rows) != 3 {
		t.Fatalf("expected 3 united rows, got %d err=%v", len(rows), err)
	}
	if rows[1].Event != "ranked" || rows[2].Event != "confirmed" {
		t.Fatalf("expected theirs then ours order, got %+v", rows)
	}

	if actor, why := ResolveActor("human:alice", "", ActorHint{}, ""); actor != "human:alice" || why != "" {
		t.Fatalf("ResolveActor flag failed: %q %q", actor, why)
	}
	if _, why := ResolveActor("badactor", "", ActorHint{}, ""); !strings.Contains(why, "not an actor") {
		t.Fatalf("expected bad actor refusal, got %q", why)
	}
	if _, why := ValidateVia("not-dispatch"); !strings.Contains(why, "ZN_VIA") {
		t.Fatalf("expected ZN_VIA refusal, got %q", why)
	}
}

func TestSendbackGuardsAndState(t *testing.T) {
	t.Parallel()
	hash64 := strings.Repeat("a", 64)
	w1, n1, err := AppendRework("", NewReworkEntry{
		Stage:    "design",
		When:     "2026-12-01T10:00:00Z",
		Guess:    "G1",
		Rejected: hash64,
		Owner:    "recheck edge cases",
	})
	if err != nil || n1 != 1 {
		t.Fatalf("AppendRework W1: %v n=%d", err, n1)
	}
	stage, err := SendbackAppendOnly("", false, w1)
	if err != nil || stage != "design" {
		t.Fatalf("SendbackAppendOnly W1: stage=%q err=%v", stage, err)
	}
	if _, err := SendbackAppendOnly(w1, true, w1); err == nil || !strings.Contains(err.Error(), "must append exactly one") {
		t.Fatalf("expected no-op append refusal, got %v", err)
	}

	doc := "---\nid: c0010\ntype: chore\ntitle: Demo\nslug: demo\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0010\n"
	okNext, _ := WithFront(doc, "design", "draft")
	okNext, _ = WithFront(okNext, "status", "new-amber-otter-lynx")
	if why := SendbackDocGuard(doc, okNext); why != "" {
		t.Fatalf("expected valid rework doc edit, got %q", why)
	}
	badBody := okNext + "extra\n"
	if why := SendbackDocGuard(doc, badBody); !strings.Contains(why, "body must stay identical") {
		t.Fatalf("expected body refusal, got %q", why)
	}

	prepDoc, _ := WithFront(doc, "status", "preparing-amber-otter-lynx")
	prepKeep, _ := WithFront(prepDoc, "design", "draft")
	if why := SendbackDocGuard(prepDoc, prepKeep); why != "" {
		t.Fatalf("expected preserved preparing stamp to pass, got %q", why)
	}
	prepChanged, _ := WithFront(prepKeep, "status", "new-amber-otter-lynx")
	if why := SendbackDocGuard(prepDoc, prepChanged); !strings.Contains(why, "preserve an existing preparing") {
		t.Fatalf("expected preparing preservation refusal, got %q", why)
	}

	if got := NextISO("2026-12-31T23:59:59Z"); got != "2027-01-01T00:00:00Z" {
		t.Fatalf("NextISO rollover: got %q", got)
	}
	if got := AfterISO("2026-12-01T10:00:00Z", "2026-12-01T10:00:00Z"); got != "2026-12-01T10:00:01Z" {
		t.Fatalf("AfterISO bump: got %q", got)
	}

	entries, _ := ParseRework(w1)
	other64 := strings.Repeat("b", 64)
	st := EvalReworkState(entries, true, other64, true, hash64, true, "backlog", "", "2026-12-02T00:00:00Z")
	if !st.Open {
		t.Fatalf("expected reverting design hash to remain open even after newer approval")
	}
	stClosed := EvalReworkState(entries, true, hash64, true, other64, true, "backlog", "", "2026-12-02T00:00:00Z")
	if stClosed.Open {
		t.Fatalf("expected design rework to close when 5-section design hash changes even if 3-section hash matches")
	}
}

func TestClosingAndRaftplanAndIdea(t *testing.T) {
	t.Parallel()
	if why := CheckCloseReason("", false); !strings.Contains(why, "--reason") {
		t.Fatalf("expected missing reason error, got %q", why)
	}
	doc := "---\nid: c0010\ntype: chore\ntitle: Demo\nslug: demo\nstatus: new-amber-otter-lynx\n---\n\n# c0010\n"
	closed, ok := CloseEdit(doc, "not needed", "closed-amber-otter-lynx")
	if !ok {
		t.Fatalf("CloseEdit failed")
	}
	if why := CloseGuard(doc, closed); why != "" {
		t.Fatalf("CloseGuard failed: %q", why)
	}
	if !ClosedDoc(closed) {
		t.Fatalf("ClosedDoc should be true")
	}

	files := map[string]string{
		"c0010.md": doc,
		"check.sh": "check \"AC1\" true\n",
	}
	h1 := RecordHash("c0010", files)
	doc2, _ := WithFront(doc, "status", "prepared-brisk-heron-lynx")
	doc2, _ = WithFront(doc2, "raft", "R0010")
	files["c0010.md"] = doc2
	h2 := RecordHash("c0010", files)
	if h1 != h2 {
		t.Fatalf("status/raft should not change RecordHash: %s != %s", h1, h2)
	}

	gmap := map[string]string{"c0010": h1}
	rendered := RenderGrouped(gmap)
	parsed, prob := ParseGrouped(rendered)
	if prob != "" || parsed["c0010"] != h1 {
		t.Fatalf("ParseGrouped roundtrip failed: %v %q", parsed, prob)
	}
	if !ReviewCovers(map[string]string{"design-review-001.md": "# Review\nGrouped: " + rendered + "\n"}, gmap) {
		t.Fatalf("expected ReviewCovers true")
	}

	unchallenged := "---\nid: c0010\nidea: unchallenged\n---\n"
	if why := IdeaDesignRefusal(unchallenged, "", false, "c0010"); !strings.Contains(why, "idea-review-001.md") {
		t.Fatalf("expected unchallenged refusal, got %q", why)
	}
	challenged := "---\nid: c0010\nidea: challenged\n---\n\n## Open to the human\n- F1: question\n"
	if why := IdeaDesignRefusal(challenged, "# Idea review 001\n", true, "c0010"); !strings.Contains(why, "open to the human (F1)") {
		t.Fatalf("expected open to the human refusal, got %q", why)
	}
}

func TestRememberClaimFrontDoorSymlinkRefusal(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	realTarget := t.TempDir()
	if err := os.Symlink(realTarget, filepath.Join(tmp, ".cache")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	err := RememberClaim(tmp, []string{"ZN_FRONT_DOOR=1"}, "R0010", "preparing-amber-otter-lynx")
	if err == nil || !strings.Contains(err.Error(), "is a link") {
		t.Fatalf("expected symlink refusal under ZN_FRONT_DOOR=1, got %v", err)
	}
}

func TestGuardedFailsClosedWithoutFence(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	var errBuf bytes.Buffer
	if !Guarded(context.Background(), tmp, cleanTestEnv(t), &errBuf, false) {
		t.Fatalf("expected Guarded=true when z-nile/lib/fence.sh is missing")
	}
	if !strings.Contains(errBuf.String(), "not publishing:") {
		t.Fatalf("expected not publishing diagnostic, got %q", errBuf.String())
	}
}

func TestMergeRefUnitesProvenance(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	env := cleanTestEnv(t)
	runGitTest(t, tmp, env, "init", "-b", "main")
	itemDir := filepath.Join(tmp, ".trackers", "z-nile", "issues", "c0010")
	if err := os.MkdirAll(itemDir, 0o755); err != nil {
		t.Fatal(err)
	}
	docPath := filepath.Join(itemDir, "c0010.md")
	provPath := filepath.Join(itemDir, "provenance.md")
	if err := os.WriteFile(docPath, []byte("---\nid: c0010\nslug: demo\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseProv, _ := RecordProvenance("", false, "c0010", "unblocked", "human:alice", "", "2026-12-01 10:00")
	if err := os.WriteFile(provPath, []byte(baseProv), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, tmp, env, "add", ".")
	runGitTest(t, tmp, env, "commit", "-m", "base")

	runGitTest(t, tmp, env, "checkout", "-b", "side")
	sideProv, _ := RecordProvenance(baseProv, true, "c0010", "confirmed", "human:bob", "side", "2026-12-01 10:01")
	if err := os.WriteFile(provPath, []byte(sideProv), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, tmp, env, "add", ".")
	runGitTest(t, tmp, env, "commit", "-m", "side prov")

	runGitTest(t, tmp, env, "checkout", "main")
	mainProv, _ := RecordProvenance(baseProv, true, "c0010", "ranked", "human:carol", "main", "2026-12-01 10:02")
	if err := os.WriteFile(provPath, []byte(mainProv), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, tmp, env, "add", ".")
	runGitTest(t, tmp, env, "commit", "-m", "main prov")

	runGitTest(t, tmp, env, "checkout", "side")
	ok, why, aborted := MergeRef(context.Background(), tmp, env, "main")
	if !ok {
		t.Fatalf("MergeRef failed: why=%q aborted=%v", why, aborted)
	}
	mergedBytes, err := os.ReadFile(provPath)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseProvenance(string(mergedBytes))
	if err != nil || len(rows) != 3 {
		t.Fatalf("expected 3 united rows after MergeRef, got %d err=%v\n%s", len(rows), err, string(mergedBytes))
	}
}

// OriginMainIDs reads origin/main as last fetched, in every state folder, by kind, and never fetches: with no origin/main it refuses.
func TestOriginMainIDs(t *testing.T) {
	t.Parallel()
	env := cleanTestEnv(t)
	dir := t.TempDir()
	runGitTest(t, dir, env, "init", "-q", "-b", "local")
	ctx := context.Background()
	if _, err := OriginMainIDs(ctx, dir, env, store.KindIssue); err == nil || !strings.Contains(err.Error(), "cannot read origin/main") {
		t.Errorf("no origin/main: %v", err)
	}
	doc := func(id string) string { return "---\nid: " + id + "\ntitle: T\nslug: s\n---\n" }
	for path, text := range map[string]string{
		"z-nile/projects.toml":                           "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n",
		".trackers/pickman/issues/c0100/c0100.md":        doc("c0100"),
		".trackers/pickman/issues/done/d0300/d0300.md":   doc("d0300"),
		".trackers/pickman/issues/active/f0350/f0350.md": doc("f0350"),
		".trackers/pickman/rafts/done/R0400/R0400.md":    doc("R0400"),
	} {
		p := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGitTest(t, dir, env, "add", "-A")
	runGitTest(t, dir, env, "commit", "-qm", "origin")
	runGitTest(t, dir, env, "update-ref", "refs/remotes/origin/main", "HEAD")
	issues, err := OriginMainIDs(ctx, dir, env, store.KindIssue)
	slices.Sort(issues)
	if err != nil || !slices.Equal(issues, []string{"c0100", "d0300", "f0350"}) {
		t.Errorf("issues: %v, %v", issues, err)
	}
	if rafts, err := OriginMainIDs(ctx, dir, env, store.KindRaft); err != nil || !slices.Equal(rafts, []string{"R0400"}) {
		t.Errorf("rafts: %v, %v", rafts, err)
	}
}
