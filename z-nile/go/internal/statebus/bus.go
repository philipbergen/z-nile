package statebus

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"znile/internal/gitx"
	"znile/internal/publish"
)

const maxCASAttempts = 5

func (b *Bus) remoteName() string {
	if b.Remote != "" {
		return b.Remote
	}
	return "origin"
}

func (b *Bus) hasRemote(ctx context.Context) bool {
	if b.RepoRoot == "" {
		return false
	}
	out, _, err := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, "remote", "get-url", b.remoteName())
	return err == nil && strings.TrimSpace(out) != ""
}

func (b *Bus) resolveRef(ctx context.Context, ref string) (string, bool) {
	if b.RepoRoot == "" || ref == "" {
		return "", false
	}
	out, _, err := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil {
		return "", false
	}
	sha := strings.TrimSpace(out)
	if !ValidHexOID(sha) {
		return "", false
	}
	return sha, true
}

func (b *Bus) brokerConfig() (dir, token string) {
	dir = b.BrokerDir
	token = b.BrokerToken
	if dir != "" {
		return dir, token
	}
	if b.Env != nil {
		for _, kv := range b.Env {
			if v, ok := strings.CutPrefix(kv, "ZN_PUBLISH_BROKER="); ok {
				dir = v
			} else if v, ok := strings.CutPrefix(kv, "ZN_PUBLISH_TOKEN="); ok && token == "" {
				token = v
			}
		}
		return dir, token
	}
	dir = os.Getenv("ZN_PUBLISH_BROKER")
	if token == "" {
		token = os.Getenv("ZN_PUBLISH_TOKEN")
	}
	return dir, token
}

func (b *Bus) authorIdentity() (name, email string) {
	name = b.AuthorName
	email = b.AuthorEmail
	if name == "" {
		name = "z-nile statebus"
	}
	if email == "" {
		email = "statebus@z-nile.local"
	}
	return name, email
}

// FetchRemoteChannels fetches operational state bus channels from remote into refs/zn/remote/<remote>/state/*.
func (b *Bus) FetchRemoteChannels(ctx context.Context, channels ...Channel) error {
	if !b.hasRemote(ctx) {
		return nil
	}
	remote := b.remoteName()
	if len(channels) == 0 {
		spec := fmt.Sprintf("+%s*:%s%s/state/*", RefPrefix, RemoteRefPrefix, remote)
		_, stderr, err := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, "fetch", "-q", "--no-tags", remote, spec)
		if err != nil {
			msg := strings.TrimSpace(stderr)
			if isMissingRemoteRefMsg(msg) {
				return nil
			}
			return fmt.Errorf("fetch statebus channels from %s: %s (%w)", remote, msg, err)
		}
		return nil
	}
	var specs []string
	for _, ch := range channels {
		lref, err := LocalRef(ch)
		if err != nil {
			return err
		}
		rref, err := RemoteRef(remote, ch)
		if err != nil {
			return err
		}
		specs = append(specs, "+"+lref+":"+rref)
	}
	args := append([]string{"fetch", "-q", "--no-tags", remote}, specs...)
	_, stderr, err := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, args...)
	if err != nil {
		msg := strings.TrimSpace(stderr)
		if isMissingRemoteRefMsg(msg) {
			return nil
		}
		return fmt.Errorf("fetch statebus %v from %s: %s (%w)", channels, remote, msg, err)
	}
	return nil
}

func isMissingRemoteRefMsg(msg string) bool {
	low := strings.ToLower(msg)
	return strings.Contains(low, "couldn't find remote ref") ||
		strings.Contains(low, "could not find remote ref") ||
		strings.Contains(low, "no such ref was fetched")
}

func compositeSHA(localSHA, remoteSHA string) string {
	if localSHA == "" && remoteSHA == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(localSHA + ":" + remoteSHA))
	return hex.EncodeToString(sum[:])
}

