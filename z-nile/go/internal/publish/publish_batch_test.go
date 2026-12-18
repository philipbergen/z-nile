package publish_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/publish"
)

// commitGitStarts publishes one change to a fixture whose issue folder holds specs acceptance specs, with a build that
// reads every file of the folder (the document twice), a missing file and the counter, and returns the git processes
// publish.Commit started (counted through GIT_TRACE2_EVENT).
func commitGitStarts(t *testing.T, specs int) int {
	t.Helper()
	folder := ".trackers/z-nile/issues/c0010"
	files := map[string]string{
		"z-nile/projects.toml":                   "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/next":                         "issue 11 alpha\nraft 2 alpha\n",
		folder + "/c0010.md":                     "---\nid: c0010\ntype: chore\nslug: test\nstatus: new-a-b-c\n---\n\n# c0010\n",
		folder + "/check.sh":                     "#!/usr/bin/env bash\n",
		".trackers/z-nile/issues/c0011/c0011.md": "---\nid: c0011\n---\n",
	}
	want := map[string]string{}
	for i := 0; i < specs; i++ {
		p := fmt.Sprintf("%s/acceptance/s%02d.spec.luau", folder, i)
		files[p] = fmt.Sprintf("--!strict\n-- %d\n", i)
		want[p] = files[p]
	}
	want[folder+"/c0010.md"] = files[folder+"/c0010.md"]
	want[folder+"/check.sh"] = files[folder+"/check.sh"]
	want[publish.CounterFile] = files[publish.CounterFile]
	c := gittest.NewCheckouts(t, files)
	trace := filepath.Join(t.TempDir(), "trace2.json")
	env := gittest.Env(t, "GIT_TRACE2_EVENT="+trace)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := publish.Commit(ctx, c.Main, func(snap publish.Snapshot) ([]publish.Change, error) {
		for _, p := range append(snap.Paths, folder+"/c0010.md", publish.CounterFile) {
			text, ok, err := snap.Read(p)
			if exp, wanted := want[p]; wanted && (err != nil || !ok || text != exp) {
				return nil, fmt.Errorf("read %s = %q, %v, %v; want %q", p, text, ok, err, exp)
			}
		}
		if _, ok, err := snap.Read(folder + "/rework.md"); ok || err != nil {
			return nil, fmt.Errorf("read of a missing file = %v, %v", ok, err)
		}
		doc := strings.Replace(want[folder+"/c0010.md"], "status: new-a-b-c", "status: preparing-x-y-z", 1)
		return []publish.Change{{Path: folder + "/c0010.md", Content: doc}}, nil
	}, func() string { return "tracker: c0010 preparing" }, publish.Options{Env: env, RetryDelay: 5 * time.Millisecond})
	if err != nil || res.SHA == "" {
		t.Fatalf("Commit (%d specs) = %+v, %v", specs, res, err)
	}
	b, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, line := range strings.Split(string(b), "\n") {
		var ev struct {
			Event string `json:"event"`
		}
		if line != "" && json.Unmarshal([]byte(line), &ev) == nil && ev.Event == "start" {
			n++
		}
	}
	return n
}

// TestCommitReadsAreBatched pins f0618 §3: publish.Commit's reads of origin go through one batched read per item folder,
// so a build reading ten specs starts as many git processes as one reading one.
func TestCommitReadsAreBatched(t *testing.T) {
	t.Parallel()
	one := commitGitStarts(t, 1)
	ten := commitGitStarts(t, 10)
	t.Logf("git processes: 1 spec = %d, 10 specs = %d", one, ten)
	if one != ten {
		t.Fatalf("publish.Commit's git processes grow with the files read: 1 spec = %d, 10 specs = %d", one, ten)
	}
}
