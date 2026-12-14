package query

import (
	"context"
	"fmt"
	"os"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/store"
)

// RunPrompt prints a readied raft's prompt.md bytes (or its path with --path) verified against origin/main.
func RunPrompt(ctx context.Context, pos []string, flagOpts map[string][]string, opts Options) error {
	opts = opts.normalized()
	if len(pos) != 1 || !store.IsRaftID(pos[0]) {
		return cliFail("prompt takes a raft id (an issue's raft: ./zn find <id>)")
	}
	id := pos[0]
	notReadied := fmt.Sprintf("%s is not readied: run /z-ready %s (./zn ready %s) in the main checkout", id, id, id)
	if !cli.HasOrigin(ctx, opts.Dir, opts.Env) {
		return cliFail(notReadied)
	}
	if _, fetchErr, code, err := cli.GitRun(ctx, opts.Dir, opts.Env, "fetch", "--quiet", "origin", "main"); err != nil || code != 0 {
		return engineErr(fmt.Errorf("git fetch origin main failed: %s", strings.TrimSpace(fetchErr)))
	}

	lsProj, _, lsCode, lsErr := cli.GitRun(ctx, opts.Dir, opts.Env, "ls-tree", "--name-only", "origin/main", "--", projects.File)
	if lsErr != nil || lsCode != 0 || strings.TrimSpace(lsProj) == "" {
		return cliFail(notReadied)
	}
	projText, _, showCode, showErr := cli.GitRun(ctx, opts.Dir, opts.Env, "show", "origin/main:"+projects.File)
	if showErr != nil || showCode != 0 {
		return cliFail(notReadied)
	}
	reg, err := projects.Parse(projText)
	if err != nil {
		return cliFail(notReadied)
	}

	roots := reg.Roots()
	lsArgs := make([]string, 0, len(roots)+6)
	lsArgs = append(lsArgs, "ls-tree", "-r", "--name-only", "--full-tree", "origin/main", "--")
	for _, r := range roots {
		lsArgs = append(lsArgs, r+"/")
	}
	treeOut, _, treeCode, treeErr := cli.GitRun(ctx, opts.Dir, opts.Env, lsArgs...)
	if treeErr != nil || treeCode != 0 {
		return cliFail(notReadied)
	}

	var theirs, itemRoot string
	for _, p := range strings.Split(treeOut, "\n") {
		if p == "" {
			continue
		}
		pid, rel, r, ok := publish.ItemPath(p)
		if ok && pid == id && rel == id+".md" {
			theirs = p
			itemRoot = r
			break
		}
	}
	if theirs == "" {
		return cliFail(notReadied)
	}
	docText, _, docCode, docErr := cli.GitRun(ctx, opts.Dir, opts.Env, "show", "origin/main:"+theirs)
	if docErr != nil || docCode != 0 {
		return cliFail(notReadied)
	}
	if !strings.Contains(theirs, "/active/") || cli.EffectiveStatus(cli.LenientFront(docText), "active") != "active" {
		return cliFail(notReadied)
	}

	promptPath, err := cli.PromptPath(ctx, opts.Dir, opts.Env, itemRoot, id)
	if err != nil {
		return engineErr(err)
	}
	if !isFile(promptPath) {
		return cliFail(fmt.Sprintf("no prompt for %s: run ./zn ready %s in the main checkout to regenerate it", id, id))
	}
	if len(flagOpts["--path"]) > 0 {
		fmt.Fprintln(opts.Stdout, promptPath)
		return nil
	}
	data, err := os.ReadFile(promptPath)
	if err != nil {
		return engineErr(err)
	}
	if _, err := opts.Stdout.Write(data); err != nil {
		return engineErr(err)
	}
	return nil
}
