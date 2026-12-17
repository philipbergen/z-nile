package dream

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/doctor"
	"znile/internal/fsx"
)

// The prototype's schedule (Design, Schedule): the system is an input (Schedule's fields), the system tools are reached only
// through Run, and only ScheduleMain fills Run with the real runner, which finds a bare name on PATH, makes it physical,
// refuses inside a check run a file outside the checkout's .cache, and starts it with no context and no signal (a throwaway
// prototype starts only the fixture's fakes). The in-package tests give Run a recording fake and never build the real one.

// Runner runs a system tool named by its bare name.
type Runner func(ctx context.Context, name string, args []string, stdin string) (stdout, stderr string, code int, err error)

// Schedule is one machine's nightly job for one main checkout.
type Schedule struct {
	OS, Home, Main, Path, CLI string
	UID                       int
	Run                       Runner
}

func (s Schedule) hash() string {
	sum := sha256.Sum256([]byte(s.Main))
	return hex.EncodeToString(sum[:])[:12]
}

func (s Schedule) label() string { return "dev.z-nile.dream." + s.hash() }
func (s Schedule) plist() string {
	return filepath.Join(s.Home, "Library", "LaunchAgents", s.label()+".plist")
}
func (s Schedule) logPath() string { return filepath.Join(s.Main, ".cache", "dream", "schedule.log") }

func xmlEsc(v string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(v)
}

