package board

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/stateutil"
	cmdstats "znile/internal/cmd/stats"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/store"
)

const (
	usageLine = "usage: board [--out PATH] [-O] [--published]  (an --out path can't start with -; write ./-x for such a file)"
	// gitLimit bounds the git reads of one build: a first read of a long history takes longer than a command's usual limit.
	gitLimit = 5 * time.Minute
	pagePath = ".cache/board.html"
)

// Deps are what the board asks of packages that import it.
type Deps struct {
	// RefreshApprovals writes the approval facts of every project; nil: they are left as they are.
	RefreshApprovals func(ctx context.Context, env guardutil.Env, mainRoot string) error
}

// BuildHTML builds the page of the checkout mainRoot and the model it was made from; dropped lists the documents the model leaves out.
func BuildHTML(ctx context.Context, env guardutil.Env, mainRoot string, deps Deps) (page string, m *Model, dropped []livefacts.Dropped, err error) {
	page, m, dropped, _, err = buildHTMLWithSnapshot(ctx, env, mainRoot, deps)
	return page, m, dropped, err
}

func buildHTMLWithSnapshot(ctx context.Context, env guardutil.Env, mainRoot string, deps Deps) (page string, m *Model, dropped []livefacts.Dropped, snap *store.Snapshot, err error) {
	pageBytes, m, dropped, snap, err := buildHTMLBytesWithSnapshot(ctx, env, mainRoot, deps)
	if err != nil {
		return "", nil, nil, nil, err
	}
	return string(pageBytes), m, dropped, snap, nil
}

func buildHTMLBytesWithSnapshot(ctx context.Context, env guardutil.Env, mainRoot string, _ Deps) (page []byte, m *Model, dropped []livefacts.Dropped, snap *store.Snapshot, err error) {
	ctx, cancel := context.WithTimeout(ctx, gitLimit)
	defer cancel()
	marked, err := os.ReadFile(filepath.Join(mainRoot, filepath.FromSlash(MarkedPath)))
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if err := CheckMarked(string(marked)); err != nil {
		return nil, nil, nil, nil, err
	}
	template, err := readTemplate(mainRoot)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	env.RepoRoot = mainRoot
	m, dropped, snap, err = collectWithSnapshot(ctx, env)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	page, err = RenderBytes(m, template, string(marked))
	return page, m, dropped, snap, err
}

// BuildPublishedHTML builds the published board page with model.published set to true and local live daemon data omitted.
func BuildPublishedHTML(ctx context.Context, env guardutil.Env, mainRoot string, _ Deps) (page string, m *Model, dropped []livefacts.Dropped, err error) {
	ctx, cancel := context.WithTimeout(ctx, gitLimit)
	defer cancel()
	marked, err := os.ReadFile(filepath.Join(mainRoot, filepath.FromSlash(MarkedPath)))
	if err != nil {
		return "", nil, nil, err
	}
	if err := CheckMarked(string(marked)); err != nil {
		return "", nil, nil, err
	}
	template, err := readTemplate(mainRoot)
	if err != nil {
		return "", nil, nil, err
	}
	env.RepoRoot = mainRoot
	m, dropped, err = collect(ctx, env)
	if err != nil {
		return "", nil, nil, err
	}
	m.Published = true
	m.Live = nil
	page, err = Render(m, template, string(marked))
	return page, m, dropped, err
}

// WriteMainBoardHTMLBytes replaces the main checkout's .cache/board.html whole. It makes .cache when it is missing and refuses one that is a
// link or a file.
func WriteMainBoardHTMLBytes(mainRoot string, page []byte) error {
	cache := filepath.Join(mainRoot, ".cache")
	st, err := os.Lstat(cache)
	if errors.Is(err, fs.ErrNotExist) {
		err = os.MkdirAll(cache, 0o755)
	} else if err == nil && !st.IsDir() {
		err = fmt.Errorf("%s is not a folder", cache)
	}
	if err != nil {
		return err
	}
	return fsx.ReplaceFile(filepath.Join(mainRoot, filepath.FromSlash(pagePath)), page, 0o644)
}

