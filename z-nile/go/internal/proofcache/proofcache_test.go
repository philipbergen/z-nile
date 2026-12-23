package proofcache

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampleToolPins() ToolPins {
	return ToolPins{
		OS:             "darwin",
		Lune:           "lune 0.10.5",
		Stylua:         "stylua 2.5.2",
		Selene:         "selene 0.31.0",
		LuauLSP:        "1.70.1",
		Rojo:           "Rojo 7.7.1",
		GoVersion:      "go version go1.27.4 darwin/arm64",
		NodeVersion:    "v22.0.0",
		RokitSHA:       strings.Repeat("c", 64),
		GlobalTypesSHA: strings.Repeat("d", 64),
	}
}

func sampleGateState() GateState {
	return GateState{
		LuauSpecs:       "suspended",
		GoTestCache:     "on",
		Mutants:         "suspended",
		LessonsHarvest:  "suspended",
		PreCodeApproval: "off",
		EnvOverrides: map[string]string{
			"ZN_LUAU_SPECS":        "",
			"ZN_GO_TEST_CACHE":     "",
			"ZN_MUTANTS":           "",
			"ZN_LESSONS_HARVEST":   "",
			"ZN_PRE_CODE_APPROVAL": "",
		},
	}
}

func TestProofCacheParityVector(t *testing.T) {
	t.Parallel()
	tp := sampleToolPins()
	gs := sampleGateState()

	gateKey, ok := GateKey(GateKeyInput{
		PickedProjects: []string{"pickman", "z-nile"},
		BlastDigest:    strings.Repeat("a", 64),
		TrackerLuauSHA: strings.Repeat("b", 64),
		LuauScopeSHA:   strings.Repeat("e", 64),
		BaseEngineSHA:  strings.Repeat("f", 64),
		ToolPins:       tp,
		GateState:      gs,
		SelectedSpecs: []string{
			"pickman:tests/unit/a.spec.luau",
			"z-nile:tests/meta/architecture.spec.luau",
		},
		GoChecks:      true,
		AppPageWanted: false,
	})
	if !ok || len(gateKey) != 64 {
		t.Fatalf("GateKey failed: ok=%v key=%q", ok, gateKey)
	}
	t.Logf("gate-affected=%s", gateKey)

	itemKey, ok := ItemCheckKey(ItemCheckKeyInput{
		ItemID:         "R0010",
		ItemKind:       "raft",
		BlastDigest:    strings.Repeat("a", 64),
		TrackerLuauSHA: strings.Repeat("b", 64),
		ItemBlobsSHA:   strings.Repeat("1", 64),
		MemberIDs:      []string{"c0010", "c0011"},
		ToolPins:       tp,
		GateState:      gs,
		SelectedSpecs:  []string{"pickman:tests/unit/a.spec.luau"},
	})
	if !ok || len(itemKey) != 64 {
		t.Fatalf("ItemCheckKey failed: ok=%v key=%q", ok, itemKey)
	}
	t.Logf("item-check=%s", itemKey)

	finishKey, ok := FinishKey(FinishKeyInput{
		IssueID:        "c0010",
		BaseSHA:        strings.Repeat("2", 40),
		BlastDigest:    strings.Repeat("a", 64),
		TrackerLuauSHA: strings.Repeat("b", 64),
		ItemBlobsSHA:   strings.Repeat("1", 64),
		ToolPins:       tp,
		GateState:      gs,
		SelectedSpecs:  []string{"pickman:tests/unit/a.spec.luau"},
	})
	if !ok || len(finishKey) != 64 {
		t.Fatalf("FinishKey failed: ok=%v key=%q", ok, finishKey)
	}
	t.Logf("finish=%s", finishKey)

	promoteKey, ok := PromoteCheckKey(PromoteCheckKeyInput{
		ItemID:         "R0010",
		ItemKind:       "raft",
		BlastDigest:    strings.Repeat("a", 64),
		TrackerLuauSHA: strings.Repeat("b", 64),
		ItemBlobsSHA:   strings.Repeat("1", 64),
		MemberIDs:      []string{"c0010", "c0011"},
		ToolPins:       tp,
		GateState:      gs,
	})
	if !ok || len(promoteKey) != 64 {
		t.Fatalf("PromoteCheckKey failed: ok=%v key=%q", ok, promoteKey)
	}
	t.Logf("promote-check=%s", promoteKey)
}

func TestProofCacheDirAndDisabled(t *testing.T) {
	t.Parallel()
	if !IsDisabled("off") || IsDisabled("on") || IsDisabled("") {
		t.Fatalf("unexpected IsDisabled behavior")
	}
	if got := ProofDir([]string{"ZN_PROOF_CACHE=off", "HOME=/u/a"}); got != "" {
		t.Fatalf("expected empty dir when disabled, got %q", got)
	}
	if got := ProofDir([]string{"PICKMAN_TEST_JAIL=jailed", "HOME=/u/a"}); got != "" {
		t.Fatalf("expected empty dir under jail without explicit dir, got %q", got)
	}
	if got := ProofDir([]string{"PICKMAN_TEST_JAIL=jailed", "ZN_PROOF_CACHE_DIR=/tmp/p///"}); got != "/tmp/p" {
		t.Fatalf("expected explicit dir under jail, got %q", got)
	}
	if got := ProofDir([]string{"XDG_CACHE_HOME=/xdg///", "HOME=/u/a"}); got != "/xdg/zn/proofs" {
		t.Fatalf("expected XDG dir, got %q", got)
	}
	if got := ProofDir([]string{"HOME=/u/a///"}); got != "/u/a/.cache/zn/proofs" {
		t.Fatalf("expected HOME/.cache dir, got %q", got)
	}
}

