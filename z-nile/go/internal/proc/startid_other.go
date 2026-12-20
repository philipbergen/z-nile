//go:build !darwin && !linux

package proc

import "errors"

// StartID is unsupported on this platform and fails closed (never returns ErrNoSuchProcess).
func StartID(pid int) (string, error) {
	return "", errors.New("startid: unsupported platform")
}