// WriteMainBoardHTML replaces the main checkout's .cache/board.html whole. It makes .cache when it is missing and refuses one that is a
// link or a file.
func WriteMainBoardHTML(mainRoot, page string) error {
	return WriteMainBoardHTMLBytes(mainRoot, []byte(page))
}

func firstLine(err error) string {
	line, _, _ := strings.Cut(strings.TrimSpace(err.Error()), "\n")
	return line
}

// headShort returns the short commit the tracker was read at, "" when git cannot say.
func headShort(ctx context.Context, env guardutil.Env, root string) string {
	return strings.TrimSpace(gitText(ctx, root, env.Environ, "rev-parse", "--short", "HEAD"))
}

// What a refresh that failed is said with; each takes the first line of the error.
const (
	// WarnPage is for the page.
	WarnPage = "board: could not rebuild (%s)"
	// WarnApprovals is for approvals.json.
	WarnApprovals = "approval facts not refreshed (%s): the app's Approvals view keeps showing the earlier facts"
	// WarnThemes is for themes.json.
	WarnThemes = "theme facts not written (%s): the app's themes view keeps showing the earlier facts, with the time they were made"
	// WarnUnits is for units.json.
	WarnUnits = "units index not written (%s): the app's ids stay links to what the earlier index held, with the time it was made"
	// WarnQueue is for queue.json.
	WarnQueue = "queue facts not written (%s): the app's queue view keeps showing the earlier facts, with the time they were made"
)

// Warn says on stderr that a refresh failed, in one of the Warn forms: the earlier file stays, and nothing else fails for it.
func Warn(env guardutil.Env, form string, err error) {
	fmt.Fprintf(env.Stderr, "warning: "+form+"\n", firstLine(err))
}

// refreshFacts writes the approvals, themes and units facts of the main checkout, in that order: the themes facts count what the
// approval facts list. A fact that cannot be written leaves the earlier one, with its time, and says so; it fails nothing.
func refreshFacts(ctx context.Context, env guardutil.Env, mainRoot string, m *Model, dropped []livefacts.Dropped, deps Deps) {
	if livefacts.LiveDir(mainRoot, env.Environ) == "" {
		return
	}
	if deps.RefreshApprovals != nil {
		if err := deps.RefreshApprovals(ctx, env, mainRoot); err != nil {
			Warn(env, WarnApprovals, err)
		}
	}
	model, commit := m.trackerModel(dropped), headShort(ctx, env, mainRoot)
	if err := livefacts.RefreshThemes(ctx, env, mainRoot, model, commit); err != nil {
		Warn(env, WarnThemes, err)
	}
	if err := livefacts.RefreshUnits(ctx, env, mainRoot, model, commit); err != nil {
		Warn(env, WarnUnits, err)
	}
	if err := livefacts.RefreshQueue(ctx, env, mainRoot, commit); err != nil {
		Warn(env, WarnQueue, err)
	}
}

// RefreshMainCheckout rebuilds the main checkout's page and the live facts from one read of its tracker. Only the page's own failure is
// an error.
func RefreshMainCheckout(ctx context.Context, env guardutil.Env, mainRoot string, deps Deps) error {
	env = env.Normalized()
	env.RepoRoot = mainRoot
	pageBytes, m, dropped, snap, err := buildHTMLBytesWithSnapshot(ctx, env, mainRoot, deps)
	if err != nil {
		return err
	}
	if err := WriteMainBoardHTMLBytes(mainRoot, pageBytes); err != nil {
		return err
	}
	pageBytes = nil
	refreshFacts(store.WithSnapshot(ctx, snap), env, mainRoot, m, dropped, deps)
	return nil
}

// RefreshThemes writes the themes facts of the main checkout, whose tracker was read at commit.
func RefreshThemes(ctx context.Context, env guardutil.Env, mainRoot, commit string) error {
	return refreshOne(ctx, env, mainRoot, commit, livefacts.RefreshThemes)
}

// RefreshUnits writes the units index of the main checkout, whose tracker was read at commit.
func RefreshUnits(ctx context.Context, env guardutil.Env, mainRoot, commit string) error {
	return refreshOne(ctx, env, mainRoot, commit, livefacts.RefreshUnits)
}

