package trackerindex

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/decisions"
	"znile/internal/gittest"
	"znile/internal/statebus"
)

func sampleDiskSnapshot() *Snapshot {
	return &Snapshot{
		Key: IndexKey{
			MainCommitSHA:  "0123456789abcdef0123456789abcdef01234567",
			MainTreeSHA:    "fedcba9876543210fedcba9876543210fedcba98",
			TrackerTreeSHA: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		},
		BuiltAt: 1735689600,
		Tributaries: map[string][]TributaryDef{
			"z-nile": {
				{Name: "ui", Purpose: "UI", Dropped: 3},
			},
		},
		Items: map[string]*IndexedItem{
			"f0010": {
				ID:    "f0010",
				Kind:  "issue",
				Title: "Sample",
				Decisions: &decisions.Document{
					Entries: []decisions.Entry{
						{ID: "D1", Line: 42, Title: "Choice"},
					},
				},
			},
		},
		ItemIDs: []string{"f0010"},
	}
}

func TestEncodeDecodeDiskSnapshot_RoundTripAndValidation(t *testing.T) {
	t.Parallel()
	repoRoot := t.TempDir()
	snap := sampleDiskSnapshot()

	raw, err := EncodeDiskSnapshot(repoRoot, snap)
	if err != nil {
		t.Fatalf("EncodeDiskSnapshot: %v", err)
	}
	if len(raw) <= 56 {
		t.Fatalf("encoded snapshot too short: %d", len(raw))
	}

	got, err := DecodeDiskSnapshot(raw, repoRoot)
	if err != nil {
		t.Fatalf("DecodeDiskSnapshot: %v", err)
	}
	if got.Key.MainCommitSHA != snap.Key.MainCommitSHA {
		t.Fatalf("MainCommitSHA = %q, want %q", got.Key.MainCommitSHA, snap.Key.MainCommitSHA)
	}
	if got.Tributaries["z-nile"][0].Dropped != 3 {
		t.Fatalf("TributaryDef.Dropped = %d, want 3", got.Tributaries["z-nile"][0].Dropped)
	}
	if got.Items["f0010"].Decisions.Entries[0].Line != 42 {
		t.Fatalf("decisions.Entry.Line = %d, want 42", got.Items["f0010"].Decisions.Entries[0].Line)
	}

	// Normalized repoRoot (trailing slash) still matches.
	if _, err := DecodeDiskSnapshot(raw, repoRoot+string(os.PathSeparator)); err != nil {
		t.Fatalf("DecodeDiskSnapshot with trailing slash failed: %v", err)
	}
	// Empty expectedRepoRoot skips repo root check.
	if _, err := DecodeDiskSnapshot(raw, ""); err != nil {
		t.Fatalf("DecodeDiskSnapshot with empty expectedRepoRoot failed: %v", err)
	}

	// Short input (< 56 bytes).
	if _, err := DecodeDiskSnapshot(raw[:55], repoRoot); err == nil {
		t.Errorf("expected error for <56 byte input")
	}

	// Bad magic.
	badMagic := append([]byte(nil), raw...)
	badMagic[0] = 'X'
	if _, err := DecodeDiskSnapshot(badMagic, repoRoot); err == nil {
		t.Errorf("expected error for bad magic")
	}

	// Schema version mismatch.
	badSchema := append([]byte(nil), raw...)
	binary.BigEndian.PutUint32(badSchema[8:12], DiskSnapshotSchemaVersion+1)
	if _, err := DecodeDiskSnapshot(badSchema, repoRoot); err == nil {
		t.Errorf("expected error for schema mismatch")
	}

	// Non-zero flags.
	badFlags := append([]byte(nil), raw...)
	binary.BigEndian.PutUint32(badFlags[12:16], 1)
	if _, err := DecodeDiskSnapshot(badFlags, repoRoot); err == nil {
		t.Errorf("expected error for non-zero flags")
	}

	// Payload length mismatch.
	badLen := append([]byte(nil), raw...)
	binary.BigEndian.PutUint64(badLen[16:24], uint64(len(raw)-56+1))
	if _, err := DecodeDiskSnapshot(badLen, repoRoot); err == nil {
		t.Errorf("expected error for payloadLen mismatch")
	}

	// SHA-256 bitflip.
	badSHA := append([]byte(nil), raw...)
	badSHA[len(badSHA)-1] ^= 0x01
	if _, err := DecodeDiskSnapshot(badSHA, repoRoot); err == nil {
		t.Errorf("expected error for SHA-256 bitflip")
	}

	// Corrupt gob payload with valid header and matching SHA-256.
	corruptPayload := []byte("not-valid-gob-bytes")
	corruptRaw := make([]byte, 56+len(corruptPayload))
	copy(corruptRaw[0:8], raw[0:8])
	binary.BigEndian.PutUint32(corruptRaw[8:12], DiskSnapshotSchemaVersion)
	binary.BigEndian.PutUint32(corruptRaw[12:16], 0)
	binary.BigEndian.PutUint64(corruptRaw[16:24], uint64(len(corruptPayload)))
	sum := sha256.Sum256(corruptPayload)
	copy(corruptRaw[24:56], sum[:])
	copy(corruptRaw[56:], corruptPayload)
	if _, err := DecodeDiskSnapshot(corruptRaw, repoRoot); err == nil {
		t.Errorf("expected error for corrupt gob payload")
	}

	// Wrong repoRoot.
	otherRoot := t.TempDir()
	if _, err := DecodeDiskSnapshot(raw, otherRoot); err == nil {
		t.Errorf("expected error for mismatched RepoRoot")
	}

	// Empty MainCommitSHA rejected.
	emptySHA := sampleDiskSnapshot()
	emptySHA.Key.MainCommitSHA = ""
	rawEmpty, err := EncodeDiskSnapshot(repoRoot, emptySHA)
	if err != nil {
		t.Fatalf("EncodeDiskSnapshot empty MainCommitSHA: %v", err)
	}
	if _, err := DecodeDiskSnapshot(rawEmpty, repoRoot); err == nil {
		t.Errorf("expected error for empty MainCommitSHA")
	}

	// Nil Items rejected.
	nilItems := sampleDiskSnapshot()
	nilItems.Items = nil
	rawNilItems, err := EncodeDiskSnapshot(repoRoot, nilItems)
	if err != nil {
		t.Fatalf("EncodeDiskSnapshot nil Items: %v", err)
	}
	if _, err := DecodeDiskSnapshot(rawNilItems, repoRoot); err == nil {
		t.Errorf("expected error for nil Items")
	}

	// Nil Snapshot rejected by EncodeDiskSnapshot.
	if _, err := EncodeDiskSnapshot(repoRoot, nil); err == nil {
		t.Errorf("expected error encoding nil Snapshot")
	}

	// Helper to wrap any diskSnapshotPayload in a valid 56-byte header + SHA-256.
	wrapPayload := func(doc diskSnapshotPayload) []byte {
		var buf bytes.Buffer
		if err := gob.NewEncoder(&buf).Encode(doc); err != nil {
			t.Fatalf("gob encode crafted payload: %v", err)
		}
		p := buf.Bytes()
		out := make([]byte, diskSnapshotHeaderSize+len(p))
		copy(out[0:8], diskSnapshotMagic[:])
		binary.BigEndian.PutUint32(out[8:12], DiskSnapshotSchemaVersion)
		binary.BigEndian.PutUint32(out[12:16], 0)
		binary.BigEndian.PutUint64(out[16:24], uint64(len(p)))
		sum := sha256.Sum256(p)
		copy(out[24:56], sum[:])
		copy(out[diskSnapshotHeaderSize:], p)
		return out
	}

	// Inner SchemaVersion mismatch rejected.
	badInnerSchema := wrapPayload(diskSnapshotPayload{
		SchemaVersion: DiskSnapshotSchemaVersion + 1,
		RepoRoot:      normalizeRepoRoot(repoRoot),
		Snapshot:      sampleDiskSnapshot(),
	})
	if _, err := DecodeDiskSnapshot(badInnerSchema, repoRoot); err == nil {
		t.Errorf("expected error for inner SchemaVersion mismatch")
	}

	// Inner nil Snapshot rejected.
	nilInnerSnap := wrapPayload(diskSnapshotPayload{
		SchemaVersion: DiskSnapshotSchemaVersion,
		RepoRoot:      normalizeRepoRoot(repoRoot),
		Snapshot:      nil,
	})
	if _, err := DecodeDiskSnapshot(nilInnerSnap, repoRoot); err == nil {
		t.Errorf("expected error for inner nil Snapshot")
	}

	// Oversized input (> MaxDiskSnapshotBytes) rejected by DecodeDiskSnapshot.
	oversized := make([]byte, MaxDiskSnapshotBytes+1)
	if _, err := DecodeDiskSnapshot(oversized, repoRoot); err == nil {
		t.Errorf("expected error for oversized DecodeDiskSnapshot input")
	}
}

