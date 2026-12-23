package query

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/store"
	"znile/internal/termstyle"
)

// RunFind prints the caller-relative (or absolute) directory path of the requested tracker item.
func RunFind(_ context.Context, pos []string, opts Options) error {
	opts = opts.normalized()
	if len(pos) == 0 {
		return cliFail("usage: find <id>")
	}
	tracker, err := store.OpenTracker(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	item, err := tracker.Get(pos[0])
	if err != nil {
		return engineErr(err)
	}
	fmt.Fprintln(opts.Stdout, cli.CallerPath(opts.Dir, opts.Env, item.Dir))
	return nil
}

// RunMembers prints the caller-relative (or absolute) directory path of every issue belonging to raft pos[0].
func RunMembers(_ context.Context, pos []string, opts Options) error {
	opts = opts.normalized()
	if len(pos) == 0 {
		return cliFail("usage: members <R-id>")
	}
	tracker, err := store.OpenTracker(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	members, err := tracker.Members(pos[0])
	if err != nil {
		return engineErr(err)
	}
	if raw := strings.TrimSpace(cli.EnvLookup(opts.Env, "ZN_BIND_MEMBERS")); raw != "" {
		byID := make(map[string]store.Item, len(members))
		for _, m := range members {
			byID[m.ID] = m
		}
		filtered := make([]store.Item, 0)
		for _, part := range strings.Split(raw, ",") {
			id := strings.TrimSpace(part)
			if id == "" {
				continue
			}
			m, ok := byID[id]
			if !ok {
				return cliFail(fmt.Sprintf("ZN_BIND_MEMBERS: %s is not a member of %s", id, pos[0]))
			}
			filtered = append(filtered, m)
		}
		members = filtered
	}
	p := opts.TermProfile()
	if p.Layout {
		plural := "members"
		if len(members) == 1 {
			plural = "member"
		}
		fmt.Fprintf(opts.Stdout, "%s %s\n", p.Accent(pos[0]), p.Dim(fmt.Sprintf("(%d %s)", len(members), plural)))
		w := 40
		if p.Width < w {
			w = p.Width
		}
		fmt.Fprintln(opts.Stdout, p.Rule(w))
		for _, m := range members {
			rel := cli.CallerPath(opts.Dir, opts.Env, m.Dir)
			abs := filepath.Join(opts.Dir, filepath.FromSlash(m.Dir))
			fmt.Fprintln(opts.Stdout, p.Hyperlink(termstyle.FileURL(abs), rel))
		}
		return nil
	}
	for _, m := range members {
		fmt.Fprintln(opts.Stdout, cli.CallerPath(opts.Dir, opts.Env, m.Dir))
	}
	return nil
}
