package statebus

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"znile/internal/gitx"
)

func isSafeASCIIPath(p string) error {
	if p == "" {
		return fmt.Errorf("empty path")
	}
	if strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
		return fmt.Errorf("path %q must not start or end with '/'", p)
	}
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c < 0x20 || c > 0x7e {
			return fmt.Errorf("path %q contains non-ASCII or control byte", p)
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.EqualFold(seg, ".git") {
			return fmt.Errorf("path %q contains forbidden segment %q", p, seg)
		}
	}
	return nil
}

// ValidateChannelTree validates all paths and payloads of a state bus channel tree fail-closed.
func ValidateChannelTree(ch Channel, entries map[string][]byte) error {
	if !ValidChannel(ch) {
		return fmt.Errorf("unknown statebus channel %q", ch)
	}
	paths := make([]string, 0, len(entries))
	for p := range entries {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if err := isSafeASCIIPath(p); err != nil {
			return fmt.Errorf("channel %s: %w", ch, err)
		}
		raw := entries[p]
		parts := strings.Split(p, "/")
		switch ch {
		case ChannelStatus:
			if len(parts) != 2 || parts[0] != "items" || !strings.HasSuffix(parts[1], ".json") {
				return fmt.Errorf("channel status: unexpected path %q (expected items/<ID>.json)", p)
			}
			id := strings.TrimSuffix(parts[1], ".json")
			if _, err := ParseStatusRecord(id, raw); err != nil {
				return fmt.Errorf("channel status: %w", err)
			}
		case ChannelClaims:
			if len(parts) != 2 || parts[0] != "hosts" || !strings.HasSuffix(parts[1], ".json") {
				return fmt.Errorf("channel claims: unexpected path %q (expected hosts/<host>.json)", p)
			}
			host := strings.TrimSuffix(parts[1], ".json")
			if _, err := ParseHostClaims(host, raw); err != nil {
				return fmt.Errorf("channel claims: %w", err)
			}
		case ChannelHeartbeats:
			if len(parts) != 2 || parts[0] != "hosts" || !strings.HasSuffix(parts[1], ".json") {
				return fmt.Errorf("channel heartbeats: unexpected path %q (expected hosts/<host>.json)", p)
			}
			host := strings.TrimSuffix(parts[1], ".json")
			if _, err := ParseHostHeartbeats(host, raw); err != nil {
				return fmt.Errorf("channel heartbeats: %w", err)
			}
		case ChannelSpend:
			if len(parts) != 3 || parts[0] != "items" || !strings.HasSuffix(parts[2], ".tsv") {
				return fmt.Errorf("channel spend: unexpected path %q (expected items/<ID>/<writer>.tsv)", p)
			}
			id := parts[1]
			if !ValidItemID(id) {
				return fmt.Errorf("channel spend: invalid item id %q in %q", id, p)
			}
			writer := strings.TrimSuffix(parts[2], ".tsv")
			if strings.HasSuffix(strings.ToLower(writer), ".tsv") {
				return fmt.Errorf("channel spend: double .tsv extension refused in %q", p)
			}
			canon, err := CanonicalWriterKey(writer)
			if err != nil || canon != writer {
				return fmt.Errorf("channel spend: invalid writer filename %q in %q", parts[2], p)
			}
			if _, err := MergeSpendTSV("", string(raw)); err != nil {
				return fmt.Errorf("channel spend: %s: %w", p, err)
			}
		case ChannelBudget:
			if len(parts) != 3 || parts[0] != "tributaries" || !strings.HasSuffix(parts[2], ".tsv") {
				return fmt.Errorf("channel budget: unexpected path %q (expected tributaries/<tributary>/<writer>.tsv)", p)
			}
			trib := parts[1]
			if !ValidTributaryName(trib) {
				return fmt.Errorf("channel budget: invalid tributary name %q in %q", trib, p)
			}
			writer := strings.TrimSuffix(parts[2], ".tsv")
			if strings.HasSuffix(strings.ToLower(writer), ".tsv") {
				return fmt.Errorf("channel budget: double .tsv extension refused in %q", p)
			}
			canon, err := CanonicalWriterKey(writer)
			if err != nil || canon != writer {
				return fmt.Errorf("channel budget: invalid writer filename %q in %q", parts[2], p)
			}
			if _, err := MergeBudgetTSV(trib, "", string(raw)); err != nil {
				return fmt.Errorf("channel budget: %s: %w", p, err)
			}
		case ChannelStackHold:
			if len(parts) != 2 || parts[0] != "rafts" || !strings.HasSuffix(parts[1], ".json") {
				return fmt.Errorf("channel stack-hold: unexpected path %q (expected rafts/<R-id>.json)", p)
			}
			id := strings.TrimSuffix(parts[1], ".json")
			if _, err := ParseStackHoldRecord(id, raw); err != nil {
				return fmt.Errorf("channel stack-hold: %w", err)
			}
		}
	}
	return nil
}

