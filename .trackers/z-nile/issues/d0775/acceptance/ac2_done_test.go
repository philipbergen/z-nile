package done

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/audit"
	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/finish"
	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
	"znile/internal/proofcache"
	"znile/internal/watchmap"
)

func mergeEnv(base []string, overrides ...string) []string {
	drop := make(map[string]bool, len(overrides))
	for _, kv := range overrides {
		if k, _, ok := strings.Cut(kv, "="); ok {
			drop[k] = true
		}
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok && drop[k] {
			continue
		}
		out = append(out, kv)
	}
	return append(out, overrides...)
}

func prependPath(base []string, dir string) string {
	for _, kv := range base {
		if strings.HasPrefix(kv, "PATH=") {
			return "PATH=" + dir + string(os.PathListSeparator) + strings.TrimPrefix(kv, "PATH=")
		}
	}
	return "PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH")
}

func seedD0775DoneSingle(t *testing.T, raftAccRel, raftAccBody, memberAccRel, memberAccBody string, withStubs bool, stubGateMarker string) (*deliverytest.Repo, []string, string) {
	t.Helper()
	r := deliverytest.New(t, deliverytest.Options{})
	if raftAccRel != "" {
		r.Write(deliverytest.RaftDir+"/acceptance/"+raftAccRel, raftAccBody)
	}
	if memberAccRel != "" {
		r.Write(deliverytest.IssueDir+"/acceptance/"+memberAccRel, memberAccBody)
	}
	if stubGateMarker != "" {
		r.Write("rokit.toml", "[tools]\nlune = \"lune-org/lune@0.8.9\"\nstylua = \"JohnnyMorganz/StyLua@2.0.0\"\nselene = \"Kampfkarren/selene@0.27.1\"\n")
		r.Write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n")
		r.WriteExec("z-nile/check.sh", "#!/usr/bin/env bash\necho ran >> \""+stubGateMarker+"\"\nexit 0\n")
	}
	r.Commit("tracker: add acceptance fixtures")
	r.Git(r.Main, "push", "-q", "origin", "main")
	r.StartLayer()
	var out, errBuf bytes.Buffer
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{deliverytest.Issue}); code != 0 {
		t.Fatalf("finish: code=%d\n%s\n%s", code, out.String(), errBuf.String())
	}
	r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
	r.Trace(r.Git(r.Main, "rev-parse", "HEAD"))
	r.Commit("R0001: final review and trace")
	r.Git(r.Main, "push", "-q", "origin", deliverytest.Layer)

	overrides := []string{"PICKMAN_FENCE_SPECS=1", "PICKMAN_DONE_GATE=0"}
	logPath := ""
	if withStubs {
		binDir := filepath.Join(filepath.Dir(r.Origin), "bin")
		logPath = filepath.Join(filepath.Dir(r.Origin), "tools.log")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		luneStub := "#!/usr/bin/env bash\nprintf 'lune %s\\n' \"$*\" >> \"" + logPath + "\"\nexit 0\n"
		lspStub := "#!/usr/bin/env bash\nexit 0\n"
		if err := os.WriteFile(filepath.Join(binDir, "lune"), []byte(luneStub), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(binDir, "luau-lsp"), []byte(lspStub), 0o755); err != nil {
			t.Fatal(err)
		}
		overrides = append(overrides, prependPath(r.Env, binDir))
	}
	return r, mergeEnv(r.Env, overrides...), logPath
}

