package agentenv_test

import (
	"slices"
	"testing"

	"znile/internal/agentenv"
)

func TestAllAndFirstSet(t *testing.T) {
	all := agentenv.All()
	if len(all) != len(agentenv.Markers)+len(agentenv.Own) {
		t.Fatalf("len(All()) = %d, want %d", len(all), len(agentenv.Markers)+len(agentenv.Own))
	}
	if !slices.Contains(agentenv.Markers, "ANTIGRAVITY_CONVERSATION_ID") {
		t.Fatal("Markers missing ANTIGRAVITY_CONVERSATION_ID")
	}
	if !slices.Contains(agentenv.Own, "ZN_DISPATCH") || !slices.Contains(agentenv.Own, "ZN_APPROVE_SESSION") {
		t.Fatalf("Own missing expected z-nile markers: %v", agentenv.Own)
	}
	// Mutating the returned slice does not affect package vars.
	all[0] = "MUTATED"
	if agentenv.Markers[0] == "MUTATED" {
		t.Fatal("All() aliased Markers")
	}

	env := map[string]string{
		"CLAUDECODE":                  "",
		"ANTIGRAVITY_CONVERSATION_ID": "conv-1",
		"ZN_DISPATCH":                 "1",
	}
	lookup := func(k string) string { return env[k] }
	if got := agentenv.FirstSet(lookup, agentenv.All()); got != "ANTIGRAVITY_CONVERSATION_ID" {
		t.Fatalf("FirstSet = %q, want ANTIGRAVITY_CONVERSATION_ID", got)
	}
	delete(env, "ANTIGRAVITY_CONVERSATION_ID")
	if got := agentenv.FirstSet(lookup, agentenv.All()); got != "ZN_DISPATCH" {
		t.Fatalf("FirstSet = %q, want ZN_DISPATCH", got)
	}
	delete(env, "ZN_DISPATCH")
	if got := agentenv.FirstSet(lookup, agentenv.All()); got != "" {
		t.Fatalf("FirstSet clean = %q, want empty", got)
	}
}
