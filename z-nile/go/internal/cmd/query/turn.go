package query

import (
	"os"
	"path/filepath"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/store"
)

// TurnFor is the turn (f0661) item takes for activity, read from its document and its raft's members: the one reader
// every command that names a model asks (./zn model --for, the lifecycle guard, dispatch, idea, approve).
func TurnFor(dir string, tracker *store.Tracker, item *store.Item, activity string) (int, error) {
	if item == nil {
		return 0, nil
	}
	raft := ""
	if item.Kind == store.KindRaft {
		raft = item.ID
	} else if raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc))); err == nil {
		raft = cli.LenientFront(string(raw))["raft"]
	}
	var members []string
	if raft != "" && (item.Kind == store.KindRaft || guardutil.RaftStep(activity)) && tracker != nil {
		items, err := tracker.Members(raft)
		if err != nil {
			return 0, err
		}
		for _, m := range items {
			members = append(members, m.ID)
		}
	}
	return guardutil.TicketTurn(item.ID, raft, members, activity), nil
}
