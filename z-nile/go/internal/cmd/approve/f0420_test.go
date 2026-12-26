package approve

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
)

func TestReadyWaitsAndApplyOrdersMultiBaseRaft(t *testing.T) {
	t.Parallel()

	got := readyWaits(guardutil.ReadyRecord{On: "R0010", Ons: []string{"R0010", "R0040", "R0030", "R0040", ""}}, "R0030")
	if !slices.Equal(got, []string{"R0010", "R0040"}) {
		t.Fatalf("readyWaits(Ons) = %v, want [R0010 R0040]", got)
	}
	legacy := readyWaits(guardutil.ReadyRecord{On: "R0010"}, "R0020")
	if !slices.Equal(legacy, []string{"R0010"}) {
		t.Fatalf("readyWaits(legacy On) = %v, want [R0010]", legacy)
	}

	s := newSite(t)
	wt0005 := seedDispatchedActiveRaft(t, s, "R0005", []string{"c0005"}, "")
	wt0010 := seedDispatchedActiveRaft(t, s, "R0010", []string{"c0010"}, "")
	wt0040 := seedDispatchedActiveRaft(t, s, "R0040", []string{"c0040"}, "R0005")
	wt0030 := seedDispatchedActiveRaft(t, s, "R0030", []string{"c0030"}, "R0010 R0040")

	runID := "20261226T040000Z-f420"
	var qRows []QueueRow
	var rRows []Ruling
	for _, item := range []struct {
		id, raft, wt string
	}{
		{"c0030", "R0030", wt0030},
		{"c0040", "R0040", wt0040},
		{"c0010", "R0010", wt0010},
		{"c0005", "R0005", wt0005},
	} {
		issuePath := filepath.Join(item.wt, ".trackers/z-nile/issues/active", item.id)
		docRaw, err := os.ReadFile(filepath.Join(issuePath, item.id+".md"))
		if err != nil {
			t.Fatal(err)
		}
		checkRaw, err := os.ReadFile(filepath.Join(issuePath, "check.sh"))
		if err != nil {
			t.Fatal(err)
		}
		guessRaw, err := os.ReadFile(filepath.Join(issuePath, "guesses.md"))
		if err != nil {
			t.Fatal(err)
		}
		parts, err := query.BuildContract(string(docRaw), string(checkRaw), nil, string(guessRaw))
		if err != nil {
			t.Fatalf("BuildContract(%s): %v", item.id, err)
		}
		h := query.HashContract(parts)
		enc, _ := query.EncodePartHashes(parts)
		qRows = append(qRows, QueueRow{ID: item.id, Place: ".worktree/" + item.raft, Hash: h, State: "waits", Parts: enc, Why: "no approval (1 guesses)"})
		rRows = append(rRows, Ruling{Ticket: item.id, Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"})
	}
	if err := WriteRun(s.root, runID, qRows, "# brief\n"); err != nil {
		t.Fatal(err)
	}
	for _, r := range rRows {
		if msg := AddRuling(s.root, runID, r); msg != "" {
			t.Fatalf("AddRuling(%s): %s", r.Ticket, msg)
		}
	}

	var order []string
	var said bytes.Buffer
	code := RunWithOptions(context.Background(), guardutil.Env{
		RepoRoot: s.root,
		Environ:  s.env,
		Stdout:   &said,
		Stderr:   &said,
	}, []string{"--apply", runID}, Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { return "y" },
		OpenPage:     func(string) error { return nil },
		RunDone: func(_ context.Context, _ guardutil.Env, args []string) int {
			order = append(order, args[0])
			return 0
		},
	})
	if code != 0 {
		t.Fatalf("apply exit %d, want 0:\n%s", code, said.String())
	}
	pos := func(id string) int { return slices.Index(order, id) }
	if len(order) != 4 || pos("R0005") >= pos("R0040") || pos("R0010") >= pos("R0030") || pos("R0040") >= pos("R0030") {
		t.Fatalf("multi-base landing order = %v, want R0005 before R0040 and both R0010 & R0040 before R0030\n%s", order, said.String())
	}
}