func (b *Bus) readChannelRef(ctx context.Context, ch Channel, ref string) (map[string][]byte, string, error) {
	sha, ok := b.resolveRef(ctx, ref)
	if !ok {
		return map[string][]byte{}, "", nil
	}
	entries, err := readCommitTreeStrict(ctx, b.RepoRoot, b.Env, sha)
	if err != nil {
		return nil, "", err
	}
	if err := ValidateChannelTree(ch, entries); err != nil {
		return nil, "", err
	}
	return entries, sha, nil
}

func parseStatusEntries(entries map[string][]byte) (map[string]StatusRecord, error) {
	out := make(map[string]StatusRecord, len(entries))
	for p, raw := range entries {
		name, ok := strings.CutPrefix(p, "items/")
		if !ok || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		rec, err := ParseStatusRecord(id, raw)
		if err != nil {
			return nil, err
		}
		out[id] = rec
	}
	return out, nil
}

func mergeUnblockedEvents(a, b []UnblockedEvent) []UnblockedEvent {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]UnblockedEvent, 0, len(a)+len(b))
	add := func(list []UnblockedEvent) {
		for _, ev := range list {
			key := ev.When + "\x00" + ev.Actor
			if !seen[key] {
				seen[key] = true
				out = append(out, ev)
			}
		}
	}
	add(a)
	add(b)
	sort.Slice(out, func(i, j int) bool {
		if out[i].When != out[j].When {
			return out[i].When < out[j].When
		}
		return out[i].Actor < out[j].Actor
	})
	return out
}

func statusRecordNewer(a, b StatusRecord) bool {
	if a.UpdatedAt != b.UpdatedAt {
		return a.UpdatedAt > b.UpdatedAt
	}
	if a.Stamp != b.Stamp {
		return a.Stamp > b.Stamp
	}
	if a.BaseDocBlob != b.BaseDocBlob {
		return a.BaseDocBlob > b.BaseDocBlob
	}
	return a.Actor > b.Actor
}

func mergeStatusMaps(local, remote map[string]StatusRecord) map[string]StatusRecord {
	out := make(map[string]StatusRecord, len(local)+len(remote))
	for id, rv := range remote {
		out[id] = rv
	}
	for id, lv := range local {
		rv, exists := out[id]
		if !exists {
			out[id] = lv
			continue
		}
		chosen := rv
		if statusRecordNewer(lv, rv) {
			chosen = lv
		}
		chosen.Unblocked = mergeUnblockedEvents(rv.Unblocked, lv.Unblocked)
		out[id] = chosen
	}
	return out
}

// ReadStatusAll reads and deterministically merges local and remote refs/zn/state/status records.
func (b *Bus) ReadStatusAll(ctx context.Context) (map[string]StatusRecord, string, error) {
	lref, _ := LocalRef(ChannelStatus)
	rref, _ := RemoteRef(b.remoteName(), ChannelStatus)
	lEntries, lSHA, err := b.readChannelRef(ctx, ChannelStatus, lref)
	if err != nil {
		return nil, "", err
	}
	rEntries, rSHA, err := b.readChannelRef(ctx, ChannelStatus, rref)
	if err != nil {
		return nil, "", err
	}
	lMap, err := parseStatusEntries(lEntries)
	if err != nil {
		return nil, "", err
	}
	rMap, err := parseStatusEntries(rEntries)
	if err != nil {
		return nil, "", err
	}
	return mergeStatusMaps(lMap, rMap), compositeSHA(lSHA, rSHA), nil
}

func parseClaimsEntries(entries map[string][]byte) (map[string]HostClaims, error) {
	out := make(map[string]HostClaims, len(entries))
	for p, raw := range entries {
		name, ok := strings.CutPrefix(p, "hosts/")
		if !ok || !strings.HasSuffix(name, ".json") {
			continue
		}
		host := strings.TrimSuffix(name, ".json")
		c, err := ParseHostClaims(host, raw)
		if err != nil {
			return nil, err
		}
		out[host] = c
	}
	return out, nil
}

