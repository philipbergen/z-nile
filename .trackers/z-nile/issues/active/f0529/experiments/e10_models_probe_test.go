package guardutil_test

import (
	"os"
	"path/filepath"
	"testing"

	"znile/internal/cmd/guardutil"
)

const models = `[dispatch]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.agy]
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
heavy = { model = "gemini-4-carbon-medium" }
[activities.idea]
max_tokens = 1000
all = "heavy"
[activities.idea-challenge]
max_tokens = 1000
all = "heavy"
[activities.design]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.raft-review]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.final-review]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 1000
all = "heavy"
`

func TestE10(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".models.toml"), []byte(models), 0o644)
	ls, err := guardutil.WalkLayers(dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"claude", "agy", "grok"} {
		s, why, err := guardutil.ResolveReview(ls, c, "final-review", "risky", []string{"claude-fable-5-2"}, "")
		if s != nil {
			t.Logf("E10 %s -> %s same=%v (%q %v)", c, guardutil.SpecID(*s), s.SameAsAuthor, why, err)
		} else {
			t.Logf("E10 %s -> nil (%q %v)", c, why, err)
		}
	}
	s, why, err := guardutil.ResolveReview(ls, "agy", "final-review", "normal", nil, "")
	t.Logf("E10 agy final-review/normal -> %+v %q %v", s, why, err)
	s, why, err = guardutil.ResolveActivityErr(ls, "claude", "final-review", "normal", "", "")
	t.Logf("E10 claude subject final-review/normal -> %+v %q %v", s, why, err)
	t.Logf("E10 settings %+v", guardutil.SettingsOf(ls))
	for _, c := range []string{"claude", "agy", "grok"} {
		s, why, err := guardutil.ResolveReview(ls, c, "final-review", "risky", []string{"claude-opus-5-5"}, "")
		if s != nil {
			t.Logf("E10 opus-author %s -> %s same=%v", c, guardutil.SpecID(*s), s.SameAsAuthor)
		} else {
			t.Logf("E10 opus-author %s -> nil (%q %v)", c, why, err)
		}
	}
	s, why, err = guardutil.ResolveReview(ls, "agy", "final-review", "normal", nil, "")
	t.Logf("E10 agy review normal(heavy) -> %+v %q %v", s, why, err)
}
