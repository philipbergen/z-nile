package release

import (
	"strings"
	"testing"
)

func TestAssetName(t *testing.T) {
	t.Parallel()
	got, err := AssetName("darwin", "arm64")
	if err != nil {
		t.Fatalf("AssetName(darwin, arm64) unexpected err: %v", err)
	}
	if got != "zn-darwin-arm64" {
		t.Fatalf("AssetName(darwin, arm64) = %q, want zn-darwin-arm64", got)
	}
	for _, tc := range [][2]string{
		{"darwin", "amd64"},
		{"linux", "amd64"},
		{"windows", "amd64"},
		{"", ""},
	} {
		if _, err := AssetName(tc[0], tc[1]); err == nil {
			t.Fatalf("AssetName(%q, %q) succeeded, want error", tc[0], tc[1])
		} else if !strings.Contains(err.Error(), tc[0]+"/"+tc[1]) {
			t.Fatalf("AssetName(%q, %q) err = %q, want platform in error", tc[0], tc[1], err.Error())
		}
	}
}

func TestDefaultTag(t *testing.T) {
	t.Parallel()
	c := "0123456789abcdef0123456789abcdef01234567"
	if got := DefaultTag(c); got != "zn-0123456789ab" {
		t.Fatalf("DefaultTag = %q", got)
	}
	if got := DefaultTag("abc"); got != "zn-abc" {
		t.Fatalf("DefaultTag short = %q", got)
	}
}

func TestFormatAndParseSHA256SUMS(t *testing.T) {
	t.Parallel()
	commit := strings.Repeat("a1", 20)
	h1 := strings.Repeat("b2", 32)
	h2 := strings.Repeat("c3", 32)

	formatted, err := FormatSHA256SUMS(commit, map[string]string{
		"zn-darwin-arm64": strings.ToUpper(h1),
		"zn-darwin-amd64": h2,
	})
	if err != nil {
		t.Fatalf("FormatSHA256SUMS: %v", err)
	}
	want := "# commit " + commit + "\n" + h2 + "  zn-darwin-amd64\n" + h1 + "  zn-darwin-arm64\n"
	if formatted != want {
		t.Fatalf("formatted:\n%s\nwant:\n%s", formatted, want)
	}

	m, err := ParseSHA256SUMS(formatted)
	if err != nil {
		t.Fatalf("ParseSHA256SUMS: %v", err)
	}
	if m.Commit != commit {
		t.Fatalf("Commit = %q, want %q", m.Commit, commit)
	}
	if m.Entries["zn-darwin-arm64"] != h1 || m.Entries["zn-darwin-amd64"] != h2 {
		t.Fatalf("Entries = %#v", m.Entries)
	}
}

func TestFormatSHA256SUMSValidation(t *testing.T) {
	t.Parallel()
	goodCommit := strings.Repeat("a", 40)
	goodHash := strings.Repeat("b", 64)
	if _, err := FormatSHA256SUMS("short", map[string]string{"zn-darwin-arm64": goodHash}); err == nil {
		t.Fatal("accepted short commit")
	}
	if _, err := FormatSHA256SUMS(goodCommit, nil); err == nil {
		t.Fatal("accepted empty entries")
	}
	if _, err := FormatSHA256SUMS(goodCommit, map[string]string{"zn-darwin-arm64": "bad"}); err == nil {
		t.Fatal("accepted bad hash")
	}
	if _, err := FormatSHA256SUMS(goodCommit, map[string]string{"": goodHash}); err == nil {
		t.Fatal("accepted empty asset name")
	}
}

func TestParseSHA256SUMSRefusals(t *testing.T) {
	t.Parallel()
	c := strings.Repeat("1", 40)
	h := strings.Repeat("2", 64)
	cases := []struct {
		name string
		text string
	}{
		{"empty", ""},
		{"missing commit header", h + "  zn-darwin-arm64\n"},
		{"duplicate commit header", "# commit " + c + "\n# commit " + c + "\n" + h + "  zn-darwin-arm64\n"},
		{"malformed commit sha", "# commit xyz\n" + h + "  zn-darwin-arm64\n"},
		{"unknown comment", "# other\n# commit " + c + "\n" + h + "  zn-darwin-arm64\n"},
		{"no entries", "# commit " + c + "\n"},
		{"malformed hash", "# commit " + c + "\nabc  zn-darwin-arm64\n"},
		{"missing filename", "# commit " + c + "\n" + h + "\n"},
		{"duplicate asset", "# commit " + c + "\n" + h + "  zn-darwin-arm64\n" + h + "  zn-darwin-arm64\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseSHA256SUMS(tc.text); err == nil {
				t.Fatalf("ParseSHA256SUMS(%q) succeeded, want error", tc.name)
			}
		})
	}
}

func TestFormatReleaseNotes(t *testing.T) {
	t.Parallel()
	notes := FormatReleaseNotes(DefaultRepo, "zn-darwin-arm64")
	for _, want := range []string{
		"https://github.com/philipbergen/z-nile/releases/latest/download/zn-darwin-arm64",
		"https://github.com/philipbergen/z-nile/releases/latest/download/SHA256SUMS",
		"shasum -a 256 -c SHA256SUMS",
		"chmod +x zn-darwin-arm64",
		"./zn-darwin-arm64 install",
		"sudo ./zn-darwin-arm64 install",
	} {
		if !strings.Contains(notes, want) {
			t.Fatalf("release notes missing %q:\n%s", want, notes)
		}
	}
}
