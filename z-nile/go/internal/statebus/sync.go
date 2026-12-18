package statebus

import (
	"context"
	"fmt"
	"time"

	"znile/internal/gitx"
)

func (b *Bus) isAncestor(ctx context.Context, anc, desc string) bool {
	if anc == "" || desc == "" {
		return false
	}
	if anc == desc {
		return true
	}
	_, _, err := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, "merge-base", "--is-ancestor", anc, desc)
	return err == nil
}

// SyncChannel fetches, deterministically merges, updates local ref, and pushes one refs/zn/state/<ch> channel without touching main.
func (b *Bus) SyncChannel(ctx context.Context, ch Channel) (SyncResult, error) {
	lref, err := LocalRef(ch)
	if err != nil {
		return SyncResult{}, err
	}
	rref, err := RemoteRef(b.remoteName(), ch)
	if err != nil {
		return SyncResult{}, err
	}
	res := SyncResult{Channel: ch}
	res.LocalBefore, _ = b.resolveRef(ctx, lref)
	res.RemoteBefore, _ = b.resolveRef(ctx, rref)

	if !b.hasRemote(ctx) {
		res.LocalAfter = res.LocalBefore
		res.RemoteAfter = res.RemoteBefore
		return res, nil
	}

	var lastErr error
	for attempt := 1; attempt <= maxCASAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if err := b.FetchRemoteChannels(ctx, ch); err != nil {
			lastErr = err
			if attempt < maxCASAttempts {
				time.Sleep(time.Duration(attempt) * 30 * time.Millisecond)
			}
			continue
		}

		localEntries, localSHA, err := b.readChannelRef(ctx, ch, lref)
		if err != nil {
			return res, err
		}
		remoteEntries, remoteSHA, err := b.readChannelRef(ctx, ch, rref)
		if err != nil {
			return res, err
		}

		if localSHA == "" && remoteSHA == "" {
			res.LocalAfter = ""
			res.RemoteAfter = ""
			return res, nil
		}
		if localSHA == remoteSHA {
			res.LocalAfter = localSHA
			res.RemoteAfter = remoteSHA
			return res, nil
		}
		// Fast-forward local to remote if local is empty or ancestor of remote
		if localSHA == "" || b.isAncestor(ctx, localSHA, remoteSHA) {
			if err := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lref, remoteSHA, ""); err != nil {
				return res, err
			}
			res.LocalAfter = remoteSHA
			res.RemoteAfter = remoteSHA
			res.Changed = localSHA != remoteSHA
			return res, nil
		}
		// Fast-forward push if remote is empty or ancestor of local
		if remoteSHA == "" || b.isAncestor(ctx, remoteSHA, localSHA) {
			if err := b.pushChannelRef(ctx, lref, remoteSHA, localSHA); err != nil {
				lastErr = err
				if attempt < maxCASAttempts {
					time.Sleep(time.Duration(attempt) * 40 * time.Millisecond)
				}
				continue
			}
			_ = gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, rref, localSHA, "")
			res.LocalAfter = localSHA
			res.RemoteAfter = localSHA
			res.Pushed = true
			res.Changed = true
			return res, nil
		}

		// Diverged: deterministically merge local and remote entries on top of remoteSHA so push is a fast-forward.
		mergedEntries, err := mergeChannelEntries(ch, localEntries, remoteEntries)
		if err != nil {
			return res, err
		}
		sha, changed, err := b.commitChannelEntries(ctx, ch, remoteSHA, remoteEntries, mergedEntries, "statebus: sync "+string(ch))
		if err != nil {
			return res, err
		}
		if !changed {
			if err := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lref, remoteSHA, ""); err != nil {
				return res, err
			}
			res.LocalAfter = remoteSHA
			res.RemoteAfter = remoteSHA
			res.Changed = true
			return res, nil
		}
		if err := b.pushChannelRef(ctx, lref, remoteSHA, sha); err != nil {
			lastErr = err
			if attempt < maxCASAttempts {
				time.Sleep(time.Duration(attempt) * 40 * time.Millisecond)
			}
			continue
		}
		_ = gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, rref, sha, "")
		if err := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lref, sha, ""); err != nil {
			return res, err
		}
		res.LocalAfter = sha
		res.RemoteAfter = sha
		res.Pushed = true
		res.Changed = true
		return res, nil
	}
	return res, fmt.Errorf("statebus: sync %s failed after %d attempts: %w", ch, maxCASAttempts, lastErr)
}

func mergeChannelEntries(ch Channel, localEntries, remoteEntries map[string][]byte) (map[string][]byte, error) {
	out := make(map[string][]byte)
	switch ch {
	case ChannelStatus:
		lMap, err := parseStatusEntries(localEntries)
		if err != nil {
			return nil, err
		}
		rMap, err := parseStatusEntries(remoteEntries)
		if err != nil {
			return nil, err
		}
		for id, rec := range mergeStatusMaps(lMap, rMap) {
			enc, err := EncodeStatusRecord(rec)
			if err != nil {
				return nil, err
			}
			out["items/"+id+".json"] = enc
		}
	case ChannelClaims:
		lMap, err := parseClaimsEntries(localEntries)
		if err != nil {
			return nil, err
		}
		rMap, err := parseClaimsEntries(remoteEntries)
		if err != nil {
			return nil, err
		}
		for host, c := range MergeHostMap(lMap, rMap, hostClaimsNewer) {
			enc, err := EncodeHostClaims(c)
			if err != nil {
				return nil, err
			}
			out["hosts/"+host+".json"] = enc
		}
	case ChannelHeartbeats:
		lMap, err := parseHeartbeatsEntries(localEntries)
		if err != nil {
			return nil, err
		}
		rMap, err := parseHeartbeatsEntries(remoteEntries)
		if err != nil {
			return nil, err
		}
		for host, h := range MergeHostMap(lMap, rMap, hostHeartbeatsNewer) {
			enc, err := EncodeHostHeartbeats(h)
			if err != nil {
				return nil, err
			}
			out["hosts/"+host+".json"] = enc
		}
	case ChannelSpend:
		lMap, err := parseSpendEntries(localEntries)
		if err != nil {
			return nil, err
		}
		rMap, err := parseSpendEntries(remoteEntries)
		if err != nil {
			return nil, err
		}
		merged, err := mergeSpendMaps(rMap, lMap)
		if err != nil {
			return nil, err
		}
		for id, writers := range merged {
			for w, body := range writers {
				out["items/"+id+"/"+w+".tsv"] = []byte(body)
			}
		}
	default:
		return nil, fmt.Errorf("unknown channel %q", ch)
	}
	return out, nil
}