func hostClaimsNewer(a, b HostClaims) bool {
	if a.UpdatedAt != b.UpdatedAt {
		return a.UpdatedAt > b.UpdatedAt
	}
	if a.Seq != b.Seq {
		return a.Seq > b.Seq
	}
	ab, _ := EncodeHostClaims(a)
	bb, _ := EncodeHostClaims(b)
	return string(ab) > string(bb)
}

// ReadClaimsAll reads and deterministically merges local and remote refs/zn/state/claims records.
func (b *Bus) ReadClaimsAll(ctx context.Context) (map[string]HostClaims, string, error) {
	lref, _ := LocalRef(ChannelClaims)
	rref, _ := RemoteRef(b.remoteName(), ChannelClaims)
	lEntries, lSHA, err := b.readChannelRef(ctx, ChannelClaims, lref)
	if err != nil {
		return nil, "", err
	}
	rEntries, rSHA, err := b.readChannelRef(ctx, ChannelClaims, rref)
	if err != nil {
		return nil, "", err
	}
	lMap, err := parseClaimsEntries(lEntries)
	if err != nil {
		return nil, "", err
	}
	rMap, err := parseClaimsEntries(rEntries)
	if err != nil {
		return nil, "", err
	}
	return MergeHostMap(lMap, rMap, hostClaimsNewer), compositeSHA(lSHA, rSHA), nil
}

func parseHeartbeatsEntries(entries map[string][]byte) (map[string]HostHeartbeats, error) {
	out := make(map[string]HostHeartbeats, len(entries))
	for p, raw := range entries {
		name, ok := strings.CutPrefix(p, "hosts/")
		if !ok || !strings.HasSuffix(name, ".json") {
			continue
		}
		host := strings.TrimSuffix(name, ".json")
		h, err := ParseHostHeartbeats(host, raw)
		if err != nil {
			return nil, err
		}
		out[host] = h
	}
	return out, nil
}

func hostHeartbeatsNewer(a, b HostHeartbeats) bool {
	if a.UpdatedAt != b.UpdatedAt {
		return a.UpdatedAt > b.UpdatedAt
	}
	if a.Seq != b.Seq {
		return a.Seq > b.Seq
	}
	ab, _ := EncodeHostHeartbeats(a)
	bb, _ := EncodeHostHeartbeats(b)
	return string(ab) > string(bb)
}

// ReadHeartbeatsAll reads and deterministically merges local and remote refs/zn/state/heartbeats records.
func (b *Bus) ReadHeartbeatsAll(ctx context.Context) (map[string]HostHeartbeats, string, error) {
	lref, _ := LocalRef(ChannelHeartbeats)
	rref, _ := RemoteRef(b.remoteName(), ChannelHeartbeats)
	lEntries, lSHA, err := b.readChannelRef(ctx, ChannelHeartbeats, lref)
	if err != nil {
		return nil, "", err
	}
	rEntries, rSHA, err := b.readChannelRef(ctx, ChannelHeartbeats, rref)
	if err != nil {
		return nil, "", err
	}
	lMap, err := parseHeartbeatsEntries(lEntries)
	if err != nil {
		return nil, "", err
	}
	rMap, err := parseHeartbeatsEntries(rEntries)
	if err != nil {
		return nil, "", err
	}
	return MergeHostMap(lMap, rMap, hostHeartbeatsNewer), compositeSHA(lSHA, rSHA), nil
}

func parseSpendEntries(entries map[string][]byte) (map[string]map[string]string, error) {
	out := make(map[string]map[string]string)
	for p, raw := range entries {
		parts := strings.Split(p, "/")
		if len(parts) != 3 || parts[0] != "items" || !strings.HasSuffix(parts[2], ".tsv") {
			continue
		}
		id := parts[1]
		writer := strings.TrimSuffix(parts[2], ".tsv")
		if out[id] == nil {
			out[id] = make(map[string]string)
		}
		out[id][writer] = string(raw)
	}
	return out, nil
}