func TestLoadAndWriteDiskSnapshot_SymlinkDirectoryAndAtomic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	repoRoot := t.TempDir()
	snapPath := filepath.Join(dir, DiskSnapshotFile)
	snap := sampleDiskSnapshot()

	// Empty path or missing file -> (nil, false, nil).
	if got, disc, err := LoadDiskSnapshot("", repoRoot); got != nil || disc || err != nil {
		t.Fatalf("LoadDiskSnapshot empty = (%v, %v, %v), want (nil, false, nil)", got, disc, err)
	}
	if got, disc, err := LoadDiskSnapshot(snapPath, repoRoot); got != nil || disc || err != nil {
		t.Fatalf("LoadDiskSnapshot missing = (%v, %v, %v), want (nil, false, nil)", got, disc, err)
	}

	// Atomic write succeeds, mode 0600, zero temp leftovers.
	if err := WriteDiskSnapshot(snapPath, repoRoot, snap); err != nil {
		t.Fatalf("WriteDiskSnapshot: %v", err)
	}
	st, err := os.Lstat(snapPath)
	if err != nil {
		t.Fatalf("Lstat written snapshot: %v", err)
	}
	if !st.Mode().IsRegular() || st.Mode().Perm() != 0o600 {
		t.Fatalf("written snapshot mode = %v, want regular 0600", st.Mode())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".zn-tmp.") {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}

	// Load succeeds.
	loaded, disc, err := LoadDiskSnapshot(snapPath, repoRoot)
	if err != nil || disc || loaded == nil {
		t.Fatalf("LoadDiskSnapshot valid = (%v, %v, %v)", loaded, disc, err)
	}

	// Directory at snapshot path: Load fails closed WITHOUT removing it; Write refuses.
	dirAsSnap := filepath.Join(dir, "dir-snap")
	if err := os.Mkdir(dirAsSnap, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, disc, err := LoadDiskSnapshot(dirAsSnap, repoRoot); got != nil || disc || err == nil {
		t.Fatalf("LoadDiskSnapshot dir = (%v, %v, %v), want (nil, false, err)", got, disc, err)
	}
	if _, err := os.Lstat(dirAsSnap); err != nil {
		t.Fatalf("LoadDiskSnapshot removed directory: %v", err)
	}
	if err := WriteDiskSnapshot(dirAsSnap, repoRoot, snap); err == nil {
		t.Fatalf("WriteDiskSnapshot to directory should fail")
	}

	// Symlink at snapshot path: Write refuses fail-closed; Load unlinks only symlink, preserves target.
	sentinel := filepath.Join(t.TempDir(), "sentinel.txt")
	sentinelBody := []byte("keep-me")
	if err := os.WriteFile(sentinel, sentinelBody, 0o600); err != nil {
		t.Fatal(err)
	}
	symSnap := filepath.Join(dir, "sym-snap.bin")
	if err := os.Symlink(sentinel, symSnap); err != nil {
		t.Fatal(err)
	}
	if err := WriteDiskSnapshot(symSnap, repoRoot, snap); err == nil {
		t.Fatalf("WriteDiskSnapshot to symlink should fail")
	}
	if got, err := os.ReadFile(sentinel); err != nil || !bytes.Equal(got, sentinelBody) {
		t.Fatalf("WriteDiskSnapshot touched symlink target: err=%v body=%q", err, string(got))
	}
	if got, disc, err := LoadDiskSnapshot(symSnap, repoRoot); got != nil || !disc || err == nil {
		t.Fatalf("LoadDiskSnapshot symlink = (%v, %v, %v), want (nil, true, err)", got, disc, err)
	}
	if _, err := os.Lstat(symSnap); !os.IsNotExist(err) {
		t.Fatalf("symlink was not unlinked: %v", err)
	}
	if got, err := os.ReadFile(sentinel); err != nil || !bytes.Equal(got, sentinelBody) {
		t.Fatalf("LoadDiskSnapshot touched symlink target: err=%v body=%q", err, string(got))
	}

	// Symlink parent directory refused by WriteDiskSnapshot and LoadDiskSnapshot (without touching external file).
	realParent := filepath.Join(dir, "real-parent")
	if err := os.Mkdir(realParent, 0o700); err != nil {
		t.Fatal(err)
	}
	extFile := filepath.Join(realParent, DiskSnapshotFile)
	extBody := []byte("not-a-snapshot-external-file")
	if err := os.WriteFile(extFile, extBody, 0o600); err != nil {
		t.Fatal(err)
	}
	symParent := filepath.Join(dir, "sym-parent")
	if err := os.Symlink(realParent, symParent); err != nil {
		t.Fatal(err)
	}
	if err := WriteDiskSnapshot(filepath.Join(symParent, DiskSnapshotFile), repoRoot, snap); err == nil {
		t.Fatalf("WriteDiskSnapshot inside symlink parent dir should fail")
	}
	if got, disc, err := LoadDiskSnapshot(filepath.Join(symParent, DiskSnapshotFile), repoRoot); got != nil || disc || err == nil {
		t.Fatalf("LoadDiskSnapshot inside symlink parent = (%v, %v, %v), want (nil, false, err)", got, disc, err)
	}
	if got, err := os.ReadFile(extFile); err != nil || !bytes.Equal(got, extBody) {
		t.Fatalf("LoadDiskSnapshot touched external file via symlinked parent: err=%v body=%q", err, string(got))
	}

	// Missing parent directory returns (nil, false, nil).
	missingParentPath := filepath.Join(dir, "no-such-parent", DiskSnapshotFile)
	if got, disc, err := LoadDiskSnapshot(missingParentPath, repoRoot); got != nil || disc || err != nil {
		t.Fatalf("LoadDiskSnapshot missing parent = (%v, %v, %v), want (nil, false, nil)", got, disc, err)
	}

	// FIFO at snapshot path returns (nil, false, err) promptly without blocking or unlinking.
	fifoPath := filepath.Join(dir, "snap.fifo")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	if got, disc, err := LoadDiskSnapshot(fifoPath, repoRoot); got != nil || disc || err == nil {
		t.Fatalf("LoadDiskSnapshot fifo = (%v, %v, %v), want (nil, false, err)", got, disc, err)
	}
	if _, err := os.Lstat(fifoPath); err != nil {
		t.Fatalf("LoadDiskSnapshot removed fifo: %v", err)
	}

	// Invalid filenames refused by WriteDiskSnapshot.
	for _, bad := range []string{"", ".", "..", "/"} {
		if err := WriteDiskSnapshot(bad, repoRoot, snap); err == nil {
			t.Errorf("WriteDiskSnapshot(%q) should fail", bad)
		}
	}

	// Oversized regular file (> MaxDiskSnapshotBytes) discarded by LoadDiskSnapshot.
	overPath := filepath.Join(dir, "oversized.bin")
	if f, err := os.Create(overPath); err != nil {
		t.Fatal(err)
	} else {
		_ = f.Close()
	}
	if err := os.Truncate(overPath, MaxDiskSnapshotBytes+1); err != nil {
		t.Fatal(err)
	}
	if got, disc, err := LoadDiskSnapshot(overPath, repoRoot); got != nil || !disc || err == nil {
		t.Fatalf("LoadDiskSnapshot oversized = (%v, %v, %v), want (nil, true, err)", got, disc, err)
	}
	if _, err := os.Lstat(overPath); !os.IsNotExist(err) {
		t.Fatalf("oversized file was not discarded: %v", err)
	}

	// Empty regular file (size 0) is discarded by LoadDiskSnapshot.
	zeroPath := filepath.Join(dir, "zero.bin")
	if err := os.WriteFile(zeroPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, disc, err := LoadDiskSnapshot(zeroPath, repoRoot); got != nil || !disc || err == nil {
		t.Fatalf("LoadDiskSnapshot empty file = (%v, %v, %v), want (nil, true, err)", got, disc, err)
	}
	if _, err := os.Lstat(zeroPath); !os.IsNotExist(err) {
		t.Fatalf("zero-byte file was not discarded: %v", err)
	}
}

func TestIndexClose_FlushesDirtySyncGetAndAccountsWriteErrors(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)
	snapDir := t.TempDir()
	snapPath := filepath.Join(snapDir, DiskSnapshotFile)

	// Synchronous Get without background rebuild must flush on Close().
	idx1 := New(Config{
		RepoRoot:     repo,
		Env:          env,
		Bus:          &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		SnapshotPath: snapPath,
	})
	if _, _, err := idx1.Get(context.Background()); err != nil {
		t.Fatalf("idx1.Get: %v", err)
	}
	if idx1.Stats().DiskWrites != 0 {
		t.Fatalf("expected 0 DiskWrites before Close on sync Get, got %d", idx1.Stats().DiskWrites)
	}
	idx1.Close()
	if idx1.Stats().DiskWrites != 1 {
		t.Fatalf("expected 1 DiskWrites after Close, got %d", idx1.Stats().DiskWrites)
	}
	if _, err := os.Lstat(snapPath); err != nil {
		t.Fatalf("expected snapshot file after Close: %v", err)
	}

	// Hydrating and immediately closing without rebuilding must NOT rewrite the hydrated snapshot.
	idx2 := New(Config{
		RepoRoot:     repo,
		Env:          env,
		Bus:          &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		SnapshotPath: snapPath,
	})
	if idx2.Stats().DiskHydrations != 1 {
		t.Fatalf("expected 1 DiskHydrations, got %d", idx2.Stats().DiskHydrations)
	}
	idx2.Close()
	if idx2.Stats().DiskWrites != 0 {
		t.Fatalf("expected 0 DiskWrites when closing with only hydrated snapshot, got %d", idx2.Stats().DiskWrites)
	}

	// Non-fatal DiskWriteErrors accounting when SnapshotPath is an existing directory.
	badPath := filepath.Join(snapDir, "is-a-dir")
	if err := os.Mkdir(badPath, 0o700); err != nil {
		t.Fatal(err)
	}
	idx3 := New(Config{
		RepoRoot:     repo,
		Env:          env,
		Bus:          &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		SnapshotPath: badPath,
	})
	if _, _, err := idx3.Get(context.Background()); err != nil {
		t.Fatalf("idx3.Get: %v", err)
	}
	idx3.Close()
	if idx3.Stats().DiskWriteErrors < 1 {
		t.Fatalf("expected DiskWriteErrors >= 1 when SnapshotPath is a directory, got %d", idx3.Stats().DiskWriteErrors)
	}
}

