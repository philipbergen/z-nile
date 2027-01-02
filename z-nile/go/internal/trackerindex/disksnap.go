package trackerindex

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// DiskSnapshotFile is the versioned warm disk snapshot filename stored inside <liveDir>.
const DiskSnapshotFile = "trackerindex-snapshot.v1.bin"

// DiskSnapshotSchemaVersion is the current binary envelope and gob payload schema version.
const DiskSnapshotSchemaVersion uint32 = 1

// MaxDiskSnapshotBytes caps the maximum encoded warm disk snapshot file size (64 MiB).
const MaxDiskSnapshotBytes int64 = 64 << 20

const diskSnapshotHeaderSize = 56

var diskSnapshotMagic = [8]byte{'Z', 'N', 'S', 'N', 'A', 'P', 0x00, 0x01}

type diskSnapshotPayload struct {
	SchemaVersion uint32
	RepoRoot      string
	Snapshot      *Snapshot
}

func normalizeRepoRoot(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

// EncodeDiskSnapshot encodes snap into the versioned, SHA-256-checked binary envelope without performing any I/O.
func EncodeDiskSnapshot(repoRoot string, snap *Snapshot) ([]byte, error) {
	if snap == nil {
		return nil, errors.New("encode disk snapshot: nil snapshot")
	}
	var payloadBuf bytes.Buffer
	enc := gob.NewEncoder(&payloadBuf)
	if err := enc.Encode(diskSnapshotPayload{
		SchemaVersion: DiskSnapshotSchemaVersion,
		RepoRoot:      normalizeRepoRoot(repoRoot),
		Snapshot:      snap,
	}); err != nil {
		return nil, fmt.Errorf("encode disk snapshot gob: %w", err)
	}
	payload := payloadBuf.Bytes()
	totalLen := int64(diskSnapshotHeaderSize) + int64(len(payload))
	if totalLen > MaxDiskSnapshotBytes {
		return nil, fmt.Errorf("encode disk snapshot: size %d exceeds max %d bytes", totalLen, MaxDiskSnapshotBytes)
	}
	raw := make([]byte, totalLen)
	copy(raw[0:8], diskSnapshotMagic[:])
	binary.BigEndian.PutUint32(raw[8:12], DiskSnapshotSchemaVersion)
	binary.BigEndian.PutUint32(raw[12:16], 0)
	binary.BigEndian.PutUint64(raw[16:24], uint64(len(payload)))
	sum := sha256.Sum256(payload)
	copy(raw[24:56], sum[:])
	copy(raw[diskSnapshotHeaderSize:], payload)
	return raw, nil
}

// DecodeDiskSnapshot validates and decodes raw into a Snapshot, failing closed on any header, checksum, schema, or repo-root mismatch.
func DecodeDiskSnapshot(raw []byte, expectedRepoRoot string) (*Snapshot, error) {
	if len(raw) < diskSnapshotHeaderSize {
		return nil, fmt.Errorf("decode disk snapshot: truncated header (%d bytes < %d)", len(raw), diskSnapshotHeaderSize)
	}
	if int64(len(raw)) > MaxDiskSnapshotBytes {
		return nil, fmt.Errorf("decode disk snapshot: size %d exceeds max %d bytes", len(raw), MaxDiskSnapshotBytes)
	}
	if !bytes.Equal(raw[0:8], diskSnapshotMagic[:]) {
		return nil, errors.New("decode disk snapshot: invalid magic")
	}
	schemaVer := binary.BigEndian.Uint32(raw[8:12])
	if schemaVer != DiskSnapshotSchemaVersion {
		return nil, fmt.Errorf("decode disk snapshot: schema version %d != expected %d", schemaVer, DiskSnapshotSchemaVersion)
	}
	flags := binary.BigEndian.Uint32(raw[12:16])
	if flags != 0 {
		return nil, fmt.Errorf("decode disk snapshot: unsupported flags %#x", flags)
	}
	payloadLen := binary.BigEndian.Uint64(raw[16:24])
	payload := raw[diskSnapshotHeaderSize:]
	if payloadLen != uint64(len(payload)) {
		return nil, fmt.Errorf("decode disk snapshot: payload length %d != actual %d", payloadLen, len(payload))
	}
	sum := sha256.Sum256(payload)
	if !bytes.Equal(sum[:], raw[24:56]) {
		return nil, errors.New("decode disk snapshot: payload SHA-256 checksum mismatch")
	}
	var doc diskSnapshotPayload
	if err := gob.NewDecoder(bytes.NewReader(payload)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode disk snapshot gob: %w", err)
	}
	if doc.SchemaVersion != DiskSnapshotSchemaVersion {
		return nil, fmt.Errorf("decode disk snapshot: inner schema version %d != expected %d", doc.SchemaVersion, DiskSnapshotSchemaVersion)
	}
	if doc.Snapshot == nil || doc.Snapshot.Items == nil || doc.Snapshot.Key.MainCommitSHA == "" {
		return nil, errors.New("decode disk snapshot: incomplete snapshot payload")
	}
	if expectedRepoRoot != "" && normalizeRepoRoot(doc.RepoRoot) != normalizeRepoRoot(expectedRepoRoot) {
		return nil, fmt.Errorf("decode disk snapshot: repo root %q != expected %q", doc.RepoRoot, normalizeRepoRoot(expectedRepoRoot))
	}
	return doc.Snapshot, nil
}

// LoadDiskSnapshot reads and validates a warm disk snapshot without following symlinks, discarding corrupt, truncated, mismatched, or symlinked entries.
func LoadDiskSnapshot(path, expectedRepoRoot string) (snap *Snapshot, discarded bool, err error) {
	if strings.TrimSpace(path) == "" {
		return nil, false, nil
	}
	dir := filepath.Dir(path)
	dirSt, err := os.Lstat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("disk snapshot %s: parent dir lstat: %w", path, err)
	}
	if dirSt.Mode()&os.ModeSymlink != 0 || !dirSt.IsDir() {
		return nil, false, fmt.Errorf("disk snapshot %s: parent %s must be an existing non-symlink directory", path, dir)
	}
	st, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("disk snapshot %s: lstat: %w", path, err)
	}
	if st.Mode()&os.ModeSymlink != 0 {
		_ = os.Remove(path)
		return nil, true, fmt.Errorf("disk snapshot %s: symlink refused and discarded", path)
	}
	if !st.Mode().IsRegular() {
		return nil, false, fmt.Errorf("disk snapshot %s: non-regular file refused (%s)", path, st.Mode())
	}
	if st.Size() <= 0 || st.Size() > MaxDiskSnapshotBytes {
		_ = os.Remove(path)
		return nil, true, fmt.Errorf("disk snapshot %s: size %d out of bounds (1..%d), discarded", path, st.Size(), MaxDiskSnapshotBytes)
	}

	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			_ = os.Remove(path)
			return nil, true, fmt.Errorf("disk snapshot %s: symlink refused (ELOOP) and discarded", path)
		}
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("disk snapshot %s: open: %w", path, err)
	}

	fst, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, false, fmt.Errorf("disk snapshot %s: fstat: %w", path, err)
	}
	if !fst.Mode().IsRegular() {
		_ = f.Close()
		return nil, false, fmt.Errorf("disk snapshot %s: non-regular file refused on fstat (%s)", path, fst.Mode())
	}
	if fst.Size() <= 0 || fst.Size() > MaxDiskSnapshotBytes {
		_ = f.Close()
		_ = os.Remove(path)
		return nil, true, fmt.Errorf("disk snapshot %s: size %d out of bounds (1..%d), discarded", path, fst.Size(), MaxDiskSnapshotBytes)
	}

	raw, err := io.ReadAll(io.LimitReader(f, MaxDiskSnapshotBytes+1))
	_ = f.Close()
	if err != nil {
		_ = os.Remove(path)
		return nil, true, fmt.Errorf("disk snapshot %s: read failed (%w), discarded", path, err)
	}
	if int64(len(raw)) > MaxDiskSnapshotBytes {
		_ = os.Remove(path)
		return nil, true, fmt.Errorf("disk snapshot %s: size exceeds %d bytes, discarded", path, MaxDiskSnapshotBytes)
	}

	decoded, err := DecodeDiskSnapshot(raw, expectedRepoRoot)
	if err != nil {
		_ = os.Remove(path)
		return nil, true, fmt.Errorf("disk snapshot %s: %w (discarded)", path, err)
	}
	return decoded, false, nil
}

