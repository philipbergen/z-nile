package proc

import (
	"errors"
	"fmt"
	"syscall"
	"time"
)

// SignalFunc delivers sig to target (positive PID or negative PGID), matching syscall.Kill.
type SignalFunc func(target int, sig syscall.Signal) error

// ErrInvalidTarget reports a signal or process-group target outside the allowed range.
var ErrInvalidTarget = errors.New("proc: signal target must be > 1")

// SignalPID sends sig to pid using syscall.Kill, refusing any pid <= 1.
func SignalPID(pid int, sig syscall.Signal) error {
	return SignalPIDWith(nil, pid, sig)
}

// SignalPIDWith sends sig to pid through fn (defaulting to syscall.Kill when nil), refusing any pid <= 1 before calling fn.
func SignalPIDWith(fn SignalFunc, pid int, sig syscall.Signal) error {
	if pid <= 1 {
		return fmt.Errorf("%w: pid %d", ErrInvalidTarget, pid)
	}
	if fn == nil {
		fn = syscall.Kill
	}
	return fn(pid, sig)
}

// SignalGroup sends sig to process group pgid (-pgid) using syscall.Kill, refusing any pgid <= 1.
func SignalGroup(pgid int, sig syscall.Signal) error {
	return SignalGroupWith(nil, pgid, sig)
}

// SignalGroupWith sends sig to process group pgid (-pgid) through fn (defaulting to syscall.Kill when nil), refusing any pgid <= 1 before calling fn.
func SignalGroupWith(fn SignalFunc, pgid int, sig syscall.Signal) error {
	if pgid <= 1 {
		return fmt.Errorf("%w: pgid %d", ErrInvalidTarget, pgid)
	}
	if fn == nil {
		fn = syscall.Kill
	}
	return fn(-pgid, sig)
}

// KillGroup sends SIGTERM to process group pgid, waits up to grace for ESRCH, then sends SIGKILL, refusing any pgid <= 1.
func KillGroup(pgid int, grace time.Duration) error {
	return KillGroupWith(nil, pgid, grace)
}

// KillGroupWith sends SIGTERM then SIGKILL after grace to process group pgid through fn, refusing any pgid <= 1 before calling fn.
func KillGroupWith(fn SignalFunc, pgid int, grace time.Duration) error {
	if pgid <= 1 {
		return fmt.Errorf("%w: pgid %d", ErrInvalidTarget, pgid)
	}
	if fn == nil {
		fn = syscall.Kill
	}
	if grace <= 0 {
		grace = DefaultGrace
	}
	if err := fn(-pgid, syscall.SIGTERM); errors.Is(err, syscall.ESRCH) {
		return nil
	}
	deadline := time.Now().Add(grace)
	for {
		if err := fn(-pgid, 0); errors.Is(err, syscall.ESRCH) {
			return nil
		}
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		sleep := 25 * time.Millisecond
		if left < sleep {
			sleep = left
		}
		time.Sleep(sleep)
	}
	err := fn(-pgid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// ProbePID probes whether pid exists using signal 0, refusing any pid <= 0.
func ProbePID(pid int) error {
	return ProbePIDWith(nil, pid)
}

// ProbePIDWith probes whether pid exists via fn using signal 0, refusing any pid <= 0 before calling fn.
func ProbePIDWith(fn SignalFunc, pid int) error {
	if pid <= 0 {
		return fmt.Errorf("%w: probe pid %d must be > 0", ErrInvalidTarget, pid)
	}
	if fn == nil {
		fn = syscall.Kill
	}
	return fn(pid, 0)
}

// ProbeGroup probes whether process group pgid (-pgid) exists using signal 0, refusing any pgid <= 1.
func ProbeGroup(pgid int) error {
	return ProbeGroupWith(nil, pgid)
}

// ProbeGroupWith probes whether process group pgid (-pgid) exists via fn using signal 0, refusing any pgid <= 1 before calling fn.
func ProbeGroupWith(fn SignalFunc, pgid int) error {
	if pgid <= 1 {
		return fmt.Errorf("%w: probe pgid %d", ErrInvalidTarget, pgid)
	}
	if fn == nil {
		fn = syscall.Kill
	}
	return fn(-pgid, 0)
}

// StopOwnGroup sends SIGSTOP to the caller's own process group (target 0), the sole intentional group-0 stop.
func StopOwnGroup() error {
	return StopOwnGroupWith(nil)
}

// StopOwnGroupWith sends SIGSTOP to target 0 through fn (defaulting to syscall.Kill when nil).
func StopOwnGroupWith(fn SignalFunc) error {
	if fn == nil {
		fn = syscall.Kill
	}
	return fn(0, syscall.SIGSTOP)
}

// BoundedLifelineScript returns the guarded shell lifeline script that validates $1 > 1 before sending TERM then KILL to -$1.
func BoundedLifelineScript() string {
	return `case "$1" in ''|*[!0-9]*) exit 2;; esac; [ "$1" -gt 1 ] || exit 2; trap '' INT TERM HUP; read -r _ <&3 || true; kill -TERM -"$1" 2>/dev/null; sleep "$2"; kill -KILL -"$1" 2>/dev/null`
}

// EngineLifelineScript returns the guarded shell lifeline script for cmd/zn that kills its own leader group -$$ (never 0) after checking $$ > 1.
func EngineLifelineScript(noTerminal bool) string {
	body := `pg=$$
case "$pg" in ''|*[!0-9]*) exit 2;; esac
[ "$pg" -gt 1 ] || exit 2
{ read -r _ <&3; kill -KILL -"$pg"; } </dev/null >/dev/null 2>&1 &
w=$!
exec 3<&-
"$@"
s=$?
kill "$w" 2>/dev/null
exit "$s"`
	if noTerminal {
		return "trap '' TTIN TTOU\n" + body
	}
	return body
}

// ChildLifelineScript returns the guarded shell lifeline script for lunepin that kills its own leader group -$$ (never 0) after checking $$ > 1.
func ChildLifelineScript() string {
	return `pg=$$
case "$pg" in ''|*[!0-9]*) exit 2;; esac
[ "$pg" -gt 1 ] || exit 2
exec 3<&0
"$@" </dev/null 3<&- &
c=$!
{ read -r _ <&3; kill -KILL -"$pg"; } &
w=$!
wait "$c"
s=$?
kill "$w" 2>/dev/null
exit "$s"`
}
