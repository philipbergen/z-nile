package dispatch

import (
	"strings"
	"testing"

	"znile/internal/dispatch"
	"znile/internal/modelstep"
)

func TestHandleStepQuestionsItemRefusalAndNestedGuidance(t *testing.T) {
	t.Parallel()

	t.Run("non-capture item step refused and set aside", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		home := r.home("c0010")
		r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
			r.write(req.StateDir+"/questions.md", "## Q1\nWhich?\n")
			return ended("ok", "done", 100)
		}
		r.expect(r.run("z-design", "c0010", "--cli", "claude"), dispatch.ExitFailure, "escalation.md", "zn block")
		if r.read(home+"/questions.md") != "" || r.read(home+"/questions-refused-1.md") == "" {
			t.Errorf("expected questions.md moved to questions-refused-1.md")
		}
	})

	t.Run("nested non-capture directs to escalation.md and zn block", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		d := r.dispatcher()
		var out strings.Builder
		d.env.Stdout = &out
		st := blank("c0010", r.home("c0010"))
		r.write(st.Dir+"/questions.md", "## Q1\nNeed choice?\n")
		code, handled, err := d.handleStepQuestions(st, "zz-review", "c0010", 0, true)
		if err != nil || !handled || code != dispatch.ExitUser {
			t.Fatalf("nested zz-review: code=%d handled=%v err=%v", code, handled, err)
		}
		said := out.String()
		if !strings.Contains(said, "escalation.md") || !strings.Contains(said, "zn block") || strings.Contains(said, "$ZN_DISPATCH_DIR/questions.md") {
			t.Errorf("nested non-capture output unexpected: %q", said)
		}
	})

	t.Run("nested z-ticket keeps questions.md guidance", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		d := r.dispatcher()
		var out strings.Builder
		d.env.Stdout = &out
		st := blank("new", r.home("new"))
		r.write(st.Dir+"/questions.md", "## Q1\nScope?\n")
		code, handled, err := d.handleStepQuestions(st, "z-ticket", "new", 0, true)
		if err != nil || !handled || code != dispatch.ExitUser {
			t.Fatalf("nested z-ticket: code=%d handled=%v err=%v", code, handled, err)
		}
		if !strings.Contains(out.String(), "$ZN_DISPATCH_DIR/questions.md") {
			t.Errorf("nested z-ticket output unexpected: %q", out.String())
		}
	})
}
