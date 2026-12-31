// Package who implements the native Go handler for `./zn who` and its batched mainline history reader.
package who

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/store"
)

var (
	whoSideSHARe = regexp.MustCompile(`^@@([0-9a-fA-F]+)$`)
)

// Run executes `./zn who` and returns its CLI exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := run(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "who", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, args []string) error {
	pos, _ := cli.ParseFlags(args, nil)
	if len(pos) == 0 || !(store.IsIssueID(pos[0]) || store.IsRaftID(pos[0])) {
		return stateutil.CLIFail("usage: who <id>")
	}
	id := pos[0]
	tr, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	item, err := tr.Find(id)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if item == nil {
		return stateutil.CLIFailf("who: no such tracker item: %s", id)
	}
	head := Head(ctx, e.RepoRoot, e.Environ)
	commits, mark, why := Life(ctx, e.RepoRoot, e.Environ, id, head)
	if why != "" {
		return stateutil.CLIFailf("who: %s", why)
	}

	var rows []stateutil.ProvenanceRow
	recRel := item.Dir + "/provenance.md"
	recAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(recRel))
	if guardutil.IsFile(recAbs) {
		raw, rerr := os.ReadFile(recAbs)
		if rerr != nil {
			return stateutil.CLIFailf("who: %s: %s", recRel, rerr.Error())
		}
		parsed, perr := stateutil.ParseProvenance(string(raw))
		if perr != nil {
			return stateutil.CLIFailf("who: %s: %s", recRel, perr.Error())
		}
		rows = parsed
	}
	lifeCut := ""
	if docRaw, derr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(item.Doc))); derr == nil {
		lifeCut = strings.TrimSpace(cli.LenientFront(string(docRaw))["created"])
	}
	if busRecs, berr := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false); berr == nil {
		if rec, ok := busRecs[id]; ok {
			for _, u := range rec.Unblocked {
				if lifeCut != "" && u.When != "" && len(u.When) >= len(lifeCut) && u.When[:len(lifeCut)] < lifeCut {
					continue
				}
				rows = append(rows, stateutil.ProvenanceRow{
					When:  u.When,
					Event: "unblocked",
					Actor: u.Actor,
				})
			}
		}
	}

	var spendRefs []stateutil.SpendRef
	if item.Kind == store.KindIssue {
		loaded, serr := SpendOfWithBus(ctx, e.RepoRoot, e.Environ, id, item.Dir, lifeCut)
		if serr != nil {
			return stateutil.CLIFailf("who: %s", serr.Error())
		}
		spendRefs = loaded
	}

	people := People(ctx, e.RepoRoot, e.Environ, head)
	fronts := Fronts(ctx, e.RepoRoot, e.Environ, commits, nil)
	entries := Entries(commits, people, rows, spendRefs, fronts, mark)
	for _, entry := range entries {
		fmt.Fprintln(e.Stdout, stateutil.FormatLine(entry))
	}
	return nil
}

// Want reports whether filename name is tracked by `who` (item document or provenance.md).
func Want(name string) bool {
	return guardutil.IsDoc(name) || name == "provenance.md"
}

// Head returns "origin/main" when present in dir, else "HEAD".
func Head(ctx context.Context, dir string, env []string) string {
	if _, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "--verify", "-q", "origin/main"); err == nil && code == 0 {
		return "origin/main"
	}
	return "HEAD"
}

// People returns the lower-cased set of every commit author email on head in dir.
func People(ctx context.Context, dir string, env []string, head string) map[string]bool {
	out := make(map[string]bool)
	stdout, _, code, err := cli.GitRun(ctx, dir, env, "log", "--format=%ae", head)
	if err != nil || code != 0 {
		return out
	}
	for _, line := range strings.Split(stdout, "\n") {
		if line != "" {
			out[strings.ToLower(line)] = true
		}
	}
	return out
}

// FrontOfBytes extracts status and raft frontmatter from body's leading `---\n...\n---` block without copying the markdown body to string.
func FrontOfBytes(body []byte) stateutil.Front {
	open := []byte("---\n")
	if !bytes.HasPrefix(body, open) {
		return stateutil.Front{}
	}
	rest := body[len(open):]
	if bytes.Equal(rest, []byte("---")) || bytes.HasPrefix(rest, open) {
		return stateutil.Front{}
	}
	closeDelim := []byte("\n---")
	search := rest
	offset := 0
	for {
		idx := bytes.Index(search, closeDelim)
		if idx < 0 {
			return stateutil.Front{}
		}
		after := idx + len(closeDelim)
		if after == len(search) || search[after] == '\n' {
			block := string(body[:len(open)+offset+after])
			fm := cli.LenientFront(block)
			return stateutil.Front{
				Status: fm["status"],
				Raft:   fm["raft"],
			}
		}
		offset += idx + 1
		search = rest[offset:]
	}
}

// Fronts returns status and raft frontmatter keyed `<sha>:<path>` for every non-deleted document commit in commits.
func Fronts(ctx context.Context, dir string, env []string, commits []guardutil.Commit, blobs map[string]string) map[string]stateutil.Front {
	specs := make([]string, 0)
	seen := make(map[string]bool)
	for _, c := range commits {
		key := c.SHA + ":" + c.Path
		if c.Doc && c.Status != "D" && !seen[key] && !strings.HasSuffix(c.Path, "/provenance.md") {
			seen[key] = true
			specs = append(specs, key)
		}
	}
	out := make(map[string]stateutil.Front, len(specs))
	if len(specs) == 0 {
		return out
	}
	read := blobs
	if read == nil {
		fetched, err := guardutil.BatchBlobs(ctx, dir, env, specs)
		if err != nil {
			return out
		}
		read = fetched
	}
	for _, key := range specs {
		if body, ok := read[key]; ok {
			fm := cli.LenientFront(body)
			out[key] = stateutil.Front{
				Status: fm["status"],
				Raft:   fm["raft"],
			}
		}
	}
	return out
}

