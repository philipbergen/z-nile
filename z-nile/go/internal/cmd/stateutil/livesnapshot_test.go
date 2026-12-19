package stateutil

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestSnapshot(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, script string
		workers      int
		there        bool
	}{
		{"both lists", `case "$1" in workers) echo '{"ok":true,"workers":[{"id":"w1"}]}';; *) echo '{"ok":true,"claims":{}}';; esac`, 1, true},
		{"no daemon", `exit 3`, 0, false},
		{"claims fail", `case "$1" in workers) echo '{"ok":true,"workers":[]}';; *) exit 1;; esac`, 0, false},
		{"not a list", `echo '{"ok":true,"workers":"x","claims":"y"}'`, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			bin := filepath.Join(dir, "live")
			if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+c.script+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			// a stub's first run can wait on the host's check of a new executable longer than the 2 s default (f0643)
			env := guardutil.Env{RepoRoot: dir, Environ: []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE_BIN=" + bin, "ZN_LIVE_CALL_BUDGET=20"}}
			got := LiveSnapshot(context.Background(), env)
			if (got != nil) != c.there {
				t.Fatalf("snapshot = %+v", got)
			}
			if got != nil && (len(got.Workers) != c.workers || len(got.Claims) != 0 || got.At == 0) {
				t.Errorf("snapshot = %+v", got)
			}
		})
	}
}

// A facts file's notice is sent whatever the calls before it came to: a daemon that did not answer one reader may answer the next.
func TestFactsPokeHasNoMemory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin, log := filepath.Join(dir, "live"), filepath.Join(dir, "log")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho \"$*\" >>'"+log+"'\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// a stub's first run can wait on the host's check of a new executable longer than the 2 s default (f0643)
	env := guardutil.Env{RepoRoot: dir, Environ: []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE_BIN=" + bin, "ZN_LIVE_CALL_BUDGET=20"}}
	LiveSnapshot(context.Background(), env)
	LiveFactsPoke(context.Background(), env, "themes")
	LiveFactsPoke(context.Background(), env, "units")
	got, err := os.ReadFile(log)
	if want := "workers\npoke --reason themes\npoke --reason units\n"; err != nil || string(got) != want {
		t.Errorf("calls %q (%v), want %q", got, err, want)
	}
}
