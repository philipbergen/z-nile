package scratch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	diskutilTimeout  = 10 * time.Second
	lowSpaceMinBytes = uint64(1 << 30) // 1 GiB
	lowSpaceMinPct   = 10.0
)

var (
	quotaRe          = regexp.MustCompile(`^[1-9][0-9]*[gGmMtT]$`)
	apfsQuotaBytesRe = regexp.MustCompile(`(?i)Capacity Quota:\s*([0-9]+)\s*B\b`)
)

// ProbeFuncs injects OS and diskutil probes for volume verification.
type ProbeFuncs struct {
	GOOS             string
	Statfs           func(path string) (totalBytes, availBytes uint64, err error)
	DiskutilInfo     func(target string) (string, error)
	DiskutilAPFSList func(container string) (string, error)
}

// InitOptions configures InitScratch.
type InitOptions struct {
	Path           string
	Quota          string
	ProtectedRoots []string
	EnvLookup      func(string) (string, bool)
	Probe          ProbeFuncs
}

// VolumeStatus summarizes macOS APFS scratch volume verification, unprivileged actions taken, and any required privileged commands.
type VolumeStatus struct {
	Platform           string
	Path               string
	Quota              string
	ConfigPath         string
	ConfiguredDir      string
	EnvOverride        string
	Container          string
	Exists             bool
	IsAPFS             bool
	HasNoLog           bool
	HasNoIndex         bool
	TmpWritable        bool
	GoBuildWritable    bool
	TotalBytes         uint64
	AvailBytes         uint64
	QuotaBytes         uint64
	FreePercent        float64
	LowSpaceWarning    string
	Ready              bool
	PrivilegedCommands []string
	ActionsTaken       []string
	Warnings           []string
}

// ValidateQuota checks that quota matches ^[1-9][0-9]*[gGmMtT]$.
func ValidateQuota(quota string) error {
	if !quotaRe.MatchString(quota) {
		return fmt.Errorf("invalid scratch quota %q: expected positive integer with g, m, or t suffix (e.g. 20g)", quota)
	}
	return nil
}

// ParseDiskutilContainer extracts the boot APFS container identifier (e.g. "disk3") from `diskutil info /`.
func ParseDiskutilContainer(infoOut string) string {
	for _, raw := range strings.Split(infoOut, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "APFS Container:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "APFS Container:"))
		}
	}
	return ""
}

// ParseDiskutilVolumeInfo extracts APFS status, mount point, and device ID from `diskutil info <path>`.
func ParseDiskutilVolumeInfo(infoOut string) (isAPFS bool, mountPoint, deviceID string) {
	for _, raw := range strings.Split(infoOut, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "File System Personality:"):
			v := strings.TrimSpace(strings.TrimPrefix(line, "File System Personality:"))
			if strings.Contains(strings.ToLower(v), "apfs") {
				isAPFS = true
			}
		case strings.HasPrefix(line, "Type (Bundle):"):
			v := strings.TrimSpace(strings.TrimPrefix(line, "Type (Bundle):"))
			if strings.EqualFold(v, "apfs") {
				isAPFS = true
			}
		case strings.HasPrefix(line, "Mount Point:"):
			mountPoint = strings.TrimSpace(strings.TrimPrefix(line, "Mount Point:"))
		case strings.HasPrefix(line, "Device Identifier:"):
			deviceID = strings.TrimSpace(strings.TrimPrefix(line, "Device Identifier:"))
		}
	}
	return isAPFS, mountPoint, deviceID
}

// ParseAPFSQuotaBytes extracts Capacity Quota bytes for mountPoint from `diskutil apfs list <container>`.
func ParseAPFSQuotaBytes(apfsListOut, mountPoint string) uint64 {
	target := stripTrailingSlash(mountPoint)
	if target == "" {
		return 0
	}
	var curMount string
	var curQuota uint64
	checkBlock := func() (uint64, bool) {
		if curMount != "" && stripTrailingSlash(curMount) == target && curQuota > 0 {
			return curQuota, true
		}
		return 0, false
	}
	for _, raw := range strings.Split(apfsListOut, "\n") {
		trimmed := strings.TrimSpace(raw)
		if strings.Contains(trimmed, "Volume disk") || strings.HasPrefix(trimmed, "+-> Volume") {
			if q, ok := checkBlock(); ok {
				return q
			}
			curMount = ""
			curQuota = 0
			continue
		}
		if idx := strings.Index(trimmed, "Mount Point:"); idx >= 0 {
			curMount = strings.TrimSpace(trimmed[idx+len("Mount Point:"):])
			continue
		}
		if m := apfsQuotaBytesRe.FindStringSubmatch(trimmed); len(m) == 2 {
			if n, err := strconv.ParseUint(m[1], 10, 64); err == nil {
				curQuota = n
			}
		}
	}
	if q, ok := checkBlock(); ok {
		return q
	}
	return 0
}

