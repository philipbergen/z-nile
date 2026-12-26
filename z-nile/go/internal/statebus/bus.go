package statebus

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strconv"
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

func (b *Bus) readChannelCommit(ctx context.Context, ch Channel, sha string) (map[string][]byte, error) {
	if sha == "" {
		return map[string][]byte{}, nil
	}
	entries, err := readCommitTreeStrict(ctx, b.RepoRoot, b.Env, sha)
	if err != nil {
		return nil, err
	}
	if ch == ChannelSpend {
		for p, raw := range entries {
			if len(raw) == 0 {
				delete(entries, p)
			}
		}
	}
	if err := ValidateChannelTree(ch, entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func (b *Bus) readChannelRef(ctx context.Context, ch Channel, ref string) (map[string][]byte, string, error) {
	sha, ok := b.resolveRef(ctx, ref)
	if !ok {
		return map[string][]byte{}, "", nil
	}
	entries, err := b.readChannelCommit(ctx, ch, sha)
	if err != nil {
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

func mergeUnblockedEvents3Way(base, remote, local []UnblockedEvent) []UnblockedEvent {
	if len(remote) == 0 && len(local) == 0 {
		return nil
	}
	evKey := func(ev UnblockedEvent) string { return ev.When + "\x00" + ev.Actor }
	baseSet := make(map[string]bool, len(base))
	for _, ev := range base {
		baseSet[evKey(ev)] = true
	}
	remSet := make(map[string]bool, len(remote))
	for _, ev := range remote {
		remSet[evKey(ev)] = true
	}
	locSet := make(map[string]bool, len(local))
	for _, ev := range local {
		locSet[evKey(ev)] = true
	}
	seen := make(map[string]bool, len(remote)+len(local))
	out := make([]UnblockedEvent, 0, len(remote)+len(local))
	consider := func(list []UnblockedEvent) {
		for _, ev := range list {
			k := evKey(ev)
			if seen[k] {
				continue
			}
			seen[k] = true
			if (remSet[k] && locSet[k]) || !baseSet[k] {
				out = append(out, ev)
			}
		}
	}
	consider(remote)
	consider(local)
	if len(out) == 0 {
		return nil
	}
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

func statusRecordsEqual(a, b StatusRecord) bool {
	ea, err1 := EncodeStatusRecord(a)
	eb, err2 := EncodeStatusRecord(b)
	return err1 == nil && err2 == nil && bytes.Equal(ea, eb)
}

func mergeStatusMaps(local, remote map[string]StatusRecord) map[string]StatusRecord {
	return mergeStatusMaps3Way(nil, local, remote)
}

func mergeStatusMaps3Way(base, local, remote map[string]StatusRecord) map[string]StatusRecord {
	out := make(map[string]StatusRecord, len(local)+len(remote))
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
				lEqB := statusRecordsEqual(lv, bv)
				rEqB := statusRecordsEqual(rv, bv)
				if lEqB && !rEqB {
					out[id] = rv
					continue
				}
				if rEqB && !lEqB {
					out[id] = lv
					continue
				}
			}
			chosen := rv
			if statusRecordNewer(lv, rv) {
				chosen = lv
			}
			if hasB {
				chosen.Unblocked = mergeUnblockedEvents3Way(bv.Unblocked, rv.Unblocked, lv.Unblocked)
			} else {
				chosen.Unblocked = mergeUnblockedEvents(rv.Unblocked, lv.Unblocked)
			}
			out[id] = chosen
		case hasL:
			if hasB && statusRecordsEqual(lv, bv) {
				continue // deleted on remote and unchanged locally
			}
			out[id] = lv
		case hasR:
			if hasB && statusRecordsEqual(rv, bv) {
				continue // deleted locally and unchanged on remote
			}
			out[id] = rv
		}
	}
	return out
}

// ReadStatusAll reads and deterministically merges local and remote refs/zn/state/status records using commit ancestry and 3-way merge.
func (b *Bus) ReadStatusAll(ctx context.Context) (map[string]StatusRecord, string, error) {
	lref, _ := LocalRef(ChannelStatus)
	rref, _ := RemoteRef(b.remoteName(), ChannelStatus)
	lSHA, _ := b.resolveRef(ctx, lref)
	rSHA, _ := b.resolveRef(ctx, rref)
	if lSHA == "" && rSHA == "" {
		return map[string]StatusRecord{}, "", nil
	}
	if lSHA == rSHA || rSHA == "" || (lSHA != "" && b.isAncestor(ctx, rSHA, lSHA)) {
		lEntries, _, err := b.readChannelRef(ctx, ChannelStatus, lref)
		if err != nil {
			return nil, "", err
		}
		lMap, err := parseStatusEntries(lEntries)
		if err != nil {
			return nil, "", err
		}
		return lMap, compositeSHA(lSHA, rSHA), nil
	}
	if lSHA == "" || b.isAncestor(ctx, lSHA, rSHA) {
		rEntries, _, err := b.readChannelRef(ctx, ChannelStatus, rref)
		if err != nil {
			return nil, "", err
		}
		rMap, err := parseStatusEntries(rEntries)
		if err != nil {
			return nil, "", err
		}
		return rMap, compositeSHA(lSHA, rSHA), nil
	}
	lEntries, _, err := b.readChannelRef(ctx, ChannelStatus, lref)
	if err != nil {
		return nil, "", err
	}
	rEntries, _, err := b.readChannelRef(ctx, ChannelStatus, rref)
	if err != nil {
		return nil, "", err
	}
	var bMap map[string]StatusRecord
	if baseSHA := b.mergeBase(ctx, lSHA, rSHA); baseSHA != "" {
		if baseEntries, berr := b.readChannelCommit(ctx, ChannelStatus, baseSHA); berr == nil {
			bMap, _ = parseStatusEntries(baseEntries)
		}
	}
	lMap, err := parseStatusEntries(lEntries)
	if err != nil {
		return nil, "", err
	}
	rMap, err := parseStatusEntries(rEntries)
	if err != nil {
		return nil, "", err
	}
	return mergeStatusMaps3Way(bMap, lMap, rMap), compositeSHA(lSHA, rSHA), nil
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

// mergeSpendTSV3Way computes the symmetric 3-way row union (R ∩ L) ∪ (R \ B) ∪ (L \ B)
// so rows present in base and removed by RemapItemIDs on one branch are never resurrected
// even when compaction reuses the same item ID for a different ticket.
func mergeSpendTSV3Way(baseBody, remoteBody, localBody string) (string, error) {
	needProfile := false
	rowSet := func(body string) (map[string]bool, []string) {
		set := make(map[string]bool)
		var ordered []string
		for _, raw := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
			line := strings.TrimRight(raw, "\r\n")
			if strings.TrimSpace(line) == "" || line == SpendHeader {
				continue
			}
			if line == ProfileSpendHeader {
				needProfile = true
				continue
			}
			key := normSpendTSVRow(line)
			if len(strings.Split(key, "\t")) >= 13 {
				needProfile = true
			}
			if !set[key] {
				set[key] = true
				ordered = append(ordered, key)
			}
		}
		return set, ordered
	}
	baseSet, _ := rowSet(baseBody)
	remSet, remRows := rowSet(remoteBody)
	locSet, locRows := rowSet(localBody)
	seen := make(map[string]bool, len(remRows)+len(locRows))
	var kept []string
	consider := func(rows []string) {
		for _, line := range rows {
			if seen[line] {
				continue
			}
			seen[line] = true
			if (remSet[line] && locSet[line]) || !baseSet[line] {
				kept = append(kept, line)
			}
		}
	}
	consider(remRows)
	consider(locRows)
	if len(kept) == 0 {
		return "", nil
	}
	hdr := SpendHeader
	if needProfile {
		hdr = ProfileSpendHeader
	}
	return MergeSpendTSV("", hdr+"\n"+strings.Join(kept, "\n")+"\n")
}

func mergeSpendMaps(remote, local map[string]map[string]string) (map[string]map[string]string, error) {
	return mergeSpendMaps3Way(nil, remote, local)
}

func mergeSpendMaps3Way(base, remote, local map[string]map[string]string) (map[string]map[string]string, error) {
	allIDs := make(map[string]bool, len(remote)+len(local))
	for id := range remote {
		allIDs[id] = true
	}
	for id := range local {
		allIDs[id] = true
	}
	out := make(map[string]map[string]string, len(allIDs))
	for id := range allIDs {
		rWriters := remote[id]
		lWriters := local[id]
		bWriters := base[id]
		allW := make(map[string]bool, len(rWriters)+len(lWriters))
		for w := range rWriters {
			allW[w] = true
		}
		for w := range lWriters {
			allW[w] = true
		}
		for w := range allW {
			bb := ""
			if bWriters != nil {
				bb = bWriters[w]
			}
			merged, merr := mergeSpendTSV3Way(bb, rWriters[w], lWriters[w])
			if merr != nil {
				return nil, merr
			}
			if merged != "" {
				if out[id] == nil {
					out[id] = make(map[string]string)
				}
				out[id][w] = merged
			}
		}
	}
	return out, nil
}

// ReadSpendAll reads and merges local and remote refs/zn/state/spend TSV blobs keyed by item ID and writer stem using commit ancestry and 3-way merge.
func (b *Bus) ReadSpendAll(ctx context.Context) (map[string]map[string]string, string, error) {
	lref, _ := LocalRef(ChannelSpend)
	rref, _ := RemoteRef(b.remoteName(), ChannelSpend)
	lSHA, _ := b.resolveRef(ctx, lref)
	rSHA, _ := b.resolveRef(ctx, rref)
	if lSHA == "" && rSHA == "" {
		return map[string]map[string]string{}, "", nil
	}
	if lSHA == rSHA || rSHA == "" || (lSHA != "" && b.isAncestor(ctx, rSHA, lSHA)) {
		lEntries, _, err := b.readChannelRef(ctx, ChannelSpend, lref)
		if err != nil {
			return nil, "", err
		}
		lMap, err := parseSpendEntries(lEntries)
		if err != nil {
			return nil, "", err
		}
		return lMap, compositeSHA(lSHA, rSHA), nil
	}
	if lSHA == "" || b.isAncestor(ctx, lSHA, rSHA) {
		rEntries, _, err := b.readChannelRef(ctx, ChannelSpend, rref)
		if err != nil {
			return nil, "", err
		}
		rMap, err := parseSpendEntries(rEntries)
		if err != nil {
			return nil, "", err
		}
		return rMap, compositeSHA(lSHA, rSHA), nil
	}
	lEntries, _, err := b.readChannelRef(ctx, ChannelSpend, lref)
	if err != nil {
		return nil, "", err
	}
	rEntries, _, err := b.readChannelRef(ctx, ChannelSpend, rref)
	if err != nil {
		return nil, "", err
	}
	var bMap map[string]map[string]string
	if baseSHA := b.mergeBase(ctx, lSHA, rSHA); baseSHA != "" {
		if baseEntries, berr := b.readChannelCommit(ctx, ChannelSpend, baseSHA); berr == nil {
			bMap, _ = parseSpendEntries(baseEntries)
		}
	}
	lMap, err := parseSpendEntries(lEntries)
	if err != nil {
		return nil, "", err
	}
	rMap, err := parseSpendEntries(rEntries)
	if err != nil {
		return nil, "", err
	}
	merged, err := mergeSpendMaps3Way(bMap, rMap, lMap)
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
	return b.commitChannelEntriesOpt(ctx, ch, parentSHA, prevEntries, nextEntries, msg, false)
}

func (b *Bus) commitChannelEntriesOpt(ctx context.Context, ch Channel, parentSHA string, prevEntries, nextEntries map[string][]byte, msg string, forceCommit bool) (string, bool, error) {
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
	if len(changes) == 0 && parentSHA != "" && !forceCommit {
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
	return b.mutateStatusCASOpt(ctx, pushRemote, false, fn)
}

func (b *Bus) mutateStatusCASOpt(ctx context.Context, pushRemote, forceCommit bool, fn func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error)) (string, error) {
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

		var baseSHA, oldLocalSHA string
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
			oldLocalSHA = baseSHA
			if baseSHA == "" {
				if rEntries, rSHA, rerr := b.readChannelRef(ctx, ChannelStatus, rref); rerr == nil && rSHA != "" {
					prevEntries = rEntries
					baseSHA = rSHA
				}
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
		sha, changed, err := b.commitChannelEntriesOpt(ctx, ChannelStatus, baseSHA, prevEntries, nextEntries, msg, forceCommit)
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

// RemapItemIDs remaps item paths and IDs across refs/zn/state/status, refs/zn/state/spend, and refs/zn/state/stack-hold for renumber and compact.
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
	if pushRemote && b.hasRemote(ctx) {
		_ = b.FetchRemoteChannels(ctx, ChannelStatus, ChannelSpend, ChannelStackHold)
	}
	if _, err := b.remapStatusChannel(ctx, mapping, pushRemote, msg, false); err != nil {
		return err
	}
	if _, err := b.remapSpendChannel(ctx, mapping, pushRemote, msg, false); err != nil {
		return err
	}
	_, err := b.remapStackHoldChannel(ctx, mapping, pushRemote, msg, false)
	return err
}

func (b *Bus) remapStatusChannel(ctx context.Context, mapping map[string]string, pushRemote bool, msg string, forceCommit bool) (bool, error) {
	lStatusRef, _ := LocalRef(ChannelStatus)
	rStatusRef, _ := RemoteRef(b.remoteName(), ChannelStatus)
	_, hasLocalStatus := b.resolveRef(ctx, lStatusRef)
	_, hasRemoteStatus := b.resolveRef(ctx, rStatusRef)
	if !hasLocalStatus && !hasRemoteStatus {
		return false, nil
	}
	applied := false
	_, err := b.mutateStatusCASOpt(ctx, pushRemote, forceCommit, func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error) {
		changed := false
		next := make(map[string]StatusRecord, len(cur))
		for id, rec := range cur {
			target := id
			if mapped, ok := mapping[id]; ok && mapped != id {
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

func (b *Bus) remapSpendChannel(ctx context.Context, mapping map[string]string, pushRemote bool, msg string, forceCommit bool) (bool, error) {
	lSpendRef, _ := LocalRef(ChannelSpend)
	rSpendRef, _ := RemoteRef(b.remoteName(), ChannelSpend)
	useRemoteSpend := pushRemote && b.hasRemote(ctx)
	var lastErr error
	for attempt := 1; attempt <= maxCASAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if useRemoteSpend && attempt > 1 {
			_ = b.FetchRemoteChannels(ctx, ChannelSpend)
		}
		lSHA, hasLocalSpend := b.resolveRef(ctx, lSpendRef)
		rSHA, hasRemoteSpend := b.resolveRef(ctx, rSpendRef)
		if !hasLocalSpend && !hasRemoteSpend {
			return false, nil
		}
		allSpend, _, err := b.ReadSpendAll(ctx)
		if err != nil {
			return false, err
		}
		remapped := make(map[string]map[string]string, len(allSpend))
		spendChanged := false
		for id, writers := range allSpend {
			target := id
			if mapped, ok := mapping[id]; ok && mapped != id {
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
						return false, merr
					}
					remapped[target][w] = merged
				} else {
					remapped[target][w] = body
				}
			}
		}
		if !spendChanged && !forceCommit {
			return false, nil
		}
		var prevEntries map[string][]byte
		var baseSHA, remoteBaseSHA string
		if useRemoteSpend && rSHA != "" {
			prevEntries, baseSHA, err = b.readChannelRef(ctx, ChannelSpend, rSpendRef)
			if err != nil {
				return false, err
			}
			remoteBaseSHA = baseSHA
		} else if lSHA != "" {
			prevEntries, baseSHA, err = b.readChannelRef(ctx, ChannelSpend, lSpendRef)
			if err != nil {
				return false, err
			}
		} else if rSHA != "" {
			// Build local remap commit as a descendant of remote so ancestry checks see local as newer.
			prevEntries, baseSHA, err = b.readChannelRef(ctx, ChannelSpend, rSpendRef)
			if err != nil {
				return false, err
			}
		}
		nextEntries := make(map[string][]byte)
		for id, writers := range remapped {
			for w, body := range writers {
				canon, cerr := CanonicalWriterKey(w)
				if cerr != nil {
					return false, cerr
				}
				nextEntries["items/"+id+"/"+canon+".tsv"] = []byte(body)
			}
		}
		sha, changed, err := b.commitChannelEntriesOpt(ctx, ChannelSpend, baseSHA, prevEntries, nextEntries, msg, forceCommit)
		if err != nil {
			return false, err
		}
		if !changed {
			return false, nil
		}
		if useRemoteSpend {
			if perr := b.pushChannelRef(ctx, lSpendRef, remoteBaseSHA, sha); perr != nil {
				lastErr = perr
				if attempt < maxCASAttempts {
					time.Sleep(time.Duration(attempt) * 40 * time.Millisecond)
				}
				continue
			}
			_ = gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, rSpendRef, sha, "")
			if uerr := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lSpendRef, sha, ""); uerr != nil {
				return false, uerr
			}
			return true, nil
		}
		oldLocal := lSHA
		if oldLocal == "" {
			oldLocal = gitx.ZeroOID
		}
		if uerr := gitx.UpdateRefEnv(ctx, b.RepoRoot, b.Env, lSpendRef, sha, oldLocal); uerr != nil {
			lastErr = uerr
			if attempt < maxCASAttempts {
				time.Sleep(time.Duration(attempt) * 30 * time.Millisecond)
			}
			continue
		}
		return true, nil
	}
	return false, fmt.Errorf("statebus: spend remap CAS failed after %d attempts: %w", maxCASAttempts, lastErr)
}

// ParseCompactionMap parses a `.trackers/compaction.txt` text into old->new item ID pairs,
// returning false on malformed lines, prefix changes, or duplicate old/new keys.
func ParseCompactionMap(text string) (map[string]string, bool) {
	out := make(map[string]string)
	seenNew := make(map[string]bool)
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, false
		}
		oldID, newID := fields[0], fields[1]
		if !ValidItemID(oldID) || !ValidItemID(newID) || oldID[0] != newID[0] {
			return nil, false
		}
		if _, dup := out[oldID]; dup || seenNew[newID] {
			return nil, false
		}
		out[oldID] = newID
		seenNew[newID] = true
	}
	return out, true
}

