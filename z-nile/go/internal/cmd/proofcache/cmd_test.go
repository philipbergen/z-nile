package proofcache

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	pc "znile/internal/proofcache"
)

func run(t *testing.T, root string, environ []string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: environ, Stdout: &out, Stderr: &errOut}, args)
	return code, out.String(), errOut.String()
}

func writeFile(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// The usage refusals of z-nile/proof-cache.luau, captured from it on 2026-12-16 (E9): exit 2, `proof-cache: <msg>`
// and the usage on stderr, nothing on stdout.
func TestProofCacheUsageRefusals(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bad := writeFile(t, filepath.Join(dir, "bad.json"), "{bad\n")
	str := writeFile(t, filepath.Join(dir, "str.json"), "\"str\"\n")
	unknown := writeFile(t, filepath.Join(dir, "unknown.json"), "{\"kind\":\"nope\"}\n")
	num := writeFile(t, filepath.Join(dir, "num.json"), "{\"kind\":3}\n")
	arr := writeFile(t, filepath.Join(dir, "arr.json"), "[1,2]\n")
	hexKey := strings.Repeat("a", 64)
	cases := []struct {
		args []string
		msg  string
	}{
		{nil, "missing subcommand"},
		{[]string{"--"}, "missing subcommand"},
		{[]string{"nope"}, "unknown subcommand nope"},
		{[]string{"--", "nope"}, "unknown subcommand nope"},
		{[]string{"check-gate"}, "check-gate requires --projects <csv>"},
		{[]string{"check-gate", "--projects"}, "missing value for --projects"},
		{[]string{"check-gate", "--projects", ""}, "check-gate requires --projects <csv>"},
		{[]string{"check-gate", "--projects", " , ,"}, "check-gate --projects is empty"},
		{[]string{"check-gate", "--projects", "z-nile", "--go-checks", "2"}, "--go-checks must be 0 or 1"},
		{[]string{"check-gate", "--projects", "z-nile", "--app-page", "yes"}, "--app-page must be 0 or 1"},
		{[]string{"check-gate", "--projects", "z-nile", "--app-page"}, "missing value for --app-page"},
		{[]string{"check-gate", "--base"}, "missing value for --base"},
		{[]string{"check-gate", "--defs"}, "missing value for --defs"},
		{[]string{"check-gate", "--x"}, "unknown flag --x"},
		{[]string{"record-gate"}, "record-gate requires --key <hex64> --head <sha40> --blast-sha <hex64>"},
		{[]string{"record-gate", "--key", "abc", "--head", "def", "--blast-sha", "123"}, "record-gate requires --key <hex64> --head <sha40> --blast-sha <hex64>"},
		{[]string{"record-item", "--key", hexKey, "--head", strings.Repeat("A", 40), "--blast-sha", hexKey}, "record-item requires --key <hex64> --head <sha40> --blast-sha <hex64>"},
		{[]string{"record-item", "--key"}, "missing value for --key"},
		{[]string{"record-item", "--head"}, "missing value for --head"},
		{[]string{"record-item", "--blast-sha"}, "missing value for --blast-sha"},
		{[]string{"record-item", "--nope"}, "unknown flag --nope"},
		{[]string{"check-item"}, "check-item requires --script <repo-rel-check.sh>"},
		{[]string{"check-item", "--script", ""}, "check-item requires --script <repo-rel-check.sh>"},
		{[]string{"check-item", "--script"}, "missing value for --script"},
		{[]string{"check-item", "--x"}, "unknown flag --x"},
		{[]string{"validate-done"}, "validate-done requires existing --json <path>"},
		{[]string{"validate-done", "--json", "/nonexistent"}, "validate-done requires existing --json <path>"},
		{[]string{"validate-done", "--json", dir}, "validate-done requires existing --json <path>"},
		{[]string{"validate-done", "--json", bad}, "validate-done --json is not valid JSON object"},
		{[]string{"validate-done", "--x"}, "unknown flag --x"},
		{[]string{"parity-key"}, "parity-key requires existing --json <path>"},
		{[]string{"parity-key", "--json"}, "missing value for --json"},
		{[]string{"parity-key", "--x"}, "unknown flag --x"},
		{[]string{"parity-key", "--json", "/nonexistent"}, "parity-key requires existing --json <path>"},
		{[]string{"parity-key", "--json", bad}, "parity-key --json is not valid JSON object"},
		{[]string{"parity-key", "--json", str}, "parity-key --json is not valid JSON object"},
		{[]string{"parity-key", "--json", unknown}, "parity-key: unknown kind nope"},
		{[]string{"parity-key", "--json", num}, "parity-key: unknown kind 3"},
		{[]string{"parity-key", "--json", arr}, "parity-key: unknown kind nil"},
	}
	for _, c := range cases {
		code, out, errOut := run(t, dir, []string{"ZN_PROOF_CACHE=off"}, c.args...)
		want := "proof-cache: " + c.msg + "\n" + usage + "\n"
		if code != 2 || out != "" || errOut != want {
			t.Errorf("%v: exit %d out %q err %q, want exit 2 err %q", c.args, code, out, errOut, want)
		}
	}
}

const (
	toolPinsJSON  = `"toolPins":{"os":"darwin","lune":"lune 0.10.5","stylua":"stylua 2.5.2","selene":"selene 0.31.0","luauLsp":"1.70.1","rojo":"Rojo 7.7.1","goVersion":"go version go1.27.4 darwin/arm64","nodeVersion":"v22.0.0","rokitSha":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","globalTypesSha":"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}`
	gateStateJSON = `"gateState":{"luauSpecs":"suspended","goTestCache":"on","mutants":"suspended","lessonsHarvest":"suspended","preCodeApproval":"off","envOverrides":{"ZN_LUAU_SPECS":"","ZN_GO_TEST_CACHE":"","ZN_MUTANTS":"","ZN_LESSONS_HARVEST":"","ZN_PRE_CODE_APPROVAL":""}}`
)

// parity-key prints the key of its --json's kind; the keys are the ones the Luau form printed for the same files (E9).
func TestProofCacheParityKeyMatchesTheLuauKeys(t *testing.T) {
	t.Parallel()
	a, b, e, f := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("e", 64), strings.Repeat("f", 64)
	one, two := strings.Repeat("1", 64), strings.Repeat("2", 40)
	vectors := []struct{ name, body, key string }{
		{"gate-affected", `{"kind":"gate-affected","pickedProjects":["z-nile","pickman"],"blastDigest":"` + a + `","trackerLuauSha":"` + b + `","luauScopeSha":"` + e + `","baseEngineSha":"` + f + `",` + toolPinsJSON + `,` + gateStateJSON + `,"selectedSpecs":["z-nile:tests/meta/architecture.spec.luau","pickman:tests/unit/a.spec.luau"],"goChecks":true,"appPageWanted":false}`,
			"1d3fd29dfee047166f9f698dbfe74f383d65b12c918c55fa5d3aea32ea4704d1"},
		{"item-check", `{"kind":"item-check","itemId":"R0010","itemKind":"raft","blastDigest":"` + a + `","trackerLuauSha":"` + b + `","itemBlobsSha":"` + one + `","memberIds":["c0011","c0010"],` + toolPinsJSON + `,` + gateStateJSON + `,"selectedSpecs":["pickman:tests/unit/a.spec.luau"]}`,
			"6f17bd7182e2fb2cbfddfe9e835eafc846854a7ca8e209ca9dcd1ea0609dbdbe"},
		{"finish", `{"kind":"finish","issueId":"c0010","baseSha":"` + two + `","blastDigest":"` + a + `","trackerLuauSha":"` + b + `","itemBlobsSha":"` + one + `",` + toolPinsJSON + `,` + gateStateJSON + `,"selectedSpecs":["pickman:tests/unit/a.spec.luau"]}`,
			"99421c8b3a14386c1bbe3ec777b14184697d23093b38a28a8db47ba51a37470f"},
		{"promote-check", `{"kind":"promote-check","itemId":"R0010","itemKind":"raft","blastDigest":"` + a + `","trackerLuauSha":"` + b + `","itemBlobsSha":"` + one + `","memberIds":["c0010","c0011"],` + toolPinsJSON + `,` + gateStateJSON + `}`,
			"5a7a481d8cb260d488120f427cf82021abba1f2aca03856c05d59a94d9c4d287"},
	}
	dir := t.TempDir()
	for _, v := range vectors {
		path := writeFile(t, filepath.Join(dir, v.name+".json"), v.body+"\n")
		code, out, errOut := run(t, dir, nil, "--", "parity-key", "--json", path)
		if code != 0 || out != v.key+"\n" || errOut != "" {
			t.Errorf("%s: exit %d out %q err %q, want %s", v.name, code, out, errOut, v.key)
		}
	}
	noKey := writeFile(t, filepath.Join(dir, "nokey.json"), `{"kind":"gate-affected","pickedProjects":[]}`)
	if code, out, errOut := run(t, dir, nil, "parity-key", "--json", noKey); code != 1 || out != "" || errOut != "proof-cache: parity-key failed to compute key\n" {
		t.Errorf("no key: exit %d out %q err %q", code, out, errOut)
	}
	wrongType := writeFile(t, filepath.Join(dir, "wrongtype.json"), `{"kind":"gate-affected","pickedProjects":"z-nile"}`)
	if code, out, errOut := run(t, dir, nil, "parity-key", "--json", wrongType); code != 1 || out != "" || errOut != "proof-cache: parity-key failed to compute key\n" {
		t.Errorf("wrong type: exit %d out %q err %q", code, out, errOut)
	}
}

// ZN_PROOF_CACHE=off: every check says SKIP and no record writes, even with ZN_PROOF_CACHE_DIR set.
func TestProofCacheOffSwitch(t *testing.T) {
	t.Parallel()
	c := gittest.NewCheckouts(t, map[string]string{"a.txt": "a\n"})
	proofs := filepath.Join(t.TempDir(), "proofs")
	env := append(append([]string{}, c.Env...), "ZN_PROOF_CACHE=off", "ZN_PROOF_CACHE_DIR="+proofs)
	head := c.Git(c.Work, "rev-parse", "HEAD")
	key := strings.Repeat("a", 64)
	if code, out, errOut := run(t, c.Work, env, "check-gate", "--projects", "z-nile"); code != 0 || out != "SKIP\n" || errOut != "" {
		t.Errorf("check-gate: exit %d out %q err %q", code, out, errOut)
	}
	for _, sub := range []string{"record-gate", "record-item"} {
		if code, out, errOut := run(t, c.Work, env, sub, "--key", key, "--head", head, "--blast-sha", key); code != 0 || out != "" || errOut != "" {
			t.Errorf("%s: exit %d out %q err %q", sub, code, out, errOut)
		}
	}
	if _, err := os.Lstat(proofs); !os.IsNotExist(err) {
		t.Errorf("the off switch let a record write %s", proofs)
	}
	// with the cache on, the same record writes a receipt check-gate's reader takes as a hit
	on := append(append([]string{}, c.Env...), "ZN_PROOF_CACHE_DIR="+proofs)
	if code, _, errOut := run(t, c.Work, on, "record-gate", "--key", key, "--head", head, "--blast-sha", key); code != 0 || errOut != "" {
		t.Fatalf("record-gate: exit %d err %q", code, errOut)
	}
	if r, ok := pc.ReadReceipt(proofs, key, pc.KindGateAffected); !ok || r.Head != head || r.BlastSHA != key {
		t.Errorf("record-gate wrote %+v %v", r, ok)
	}
	if _, ok := pc.ReadReceipt(proofs, key, pc.KindItemCheck); ok {
		t.Errorf("a gate receipt read as an item receipt")
	}
	// a record for another head, a dirty tree or inside the spec run's promoted gate writes nothing
	other := strings.Repeat("b", 64)
	if code, _, _ := run(t, c.Work, on, "record-item", "--key", other, "--head", strings.Repeat("0", 40), "--blast-sha", key); code != 0 {
		t.Errorf("record-item for another head: exit %d", code)
	}
	promoted := append(append([]string{}, c.Env...), "PICKMAN_FENCE_SPECS=1", "XDG_CACHE_HOME="+filepath.Dir(proofs))
	if code, _, _ := run(t, c.Work, promoted, "record-item", "--key", other, "--head", head, "--blast-sha", key); code != 0 {
		t.Errorf("record-item in the promoted gate: exit %d", code)
	}
	c.Write(c.Work, map[string]string{"a.txt": "b\n"})
	if code, _, _ := run(t, c.Work, on, "record-item", "--key", other, "--head", head, "--blast-sha", key); code != 0 {
		t.Errorf("record-item on a dirty tree: exit %d", code)
	}
	if _, ok := pc.ReadReceipt(proofs, other, pc.KindItemCheck); ok {
		t.Errorf("a refused record wrote a receipt")
	}
	if code, out, _ := run(t, c.Work, on, "check-gate", "--projects", "z-nile"); code != 0 || out != "DIRTY\n" {
		t.Errorf("check-gate on a dirty tree: exit %d out %q", code, out)
	}
}

// check-item skips a script that is not an item's, or an item the tracker does not hold, and refuses a check.sh the
// lint refuses with exit 3.
func TestProofCacheCheckItemSkipsAndLint(t *testing.T) {
	t.Parallel()
	active := ".trackers/z-nile/issues/active/c0001"
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		active + "/c0001.md":   "---\nid: c0001\ntype: chore\nslug: one\ndesign: ready\nstatus: active\n---\n# c0001\n",
		active + "/check.sh":   "#!/usr/bin/env bash\nlune run z-nile/tests/run -- z-nile/tests/acceptance/c0001/nope.spec.luau\n",
	})
	env := append(append([]string{}, c.Env...), "ZN_PROOF_CACHE_DIR="+filepath.Join(t.TempDir(), "proofs"))
	for _, script := range []string{"foo/check.sh", "c0001/check.sh", ".trackers/z-nile/issues/active/c9999/check.sh"} {
		if code, out, errOut := run(t, c.Work, env, "check-item", "--script", script); code != 0 || out != "SKIP\n" || errOut != "" {
			t.Errorf("%s: exit %d out %q err %q", script, code, out, errOut)
		}
	}
	code, out, errOut := run(t, c.Work, env, "check-item", "--script", active+"/check.sh")
	if code != 3 || out != "" || !strings.HasPrefix(errOut, "check.sh lint: ") {
		t.Errorf("lint: exit %d out %q err %q", code, out, errOut)
	}
}