// SideTrailers populates SideTrailers on merge commits in life via one batched `git log --no-walk=unsorted --stdin`.
func SideTrailers(ctx context.Context, dir string, env []string, life []guardutil.Commit, strict bool) error {
	want := make([]string, 0)
	seen := make(map[string]bool)
	for _, c := range life {
		if len(c.Parents) >= 2 && c.SideTrailers == nil && !seen[c.Parents[1]] {
			seen[c.Parents[1]] = true
			want = append(want, c.Parents[1])
		}
	}
	if len(want) == 0 {
		return nil
	}
	gitBin, err := gitx.LookGitInEnv(dir, env)
	if err != nil {
		if strict {
			return err
		}
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, gitBin,
		"log",
		"--no-walk=unsorted",
		"--stdin",
		"--format=@@%H%n%(trailers:key=Co-Authored-By,valueonly,unfold,separator=%x1f)",
	)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	cmd.Stdin = strings.NewReader(strings.Join(want, "\n") + "\n")
	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	runErr := cmd.Run()
	if runErr != nil && strict {
		return fmt.Errorf("git log --no-walk failed: %w", runErr)
	}
	bySHA := make(map[string][]string)
	if runErr == nil {
		currentSHA := ""
		for _, line := range strings.Split(outBuf.String(), "\n") {
			if line == "" {
				continue
			}
			if m := whoSideSHARe.FindStringSubmatch(line); m != nil {
				currentSHA = m[1]
				bySHA[currentSHA] = []string{}
			} else if currentSHA != "" {
				for _, val := range strings.Split(line, "\x1f") {
					if val != "" {
						bySHA[currentSHA] = append(bySHA[currentSHA], val)
					}
				}
			}
		}
	}
	for i := range life {
		if len(life[i].Parents) >= 2 && life[i].SideTrailers == nil {
			if vals, ok := bySHA[life[i].Parents[1]]; ok {
				life[i].SideTrailers = vals
			} else {
				life[i].SideTrailers = []string{}
			}
		}
	}
	return nil
}

// SpendOf reads an issue's spend.md and spend.d/*.{tsv,md} rows under root/relDir and maps them to SpendRef.
func SpendOf(root, relDir string) ([]stateutil.SpendRef, error) {
	return SpendOfWithBus(context.Background(), root, nil, filepath.Base(relDir), relDir, "")
}

// SpendOfWithBus reads committed spend.md + spend.d/*.{tsv,md} rows unioned with refs/zn/state/spend for itemID (filtered by lifeCut).
func SpendOfWithBus(ctx context.Context, root string, env []string, itemID, relDir, lifeCut string) ([]stateutil.SpendRef, error) {
	absDir := filepath.Join(root, filepath.FromSlash(relDir))
	rows, err := spendutil.RowsForItem(ctx, root, env, itemID, absDir, lifeCut, env != nil)
	if err != nil {
		// Re-express error with repo-relative prefix matching Luau `spend.rowsIn(found.dir)` output.
		msg := strings.ReplaceAll(err.Error(), filepath.ToSlash(absDir), filepath.ToSlash(relDir))
		return nil, fmt.Errorf("%s", msg)
	}
	out := make([]stateutil.SpendRef, 0, len(rows))
	for _, r := range rows {
		out = append(out, stateutil.SpendRef{
			When:  r.When,
			Phase: r.Phase,
			Model: r.Model,
		})
	}
	return out, nil
}

// Mark formats compaction-cut and ambiguity notes matching who.luau:mark.
func Mark(notes []guardutil.Cut, ambiguous bool) stateutil.Mark {
	parts := make([]string, 0, len(notes)+1)
	for _, n := range notes {
		parts = append(parts, fmt.Sprintf("history before %s not followed: it changed %s", n.SHA, n.File))
	}
	if ambiguous {
		parts = append(parts, "ambiguous: two items held this id at once")
	}
	return stateutil.Mark{
		Note: strings.Join(parts, "; "),
		Cut:  len(notes) > 0,
	}
}

// Life reads id's first-parent mainline commit trail on head with side trailers populated.
func Life(ctx context.Context, dir string, env []string, id, head string) ([]guardutil.Commit, stateutil.Mark, string) {
	kind := "issues"
	if strings.HasPrefix(id, "R") {
		kind = "rafts"
	}
	commits, notes, ok := guardutil.ReadTrailEnv(ctx, dir, env, kind, id, Want, head, nil, true)
	hasDoc := false
	for _, c := range commits {
		if c.Doc {
			hasDoc = true
			break
		}
	}
	if !ok || !hasDoc {
		return nil, stateutil.Mark{}, fmt.Sprintf("no history for %s on %s", id, head)
	}
	// Non-strict, as the Luau who.sideTrailers is: a merge whose side trailers cannot be read keeps its git author, so the
	// line falls back to the author instead of failing the whole report.
	_ = SideTrailers(ctx, dir, env, commits, false)
	return commits, Mark(notes, guardutil.Ambiguous(commits)), ""
}

// Entries merges git-derived history, provenance.md rows, and spend worker resolution oldest first.
func Entries(
	life []guardutil.Commit,
	people map[string]bool,
	rows []stateutil.ProvenanceRow,
	spendRows []stateutil.SpendRef,
	fronts map[string]stateutil.Front,
	mark stateutil.Mark,
) []stateutil.Entry {
	derived := stateutil.Select(life, people, fronts, mark)
	return stateutil.Merge(derived, rows, stateutil.WorkerOf(stateutil.WorkerRow(spendRows)))
}
