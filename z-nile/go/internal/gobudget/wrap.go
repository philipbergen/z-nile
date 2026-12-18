package gobudget

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Wrap runs argv[0] with argv[1:] on the given standard streams, waits for it, appends one CPU line to log (its current
// folder, then its user and system seconds, tab-separated) and returns the program's exit code. It is gobudget's
// `--wrap`, which `go test -exec` runs once per test binary; it sends no signal. A program that cannot start is an error
// (exit code 1).
func Wrap(log string, argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if log == "" || len(argv) == 0 {
		return 2, errors.New("gobudget: --wrap needs a log file and a program")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return 1, fmt.Errorf("gobudget: --wrap: %v", err)
	}
	code := 0
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
		if code < 0 { // ended by a signal: report it the way a shell does
			code = 128 + signalNumber(cmd.ProcessState)
		}
		wd, _ := os.Getwd()
		line := fmt.Sprintf("%s\t%.3f\t%.3f\n", wd, cmd.ProcessState.UserTime().Seconds(), cmd.ProcessState.SystemTime().Seconds())
		f, ferr := os.OpenFile(log, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
		if ferr != nil {
			return code, fmt.Errorf("gobudget: --wrap: %v", ferr)
		}
		_, werr := f.WriteString(line) // one write: test binaries running side by side never interleave a line
		cerr := f.Close()
		if werr != nil || cerr != nil {
			return code, fmt.Errorf("gobudget: --wrap: could not append to %s", log)
		}
	}
	return code, nil
}

// ImportPathOf names the package whose source folder is dir, from the go.mod found at or above it ("" when none is).
func ImportPathOf(dir string) string {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if b, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil {
			mod := modulePath(string(b))
			if mod == "" {
				return ""
			}
			rel, err := filepath.Rel(d, dir)
			if err != nil {
				return ""
			}
			if rel == "." {
				return mod
			}
			return mod + "/" + filepath.ToSlash(rel)
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

// signalNumber is the signal that ended the process, or 0.
func signalNumber(ps *os.ProcessState) int {
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return int(ws.Signal())
	}
	return 0
}

func modulePath(gomod string) string {
	for _, l := range strings.Split(gomod, "\n") {
		l = strings.TrimSpace(l)
		if rest, ok := strings.CutPrefix(l, "module"); ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t') {
			return strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	return ""
}
