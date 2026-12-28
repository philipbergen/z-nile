package talk

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var reSafeWindowPath = regexp.MustCompile(`^[A-Za-z0-9/._-]+$`)

// SafePath verifies that p is an absolute, clean path containing only safe shell characters and no '..' segments.
func SafePath(p string) error {
	if p == "" {
		return fmt.Errorf("path is empty")
	}
	if !filepath.IsAbs(p) {
		return fmt.Errorf("path %q must be absolute", p)
	}
	if filepath.Clean(p) != p {
		return fmt.Errorf("path %q must be clean (no redundant slashes or '.' / '..')", p)
	}
	if strings.Contains(p, "..") {
		return fmt.Errorf("path %q must not contain '..'", p)
	}
	if !reSafeWindowPath.MatchString(p) {
		return fmt.Errorf("path %q contains disallowed characters (expected [A-Za-z0-9/._-])", p)
	}
	return nil
}

// BuildCommandScript returns the POSIX self-deleting macOS .command launcher script with zero note or ticket prose.
func BuildCommandScript(repoRoot string, a Address, noteFile, cliFlag string) (string, error) {
	if err := SafePath(repoRoot); err != nil {
		return "", fmt.Errorf("invalid repo root: %w", err)
	}
	addr := FormatAddress(a)
	if _, err := ParseAddress(addr); err != nil {
		return "", err
	}
	parts := []string{"exec", "./zn", "talk", addr}
	if cliFlag != "" {
		if !isSupportedCLI(cliFlag) {
			return "", fmt.Errorf("unsupported --cli %q: supported CLIs are %s", cliFlag, strings.Join(SupportedCLIs, ", "))
		}
		parts = append(parts, "--cli", cliFlag)
	}
	if noteFile != "" {
		if err := SafePath(noteFile); err != nil {
			return "", fmt.Errorf("invalid note file path: %w", err)
		}
		parts = append(parts, "--note-file", "'"+noteFile+"'")
	}
	return fmt.Sprintf("#!/bin/sh\nrm -f -- \"$0\"\ncd '%s' && %s\n", repoRoot, strings.Join(parts, " ")), nil
}

// MacOpenArgv returns the fixed `open -a <Terminal|iTerm> <scriptPath>` argv slice for macOS.
func MacOpenArgv(terminal, scriptPath string) ([]string, error) {
	if terminal != "Terminal" && terminal != "iTerm" {
		return nil, fmt.Errorf("unsupported terminal %q: allowed terminals are Terminal, iTerm", terminal)
	}
	if err := SafePath(scriptPath); err != nil {
		return nil, fmt.Errorf("invalid script path: %w", err)
	}
	return []string{"open", "-a", terminal, scriptPath}, nil
}

// LinuxTerminalArgv selects the first available fixed Linux terminal emulator and returns its shell-free argv slice.
func LinuxTerminalArgv(lookPath func(string) (string, error), znBin, repoRoot string, a Address, noteFile, cliFlag string) ([]string, error) {
	if err := SafePath(znBin); err != nil {
		return nil, fmt.Errorf("invalid zn binary path: %w", err)
	}
	if err := SafePath(repoRoot); err != nil {
		return nil, fmt.Errorf("invalid repo root: %w", err)
	}
	addr := FormatAddress(a)
	if _, err := ParseAddress(addr); err != nil {
		return nil, err
	}
	base := []string{znBin, "talk", addr}
	if cliFlag != "" {
		if !isSupportedCLI(cliFlag) {
			return nil, fmt.Errorf("unsupported --cli %q: supported CLIs are %s", cliFlag, strings.Join(SupportedCLIs, ", "))
		}
		base = append(base, "--cli", cliFlag)
	}
	if noteFile != "" {
		if err := SafePath(noteFile); err != nil {
			return nil, fmt.Errorf("invalid note file path: %w", err)
		}
		base = append(base, "--note-file", noteFile)
	}
	candidates := []struct {
		bin    string
		prefix []string
	}{
		{"x-terminal-emulator", []string{"-e"}},
		{"gnome-terminal", []string{"--"}},
		{"konsole", []string{"-e"}},
	}
	for _, c := range candidates {
		if p, err := lookPath(c.bin); err == nil && p != "" {
			argv := make([]string, 0, 1+len(c.prefix)+len(base))
			argv = append(argv, p)
			argv = append(argv, c.prefix...)
			argv = append(argv, base...)
			return argv, nil
		}
	}
	return nil, fmt.Errorf("no supported Linux terminal emulator found (tried x-terminal-emulator, gnome-terminal, konsole)")
}

func isSupportedCLI(cli string) bool {
	for _, c := range SupportedCLIs {
		if c == cli {
			return true
		}
	}
	return false
}