func (b *Bus) channelHasTrailer(ctx context.Context, ref, trailer string) bool {
	if ref == "" || trailer == "" {
		return false
	}
	out, _, err := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, "log", "--fixed-strings", "--grep="+trailer, "-n", "1", "--format=%H", ref)
	return err == nil && strings.TrimSpace(out) != ""
}

func (b *Bus) channelRootTimestamp(ctx context.Context, ref string) (int64, bool) {
	if ref == "" {
		return 0, false
	}
	out, _, err := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, "rev-list", "--max-parents=0", "--format=%ct", ref)
	if err != nil {
		return 0, false
	}
	var earliest int64
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "commit ") {
			continue
		}
		ts, perr := strconv.ParseInt(line, 10, 64)
		if perr == nil && (earliest == 0 || ts < earliest) {
			earliest = ts
		}
	}
	return earliest, earliest > 0
}

// ApplyOriginCompaction idempotently applies `refs/remotes/<remote>/main:.trackers/compaction.txt`
// to existing `refs/zn/state/{status,spend}` channels once a compaction PR has landed on origin/main.
// Each remapped channel records a `Compaction-Map: <blobSHA>` trailer in its commit log so the map is
// never re-applied across clones or restarts, and historical compactions older than the bus channel's
// root commit are skipped.
func (b *Bus) ApplyOriginCompaction(ctx context.Context, pushRemote bool) (bool, error) {
	if b.RepoRoot == "" {
		return false, nil
	}
	mainRef := "refs/remotes/" + b.remoteName() + "/main"
	blobOut, _, err := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, "rev-parse", "--verify", "-q", mainRef+":.trackers/compaction.txt")
	if err != nil {
		return false, nil
	}
	mapBlobSHA := strings.TrimSpace(blobOut)
	if !ValidHexOID(mapBlobSHA) {
		return false, nil
	}
	compTime := int64(0)
	if tsOut, _, terr := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, "log", "-n", "1", "--format=%ct", mainRef, "--", ".trackers/compaction.txt"); terr == nil {
		compTime, _ = strconv.ParseInt(strings.TrimSpace(tsOut), 10, 64)
	}
	trailer := "Compaction-Map: " + mapBlobSHA
	needs := func(ch Channel) bool {
		lref, _ := LocalRef(ch)
		rref, _ := RemoteRef(b.remoteName(), ch)
		lSHA, _ := b.resolveRef(ctx, lref)
		rSHA, _ := b.resolveRef(ctx, rref)
		if lSHA == "" && rSHA == "" {
			return false
		}
		if rSHA != "" && b.channelHasTrailer(ctx, rref, trailer) {
			return false
		}
		if lSHA != "" && b.channelHasTrailer(ctx, lref, trailer) {
			return false
		}
		// Skip historical compactions that landed before this bus channel existed.
		checkRef := rref
		if rSHA == "" {
			checkRef = lref
		}
		if compTime > 0 {
			if rootTS, ok := b.channelRootTimestamp(ctx, checkRef); ok && rootTS > compTime {
				return false
			}
		}
		return true
	}
	if pushRemote && b.hasRemote(ctx) {
		_ = b.FetchRemoteChannels(ctx, ChannelStatus, ChannelSpend)
	}
	needStatus := needs(ChannelStatus)
	needSpend := needs(ChannelSpend)
	if !needStatus && !needSpend {
		return false, nil
	}
	raw, _, err := gitx.RunEnv(ctx, b.RepoRoot, b.Env, nil, "cat-file", "blob", mapBlobSHA)
	if err != nil {
		return false, err
	}
	parsed, ok := ParseCompactionMap(raw)
	if !ok {
		return false, nil
	}
	mapping := make(map[string]string, len(parsed))
	for oldID, newID := range parsed {
		if oldID != newID {
			mapping[oldID] = newID
		}
	}
	if len(mapping) == 0 {
		return false, nil
	}
	msg := "statebus: apply compaction map\n\n" + trailer
	applied := false
	if needStatus {
		did, serr := b.remapStatusChannel(ctx, mapping, pushRemote, msg, true)
		if serr != nil {
			return false, serr
		}
		if did {
			applied = true
		}
	}
	if needSpend {
		did, sperr := b.remapSpendChannel(ctx, mapping, pushRemote, msg, true)
		if sperr != nil {
			return applied, sperr
		}
		if did {
			applied = true
		}
	}
	return applied, nil
}
