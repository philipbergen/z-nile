package dream

// In-package tests of the schedule: the system is an input, so both the launchd and the cron path run on any machine, against
// a recording fake Runner and a temporary home. No test here builds the real runner or starts any process.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type call struct {
	name, args, stdin string
}

// fakeSystem answers launchctl and crontab from memory and records every call.
type fakeSystem struct {
	calls    []call
	table    string // the crontab; "" with noTable is none
	noTable  bool
	listCode int // when non-zero, crontab -l fails with this code and listErr
	listErr  string
	loaded   bool
	bootCode int // when non-zero, bootout fails with it even when loaded (and the job stays loaded)
}

func (f *fakeSystem) run(_ context.Context, name string, args []string, stdin string) (string, string, int, error) {
	f.calls = append(f.calls, call{name, strings.Join(args, " "), stdin})
	switch name + " " + args[0] {
	case "crontab -l":
		if f.listCode != 0 {
			return "", f.listErr, f.listCode, nil
		}
		if f.noTable {
			return "", "crontab: no crontab for someone\n", 1, nil
		}
		return f.table, "", 0, nil
	case "crontab -":
		f.table, f.noTable = stdin, false
		return "", "", 0, nil
	case "launchctl bootout":
		if f.bootCode != 0 {
			return "", "Boot-out failed: 5: Input/output error\n", f.bootCode, nil
		}
		if !f.loaded {
			return "", "Boot-out failed: 3: No such process\n", 3, nil
		}
		f.loaded = false
		return "", "", 0, nil
	case "launchctl bootstrap":
		f.loaded = true
		return "", "", 0, nil
	case "launchctl print":
		if f.loaded {
			return "state = waiting\n", "", 0, nil
		}
		return "", "Could not find service\n", 113, nil
	}
	return "", "unexpected", 64, nil
}

func (f *fakeSystem) writes() int {
	n := 0
	for _, c := range f.calls {
		if c.name == "crontab" && c.args == "-" {
			n++
		}
	}
	return n
}

func newSchedule(t *testing.T, os string, main string) (Schedule, *fakeSystem) {
	f := &fakeSystem{noTable: true}
	if main == "" {
		main = filepath.Join(t.TempDir(), "main")
	}
	return Schedule{OS: os, Home: t.TempDir(), Main: main, Path: "/fake/bin", CLI: "claude", UID: 501, Run: f.run}, f
}

func TestScheduleCronFirstOn(t *testing.T) {
	ctx := context.Background()
	s, f := newSchedule(t, "linux", "")
	out, err := s.On(ctx)
	if err != nil || !strings.HasPrefix(out, "schedule: on (crontab, daily 03:30, # zn-dream ") {
		t.Fatalf("on: %q %v", out, err)
	}
	if f.table != s.cronLine()+"\n" || !strings.HasSuffix(s.cronLine(), "# zn-dream "+s.hash()) {
		t.Errorf("the table is %q", f.table)
	}
}

func TestScheduleCronOnTwice(t *testing.T) {
	ctx := context.Background()
	s, f := newSchedule(t, "linux", "")
	_, _ = s.On(ctx)
	_, _ = s.On(ctx)
	if strings.Count(f.table, "# zn-dream "+s.hash()) != 1 {
		t.Errorf("two ons left more than one line:\n%s", f.table)
	}
}

func TestScheduleCronKeepsForeignLines(t *testing.T) {
	ctx := context.Background()
	s, f := newSchedule(t, "linux", "")
	other := "15 1 * * * /usr/bin/true # someone else's\n"
	f.table, f.noTable = other, false
	other2, _ := newSchedule(t, "linux", "/elsewhere/main")
	f.table += other2.cronLine() + "\n"
	_, _ = s.On(ctx)
	if !strings.HasPrefix(f.table, other+other2.cronLine()+"\n") {
		t.Errorf("on dropped or reordered another line:\n%s", f.table)
	}
	if out, err := s.Off(ctx); err != nil || out != "schedule: off" {
		t.Fatalf("off: %q %v", out, err)
	}
	if f.table != other+other2.cronLine()+"\n" {
		t.Errorf("off removed more than its own line, or not its own:\n%s", f.table)
	}
}

func TestScheduleCronFailedListWritesNothing(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		code int
		text string
	}{{1, "crontab: cannot open your crontab: Permission denied"}, {2, "crontab: tmp file: No space left"}} {
		for name, op := range map[string]func(Schedule) (string, error){
			"on": func(s Schedule) (string, error) { return s.On(ctx) }, "off": func(s Schedule) (string, error) { return s.Off(ctx) },
			"status": func(s Schedule) (string, error) { return s.Status(ctx) },
		} {
			s, f := newSchedule(t, "linux", "")
			f.listCode, f.listErr = c.code, c.text
			_, err := op(s)
			want := "crontab -l failed (" + string(rune('0'+c.code)) + "): " + c.text
			if err == nil || err.Error() != want {
				t.Errorf("%s with crontab -l exiting %d: %v, want %q", name, c.code, err, want)
			}
			if f.writes() != 0 {
				t.Errorf("%s wrote the table after crontab -l failed", name)
			}
		}
	}
}

