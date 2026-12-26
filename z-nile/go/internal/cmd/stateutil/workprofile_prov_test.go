package stateutil

import "testing"

func TestRaftedProblemAcceptsValidProfileOnly(t *testing.T) {
	t.Parallel()
	base := "# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n"
	cases := []struct {
		detail string
		ok     bool
	}{
		{"raft=R0010", true},
		{"raft=R0010; profile=fast", true},
		{"raft=R0010; via=dispatch:z-raft", true},
		{"raft=R0010; via=dispatch:z-raft; profile=standard", true},
		{"raft=R0010; profile=none", false},
		{"raft=R0010; profile=BAD", false},
		{"raft=R0010; via=dispatch:z-raft; profile=none", false},
		{"raft=R0010; profile=fast; extra=1", false},
	}
	for _, tc := range cases {
		next := base + "| 2026-12-25 10:00 | rafted | human:pat | " + tc.detail + " |\n"
		prob := RaftedProblem(base, true, next, "c0010", "R0010")
		if tc.ok && prob != "" {
			t.Errorf("RaftedProblem(%q) = %q, want empty", tc.detail, prob)
		}
		if !tc.ok && prob == "" {
			t.Errorf("RaftedProblem(%q) = empty, want refusal", tc.detail)
		}
	}
}
