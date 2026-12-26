package ready

import (
	"context"

	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/trace"
)

func checkClosingRaft(ctx context.Context, e guardutil.Env, raftID, raftDoc string, memberIDs []string) error {
	return deliveryutil.ValidateClosingRaft(ctx, e.RepoRoot, e.Environ, raftID, raftDoc, memberIDs, "origin/main", trace.IsSourcePath)
}
