package watchcmd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/cmd/stateutil"
	"znile/internal/proc"
)

const (
	budgetRed = "go-suite-over-budget"
	// budgetCPUs is the machine the 90 s budget is measured on (f0615's G5): a smaller one is not judged (f0643 G5).
	budgetCPUs = 18
	// budgetMargin is the least time of the net's limit the budget needs left, or it is not judged (G8).
	budgetMargin = 3 * time.Minute
	// budgetLongest bounds one gobudget run: three attempts and its load wait.
	budgetLongest = 15 * time.Minute
	// budgetCommand is how a person measures the budget, from z-nile/go.
	budgetCommand = "cd z-nile/go && pickman_signal_jail -- go run ./cmd/gobudget"
)

// budgetModule is the Go module the budget is of: a worktree without it has no Go suite, and the step says nothing (as a
// round with nothing to do; porttest's watch-net golden, a fixture with fence.sh and no Go module, pins that).
const budgetModule = "z-nile/go/go.mod"

// budgetFence is the signal jail gobudget runs in: without it the budget is not judged, and the step says so.
const budgetFence = "z-nile/lib/fence.sh"

// budgetDefect is the Go suite over its 90 s budget, with gobudget's report.
func budgetDefect(report, head string) defect {
	return redDefect(defect{
		slug:  budgetRed,
		title: "Go suite over its 90 s budget",
		problem: fmt.Sprintf("`go test -count=1 ./...` in z-nile/go ran over its 90 s budget on %s, measured by gobudget on this machine:\n%s",
			head, report),
		nonGoals: "Raising the budget.",
		solution: "Cut the process starts or the test chain that made the suite slow (f0643's levers).",
		touched:  "z-nile/go",
	}, budgetCommand)
}

// budgetReport is gobudget's own lines of its output: the attempts and the slowest packages.
func budgetReport(output string) string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "gobudget:") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// budget judges the Go suite's 90 s budget after a passing round's slow tier (f0643 R26). Nothing it finds changes the
// round's exit code or its pass record: each outcome is one line, and over budget opens one defect on the newest main.
func (n *net) budget(ctx context.Context, head string) {
	if _, err := os.Stat(filepath.Join(n.wt.dir, filepath.FromSlash(budgetModule))); err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(n.wt.dir, filepath.FromSlash(budgetFence))); err != nil {
		fmt.Fprintf(n.out, "watch-net: the Go budget is not judged: %s is missing\n", budgetFence)
		return
	}
	left := n.left()
	if left < budgetMargin {
		fmt.Fprintf(n.out, "watch-net: the Go budget is not judged: %d s left of the net's limit\n", int(left.Seconds()))
		return
	}
	timeout := min(budgetLongest, left-time.Minute)
	output, code, err := n.gobudget(ctx, timeout)
	switch {
	case err != nil:
		fmt.Fprintf(n.out, "watch-net: the Go budget is not judged: %s\n", oneLine(err.Error()))
	case code == 0:
		fmt.Fprintln(n.out, "watch-net: the Go suite is within its 90 s budget")
	case code == 1 && strings.Contains(output, ": over the ") && !strings.Contains(output, ": FAILED"):
		if line := loadedLine(output); line != "" { // measured on a machine that never settled: not the suite's verdict
			fmt.Fprintf(n.out, "watch-net: the Go budget is not judged: the machine was loaded (%s)\n", line)
			return
		}
		n.overBudget(ctx, budgetReport(output), head)
	case code == 3:
		fmt.Fprintf(n.out, "watch-net: the Go budget is not judged here: %s\n", firstLine(output))
	default:
		said := firstLine(output)
		if said == "" {
			said = fmt.Sprintf("gobudget exited %d", code)
		}
		fmt.Fprintf(n.out, "watch-net: the Go budget is not judged: %s\n", said)
	}
}

// loadedLine is gobudget's line saying the load never fell below its limit during the wait and it ran anyway, or "".
func loadedLine(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "gobudget: load ") && strings.HasSuffix(line, "; running anyway") {
			return line
		}
	}
	return ""
}

// left is the time of the net's limit still to run.
func (n *net) left() time.Duration {
	if n.limit <= 0 {
		return budgetLongest + budgetMargin
	}
	return time.Duration(n.limit)*time.Second - time.Since(n.began)
}

// gobudget runs `gobudget --min-cpus 18` in the net's worktree, inside the signal jail.
func (n *net) gobudget(ctx context.Context, timeout time.Duration) (string, int, error) {
	bash, err := stateutil.LookPathInEnv("bash", n.wt.dir, n.env.Environ)
	if err != nil {
		return "", 0, err
	}
	var out bytes.Buffer
	script := fmt.Sprintf(". z-nile/lib/fence.sh && cd z-nile/go && pickman_signal_jail -- go run ./cmd/gobudget --min-cpus %d", budgetCPUs)
	res, err := proc.RunBounded(ctx, bash, []string{"-c", script}, proc.RunOptions{
		Dir: n.wt.dir, Env: n.env.Environ, Stdout: &out, Stderr: &out, Timeout: timeout,
	})
	if err != nil {
		return "", 0, err
	}
	if res.TimedOut {
		return "", 0, fmt.Errorf("gobudget ran past its %d s", int(timeout.Seconds()))
	}
	return out.String(), res.ExitCode, nil
}

// overBudget opens the budget's defect on the newest main (main may have moved while the suite and gobudget ran), once.
func (n *net) overBudget(ctx context.Context, report, head string) {
	const could = "watch-net: could not push the budget defect"
	if !n.wt.ok(ctx, "fetch", "--quiet", "origin", "main") || !n.wt.ok(ctx, "reset", "--quiet", "--hard", rebasedOnMain) {
		fmt.Fprintln(n.out, could)
		return
	}
	if openDefect(ctx, n.wt, budgetRed) {
		fmt.Fprintf(n.out, "watch-net: the Go suite is over its 90 s budget; defect %s is already open\n", budgetRed)
		return
	}
	if _, err := n.write(ctx, budgetDefect(report, head)); err != nil {
		fmt.Fprintf(n.out, "%s: %s\n", could, oneLine(err.Error()))
		return
	}
	if err := n.commit(ctx, "watch-net: the Go suite is over its 90 s budget"); err != nil {
		fmt.Fprintf(n.out, "%s: %s\n", could, oneLine(err.Error()))
		return
	}
	if pushed, err := n.push(ctx); err != nil || !pushed {
		fmt.Fprintln(n.out, could)
		return
	}
	fmt.Fprintln(n.out, "watch-net: the Go suite is over its 90 s budget; pushed a defect")
}

// firstLine is the first non-empty line of text, trimmed.
func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}
