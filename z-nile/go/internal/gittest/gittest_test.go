package gittest

import (
	"strings"
	"testing"

	"znile/internal/cmd/cli"
)

// final-review-002 F1: a name Env is given replaces the session's value, which a command would otherwise read first;
// a name it is not given is inherited.
func TestEnvExtraReplacesTheInheritedValue(t *testing.T) {
	t.Setenv("ZN_LIVE", "on")
	t.Setenv("ZN_ACTOR", "agent:session effort high")
	env := Env(t, "ZN_LIVE=off")
	if got := cli.EnvLookup(env, "ZN_LIVE"); got != "off" {
		t.Fatalf("ZN_LIVE = %q, want the fixture's off", got)
	}
	n := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, "ZN_LIVE=") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("ZN_LIVE is set %d times", n)
	}
	if got := cli.EnvLookup(env, "ZN_ACTOR"); got != "agent:session effort high" {
		t.Fatalf("a name Env is not given must be inherited: ZN_ACTOR = %q", got)
	}
	if got := cli.EnvLookup(env, "GIT_AUTHOR_EMAIL"); got != Email {
		t.Fatalf("GIT_AUTHOR_EMAIL = %q", got)
	}
}
