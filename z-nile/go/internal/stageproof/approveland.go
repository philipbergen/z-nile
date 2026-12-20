package stageproof

// LandFact holds the preconditions evaluated when deciding whether an approval should auto-land its raft.
type LandFact struct {
	Active         bool
	RaftID         string
	AllApproved    bool
	HasOpenRework  bool
	StackHeld      bool
	CleanTree      bool
	OnTopLayer     bool
	ReviewOK       bool
	TraceOK        bool
	LayersFinished bool
	OnUnlanded     bool
	DeferDone      bool
}

// LandDecision is the outcome of Decide and the first unmet rule when Land is false.
type LandDecision struct {
	Land bool
	Why  string
}

// Decide reports whether an active raft should auto-land now, returning the first unmet rule otherwise.
func Decide(f LandFact) LandDecision {
	switch {
	case !f.Active:
		return LandDecision{Land: false, Why: "not an active raft"}
	case f.RaftID == "":
		return LandDecision{Land: false, Why: "missing raft id"}
	case f.DeferDone:
		return LandDecision{Land: false, Why: "auto-land deferred (ZN_APPROVE_NO_DONE=1)"}
	case !f.AllApproved:
		return LandDecision{Land: false, Why: "not all member approvals hold"}
	case f.HasOpenRework:
		return LandDecision{Land: false, Why: "member has open rework"}
	case f.StackHeld:
		return LandDecision{Land: false, Why: "raft is held in inbox pending stack resolution"}
	case !f.CleanTree:
		return LandDecision{Land: false, Why: "worktree is not clean"}
	case !f.OnTopLayer:
		return LandDecision{Land: false, Why: "worktree is not on the top layer"}
	case !f.ReviewOK:
		return LandDecision{Land: false, Why: "final review is not resolved"}
	case !f.TraceOK:
		return LandDecision{Land: false, Why: "trace --check does not pass"}
	case !f.LayersFinished:
		return LandDecision{Land: false, Why: "not all layers are finished and stacked"}
	case f.OnUnlanded:
		return LandDecision{Land: false, Why: "raft is built on an unlanded raft"}
	default:
		return LandDecision{Land: true}
	}
}