func TestBackgroundRefresh_PersistsAfterSyncGetHitAndDedupes(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)
	snapPath := filepath.Join(t.TempDir(), DiskSnapshotFile)

	idx := New(Config{
		RepoRoot:     repo,
		Env:          env,
		Bus:          &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		SnapshotPath: snapPath,
	})
	defer idx.Close()

	// Warm via synchronous Get: no disk write yet.
	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("sync Get: %v", err)
	}
	if got := idx.Stats().DiskWrites; got != 0 {
		t.Fatalf("DiskWrites after sync Get = %d, want 0", got)
	}

	// TriggerWarmRefresh hits warm cache (hit==true) and must still persist the unpersisted snapshot once.
	idx.TriggerWarmRefresh()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := idx.Stats()
		if st.BackgroundRebuilds >= 1 && st.DiskWrites >= 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if got := idx.Stats().DiskWrites; got != 1 {
		t.Fatalf("DiskWrites after TriggerWarmRefresh on warm hit = %d, want 1", got)
	}
	if _, err := os.Lstat(snapPath); err != nil {
		t.Fatalf("expected snapshot file on disk: %v", err)
	}

	// A second TriggerWarmRefresh on the same snapshot must not rewrite it.
	beforeRebuilds := idx.Stats().BackgroundRebuilds
	idx.TriggerWarmRefresh()
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if idx.Stats().BackgroundRebuilds > beforeRebuilds {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if got := idx.Stats().DiskWrites; got != 1 {
		t.Fatalf("DiskWrites after second TriggerWarmRefresh = %d, want 1", got)
	}
}

