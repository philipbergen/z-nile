package board

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/watchcmd"
	"znile/internal/gitx"
	"znile/internal/kzone"
	"znile/internal/questions"
	"znile/internal/store"
)

// branchRef is a branch, local or on origin (then without the `origin/`), and its tip's commit time.
type branchRef struct {
	name string
	at   float64
}

// checkoutFacts is what the board knows besides the tracker documents, all read locally: the instant the page is as of (HEAD's commit
// time), the branches, the worktree of each branch, the dispatcher's runs, the live layer and the watch net's stale-pass line.
type checkoutFacts struct {
	asOf      *float64
	refs      []branchRef
	worktrees map[string]string
	dispatch  map[string]*Dispatch
	live      *Live
	noPass    string
	kzone     *kzone.Status
}

// gitText returns the output of a git read in dir, "" when git cannot say: a fact that cannot be read stays empty.
func gitText(ctx context.Context, dir string, env []string, args ...string) string {
	out, _, code, err := cli.GitRun(ctx, dir, env, args...)
	if err != nil || code != 0 {
		return ""
	}
	return out
}

// ReadDispatch reads .cache/dispatch/<id>/state.json for every issue and raft folder under dir.
func ReadDispatch(dir string) map[string]*Dispatch {
	out := make(map[string]*Dispatch)
	home := filepath.Join(dir, ".cache", "dispatch")
	entries, err := os.ReadDir(home)
	if err != nil {
		return out // no dispatcher has run here
	}
	for _, e := range entries {
		if !store.IsRaftID(e.Name()) && !store.IsIssueID(e.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(home, e.Name(), "state.json"))
		var st map[string]any
		if err != nil || json.Unmarshal(raw, &st) != nil || st == nil {
			continue // a run that has written no state yet
		}
		out[e.Name()] = &Dispatch{
			Step:      textOf(st["step"]),
			Outcome:   textOf(st["outcome"]),
			Model:     textOf(st["model"]),
			Questions: questions.HasUnansweredDispatch(filepath.Join(home, e.Name())),
		}
	}
	return out
}

// readFacts reads the facts of the checkout env.RepoRoot. It writes nothing, fetches nothing and starts no daemon.
func readFacts(ctx context.Context, env guardutil.Env) checkoutFacts {
	dir := env.RepoRoot
	facts := checkoutFacts{
		worktrees: make(map[string]string),
		dispatch:  ReadDispatch(dir),
		live:      Slim(stateutil.LiveSnapshot(ctx, env)),
		noPass:    watchcmd.ReadNoPassLine(ctx, dir, env.Environ),
	}
	if ks := kzone.Read(ctx, env.Environ, dir); ks.Available {
		facts.kzone = &ks
	}
	if at, err := strconv.ParseFloat(strings.TrimSpace(gitText(ctx, dir, env.Environ, "log", "-1", "--format=%ct", "HEAD")), 64); err == nil {
		facts.asOf = &at
	}
	refs := gitText(ctx, dir, env.Environ, "for-each-ref", "--format=%(committerdate:unix) %(refname:short)", "refs/heads", "refs/remotes/origin")
	for _, line := range strings.Split(refs, "\n") {
		when, name, _ := strings.Cut(line, " ")
		if at, err := strconv.ParseFloat(when, 64); err == nil && name != "" {
			facts.refs = append(facts.refs, branchRef{name: name, at: at})
		}
	}
	slices.SortFunc(facts.refs, func(a, b branchRef) int { return strings.Compare(a.name, b.name) })
	for i := range facts.refs {
		facts.refs[i].name = strings.TrimPrefix(facts.refs[i].name, "origin/")
	}
	for _, w := range gitx.ParseWorktreeList(gitText(ctx, dir, env.Environ, "worktree", "list", "--porcelain")) {
		if branch := strings.TrimPrefix(w.Branch, "refs/heads/"); branch != "" {
			facts.worktrees[branch] = w.Path
		}
	}
	return facts
}

// branchOf returns the branch that launched raft id, "" when none did. A layer (`R0010/1/c0010`) wins, the highest position; else the
// first branch named `<id>-...`. A branch whose tip is no newer than the raft's latest arrival in active/ (since) launched nothing: it
// was left from before a stop and a new ready.
func (f checkoutFacts) branchOf(id string, since *float64) string {
	best, position := "", 0
	named := ""
	for _, ref := range f.refs {
		if since != nil && ref.at <= *since {
			continue
		}
		if layer, ok := guardutil.ParseLayer(ref.name); ok && layer.Raft == id && layer.Position >= position {
			best, position = ref.name, layer.Position
		}
		if named == "" && strings.HasPrefix(ref.name, id+"-") {
			named = ref.name
		}
	}
	if best != "" {
		return best
	}
	return named
}
