package talk

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"znile/internal/cmd/guardutil"
)

const (
	talkUsage   = "usage: zn talk <address> [--check] [--window] [--cli <name>] [--note-file FILE] [--dry-run]"
	maxNoteFile = 4096
)

var fileSeq atomic.Uint64

// Deps holds injectable edge dependencies for Run (defaults to real OS operations when nil).
type Deps struct {
	GOOS     string
	LookPath func(string) (string, error)
	Exec     func(ctx context.Context, dir string, argv []string, env []string, stdin io.Reader, stdout, stderr io.Writer) error
}

// Run executes `zn talk` and returns the process exit code (0 ok, 1 missing/runtime error, 2 usage/validation error).
func Run(ctx context.Context, env guardutil.Env, args []string, deps Deps) int {
	env = env.Normalized()
	checkOnly := false
	window := false
	dryRun := false
	cliFlag := ""
	noteFile := ""
	var pos []string

	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--help" || a == "-h":
			fmt.Fprintln(env.Stdout, talkUsage)
			return 0
		case a == "--check":
			checkOnly = true
		case a == "--window":
			window = true
		case a == "--dry-run":
			dryRun = true
		case a == "--cli":
			if i+1 >= len(args) {
				fmt.Fprintln(env.Stderr, "talk: --cli requires a value")
				return 2
			}
			i++
			cliFlag = args[i]
		case strings.HasPrefix(a, "--cli="):
			cliFlag = strings.TrimPrefix(a, "--cli=")
		case a == "--note-file":
			if i+1 >= len(args) {
				fmt.Fprintln(env.Stderr, "talk: --note-file requires a path")
				return 2
			}
			i++
			noteFile = args[i]
		case strings.HasPrefix(a, "--note-file="):
			noteFile = strings.TrimPrefix(a, "--note-file=")
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(env.Stderr, "talk: unknown flag %q\n%s\n", a, talkUsage)
			return 2
		default:
			pos = append(pos, a)
		}
	}

	if len(pos) != 1 {
		fmt.Fprintf(env.Stderr, "talk: expected exactly one address\n%s\n", talkUsage)
		return 2
	}
	addr, err := ParseAddress(pos[0])
	if err != nil {
		fmt.Fprintf(env.Stderr, "talk: %v\n", err)
		return 2
	}

	cfg, err := guardutil.Walk(env.RepoRoot, env.RelCwd)
	if err != nil {
		fmt.Fprintf(env.Stderr, "talk: %v\n", err)
		return 2
	}

	if checkOnly {
		if _, err := ResolveHarness(cfg, cliFlag); err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 2
		}
		if err := CheckExists(ctx, env, addr); err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 1
		}
		return 0
	}

	spec, err := ResolveHarness(cfg, cliFlag)
	if err != nil {
		fmt.Fprintf(env.Stderr, "talk: %v\n", err)
		return 2
	}

	if err := CheckExists(ctx, env, addr); err != nil {
		fmt.Fprintf(env.Stderr, "talk: %v\n", err)
		return 1
	}

	if dryRun {
		sections, err := CollectContext(ctx, env, addr)
		if err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 1
		}
		note := ""
		if noteFile != "" {
			n, err := readNoteFile(noteFile, false)
			if err != nil {
				fmt.Fprintf(env.Stderr, "talk: %v\n", err)
				return 2
			}
			note = n
		}
		prompt, err := BuildPrompt(addr, "/dev/null", note)
		if err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 2
		}
		argv, err := BuildCLIArgv(spec, env.RepoRoot, prompt)
		if err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 2
		}
		names := make([]string, 0, len(sections))
		for _, s := range sections {
			names = append(names, s.Heading)
		}
		out := map[string]any{
			"address":          FormatAddress(addr),
			"kind":             string(addr.Kind),
			"cli":              spec.CLI,
			"model":            spec.Model,
			"effort":           spec.Effort,
			"terminal":         spec.Terminal,
			"argv":             argv,
			"context_sections": names,
		}
		enc, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 1
		}
		fmt.Fprintln(env.Stdout, string(enc))
		return 0
	}

	stateDir := resolveStateDir(env.RepoRoot, env.Environ)
	talkDir := filepath.Join(stateDir, "talk")

	goos := deps.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	lookPath := deps.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	execFn := deps.Exec
	if execFn == nil {
		execFn = realExec
	}

	if window {
		return runWindow(ctx, env, addr, spec, talkDir, noteFile, cliFlag, goos, lookPath, execFn)
	}

	note := ""
	if noteFile != "" {
		n, err := readNoteFile(noteFile, true)
		if err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 2
		}
		note = n
	}

	sections, err := CollectContext(ctx, env, addr)
	if err != nil {
		fmt.Fprintf(env.Stderr, "talk: %v\n", err)
		return 1
	}
	if err := ensureTalkDir(talkDir); err != nil {
		fmt.Fprintf(env.Stderr, "talk: %v\n", err)
		return 1
	}
	ctxPath, err := writePrivateFile(talkDir, "ctx-", ".md", []byte(RenderContextPack(addr, sections)), 0o600)
	if err != nil {
		fmt.Fprintf(env.Stderr, "talk: %v\n", err)
		return 1
	}
	prompt, err := BuildPrompt(addr, ctxPath, note)
	if err != nil {
		fmt.Fprintf(env.Stderr, "talk: %v\n", err)
		return 2
	}
	argv, err := BuildCLIArgv(spec, env.RepoRoot, prompt)
	if err != nil {
		fmt.Fprintf(env.Stderr, "talk: %v\n", err)
		return 2
	}
	stdin := env.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	if err := execFn(ctx, env.RepoRoot, argv, env.Environ, stdin, env.Stdout, env.Stderr); err != nil {
		fmt.Fprintf(env.Stderr, "talk: failed to launch %s: %v\n", spec.CLI, err)
		return 1
	}
	return 0
}

