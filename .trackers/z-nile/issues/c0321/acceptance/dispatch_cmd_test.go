package dispatch

import (
	"testing"

	"znile/internal/dispatch"
	"znile/internal/modelstep"
)

// TestC0321AC6_CmdDispatchRefusesItemQuestions pins AC6.
func TestC0321AC6_CmdDispatchRefusesItemQuestions(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	home := r.home("c0010")
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		r.write(req.StateDir+"/questions.md", "## Q1\nWhich?\n")
		return ended("ok", "done", 100)
	}
	// Item step writing questions.md without blocking is refused and set aside.
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), dispatch.ExitFailure, "escalation.md", "zn block")
	if r.read(home+"/questions.md") != "" {
		t.Errorf("item step questions.md was not set aside")
	}
	if r.read(home+"/questions-refused-1.md") == "" {
		t.Errorf("expected questions-refused-1.md after refusing item step questions.md")
	}

	// Capture step (z-ticket / new) still stops cleanly at ExitUser with questions.md (idea stage out of scope).
	capHome := r.home("new")
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		r.write(req.StateDir+"/questions.md", "## Q1\nWhich scope?\n")
		return ended("ok", "done", 100)
	}
	r.expect(r.run("new", "a new capture", "--cli", "claude"), dispatch.ExitUser, "questions.md")
	if r.read(capHome+"/questions.md") == "" {
		t.Errorf("capture questions.md should remain waiting for human answer")
	}
}