func TestAsyncWithdrawn_PersistsWithdrawnStubsAcrossRestart(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)
	snapPath := filepath.Join(t.TempDir(), DiskSnapshotFile)

	// Delete f0010 in a second commit so it becomes a withdrawn stub.
	if err := os.RemoveAll(filepath.Join(repo, ".trackers/z-nile/issues/f0010")); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "withdraw f0010")

	idx1 := New(Config{
		RepoRoot:       repo,
		Env:            env,
		Bus:            &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		SnapshotPath:   snapPath,
		AsyncWithdrawn: true,
	})
	idx1.TriggerWarmRefresh()
	deadline := time.Now().Add(5 * time.Second)
	persistedBeforeClose := false
	for time.Now().Before(deadline) {
		if diskSnap, _, err := LoadDiskSnapshot(snapPath, repo); err == nil && diskSnap != nil {
			for _, w := range diskSnap.Withdrawn {
				if w.ID == "f0010" {
					persistedBeforeClose = true
					break
				}
			}
			if persistedBeforeClose {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !persistedBeforeClose {
		t.Fatalf("timed out waiting for withdrawn stub f0010 to be persisted on disk before Close()")
	}
	idx1.Close()

	// Cold restart must hydrate with the withdrawn stub intact.
	idx2 := New(Config{
		RepoRoot:       repo,
		Env:            env,
		Bus:            &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		SnapshotPath:   snapPath,
		AsyncWithdrawn: true,
	})
	defer idx2.Close()
	if idx2.Stats().DiskHydrations != 1 {
		t.Fatalf("DiskHydrations = %d, want 1", idx2.Stats().DiskHydrations)
	}
	snap2 := idx2.snapPtr.Load()
	if snap2 == nil || len(snap2.Withdrawn) == 0 {
		t.Fatalf("hydrated snapshot missing withdrawn stubs: %+v", snap2)
	}
	found := false
	for _, w := range snap2.Withdrawn {
		if w.ID == "f0010" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("hydrated withdrawn stubs missing f0010: %+v", snap2.Withdrawn)
	}
}

func TestPersistSnapshot_NeverOverwritesNewerPublished(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)
	snapPath := filepath.Join(t.TempDir(), DiskSnapshotFile)

	idx := New(Config{
		RepoRoot:     repo,
		Env:          env,
		Bus:          &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		SnapshotPath: snapPath,
	})
	defer idx.Close()

	s1, _, err := idx.Get(context.Background())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	wantCut := s1.WithdrawnCut + 7
	s2 := cloneSnapshotWithWithdrawn(s1, s1.Withdrawn, wantCut)
	idx.snapPtr.Store(s2)

	// Calling persistSnapshot with stale s1 must persist the newer published s2.
	idx.persistSnapshot(s1)
	if got := idx.Stats().DiskWrites; got != 1 {
		t.Fatalf("DiskWrites = %d, want 1", got)
	}
	loaded, disc, err := LoadDiskSnapshot(snapPath, repo)
	if err != nil || disc || loaded == nil {
		t.Fatalf("LoadDiskSnapshot = (%v, %v, %v)", loaded, disc, err)
	}
	if loaded.WithdrawnCut != wantCut {
		t.Fatalf("persisted WithdrawnCut = %d, want %d (newer s2)", loaded.WithdrawnCut, wantCut)
	}

	// Repeating persistSnapshot(s1) while s2 is still current must deduplicate and not rewrite.
	idx.persistSnapshot(s1)
	if got := idx.Stats().DiskWrites; got != 1 {
		t.Fatalf("DiskWrites after duplicate persistSnapshot = %d, want 1", got)
	}
}