// shellQuoteIfNeeded returns s bare when it contains only safe path/token characters,
// and POSIX-single-quotes it otherwise.
func shellQuoteIfNeeded(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '/' || c == '@' || c == ':' || c == '-' || c == '+') {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

// isPermissionErr reports whether err represents a filesystem or xattr permission denial.
func isPermissionErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "permission denied") || strings.Contains(low, "operation not permitted")
}

// PlanPrivilegedCommands returns the exact diskutil/sudo and remount commands needed without executing any of them.
func PlanPrivilegedCommands(st VolumeStatus) []string {
	if st.Platform != "darwin" {
		return nil
	}
	volName := filepath.Base(st.Path)
	if volName == "" || volName == "/" || volName == "." {
		volName = "zn-scratch"
	}
	qPath := shellQuoteIfNeeded(st.Path)
	qFsevents := shellQuoteIfNeeded(st.Path + "/.fseventsd")
	qNoLog := shellQuoteIfNeeded(st.Path + "/.fseventsd/no_log")
	qVol := shellQuoteIfNeeded(volName)
	if !st.Exists {
		container := st.Container
		if container == "" {
			container = "<boot-apfs-container>"
		}
		quota := st.Quota
		if quota == "" {
			quota = DefaultQuota
		}
		return []string{
			fmt.Sprintf("diskutil apfs addVolume %s APFS %s -quota %s", container, qVol, quota),
			fmt.Sprintf("sudo mkdir -p %s && sudo touch %s", qFsevents, qNoLog),
			fmt.Sprintf("diskutil unmount %s && diskutil mount %s", qPath, qVol),
		}
	}
	var cmds []string
	if !st.HasNoIndex || !st.TmpWritable || !st.GoBuildWritable {
		cmds = append(cmds, fmt.Sprintf("sudo chown \"$(id -u):$(id -g)\" %s", qPath))
	}
	if !st.HasNoLog {
		cmds = append(cmds,
			fmt.Sprintf("sudo mkdir -p %s && sudo touch %s", qFsevents, qNoLog),
			fmt.Sprintf("diskutil unmount %s && diskutil mount %s", qPath, qVol),
		)
	}
	return cmds
}

