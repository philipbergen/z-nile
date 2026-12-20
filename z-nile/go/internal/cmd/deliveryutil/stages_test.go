package deliveryutil

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/proofcache"
)

// Every stage the gate runs between its static stages and its specs has a Go form finish and done run in process.
func TestTrackerStageRunnersCoverEveryStage(t *testing.T) {
	t.Parallel()
	for _, argv := range proofcache.TrackerStageCommands("abc") {
		if _, ok := TrackerStageRunners[argv[0]]; !ok {
			t.Errorf("no runner for the tracker stage %v", argv)
		}
	}
	if len(TrackerStageRunners) != len(proofcache.TrackerStages) {
		t.Errorf("runners %d, stages %d", len(TrackerStageRunners), len(proofcache.TrackerStages))
	}
	var errb bytes.Buffer
	if RunTrackerStage(context.Background(), guardutil.Env{Stderr: &errb}, []string{"no-such-stage"}) {
		t.Fatal("an unknown stage passed")
	}
	if !strings.Contains(errb.String(), "no-such-stage") {
		t.Fatalf("stderr = %q", errb.String())
	}
	if RunTrackerStage(context.Background(), guardutil.Env{}, nil) {
		t.Fatal("an empty argv passed")
	}
}
