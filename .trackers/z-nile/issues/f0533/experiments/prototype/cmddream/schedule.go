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

// The prototype's schedule (Design, Schedule): the system tools only through run, which finds a bare name on the caller's
// PATH, makes it physical, refuses inside a check run a file outside the checkout's .cache, and starts it with no context and
// no signal (a throwaway prototype starts only the fixture's fakes).

type sched struct {
	ctx                         context.Context
	main, home, path, cliName   string
	environ                     []string
	checking                    bool
	stdout, stderr              io.Writer
	label, hash, plist, logPath string
	uid                         int
}

func (s *sched) resolve(name string) (string, error) {
	var bin string
	for _, d := range filepath.SplitList(s.path) {
		p := filepath.Join(d, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			bin = p
			break
		}
	}
	if bin == "" {
		return "", fmt.Errorf("%s not found on PATH", name)
	}
	phys, err := filepath.EvalSymlinks(bin)
	if err != nil {
		return "", err
	}
	if s.checking {
		if why := doctor.OutsideCache(s.main, name, phys); why != "" {
			return "", fmt.Errorf("refusing to run %s inside a check run: only one under this checkout's .cache may start (found %s)", name, phys)
		}
	}
	return phys, nil
}

func (s *sched) run(name string, args []string, stdin string) (string, int, error) {
	phys, err := s.resolve(name)
	if err != nil {
		return "", 0, err
	}
	cmd := exec.Command(phys, args...)
	cmd.Env = s.environ
	cmd.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code, err = ee.ExitCode(), nil
	}
	return out.String(), code, err
}

func (s *sched) check(name string) error {
	_, err := s.resolve(name)
	return err
}

func xmlEsc(v string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(v)
}

