--!strict
-- f0617 AC1: internal/statebus implements refs/zn/state/{status,claims,heartbeats,spend} orphan-commit
-- channels with CAS mutual exclusion, base_doc_blob supersession, per-host claim/heartbeat merging,
-- deduplicated spend TSV merging, and fail-closed validation without advancing refs/heads/main.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(home)
	return {
		HOME = home,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

local PROBE_TEST_GO = [==[
package statebus_acceptance_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/statebus"
)

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestF0617StateBusContract(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	c1 := filepath.Join(tmp, "c1")
	c2 := filepath.Join(tmp, "c2")

	gitOut(t, tmp, "init", "-q", "--bare", "-b", "main", origin)
	gitOut(t, tmp, "clone", "-q", origin, c1)
	gitOut(t, c1, "config", "user.name", "Bus Tester")
	gitOut(t, c1, "config", "user.email", "bus@example.invalid")
	if err := os.WriteFile(filepath.Join(c1, "doc.md"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, c1, "add", "doc.md")
	gitOut(t, c1, "commit", "-qm", "seed")
	gitOut(t, c1, "push", "-q", "-u", "origin", "main")
	gitOut(t, tmp, "clone", "-q", origin, c2)
	gitOut(t, c2, "config", "user.name", "Bus Tester 2")
	gitOut(t, c2, "config", "user.email", "bus2@example.invalid")

	mainBefore := gitOut(t, origin, "rev-parse", "refs/heads/main")
	blob1 := gitOut(t, c1, "rev-parse", "HEAD:doc.md")

	b1 := &statebus.Bus{RepoRoot: c1, Remote: "origin"}
	b2 := &statebus.Bus{RepoRoot: c2, Remote: "origin"}

	// 1. MutateStatusCAS writes refs/zn/state/status without moving refs/heads/main
	sha1, err := b1.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		cur["f0617"] = statebus.StatusRecord{
			Version:     1,
			ID:          "f0617",
			State:       "preparing",
			Stamp:       "preparing-amber-otter-lynx",
			BaseDocBlob: blob1,
			UpdatedAt:   100.0,
			Actor:       "human:test",
			Via:         "status",
		}
		return cur, "status f0617 preparing", nil
	})
	if err != nil || sha1 == "" {
		t.Fatalf("MutateStatusCAS failed: sha=%q err=%v", sha1, err)
	}
	if gotMain := gitOut(t, origin, "rev-parse", "refs/heads/main"); gotMain != mainBefore {
		t.Fatalf("refs/heads/main advanced: before=%s after=%s", mainBefore, gotMain)
	}

	// 2. Second clone syncs and sees the claim; base_doc_blob supersession drops it when blob changes
	if _, err := b2.SyncChannel(ctx, statebus.ChannelStatus); err != nil {
		t.Fatalf("SyncChannel status: %v", err)
	}
	all, _, err := b2.ReadStatusAll(ctx)
	if err != nil {
		t.Fatalf("ReadStatusAll: %v", err)
	}
	rec, ok := all["f0617"]
	if !ok || rec.State != "preparing" || rec.Stamp != "preparing-amber-otter-lynx" {
		t.Fatalf("unexpected status record: %+v ok=%v", rec, ok)
	}
	eff, stamp, applied := statebus.EffectiveStatusOverlay(&rec, blob1, "backlog", "new", false)
	if !applied || eff != "preparing" || stamp != "preparing-amber-otter-lynx" {
		t.Fatalf("expected overlay applied on matching blob: eff=%q stamp=%q applied=%v", eff, stamp, applied)
	}
	eff2, _, applied2 := statebus.EffectiveStatusOverlay(&rec, "ffffffffffffffffffffffffffffffffffffffff", "backlog", "prepared", false)
	if applied2 || eff2 != "prepared" {
		t.Fatalf("expected stale overlay superseded on new blob: eff=%q applied=%v", eff2, applied2)
	}

	// 2b. Concurrent stale-OID CAS retry and claim-clash refusal on refs/zn/state/status
	// Advance origin via b1 so b2's local refs/zn/state/status is stale, then verify b2 retries and succeeds for a disjoint item,
	// while a conflicting claim on f0617 is refused without advancing refs/zn/state/status or refs/heads/main.
	sha1b, err := b1.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		cur["c0099"] = statebus.StatusRecord{
			Version:     1,
			ID:          "c0099",
			State:       "preparing",
			Stamp:       "preparing-coral-finch-pine",
			BaseDocBlob: blob1,
			UpdatedAt:   105.0,
			Actor:       "human:test",
			Via:         "status",
		}
		return cur, "status c0099 preparing", nil
	})
	if err != nil || sha1b == "" || sha1b == sha1 {
		t.Fatalf("b1 second MutateStatusCAS failed: sha=%q err=%v", sha1b, err)
	}
	attempts := 0
	sha2, err := b2.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		attempts++
		if _, hasC99 := cur["c0099"]; !hasC99 {
			t.Fatalf("expected MutateStatusCAS on b2 to fetch latest remote c0099 before running fn")
		}
		cur["c0100"] = statebus.StatusRecord{
			Version:     1,
			ID:          "c0100",
			State:       "preparing",
			Stamp:       "preparing-jade-otter-plum",
			BaseDocBlob: blob1,
			UpdatedAt:   106.0,
			Actor:       "human:test2",
			Via:         "status",
		}
		return cur, "status c0100 preparing", nil
	})
	if err != nil || sha2 == "" || attempts < 1 {
		t.Fatalf("b2 MutateStatusCAS stale-ref retry failed: sha=%q attempts=%d err=%v", sha2, attempts, err)
	}
	statusRefBeforeClash := gitOut(t, origin, "rev-parse", "refs/zn/state/status")
	_, clashErr := b2.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		if existing, ok := cur["f0617"]; ok && existing.State == "preparing" {
			return nil, "", os.ErrExist
		}
		return cur, "unexpected", nil
	})
	if clashErr == nil {
		t.Fatal("expected MutateStatusCAS claim clash on f0617 to refuse")
	}
	if afterClash := gitOut(t, origin, "rev-parse", "refs/zn/state/status"); afterClash != statusRefBeforeClash {
		t.Fatalf("refs/zn/state/status advanced on refused clash: before=%s after=%s", statusRefBeforeClash, afterClash)
	}

	// 3. Per-host claims & heartbeats union across two clones without advancing main
	if _, err := b1.WriteLocalClaims(ctx, "host-a", statebus.HostClaims{Version: 1, Host: "host-a", Seq: 1, UpdatedAt: 10}); err != nil {
		t.Fatalf("WriteLocalClaims host-a: %v", err)
	}
	if _, err := b1.SyncChannel(ctx, statebus.ChannelClaims); err != nil {
		t.Fatalf("SyncChannel claims b1: %v", err)
	}
	if _, err := b2.WriteLocalClaims(ctx, "host-b", statebus.HostClaims{Version: 1, Host: "host-b", Seq: 1, UpdatedAt: 11}); err != nil {
		t.Fatalf("WriteLocalClaims host-b: %v", err)
	}
	if _, err := b2.SyncChannel(ctx, statebus.ChannelClaims); err != nil {
		t.Fatalf("SyncChannel claims b2: %v", err)
	}
	claims, _, err := b2.ReadClaimsAll(ctx)
	if err != nil || len(claims) != 2 {
		t.Fatalf("expected 2 merged hosts in claims, got %d err=%v", len(claims), err)
	}
	if _, err := b1.WriteLocalHeartbeats(ctx, "host-a", statebus.HostHeartbeats{Version: 1, Host: "host-a", Seq: 1, UpdatedAt: 20}); err != nil {
		t.Fatalf("WriteLocalHeartbeats host-a: %v", err)
	}
	if _, err := b1.SyncChannel(ctx, statebus.ChannelHeartbeats); err != nil {
		t.Fatalf("SyncChannel heartbeats b1: %v", err)
	}
	if _, err := b2.WriteLocalHeartbeats(ctx, "host-b", statebus.HostHeartbeats{Version: 1, Host: "host-b", Seq: 2, UpdatedAt: 21}); err != nil {
		t.Fatalf("WriteLocalHeartbeats host-b: %v", err)
	}
	if _, err := b2.SyncChannel(ctx, statebus.ChannelHeartbeats); err != nil {
		t.Fatalf("SyncChannel heartbeats b2: %v", err)
	}
	hbs, _, err := b2.ReadHeartbeatsAll(ctx)
	if err != nil || len(hbs) != 2 {
		t.Fatalf("expected 2 merged hosts in heartbeats, got %d err=%v", len(hbs), err)
	}

	// 4. Spend append-only deduplicated union, canonical writer key, + fail-closed tree & commit validation
	hdr := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"
	row1 := "2026-12-15 20:00\tprep\t10\t0\tprep\t500\tm1\t1.000\t0.100\t1.000\t\t\n"
	merged, err := statebus.MergeSpendTSV(hdr+row1, hdr+row1)
	if err != nil || strings.Count(merged, "2026-12-15 20:00") != 1 {
		t.Fatalf("expected deduplicated spend TSV, got %q err=%v", merged, err)
	}
	if key, err := statebus.CanonicalWriterKey("w1"); err != nil || key != "w1" {
		t.Fatalf("CanonicalWriterKey(\"w1\") = %q, %v", key, err)
	}
	if err := statebus.ValidateChannelTree(statebus.ChannelStatus, map[string][]byte{
		"../escape.json": []byte("{}"),
	}); err == nil {
		t.Fatal("expected ValidateChannelTree to reject path traversal")
	}
	if err := statebus.ValidateChannelTree(statebus.ChannelSpend, map[string][]byte{
		"items/f0617/w1.tsv.tsv": []byte(hdr + row1),
	}); err == nil {
		t.Fatal("expected ValidateChannelTree to reject double .tsv.tsv extension")
	}
	spendSHA, err := b1.AppendLocalSpend(ctx, map[string]map[string]string{
		"f0617": {"w1": hdr + row1},
	}, "spend f0617")
	if err != nil || spendSHA == "" {
		t.Fatalf("AppendLocalSpend: sha=%q err=%v", spendSHA, err)
	}
	if _, err := b1.SyncChannel(ctx, statebus.ChannelSpend); err != nil {
		t.Fatalf("SyncChannel spend: %v", err)
	}
	if err := statebus.ValidateCommit(ctx, c1, nil, "refs/heads/main", "", spendSHA); err == nil {
		t.Fatal("expected ValidateCommit to reject refs/heads/main")
	}
	if err := statebus.ValidateCommit(ctx, c1, nil, "refs/zn/state/status", sha2, sha1); err == nil {
		t.Fatal("expected ValidateCommit to reject non-fast-forward commit")
	}
	if err := statebus.ValidateCommit(ctx, c1, nil, "refs/zn/state/spend", "", spendSHA); err != nil {
		t.Fatalf("expected ValidateCommit to accept valid spend commit: %v", err)
	}
	if gotMain := gitOut(t, origin, "rev-parse", "refs/heads/main"); gotMain != mainBefore {
		t.Fatalf("refs/heads/main moved after bus syncs: before=%s after=%s", mainBefore, gotMain)
	}
	// Verify refs/heads and refs/remotes on c2 are not polluted by state refs
	refs := gitOut(t, c2, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes")
	if strings.Contains(refs, "refs/zn") {
		t.Fatalf("branch/remote refs polluted with operational state ref: %s", refs)
	}
}
]==]

return t.spec("f0617 AC1: internal/statebus operational state bus", function(it)
	it(
		"internal/statebus passes Go unit tests and pins orphan refs/zn/state/* CAS, supersession, merge, and validation without advancing main",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/f0617-statebus`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. Package unit tests in internal/statebus
			local ut = process.exec(
				"go",
				{ "test", "-count=1", "./internal/statebus" },
				{ cwd = goDir, env = env }
			)
			t.expect(ut.ok).toBe(true)

			-- 2. Contract test against internal/statebus exported API (in a scratch module under .cache)
			local probeDir = `{base}/probe`
			fs.writeDir(probeDir)
			fs.writeFile(
				`{probeDir}/go.mod`,
				`module statebusprobe\n\ngo 1.24\n\nreplace znile => {goDir}\n\n`
					.. "req"
					.. "uire znile v0.0.0\n"
			)
			fs.writeFile(`{probeDir}/statebus_contract_test.go`, PROBE_TEST_GO)
			local pr = process.exec("go", { "test", "-count=1", "." }, { cwd = probeDir, env = env })
			t.expect(pr.ok).toBe(true)
		end
	)
end)