func refreshOne(
	ctx context.Context, env guardutil.Env, mainRoot, commit string,
	write func(context.Context, guardutil.Env, string, livefacts.TrackerModel, string) error,
) error {
	env = env.Normalized()
	env.RepoRoot = mainRoot
	if livefacts.LiveDir(mainRoot, env.Environ) == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, gitLimit)
	defer cancel()
	m, dropped, err := collect(ctx, env)
	if err != nil {
		return err
	}
	return write(ctx, env, mainRoot, m.trackerModel(dropped), commit)
}

// RefreshThemesAndUnits writes the themes and units facts of the main checkout from a fresh read of its tracker, without the page and
// without touching the approval facts.
func RefreshThemesAndUnits(ctx context.Context, env guardutil.Env, mainRoot string) error {
	env = env.Normalized()
	env.RepoRoot = mainRoot
	if livefacts.LiveDir(mainRoot, env.Environ) == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, gitLimit)
	defer cancel()
	m, dropped, err := collect(ctx, env)
	if err != nil {
		return err
	}
	refreshFacts(ctx, env, mainRoot, m, dropped, Deps{})
	return nil
}

// openPage shows the page with the platform's opener.
func openPage(ctx context.Context, env guardutil.Env, path string) (opener string, err error) {
	opener = "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	cmd, err := stateutil.CommandInEnv(ctx, env.RepoRoot, env.Environ, opener, path)
	if err != nil {
		return opener, err
	}
	var exit *exec.ExitError
	if err := cmd.Run(); errors.As(err, &exit) {
		return opener, fmt.Errorf("exit %d", exit.ExitCode())
	} else if err != nil {
		return opener, err
	}
	return opener, nil
}

// Run executes `./zn board`: it writes the page and says where, refreshes the live facts when this is the main checkout (a worktree's
// tracker is a branch's, never the app's), and opens the page unless -O says not to.
func Run(ctx context.Context, env guardutil.Env, args []string, deps Deps) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	env = env.Normalized()
	if err := run(ctx, env, args, deps); err != nil {
		return stateutil.WriteErr(env.Stderr, "board", err)
	}
	return 0
}

func run(ctx context.Context, env guardutil.Env, args []string, deps Deps) error {
	pos, opts := cli.ParseFlags(args, nil)
	out := pagePath
	if given := opts["--out"]; len(given) > 0 {
		out = given[0]
	}
	if len(pos) > 0 || out == "" || strings.HasPrefix(out, "-") {
		return stateutil.CLIFail(usageLine)
	}
	_, open := opts["--open"]
	_, only := opts["-O"]
	_, published := opts["--published"]
	if open && only {
		return stateutil.CLIFail("board: --open and -O contradict each other (the page opens by default; -O only writes it)")
	}
	if !filepath.IsAbs(out) {
		out = env.RepoRoot + "/" + out // a relative path is the repository's, whatever folder zn was run from
	}
	var (
		page    string
		m       *Model
		dropped []livefacts.Dropped
		err     error
	)
	if published {
		page, m, dropped, err = BuildPublishedHTML(ctx, env, env.RepoRoot, deps)
	} else {
		var snap *store.Snapshot
		page, m, dropped, snap, err = buildHTMLWithSnapshot(ctx, env, env.RepoRoot, deps)
		if err == nil {
			ctx = store.WithSnapshot(ctx, snap)
		}
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := fsx.ReplaceFile(out, []byte(page), 0o644); err != nil {
		return err
	}
	if main, err := cli.InMainCheckout(ctx, env.RepoRoot, env.Environ); err == nil && main { // a tree with no git has no main checkout
		refreshFacts(ctx, env, env.RepoRoot, m, dropped, deps)
		_, _ = cmdstats.RefreshFacts(ctx, env)
	}
	fmt.Fprintln(env.Stdout, out)
	if only {
		return nil
	}
	if opener, err := openPage(ctx, env, out); err != nil {
		fmt.Fprintf(env.Stderr, "warning: could not open %s with %s; the page is written\n", out, opener)
	}
	return nil
}
