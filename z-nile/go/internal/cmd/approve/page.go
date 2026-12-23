package approve

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"znile/internal/cmd/stateutil"
	"znile/internal/explainer"
	zntmp "znile/internal/tmp"
)

// OpenBrowser opens path in the system browser using open (macOS) or xdg-open (Linux)
// with a bounded 15-second timeout under ctx and env.
func OpenBrowser(ctx context.Context, env []string, path string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, opener, path)
	if len(env) > 0 {
		cmd.Env = env
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	return nil
}

// ReadTTYLine reads a single trimmed line from /dev/tty.
// It returns ("", false) when /dev/tty cannot be opened or hits EOF without input.
func ReadTTYLine() (string, bool) {
	f, err := os.Open("/dev/tty")
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReader(f)
	line, err := r.ReadString('\n')
	if err != nil && line == "" {
		return "", false
	}
	return strings.TrimSpace(line), true
}

// WarnPageNotOnMain warns when page on disk differs from or is missing on origin/main.
// When hasMain is false it notes main keeps no page; when hasMain is true and mainBody
// differs from localBody it notes main keeps the old page. Identical pages emit nothing.
func WarnPageNotOnMain(warn func(format string, args ...any), page, localBody, mainBody string, hasMain bool) {
	if !hasMain {
		warn("warning: %s is not on origin/main as it is here (origin/main keeps no page)", page)
		return
	}
	if localBody != mainBody {
		warn("warning: %s is not on origin/main as it is here (origin/main keeps the old page)", page)
	}
}

// confirmExplainer opens pageAbs in the browser (warning only on failure), prompts inline for y/N,
// and refuses anything other than case-insensitive "y" or "yes".
func (w *work) confirmExplainer(pageAbs, hash string) error {
	openFn := w.opts.OpenPage
	if openFn == nil {
		openFn = func(p string) error { return OpenBrowser(w.ctx, w.env.Environ, p) }
	}
	if oerr := openFn(pageAbs); oerr != nil {
		w.warn("warning: could not open %s: %s", pageAbs, oerr)
	} else {
		w.say("%s: opened its explainer page, %s", w.id, pageAbs)
	}
	fmt.Fprintf(w.env.Stdout, "Approve %s, contract %.12s? [y/N] ", w.id, hash)
	var ans string
	var gotAns bool
	if w.opts.ReadTerminal != nil {
		ans = strings.TrimSpace(w.opts.ReadTerminal())
		gotAns = ans != ""
	} else {
		ans, gotAns = ReadTTYLine()
	}
	if !gotAns {
		return stateutil.CLIFailf("%s: not approved (no answer); nothing recorded", w.id)
	}
	if !explainer.Accepts(ans, gotAns) {
		return stateutil.CLIFailf("%s: not approved (%s); nothing recorded", w.id, ans)
	}
	return nil
}

// confirmExplainerHTML validates html against hash and touched, writes it to a temporary .html file
// under <repoRoot>/.cache/.tmp/, opens it, prompts [y/N], and removes the temp file before returning.
func (w *work) confirmExplainerHTML(html, page, hash string, touched []string, hasPage bool) error {
	var problems []string
	if !hasPage {
		problems = []string{explainer.MissingProblem(page, hash)}
	} else {
		problems = explainer.Check(html, page, hash, touched)
	}
	if len(problems) > 0 {
		for _, p := range problems {
			w.warn("%s", p)
		}
		return stateutil.CLIFailf("%s: the explainer page does not hold: %s", w.id, strings.Join(problems, "; "))
	}
	tmpBase, err := zntmp.Root(w.env.RepoRoot)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(tmpBase, 0o755); err != nil {
		return err
	}
	tmpPath := tmpBase + "/explainer-" + w.id + ".html"
	if err := os.WriteFile(tmpPath, []byte(html), 0o600); err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmpPath) }()
	return w.confirmExplainer(tmpPath, hash)
}