func mergeSpendMaps(remote, local map[string]map[string]string) (map[string]map[string]string, error) {
	out := make(map[string]map[string]string, len(remote)+len(local))
	for id, writers := range remote {
		dst := make(map[string]string, len(writers))
		for w, body := range writers {
			dst[w] = body
		}
		out[id] = dst
	}
	for id, writers := range local {
		if out[id] == nil {
			out[id] = make(map[string]string, len(writers))
		}
		for w, body := range writers {
			if existing, ok := out[id][w]; ok {
				merged, err := MergeSpendTSV(existing, body)
				if err != nil {
					return nil, err
				}
				out[id][w] = merged
			} else {
				merged, err := MergeSpendTSV("", body)
				if err != nil {
					return nil, err
				}
				out[id][w] = merged
			}
		}
	}
	return out, nil
}

// ReadSpendAll reads and merges local and remote refs/zn/state/spend TSV blobs keyed by item ID and writer stem.
func (b *Bus) ReadSpendAll(ctx context.Context) (map[string]map[string]string, string, error) {
	lref, _ := LocalRef(ChannelSpend)
	rref, _ := RemoteRef(b.remoteName(), ChannelSpend)
	lEntries, lSHA, err := b.readChannelRef(ctx, ChannelSpend, lref)
	if err != nil {
		return nil, "", err
	}
	rEntries, rSHA, err := b.readChannelRef(ctx, ChannelSpend, rref)
	if err != nil {
		return nil, "", err
	}
	lMap, err := parseSpendEntries(lEntries)
	if err != nil {
		return nil, "", err
	}
	rMap, err := parseSpendEntries(rEntries)
	if err != nil {
		return nil, "", err
	}
	merged, err := mergeSpendMaps(rMap, lMap)
	if err != nil {
		return nil, "", err
	}
	return merged, compositeSHA(lSHA, rSHA), nil
}

// ReadSpendForItem reads and merges local and remote spend TSV blobs for one item ID.
func (b *Bus) ReadSpendForItem(ctx context.Context, id string) (map[string]string, error) {
	all, _, err := b.ReadSpendAll(ctx)
	if err != nil {
		return nil, err
	}
	if m, ok := all[id]; ok {
		return m, nil
	}
	return map[string]string{}, nil
}

func (b *Bus) commitChannelEntries(ctx context.Context, ch Channel, parentSHA string, prevEntries, nextEntries map[string][]byte, msg string) (string, bool, error) {
	if err := ValidateChannelTree(ch, nextEntries); err != nil {
		return "", false, err
	}
	changes := make([]gitx.TreeChange, 0)
	for p := range prevEntries {
		if _, keep := nextEntries[p]; !keep {
			changes = append(changes, gitx.TreeChange{Path: p, Delete: true})
		}
	}
	paths := make([]string, 0, len(nextEntries))
	for p := range nextEntries {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		nb := nextEntries[p]
		if pb, exists := prevEntries[p]; exists && bytes.Equal(pb, nb) {
			continue
		}
		changes = append(changes, gitx.TreeChange{Path: p, Content: nb, Mode: "100644"})
	}
	if len(changes) == 0 && parentSHA != "" {
		return parentSHA, false, nil
	}
	authorName, authorEmail := b.authorIdentity()
	if msg == "" {
		msg = "statebus: update " + string(ch)
	}
	sha, err := gitx.PlumbingCommit(ctx, b.RepoRoot, changes, gitx.CommitOptions{
		Parent:      parentSHA,
		Message:     msg,
		AuthorName:  authorName,
		AuthorEmail: authorEmail,
		Env:         b.Env,
	})
	if err != nil {
		return "", false, err
	}
	return sha, true, nil
}

