package deliveryutil

import "znile/internal/cmd/stateutil"

// Emitter is stateutil.Emitter: the one live-layer emitter Wave B and Wave C share (G3, zz-arch Rule 5).
type Emitter = stateutil.Emitter

// FiledReview is stateutil.FiledReview: one review or refutation file staged by a commit.
type FiledReview = stateutil.FiledReview

// LiveUnavailable and LiveTimeout are stateutil's livecall.luau exit codes.
const (
	LiveUnavailable = stateutil.LiveUnavailable
	LiveTimeout     = stateutil.LiveTimeout
)

// NewEmitter returns a fresh stateutil.Emitter with its own first-failure latch.
func NewEmitter() *Emitter { return stateutil.NewEmitter() }

// DefaultEmitter returns the process-scoped stateutil emitter every command shares.
func DefaultEmitter() *Emitter { return stateutil.DefaultEmitter() }

// ClipLiveReason delegates to stateutil.ClipLiveReason.
func ClipLiveReason(text string) string { return stateutil.ClipLiveReason(text) }

// BuildEmitArgs delegates to stateutil.BuildEmitArgs.
func BuildEmitArgs(kind string, fields map[string]any) (args []string, ignored []string) {
	return stateutil.BuildEmitArgs(kind, fields)
}
