package deliveryutil

import (
	"bytes"
	"context"
	"fmt"

	"znile/internal/cmd/affected"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/reachcheck"
	"znile/internal/cmd/specs"
	"znile/internal/cmd/watchcheck"
)

// TrackerStageRunners are the Go forms of the gate's tracker stages, by the zn command each is (c0524 section 9).
var TrackerStageRunners = map[string]func(context.Context, guardutil.Env, []string) int{
	"watch-check": watchcheck.Run,
	"reach-check": reachcheck.Run,
}

// RunTrackerStage runs one argv of proofcache.TrackerStageCommands in process with e's root and writers; ok is exit 0.
func RunTrackerStage(ctx context.Context, e guardutil.Env, argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	run, known := TrackerStageRunners[argv[0]]
	if !known {
		fmt.Fprintf(e.Normalized().Stderr, "no Go form of the gate's tracker stage %s\n", argv[0])
		return false
	}
	return run(ctx, e, argv[1:]) == 0
}

// OwnAcceptanceSpecs is `zn affected --project <project> --own-acceptance <paths...>` in process: the specs it prints,
// what it wrote to stderr, and whether it exited 0.
func OwnAcceptanceSpecs(ctx context.Context, e guardutil.Env, project string, paths []string) (stdout, stderr string, ok bool) {
	var out, errOut bytes.Buffer
	env := e
	env.Stdout, env.Stderr = &out, &errOut
	code := affected.Run(ctx, env, append([]string{"--project", project, "--own-acceptance"}, paths...))
	return out.String(), errOut.String(), code == 0
}

// RunSpecs is `zn specs run <args...>` in process with e's writers; ok is exit 0.
func RunSpecs(ctx context.Context, e guardutil.Env, args []string) bool {
	return specs.Run(ctx, e, append([]string{"run"}, args...)) == 0
}