func seedD0775EarlyRaft(t *testing.T) *deliverytest.Repo {
	t.Helper()
	r := deliverytest.New(t, deliverytest.Options{})
	// Upgrade R0001 into a 2-member layers: reviewed raft with raft-level acceptance/.
	r.Write(deliverytest.RaftDir+"/R0001.md",
		"---\nid: R0001\nslug: sample-raft\ntitle: sample raft\nstatus: "+r.Claim+"\nlayers: reviewed\nissues: [c0001, c0002]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n2. c0002\n")
	r.Write(deliverytest.RaftDir+"/acceptance/rc1.txt", "raft rc1 payload\n")
	r.Write(deliverytest.IssueDir+"/acceptance/ac1.txt", "member c0001 payload\n")
	r.Write(".trackers/pickman/issues/active/c0002/c0002.md",
		"---\nid: c0002\nslug: second\ntype: chore\nrisk: normal\ndesign: ready\nstatus: "+r.Claim+"\nraft: R0001\ntitle: second layer\n---\n"+strings.ReplaceAll(deliverytest.IssueBody, "c0001", "c0002"))
	r.WriteExec(".trackers/pickman/issues/active/c0002/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	r.Write(".trackers/pickman/issues/active/c0002/acceptance/ac2.txt", "member c0002 payload\n")
	r.Commit("tracker: two-member raft with raft acceptance")
	r.Git(r.Main, "push", "-q", "origin", "main")

	r.StartLayer()
	var out, errBuf bytes.Buffer
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{deliverytest.Issue}); code != 0 {
		t.Fatalf("finish c0001: code=%d\n%s\n%s", code, out.String(), errBuf.String())
	}
	layer1Tip := r.Git(r.Main, "rev-parse", "HEAD")
	r.Write(deliverytest.IssueDir+"/review-001.md", "# Layer review 001\n\nCommit: "+layer1Tip+"\n\nVerdict: approve\n")
	r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
	r.Trace(layer1Tip)
	r.Commit("R0001: layer 1 review and trace")
	r.Git(r.Main, "push", "-q", "origin", deliverytest.Layer)
	return r
}