func (b *Bus) pushChannelRef(ctx context.Context, ref, oldRemoteSHA, newSHA string) error {
	brokerDir, brokerTok := b.brokerConfig()
	if brokerDir != "" {
		return publish.BrokerPushRef(ctx, brokerDir, brokerTok, ref, newSHA)
	}
	leaseOID := oldRemoteSHA
	if leaseOID == "" {
		leaseOID = gitx.ZeroOID
	}
	lease := fmt.Sprintf("--force-with-lease=%s:%s", ref, leaseOID)
	refspec := fmt.Sprintf("%s:%s", newSHA, ref)
	_, stderr, err := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, "push", "-q", lease, b.remoteName(), refspec)
	if err != nil {
		return fmt.Errorf("push %s: %s (%w)", ref, strings.TrimSpace(stderr), err)
	}
	return nil
}

// MutateStatusCAS atomically mutates refs/zn/state/status using compare-and-swap retries without touching refs/heads/main.
func (b *Bus) MutateStatusCAS(ctx context.Context, pushRemote bool, fn func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error)) (string, error) {
	if fn == nil {
		return "", fmt.Errorf("statebus: MutateStatusCAS callback is nil")
	}
	lref, _ := LocalRef(ChannelStatus)
	rref, _ := RemoteRef(b.remoteName(), ChannelStatus)
	useRemote := pushRemote && b.hasRemote(ctx)
	var lastErr error

	for attempt := 1; attempt <= maxCASAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if useRemote {
			if err := b.FetchRemoteChannels(ctx, ChannelStatus); err != nil {
				lastErr = err
				time.Sleep(time.Duration(attempt) * 30 * time.Millisecond)
				continue
			}
		}

		var baseSHA string
		var prevEntries map[string][]byte
		var curMap map[string]StatusRecord
		var err error

		if useRemote {
			prevEntries, baseSHA, err = b.readChannelRef(ctx, ChannelStatus, rref)
			if err != nil {
				return "", err
			}
			curMap, err = parseStatusEntries(prevEntries)
			if err != nil {
				return "", err
			}
		} else {
			prevEntries, baseSHA, err = b.readChannelRef(ctx, ChannelStatus, lref)
			if err != nil {
				return "", err
			}
			curMap, err = parseStatusEntries(prevEntries)
			if err != nil {
				return "", err
			}
		}

		nextMap, msg, err := fn(curMap)
		if err != nil {
			return "", err
		}
		nextEntries := make(map[string][]byte, len(nextMap))
		for id, rec := range nextMap {
			if rec.ID == "" {
				rec.ID = id
			}
			enc, encErr := EncodeStatusRecord(rec)
			if encErr != nil {
				return "", encErr
			}
			nextEntries["items/"+id+".json"] = enc
		}
		sha, changed, err := b.commitChannelEntries(ctx, ChannelStatus, baseSHA, prevEntries, nextEntries, msg)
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
		oldLocal := baseSHA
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
	return "", fmt.Errorf("statebus: status CAS failed after %d attempts: %w", maxCASAttempts, lastErr)
}

// WriteLocalClaims commits one host's claims to local refs/zn/state/claims with zero network I/O.
func (b *Bus) WriteLocalClaims(ctx context.Context, host string, c HostClaims) (string, error) {
	slug := SanitizeHostSlug(host)
	if !ValidHostSlug(host) {
		return "", fmt.Errorf("invalid host slug %q", host)
	}
	c.Host = slug
	if c.Version == 0 {
		c.Version = 1
	}
	enc, err := EncodeHostClaims(c)
	if err != nil {
		return "", err
	}
	lref, _ := LocalRef(ChannelClaims)
	prevEntries, baseSHA, err := b.readChannelRef(ctx, ChannelClaims, lref)
	if err != nil {
		return "", err
	}
	nextEntries := make(map[string][]byte, len(prevEntries)+1)
	for k, v := range prevEntries {
		nextEntries[k] = v
	}
	nextEntries["hosts/"+slug+".json"] = enc
	sha, changed, err := b.commitChannelEntries(ctx, ChannelClaims, baseSHA, prevEntries, nextEntries, "statebus: claims "+slug)
	if err != nil {
		return "", err
	}
	if changed {
		if err := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lref, sha, ""); err != nil {
			return "", err
		}
	}
	return sha, nil
}