func TestScheduleCronQuoteInPath(t *testing.T) {
	ctx := context.Background()
	s, f := newSchedule(t, "linux", "/home/o'neil/main")
	_, _ = s.On(ctx)
	if !strings.Contains(f.table, `cd '/home/o'\''neil/main' && `) || !strings.Contains(f.table, `'/home/o'\''neil/main/zn' dream --since 1d`) {
		t.Errorf("a quote in the path is not escaped:\n%s", f.table)
	}
}

func TestScheduleCronStatus(t *testing.T) {
	ctx := context.Background()
	s, _ := newSchedule(t, "linux", "")
	if out, _ := s.Status(ctx); out != "schedule: off" {
		t.Errorf("status before on: %q", out)
	}
	_, _ = s.On(ctx)
	if out, _ := s.Status(ctx); out != "schedule: on (crontab, daily 03:30, # zn-dream "+s.hash()+")" {
		t.Errorf("status after on: %q", out)
	}
	_, _ = s.Off(ctx)
	if out, _ := s.Status(ctx); out != "schedule: off" {
		t.Errorf("status after off: %q", out)
	}
}

func TestScheduleLaunchdOnStatusOff(t *testing.T) {
	ctx := context.Background()
	s, f := newSchedule(t, "darwin", "")
	if out, err := s.On(ctx); err != nil || out != "schedule: on ("+s.label()+", daily 03:30, "+s.plist()+")" {
		t.Fatalf("on: %q %v", out, err)
	}
	if b, _ := os.ReadFile(s.plist()); !s.ours(string(b)) || !f.loaded {
		t.Fatalf("on did not write and load the job")
	}
	if out, _ := s.Status(ctx); !strings.HasSuffix(out, "; loaded)") {
		t.Errorf("status: %q", out)
	}
	if out, err := s.Off(ctx); err != nil || out != "schedule: off" {
		t.Fatalf("off: %q %v", out, err)
	}
	if _, err := os.Stat(s.plist()); err == nil || f.loaded {
		t.Error("off left the file or the job")
	}
}

func TestScheduleLaunchdOffBootoutFails(t *testing.T) {
	ctx := context.Background()
	s, f := newSchedule(t, "darwin", "")
	_, _ = s.On(ctx)
	f.bootCode = 5
	if _, err := s.Off(ctx); err == nil || !strings.HasPrefix(err.Error(), "launchctl bootout failed (5): ") {
		t.Errorf("off with a failed bootout of a loaded job: %v", err)
	}
	if _, err := os.Stat(s.plist()); err != nil {
		t.Error("off removed the file of a job still loaded")
	}
	// a job that is not loaded: bootout fails, print finds nothing, the file goes
	f.bootCode, f.loaded = 0, false
	if out, err := s.Off(ctx); err != nil || out != "schedule: off" {
		t.Errorf("off of a job not loaded: %q %v", out, err)
	}
}

func TestScheduleLaunchdOnBootoutFails(t *testing.T) {
	ctx := context.Background()
	s, f := newSchedule(t, "darwin", "")
	_, _ = s.On(ctx)
	before, _ := os.ReadFile(s.plist())
	f.bootCode = 5
	s.CLI = "agy" // a rewrite would change the file
	if _, err := s.On(ctx); err == nil || !strings.HasPrefix(err.Error(), "launchctl bootout failed (5): ") {
		t.Errorf("on over a loaded job whose bootout fails: %v", err)
	}
	if after, _ := os.ReadFile(s.plist()); string(after) != string(before) || !f.loaded {
		t.Error("on rewrote or removed the file of a job still loaded")
	}
}

func TestScheduleLaunchdForeignPlist(t *testing.T) {
	ctx := context.Background()
	s, f := newSchedule(t, "darwin", "")
	_ = os.MkdirAll(filepath.Dir(s.plist()), 0o755)
	_ = os.WriteFile(s.plist(), []byte("<plist>someone else's</plist>\n"), 0o644)
	for name, op := range map[string]func() (string, error){"on": func() (string, error) { return s.On(ctx) }, "off": func() (string, error) { return s.Off(ctx) }} {
		if _, err := op(); err == nil || !strings.Contains(err.Error(), "is not a job zn dream installed") {
			t.Errorf("%s on a foreign file: %v", name, err)
		}
	}
	if b, _ := os.ReadFile(s.plist()); string(b) != "<plist>someone else's</plist>\n" || len(f.calls) != 0 {
		t.Errorf("a foreign file was changed or launchctl was called: %d calls", len(f.calls))
	}
}
