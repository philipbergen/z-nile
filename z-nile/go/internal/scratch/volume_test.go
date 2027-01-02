package scratch_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/scratch"
)

func TestValidateQuota(t *testing.T) {
	t.Parallel()
	for _, good := range []string{"20g", "1G", "512m", "2T"} {
		if err := scratch.ValidateQuota(good); err != nil {
			t.Errorf("ValidateQuota(%q) unexpected error: %v", good, err)
		}
	}
	for _, bad := range []string{"", "0g", "-5g", "20", "20gb", "abc", "20k"} {
		if err := scratch.ValidateQuota(bad); err == nil {
			t.Errorf("ValidateQuota(%q) expected error", bad)
		}
	}
}

func TestDiskutilParsers(t *testing.T) {
	t.Parallel()
	rootInfo := `
   Device Identifier:         disk3s1s1
   APFS Container:            disk3
   File System Personality:   APFS
   Mount Point:               /
`
	if got := scratch.ParseDiskutilContainer(rootInfo); got != "disk3" {
		t.Fatalf("ParseDiskutilContainer = %q, want disk3", got)
	}

	volInfo := `
   Device Identifier:         disk3s7
   File System Personality:   APFS
   Mount Point:               /Volumes/zn-scratch
`
	isAPFS, mp, devID := scratch.ParseDiskutilVolumeInfo(volInfo)
	if !isAPFS || mp != "/Volumes/zn-scratch" || devID != "disk3s7" {
		t.Fatalf("ParseDiskutilVolumeInfo = (%v, %q, %q)", isAPFS, mp, devID)
	}

	apfsList := `
APFS Container (1 found)
|
+-- Container disk3
    |
    +-> Volume disk3s1
    |   Mount Point: /
    |   Capacity Quota: None
    |
    +-> Volume disk3s7
        Capacity Quota: 21474836480 B (21.5 GB)
        Mount Point: /Volumes/zn-scratch
`
	if got := scratch.ParseAPFSQuotaBytes(apfsList, "/Volumes/zn-scratch"); got != 21474836480 {
		t.Fatalf("ParseAPFSQuotaBytes = %d, want 21474836480", got)
	}
}