// ValidateCommit verifies fail-closed that newSHA is a valid, fast-forward commit for a refs/zn/state/* channel.
func ValidateCommit(ctx context.Context, dir string, env []string, ref, oldSHA, newSHA string) error {
	ch, ok := ParseChannelRef(ref)
	if !ok {
		return fmt.Errorf("ref %q is not an allowed operational state bus ref (refs/zn/state/{status,claims,heartbeats,spend,budget,stack-hold})", ref)
	}
	if !ValidHexOID(newSHA) {
		return fmt.Errorf("ref %s: invalid new commit oid %q", ref, newSHA)
	}
	typOut, stderr, err := gitx.RunEnv(ctx, dir, env, nil, "cat-file", "-t", newSHA)
	if err != nil || strings.TrimSpace(typOut) != "commit" {
		return fmt.Errorf("ref %s: %s is not a commit (%s)", ref, newSHA, strings.TrimSpace(stderr))
	}
	if oldSHA != "" && oldSHA != gitx.ZeroOID {
		if !ValidHexOID(oldSHA) {
			return fmt.Errorf("ref %s: invalid old commit oid %q", ref, oldSHA)
		}
		if _, _, aerr := gitx.RunEnv(ctx, dir, env, nil, "merge-base", "--is-ancestor", oldSHA, newSHA); aerr != nil {
			return fmt.Errorf("ref %s: commit %s is not a fast-forward of %s", ref, newSHA, oldSHA)
		}
	}
	entries, err := readCommitTreeStrict(ctx, dir, env, newSHA)
	if err != nil {
		return fmt.Errorf("ref %s: %w", ref, err)
	}
	return ValidateChannelTree(ch, entries)
}

func readCommitTreeStrict(ctx context.Context, dir string, env []string, commitSHA string) (map[string][]byte, error) {
	lsOut, stderr, err := gitx.RunEnv(ctx, dir, env, nil, "ls-tree", "-r", "-z", commitSHA)
	if err != nil {
		return nil, fmt.Errorf("ls-tree %s: %s (%w)", commitSHA, strings.TrimSpace(stderr), err)
	}
	type blobRef struct {
		path string
		oid  string
	}
	var refs []blobRef
	for _, rec := range strings.Split(lsOut, "\x00") {
		if rec == "" {
			continue
		}
		tab := strings.IndexByte(rec, '\t')
		if tab <= 0 || tab == len(rec)-1 {
			return nil, fmt.Errorf("malformed ls-tree entry %q", rec)
		}
		meta := strings.Fields(rec[:tab])
		path := rec[tab+1:]
		if len(meta) != 3 {
			return nil, fmt.Errorf("malformed ls-tree metadata for %q", path)
		}
		mode, objType, oid := meta[0], meta[1], meta[2]
		if mode != "100644" || objType != "blob" {
			return nil, fmt.Errorf("path %q has disallowed mode/type %s %s (expected 100644 blob)", path, mode, objType)
		}
		refs = append(refs, blobRef{path: path, oid: oid})
	}
	if len(refs) == 0 {
		return map[string][]byte{}, nil
	}
	oids := make([]string, len(refs))
	for i, r := range refs {
		oids[i] = r.oid
	}
	if objs, found, ok := gitx.ReadObjects(ctx, dir, env, oids); ok { // the command's Reader (f0643), as cat-file --batch answers
		out := make(map[string][]byte, len(refs))
		for i, r := range refs {
			if !found[i] || objs[i].Type != "blob" {
				hdr := r.oid + " missing"
				if found[i] {
					hdr = fmt.Sprintf("%s %s %d", objs[i].OID, objs[i].Type, len(objs[i].Data))
				}
				return nil, fmt.Errorf("cat-file --batch returned %q for %s", hdr, r.path)
			}
			out[r.path] = objs[i].Data
		}
		return out, nil
	}
	var stdin bytes.Buffer
	for _, r := range refs {
		stdin.WriteString(r.oid)
		stdin.WriteByte('\n')
	}
	batchOut, bErr, err := gitx.RunEnv(ctx, dir, env, stdin.Bytes(), "cat-file", "--batch")
	if err != nil {
		return nil, fmt.Errorf("cat-file --batch: %s (%w)", strings.TrimSpace(bErr), err)
	}
	rawBytes := []byte(batchOut)
	pos := 0
	out := make(map[string][]byte, len(refs))
	for _, r := range refs {
		nl := bytes.IndexByte(rawBytes[pos:], '\n')
		if nl < 0 {
			return nil, fmt.Errorf("truncated cat-file --batch header for %s", r.path)
		}
		hdr := string(rawBytes[pos : pos+nl])
		pos += nl + 1
		fields := strings.Fields(hdr)
		if len(fields) < 3 || fields[1] != "blob" {
			return nil, fmt.Errorf("cat-file --batch returned %q for %s", hdr, r.path)
		}
		sz, err := strconv.Atoi(fields[2])
		if err != nil || sz < 0 || pos+sz > len(rawBytes) {
			return nil, fmt.Errorf("invalid blob size in cat-file --batch for %s", r.path)
		}
		blob := make([]byte, sz)
		copy(blob, rawBytes[pos:pos+sz])
		pos += sz
		if pos < len(rawBytes) && rawBytes[pos] == '\n' {
			pos++
		}
		out[r.path] = blob
	}
	return out, nil
}
