package statebus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"znile/internal/gitx"
)

const (
	// HoldCauseRework indicates a lower raft has an open rework entry.
	HoldCauseRework = "rework"
	// HoldCauseStopped indicates a lower raft was stopped back to backlog.
	HoldCauseStopped = "stopped"
	// HoldCauseConflict indicates a cascade restack hit a merge conflict.
	HoldCauseConflict = "conflict"
	// HoldCauseCheckRed indicates a cascade restack failed layer or raft checks.
	HoldCauseCheckRed = "check-red"
	// HoldCauseNeedsRestack indicates the raft needs a cascade restack onto its parent.
	HoldCauseNeedsRestack = "needs-restack"
)

var stackRaftIDRe = regexp.MustCompile(`^R[0-9]{4}$`)

// ValidHoldCause reports whether cause is a recognized stack-hold cause.
func ValidHoldCause(cause string) bool {
	switch cause {
	case HoldCauseRework, HoldCauseStopped, HoldCauseConflict, HoldCauseCheckRed, HoldCauseNeedsRestack:
		return true
	default:
		return false
	}
}

func validLowerHexOID(oid string) bool {
	if len(oid) != 40 && len(oid) != 64 {
		return false
	}
	for i := 0; i < len(oid); i++ {
		c := oid[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// ParseStackHoldRecord strictly decodes and validates one rafts/<R-id>.json stack-hold record.
func ParseStackHoldRecord(expectedRaft string, raw []byte) (StackHoldRecord, error) {
	if !stackRaftIDRe.MatchString(expectedRaft) {
		return StackHoldRecord{}, fmt.Errorf("stack-hold record has invalid raft id %q", expectedRaft)
	}
	var rec StackHoldRecord
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil {
		return StackHoldRecord{}, fmt.Errorf("rafts/%s.json: invalid JSON: %w", expectedRaft, err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return StackHoldRecord{}, fmt.Errorf("rafts/%s.json: unexpected trailing JSON data", expectedRaft)
	}
	if err := validateStackHoldRecord(expectedRaft, rec); err != nil {
		return StackHoldRecord{}, err
	}
	return rec, nil
}

func validateStackHoldRecord(expectedRaft string, rec StackHoldRecord) error {
	path := fmt.Sprintf("rafts/%s.json", expectedRaft)
	if rec.Version != 1 {
		return fmt.Errorf("%s: unsupported version %d (expected 1)", path, rec.Version)
	}
	if !stackRaftIDRe.MatchString(rec.Raft) || rec.Raft != expectedRaft {
		return fmt.Errorf("%s: raft %q does not match path %q", path, rec.Raft, expectedRaft)
	}
	if !stackRaftIDRe.MatchString(rec.RootRaft) {
		return fmt.Errorf("%s: invalid root_raft %q (expected R####)", path, rec.RootRaft)
	}
	if !ValidHoldCause(rec.Cause) {
		return fmt.Errorf("%s: invalid cause %q", path, rec.Cause)
	}
	if strings.TrimSpace(rec.Detail) == "" {
		return fmt.Errorf("%s: detail must be non-empty", path)
	}
	if rec.BaseSHA != "" && !validLowerHexOID(rec.BaseSHA) {
		return fmt.Errorf("%s: invalid base_sha %q (expected empty or 40/64 lowercase hex)", path, rec.BaseSHA)
	}
	if _, err := time.Parse(time.RFC3339, rec.CreatedAt); err != nil {
		return fmt.Errorf("%s: invalid created_at %q (expected RFC3339)", path, rec.CreatedAt)
	}
	if _, err := time.Parse(time.RFC3339, rec.UpdatedAt); err != nil {
		return fmt.Errorf("%s: invalid updated_at %q (expected RFC3339)", path, rec.UpdatedAt)
	}
	return nil
}

// EncodeStackHoldRecord validates and encodes a StackHoldRecord as newline-terminated JSON.
func EncodeStackHoldRecord(rec StackHoldRecord) ([]byte, error) {
	if rec.Version == 0 {
		rec.Version = 1
	}
	if err := validateStackHoldRecord(rec.Raft, rec); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func parseStackHoldEntries(entries map[string][]byte) (map[string]StackHoldRecord, error) {
	out := make(map[string]StackHoldRecord, len(entries))
	for p, raw := range entries {
		if err := isSafeASCIIPath(p); err != nil {
			return nil, fmt.Errorf("channel stack-hold: %w", err)
		}
		parts := strings.Split(p, "/")
		if len(parts) != 2 || parts[0] != "rafts" || !strings.HasSuffix(parts[1], ".json") {
			return nil, fmt.Errorf("channel stack-hold: unexpected path %q (expected rafts/<R-id>.json)", p)
		}
		id := strings.TrimSuffix(parts[1], ".json")
		rec, err := ParseStackHoldRecord(id, raw)
		if err != nil {
			return nil, fmt.Errorf("channel stack-hold: %w", err)
		}
		out[id] = rec
	}
	return out, nil
}

func stackHoldRecordNewer(a, b StackHoldRecord) bool {
	ta, errA := time.Parse(time.RFC3339, a.UpdatedAt)
	tb, errB := time.Parse(time.RFC3339, b.UpdatedAt)
	if errA == nil && errB == nil && !ta.Equal(tb) {
		return ta.After(tb)
	}
	if a.UpdatedAt != b.UpdatedAt {
		return a.UpdatedAt > b.UpdatedAt
	}
	if a.Cause != b.Cause {
		return a.Cause > b.Cause
	}
	if a.Detail != b.Detail {
		return a.Detail > b.Detail
	}
	if a.RootRaft != b.RootRaft {
		return a.RootRaft > b.RootRaft
	}
	if a.BaseSHA != b.BaseSHA {
		return a.BaseSHA > b.BaseSHA
	}
	return a.Actor > b.Actor
}

func stackHoldRecordsEqual(a, b StackHoldRecord) bool {
	ea, err1 := EncodeStackHoldRecord(a)
	eb, err2 := EncodeStackHoldRecord(b)
	return err1 == nil && err2 == nil && bytes.Equal(ea, eb)
}

func mergeStackHoldMaps3Way(base, local, remote map[string]StackHoldRecord) map[string]StackHoldRecord {
	out := make(map[string]StackHoldRecord, len(local)+len(remote))
	allIDs := make(map[string]bool, len(local)+len(remote))
	for id := range local {
		allIDs[id] = true
	}
	for id := range remote {
		allIDs[id] = true
	}
	for id := range allIDs {
		lv, hasL := local[id]
		rv, hasR := remote[id]
		bv, hasB := base[id]
		switch {
		case hasL && hasR:
			if hasB {
				lEqB := stackHoldRecordsEqual(lv, bv)
				rEqB := stackHoldRecordsEqual(rv, bv)
				if lEqB && !rEqB {
					out[id] = rv
					continue
				}
				if rEqB && !lEqB {
					out[id] = lv
					continue
				}
			}
			if stackHoldRecordNewer(lv, rv) {
				out[id] = lv
			} else {
				out[id] = rv
			}
		case hasL:
			if hasB && stackHoldRecordsEqual(lv, bv) {
				continue // cleared on remote and unchanged locally
			}
			out[id] = lv
		case hasR:
			if hasB && stackHoldRecordsEqual(rv, bv) {
				continue // cleared locally and unchanged on remote
			}
			out[id] = rv
		}
	}
	return out
}

// ReadStackHoldsAll reads and deterministically merges local and remote refs/zn/state/stack-hold records.
func (b *Bus) ReadStackHoldsAll(ctx context.Context) (map[string]StackHoldRecord, string, error) {
	lref, _ := LocalRef(ChannelStackHold)
	rref, _ := RemoteRef(b.remoteName(), ChannelStackHold)
	lSHA, _ := b.resolveRef(ctx, lref)
	rSHA, _ := b.resolveRef(ctx, rref)
	if lSHA == "" && rSHA == "" {
		return map[string]StackHoldRecord{}, "", nil
	}
	if lSHA == rSHA || rSHA == "" || (lSHA != "" && b.isAncestor(ctx, rSHA, lSHA)) {
		lEntries, _, err := b.readChannelRef(ctx, ChannelStackHold, lref)
		if err != nil {
			return nil, "", err
		}
		lMap, err := parseStackHoldEntries(lEntries)
		if err != nil {
			return nil, "", err
		}
		return lMap, compositeSHA(lSHA, rSHA), nil
	}
	if lSHA == "" || b.isAncestor(ctx, lSHA, rSHA) {
		rEntries, _, err := b.readChannelRef(ctx, ChannelStackHold, rref)
		if err != nil {
			return nil, "", err
		}
		rMap, err := parseStackHoldEntries(rEntries)
		if err != nil {
			return nil, "", err
		}
		return rMap, compositeSHA(lSHA, rSHA), nil
	}
	lEntries, _, err := b.readChannelRef(ctx, ChannelStackHold, lref)
	if err != nil {
		return nil, "", err
	}
	rEntries, _, err := b.readChannelRef(ctx, ChannelStackHold, rref)
	if err != nil {
		return nil, "", err
	}
	var bMap map[string]StackHoldRecord
	if baseSHA := b.mergeBase(ctx, lSHA, rSHA); baseSHA != "" {
		if baseEntries, berr := b.readChannelCommit(ctx, ChannelStackHold, baseSHA); berr == nil {
			bMap, _ = parseStackHoldEntries(baseEntries)
		}
	}
	lMap, err := parseStackHoldEntries(lEntries)
	if err != nil {
		return nil, "", err
	}
	rMap, err := parseStackHoldEntries(rEntries)
	if err != nil {
		return nil, "", err
	}
	return mergeStackHoldMaps3Way(bMap, lMap, rMap), compositeSHA(lSHA, rSHA), nil
}

// MutateStackHoldsCAS atomically mutates refs/zn/state/stack-hold using compare-and-swap retries without touching refs/heads/main.
func (b *Bus) MutateStackHoldsCAS(ctx context.Context, fetch bool, fn func(cur map[string]StackHoldRecord) (map[string]StackHoldRecord, string, error)) (string, error) {
	return b.mutateStackHoldsCASOpt(ctx, fetch, false, fn)
}

func (b *Bus) mutateStackHoldsCASOpt(ctx context.Context, pushRemote, forceCommit bool, fn func(cur map[string]StackHoldRecord) (map[string]StackHoldRecord, string, error)) (string, error) {
	if fn == nil {
		return "", fmt.Errorf("statebus: MutateStackHoldsCAS callback is nil")
	}
	lref, _ := LocalRef(ChannelStackHold)
	rref, _ := RemoteRef(b.remoteName(), ChannelStackHold)
	useRemote := pushRemote && b.hasRemote(ctx)
	var lastErr error

	for attempt := 1; attempt <= maxCASAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if useRemote {
			if err := b.FetchRemoteChannels(ctx, ChannelStackHold); err != nil {
				lastErr = err
				time.Sleep(time.Duration(attempt) * 30 * time.Millisecond)
				continue
			}
		}

		var baseSHA, oldLocalSHA string
		var prevEntries map[string][]byte
		var curMap map[string]StackHoldRecord
		var err error

		if useRemote {
			prevEntries, baseSHA, err = b.readChannelRef(ctx, ChannelStackHold, rref)
			if err != nil {
				return "", err
			}
			curMap, err = parseStackHoldEntries(prevEntries)
			if err != nil {
				return "", err
			}
		} else {
			prevEntries, baseSHA, err = b.readChannelRef(ctx, ChannelStackHold, lref)
			if err != nil {
				return "", err
			}
			oldLocalSHA = baseSHA
			if baseSHA == "" {
				if rEntries, rSHA, rerr := b.readChannelRef(ctx, ChannelStackHold, rref); rerr == nil && rSHA != "" {
					prevEntries = rEntries
					baseSHA = rSHA
				}
			}
			curMap, err = parseStackHoldEntries(prevEntries)
			if err != nil {
				return "", err
			}
		}

		nextMap, msg, err := fn(curMap)
		if err != nil {
			return "", err
		}
		if len(nextMap) == 0 && baseSHA == "" && !forceCommit {
			return "", nil
		}
		nextEntries := make(map[string][]byte, len(nextMap))
		for id, rec := range nextMap {
			if rec.Raft == "" {
				rec.Raft = id
			}
			enc, encErr := EncodeStackHoldRecord(rec)
			if encErr != nil {
				return "", encErr
			}
			nextEntries["rafts/"+id+".json"] = enc
		}
		if msg == "" {
			msg = "statebus: stack-hold update"
		}
		sha, changed, err := b.commitChannelEntriesOpt(ctx, ChannelStackHold, baseSHA, prevEntries, nextEntries, msg, forceCommit)
		if err != nil {
			return "", err
		}
		if !changed && sha != "" {
			if err := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lref, sha, ""); err != nil {
				return "", err
			}
			return sha, nil
		}
		if useRemote {
			if perr := b.pushChannelRef(ctx, lref, baseSHA, sha); perr != nil {
				lastErr = perr
				if attempt < maxCASAttempts {
					time.Sleep(time.Duration(attempt) * 40 * time.Millisecond)
				}
				continue
			}
			_ = gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, rref, sha, "")
			if err := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lref, sha, ""); err != nil {
				return "", err
			}
			return sha, nil
		}
		oldLocal := oldLocalSHA
		if oldLocal == "" {
			oldLocal = gitx.ZeroOID
		}
		if uerr := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lref, sha, oldLocal); uerr != nil {
			lastErr = uerr
			if attempt < maxCASAttempts {
				time.Sleep(time.Duration(attempt) * 30 * time.Millisecond)
			}
			continue
		}
		return sha, nil
	}
	return "", fmt.Errorf("statebus: stack-hold CAS failed after %d attempts: %w", maxCASAttempts, lastErr)
}

