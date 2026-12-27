package trackerfmt

import (
	"slices"
	"strings"
	"testing"
)

func TestValidateISODate(t *testing.T) {
	t.Parallel()
	for _, valid := range []string{"2027-01-15", "2024-02-29", "1999-12-31"} {
		if err := ValidateISODate(valid); err != nil {
			t.Errorf("ValidateISODate(%q) unexpected error: %v", valid, err)
		}
	}
	for _, bad := range []string{
		"",
		"2026-1-5",
		"2026-02-30",
		"2025-02-29",
		"2026-12-31T00:00:00Z",
		"2026/12/31",
		" 2026-12-31",
		"2026-12-31 ",
		"abcd-ef-gh",
	} {
		if err := ValidateISODate(bad); err == nil {
			t.Errorf("ValidateISODate(%q) expected error, got nil", bad)
		}
	}
}

func TestValidatePOC(t *testing.T) {
	t.Parallel()
	for _, valid := range []string{"philip", "alice-b", " Alice ", "a@b.com"} {
		if err := ValidatePOC(valid); err != nil {
			t.Errorf("ValidatePOC(%q) unexpected error: %v", valid, err)
		}
	}
	for _, bad := range []string{"", "   ", "\t", "philip\x00", "alice\nbob", "bob\x7f"} {
		if err := ValidatePOC(bad); err == nil {
			t.Errorf("ValidatePOC(%q) expected error, got nil", bad)
		}
	}
}

func TestValidateAssignees(t *testing.T) {
	t.Parallel()
	if got, err := ValidateAssignees(nil); err != nil || got != nil {
		t.Fatalf("nil = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := ValidateAssignees([]string{}); err != nil || got != nil {
		t.Fatalf("empty = (%v, %v), want (nil, nil)", got, err)
	}
	in := []string{" philip ", "alice"}
	got, err := ValidateAssignees(in)
	if err != nil || !slices.Equal(got, []string{"philip", "alice"}) {
		t.Fatalf("valid = (%v, %v), want ([philip alice], nil)", got, err)
	}
	got[0] = "mutated"
	if in[0] != " philip " {
		t.Fatal("ValidateAssignees must return a new slice")
	}
	for _, bad := range [][]string{
		{""},
		{"   "},
		{"philip", "philip"},
		{"philip", " philip "},
		{"ok", "bad\x07"},
		{"ok", "bad\x7f"},
	} {
		if got, err := ValidateAssignees(bad); err == nil {
			t.Errorf("ValidateAssignees(%q) expected error, got %v", bad, got)
		}
	}
}

func TestSanitizeAssignees(t *testing.T) {
	t.Parallel()
	kept, dropped := SanitizeAssignees([]string{" ok ", "", "ok", "bad\x07", "   ", "bob", "bob\x7f"})
	if !slices.Equal(kept, []string{"ok", "bob"}) || dropped != 5 {
		t.Fatalf("SanitizeAssignees = (%v, %d), want ([ok bob], 5)", kept, dropped)
	}
	if kept, dropped := SanitizeAssignees([]string{"", "   ", "bad\n"}); kept != nil || dropped != 3 {
		t.Fatalf("SanitizeAssignees all dropped = (%v, %d), want (nil, 3)", kept, dropped)
	}
}

func TestParseAssignees(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		raw  string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"[]", nil},
		{"[ ]", nil},
		{"[philip, alice]", []string{"philip", "alice"}},
		{`["philip", 'bob']`, []string{"philip", "bob"}},
		{`[ " philip " , ' alice ' ]`, []string{"philip", "alice"}},
	} {
		got, err := ParseAssignees(tc.raw)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("ParseAssignees(%q) = (%v, %v), want (%v, nil)", tc.raw, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		raw     string
		wantSub string
	}{
		{"philip", "bracket"},
		{"[philip, ]", "empty"},
		{`["philip]`, "unterminated quote"},
		{`['philip"]`, "unterminated quote"},
		{"[philip, philip]", "duplicate"},
		{"[philip[1]]", "bracket"},
		{"[philip\x07]", "control"},
		{`["alice` + "\t" + `"]`, "control"},
		{`["alice` + "\n" + `"]`, "control"},
		{"[alice\t]", "control"},
	} {
		got, err := ParseAssignees(tc.raw)
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.wantSub) {
			t.Errorf("ParseAssignees(%q) = (%v, %v), want error containing %q", tc.raw, got, err, tc.wantSub)
		}
	}
}