// A key round trip on a throwaway repository: check-gate and check-item miss, the records store their receipts, and
// the same checks then hit with the same key, head and blast digest. The tool pins come from stand-ins on PATH (the
// library probes them on the process's PATH, so this test sets it and is not parallel).
// serial: changes the process's environment (t.Setenv)
func TestProofCacheKeyRoundTrip(t *testing.T) { keyRoundTrip(t) }

// The session's gate switches never reach a fixture (gittest.Env drops them): the round trip is the same with the cache
// switched off and pointed elsewhere in this process's own environment (R0319 final-review-001 F3).
// serial: changes the process's environment (t.Setenv)
func TestProofCacheKeyRoundTripIgnoresTheSessionSwitches(t *testing.T) {
	for _, kv := range [][2]string{{"ZN_PROOF_CACHE", "off"}, {"ZN_PROOF_CACHE_DIR", "/nonexistent/proofs"}, {"ZN_STATIC_CACHE", "off"}, {"ZN_LUAU_SPECS", "run"}} {
		t.Setenv(kv[0], kv[1])
	}
	keyRoundTrip(t)
}

func keyRoundTrip(t *testing.T) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "bin")
	for name, ver := range map[string]string{"lune": "lune 0.10.5", "stylua": "stylua 2.5.2", "selene": "selene 0.31.0", "luau-lsp": "1.70.1", "rojo": "Rojo 7.7.1"} {
		writeFile(t, filepath.Join(bin, name), "#!/bin/sh\necho '"+ver+"'\n")
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	path := bin + string(os.PathListSeparator) + gittest.CleanPath()
	t.Setenv("PATH", path)
	active := ".trackers/z-nile/issues/active/c0001"
	c := gittest.NewCheckouts(t, map[string]string{
		".gitignore":                       ".cache/\n",
		"z-nile/projects.toml":             "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/settings.toml":             "[tracker]\nmode = \"in-repo\"\n",
		"z-nile/lib/a.luau":                "--!strict\nreturn 1\n",
		"z-nile/tests/tooling/a.spec.luau": "--!strict\nreturn 1\n",
		"z-nile/tests/tooling/a.watch.txt": "z-nile/lib/a.luau\n",
		active + "/c0001.md":               "---\nid: c0001\ntype: chore\nslug: one\ndesign: ready\nstatus: active\n---\n# c0001\n",
		active + "/check.sh":               "#!/usr/bin/env bash\n",
	})
	c.Git(c.Work, "checkout", "-q", "-b", "R0001/1/c0001")
	c.Commit(c.Work, "a source change", map[string]string{"z-nile/lib/a.luau": "--!strict\nreturn 2\n"})
	head := c.Git(c.Work, "rev-parse", "HEAD")
	env := gittest.Env(t, "PATH="+path, "ZN_PROOF_CACHE_DIR="+filepath.Join(t.TempDir(), "proofs"))

	trip := func(check []string, recordSub string) {
		t.Helper()
		code, out, errOut := run(t, c.Work, env, check...)
		f := strings.Fields(out)
		if code != 0 || len(f) != 4 || f[0] != "MISS" || f[2] != head || errOut != "" {
			t.Fatalf("%v: exit %d out %q err %q", check, code, out, errOut)
		}
		if code, out, errOut := run(t, c.Work, env, recordSub, "--key", f[1], "--head", f[2], "--blast-sha", f[3]); code != 0 || out != "" || errOut != "" {
			t.Fatalf("%s: exit %d out %q err %q", recordSub, code, out, errOut)
		}
		if code, again, _ := run(t, c.Work, env, check...); code != 0 || again != "HIT "+strings.Join(f[1:], " ")+"\n" {
			t.Errorf("%v after %s: exit %d out %q", check, recordSub, code, again)
		}
	}
	trip([]string{"check-gate", "--projects", "z-nile", "--go-checks", "0", "--app-page", "0"}, "record-gate")
	trip([]string{"check-item", "--script", active + "/check.sh"}, "record-item")

	// the override is in the key: --go-checks 1 pins the go version and keys the gate apart from --go-checks 0
	gateKey := func(goChecks string) string {
		t.Helper()
		code, out, errOut := run(t, c.Work, env, "check-gate", "--projects", "z-nile", "--go-checks", goChecks, "--app-page", "0")
		if f := strings.Fields(out); code == 0 && len(f) == 4 {
			return f[1]
		}
		t.Fatalf("--go-checks %s: exit %d out %q err %q", goChecks, code, out, errOut)
		return ""
	}
	if gateKey("1") == gateKey("0") {
		t.Errorf("--go-checks did not change the gate key")
	}
}

