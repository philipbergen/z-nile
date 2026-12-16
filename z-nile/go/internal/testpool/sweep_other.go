//go:build !darwin

package testpool

import "errors"

func listUIDPIDs() ([]int, error) {
	return nil, errors.New("testpool: KERN_PROC_UID sweep is supported on macOS only")
}

// ClientOuterConfined reports false on non-macOS hosts.
func ClientOuterConfined() bool {
	return false
}

// ProbeSandboxExec reports false on non-macOS hosts.
func ProbeSandboxExec() bool {
	return false
}

func reapChildren() {}
