package reviewrounds

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readSkill(t *testing.T, name string) string {
	t.Helper()
	// affected: local (reads z-nile/skills/*/SKILL.md directly)
	skillsDir := filepath.Join("..", "..", "..", "skills")
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		t.Skipf("skills directory %s absent (module standing alone)", skillsDir)
	}
	path := filepath.Join(skillsDir, name, "SKILL.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestC0666NormalTicketsDefaultToZeroDesignReviewRounds(t *testing.T) {
	t.Parallel()

	zDesign := readSkill(t, "z-design")
	zWork := readSkill(t, "z-work")

	required := []string{
		"**Normal tickets default to 0 design-review rounds** (c0666)",
		"judged once at the raft's final review",
		"risk: risky",
	}
	forbidden := []string{
		"There is no second reviewer",
		"This is the only round",
		"The one round",
	}

	for _, s := range []struct {
		name string
		text string
	}{
		{name: "z-design", text: zDesign},
		{name: "z-work", text: zWork},
	} {
		for _, want := range required {
			if !strings.Contains(s.text, want) {
				t.Errorf("%s/SKILL.md missing required phrase %q", s.name, want)
			}
		}
		for _, ban := range forbidden {
			if strings.Contains(s.text, ban) {
				t.Errorf("%s/SKILL.md contains forbidden phrase %q", s.name, ban)
			}
		}
	}

	keep := "A passing design review is required only for a `risk: risky` ticket"
	if !strings.Contains(zDesign, keep) {
		t.Errorf("z-design/SKILL.md missing required preservation phrase %q", keep)
	}
}

func TestC0666RoundTwoPlusIsStrictlyDeltaOnly(t *testing.T) {
	t.Parallel()

	zzReview := readSkill(t, "zz-review")

	required := []string{
		"**Round 2+ is strictly delta-only** (c0666)",
		"verify only the prior round's answers and the lines changed by those fixes",
		"Reject new nitpicks",
		"untouched lines",
		"High correctness or security defects",
		"Round 1 reviews everything. Round N+1 is given the previous round's findings and the answers",
		"a later round only checks the answers",
	}

	for _, want := range required {
		if !strings.Contains(zzReview, want) {
			t.Errorf("zz-review/SKILL.md missing required phrase %q", want)
		}
	}
}
