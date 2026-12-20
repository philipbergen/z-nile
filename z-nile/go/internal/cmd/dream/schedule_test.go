package dream

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/modelstep"
)

type call struct {
	name, args, stdin string
}

type fakeSystem struct {
	calls    []call
	table    string
	noTable  bool
	listCode int
	listErr  string
	loaded   bool
	bootCode int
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

func newSchedule(t *testing.T, osName string, main string) (Schedule, *fakeSystem) {
	t.Helper()
	f := &fakeSystem{noTable: true}
	if main == "" {
		main = filepath.Join(t.TempDir(), "main")
	}
	return Schedule{OS: osName, Home: t.TempDir(), Main: main, Path: "/fake/bin", CLI: "claude", UID: 501, Run: f.run}, f
}

func TestScheduleCronFirstOn(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	ctx := context.Background()
	s, f := newSchedule(t, "linux", "")
	_, _ = s.On(ctx)
	_, _ = s.On(ctx)
	if strings.Count(f.table, "# zn-dream "+s.hash()) != 1 {
		t.Errorf("two ons left more than one line:\n%s", f.table)
	}
}

func TestScheduleCronKeepsForeignLines(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		code int
		text string
	}{{1, "crontab: cannot open your crontab: Permission denied"}, {2, "crontab: tmp file: No space left"}} {
		for name, op := range map[string]func(Schedule) (string, error){
			"on":     func(s Schedule) (string, error) { return s.On(ctx) },
			"off":    func(s Schedule) (string, error) { return s.Off(ctx) },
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
	t.Parallel()
	ctx := context.Background()
	s, f := newSchedule(t, "linux", "/home/o'neil/main")
	_, _ = s.On(ctx)
	if !strings.Contains(f.table, `cd '/home/o'\''neil/main' && `) || !strings.Contains(f.table, `'/home/o'\''neil/main/zn' dream --since 1d`) {
		t.Errorf("a quote in the path is not escaped:\n%s", f.table)
	}
}

func TestScheduleCronStatus(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	f.bootCode, f.loaded = 0, false
	if out, err := s.Off(ctx); err != nil || out != "schedule: off" {
		t.Errorf("off of a job not loaded: %q %v", out, err)
	}
}

func TestScheduleLaunchdOnBootoutFails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, f := newSchedule(t, "darwin", "")
	_, _ = s.On(ctx)
	before, _ := os.ReadFile(s.plist())
	f.bootCode = 5
	s.CLI = "agy"
	if _, err := s.On(ctx); err == nil || !strings.HasPrefix(err.Error(), "launchctl bootout failed (5): ") {
		t.Errorf("on over a loaded job whose bootout fails: %v", err)
	}
	if after, _ := os.ReadFile(s.plist()); string(after) != string(before) || !f.loaded {
		t.Error("on rewrote or removed the file of a job still loaded")
	}
}

func TestScheduleLaunchdForeignPlist(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, f := newSchedule(t, "darwin", "")
	_ = os.MkdirAll(filepath.Dir(s.plist()), 0o755)
	_ = os.WriteFile(s.plist(), []byte("<plist>someone else's</plist>\n"), 0o644)
	for name, op := range map[string]func() (string, error){
		"on":  func() (string, error) { return s.On(ctx) },
		"off": func() (string, error) { return s.Off(ctx) },
	} {
		if _, err := op(); err == nil || !strings.Contains(err.Error(), "is not a job zn dream installed") {
			t.Errorf("%s on a foreign file: %v", name, err)
		}
	}
	if b, _ := os.ReadFile(s.plist()); string(b) != "<plist>someone else's</plist>\n" || len(f.calls) != 0 {
		t.Errorf("a foreign file was changed or launchctl was called: %d calls", len(f.calls))
	}
}

// serial: temporarily overrides package var auditTimeout to verify deadline cancellation
func TestAuditDeadline(t *testing.T) {
	prev := auditTimeout
	auditTimeout = 50 * time.Millisecond
	t.Cleanup(func() { auditTimeout = prev })

	realGit := os.Getenv("ZN_REAL_GIT")
	if realGit == "" {
		realGit = "git"
	}
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command(realGit, args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	models := `[dispatch]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
[activities.idea]
max_tokens = 1000
all = "heavy"
[activities.idea-challenge]
max_tokens = 1000
all = "heavy"
[activities.design]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 1000000
easy = "light"
normal = "light"
risky = "light"
[activities.raft]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.raft-review]
max_tokens = 1000
easy = "light"
normal = "light"
risky = "light"
[activities.code]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.final-review]
max_tokens = 1000
easy = "light"
normal = "light"
risky = "light"
[activities.approve]
max_tokens = 1000
all = "heavy"
`
	if err := os.WriteFile(filepath.Join(repo, ".models.toml"), []byte(models), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("# Agents\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "init")
	shaCmd := exec.Command(realGit, "rev-parse", "HEAD")
	shaCmd.Dir = repo
	shaOut, err := shaCmd.Output()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "lib", "fence.sh"), []byte("pickman_checking() { echo free; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	r := &run{
		ctx:     context.Background(),
		root:    repo,
		environ: []string{"HOME=" + home, "PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"},
		rev:     strings.TrimSpace(string(shaOut)),
		revName: "HEAD",
		tree:    map[string]bool{".models.toml": true, "AGENTS.md": true},
		driveFn: func(ctx context.Context, _ modelstep.DriveRequest) modelstep.Driven {
			<-ctx.Done()
			return modelstep.Driven{Outcome: "failed", Detail: ctx.Err().Error()}
		},
	}
	got := r.audit("claude", []string{"AGENTS.md"})
	if !strings.Contains(got, "doc audit skipped: the model step timed out") {
		t.Fatalf("audit did not time out cleanly: %q", got)
	}
}