func shq(v string) string { return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'" }

func (s *sched) plistText() string {
	var env strings.Builder
	env.WriteString("<key>PATH</key><string>" + xmlEsc(s.path) + "</string>")
	if s.cliName != "" {
		env.WriteString("<key>ZN_CLI</key><string>" + xmlEsc(s.cliName) + "</string>")
	}
	args := ""
	for _, a := range []string{filepath.Join(s.main, "zn"), "dream", "--since", "1d"} {
		args += "<string>" + xmlEsc(a) + "</string>"
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>` + xmlEsc(s.label) + `</string>
<key>ProgramArguments</key><array>` + args + `</array>
<key>WorkingDirectory</key><string>` + xmlEsc(s.main) + `</string>
<key>EnvironmentVariables</key><dict>` + env.String() + `</dict>
<key>StartCalendarInterval</key><dict><key>Hour</key><integer>3</integer><key>Minute</key><integer>30</integer></dict>
<key>StandardOutPath</key><string>` + xmlEsc(s.logPath) + `</string>
<key>StandardErrorPath</key><string>` + xmlEsc(s.logPath) + `</string>
</dict></plist>
`
}

func (s *sched) cronLine() string {
	cliPart := ""
	if s.cliName != "" {
		cliPart = " ZN_CLI=" + shq(s.cliName)
	}
	return fmt.Sprintf("30 3 * * * cd %s && env PATH=%s%s %s dream --since 1d >> %s 2>&1 # zn-dream %s",
		shq(s.main), shq(s.path), cliPart, shq(filepath.Join(s.main, "zn")), shq(s.logPath), s.hash)
}

// ours: the file's label and program arguments are what on writes for this main checkout.
func (s *sched) ours(text string) bool {
	want := "<key>ProgramArguments</key><array><string>" + xmlEsc(filepath.Join(s.main, "zn")) + "</string><string>dream</string>"
	return strings.Contains(text, "<key>Label</key><string>"+xmlEsc(s.label)+"</string>") && strings.Contains(text, want)
}

// Schedule runs `zn dream schedule on|off|status`.
func Schedule(ctx context.Context, args []string, dir string, environ []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: zn dream schedule on [--cli <name>]|off|status")
		return 2
	}
	main, err := cli.MainRoot(ctx, dir, environ)
	if err != nil {
		fmt.Fprintln(stderr, "dream: "+err.Error())
		return 1
	}
	if p, e := filepath.EvalSymlinks(main); e == nil {
		main = p
	}
	sum := sha256.Sum256([]byte(main))
	s := &sched{ctx: ctx, main: main, home: envGet(environ, "HOME"), path: envGet(environ, "PATH"), environ: environ,
		checking: doctor.Checking(ctx, main, environ), stdout: stdout, stderr: stderr, uid: os.Getuid(),
		hash: hex.EncodeToString(sum[:])[:12], cliName: envGet(environ, "ZN_CLI")}
	s.label = "dev.z-nile.dream." + s.hash
	s.plist = filepath.Join(s.home, "Library", "LaunchAgents", s.label+".plist")
	s.logPath = filepath.Join(main, ".cache", "dream", "schedule.log")
	if len(args) == 3 && args[0] == "on" && args[1] == "--cli" {
		s.cliName = args[2]
	} else if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: zn dream schedule on [--cli <name>]|off|status")
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "dream: "+err.Error()); return 1 }
	switch runtime.GOOS {
	case "darwin":
		domain, svc := fmt.Sprintf("gui/%d", s.uid), fmt.Sprintf("gui/%d/%s", s.uid, s.label)
		cur, readErr := os.ReadFile(s.plist)
		switch args[0] {
		case "on":
			if err := s.check("launchctl"); err != nil {
				return fail(err)
			}
			if readErr == nil && !s.ours(string(cur)) {
				return fail(fmt.Errorf("%s is not a job zn dream installed: left as it is", s.plist))
			}
			if err := os.MkdirAll(filepath.Dir(s.plist), 0o755); err != nil {
				return fail(err)
			}
			if err := fsx.ReplaceFile(s.plist, []byte(s.plistText()), 0o644); err != nil {
				return fail(err)
			}
			_, _, _ = s.run("launchctl", []string{"bootout", svc}, "")
			if out, code, err := s.run("launchctl", []string{"bootstrap", domain, s.plist}, ""); err != nil || code != 0 {
				_ = os.Remove(s.plist)
				return fail(fmt.Errorf("launchctl bootstrap failed: %s", strings.TrimSpace(out)))
			}
			fmt.Fprintf(stdout, "schedule: on (%s, daily 03:30, %s)\n", s.label, s.plist)
		case "off":
			if readErr != nil {
				fmt.Fprintln(stdout, "schedule: off (nothing installed)")
				return 0
			}
			if !s.ours(string(cur)) {
				return fail(fmt.Errorf("%s is not a job zn dream installed: left as it is", s.plist))
			}
			if _, _, err := s.run("launchctl", []string{"bootout", svc}, ""); err != nil {
				return fail(err)
			}
			if err := os.Remove(s.plist); err != nil {
				return fail(err)
			}
			fmt.Fprintln(stdout, "schedule: off")
		case "status":
			if readErr != nil {
				fmt.Fprintln(stdout, "schedule: off")
				return 0
			}
			_, code, err := s.run("launchctl", []string{"print", svc}, "")
			if err != nil {
				return fail(err)
			}
			st := "loaded"
			if code != 0 {
				st = "not loaded"
			}
			fmt.Fprintf(stdout, "schedule: on (%s, daily 03:30, %s; %s)\n", s.label, s.plist, st)
		default:
			fmt.Fprintln(stderr, "usage: zn dream schedule on [--cli <name>]|off|status")
			return 2
		}
	case "linux":
		out, code, err := s.run("crontab", []string{"-l"}, "")
		if err != nil {
			return fail(err)
		}
		if code != 0 {
			out = ""
		}
		var others []string
		ours := ""
		for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			if strings.HasSuffix(l, "# zn-dream "+s.hash) {
				ours = l
			} else if l != "" {
				others = append(others, l)
			}
		}
		write := func(lines []string) error {
			text := strings.Join(lines, "\n")
			if text != "" {
				text += "\n"
			}
			_, code, err := s.run("crontab", []string{"-"}, text)
			if err == nil && code != 0 {
				err = fmt.Errorf("crontab - exited %d", code)
			}
			return err
		}
		switch args[0] {
		case "on":
			if err := write(append(others, s.cronLine())); err != nil {
				return fail(err)
			}
			fmt.Fprintf(stdout, "schedule: on (crontab, daily 03:30, # zn-dream %s)\n", s.hash)
		case "off":
			if ours == "" {
				fmt.Fprintln(stdout, "schedule: off (nothing installed)")
				return 0
			}
			if err := write(others); err != nil {
				return fail(err)
			}
			fmt.Fprintln(stdout, "schedule: off")
		case "status":
			if ours == "" {
				fmt.Fprintln(stdout, "schedule: off")
			} else {
				fmt.Fprintf(stdout, "schedule: on (crontab, daily 03:30, # zn-dream %s)\n", s.hash)
			}
		}
	default:
		fmt.Fprintln(stderr, "dream: schedule is supported on macOS (launchd) and Linux (cron)")
		return 1
	}
	return 0
}
