package cli

import (
	"maps"
	"strings"
	"testing"
)

func TestFrontBlockMatchesLenientFront(t *testing.T) {
	t.Parallel()
	longVal := strings.Repeat("x", 2200)
	cases := []struct {
		name      string
		text      string
		wantFound bool
		wantBlock string
		wantEnd   int
		wantMap   map[string]string
	}{
		{
			name:      "normal frontmatter",
			text:      "---\nid: c0001\ntitle: Hello\n---\n# body\n",
			wantFound: true,
			wantBlock: "id: c0001\ntitle: Hello",
			wantEnd:   len("---\nid: c0001\ntitle: Hello\n---"),
			wantMap:   map[string]string{"id": "c0001", "title": "Hello"},
		},
		{
			name:      "CRLF opening fence not matched",
			text:      "---\r\nid: c0001\r\n---\r\n",
			wantFound: false,
			wantBlock: "",
			wantEnd:   0,
			wantMap:   map[string]string{},
		},
		{
			name:      "CRLF inside frontmatter with LF fences",
			text:      "---\nid: c0001\r\ntitle: Hi\n---\n",
			wantFound: true,
			wantBlock: "id: c0001\r\ntitle: Hi",
			wantEnd:   len("---\nid: c0001\r\ntitle: Hi\n---"),
			wantMap:   map[string]string{"id": "c0001\r", "title": "Hi"},
		},
		{
			name:      "four dashes line does not close block",
			text:      "---\ntitle: a\n----\nslug: b\n---\nbody\n",
			wantFound: true,
			wantBlock: "title: a\n----\nslug: b",
			wantEnd:   len("---\ntitle: a\n----\nslug: b\n---"),
			wantMap:   map[string]string{"title": "a", "slug": "b"},
		},
		{
			name:      "frontmatter crossing 2048 bytes",
			text:      "---\ntitle: " + longVal + "\nslug: big\n---\nbody\n",
			wantFound: true,
			wantBlock: "title: " + longVal + "\nslug: big",
			wantEnd:   len("---\ntitle: " + longVal + "\nslug: big\n---"),
			wantMap:   map[string]string{"title": longVal, "slug": "big"},
		},
		{
			name:      "closing fence at EOF with no trailing newline",
			text:      "---\nslug: eof\n---",
			wantFound: true,
			wantBlock: "slug: eof",
			wantEnd:   len("---\nslug: eof\n---"),
			wantMap:   map[string]string{"slug": "eof"},
		},
		{
			name:      "empty frontmatter at EOF",
			text:      "---\n---",
			wantFound: true,
			wantBlock: "",
			wantEnd:   7,
			wantMap:   map[string]string{},
		},
		{
			name:      "empty frontmatter with body",
			text:      "---\n---\nbody\n",
			wantFound: true,
			wantBlock: "",
			wantEnd:   7,
			wantMap:   map[string]string{},
		},
		{
			name:      "no frontmatter",
			text:      "# plain markdown\n",
			wantFound: false,
			wantBlock: "",
			wantEnd:   0,
			wantMap:   map[string]string{},
		},
		{
			name:      "unclosed frontmatter",
			text:      "---\nslug: open\n",
			wantFound: false,
			wantBlock: "",
			wantEnd:   0,
			wantMap:   map[string]string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			block, closeEnd, found := FrontBlock(tc.text)
			if found != tc.wantFound || block != tc.wantBlock || closeEnd != tc.wantEnd {
				t.Fatalf("FrontBlock = (%q, %d, %v), want (%q, %d, %v)", block, closeEnd, found, tc.wantBlock, tc.wantEnd, tc.wantFound)
			}
			if found && closeEnd < len(tc.text) && tc.text[closeEnd] != '\n' {
				t.Errorf("closeEnd=%d points to %q, want '\\n'", closeEnd, tc.text[closeEnd])
			}
			got := LenientFront(tc.text)
			if !maps.Equal(got, tc.wantMap) {
				t.Errorf("LenientFront = %v, want %v", got, tc.wantMap)
			}
		})
	}
}
