package rulings_test

// f0532 AC4 (sequestered): z-nile/go/internal/cmd/rulings, the one reader of an item's recorded rulings that ./zn metrics' sections
// share (f0532's lead time reads its approvals; f0626 adds its kinds here). check.sh runs this file from a copy of z-nile/go under
// the home's .cache, placed in internal/cmd/rulings.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/rulings"
)

const f0532H = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func TestF0532RulingsReadApprovalsInTimeOrder(t *testing.T) {
	dir := t.TempDir()
	text := "# approval\nwhen\twho\thash\tparts\n" +
		"2026-12-05T10:00:00Z\tAnn\t" + f0532H + "\tdesign=" + f0532H + "\n" +
		"2026-12-01T09:30:00Z\tBo\t" + f0532H + "\tdesign=" + f0532H + "\n" +
		"2026-12-05T10:00:00Z\tCy\t" + f0532H + "\tdesign=" + f0532H + "\n"
	if err := os.WriteFile(filepath.Join(dir, "approval.md"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := rulings.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []rulings.Ruling{
		{At: 1796117400, File: "approval.md", Row: 2, Kind: rulings.Approval, Who: "Bo"},
		{At: 1796464800, File: "approval.md", Row: 1, Kind: rulings.Approval, Who: "Ann"},
		{At: 1796464800, File: "approval.md", Row: 3, Kind: rulings.Approval, Who: "Cy"},
	}
	if len(got) != len(want) {
		t.Fatalf("rulings %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ruling %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if rulings.Approval != "approval" || len(rulings.Files) != 1 || rulings.Files[0] != "approval.md" {
		t.Errorf("kinds and files: %q %v", rulings.Approval, rulings.Files)
	}
	parsed, err := rulings.Parse("approval.md", text)
	if err != nil || len(parsed) != 3 || parsed[0].Who != "Ann" {
		t.Errorf("Parse keeps the file's order: %+v %v", parsed, err)
	}
}

func TestF0532RulingsMissingAndBadFiles(t *testing.T) {
	dir := t.TempDir()
	if got, err := rulings.Load(dir); err != nil || len(got) != 0 {
		t.Errorf("no approval.md: %+v %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "approval.md"), []byte("# approval\nnot the header\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := rulings.Load(dir); err == nil || !strings.Contains(err.Error(), "approval.md") || !strings.Contains(err.Error(), dir) {
		t.Errorf("a bad approval.md: %v, want an error naming the folder and the file", err)
	}
	if _, err := rulings.Parse("guesses.md", "# guesses\n"); err == nil || !strings.Contains(err.Error(), "guesses.md") {
		t.Errorf("a file the reader does not know: %v", err)
	}
}
