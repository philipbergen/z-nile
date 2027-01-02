package proofcache

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"syscall"
	"time"

	"znile/internal/proc"
)

// MaxLeaseBytes caps in-flight lease file size at 4 KiB.
const MaxLeaseBytes = 4096

// DefaultLeasePollInterval is the default sub-second liveness polling interval for waiting callers.
const DefaultLeasePollInterval = 100 * time.Millisecond

// DefaultLeaseWaitTimeout is the default maximum duration a waiter blocks on an in-flight lease.
const DefaultLeaseWaitTimeout = 10 * time.Minute

// ErrLeaseTimeout is returned when AcquireOrWait exceeds its wait timeout while a live owner holds the lease.
var ErrLeaseTimeout = errors.New("proofcache: timed out waiting for in-flight proof lease")

var hex32Re = regexp.MustCompile(`^[0-9a-f]{32}$`)

// LeaseRecord is the JSON payload stored in <dir>/<key>.running.lock while a proof run is in flight.
type LeaseRecord struct {
	Version int    `json:"version"`
	Key     string `json:"key"`
	Kind    Kind   `json:"kind"`
	PID     int    `json:"pid"`
	StartID string `json:"startId"`
	Token   string `json:"token"`
}

// LeaseOptions configures polling, timeouts, liveness probing, and wait callbacks for AcquireOrWait.
type LeaseOptions struct {
	Timeout      time.Duration
	PollInterval time.Duration
	StartIDFunc  func(pid int) (string, error)
	OwnerPID     int
	OwnerStartID string
	OnWait       func(owner LeaseRecord)
}

// Lease represents an acquired in-flight proof lease owned by the caller.
type Lease struct {
	dir      string
	path     string
	record   LeaseRecord
	mu       sync.Mutex
	released bool
}

// AcquireResult is returned by AcquireOrWait with either a passing receipt hit or an acquired lease.
type AcquireResult struct {
	Hit     bool
	Receipt Receipt
	Lease   *Lease
}

// Record returns a copy of the lease's recorded metadata.
func (l *Lease) Record() LeaseRecord {
	if l == nil {
		return LeaseRecord{}
	}
	return l.record
}

// Release idempotently removes the lease file if and only if it still carries this lease's token.
func (l *Lease) Release() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.released {
		return nil
	}
	l.released = true

	raw, err := readRegularNoFollow(l.path, MaxLeaseBytes)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("proofcache: release lease %s: %w", l.path, err)
	}
	got, ok := ValidateLease(raw, l.record.Key, l.record.Kind)
	if !ok || got.Token != l.record.Token {
		return nil
	}
	if err := os.Remove(l.path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("proofcache: remove lease %s: %w", l.path, err)
	}
	return nil
}

// LeasePath returns the path to the in-flight running lease file for key under dir.
func LeasePath(dir, key string) string {
	return filepath.Join(dir, key+".running.lock")
}

// TakeoverLockPath returns the path to the flock file that serializes stale-lease takeover under dir.
func TakeoverLockPath(dir string) string {
	return filepath.Join(dir, ".takeover.lock")
}

func isValidKind(kind Kind) bool {
	switch kind {
	case KindGateAffected, KindItemCheck, KindFinish, KindPromoteCheck:
		return true
	default:
		return false
	}
}

// FormatLease validates rec and encodes it as a compact JSON lease payload.
func FormatLease(rec LeaseRecord) ([]byte, error) {
	if rec.Version != Version {
		return nil, fmt.Errorf("proofcache: invalid lease version %d (want %d)", rec.Version, Version)
	}
	if !hex64Re.MatchString(rec.Key) {
		return nil, fmt.Errorf("proofcache: invalid lease key %q", rec.Key)
	}
	if !isValidKind(rec.Kind) {
		return nil, fmt.Errorf("proofcache: invalid lease kind %q", rec.Kind)
	}
	if rec.PID <= 0 {
		return nil, fmt.Errorf("proofcache: invalid lease pid %d", rec.PID)
	}
	if !hex32Re.MatchString(rec.Token) {
		return nil, fmt.Errorf("proofcache: invalid lease token %q", rec.Token)
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return nil, fmt.Errorf("proofcache: marshal lease: %w", err)
	}
	if len(raw) == 0 || len(raw) > MaxLeaseBytes {
		return nil, fmt.Errorf("proofcache: lease payload size %d exceeds limit %d", len(raw), MaxLeaseBytes)
	}
	return raw, nil
}

