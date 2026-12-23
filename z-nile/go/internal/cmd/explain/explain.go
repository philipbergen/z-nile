// Package explain implements `./zn explain <issue-id>`, checking an issue's explainer page.
package explain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/explainer"
	"znile/internal/store"
)

const usageLine = "usage: explain <issue-id>"

// CheckItem checks the explainer page for item against its current contract and touched modules.
// It performs only local reads and never mutates the repository.
func CheckItem(root string, tracker *store.Tracker, item store.Item) (page, hash string, problems []string, err error) {
	parts, _, err := query.CollectContract(root, tracker.Registry, item)
	if err != nil {
		return "", "", nil, err
	}
	hash = query.HashContract(parts)
	docRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(item.Doc)))
	if err != nil {
		return "", "", nil, err
	}
	touched := query.TouchedModules(string(docRaw))
	page = explainer.PagePath(item.Dir)

	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(page)))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return page, hash, []string{explainer.MissingProblem(page, hash)}, nil
		}
		return page, hash, nil, err
	}
	problems = explainer.Check(string(raw), page, hash, touched)
	return page, hash, problems, nil
}

// Run executes `./zn explain <issue-id>`.
func Run(_ context.Context, env guardutil.Env, args []string) int {
	var pos []string
	for _, a := range args {
		if a == "--help" || a == "-h" {
			fmt.Fprintln(env.Stdout, usageLine)
			return 0
		}
		if strings.HasPrefix(a, "-") {
			fmt.Fprintf(env.Stderr, "explain: unknown option %s\n", a)
			return 1
		}
		pos = append(pos, a)
	}
	if len(pos) != 1 {
		fmt.Fprintln(env.Stderr, usageLine)
		return 1
	}
	id := pos[0]
	if !store.IsIssueID(id) {
		if store.IsRaftID(id) {
			fmt.Fprintf(env.Stderr, "explain takes an issue (%s is a raft)\n", id)
			return 1
		}
		fmt.Fprintf(env.Stderr, "%s\n", usageLine)
		return 1
	}

	tracker, err := store.OpenTracker(env.RepoRoot)
	if err != nil {
		fmt.Fprintf(env.Stderr, "explain: %s\n", err)
		return 1
	}
	item, err := tracker.Get(id)
	if err != nil {
		fmt.Fprintf(env.Stderr, "explain: %s\n", err)
		return 1
	}
	page, hash, problems, err := CheckItem(env.RepoRoot, tracker, *item)
	if err != nil {
		fmt.Fprintf(env.Stderr, "explain: %s\n", err)
		return 1
	}
	fmt.Fprintf(env.Stdout, "explainer %s\n", page)
	fmt.Fprintf(env.Stdout, "contract %s\n", hash)
	if len(problems) == 0 {
		fmt.Fprintln(env.Stdout, "ok")
		return 0
	}
	for _, p := range problems {
		fmt.Fprintf(env.Stdout, "- %s\n", p)
	}
	return 1
}