// InitScratch verifies the scratch volume, applies only unprivileged state when safe, and returns VolumeStatus.
func InitScratch(opts InitOptions) (VolumeStatus, error) {
	goos := opts.Probe.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	rawPath := opts.Path
	if rawPath == "" {
		rawPath = DefaultScratchDir
	}
	quota := opts.Quota
	if quota == "" {
		quota = DefaultQuota
	}
	envLookup := opts.EnvLookup
	if envLookup == nil {
		envLookup = os.LookupEnv
	}

	if err := ValidateQuota(quota); err != nil {
		return VolumeStatus{}, err
	}
	if !strings.HasPrefix(rawPath, "/") {
		return VolumeStatus{}, fmt.Errorf("scratch dir must be an absolute path (got %q)", rawPath)
	}
	cleanPath := stripTrailingSlash(rawPath)
	if cleanPath == "/" {
		return VolumeStatus{}, errors.New("scratch dir must not be /")
	}

	st := VolumeStatus{
		Platform:   goos,
		Path:       cleanPath,
		Quota:      quota,
		ConfigPath: ConfigPath(envLookup),
	}
	if envDir, ok := envLookup("ZN_SCRATCH_DIR"); ok && envDir != "" {
		st.EnvOverride = envDir
	}
	if existingCfg, _, err := LoadConfig(envLookup); err != nil {
		return st, err
	} else {
		st.ConfiguredDir = existingCfg.Dir
	}

	if goos != "darwin" {
		st.Ready = true
		return st, nil
	}

	info, lerr := os.Lstat(cleanPath)
	if lerr != nil {
		if !errors.Is(lerr, os.ErrNotExist) {
			return st, fmt.Errorf("lstat %s: %w", cleanPath, lerr)
		}
		st.Exists = false
	} else {
		if info.Mode()&os.ModeSymlink != 0 {
			return st, fmt.Errorf("scratch dir %s must not be a symlink; refusing", cleanPath)
		}
		if !info.IsDir() {
			return st, fmt.Errorf("scratch dir %s must be a directory; refusing", cleanPath)
		}
		st.Exists = true
	}

	diskutilInfo := opts.Probe.DiskutilInfo
	if diskutilInfo == nil {
		diskutilInfo = defaultDiskutilInfo
	}
	diskutilAPFSList := opts.Probe.DiskutilAPFSList
	if diskutilAPFSList == nil {
		diskutilAPFSList = defaultDiskutilAPFSList
	}
	statfsFn := opts.Probe.Statfs
	if statfsFn == nil {
		statfsFn = defaultStatfs
	}

	if rootInfo, err := diskutilInfo("/"); err == nil {
		st.Container = ParseDiskutilContainer(rootInfo)
	}

	if !st.Exists {
		st.PrivilegedCommands = PlanPrivilegedCommands(st)
		st.Ready = false
		return st, nil
	}

	phys := cleanPath
	if r, err := filepath.EvalSymlinks(cleanPath); err == nil {
		phys = stripTrailingSlash(r)
	}
	if phys == "/" {
		return st, errors.New("scratch dir must not resolve to /")
	}
	if err := checkProtectedRootsOverlap(phys, opts.ProtectedRoots); err != nil {
		return st, err
	}
	for _, sub := range []string{"tmp", "go-build"} {
		subPath := filepath.Join(phys, sub)
		if si, err := os.Lstat(subPath); err == nil {
			if si.Mode()&os.ModeSymlink != 0 || !si.IsDir() {
				return st, fmt.Errorf("scratch dir %s must be a plain directory (not a symlink or file); refusing", subPath)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return st, fmt.Errorf("lstat %s: %w", subPath, err)
		}
	}

	if volInfo, err := diskutilInfo(phys); err == nil {
		isAPFS, mp, _ := ParseDiskutilVolumeInfo(volInfo)
		st.IsAPFS = isAPFS
		if isAPFS && st.Container != "" && mp != "" {
			if listOut, lerr := diskutilAPFSList(st.Container); lerr == nil {
				st.QuotaBytes = ParseAPFSQuotaBytes(listOut, mp)
			}
		}
	}

	if total, avail, err := statfsFn(phys); err == nil {
		st.TotalBytes = total
		st.AvailBytes = avail
		if total > 0 {
			st.FreePercent = float64(avail) * 100.0 / float64(total)
			if avail < lowSpaceMinBytes || st.FreePercent < lowSpaceMinPct {
				st.LowSpaceWarning = fmt.Sprintf("low free space on %s: %s available (%.1f%% free)", phys, formatBytes(avail), st.FreePercent)
				st.Warnings = append(st.Warnings, st.LowSpaceWarning)
			}
		}
	}

	st.HasNoLog = hasNoLogOnDevice(phys)

	// Unprivileged setup: create tmp/ and go-build/, stamp no-index, and write XDG config.toml.
	tmpDir := filepath.Join(phys, "tmp")
	goBuildDir := filepath.Join(phys, "go-build")

	tmpOK, err := ensurePlainSubdir(tmpDir)
	if err != nil {
		return st, err
	}
	st.TmpWritable = tmpOK

	goBuildOK, err := ensurePlainSubdir(goBuildDir)
	if err != nil {
		return st, err
	}
	st.GoBuildWritable = goBuildOK

	rootStamped := false
	if err := StampNoIndex(phys); err != nil {
		if isPermissionErr(err) {
			st.Warnings = append(st.Warnings, fmt.Sprintf("cannot stamp %s (permission denied)", phys))
		} else {
			return st, err
		}
	} else {
		rootStamped = true
	}

	if st.TmpWritable {
		if err := StampNoIndex(tmpDir); err != nil {
			if isPermissionErr(err) {
				st.TmpWritable = false
			} else {
				return st, err
			}
		} else {
			st.ActionsTaken = append(st.ActionsTaken, fmt.Sprintf("prepared and stamped %s", tmpDir))
		}
	}
	if st.GoBuildWritable {
		if err := StampNoIndex(goBuildDir); err != nil {
			if isPermissionErr(err) {
				st.GoBuildWritable = false
			} else {
				return st, err
			}
		} else {
			st.ActionsTaken = append(st.ActionsTaken, fmt.Sprintf("prepared and stamped %s", goBuildDir))
		}
	}
	st.HasNoIndex = rootStamped && st.TmpWritable && st.GoBuildWritable

	if st.HasNoIndex && st.TmpWritable && st.GoBuildWritable && st.ConfigPath != "" {
		cfgPath, werr := WriteConfig(envLookup, Config{Dir: phys})
		if werr != nil {
			return st, werr
		}
		st.ConfiguredDir = phys
		st.ActionsTaken = append(st.ActionsTaken, fmt.Sprintf("wrote %s (dir = %q)", cfgPath, phys))
	}

	st.PrivilegedCommands = PlanPrivilegedCommands(st)
	st.Ready = st.Exists && st.HasNoLog && st.HasNoIndex && st.TmpWritable && st.GoBuildWritable && len(st.PrivilegedCommands) == 0
	return st, nil
}

// FormatVolumeStatus formats VolumeStatus as human-readable CLI output.
func FormatVolumeStatus(st VolumeStatus) string {
	var b strings.Builder
	if st.Platform != "darwin" {
		fmt.Fprintf(&b, "Scratch volume setup is macOS-only (current platform: %s). No changes made.\n", st.Platform)
		return b.String()
	}
	fmt.Fprintf(&b, "Scratch volume: %s (quota target: %s)\n", st.Path, st.Quota)
	if st.ConfigPath != "" {
		if st.ConfiguredDir != "" {
			fmt.Fprintf(&b, "Machine-local config: %s (dir = %q)\n", st.ConfigPath, st.ConfiguredDir)
		} else {
			fmt.Fprintf(&b, "Machine-local config: %s (not configured)\n", st.ConfigPath)
		}
	}
	if st.EnvOverride != "" {
		fmt.Fprintf(&b, "Environment override: ZN_SCRATCH_DIR=%s (takes precedence over config.toml)\n", st.EnvOverride)
	}
	fmt.Fprintf(&b, "Checks: exists=%s, apfs=%s, no_log=%s, no_index=%s, tmp=%s, go-build=%s\n",
		yesNo(st.Exists), yesNo(st.IsAPFS), yesNo(st.HasNoLog), yesNo(st.HasNoIndex), yesNo(st.TmpWritable), yesNo(st.GoBuildWritable))
	if st.TotalBytes > 0 {
		fmt.Fprintf(&b, "Space: %s free of %s (%.1f%% free)\n", formatBytes(st.AvailBytes), formatBytes(st.TotalBytes), st.FreePercent)
	}
	if st.QuotaBytes > 0 {
		fmt.Fprintf(&b, "APFS quota: %s\n", formatBytes(st.QuotaBytes))
	}
	for _, act := range st.ActionsTaken {
		fmt.Fprintf(&b, "  done: %s\n", act)
	}
	for _, w := range st.Warnings {
		fmt.Fprintf(&b, "  warning: %s\n", w)
	}
	if len(st.PrivilegedCommands) > 0 {
		b.WriteString("\nPrivileged steps required (run manually; zn never executes diskutil or sudo):\n")
		for _, cmd := range st.PrivilegedCommands {
			fmt.Fprintf(&b, "  %s\n", cmd)
		}
		b.WriteString("\nNote: remounting (or rebooting) is required for fseventsd to honor .fseventsd/no_log.\n")
		b.WriteString("Re-run `zn init --scratch` afterwards to complete unprivileged setup and verify.\n")
	} else if st.Ready {
		b.WriteString("Status: ready\n")
	}
	return b.String()
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

func stripTrailingSlash(p string) string {
	if p == "/" {
		return p
	}
	return strings.TrimRight(p, "/")
}

func formatBytes(n uint64) string {
	const (
		kib = 1 << 10
		mib = 1 << 20
		gib = 1 << 30
	)
	switch {
	case n >= gib:
		return fmt.Sprintf("%.1f GiB", float64(n)/float64(gib))
	case n >= mib:
		return fmt.Sprintf("%.1f MiB", float64(n)/float64(mib))
	case n >= kib:
		return fmt.Sprintf("%.1f KiB", float64(n)/float64(kib))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func checkProtectedRootsOverlap(phys string, roots []string) error {
	for _, r := range roots {
		if r == "" {
			continue
		}
		rphys := stripTrailingSlash(r)
		if eval, err := filepath.EvalSymlinks(rphys); err == nil {
			rphys = stripTrailingSlash(eval)
		}
		if rphys == "" {
			continue
		}
		if phys == rphys || strings.HasPrefix(phys, rphys+"/") || strings.HasPrefix(rphys, phys+"/") {
			return fmt.Errorf("scratch dir %q overlaps protected root %q; refusing", phys, rphys)
		}
	}
	return nil
}

func ensurePlainSubdir(dir string) (bool, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return false, nil
		}
		return false, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return false, nil
		}
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false, fmt.Errorf("%s is not a plain directory; refusing", dir)
	}
	return true, nil
}

func hasNoLogOnDevice(phys string) bool {
	var st0 syscall.Stat_t
	if err := syscall.Stat(phys, &st0); err != nil {
		return false
	}
	dev := st0.Dev
	cur := stripTrailingSlash(phys)
	for i := 0; i < 128; i++ {
		var st syscall.Stat_t
		if err := syscall.Stat(cur, &st); err != nil || st.Dev != dev {
			return false
		}
		if _, err := os.Stat(filepath.Join(cur, ".fseventsd", "no_log")); err == nil {
			return true
		}
		if cur == "/" {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return false
}

func defaultStatfs(path string) (uint64, uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	bsize := uint64(st.Bsize)
	return st.Blocks * bsize, st.Bavail * bsize, nil
}

func defaultDiskutilInfo(target string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), diskutilTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "diskutil", "info", target).CombinedOutput()
	return string(out), err
}

func defaultDiskutilAPFSList(container string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), diskutilTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "diskutil", "apfs", "list", container).CombinedOutput()
	return string(out), err
}