func TestProofCacheReceiptIOAndSymlinks(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "proofs")
	key := strings.Repeat("a", 64)
	head := strings.Repeat("b", 40)
	blast := strings.Repeat("c", 64)

	if _, ok := ReadReceipt(dir, key, KindGateAffected); ok {
		t.Fatalf("expected miss on absent dir")
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatalf("ReadReceipt must not create dir")
	}

	rec := Receipt{
		Version:  Version,
		Key:      key,
		Kind:     KindGateAffected,
		OK:       true,
		Head:     head,
		BlastSHA: blast,
	}
	if !WriteReceipt(dir, rec) {
		t.Fatalf("WriteReceipt failed")
	}
	got, ok := ReadReceipt(dir, key, KindGateAffected)
	if !ok || got.Head != head {
		t.Fatalf("ReadReceipt failed: ok=%v got=%+v", ok, got)
	}

	// Oversized receipt fails closed
	overPath := filepath.Join(dir, key+".json")
	if err := os.WriteFile(overPath, []byte(`{"pad":"`+strings.Repeat("x", MaxReceiptBytes+10)+`"}`), 0o600); err != nil {
		t.Fatalf("write oversized: %v", err)
	}
	if _, ok := ReadReceipt(dir, key, KindGateAffected); ok {
		t.Fatalf("expected oversized receipt to fail closed")
	}

	// Symlinked receipt fails closed
	decoy := filepath.Join(dir, "decoy.json")
	if err := os.WriteFile(decoy, []byte(`{"version":1,"key":"`+key+`","kind":"gate-affected","ok":true,"head":"`+head+`","blastSha":"`+blast+`"}`), 0o600); err != nil {
		t.Fatalf("write decoy: %v", err)
	}
	_ = os.Remove(overPath)
	if err := os.Symlink(decoy, overPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, ok := ReadReceipt(dir, key, KindGateAffected); ok {
		t.Fatalf("expected symlinked receipt to fail closed")
	}

	// Symlinked ancestor dir fails closed on write and read
	realTarget := filepath.Join(tmp, "real")
	symDir := filepath.Join(tmp, "sym")
	if err := os.MkdirAll(realTarget, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Symlink(realTarget, symDir); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}
	if WriteReceipt(filepath.Join(symDir, "nested"), rec) {
		t.Fatalf("WriteReceipt must refuse symlinked ancestor")
	}
}

func TestLookPathInEnv(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin1 := filepath.Join(dir, "bin1")
	bin2 := filepath.Join(dir, "bin2")
	for _, d := range []string{bin1, bin2} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	nonExec := filepath.Join(bin1, "tool-noexec")
	if err := os.WriteFile(nonExec, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(bin1, "tool-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(bin1, "tool-ok")
	second := filepath.Join(bin2, "tool-ok")
	for _, p := range []string{first, second} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	pathList := bin1 + string(os.PathListSeparator) + bin2

	// Explicit empty or missing PATH never falls back to parent process PATH.
	if got, ok := lookPathInEnv([]string{"PATH="}, "git"); ok || got != "" {
		t.Errorf("empty PATH found git: %q %v", got, ok)
	}
	if got, ok := lookPathInEnv([]string{"OTHER=1"}, "git"); ok || got != "" {
		t.Errorf("missing PATH found git: %q %v", got, ok)
	}
	// Missing, non-executable, directory, and relative PATH entry all fail closed.
	if got, ok := lookPathInEnv([]string{"PATH=" + pathList}, "tool-missing"); ok || got != "" {
		t.Errorf("missing binary returned: %q %v", got, ok)
	}
	if got, ok := lookPathInEnv([]string{"PATH=" + pathList}, "tool-noexec"); ok || got != "" {
		t.Errorf("non-executable binary returned: %q %v", got, ok)
	}
	if got, ok := lookPathInEnv([]string{"PATH=" + pathList}, "tool-dir"); ok || got != "" {
		t.Errorf("directory returned: %q %v", got, ok)
	}
	if got, ok := lookPathInEnv([]string{"PATH=."}, "tool-ok"); ok || got != "" {
		t.Errorf("relative PATH entry returned: %q %v", got, ok)
	}
	// First matching executable wins.
	if got, ok := lookPathInEnv([]string{"PATH=" + pathList}, "tool-ok"); !ok || got != first {
		t.Errorf("got (%q, %v), want (%q, true)", got, ok, first)
	}
}