// WriteDiskSnapshot atomically writes snap to path via a 0600 temp file, fsync, and rename inside filepath.Dir(path), refusing symlinks and directories.
func WriteDiskSnapshot(path, repoRoot string, snap *Snapshot) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("write disk snapshot: empty path")
	}
	base := filepath.Base(path)
	if base == "" || base == "." || base == ".." || base == string(os.PathSeparator) {
		return fmt.Errorf("write disk snapshot %s: invalid filename %q", path, base)
	}
	dir := filepath.Dir(path)
	dirSt, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("write disk snapshot %s: parent dir lstat: %w", path, err)
	}
	if dirSt.Mode()&os.ModeSymlink != 0 || !dirSt.IsDir() {
		return fmt.Errorf("write disk snapshot %s: parent %s must be an existing non-symlink directory", path, dir)
	}
	if st, err := os.Lstat(path); err == nil {
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("write disk snapshot %s: existing symlink refused", path)
		}
		if st.IsDir() || !st.Mode().IsRegular() {
			return fmt.Errorf("write disk snapshot %s: existing non-regular entry refused (%s)", path, st.Mode())
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("write disk snapshot %s: lstat target: %w", path, err)
	}

	raw, err := EncodeDiskSnapshot(repoRoot, snap)
	if err != nil {
		return fmt.Errorf("write disk snapshot %s: %w", path, err)
	}

	var randBytes [8]byte
	if _, err := rand.Read(randBytes[:]); err != nil {
		return fmt.Errorf("write disk snapshot %s: rand: %w", path, err)
	}
	tmpPath := filepath.Join(dir, fmt.Sprintf(".%s.zn-tmp.%d.%s", base, os.Getpid(), hex.EncodeToString(randBytes[:])))
	f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return fmt.Errorf("write disk snapshot %s: create temp: %w", path, err)
	}
	cleanupTmp := func() {
		_ = os.Remove(tmpPath)
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		cleanupTmp()
		return fmt.Errorf("write disk snapshot %s: write temp: %w", path, err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanupTmp()
		return fmt.Errorf("write disk snapshot %s: fsync temp: %w", path, err)
	}
	if err := f.Close(); err != nil {
		cleanupTmp()
		return fmt.Errorf("write disk snapshot %s: close temp: %w", path, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		cleanupTmp()
		return fmt.Errorf("write disk snapshot %s: rename temp: %w", path, err)
	}
	return nil
}
