package host

import (
	"strings"
	"testing"
)

func TestParseAndFormatSettingsKzone(t *testing.T) {
	t.Parallel()
	raw := "[tracker]\nmode = \"in-repo\"\nproject = \"z-nile\"\ngitignore = false\n\n[test]\ncommand = \"true\"\n\n[kzone]\nwarn = 2000\nrefuse = 4000 # upper\n"
	got, err := ParseSettings(raw)
	if err != nil {
		t.Fatalf("ParseSettings valid [kzone]: %v", err)
	}
	if got.KzoneWarn != 2000 || got.KzoneRefuse != 4000 {
		t.Fatalf("got warn=%d refuse=%d, want 2000/4000", got.KzoneWarn, got.KzoneRefuse)
	}
	formatted := FormatSettings(got)
	if !strings.Contains(formatted, "[kzone]\nwarn = 2000\nrefuse = 4000\n") {
		t.Fatalf("FormatSettings missing [kzone]:\n%s", formatted)
	}
	roundtrip, err := ParseSettings(formatted)
	if err != nil || roundtrip.KzoneWarn != 2000 || roundtrip.KzoneRefuse != 4000 {
		t.Fatalf("roundtrip failed: %+v err=%v", roundtrip, err)
	}

	// Single field present in [kzone] is accepted and formatted without the other.
	one, err := ParseSettings("[tracker]\nmode = \"in-repo\"\n\n[kzone]\nwarn = 1234\n")
	if err != nil || one.KzoneWarn != 1234 || one.KzoneRefuse != 0 {
		t.Fatalf("single kzone.warn failed: %+v err=%v", one, err)
	}
	oneFmt := FormatSettings(one)
	if !strings.Contains(oneFmt, "[kzone]\nwarn = 1234\n") || strings.Contains(oneFmt, "refuse =") {
		t.Fatalf("FormatSettings single warn mismatch:\n%s", oneFmt)
	}

	// Zeroed kzone omits [kzone] section entirely.
	plain := FormatSettings(SettingsFile{Mode: ModeInRepo})
	if strings.Contains(plain, "[kzone]") {
		t.Fatalf("FormatSettings should omit [kzone] when zeroed:\n%s", plain)
	}
}

func TestParseSettingsKzoneRejectsInvalid(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
	}{
		{"zero warn", "warn = 0\n"},
		{"zero refuse", "refuse = 0\n"},
		{"negative warn", "warn = -10\n"},
		{"string value", "warn = \"5000\"\n"},
		{"float value", "warn = 5000.5\n"},
		{"bool value", "refuse = true\n"},
		{"underscore digits", "warn = 5_000\n"},
		{"plus sign", "warn = +500\n"},
		{"unknown key", "limit = 500\n"},
		{"warn greater than refuse", "warn = 9000\nrefuse = 1000\n"},
		{"duplicate key", "warn = 100\nwarn = 200\n"},
		{"overflow int64", "warn = 99999999999999999999999\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			input := "[tracker]\nmode = \"in-repo\"\n\n[kzone]\n" + tc.body
			if _, err := ParseSettings(input); err == nil {
				t.Fatalf("expected ParseSettings error for %s:\n%s", tc.name, input)
			}
		})
	}
}
