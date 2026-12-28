package stageproof

// StagedStatus describes an active raft's staged.md merge-rehearsal state for approvals.json and web auto-land UI.
type StagedStatus struct {
	State string `json:"state"`          // "staged" | "stale" | "unstaged" | "invalid"
	Ready bool   `json:"ready"`          // true iff staged proof holds AND non-approval done preconditions hold
	Gate  string `json:"gate,omitempty"` // "static" | "affected" | "full" | "promoted"
	Main  string `json:"main,omitempty"`
	Tree  string `json:"tree,omitempty"`
	When  string `json:"when,omitempty"`
	Why   string `json:"why,omitempty"`
}

// EvaluateStatus classifies an active raft's staged.md text against current tree hash, origin/main SHA, required gate mode, and non-approval done readiness.
func EvaluateStatus(raw string, hasFile bool, raftID, curTree, mainSHA string, requiredGate GateMode, nonApprovalReady bool, notReadyWhy string) StagedStatus {
	if !hasFile {
		return StagedStatus{
			State: "unstaged",
			Ready: false,
			Why:   "not staged yet; run ./zn done " + raftID + " --stage",
		}
	}
	proof, err := Parse(raw)
	if err != nil {
		return StagedStatus{
			State: "invalid",
			Ready: false,
			Why:   err.Error(),
		}
	}
	st := StagedStatus{
		Gate: string(proof.Gate),
		Main: proof.Main,
		Tree: proof.Tree,
		When: proof.When,
	}
	if !Matches(proof, raftID, curTree, mainSHA, requiredGate) {
		st.State = "stale"
		st.Ready = false
		switch {
		case proof.Raft != raftID:
			st.Why = "raft id mismatch"
		case mainSHA == "" || proof.Main != mainSHA:
			st.Why = "origin/main moved since staging"
		case curTree == "" || proof.Tree != curTree:
			st.Why = "raft tree changed since staging"
		default:
			st.Why = "gate mode mismatch"
		}
		return st
	}
	st.State = "staged"
	if !nonApprovalReady {
		st.Ready = false
		st.Why = notReadyWhy
		return st
	}
	st.Ready = true
	st.Why = "merge rehearsal passed; final approval auto-lands via ./zn done"
	return st
}
