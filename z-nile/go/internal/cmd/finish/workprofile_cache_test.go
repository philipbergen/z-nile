package finish

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/proofcache"
)

func TestFinishProfileProofCacheSoundness(t *testing.T) {
	t.Parallel()
	const profiles = `[profiles.staticfin]
review_rounds = 1
raft_required = false
merge = { who = "human", when = "never" }
gate = { finish = "static", done = "static", land = "static" }
unapproved_guesses = false

[profiles.fullfin]
review_rounds = 1
raft_required = false
merge = { who = "human", when = "never" }
gate = { finish = "full", done = "full", land = "static" }
unapproved_guesses = false
`
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	if err := os.WriteFile(filepath.Join(root, "z-nile", "work-profiles.toml"), []byte(profiles), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "checkout", "main")
	gitRun(t, root, "add", "z-nile/work-profiles.toml")
	gitRun(t, root, "commit", "-m", "add profiles")
	gitRun(t, root, "checkout", "R0001/1/c0001")
	gitRun(t, root, "rebase", "main")

	// Use non-fence env so canCache is enabled, pointing proof dir at a temp directory.
	proofDir := t.TempDir()
	fakeBin := t.TempDir()
	if err := os.WriteFile(filepath.Join(fakeBin, "lune"), []byte("#!/usr/bin/env bash\nif [[ \"${1:-}\" == \"--version\" ]]; then echo 'lune 0.0.0'; exit 0; fi\nprintf '{\"files\":[{\"file\":\"tests/acceptance/c0193/tree.spec.luau\",\"loaded\":true,\"cases\":[{\"name\":\"ok\",\"ok\":true}]},{\"file\":\".trackers/pickman/issues/active/c0001/acceptance/ok.spec.luau\",\"loaded\":true,\"cases\":[{\"name\":\"ok\",\"ok\":true}]}]}\\n' > \"$PICKMAN_RESULTS\"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"stylua", "selene", "luau-lsp", "rojo"} {
		if err := os.WriteFile(filepath.Join(fakeBin, tool), []byte("#!/usr/bin/env bash\necho '"+tool+" 0.0.0'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	testPath := fakeBin + string(os.PathListSeparator) + gittest.CleanPath()
	staticEnv := gittest.Env(t,
		"PATH="+testPath,
		"ZN_LIVE=off",
		"ZN_DISPATCH=1",
		"PICKMAN_FENCE_SPECS=1",
		"PICKMAN_PREFLIGHT=1",
		"PICKMAN_DONE_GATE=1",
		"ZN_PROOF_CACHE_DIR="+proofDir,
		"ZN_WORK_PROFILE=staticfin",
	)
	// Confirm proof-cache dir stays empty under static finish: we inspect directly after writing check.sh stub.
	_ = env
	// Create a failing z-nile/check.sh so we know whether fullfin ignored a pre-seeded KindFinish receipt.
	gateMarker := filepath.Join(t.TempDir(), "gate-ran")
	gateScript := "#!/usr/bin/env bash\n# pickman_fence_all\necho \"$*\" >> " + gateMarker + "\nexit 0\n"
	if err := os.WriteFile(filepath.Join(root, "z-nile", "check.sh"), []byte(gateScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "z-nile", "lib", "ac.sh"), []byte("# pickman_fence_all\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "zn"), []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "z-nile", "settings.toml"), []byte("[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"suspended\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	libDir := filepath.Join(root, "z-nile", "tests", "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "z-nile", "tests", "run"), []byte("return\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"loops.luau":      "--!strict\nlocal loops = {}\nloops.ROOTS = {}\nloops.SKIP = {}\nloops.ALLOWED = {}\nreturn loops\n",
		"scanners.luau":   "--!strict\nlocal scanners = {}\nscanners.CASES = {}\nlocal ALIASES = {}\nreturn scanners\n",
		"fencerules.luau": "--!strict\nlocal fencerules = {}\nfencerules.NAMES = {}\nfencerules.ALLOWED = {}\nreturn fencerules\n",
		"cachepaths.luau": "--!strict\nlocal cachepaths = {}\ncachepaths.ALLOWED = {}\nreturn cachepaths\n",
		"fence.luau":      "-- pickman_fence_all\nreturn {}\n",
	} {
		if err := os.WriteFile(filepath.Join(libDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitRun(t, root, "add", "z-nile/check.sh", "z-nile/lib", "zn", "z-nile/projects.toml", "z-nile/settings.toml", "z-nile/tests")
	gitRun(t, root, "commit", "-m", "add stub gate, zn, and guard stubs")

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: staticEnv, Stdout: &out, Stderr: &errBuf}, []string{"c0001"})
	if code != 0 {
		t.Fatalf("staticfin finish failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	// F2: verify finish's build spend row in spend.d/*.tsv carries 13-col work_profile header and staticfin in col 13.
	spendDir := filepath.Join(root, ".trackers", "pickman", "issues", "active", "c0001", "spend.d")
	spendEntries, err := os.ReadDir(spendDir)
	if err != nil || len(spendEntries) == 0 {
		t.Fatalf("expected spend.d/*.tsv after staticfin finish (err=%v, len=%d)", err, len(spendEntries))
	}
	spendRaw, err := os.ReadFile(filepath.Join(spendDir, spendEntries[0].Name()))
	if err != nil {
		t.Fatalf("read spend.d TSV: %v", err)
	}
	if !bytes.Contains(spendRaw, []byte("\twork_profile\n")) || !bytes.Contains(spendRaw, []byte("\tstaticfin\n")) {
		t.Fatalf("finish spend.d TSV missing work_profile header or staticfin col:\n%s", string(spendRaw))
	}

	// F3: gate.finish = "static" must NOT write KindFinish, KindGateAffected, or post-squash KindItemCheck receipts.
	// (deliveryutil.RunCheck may legitimately record KindItemCheck for pre-squash HEAD because c0001/check.sh actually ran and passed.)
	finishHead := gitRun(t, root, "rev-parse", "HEAD")
	entries, err := os.ReadDir(proofDir)
	if err != nil {
		t.Fatalf("ReadDir proofDir: %v", err)
	}
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(proofDir, e.Name()))
		s := string(b)
		if bytes.Contains(b, []byte(`"kind":"finish"`)) || bytes.Contains(b, []byte(`"kind":"gate-affected"`)) {
			t.Fatalf("staticfin wrote disallowed receipt %s: %s", e.Name(), s)
		}
		if bytes.Contains(b, []byte(`"head":"`+finishHead+`"`)) {
			t.Fatalf("staticfin wrote post-squash receipt %s: %s", e.Name(), s)
		}
	}

	// Pre-seed a KindFinish receipt for the current key, then run with gate.finish = "full": it MUST ignore the receipt and invoke --full.
	base := gitRun(t, root, "merge-base", "main", "HEAD")
	fIn, okF := proofcache.ComputeFinishInput(context.Background(), root, staticEnv, "c0001", ".trackers/pickman/issues/active/c0001", base)
	if !okF {
		t.Fatal("ComputeFinishInput returned ok=false")
	}
	fKey, okK := proofcache.FinishKey(fIn)
	if !okK {
		t.Fatal("FinishKey returned ok=false")
	}
	if !proofcache.WriteReceipt(proofDir, proofcache.Receipt{
		Version:  proofcache.Version,
		Key:      fKey,
		Kind:     proofcache.KindFinish,
		OK:       true,
		Head:     gitRun(t, root, "rev-parse", "HEAD"),
		BlastSHA: fIn.BlastDigest,
	}) {
		t.Fatal("WriteReceipt returned false")
	}

	fullEnv := gittest.Env(t,
		"PATH="+testPath,
		"ZN_LIVE=off",
		"ZN_DISPATCH=1",
		"PICKMAN_FENCE_SPECS=1",
		"PICKMAN_PREFLIGHT=1",
		"PICKMAN_DONE_GATE=1",
		"ZN_PROOF_CACHE_DIR="+proofDir,
		"ZN_WORK_PROFILE=fullfin",
	)
	_ = os.Remove(gateMarker)
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: fullEnv, Stdout: &out, Stderr: &errBuf}, []string{"c0001"})
	if code != 0 {
		t.Fatalf("fullfin finish failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if bytes.Contains(out.Bytes(), []byte("proof-cache: hit finish")) {
		t.Fatalf("fullfin hit KindFinish receipt instead of bypassing cache:\n%s", out.String())
	}
	rawGate, _ := os.ReadFile(gateMarker)
	if !bytes.Contains(rawGate, []byte("--full")) {
		t.Fatalf("fullfin did not run z-nile/check.sh --full; marker=%q\nout=%s", string(rawGate), out.String())
	}
	// F4: verify fullfin also ran OwnAcceptanceSpecs (did not silently skip the spec loop).
	if bytes.Contains(out.Bytes(), []byte("skipping affected specs")) {
		t.Fatalf("fullfin skipped affected specs instead of running OwnAcceptanceSpecs:\n%s", out.String())
	}
}