// ValidateLease decodes and validates raw JSON bytes against expectedKey and expectedKind.
func ValidateLease(raw []byte, expectedKey string, expectedKind Kind) (LeaseRecord, bool) {
	if !hex64Re.MatchString(expectedKey) || !isValidKind(expectedKind) || len(raw) == 0 || len(raw) > MaxLeaseBytes {
		return LeaseRecord{}, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var rec LeaseRecord
	if err := dec.Decode(&rec); err != nil {
		return LeaseRecord{}, false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return LeaseRecord{}, false
	}
	if rec.Version != Version ||
		rec.Key != expectedKey ||
		rec.Kind != expectedKind ||
		rec.PID <= 0 ||
		!hex32Re.MatchString(rec.Token) {
		return LeaseRecord{}, false
	}
	return rec, true
}

// EvaluateLiveness reports whether a lease owner is still alive based on its recorded PID and kernel start id.
func EvaluateLiveness(recordedPID int, recordedStartID string, currentStartID string, probeErr error) bool {
	if recordedPID <= 0 {
		return false
	}
	if errors.Is(probeErr, proc.ErrNoSuchProcess) {
		return false
	}
	if probeErr != nil {
		return true
	}
	if recordedStartID == "" || currentStartID == "" {
		return true
	}
	return currentStartID == recordedStartID
}

// AcquireOrWait returns an existing passing receipt, acquires an atomic in-flight lease, or waits for the live owner.
func AcquireOrWait(ctx context.Context, dir, key string, kind Kind, opts LeaseOptions) (AcquireResult, error) {
	if dir == "" {
		return AcquireResult{}, errors.New("proofcache: lease directory is empty")
	}
	if !hex64Re.MatchString(key) {
		return AcquireResult{}, fmt.Errorf("proofcache: invalid key %q", key)
	}
	if !isValidKind(kind) {
		return AcquireResult{}, fmt.Errorf("proofcache: invalid kind %q", kind)
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if rec, ok := ReadReceipt(dir, key, kind); ok {
		return AcquireResult{Hit: true, Receipt: rec}, nil
	}
	if err := ctx.Err(); err != nil {
		return AcquireResult{}, err
	}
	if !ensureSafeDirs(dir) {
		return AcquireResult{}, fmt.Errorf("proofcache: unsafe lease directory %s", dir)
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultLeaseWaitTimeout
	}
	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = DefaultLeasePollInterval
	}
	startIDFunc := opts.StartIDFunc
	if startIDFunc == nil {
		startIDFunc = proc.StartID
	}
	ownerPID := opts.OwnerPID
	if ownerPID <= 0 {
		ownerPID = os.Getpid()
	}
	ownerStartID := opts.OwnerStartID
	if ownerStartID == "" {
		if sid, err := startIDFunc(ownerPID); err == nil {
			ownerStartID = sid
		}
	}

	var rnd [16]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return AcquireResult{}, fmt.Errorf("proofcache: generate lease token: %w", err)
	}
	myRec := LeaseRecord{
		Version: Version,
		Key:     key,
		Kind:    kind,
		PID:     ownerPID,
		StartID: ownerStartID,
		Token:   hex.EncodeToString(rnd[:]),
	}
	myPayload, err := FormatLease(myRec)
	if err != nil {
		return AcquireResult{}, err
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	leasePath := LeasePath(dir, key)
	notifiedWait := false
	lastHolderPID := 0

	for {
		select {
		case <-ctx.Done():
			return AcquireResult{}, ctx.Err()
		case <-timer.C:
			return AcquireResult{}, fmt.Errorf("%w (key=%s, holder_pid=%d)", ErrLeaseTimeout, key[:12], lastHolderPID)
		default:
		}

		if rec, ok := ReadReceipt(dir, key, kind); ok {
			return AcquireResult{Hit: true, Receipt: rec}, nil
		}

		raw, readErr := readRegularNoFollow(leasePath, MaxLeaseBytes)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				linked, linkErr := tryLinkLease(dir, key, leasePath, myPayload)
				if linkErr != nil {
					return AcquireResult{}, linkErr
				}
				if !linked {
					continue
				}
				lease := &Lease{
					dir:    dir,
					path:   leasePath,
					record: myRec,
				}
				if rec, ok := ReadReceipt(dir, key, kind); ok {
					_ = lease.Release()
					return AcquireResult{Hit: true, Receipt: rec}, nil
				}
				return AcquireResult{Lease: lease}, nil
			}
			return AcquireResult{}, fmt.Errorf("proofcache: refusing unsafe lease path %s: %w", leasePath, readErr)
		}

		owner, valid := ValidateLease(raw, key, kind)
		if valid {
			lastHolderPID = owner.PID
			curStart, probeErr := startIDFunc(owner.PID)
			if EvaluateLiveness(owner.PID, owner.StartID, curStart, probeErr) {
				if !notifiedWait && opts.OnWait != nil {
					notifiedWait = true
					opts.OnWait(owner)
				}
				select {
				case <-ctx.Done():
					return AcquireResult{}, ctx.Err()
				case <-timer.C:
					return AcquireResult{}, fmt.Errorf("%w (key=%s, holder_pid=%d)", ErrLeaseTimeout, key[:12], lastHolderPID)
				case <-ticker.C:
				}
				continue
			}
		}

		res, done, takeErr := tryTakeover(dir, key, kind, leasePath, myRec, myPayload, startIDFunc)
		if takeErr != nil {
			return AcquireResult{}, takeErr
		}
		if done {
			return res, nil
		}

		select {
		case <-ctx.Done():
			return AcquireResult{}, ctx.Err()
		case <-timer.C:
			return AcquireResult{}, fmt.Errorf("%w (key=%s, holder_pid=%d)", ErrLeaseTimeout, key[:12], lastHolderPID)
		case <-ticker.C:
		}
	}
}