// WriteLocalHeartbeats commits one host's worker heartbeats to local refs/zn/state/heartbeats with zero network I/O.
func (b *Bus) WriteLocalHeartbeats(ctx context.Context, host string, h HostHeartbeats) (string, error) {
	if !ValidHostSlug(host) {
		return "", fmt.Errorf("invalid host slug %q", host)
	}
	h.Host = host
	if h.Version == 0 {
		h.Version = 1
	}
	enc, err := EncodeHostHeartbeats(h)
	if err != nil {
		return "", err
	}
	lref, _ := LocalRef(ChannelHeartbeats)
	prevEntries, baseSHA, err := b.readChannelRef(ctx, ChannelHeartbeats, lref)
	if err != nil {
		return "", err
	}
	nextEntries := make(map[string][]byte, len(prevEntries)+1)
	for k, v := range prevEntries {
		nextEntries[k] = v
	}
	nextEntries["hosts/"+host+".json"] = enc
	sha, changed, err := b.commitChannelEntries(ctx, ChannelHeartbeats, baseSHA, prevEntries, nextEntries, "statebus: heartbeats "+host)
	if err != nil {
		return "", err
	}
	if changed {
		if err := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lref, sha, ""); err != nil {
			return "", err
		}
	}
	return sha, nil
}

// AppendLocalSpend normalizes writer keys, merges TSV rows, and commits to local refs/zn/state/spend with zero network I/O.
func (b *Bus) AppendLocalSpend(ctx context.Context, writes map[string]map[string]string, msg string) (string, error) {
	if len(writes) == 0 {
		lref, _ := LocalRef(ChannelSpend)
		sha, _ := b.resolveRef(ctx, lref)
		return sha, nil
	}
	lref, _ := LocalRef(ChannelSpend)
	prevEntries, baseSHA, err := b.readChannelRef(ctx, ChannelSpend, lref)
	if err != nil {
		return "", err
	}
	nextEntries := make(map[string][]byte, len(prevEntries)+len(writes))
	for k, v := range prevEntries {
		nextEntries[k] = v
	}
	ids := make([]string, 0, len(writes))
	for id := range writes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !ValidItemID(id) {
			return "", fmt.Errorf("statebus: invalid item id %q for spend write", id)
		}
		writers := writes[id]
		wKeys := make([]string, 0, len(writers))
		for w := range writers {
			wKeys = append(wKeys, w)
		}
		sort.Strings(wKeys)
		for _, rawWriter := range wKeys {
			canon, err := CanonicalWriterKey(rawWriter)
			if err != nil {
				return "", err
			}
			path := "items/" + id + "/" + canon + ".tsv"
			existing := ""
			if prev, ok := nextEntries[path]; ok {
				existing = string(prev)
			}
			merged, err := MergeSpendTSV(existing, writers[rawWriter])
			if err != nil {
				return "", fmt.Errorf("%s: %w", path, err)
			}
			nextEntries[path] = []byte(merged)
		}
	}
	if msg == "" {
		msg = "statebus: spend"
	}
	sha, changed, err := b.commitChannelEntries(ctx, ChannelSpend, baseSHA, prevEntries, nextEntries, msg)
	if err != nil {
		return "", err
	}
	if changed {
		if err := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lref, sha, ""); err != nil {
			return "", err
		}
	}
	return sha, nil
}

