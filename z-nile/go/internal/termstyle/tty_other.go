//go:build !darwin && !freebsd && !netbsd && !openbsd && !linux

package termstyle

func isTerminalFD(_ int) bool { return false }

func terminalWidthFD(_ int) int { return 0 }