func readRegularNoFollow(path string, maxBytes int64) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file (%s)", st.Mode())
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func tryLinkLease(dir, key, leasePath string, payload []byte) (bool, error) {
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return false, fmt.Errorf("proofcache: generate lease temp name: %w", err)
	}
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.%d.%s.lease.tmp", key, os.Getpid(), hex.EncodeToString(rnd[:])))
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return false, fmt.Errorf("proofcache: create lease temp %s: %w", tmp, err)
	}
	_, wErr := f.Write(payload)
	cErr := f.Close()
	if wErr != nil || cErr != nil {
		_ = os.Remove(tmp)
		if wErr != nil {
			return false, fmt.Errorf("proofcache: write lease temp %s: %w", tmp, wErr)
		}
		return false, fmt.Errorf("proofcache: close lease temp %s: %w", tmp, cErr)
	}
	err = os.Link(tmp, leasePath)
	_ = os.Remove(tmp)
	if err == nil {
		return true, nil
	}
	if os.IsExist(err) {
		return false, nil
	}
	return false, fmt.Errorf("proofcache: link lease %s: %w", leasePath, err)
}

func tryTakeover(
	dir, key string,
	kind Kind,
	leasePath string,
	myRec LeaseRecord,
	myPayload []byte,
	startIDFunc func(pid int) (string, error),
) (AcquireResult, bool, error) {
	lockPath := TakeoverLockPath(dir)
	f, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return AcquireResult{}, false, fmt.Errorf("proofcache: open takeover lock %s: %w", lockPath, err)
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return AcquireResult{}, false, fmt.Errorf("proofcache: unsafe takeover lock %s", lockPath)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return AcquireResult{}, false, nil
		}
		return AcquireResult{}, false, fmt.Errorf("proofcache: flock %s: %w", lockPath, err)
	}
	defer func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}()

	if rec, ok := ReadReceipt(dir, key, kind); ok {
		return AcquireResult{Hit: true, Receipt: rec}, true, nil
	}

	raw, readErr := readRegularNoFollow(leasePath, MaxLeaseBytes)
	if readErr != nil {
		if !os.IsNotExist(readErr) {
			return AcquireResult{}, false, fmt.Errorf("proofcache: refusing unsafe lease path %s: %w", leasePath, readErr)
		}
	} else {
		if owner, valid := ValidateLease(raw, key, kind); valid {
			curStart, probeErr := startIDFunc(owner.PID)
			if EvaluateLiveness(owner.PID, owner.StartID, curStart, probeErr) {
				return AcquireResult{}, false, nil
			}
		}
		if rmErr := os.Remove(leasePath); rmErr != nil && !os.IsNotExist(rmErr) {
			return AcquireResult{}, false, fmt.Errorf("proofcache: remove stale lease %s: %w", leasePath, rmErr)
		}
	}

	linked, linkErr := tryLinkLease(dir, key, leasePath, myPayload)
	if linkErr != nil {
		return AcquireResult{}, false, linkErr
	}
	if !linked {
		return AcquireResult{}, false, nil
	}
	lease := &Lease{
		dir:    dir,
		path:   leasePath,
		record: myRec,
	}
	if rec, ok := ReadReceipt(dir, key, kind); ok {
		_ = lease.Release()
		return AcquireResult{Hit: true, Receipt: rec}, true, nil
	}
	return AcquireResult{Lease: lease}, true, nil
}
