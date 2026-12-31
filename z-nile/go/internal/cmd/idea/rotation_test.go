package idea

import (
	"testing"

	g "znile/internal/cmd/guardutil"
)

func TestIdeaSpecUsesTurnAndAvoidsAuthor(t *testing.T) {
	t.Parallel()
	const tbl = `
[clis.claude]
xlight = ["claude-haiku-5-5", "claude-sonnet-5-5"]
light = ["claude-haiku-5-5", "claude-opus-5-5"]
heavy = "claude-opus-5-5"
ultra = "claude-fable-5-2"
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
	l, err := g.Parse(tbl, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := &stage{id: "f0001", cli: "claude", layers: []g.ModelsLayer{l}}
	// Strict preference order: idea picks entry 1 (haiku); idea-challenge avoiding haiku steps to opus.
	author, err := s.spec("idea", "")
	if err != nil || author.Model != "claude-haiku-5-5" {
		t.Fatalf("idea author = %+v err=%v", author, err)
	}
	// If author were haiku, idea-challenge must step past haiku to opus.
	chal, err := s.spec("idea-challenge", "claude-haiku-5-5")
	if err != nil || chal.Model != "claude-opus-5-5" || chal.SameAsAuthor {
		t.Fatalf("idea-challenge = %+v err=%v", chal, err)
	}
}

func TestIdeaSpecUsesFrontmatterRisk(t *testing.T) {
	t.Parallel()
	const tbl = `
[clis.claude]
xlight = "claude-haiku-5-5"
light = "claude-sonnet-5-6"
heavy = "claude-opus-5-5"
ultra = "claude-fable-5-2"
[activities.idea]
max_tokens = 500000
easy = "xlight"
normal = "light"
risky = "light"
[activities.idea-challenge]
max_tokens = 500000
easy = "light"
normal = "light"
risky = "heavy"
[activities.design]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "light"
normal = "heavy"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`
	l, err := g.Parse(tbl, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		level, act, want string
	}{
		{"", "idea", "claude-sonnet-5-6"},
		{"easy", "idea", "claude-haiku-5-5"},
		{"normal", "idea", "claude-sonnet-5-6"},
		{"risky", "idea", "claude-sonnet-5-6"},
		{"easy", "idea-challenge", "claude-sonnet-5-6"},
		{"normal", "idea-challenge", "claude-sonnet-5-6"},
		{"risky", "idea-challenge", "claude-opus-5-5"},
	}
	for _, tc := range cases {
		s := &stage{id: "c0001", cli: "claude", layers: []g.ModelsLayer{l}, level: tc.level}
		got, err := s.spec(tc.act, "")
		if err != nil || got.Model != tc.want {
			t.Fatalf("level=%q act=%q got=(%+v, %v), want %q", tc.level, tc.act, got, err, tc.want)
		}
	}
}
