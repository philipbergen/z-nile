package work

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
	"znile/internal/trackerfmt"
)

func TestForActiveRaft_TailAndFrontWaiting(t *testing.T) {
	t.Parallel()
	tail := RaftFact{
		ID:          "R0010",
		Where:       "active",
		DesignReady: true,
		Issues:      []string{"c0010", "c0100"},
		Waiting:     map[string]string{"c0100": "c0010 review"},
		Layers: []LayerFact{
			{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Finished: true},
		},
		Stacked: true,
	}
	gotTail := ForRaft(tail, nil)
	if gotTail.Action == "wait" {
		t.Fatalf("tail waiting issue must land complete layers below it, got wait: %s", gotTail.Why)
	}
	if gotTail.Action != "trace" {
		t.Fatalf("expected trace for complete layer below tail waiting issue, got %s (%s)", gotTail.Action, gotTail.Why)
	}

	front := RaftFact{
		ID:          "R0010",
		Where:       "active",
		DesignReady: true,
		Issues:      []string{"c0100", "c0010"},
		Waiting:     map[string]string{"c0100": "c0010 review"},
		Layers: []LayerFact{
			{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Finished: true},
		},
		Stacked: true,
	}
	gotFront := ForRaft(front, nil)
	if gotFront.Action != "wait" || !strings.Contains(gotFront.Why, "./zn approve c0100") || !strings.Contains(gotFront.Why, "./zn reject c0100") {
		t.Fatalf("front waiting issue must wait with approve and reject commands, got %+v", gotFront)
	}

	landedBelow := RaftFact{
		ID:          "R0010",
		Where:       "active",
		DesignReady: true,
		Issues:      []string{"c0010", "c0100"},
		Waiting:     map[string]string{"c0100": "c0010 review"},
		Layers: []LayerFact{
			{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Finished: true, Landed: true},
		},
		Stacked: true,
	}
	gotLanded := ForRaft(landedBelow, nil)
	if gotLanded.Action != "wait" || !strings.Contains(gotLanded.Why, "./zn approve c0100") {
		t.Fatalf("only waiting member left (below landed) must wait, got %+v", gotLanded)
	}
}

func TestReviewState_WithAnswerChecks(t *testing.T) {
	t.Parallel()
	sides := map[string]string{
		"final-review-001.md": "# Final review 001\n\n### F1 [medium] Minor\nWhere: x\n\n### F2 [low] Wait\nWhere: y\n\nVerdict: changes\n",
		"final-refute-001.md": "- F1: dropped zz-rules/not-worth: not worth doing\n- F2: added c0100: tracked in raft\n",
	}
	checks := trackerfmt.AnswerChecks{
		IsBacklog:              func(string) bool { return false },
		HasNotWorthDoingLesson: func(id string) bool { return id == "zz-rules/not-worth" },
		IsAddedOfRaft:          func(id string) bool { return id == "c0100" },
		IsInFrontOfTarget:      func(id, target string) bool { return id == "c0100" && target == "c0010" },
	}
	state, _, note := reviewState(sides, "# R0010\n\n## Open to the human\nnone\n", func(string) bool { return false }, 3, checks)
	if state != "due" {
		t.Fatalf("reviewState with AnswerChecks = (%q, %q), want due (answers accepted, round 2 due)", state, note)
	}
	badState, _, _ := reviewState(sides, "# R0010\n\n## Open to the human\nnone\n", func(string) bool { return false }, 3)
	if badState == "due" {
		t.Fatalf("reviewState without AnswerChecks must not accept dropped/added answers, got %q", badState)
	}
}

func TestAnswerChecks_ReadsNotWorthDoingLessonFromLayerTip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitRun := func(args ...string) string {
		t.Helper()
		gitBin := os.Getenv("ZN_REAL_GIT")
		if gitBin == "" {
			gitBin = "git"
		}
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.invalid",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.invalid",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	gitRun("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun("add", "base.txt")
	gitRun("commit", "-qm", "base")
	gitRun("checkout", "-qb", "R0010/1/c0010")
	lessonPath := filepath.Join(dir, "z-nile", "skills", "zz-rules", "lessons", "branch-skip.md")
	if err := os.MkdirAll(filepath.Dir(lessonPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lessonPath, []byte("---\ntitle: Skip\nwhen: both\ntags: [not-worth-doing]\ncheck: Skip?\n---\n\nWhy.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun("add", "-A")
	gitRun("commit", "-qm", "add branch-only lesson")
	layerSHA := gitRun("rev-parse", "HEAD")
	// Return to main so the lesson does NOT exist on disk.
	gitRun("checkout", "-q", "main")
	if _, err := os.Stat(lessonPath); !os.IsNotExist(err) {
		t.Fatalf("lesson must be absent on disk, got err=%v", err)
	}
	r := &reader{
		ctx:  context.Background(),
		env:  guardutil.Env{RepoRoot: dir},
		reg:  projects.Registry{Projects: []projects.Project{{Name: "z-nile", Root: ".trackers/z-nile", Home: "z-nile"}}},
		tips: map[string]map[int]tip{"R0010": {1: {layer: guardutil.Layer{Raft: "R0010", Position: 1, Issue: "c0010", Name: "R0010/1/c0010"}, sha: layerSHA}}},
	}
	checks := r.answerChecks("R0010", []string{"c0010"}, []string{"c0010"})
	if !checks.HasNotWorthDoingLesson("zz-rules/branch-skip") {
		t.Fatalf("expected branch-committed not-worth-doing lesson to be accepted")
	}
	if checks.HasNotWorthDoingLesson("zz-rules/missing-skip") {
		t.Fatalf("expected missing lesson to be rejected")
	}
	sides := map[string]string{
		"final-review-001.md": "# Final review 001\n\n### F1 [low] Skip\nWhere: x\n\nVerdict: changes\n",
		"final-refute-001.md": "- F1: dropped zz-rules/branch-skip: not worth doing\n",
	}
	state, _, note := reviewState(sides, "# R0010\n\n## Open to the human\nnone\n", func(string) bool { return false }, 3, checks)
	if state != "approved" {
		t.Fatalf("expected dropped answer backed by branch-only lesson to settle as approved, got (%q, %q)", state, note)
	}
}
