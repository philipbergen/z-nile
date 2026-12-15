package trustfacts_test

// f0626 AC4 (sequestered): internal/cmd/trustfacts reads an issue's folder into internal/trust's values: its risk, its guesses, each
// approval row with the guesses it approved (the version of the append-only guesses.md whose hash the row records), and each
// rework.md entry as a change. check.sh runs this file from a copy of z-nile/go under the home's .cache, placed in
// internal/cmd/trustfacts.

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"znile/internal/cmd/trustfacts"
	"znile/internal/store"
	"znile/internal/trust"
)

const f0626Hash = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"

var f0626Lines = []string{
	"- G1 (design, 2026-12-01): risk of c0001 Chose: easy Why: small",
	"- G2 (design, 2026-12-01): where it lives Chose: here Why: one reader",
	"- G3 (build, 2026-12-02): test layout Chose: one file Why: simple",
}

// f0626Version is guesses.md as it stood with its first k guesses, and its sha256 as ./zn approve records the guesses part.
func f0626Version(k int) (string, string) {
	text := "# guesses\n" + strings.Join(f0626Lines[:k], "\n")
	if k > 0 {
		text += "\n"
	}
	sum := sha256.Sum256([]byte(text))
	return text, hex.EncodeToString(sum[:])
}

func TestF0626CoveredFindsTheApprovedVersion(t *testing.T) {
	all, _ := f0626Version(3)
	for k := 0; k <= 3; k++ {
		_, h := f0626Version(k)
		if got := trustfacts.Covered(all, h); got != k {
			t.Errorf("version %d: Covered = %d", k, got)
		}
		if got := trustfacts.Covered(strings.ReplaceAll(all, "\n", "\r\n"), h); got != k {
			t.Errorf("version %d with CRLF line ends: Covered = %d", k, got)
		}
	}
	if got := trustfacts.Covered(all, ""); got != 0 {
		t.Errorf("a row with no guesses part: %d, want 0", got)
	}
	if got := trustfacts.Covered(all, f0626Hash); got != -1 {
		t.Errorf("a hash no version matches: %d, want -1", got)
	}
	if _, h := f0626Version(1); trustfacts.Covered("", h) != -1 {
		t.Error("a row with a guesses part on a ticket with no guesses.md: want -1")
	}
}

func f0626Item(t *testing.T, root, id, doc string, files map[string]string) store.Item {
	t.Helper()
	rel := ".trackers/z-nile/issues/" + id
	dir := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files[id+".md"] = doc
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return store.Item{ID: id, Kind: store.KindIssue, Dir: rel, Doc: rel + "/" + id + ".md", Slug: "s", Root: ".trackers/z-nile"}
}

func f0626Doc(id, risk string) string {
	r := ""
	if risk != "" {
		r = "risk: " + risk + "\n"
	}
	return "---\nid: " + id + "\ntype: feature\ntitle: T\nslug: s\n" + r + "status: new-a-b-c\n---\n\n# " + id + ": T\n"
}

func TestF0626TicketReadsTheFolder(t *testing.T) {
	root := t.TempDir()
	all, _ := f0626Version(3)
	_, h2 := f0626Version(2)
	_, h3 := f0626Version(3)
	row := func(when, parts string) string {
		return when + "\tAnn\t" + f0626Hash + "\tdesign=" + f0626Hash + parts + "\n"
	}
	it := f0626Item(t, root, "c0001", f0626Doc("c0001", "easy"), map[string]string{
		"guesses.md": all,
		"approval.md": "# approval\nwhen\twho\thash\tparts\n" + row("2026-12-03T00:00:00Z", ";guesses="+h3) +
			row("2026-12-01T00:00:00Z", ";guesses="+h2) + row("2026-12-01T00:00:00Z", "") + row("2026-12-04T00:00:00Z", ";guesses="+f0626Hash),
		"rework.md": "# rework\n\n## W1 (design, 2026-12-02T00:00:00Z)\n- guess: G2\n- rejected: " + f0626Hash + "\n- owner: o\n\n" +
			"## W2 (design, 2026-12-05T00:00:00Z)\n- guess: none\n- rejected: " + f0626Hash + "\n- owner: o\n",
	})
	got, ok, err := trustfacts.Ticket(root, it)
	if err != nil || !ok {
		t.Fatalf("Ticket: %v %v", ok, err)
	}
	want := trust.Ticket{
		ID: "c0001", Risk: "easy",
		Guesses: []trust.Guess{{N: 1, Step: "design", Open: "risk of c0001"}, {N: 2, Step: "design", Open: "where it lives"}, {N: 3, Step: "build", Open: "test layout"}},
		Approvals: []trust.Approval{
			{At: 1796083200, File: "approval.md", Row: 2, Covers: 2},
			{At: 1796083200, File: "approval.md", Row: 3, Covers: 0},
			{At: 1796256000, File: "approval.md", Row: 1, Covers: 3},
			{At: 1796342400, File: "approval.md", Row: 4, Covers: -1},
		},
		Changes: []trust.Change{
			{At: 1796169600, File: "rework.md", Row: 1, Guess: 2},
			{At: 1796428800, File: "rework.md", Row: 2, Guess: 0},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Ticket:\n%+v\nwant:\n%+v", got, want)
	}

	// no risk line is normal's empty risk; a guesses.md that does not parse marks the ticket and approves no guess
	it = f0626Item(t, root, "c0002", f0626Doc("c0002", ""), map[string]string{
		"guesses.md":  "# guesses\n\nnot a guess\n",
		"approval.md": "# approval\nwhen\twho\thash\tparts\n" + row("2026-12-01T00:00:00Z", ";guesses="+h2),
	})
	got, ok, err = trustfacts.Ticket(root, it)
	if err != nil || !ok || got.Risk != "" || !got.GuessesUnread || len(got.Guesses) != 0 || len(got.Approvals) != 1 || got.Approvals[0].Covers != 0 {
		t.Errorf("unread guesses: %+v %v %v", got, ok, err)
	}

	// a folder with guesses and no ruling is no ticket of the streaks
	none := f0626Item(t, root, "c0003", f0626Doc("c0003", "risky"), map[string]string{"guesses.md": all})
	if _, ok, err := trustfacts.Ticket(root, none); ok || err != nil {
		t.Errorf("no ruling: %v %v", ok, err)
	}

	// an approval.md that does not parse is an error naming it
	bad := f0626Item(t, root, "c0004", f0626Doc("c0004", ""), map[string]string{"approval.md": "# approval\nnope\n"})
	if _, _, err := trustfacts.Ticket(root, bad); err == nil || !strings.Contains(err.Error(), "approval.md") {
		t.Errorf("a bad approval.md: %v", err)
	}

	// Collect keeps the issues with a ruling, in order, and skips rafts
	raft := store.Item{ID: "R0001", Kind: store.KindRaft, Dir: ".trackers/z-nile/rafts/R0001", Doc: ".trackers/z-nile/rafts/R0001/R0001.md"}
	first := f0626Item(t, root, "c0001", f0626Doc("c0001", "easy"), map[string]string{})
	ts, err := trustfacts.Collect(root, []store.Item{raft, none, first, it})
	if err != nil || len(ts) != 2 || ts[0].ID != "c0001" || ts[1].ID != "c0002" {
		t.Errorf("Collect: %+v %v", ts, err)
	}
}
