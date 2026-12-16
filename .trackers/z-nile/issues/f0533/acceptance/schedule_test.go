package f0533_acceptance_test

// AC8: zn dream schedule on|status|off through fake launchctl (macOS) or crontab (Linux) and a temporary HOME. No test here can
// reach a real launchctl or crontab: the fixture's PATH is only its stubs folder and its tools folder, and the tools folder
// holds no scheduler (noRealTools fails the test if it did); the refusal case puts in the stubs folder a link to
// /usr/bin/false (or /bin/false), which does nothing whatever dream does with it. The launchd and cron rules on every machine
// are the in-package tests' (TestScheduleCron*, TestScheduleLaunchd*), against a fake Runner.

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeScheduler writes fake launchctl and crontab that answer only the forms the Design names and record every call.
func (f *fixture) fakeScheduler() {
	f.t.Helper()
	launchctl := `#!/bin/sh
L='` + f.log + `'; C='` + f.ctl + `'
echo "$*" >> "$L/launchctl"
uid=$(id -u)
case "$1" in
  bootstrap)
    [ "$2" = "gui/$uid" ] && [ -f "$3" ] || { echo "unexpected: $*" >&2; exit 64; }
    touch "$C/loaded"; exit 0 ;;
  bootout)
    case "$2" in gui/$uid/*) ;; *) echo "unexpected: $*" >&2; exit 64 ;; esac
    if [ -e "$C/loaded" ]; then rm -f "$C/loaded"; exit 0; fi
    echo "Boot-out failed: 3: No such process" >&2; exit 3 ;;
  print)
    case "$2" in gui/$uid/*) ;; *) echo "unexpected: $*" >&2; exit 64 ;; esac
    [ -e "$C/loaded" ] && { echo "state = waiting"; exit 0; }
    exit 113 ;;
esac
echo "unexpected: $*" >&2; exit 64
`
	crontab := `#!/bin/sh
L='` + f.log + `'; C='` + f.ctl + `'
echo "$*" >> "$L/crontab"
case "$*" in
  -l) [ -f "$C/crontab" ] && { cat "$C/crontab"; exit 0; }; echo "no crontab for user" >&2; exit 1 ;;
  -) cat > "$C/crontab"; exit 0 ;;
esac
echo "unexpected: $*" >&2; exit 64
`
	f.write(f.stubs, "launchctl", launchctl, 0o755)
	f.write(f.stubs, "crontab", crontab, 0o755)
}

func (f *fixture) label() string { return "dev.z-nile.dream." + f.jobHash() }

func (f *fixture) plistPath() string {
	return filepath.Join(f.home, "Library", "LaunchAgents", f.label()+".plist")
}

func darwinOrLinux(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skipf("schedule is for macOS and Linux, not %s", runtime.GOOS)
	}
}

func TestF0533ScheduleOnStatusOff(t *testing.T) {
	darwinOrLinux(t)
	f := newFixture(t)
	f.fakeScheduler()
	if runtime.GOOS == "linux" {
		f.write(f.ctl, "crontab", "15 1 * * * /usr/bin/true # someone else's\n", 0o644)
	}
	before := f.treeOutsideCache()
	out := f.must(f.main, "zn", "dream", "schedule", "on", "--cli", "claude")
	uid := os.Getuid()
	if runtime.GOOS == "darwin" {
		if !strings.Contains(out, "schedule: on ("+f.label()+", daily 03:30, "+f.plistPath()+")") {
			t.Errorf("on printed %q", out)
		}
		plist := logged(t, f.plistPath())
		for _, want := range []string{
			"<string>" + f.label() + "</string>",
			"<string>" + filepath.Join(f.main, "zn") + "</string>", "<string>dream</string>", "<string>--since</string>", "<string>1d</string>",
			"<key>WorkingDirectory</key>", "<string>" + f.main + "</string>",
			"<key>Hour</key>", "<integer>3</integer>", "<key>Minute</key>", "<integer>30</integer>",
			"<key>ZN_CLI</key>", "<string>claude</string>", "<key>PATH</key>",
			"<string>" + filepath.Join(f.main, ".cache", "dream", "schedule.log") + "</string>",
		} {
			if !strings.Contains(plist, want) {
				t.Errorf("the plist lacks %q:\n%s", want, plist)
			}
		}
		calls := logged(t, filepath.Join(f.log, "launchctl"))
		if !strings.Contains(calls, fmt.Sprintf("bootstrap gui/%d %s", uid, f.plistPath())) {
			t.Errorf("on did not bootstrap the plist:\n%s", calls)
		}
		if st := f.must(f.main, "zn", "dream", "schedule", "status"); !strings.Contains(st, "schedule: on ("+f.label()) || !strings.Contains(st, "; loaded)") {
			t.Errorf("status printed %q", st)
		}
		f.must(f.main, "zn", "dream", "schedule", "off")
		if _, err := os.Stat(f.plistPath()); err == nil {
			t.Error("off left the plist")
		}
		if calls := logged(t, filepath.Join(f.log, "launchctl")); !strings.Contains(calls, fmt.Sprintf("bootout gui/%d/%s", uid, f.label())) {
			t.Errorf("off did not boot the job out:\n%s", calls)
		}
	} else {
		tab := logged(t, filepath.Join(f.ctl, "crontab"))
		for _, want := range []string{"15 1 * * * /usr/bin/true # someone else's\n", "30 3 * * * cd '" + f.main + "'",
			"'" + filepath.Join(f.main, "zn") + "' dream --since 1d", "ZN_CLI='claude'", "# zn-dream " + f.jobHash() + "\n"} {
			if !strings.Contains(tab, want) {
				t.Errorf("the crontab lacks %q:\n%s", want, tab)
			}
		}
		if st := f.must(f.main, "zn", "dream", "schedule", "status"); !strings.Contains(st, "schedule: on (crontab") {
			t.Errorf("status printed %q", st)
		}
		f.must(f.main, "zn", "dream", "schedule", "off")
		if tab := logged(t, filepath.Join(f.ctl, "crontab")); tab != "15 1 * * * /usr/bin/true # someone else's\n" {
			t.Errorf("off did not leave exactly the other line:\n%q", tab)
		}
	}
	if st := f.must(f.main, "zn", "dream", "schedule", "status"); !strings.HasPrefix(st, "schedule: off") {
		t.Errorf("status after off printed %q", st)
	}
	if out := f.must(f.main, "zn", "dream", "schedule", "off"); !strings.Contains(out, "schedule: off (nothing installed)") {
		t.Errorf("a second off printed %q", out)
	}
	if f.treeOutsideCache() != before {
		t.Error("schedule changed a file of the checkout")
	}
}