// RemapItemIDs remaps item paths and IDs across refs/zn/state/status and refs/zn/state/spend for renumber and compact.
func (b *Bus) RemapItemIDs(ctx context.Context, mapping map[string]string, pushRemote bool, msg string) error {
	if len(mapping) == 0 {
		return nil
	}
	for oldID, newID := range mapping {
		if !ValidItemID(oldID) || !ValidItemID(newID) {
			return fmt.Errorf("statebus remap: invalid mapping %q -> %q", oldID, newID)
		}
	}
	if msg == "" {
		msg = "statebus: remap item ids"
	}

	// 1. Remap status channel
	lStatusRef, _ := LocalRef(ChannelStatus)
	rStatusRef, _ := RemoteRef(b.remoteName(), ChannelStatus)
	if pushRemote && b.hasRemote(ctx) {
		_ = b.FetchRemoteChannels(ctx, ChannelStatus, ChannelSpend)
	}
	_, hasLocalStatus := b.resolveRef(ctx, lStatusRef)
	_, hasRemoteStatus := b.resolveRef(ctx, rStatusRef)
	if hasLocalStatus || hasRemoteStatus {
		_, err := b.MutateStatusCAS(ctx, pushRemote, func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error) {
			changed := false
			next := make(map[string]StatusRecord, len(cur))
			for id, rec := range cur {
				target := id
				if mapped, ok := mapping[id]; ok {
					target = mapped
					changed = true
				}
				rec.ID = target
				if existing, dup := next[target]; dup {
					if statusRecordNewer(existing, rec) {
						existing.Unblocked = mergeUnblockedEvents(existing.Unblocked, rec.Unblocked)
						next[target] = existing
						continue
					}
					rec.Unblocked = mergeUnblockedEvents(existing.Unblocked, rec.Unblocked)
				}
				next[target] = rec
			}
			if !changed {
				return cur, msg, nil
			}
			return next, msg, nil
		})
		if err != nil {
			return err
		}
	}

	// 2. Remap spend channel
	lSpendRef, _ := LocalRef(ChannelSpend)
	rSpendRef, _ := RemoteRef(b.remoteName(), ChannelSpend)
	_, hasLocalSpend := b.resolveRef(ctx, lSpendRef)
	_, hasRemoteSpend := b.resolveRef(ctx, rSpendRef)
	if !hasLocalSpend && !hasRemoteSpend {
		return nil
	}
	allSpend, _, err := b.ReadSpendAll(ctx)
	if err != nil {
		return err
	}
	remapped := make(map[string]map[string]string, len(allSpend))
	spendChanged := false
	for id, writers := range allSpend {
		target := id
		if mapped, ok := mapping[id]; ok {
			target = mapped
			spendChanged = true
		}
		if remapped[target] == nil {
			remapped[target] = make(map[string]string, len(writers))
		}
		for w, body := range writers {
			if existing, dup := remapped[target][w]; dup {
				merged, merr := MergeSpendTSV(existing, body)
				if merr != nil {
					return merr
				}
				remapped[target][w] = merged
			} else {
				remapped[target][w] = body
			}
		}
	}
	if !spendChanged {
		return nil
	}
	prevEntries, baseSHA, err := b.readChannelRef(ctx, ChannelSpend, lSpendRef)
	if err != nil {
		return err
	}
	if pushRemote && b.hasRemote(ctx) {
		if rEntries, rSHA, rerr := b.readChannelRef(ctx, ChannelSpend, rSpendRef); rerr == nil && rSHA != "" {
			prevEntries = rEntries
			baseSHA = rSHA
		}
	}
	nextEntries := make(map[string][]byte)
	for id, writers := range remapped {
		for w, body := range writers {
			canon, cerr := CanonicalWriterKey(w)
			if cerr != nil {
				return cerr
			}
			nextEntries["items/"+id+"/"+canon+".tsv"] = []byte(body)
		}
	}
	sha, changed, err := b.commitChannelEntries(ctx, ChannelSpend, baseSHA, prevEntries, nextEntries, msg)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	if pushRemote && b.hasRemote(ctx) {
		if err := b.pushChannelRef(ctx, lSpendRef, baseSHA, sha); err != nil {
			return err
		}
		_ = gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, rSpendRef, sha, "")
	}
	return gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lSpendRef, sha, "")
}
