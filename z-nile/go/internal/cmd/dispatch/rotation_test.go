package dispatch

import (
	"strings"
	"testing"
)

func TestResolveRotatesByTicketTurn(t *testing.T) {
	t.Parallel()
	const rotatingModels = `
[dispatch]
stall_seconds = 900
tool_seconds = 2400
[clis.claude]
xlight = "claude-haiku-5-5-low"
light = ["claude-sonnet-5-5", "claude-haiku-5-5"]
heavy = ["claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"]
ultra = "claude-fable-5-2-high"
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
all = "heavy"
[activities.design-review]
max_tokens = 3000000
all = "heavy"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "heavy"
[activities.code]
max_tokens = 12000000
all = "light"
[activities.final-review]
max_tokens = 3000000
all = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`
	r := newRig(t, map[string]string{
		".models.toml":           rotatingModels,
		items + "f0013/f0013.md": issueDoc("f0013", "new", "", "draft"),
		items + "f0021/f0021.md": issueDoc("f0021", "new", "", "draft"),
	})
	d := r.dispatcher()
	d.cli = "claude"
	p13, err := d.resolve("z-design", "f0013", "", "")
	if err != nil || p13.spec == nil || p13.spec.Model != "claude-opus-5-5" || p13.spec.Entry != 1 || p13.turn != 13 {
		t.Fatalf("f0013 resolve: turn=%d spec=%+v err=%v", p13.turn, p13.spec, err)
	}
	p21, err := d.resolve("z-design", "f0021", "", "")
	if err != nil || p21.spec == nil || p21.spec.Model != "claude-opus-5-5" || p21.spec.Entry != 1 || p21.turn != 21 {
		t.Fatalf("f0021 resolve: turn=%d spec=%+v err=%v", p21.turn, p21.spec, err)
	}
	if !strings.Contains(strings.Join(p21.describe(), "\n"), "model=claude-opus-5-5") {
		t.Errorf("describe missing picked model: %v", p21.describe())
	}
}
