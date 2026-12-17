package publish_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"znile/internal/frontmatter"
	"znile/internal/gittest"
	"znile/internal/publish"
)

// The move adds the legacy counter's values at .trackers/next only when the publish did not raise them, and always the tombstone.
func TestMoveCounter(t *testing.T) {
	t.Parallel()
	doc := publish.Change{Path: ".trackers/z-nile/issues/c0010/c0010.md", Content: "x"}
	raise := publish.Change{Path: publish.CounterFile, Content: "issue 43 b\nraft 12 b\n"}
	tomb := publish.Change{Path: "z-nile/next", Content: publish.Tombstone}
	for _, row := range []struct {
		name    string
		changes []publish.Change
		oldFile string
		want    []publish.Change
	}{
		{"no move", []publish.Change{doc}, "", []publish.Change{doc}},
		{"nothing raised", []publish.Change{doc}, "z-nile/next", []publish.Change{doc, {Path: publish.CounterFile, Content: "issue 42 a\nraft 12 a\n"}, tomb}},
		{"raised", []publish.Change{raise}, "z-nile/next", []publish.Change{raise, tomb}},
		{"an empty publish still moves it", nil, "tracker/next",
			[]publish.Change{{Path: publish.CounterFile, Content: "issue 42 a\nraft 12 a\n"}, {Path: "tracker/next", Content: publish.Tombstone}}},
	} {
		if got := publish.MoveCounter(row.changes, row.oldFile, "issue 42 a\nraft 12 a\n"); !reflect.DeepEqual(got, row.want) {
			t.Errorf("%s: %+v", row.name, got)
		}
	}
}

// The first publish to a main with no .trackers/next moves the first legacy counter that parses there (c0489): the build reads it as
// .trackers/next, and the one commit writes the counter and leaves the tombstone. A main that has .trackers/next moves nothing.
func TestCommitMovesTheLegacyCounter(t *testing.T) {
	t.Parallel()
	const doc = ".trackers/z-nile/issues/c0010/c0010.md"
	seed := map[string]string{
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		doc:                    "---\nid: c0010\ntype: chore\nslug: test\nstatus: new-a-b-c\n---\n\n# c0010\n",
	}
	raise := func(snap publish.Snapshot) ([]publish.Change, error) {
		text, ok, err := snap.Read(snap.Counter)
		if err != nil || !ok || text != "issue 42 legacy\nraft 12 legacy\n" {
			t.Errorf("the build reads the counter as %q, %v, %v", text, ok, err)
		}
		return []publish.Change{{Path: publish.CounterFile, Content: "issue 43 fresh\nraft 12 fresh\n"}}, nil
	}
	edit := func(snap publish.Snapshot) ([]publish.Change, error) {
		cur, _, err := snap.Read(doc)
		if err != nil {
			return nil, err
		}
		upd, err := frontmatter.SetField(cur, "status", "preparing-x-y-z")
		return []publish.Change{{Path: doc, Content: upd}}, err
	}
	for _, row := range []struct {
		name  string
		files map[string]string
		build publish.BuildFunc
		want  map[string]string // origin/main's file after the publish
	}{
		{"a raise", map[string]string{"z-nile/next": "issue 42 legacy\nraft 12 legacy\n"}, raise,
			map[string]string{publish.CounterFile: "issue 43 fresh\nraft 12 fresh\n", "z-nile/next": publish.Tombstone}},
		{"another publish", map[string]string{"z-nile/next": "issue 42 legacy\nraft 12 legacy\n"}, edit,
			map[string]string{publish.CounterFile: "issue 42 legacy\nraft 12 legacy\n", "z-nile/next": publish.Tombstone}},
		{"past a tombstone", map[string]string{"z-nile/next": publish.Tombstone, "tracker/next": "issue 42 legacy\nraft 12 legacy\n"}, raise,
			map[string]string{publish.CounterFile: "issue 43 fresh\nraft 12 fresh\n", "z-nile/next": publish.Tombstone, "tracker/next": publish.Tombstone}},
		{"already moved", map[string]string{publish.CounterFile: "issue 50 live\nraft 12 live\n", "z-nile/next": "issue 42 legacy\nraft 12 legacy\n"}, edit,
			map[string]string{publish.CounterFile: "issue 50 live\nraft 12 live\n", "z-nile/next": "issue 42 legacy\nraft 12 legacy\n"}},
	} {
		files := map[string]string{}
		for k, v := range seed {
			files[k] = v
		}
		for k, v := range row.files {
			files[k] = v
		}
		c := gittest.NewCheckouts(t, files)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		res, err := publish.Commit(ctx, c.Work, row.build, func() string { return "tracker: test" },
			publish.Options{AuthorName: "test", AuthorEmail: "test@example.invalid", Env: c.Env})
		cancel()
		if err != nil || res.SHA == "" {
			t.Errorf("%s: %+v, %v", row.name, res, err)
			continue
		}
		for path, want := range row.want {
			if got := c.Git(c.Origin, "show", "main:"+path) + "\n"; got != want {
				t.Errorf("%s: origin's %s is %q, want %q", row.name, path, got, want)
			}
		}
	}
}
