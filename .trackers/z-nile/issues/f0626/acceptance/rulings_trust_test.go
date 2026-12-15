package rulings_test

// f0626 AC3 (sequestered): internal/cmd/rulings, the one reader of an item's recorded rulings (f0532's), also reads rework.md: an
// entry naming a guess is a Change with its guess number, one naming none a Rework, each with its stage, W number and time; an
// approval row keeps its guesses part hash. Files stays approval.md alone (f0532's lead time and acceptance read it), and
// TrustFiles adds rework.md. check.sh runs this file from a copy of z-nile/go under the home's .cache, placed in internal/cmd/rulings.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/rulings"
)

const (
	f0626D = "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
	f0626G = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	f0626P = "patch 0123456789abcdef0123456789abcdef01234567"
)

func f0626Write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestF0626RulingsReadReworkAsChangeAndRework(t *testing.T) {
	dir := t.TempDir()
	f0626Write(t, dir, "approval.md", "# approval\nwhen\twho\thash\tparts\n"+
		"2026-12-02T10:00:00Z\tAnn\t"+f0626D+"\tdesign="+f0626D+";guesses="+f0626G+"\n"+
		"2026-12-01T10:00:00Z\tBo\t"+f0626D+"\tdesign="+f0626D+"\n")
	f0626Write(t, dir, "rework.md", "# rework\n\n"+
		"## W1 (design, 2026-12-02T10:00:00Z)\n- guess: G12\n- rejected: "+f0626D+"\n- owner: not this way\n\n"+
		"## W2 (code, 2026-12-01T12:00:00Z, walkthrough 20261201T120000Z-ab12)\n- guess: none\n- rejected: "+f0626P+"\n- owner: redo it\n")
	got, err := rulings.LoadFiles(dir, rulings.TrustFiles)
	if err != nil {
		t.Fatal(err)
	}
	want := []rulings.Ruling{
		{At: 1796119200, File: "approval.md", Row: 2, Kind: rulings.Approval, Who: "Bo"},
		{At: 1796126400, File: "rework.md", Row: 2, Kind: rulings.Rework, Stage: "code"},
		{At: 1796205600, File: "approval.md", Row: 1, Kind: rulings.Approval, Who: "Ann", GuessesHash: f0626G},
		{At: 1796205600, File: "rework.md", Row: 1, Kind: rulings.Change, Guess: 12, Stage: "design"},
	}
	if len(got) != len(want) {
		t.Fatalf("rulings %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ruling %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if rulings.Change != "change" || rulings.Rework != "rework" || rulings.Approval != "approval" {
		t.Errorf("kinds: %q %q %q", rulings.Change, rulings.Rework, rulings.Approval)
	}
	if len(rulings.TrustFiles) != 2 || rulings.TrustFiles[0] != "approval.md" || rulings.TrustFiles[1] != "rework.md" {
		t.Errorf("TrustFiles %v", rulings.TrustFiles)
	}
	// f0532's reader is unchanged: Files and Load read approval.md alone
	if len(rulings.Files) != 1 || rulings.Files[0] != "approval.md" {
		t.Errorf("Files %v", rulings.Files)
	}
	only, err := rulings.Load(dir)
	if err != nil || len(only) != 2 || only[0].Kind != rulings.Approval || only[1].Kind != rulings.Approval {
		t.Errorf("Load reads approvals only: %+v %v", only, err)
	}
	parsed, err := rulings.Parse("rework.md", "# rework\n\n## W1 (idea, 2026-12-03T00:00:00Z)\n- guess: G1\n- rejected: "+f0626D+"\n- owner: o\n")
	if err != nil || len(parsed) != 1 || parsed[0].Kind != rulings.Change || parsed[0].Guess != 1 || parsed[0].Stage != "idea" || parsed[0].Row != 1 {
		t.Errorf("Parse rework.md: %+v %v", parsed, err)
	}
}

func TestF0626RulingsBadReworkIsNamed(t *testing.T) {
	dir := t.TempDir()
	if got, err := rulings.LoadFiles(dir, rulings.TrustFiles); err != nil || len(got) != 0 {
		t.Errorf("no files: %+v %v", got, err)
	}
	f0626Write(t, dir, "rework.md", "# rework\n\n## W1 (design)\n")
	_, err := rulings.LoadFiles(dir, rulings.TrustFiles)
	if err == nil || !strings.Contains(err.Error(), "rework.md") || !strings.Contains(err.Error(), dir) {
		t.Errorf("a bad rework.md: %v, want an error naming the folder and the file", err)
	}
	// f0532's Load does not read rework.md, so its lead time is not stopped by it
	if _, err := rulings.Load(dir); err != nil {
		t.Errorf("Load reads rework.md: %v", err)
	}
	if _, err := rulings.Parse("guesses.md", "# guesses\n"); err == nil || !strings.Contains(err.Error(), "guesses.md") {
		t.Errorf("guesses.md holds no rulings: %v", err)
	}
}