func TestInitScratchNonDarwin(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	xdg := filepath.Join(base, "xdg")
	st, err := scratch.InitScratch(scratch.InitOptions{
		Path:      filepath.Join(base, "missing"),
		Quota:     "20g",
		EnvLookup: mapEnv(map[string]string{"XDG_CONFIG_HOME": xdg}),
		Probe:     scratch.ProbeFuncs{GOOS: "linux"},
	})
	if err != nil {
		t.Fatalf("non-darwin InitScratch: %v", err)
	}
	if !st.Ready || len(st.PrivilegedCommands) != 0 {
		t.Fatalf("non-darwin status: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(xdg, "zn", "config.toml")); !os.IsNotExist(err) {
		t.Fatal("non-darwin must not write config.toml")
	}
}

func TestInitScratchDarwinFlows(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	xdg := filepath.Join(base, "xdg")
	env := mapEnv(map[string]string{"XDG_CONFIG_HOME": xdg})
	probe := scratch.ProbeFuncs{
		GOOS: "darwin",
		Statfs: func(string) (uint64, uint64, error) {
			return 20 << 30, 15 << 30, nil
		},
		DiskutilInfo: func(target string) (string, error) {
			if target == "/" {
				return "   APFS Container: disk3\n", nil
			}
			return "   Device Identifier: disk3s7\n   File System Personality: APFS\n   Mount Point: " + target + "\n", nil
		},
		DiskutilAPFSList: func(string) (string, error) {
			return "", nil
		},
	}

	// 1. Missing volume -> privileged commands planned, no config written.
	missing := filepath.Join(base, "zn-scratch-missing")
	st, err := scratch.InitScratch(scratch.InitOptions{
		Path:      missing,
		Quota:     "20g",
		EnvLookup: env,
		Probe:     probe,
	})
	if err != nil {
		t.Fatalf("missing InitScratch: %v", err)
	}
	if st.Ready || st.Exists || len(st.PrivilegedCommands) != 3 {
		t.Fatalf("missing status: %+v", st)
	}
	out := scratch.FormatVolumeStatus(st)
	for _, want := range []string{"diskutil apfs addVolume disk3 APFS zn-scratch-missing -quota 20g", ".fseventsd/no_log", "diskutil unmount", "diskutil mount"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing output lacks %q:\n%s", want, out)
		}
	}

	// 2. Existing volume without no_log -> creates tmp/ & go-build/, writes config, still prints no_log + remount commands.
	noLogVol := filepath.Join(base, "zn-scratch-nolog")
	if err := os.MkdirAll(noLogVol, 0o755); err != nil {
		t.Fatal(err)
	}
	st2, err := scratch.InitScratch(scratch.InitOptions{
		Path:      noLogVol,
		Quota:     "20g",
		EnvLookup: env,
		Probe:     probe,
	})
	if err != nil {
		t.Fatalf("noLog InitScratch: %v", err)
	}
	if st2.Ready || !st2.Exists || st2.HasNoLog || !st2.TmpWritable || !st2.GoBuildWritable {
		t.Fatalf("noLog status: %+v", st2)
	}
	if len(st2.PrivilegedCommands) != 2 {
		t.Fatalf("expected 2 privileged commands for missing no_log, got %v", st2.PrivilegedCommands)
	}

	// 3. Ready volume with low space -> ready=true with low-space warning.
	readyVol := filepath.Join(base, "zn-scratch-ready")
	if err := os.MkdirAll(filepath.Join(readyVol, ".fseventsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(readyVol, ".fseventsd", "no_log"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	lowProbe := probe
	lowProbe.Statfs = func(string) (uint64, uint64, error) {
		return 20 << 30, 500 << 20, nil // 500 MiB free (< 1 GiB)
	}
	st3, err := scratch.InitScratch(scratch.InitOptions{
		Path:      readyVol,
		Quota:     "20g",
		EnvLookup: env,
		Probe:     lowProbe,
	})
	if err != nil {
		t.Fatalf("ready InitScratch: %v", err)
	}
	if !st3.Ready || !st3.HasNoLog || !st3.HasNoIndex || st3.LowSpaceWarning == "" {
		t.Fatalf("ready status: %+v", st3)
	}

	// 4. Protected root overlap rejected.
	if _, err := scratch.InitScratch(scratch.InitOptions{
		Path:           readyVol,
		Quota:          "20g",
		ProtectedRoots: []string{base},
		EnvLookup:      env,
		Probe:          probe,
	}); err == nil {
		t.Fatal("expected protected root overlap error")
	}

	// 5. Read-only (0555) volume root with writable tmp/ & go-build/ and no_log:
	// HasNoIndex == false, Ready == false, sudo chown planned, config.toml not written.
	roVol := filepath.Join(base, "zn-scratch-ro-root")
	for _, sub := range []string{".fseventsd", "tmp", "go-build"} {
		if err := os.MkdirAll(filepath.Join(roVol, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(roVol, ".fseventsd", "no_log"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(roVol, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(roVol, 0o755) })
	roXDG := filepath.Join(base, "xdg-ro")
	stRO, err := scratch.InitScratch(scratch.InitOptions{
		Path:      roVol,
		Quota:     "20g",
		EnvLookup: mapEnv(map[string]string{"XDG_CONFIG_HOME": roXDG}),
		Probe:     probe,
	})
	if err != nil {
		t.Fatalf("ro-root InitScratch: %v", err)
	}
	if stRO.HasNoIndex || stRO.Ready {
		t.Fatalf("ro-root expected HasNoIndex=false Ready=false, got %+v", stRO)
	}
	if len(stRO.PrivilegedCommands) == 0 || !strings.Contains(stRO.PrivilegedCommands[0], "sudo chown") {
		t.Fatalf("ro-root expected sudo chown command, got %v", stRO.PrivilegedCommands)
	}
	if _, err := os.Stat(filepath.Join(roXDG, "zn", "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("ro-root must not write config.toml when root stamping failed, stat err=%v", err)
	}

	// 6. Path with spaces produces POSIX-quoted privileged commands.
	spaced := scratch.PlanPrivilegedCommands(scratch.VolumeStatus{
		Platform:  "darwin",
		Path:      "/Volumes/My Scratch",
		Quota:     "20g",
		Container: "disk3",
		Exists:    false,
	})
	if len(spaced) != 3 {
		t.Fatalf("spaced commands = %v", spaced)
	}
	if !strings.Contains(spaced[0], "'My Scratch'") || !strings.Contains(spaced[1], "'/Volumes/My Scratch/.fseventsd'") || !strings.Contains(spaced[2], "'/Volumes/My Scratch'") {
		t.Fatalf("expected quoted paths for spaces, got %v", spaced)
	}
}
