package stateutil

import (
	"context"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/live"
	"znile/internal/projects"
)

// LiveFields carries optional metadata fields attached to a live layer emit event.
type LiveFields struct {
	Unit      string
	Raft      string
	Project   string
	Tributary string
	Risk      string
	Activity  string
	Round     int
	Model     string
}

// LiveFieldsMap turns f into the emit fields the shared Emitter takes, leaving out the empty ones.
func LiveFieldsMap(f LiveFields) map[string]any {
	out := make(map[string]any)
	for k, v := range map[string]string{
		"unit": f.Unit, "raft": f.Raft, "project": f.Project, "tributary": f.Tributary,
		"risk": f.Risk, "activity": f.Activity, "model": f.Model,
	} {
		if v != "" {
			out[k] = v
		}
	}
	if f.Round != 0 {
		out["round"] = f.Round
	}
	return out
}

// LivePoke sends a best-effort silent poke through the shared DefaultEmitter after a publish.
func LivePoke(ctx context.Context, env guardutil.Env, reason, ref string) {
	DefaultEmitter().Poke(ctx, env, reason, ref)
}

// LiveFactsPoke wakes the readers of a facts file that was just written. Each file has its own readers, so it is sent whatever an
// earlier call came to.
func LiveFactsPoke(ctx context.Context, env guardutil.Env, facts string) {
	ask(ctx, env.Normalized(), "poke", []string{"--reason", facts}, live.Request{Op: "poke", Reason: facts}, false)
}

// LiveEmit sends a best-effort silent event through the shared DefaultEmitter (never failing or blocking a command).
func LiveEmit(ctx context.Context, env guardutil.Env, kind string, f LiveFields) {
	DefaultEmitter().Emit(ctx, env, kind, LiveFieldsMap(f))
}

// LiveSpent sends a best-effort silent spent event through the shared DefaultEmitter (never failing or blocking a command).
func LiveSpent(ctx context.Context, env guardutil.Env, unit, activity, model string, tokens *int64, seconds *float64, wall *float64) {
	var tok int64
	var sec, w float64
	if tokens != nil {
		tok = *tokens
	}
	if seconds != nil {
		sec = float64(int64(*seconds))
	}
	if wall != nil {
		w = float64(int64(*wall))
	}
	DefaultEmitter().Spent(ctx, env, unit, activity, model, tok, sec, w)
}

// LiveReleaseUnit releases any live claim held on unitID with outcome through the shared DefaultEmitter.
func LiveReleaseUnit(ctx context.Context, env guardutil.Env, unitID, outcome string) {
	DefaultEmitter().ReleaseUnit(ctx, env, unitID, outcome)
}

// ProjectOfRoot returns the registered project name owning root in dir, or "" on any error.
func ProjectOfRoot(dir, root string) string {
	reg, err := projects.Load(dir)
	if err != nil {
		return ""
	}
	if p, ok := reg.ProjectOf(root); ok {
		return p.Name
	}
	return ""
}

// ProjectOfPath returns the registered project name for a tracker item path, or "".
func ProjectOfPath(dir, itemPath string) string {
	if idx := strings.Index(itemPath, "/issues/"); idx > 0 {
		return ProjectOfRoot(dir, itemPath[:idx])
	}
	if idx := strings.Index(itemPath, "/rafts/"); idx > 0 {
		return ProjectOfRoot(dir, itemPath[:idx])
	}
	return ""
}