// validate-done defaults checkResults to true when omitted in JSON (fail closed, matching the retired Luau form).
func TestValidateDoneDefaultsCheckResultsToTrue(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	// Fake lune answering one clean verdict for validate-done so the test checks Go's checkResults default.
	writeFile(t, filepath.Join(bin, "lune"), "#!/bin/sh\necho '{\"files\":[{\"fence\":[],\"unresolved\":[],\"dynamic\":false},{\"fence\":[],\"unresolved\":[],\"dynamic\":false},{\"fence\":[],\"unresolved\":[],\"dynamic\":false}],\"sharedCacheDirs\":[]}'\n")
	if err := os.Chmod(filepath.Join(bin, "lune"), 0o755); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "tree")
	writeFile(t, filepath.Join(root, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(root, "z-nile/lib/a.luau"), "--!strict\nreturn 1\n")
	writeFile(t, filepath.Join(root, ".trackers/z-nile/rafts/done/R0090/R0090.md"), "---\nid: R0090\ntype: chore\nslug: r\nissues: [c0090]\ndesign: ready\n---\n# R0090\n")
	writeFile(t, filepath.Join(root, ".trackers/z-nile/rafts/done/R0090/check.sh"), "check \"AC1: ok\" true\nfinish\n")
	writeFile(t, filepath.Join(root, ".trackers/z-nile/issues/done/c0090/c0090.md"), "---\nid: c0090\ntype: chore\nslug: c\nraft: R0090\ndesign: ready\n---\n# c0090\n")
	writeFile(t, filepath.Join(root, ".trackers/z-nile/issues/done/c0090/check.sh"), "check \"AC1: ok\" true\nfinish\n")
	writeFile(t, filepath.Join(root, ".trackers/z-nile/issues/done/c0090/provenance.md"), "# Provenance: c0090\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-16 00:00 | delivered | human:test | raft=R0090 |\n")
	writeFile(t, filepath.Join(root, "z-nile/tests/acceptance/c0090/ok.spec.luau"), "--!strict\nreturn true\n")
	writeFile(t, filepath.Join(root, "z-nile/tests/acceptance/c0090/watch.txt"), "z-nile/lib/a.luau\n")
	// Notice: no results.txt and checkResults omitted from JSON.
	jpath := writeFile(t, filepath.Join(dir, "in.json"), `{"root":"`+root+`","project":"z-nile","home":"z-nile","raft":{"id":"R0090","doneDir":".trackers/z-nile/rafts/done/R0090","activeDir":".trackers/z-nile/rafts/active/R0090"},"members":[{"id":"c0090","doneDir":".trackers/z-nile/issues/done/c0090","activeDir":".trackers/z-nile/issues/active/c0090","promotedDir":"z-nile/tests/acceptance/c0090"}]}`)
	code, _, errOut := run(t, root, []string{"PATH=" + bin + string(os.PathListSeparator) + gittest.CleanPath()}, "validate-done", "--json", jpath)
	if code != 1 || !strings.Contains(errOut, "results.txt") {
		t.Fatalf("omitted checkResults should fail closed on missing results.txt: code=%d err=%q", code, errOut)
	}
}
