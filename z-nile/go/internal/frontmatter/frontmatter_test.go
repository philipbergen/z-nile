package frontmatter_test

import (
	"reflect"
	"strings"
	"testing"

	"znile/internal/frontmatter"
)

func TestParseAndRoundTrip(t *testing.T) {
	t.Parallel()
	orig := strings.Join([]string{
		"---",
		"id: c0520",
		"type: chore",
		"# comment preserved",
		"title: Status: untouched",
		"designed-by: gemini-4-neon",
		"raft: ",
		"depends_on: [c0441, c0447]",
		"status: new-alpha-beta-gamma",
		"---",
		"",
		"# Body",
		"status: body-unchanged",
		"",
	}, "\n")

	doc, err := frontmatter.Parse(orig)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := doc.Format(); got != orig {
		t.Fatalf("Format mismatch:\ngot:\n%q\nwant:\n%q", got, orig)
	}
	if string(doc.Bytes()) != orig {
		t.Fatal("Bytes mismatch")
	}
	if v, ok := doc.Get("designed-by"); !ok || v != "gemini-4-neon" {
		t.Fatalf("Get(designed-by) = (%q, %v)", v, ok)
	}
	if v, ok := doc.Get("raft"); !ok || v != "" {
		t.Fatalf("Get(raft) = (%q, %v)", v, ok)
	}
	wantOrder := []string{"id", "type", "title", "designed-by", "raft", "depends_on", "status"}
	if !reflect.DeepEqual(doc.Order, wantOrder) {
		t.Fatalf("Order = %v, want %v", doc.Order, wantOrder)
	}
	if !strings.HasPrefix(doc.Body, "\n# Body\n") {
		t.Fatalf("Body = %q", doc.Body)
	}

	// Closing fence at EOF without trailing newline
	eofDoc := "---\nid: c0001\nslug: eof\n---"
	parsedEOF, err := frontmatter.Parse(eofDoc)
	if err != nil {
		t.Fatalf("Parse EOF fence: %v", err)
	}
	if parsedEOF.Format() != eofDoc {
		t.Fatalf("EOF round-trip = %q, want %q", parsedEOF.Format(), eofDoc)
	}
}

func TestSetDeleteAndSetField(t *testing.T) {
	t.Parallel()
	orig := "---\nid: c0010\n# keep\ntitle: status: keep\nstatus: new\n---\n\nstatus: keep-body\n"
	doc, err := frontmatter.Parse(orig)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := doc.Set("status", "active-a-b-c"); err != nil {
		t.Fatalf("Set existing: %v", err)
	}
	if v, ok := doc.Get("status"); !ok || v != "active-a-b-c" {
		t.Fatalf("Get(status) = (%q, %v)", v, ok)
	}
	if !strings.Contains(doc.Format(), "title: status: keep\nstatus: active-a-b-c\n---") {
		t.Fatalf("unexpected format after Set:\n%s", doc.Format())
	}

	if err := doc.Set("wont_do", "superseded"); err != nil {
		t.Fatalf("Set new: %v", err)
	}
	if !strings.Contains(doc.Format(), "status: active-a-b-c\nwont_do: superseded\n---") {
		t.Fatalf("unexpected format after append Set:\n%s", doc.Format())
	}
	if !doc.Delete("wont_do") || doc.Delete("wont_do") {
		t.Fatal("Delete returned unexpected result")
	}
	if _, ok := doc.Get("wont_do"); ok {
		t.Fatal("deleted key still present")
	}

	updated, err := frontmatter.SetField(orig, "status", "prepared-x-y-z")
	if err != nil {
		t.Fatalf("SetField: %v", err)
	}
	if !strings.Contains(updated, "title: status: keep\nstatus: prepared-x-y-z\n---") || !strings.Contains(updated, "status: keep-body\n") {
		t.Fatalf("SetField corrupted doc:\n%s", updated)
	}

	// Reject bad keys/values in Set
	for _, badKey := range []string{"", "-bad", "bad key", "bad:key", "bad\nkey"} {
		if err := doc.Set(badKey, "ok"); err == nil {
			t.Errorf("Set(%q, ok) succeeded, want error", badKey)
		}
	}
	for _, badVal := range []string{"a\nb", "a\rb"} {
		if err := doc.Set("status", badVal); err == nil {
			t.Errorf("Set(status, %q) succeeded, want error", badVal)
		}
	}
}

func TestIDListAndFormatIDList(t *testing.T) {
	t.Parallel()
	ids := frontmatter.IDList("[f0010, d0020, c0030, R0040]")
	want := []string{"f0010", "d0020", "c0030", "R0040"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("IDList = %v, want %v", ids, want)
	}
	if got := frontmatter.FormatIDList(ids); got != "[f0010, d0020, c0030, R0040]" {
		t.Fatalf("FormatIDList = %q", got)
	}
	if got := frontmatter.IDList(""); len(got) != 0 {
		t.Fatalf("IDList empty = %v", got)
	}
	if got := frontmatter.FormatIDList(nil); got != "[]" {
		t.Fatalf("FormatIDList(nil) = %q", got)
	}
}

func TestParseRejections(t *testing.T) {
	t.Parallel()
	bad := []struct {
		name string
		text string
	}{
		{"empty", ""},
		{"no-opening-fence", "id: c0010\n---\n"},
		{"unclosed", "---\nid: c0010\n"},
		{"empty-block", "---\n---\nbody\n"},
		{"empty-block-eof", "---\n---"},
		{"cr-opening", "---\r\nid: c0010\n---\n"},
		{"cr-interior", "---\nid: c0010\r\n---\n"},
		{"cr-closing", "---\nid: c0010\n---\r\n"},
		{"blank-line", "---\nid: c0010\n\nslug: a\n---\n"},
		{"whitespace-line", "---\nid: c0010\n   \nslug: a\n---\n"},
		{"duplicate-key", "---\nid: c0010\nid: c0011\n---\n"},
		{"malformed-line", "---\nid: c0010\nnot valid\n---\n"},
		{"leading-hyphen-key", "---\n-key: val\n---\n"},
	}
	for _, tc := range bad {
		if _, err := frontmatter.Parse(tc.text); err == nil {
			t.Errorf("Parse(%s) succeeded, want error", tc.name)
		}
	}
}

func TestParseIDList(t *testing.T) {
	t.Parallel()
	good := []struct {
		in   string
		want []string
	}{
		{"[]", []string{}},
		{"[ ]", []string{}},
		{"[c0090]", []string{"c0090"}},
		{"[c0090, f0010, d0020, R0001]", []string{"c0090", "f0010", "d0020", "R0001"}},
	}
	for _, tc := range good {
		got, err := frontmatter.ParseIDList(tc.in)
		if err != nil {
			t.Errorf("ParseIDList(%q) error: %v", tc.in, err)
			continue
		}
		if len(got) != len(tc.want) {
			t.Errorf("ParseIDList(%q) = %v, want %v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("ParseIDList(%q)[%d] = %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
	bad := []string{
		"",
		"c0090",
		"garbage c0090",
		"[c0090, bogus]",
		"[c00901]",
		"[c0090,]",
		"[c0090 c0091]",
		"[c0090, c0090]",
	}
	for _, in := range bad {
		if got, err := frontmatter.ParseIDList(in); err == nil {
			t.Errorf("ParseIDList(%q) = %v, want error", in, got)
		}
	}
}