func runWindow(
	ctx context.Context,
	env guardutil.Env,
	addr Address,
	spec HarnessSpec,
	talkDir, noteFile, cliFlag, goos string,
	lookPath func(string) (string, error),
	execFn func(context.Context, string, []string, []string, io.Reader, io.Writer, io.Writer) error,
) int {
	if err := SafePath(env.RepoRoot); err != nil {
		fmt.Fprintf(env.Stderr, "talk: invalid repo root: %v\n", err)
		return 2
	}
	if noteFile != "" {
		if err := SafePath(noteFile); err != nil {
			fmt.Fprintf(env.Stderr, "talk: invalid note file path: %v\n", err)
			return 2
		}
		if _, err := readNoteFile(noteFile, false); err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 2
		}
	}
	if goos == "darwin" {
		script, err := BuildCommandScript(env.RepoRoot, addr, noteFile, cliFlag)
		if err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 2
		}
		if err := ensureTalkDir(talkDir); err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 1
		}
		scriptPath, err := writePrivateFile(talkDir, "", ".command", []byte(script), 0o700)
		if err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 1
		}
		argv, err := MacOpenArgv(spec.Terminal, scriptPath)
		if err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			return 2
		}
		if err := execFn(ctx, env.RepoRoot, argv, env.Environ, nil, env.Stdout, env.Stderr); err != nil {
			_ = os.Remove(scriptPath)
			fmt.Fprintf(env.Stderr, "talk: failed to open %s: %v\n", spec.Terminal, err)
			fmt.Fprintln(env.Stdout, CommandText(addr))
			return 1
		}
		return 0
	}
	if goos == "linux" {
		znBin := filepath.Join(env.RepoRoot, "zn")
		if exe, err := os.Executable(); err == nil && exe != "" {
			if SafePath(exe) == nil {
				znBin = exe
			}
		}
		argv, err := LinuxTerminalArgv(lookPath, znBin, env.RepoRoot, addr, noteFile, cliFlag)
		if err != nil {
			fmt.Fprintf(env.Stderr, "talk: %v\n", err)
			fmt.Fprintln(env.Stdout, CommandText(addr))
			return 1
		}
		if err := execFn(ctx, env.RepoRoot, argv, env.Environ, nil, env.Stdout, env.Stderr); err != nil {
			fmt.Fprintf(env.Stderr, "talk: failed to launch terminal: %v\n", err)
			fmt.Fprintln(env.Stdout, CommandText(addr))
			return 1
		}
		return 0
	}
	fmt.Fprintf(env.Stderr, "talk: --window is unsupported on %s; run the command below\n", goos)
	fmt.Fprintln(env.Stdout, CommandText(addr))
	return 1
}

func ensureTalkDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return fmt.Errorf("%s must be a real directory, not a symlink", dir)
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if ok && int(sys.Uid) != os.Getuid() {
		return fmt.Errorf("%s must be owned by current user", dir)
	}
	if st.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func randHex8() string {
	var buf [4]byte
	_, _ = rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}

func writePrivateFile(dir, prefix, suffix string, data []byte, perm os.FileMode) (string, error) {
	seq := fileSeq.Add(1)
	name := fmt.Sprintf("%s%d-%d-%s%s", prefix, time.Now().UnixNano(), seq, randHex8(), suffix)
	p := filepath.Join(dir, name)
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, perm)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(p)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(p)
		return "", err
	}
	if err := os.Chmod(p, perm); err != nil {
		_ = os.Remove(p)
		return "", err
	}
	return p, nil
}

func readNoteFile(path string, deleteAfter bool) (string, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", fmt.Errorf("cannot open --note-file %q (symlinks and unreadable files are refused): %w", path, err)
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return "", fmt.Errorf("--note-file %q must be a regular file", path)
	}
	buf, err := io.ReadAll(io.LimitReader(f, maxNoteFile+1))
	_ = f.Close()
	if deleteAfter {
		_ = os.Remove(path)
	}
	if err != nil {
		return "", fmt.Errorf("cannot read --note-file %q: %w", path, err)
	}
	if len(buf) > maxNoteFile {
		return "", fmt.Errorf("--note-file %q exceeds %d bytes", path, maxNoteFile)
	}
	return ValidateNote(string(buf))
}

func realExec(ctx context.Context, dir string, argv, env []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(argv) == 0 {
		return fmt.Errorf("empty command argv")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}