func TestD0775AC2_DonePromotesRollsBackAndSkipsEarly(t *testing.T) {
	t.Parallel()

	t.Run("non-early landing promotes raft and member acceptance and passes audit", func(t *testing.T) {
		t.Parallel()
		r, runEnv, _ := seedD0775DoneSingle(t, "rc1.txt", "raft rc1 body\n", "ac1.txt", "member ac1 body\n", true, "")
		code, out, errOut := doneOn(t, r, runEnv, deliverytest.Raft)
		if code != 0 || !strings.Contains(out, "landed R0001") {
			t.Fatalf("done failed: code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
		if got, err := os.ReadFile(filepath.Join(r.Main, "pickman/tests/acceptance/R0001/rc1.txt")); err != nil || string(got) != "raft rc1 body\n" {
			t.Fatalf("promoted raft acceptance missing or mismatched: %q err=%v", got, err)
		}
		if got, err := os.ReadFile(filepath.Join(r.Main, "pickman/tests/acceptance/c0001/ac1.txt")); err != nil || string(got) != "member ac1 body\n" {
			t.Fatalf("promoted member acceptance missing or mismatched: %q err=%v", got, err)
		}
		if _, err := os.Stat(filepath.Join(r.Main, ".trackers/pickman/rafts/done/R0001/acceptance")); !os.IsNotExist(err) {
			t.Fatalf("done/R0001/acceptance still exists: err=%v", err)
		}
		for _, p := range audit.RunAudit(context.Background(), r.Main, r.Env) {
			if p.Code == "spec-not-promoted" {
				t.Fatalf("unexpected audit error: %+v", p)
			}
		}
	})

	t.Run("non-early landing runs promoted raft spec.luau and synthesizes valid watch.txt", func(t *testing.T) {
		t.Parallel()
		r := deliverytest.New(t, deliverytest.Options{})
		r.Write("pickman/src/sample.luau", "--!strict\nreturn 1\n")
		r.Write(deliverytest.RaftDir+"/acceptance/rc1.spec.luau", "--!strict\nreturn true\n")
		r.Commit("tracker: add raft spec and pickman source")
		r.Git(r.Main, "push", "-q", "origin", "main")
		r.StartLayer()
		r.Write("pickman/src/sample.luau", "--!strict\nreturn 2\n")
		r.Commit("c0001: edit pickman source")
		var out, errBuf bytes.Buffer
		if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{deliverytest.Issue}); code != 0 {
			t.Fatalf("finish: code=%d\n%s\n%s", code, out.String(), errBuf.String())
		}
		r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
		finishSHA := r.Git(r.Main, "rev-parse", "HEAD")
		doc, chk := deliverytest.IssueDir+"/c0001.md", deliverytest.IssueDir+"/check.sh"
		r.Write(deliverytest.RaftDir+"/trace.md", "# Trace: R0001\n\nCommit: "+finishSHA+"\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n"+
			"| c0001:P1 | "+doc+":14 | "+chk+":2 | work.txt:1 |\n"+
			"| c0001:S1 | "+doc+":17 | "+chk+":2 | work.txt:1 |\n"+
			"| c0001:AC1 | "+doc+":22 | "+chk+":2 | pickman/src/sample.luau:2 |\n"+
			"\n## Source files\n\n| file | claims |\n|---|---|\n| work.txt | c0001:P1, c0001:S1 |\n| pickman/src/sample.luau | c0001:AC1 |\n")
		r.Commit("R0001: final review and trace")
		r.Git(r.Main, "push", "-q", "origin", deliverytest.Layer)

		binDir := filepath.Join(filepath.Dir(r.Origin), "bin")
		logPath := filepath.Join(filepath.Dir(r.Origin), "tools.log")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		luneStub := "#!/usr/bin/env bash\nprintf 'lune %s\\n' \"$*\" >> \"" + logPath + "\"\nexit 0\n"
		if err := os.WriteFile(filepath.Join(binDir, "lune"), []byte(luneStub), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(binDir, "luau-lsp"), []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		runEnv := mergeEnv(r.Env, "PICKMAN_FENCE_SPECS=1", "PICKMAN_DONE_GATE=0", prependPath(r.Env, binDir))
		code, dOut, dErr := doneOn(t, r, runEnv, deliverytest.Raft)
		if code != 0 || !strings.Contains(dOut, "landed R0001") {
			t.Fatalf("done failed: code=%d\nstdout=%s\nstderr=%s", code, dOut, dErr)
		}
		logged, _ := os.ReadFile(logPath)
		if !strings.Contains(string(logged), "tests/acceptance/R0001/rc1.spec.luau") {
			t.Fatalf("expected lune to run promoted raft spec, tool log=%q", string(logged))
		}
		if got := r.Git(r.Origin, "show", "main:pickman/tests/acceptance/R0001/rc1.spec.luau"); got != "--!strict\nreturn true" {
			t.Fatalf("origin/main missing promoted raft spec: %q", got)
		}
		watchText := r.Git(r.Origin, "show", "main:pickman/tests/acceptance/R0001/watch.txt")
		paths, why := watchmap.Parse(watchText)
		if why != "" || len(paths) == 0 {
			t.Fatalf("synthesized raft watch.txt invalid or empty (why=%q): %q", why, watchText)
		}
		reg, regErr := projects.Load(r.Main)
		if regErr != nil {
			t.Fatalf("load registry: %v", regErr)
		}
		if _, probs := watchmap.BuildContext(r.Main, reg); len(probs) > 0 {
			t.Fatalf("watch-check failed on promoted raft acceptance: %v", probs)
		}
	})

	t.Run("rollback removes empty promoted dirs for shared member and raft promotion", func(t *testing.T) {
		t.Parallel()
		r, runEnv, _ := seedD0775DoneSingle(t, "rc1.txt", "raft rc1 body\n", "ac1.txt", "member ac1 body\n", true, "")
		hook(t, r, "while read -r old new ref; do [ \"$ref\" = refs/heads/main ] && exit 1; done\nexit 0\n")
		code, out, errOut := doneOn(t, r, runEnv, deliverytest.Raft)
		if code != 1 || !strings.Contains(errOut, "could not push") {
			t.Fatalf("expected push refusal exit 1, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
		for _, p := range []string{"pickman/tests/acceptance/R0001", "pickman/tests/acceptance/c0001", "pickman/tests/acceptance"} {
			if _, err := os.Stat(filepath.Join(r.Main, filepath.FromSlash(p))); !os.IsNotExist(err) {
				t.Fatalf("rollback left %s behind: err=%v", p, err)
			}
		}
		if got, err := os.ReadFile(filepath.Join(r.Main, deliverytest.RaftDir, "acceptance/rc1.txt")); err != nil || string(got) != "raft rc1 body\n" {
			t.Fatalf("rollback lost active raft acceptance spec: %q err=%v", got, err)
		}
	})

	t.Run("early landing leaves raft acceptance in active and promotes only bound member", func(t *testing.T) {
		t.Parallel()
		r := seedD0775EarlyRaft(t)
		runEnv := mergeEnv(r.Env, "PICKMAN_FENCE_SPECS=1", "PICKMAN_DONE_GATE=0")
		code, out, errOut := doneOn(t, r, runEnv, deliverytest.Raft, "--through", deliverytest.Issue)
		if code != 0 || !strings.Contains(out, "landed R0001") {
			t.Fatalf("early done failed: code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
		if _, err := os.Stat(filepath.Join(r.Main, "pickman/tests/acceptance/c0001/ac1.txt")); err != nil {
			t.Fatalf("expected bound member acceptance promoted: %v", err)
		}
		if _, err := os.Stat(filepath.Join(r.Main, "pickman/tests/acceptance/R0001")); !os.IsNotExist(err) {
			t.Fatalf("early landing must not promote raft acceptance: err=%v", err)
		}
		if _, err := os.Stat(filepath.Join(r.Main, deliverytest.RaftDir, "acceptance/rc1.txt")); err != nil {
			t.Fatalf("early landing must keep active raft acceptance: %v", err)
		}
	})

	t.Run("raft-only spec.luau requires promote-check receipt before proof-cache reuse", func(t *testing.T) {
		t.Parallel()
		gateMarker := filepath.Join(t.TempDir(), "gate-ran")
		r, _, _ := seedD0775DoneSingle(t, "rc1.spec.luau", "--!strict\nreturn true\n", "", "", false, gateMarker)

		binDir := filepath.Join(filepath.Dir(r.Origin), "proofbin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, tool := range []string{"lune", "stylua", "selene", "luau-lsp", "rojo"} {
			stub := "#!/usr/bin/env bash\necho '" + tool + " 1.0.0'\n"
			if err := os.WriteFile(filepath.Join(binDir, tool), []byte(stub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		proofDir := filepath.Join(filepath.Dir(r.Origin), "proofs")
		if err := os.MkdirAll(proofDir, 0o755); err != nil {
			t.Fatal(err)
		}
		runEnv := mergeEnv(r.Env, prependPath(r.Env, binDir), "PICKMAN_DONE_GATE=1", "PICKMAN_FENCE_SPECS=0", "ZN_PROOF_CACHE=on", "ZN_PROOF_CACHE_DIR="+proofDir)
		land := r.Git(r.Main, "rev-parse", "HEAD")
		forkBase := r.Git(r.Main, "merge-base", "origin/main", land)
		diffOut := r.Git(r.Main, "diff", "--name-only", forkBase, land)
		var diff []string
		for _, line := range strings.Split(diffOut, "\n") {
			if line != "" {
				diff = append(diff, line)
			}
		}
		gIn, ok := proofcache.ComputeGateInputAtRev(context.Background(), r.Main, runEnv, land, diff, []string{"pickman"}, forkBase, "")
		if !ok {
			t.Fatalf("ComputeGateInputAtRev returned false (cannot seed gate receipt)")
		}
		gk, okK := proofcache.GateKey(gIn)
		if !okK {
			t.Fatalf("GateKey returned false")
		}
		if okW := proofcache.WriteReceipt(proofDir, proofcache.Receipt{
			Version:  proofcache.Version,
			Key:      gk,
			Kind:     proofcache.KindGateAffected,
			OK:       true,
			Head:     land,
			BlastSHA: gIn.BlastDigest,
		}); !okW {
			t.Fatalf("WriteReceipt returned false")
		}
		code, out, errOut := doneOn(t, r, runEnv, deliverytest.Raft)
		if code != 0 {
			t.Fatalf("done failed: code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
		if strings.Contains(out, "proof receipt matched") || strings.Contains(errOut, "done fast validation failed") {
			t.Fatalf("proof-cache fast path entered despite uncertified raft acceptance spec:\nstdout=%s\nstderr=%s", out, errOut)
		}
		if _, err := os.Stat(gateMarker); err != nil {
			t.Fatalf("expected affected gate to run when raft spec lacks promote-check receipt: %v", err)
		}
	})
}