func shq(v string) string { return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'" }

func (s Schedule) plistText() string {
	var env strings.Builder
	env.WriteString("<key>PATH</key><string>" + xmlEsc(s.Path) + "</string>")
	if s.CLI != "" {
		env.WriteString("<key>ZN_CLI</key><string>" + xmlEsc(s.CLI) + "</string>")
	}
	args := ""
	for _, a := range []string{filepath.Join(s.Main, "zn"), "dream", "--since", "1d"} {
		args += "<string>" + xmlEsc(a) + "</string>"
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>` + xmlEsc(s.label()) + `</string>
<key>ProgramArguments</key><array>` + args + `</array>
<key>WorkingDirectory</key><string>` + xmlEsc(s.Main) + `</string>
<key>EnvironmentVariables</key><dict>` + env.String() + `</dict>
<key>StartCalendarInterval</key><dict><key>Hour</key><integer>3</integer><key>Minute</key><integer>30</integer></dict>
<key>StandardOutPath</key><string>` + xmlEsc(s.logPath()) + `</string>
<key>StandardErrorPath</key><string>` + xmlEsc(s.logPath()) + `</string>
</dict></plist>
`
}

func (s Schedule) cronLine() string {
	cliPart := ""
	if s.CLI != "" {
		cliPart = " ZN_CLI=" + shq(s.CLI)
	}
	return fmt.Sprintf("30 3 * * * cd %s && env PATH=%s%s %s dream --since 1d >> %s 2>&1 # zn-dream %s",
		shq(s.Main), shq(s.Path), cliPart, shq(filepath.Join(s.Main, "zn")), shq(s.logPath()), s.hash())
}

// ours: the file's label and program arguments are what On writes for this main checkout.
func (s Schedule) ours(text string) bool {
	want := "<key>ProgramArguments</key><array><string>" + xmlEsc(filepath.Join(s.Main, "zn")) + "</string><string>dream</string>"
	return strings.Contains(text, "<key>Label</key><string>"+xmlEsc(s.label())+"</string>") && strings.Contains(text, want)
}

func (s Schedule) foreign() error {
	return fmt.Errorf("%s is not a job zn dream installed: left as it is", s.plist())
}

// crontab reads the table: exit 0 is the table, exit 1 saying "no crontab" is an empty one, anything else is an error, so a
// failed read never leads to a write.
func (s Schedule) crontab(ctx context.Context) (others []string, ours string, err error) {
	out, errText, code, err := s.Run(ctx, "crontab", []string{"-l"}, "")
	if err != nil {
		return nil, "", err
	}
	switch {
	case code == 0:
	case code == 1 && strings.Contains(strings.ToLower(errText), "no crontab"):
		out = ""
	default:
		return nil, "", fmt.Errorf("crontab -l failed (%d): %s", code, strings.TrimSpace(errText))
	}
	for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if strings.HasSuffix(l, "# zn-dream "+s.hash()) {
			ours = l
		} else if l != "" {
			others = append(others, l)
		}
	}
	return others, ours, nil
}

func (s Schedule) writeCrontab(ctx context.Context, lines []string) error {
	text := strings.Join(lines, "\n")
	if text != "" {
		text += "\n"
	}
	_, errText, code, err := s.Run(ctx, "crontab", []string{"-"}, text)
	if err == nil && code != 0 {
		err = fmt.Errorf("crontab - failed (%d): %s", code, strings.TrimSpace(errText))
	}
	return err
}

func (s Schedule) unsupported() error {
	return fmt.Errorf("schedule is supported on macOS (launchd) and Linux (cron), not %s", s.OS)
}

// On installs the job, or rewrites it.
func (s Schedule) On(ctx context.Context) (string, error) {
	switch s.OS {
	case "darwin":
		cur, readErr := os.ReadFile(s.plist())
		if readErr == nil && !s.ours(string(cur)) {
			return "", s.foreign()
		}
		// the old job goes first (a job not loaded answers non-zero, which is fine): a tool the runner refuses stops On
		// before any file is written
		svc := fmt.Sprintf("gui/%d/%s", s.UID, s.label())
		_, bootErr, bootCode, err := s.Run(ctx, "launchctl", []string{"bootout", svc}, "")
		if err != nil {
			return "", err
		}
		if bootCode != 0 {
			// nothing loaded answers non-zero; a job print still finds was not booted out, and a bootstrap over it would
			// fail and leave it loaded with no file
			if _, _, pcode, perr := s.Run(ctx, "launchctl", []string{"print", svc}, ""); perr != nil || pcode == 0 {
				return "", fmt.Errorf("launchctl bootout failed (%d): %s", bootCode, strings.TrimSpace(bootErr))
			}
		}
		if err := os.MkdirAll(filepath.Dir(s.plist()), 0o755); err != nil {
			return "", err
		}
		if err := fsx.ReplaceFile(s.plist(), []byte(s.plistText()), 0o644); err != nil {
			return "", err
		}
		if _, errText, code, err := s.Run(ctx, "launchctl", []string{"bootstrap", fmt.Sprintf("gui/%d", s.UID), s.plist()}, ""); err != nil || code != 0 {
			_ = os.Remove(s.plist())
			if err == nil {
				err = fmt.Errorf("launchctl bootstrap failed (%d): %s", code, strings.TrimSpace(errText))
			}
			return "", err
		}
		return fmt.Sprintf("schedule: on (%s, daily 03:30, %s)", s.label(), s.plist()), nil
	case "linux":
		others, _, err := s.crontab(ctx)
		if err != nil {
			return "", err
		}
		if err := s.writeCrontab(ctx, append(others, s.cronLine())); err != nil {
			return "", err
		}
		return fmt.Sprintf("schedule: on (crontab, daily 03:30, # zn-dream %s)", s.hash()), nil
	}
	return "", s.unsupported()
}

// Off removes the job when it is dream's.
func (s Schedule) Off(ctx context.Context) (string, error) {
	switch s.OS {
	case "darwin":
		cur, readErr := os.ReadFile(s.plist())
		if readErr != nil {
			return "schedule: off (nothing installed)", nil
		}
		if !s.ours(string(cur)) {
			return "", s.foreign()
		}
		svc := fmt.Sprintf("gui/%d/%s", s.UID, s.label())
		_, errText, code, err := s.Run(ctx, "launchctl", []string{"bootout", svc}, "")
		if err != nil {
			return "", err
		}
		if code != 0 {
			// a job that is not loaded cannot be booted out; one print still finds stays, with its file
			if _, _, pcode, perr := s.Run(ctx, "launchctl", []string{"print", svc}, ""); perr != nil || pcode == 0 {
				return "", fmt.Errorf("launchctl bootout failed (%d): %s", code, strings.TrimSpace(errText))
			}
		}
		if err := os.Remove(s.plist()); err != nil {
			return "", err
		}
		return "schedule: off", nil
	case "linux":
		others, ours, err := s.crontab(ctx)
		if err != nil {
			return "", err
		}
		if ours == "" {
			return "schedule: off (nothing installed)", nil
		}
		if err := s.writeCrontab(ctx, others); err != nil {
			return "", err
		}
		return "schedule: off", nil
	}
	return "", s.unsupported()
}

// Status says whether the job is installed (and, on macOS, loaded).
func (s Schedule) Status(ctx context.Context) (string, error) {
	switch s.OS {
	case "darwin":
		if _, err := os.Stat(s.plist()); err != nil {
			return "schedule: off", nil
		}
		_, _, code, err := s.Run(ctx, "launchctl", []string{"print", fmt.Sprintf("gui/%d/%s", s.UID, s.label())}, "")
		if err != nil {
			return "", err
		}
		st := "loaded"
		if code != 0 {
			st = "not loaded"
		}
		return fmt.Sprintf("schedule: on (%s, daily 03:30, %s; %s)", s.label(), s.plist(), st), nil
	case "linux":
		_, ours, err := s.crontab(ctx)
		if err != nil {
			return "", err
		}
		if ours == "" {
			return "schedule: off", nil
		}
		return fmt.Sprintf("schedule: on (crontab, daily 03:30, # zn-dream %s)", s.hash()), nil
	}
	return "", s.unsupported()
}

// realRunner resolves a bare name on path to a physical file, refuses in a check run one outside the checkout's .cache,
// and runs it (the prototype: plain exec, no context, no signal).
func realRunner(main, path string, environ []string, checking bool) Runner {
	return func(_ context.Context, name string, args []string, stdin string) (string, string, int, error) {
		var bin string
		for _, d := range filepath.SplitList(path) {
			p := filepath.Join(d, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				bin = p
				break
			}
		}
		if bin == "" {
			return "", "", 0, fmt.Errorf("%s not found on PATH", name)
		}
		phys, err := filepath.EvalSymlinks(bin)
		if err != nil {
			return "", "", 0, err
		}
		if checking {
			if why := doctor.OutsideCache(main, name, phys); why != "" {
				return "", "", 0, fmt.Errorf("refusing to run %s inside a check run: only one under this checkout's .cache may start (found %s)", name, phys)
			}
		}
		cmd := exec.Command(phys, args...)
		cmd.Env = environ
		cmd.Stdin = strings.NewReader(stdin)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		err = cmd.Run()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code, err = ee.ExitCode(), nil
		}
		return out.String(), errb.String(), code, err
	}
}

// ScheduleMain runs `zn dream schedule on|off|status`.
func ScheduleMain(ctx context.Context, args []string, dir string, environ []string, stdout, stderr io.Writer) int {
	usage := func() int {
		fmt.Fprintln(stderr, "usage: zn dream schedule on [--cli <name>]|off|status")
		return 2
	}
	if len(args) == 0 {
		return usage()
	}
	main, err := cli.MainRoot(ctx, dir, environ)
	if err != nil {
		fmt.Fprintln(stderr, "dream: "+err.Error())
		return 1
	}
	if p, e := filepath.EvalSymlinks(main); e == nil {
		main = p
	}
	path := envGet(environ, "PATH")
	s := Schedule{OS: runtime.GOOS, Home: envGet(environ, "HOME"), Main: main, Path: path, CLI: envGet(environ, "ZN_CLI"),
		UID: os.Getuid(), Run: realRunner(main, path, environ, doctor.Checking(ctx, main, environ))}
	if len(args) == 3 && args[0] == "on" && args[1] == "--cli" {
		s.CLI = args[2]
	} else if len(args) != 1 {
		return usage()
	}
	var line string
	switch args[0] {
	case "on":
		line, err = s.On(ctx)
	case "off":
		line, err = s.Off(ctx)
	case "status":
		line, err = s.Status(ctx)
	default:
		return usage()
	}
	if err != nil {
		fmt.Fprintln(stderr, "dream: "+err.Error())
		return 1
	}
	fmt.Fprintln(stdout, line)
	return 0
}
