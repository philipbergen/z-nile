// Package scratch provides symlink-safe Spotlight and Time Machine exclusion stamping for worktree and cache folders.
package scratch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"znile/internal/fsx"
)

const (
	// BackupExcludeAttr is the macOS extended attribute excluding a folder from Time Machine backups.
	BackupExcludeAttr = "com.apple.metadata:com_apple_backup_excludeItem"
	// BackupExcludeHex is the binary plist encoding of "com.apple.backupd" stored in BackupExcludeAttr.
	BackupExcludeHex = "62706c69737430305f1011636f6d2e6170706c652e6261636b75706408000000000000010100000000000000010000000000000000000000000000001c"

	xattrTimeout = 10 * time.Second
)

// StampNoIndex stamps dir with .metadata_never_index and the macOS backup-exclusion xattr without following symlinks.
func StampNoIndex(dir string) error {
	if dir == "" {
		return errors.New("stampNoIndex: empty directory path")
	}
	clean := dir
	if clean != "/" {
		clean = strings.TrimRight(clean, "/")
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return fmt.Errorf("stampNoIndex: lstat %s: %w", clean, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("stampNoIndex: %s is not a plain directory (symlink or non-directory); refusing", clean)
	}

	marker := filepath.Join(clean, ".metadata_never_index")
	mi, merr := os.Lstat(marker)
	needWrite := false
	if merr != nil {
		if errors.Is(merr, os.ErrNotExist) {
			needWrite = true
		} else {
			return fmt.Errorf("stampNoIndex: lstat %s: %w", marker, merr)
		}
	} else if mi.Mode()&os.ModeSymlink != 0 {
		needWrite = true
	} else if mi.IsDir() {
		return fmt.Errorf("stampNoIndex: %s is a directory; refusing", marker)
	} else if !mi.Mode().IsRegular() {
		needWrite = true
	}
	if needWrite {
		if err := fsx.ReplaceFile(marker, nil, 0o644); err != nil {
			return fmt.Errorf("stampNoIndex: %w", err)
		}
	}

	if runtime.GOOS != "darwin" {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), xattrTimeout)
	defer cancel()
	if err := exec.CommandContext(ctx, "xattr", "-s", "-p", BackupExcludeAttr, clean).Run(); err == nil {
		return nil
	}
	cmd := exec.CommandContext(ctx, "xattr", "-s", "-wx", BackupExcludeAttr, BackupExcludeHex, clean)
	out, xerr := cmd.CombinedOutput()
	if xerr != nil {
		msg := strings.TrimSpace(string(out))
		lower := strings.ToLower(msg)
		if strings.Contains(lower, "operation not supported") || strings.Contains(lower, "not supported") {
			return nil
		}
		if msg != "" {
			return fmt.Errorf("stampNoIndex: xattr %s: %s", clean, msg)
		}
		return fmt.Errorf("stampNoIndex: xattr %s: %w", clean, xerr)
	}
	return nil
}