func (b *Bus) remapStackHoldChannel(ctx context.Context, mapping map[string]string, pushRemote bool, msg string, forceCommit bool) (bool, error) {
	lRef, _ := LocalRef(ChannelStackHold)
	rRef, _ := RemoteRef(b.remoteName(), ChannelStackHold)
	_, hasLocal := b.resolveRef(ctx, lRef)
	_, hasRemote := b.resolveRef(ctx, rRef)
	if !hasLocal && !hasRemote {
		return false, nil
	}
	applied := false
	_, err := b.mutateStackHoldsCASOpt(ctx, pushRemote, forceCommit, func(cur map[string]StackHoldRecord) (map[string]StackHoldRecord, string, error) {
		changed := false
		next := make(map[string]StackHoldRecord, len(cur))
		for id, rec := range cur {
			target := id
			if mapped, ok := mapping[id]; ok && mapped != id {
				target = mapped
				changed = true
			}
			rec.Raft = target
			if mappedRoot, ok := mapping[rec.RootRaft]; ok && mappedRoot != rec.RootRaft {
				rec.RootRaft = mappedRoot
				changed = true
			}
			if existing, dup := next[target]; dup {
				if stackHoldRecordNewer(existing, rec) {
					next[target] = existing
					continue
				}
			}
			next[target] = rec
		}
		if changed || forceCommit {
			applied = true
		}
		if !changed {
			return cur, msg, nil
		}
		return next, msg, nil
	})
	return applied, err
}