func TestF0533ScheduleLeavesAForeignJob(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the foreign plist case is macOS's; Linux's other lines are kept in TestF0533ScheduleOnStatusOff")
	}
	f := newFixture(t)
	f.fakeScheduler()
	foreign := "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<plist version=\"1.0\"><dict><key>Label</key><string>" + f.label() +
		"</string><key>ProgramArguments</key><array><string>/usr/bin/true</string></array></dict></plist>\n"
	f.write(filepath.Dir(f.plistPath()), filepath.Base(f.plistPath()), foreign, 0o644)
	_, errOut, code := f.run(f.main, nil, "zn", "dream", "schedule", "off")
	if code != 1 || !strings.Contains(errOut, f.plistPath()) {
		t.Errorf("off on a foreign job exited %d, want 1 naming the file:\n%s", code, errOut)
	}
	if got := logged(t, f.plistPath()); got != foreign {
		t.Error("off changed a job it did not install")
	}
	_, errOut, code = f.run(f.main, nil, "zn", "dream", "schedule", "on")
	if code != 1 || !strings.Contains(errOut, f.plistPath()) {
		t.Errorf("on over a foreign job exited %d, want 1 naming the file:\n%s", code, errOut)
	}
	if got := logged(t, f.plistPath()); got != foreign {
		t.Error("on replaced a job it did not install")
	}
	if b, err := os.ReadFile(filepath.Join(f.log, "launchctl")); err == nil && (strings.Contains(string(b), "bootout") || strings.Contains(string(b), "bootstrap")) {
		t.Errorf("off or on touched a job dream did not install:\n%s", b)
	}
}

func TestF0533ScheduleRefusesARealTool(t *testing.T) {
	darwinOrLinux(t)
	f := newFixture(t)
	falseBin := ""
	for _, p := range []string{"/usr/bin/false", "/bin/false"} {
		if _, err := os.Stat(p); err == nil {
			falseBin = p
			break
		}
	}
	if falseBin == "" {
		t.Fatal("no /usr/bin/false or /bin/false to stand for a tool outside .cache")
	}
	tool := "launchctl"
	if runtime.GOOS == "linux" {
		tool = "crontab"
	}
	// a link under .cache to a file outside it: the physical file is outside, so dream must refuse it before it starts it
	if err := os.Symlink(falseBin, filepath.Join(f.stubs, tool)); err != nil {
		t.Fatal(err)
	}
	_, errOut, code := f.run(f.main, nil, "zn", "dream", "schedule", "on")
	if code != 1 || !strings.Contains(errOut, "refusing to run "+tool+" inside a check run") {
		t.Errorf("on with %s outside .cache exited %d, want 1 and the refusal:\n%s", tool, code, errOut)
	}
	if _, err := os.Stat(f.plistPath()); err == nil {
		t.Error("the refused on wrote the plist")
	}
}
