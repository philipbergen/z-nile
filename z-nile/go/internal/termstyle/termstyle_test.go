package termstyle

import (
	"bytes"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	testSGRRe  = regexp.MustCompile(`\x1b\[([0-9;]*)m`)
	testCSIRe  = regexp.MustCompile(`\x1b\[([0-9;]*)([A-Za-z])`)
	testOSC8Re = regexp.MustCompile(`\x1b\]8;;([^\x07\x1b]*)(?:\x07|\x1b\\)`)
)

func testStripANSI(s string) string {
	s = testOSC8Re.ReplaceAllString(s, "")
	return testCSIRe.ReplaceAllString(s, "")
}

func testIsPurpleRGB(r, g, b int) bool {
	rf, gf, bf := float64(r)/255.0, float64(g)/255.0, float64(b)/255.0
	mx := math.Max(rf, math.Max(gf, bf))
	mn := math.Min(rf, math.Min(gf, bf))
	delta := mx - mn
	if delta == 0 {
		return false
	}
	l := (mx + mn) / 2.0
	sat := delta / (1.0 - math.Abs(2.0*l-1.0))
	if sat < 0.25 {
		return false
	}
	var h float64
	switch mx {
	case rf:
		h = 60.0 * math.Mod((gf-bf)/delta, 6.0)
	case gf:
		h = 60.0 * ((bf-rf)/delta + 2.0)
	default:
		h = 60.0 * ((rf-gf)/delta + 4.0)
	}
	if h < 0 {
		h += 360.0
	}
	return h >= 260.0 && h <= 320.0
}

func testAssertNoPurple(t *testing.T, label, s string) {
	t.Helper()
	for _, m := range testSGRRe.FindAllStringSubmatch(s, -1) {
		if m[1] == "" {
			continue
		}
		parts := strings.Split(m[1], ";")
		for i := 0; i < len(parts); i++ {
			n, err := strconv.Atoi(parts[i])
			if err != nil {
				continue
			}
			if n == 35 || n == 45 || n == 95 || n == 105 {
				t.Fatalf("%s emitted disallowed magenta/purple SGR code %d in %q", label, n, m[0])
			}
			if (n == 38 || n == 48) && i+2 < len(parts) && parts[i+1] == "5" {
				idx, err := strconv.Atoi(parts[i+2])
				if err == nil && (idx == 5 || idx == 13) {
					t.Fatalf("%s emitted disallowed 256-color index %d", label, idx)
				}
				i += 2
			} else if (n == 38 || n == 48) && i+4 < len(parts) && parts[i+1] == "2" {
				r, errR := strconv.Atoi(parts[i+2])
				g, errG := strconv.Atoi(parts[i+3])
				b, errB := strconv.Atoi(parts[i+4])
				if errR == nil && errG == nil && errB == nil && testIsPurpleRGB(r, g, b) {
					t.Fatalf("%s emitted disallowed purple truecolor rgb(%d,%d,%d)", label, r, g, b)
				}
				i += 4
			}
		}
	}
}

func TestParseColorMode(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		raw  string
		want ColorMode
	}{
		{"", ColorAuto},
		{"auto", ColorAuto},
		{"always", ColorAlways},
		{"never", ColorNever},
		{"ALWAYS", ColorAlways},
	} {
		got, err := ParseColorMode(tc.raw)
		if err != nil || got != tc.want {
			t.Fatalf("ParseColorMode(%q) = (%q, %v), want (%q, nil)", tc.raw, got, err, tc.want)
		}
	}
	if _, err := ParseColorMode("bogus"); err == nil ||
		!strings.Contains(err.Error(), "auto") ||
		!strings.Contains(err.Error(), "always") ||
		!strings.Contains(err.Error(), "never") {
		t.Fatalf("ParseColorMode(bogus) err = %v, want error naming auto, always, never", err)
	}
}

func TestExtractColorFlag(t *testing.T) {
	t.Parallel()
	rest, mode, err := ExtractColorFlag([]string{"status", "--no-color", "f0010"})
	if err != nil || mode != ColorNever || strings.Join(rest, ",") != "status,f0010" {
		t.Fatalf("got (%v, %q, %v)", rest, mode, err)
	}
	rest, mode, err = ExtractColorFlag([]string{"--color=always", "list"})
	if err != nil || mode != ColorAlways || strings.Join(rest, ",") != "list" {
		t.Fatalf("got (%v, %q, %v)", rest, mode, err)
	}
	rest, mode, err = ExtractColorFlag([]string{"--color", "never", "list"})
	if err != nil || mode != ColorNever || strings.Join(rest, ",") != "list" {
		t.Fatalf("got (%v, %q, %v)", rest, mode, err)
	}
	// Stops at --
	rest, mode, err = ExtractColorFlag([]string{"cmd", "--", "--color=always"})
	if err != nil || mode != ColorAuto || strings.Join(rest, ",") != "cmd,--,--color=always" {
		t.Fatalf("stop at --: got (%v, %q, %v)", rest, mode, err)
	}
	// Errors
	for _, bad := range [][]string{{"--color"}, {"--color=invalid"}, {"--color", "purple"}} {
		if _, _, err := ExtractColorFlag(bad); err == nil ||
			!strings.Contains(err.Error(), "auto") ||
			!strings.Contains(err.Error(), "always") ||
			!strings.Contains(err.Error(), "never") {
			t.Fatalf("ExtractColorFlag(%v) err = %v, want error naming auto, always, never", bad, err)
		}
	}
}

func TestDetect(t *testing.T) {
	t.Parallel()
	noTTY := func() bool { return false }
	yesTTY := func() bool { return true }

	p := Detect(nil, []string{"LC_ALL=en_US.UTF-8"}, ColorAuto, noTTY)
	if p.Color || p.Layout || p.Unicode || p.Hyperlinks || p.TrueColor || p.Width != 80 {
		t.Fatalf("piped auto profile unexpected: %+v", p)
	}

	p = Detect(nil, []string{"NO_COLOR=1", "LC_ALL=en_US.UTF-8"}, ColorAuto, yesTTY)
	if p.Color || !p.Layout || !p.Unicode {
		t.Fatalf("NO_COLOR tty profile unexpected: %+v", p)
	}

	p = Detect(nil, []string{"TERM=dumb", "LC_ALL=en_US.UTF-8", "COLORTERM=truecolor"}, ColorAuto, yesTTY)
	if p.Color || p.Unicode || p.Hyperlinks || p.TrueColor || !p.Layout {
		t.Fatalf("TERM=dumb tty profile unexpected: %+v", p)
	}

	p = Detect(nil, []string{"TERM=dumb", "LC_ALL=en_US.UTF-8", "COLORTERM=truecolor"}, ColorAlways, noTTY)
	if !p.Color || !p.Layout || p.Unicode || p.Hyperlinks || p.TrueColor {
		t.Fatalf("TERM=dumb always profile unexpected: %+v", p)
	}

	p = Detect(nil, []string{"LC_ALL=en_US.UTF-8", "COLORTERM=truecolor", "COLUMNS=120"}, ColorAlways, noTTY)
	if !p.Color || !p.Layout || !p.Unicode || !p.Hyperlinks || !p.TrueColor || p.Width != 120 {
		t.Fatalf("truecolor always profile unexpected: %+v", p)
	}

	p = Detect(nil, []string{"LC_ALL=en_US.UTF-8", "COLORTERM=truecolor", "ZN_HYPERLINKS=0"}, ColorAlways, noTTY)
	if p.Hyperlinks || !p.Color {
		t.Fatalf("ZN_HYPERLINKS=0 should disable hyperlinks while keeping color: %+v", p)
	}

	p = Detect(nil, []string{"LC_ALL=C", "LANG=C"}, ColorAlways, noTTY)
	if p.Unicode {
		t.Fatalf("LC_ALL=C should disable unicode: %+v", p)
	}

	p = Detect(nil, []string{"COLUMNS=10"}, ColorAlways, noTTY)
	if p.Width != 40 {
		t.Fatalf("Width should clamp low to 40, got %d", p.Width)
	}
	p = Detect(nil, []string{"COLUMNS=999"}, ColorAlways, noTTY)
	if p.Width != 400 {
		t.Fatalf("Width should clamp high to 400, got %d", p.Width)
	}
	p = Detect(nil, []string{"TERM_PROGRAM=iTerm.app"}, ColorAlways, noTTY)
	if !p.Hyperlinks {
		t.Fatalf("TERM_PROGRAM=iTerm.app should enable hyperlinks: %+v", p)
	}
	p = Detect(nil, []string{"KITTY_WINDOW_ID=1"}, ColorAlways, noTTY)
	if !p.Hyperlinks {
		t.Fatalf("KITTY_WINDOW_ID should enable hyperlinks: %+v", p)
	}
	p = Detect(nil, []string{"ZN_HYPERLINKS=1"}, ColorAlways, noTTY)
	if !p.Hyperlinks {
		t.Fatalf("ZN_HYPERLINKS=1 should enable hyperlinks: %+v", p)
	}
}

func TestPaletteNoPurple(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		p    Profile
	}{
		{"ansi16", Profile{Color: true, Layout: true, Unicode: true}},
		{"truecolor", Profile{Color: true, Layout: true, Unicode: true, TrueColor: true}},
	} {
		styles := []struct {
			name string
			out  string
		}{
			{"Bold", tc.p.Bold("x")},
			{"Dim", tc.p.Dim("x")},
			{"Accent", tc.p.Accent("x")},
			{"Green", tc.p.Green("x")},
			{"Red", tc.p.Red("x")},
			{"Amber", tc.p.Amber("x")},
			{"Teal", tc.p.Teal("x")},
			{"Cobalt", tc.p.Cobalt("x")},
			{"Lime", tc.p.Lime("x")},
			{"Orange", tc.p.Orange("x")},
		}
		for _, ty := range []string{"feature", "chore", "defect", "other"} {
			styles = append(styles, struct{ name, out string }{"type:" + ty, tc.p.TypeStyle(ty)})
		}
		for _, st := range []string{"active", "prepared", "preparing", "new", "done", "closed", "retired", "backlog", "ok", "PASS", "FAIL", "error", "warning", "design", "build", "both", "wait", "back", "land"} {
			styles = append(styles, struct{ name, out string }{"state:" + st, tc.p.StateStyle(st)})
		}
		for w := 1; w <= 6; w++ {
			styles = append(styles, struct{ name, out string }{"wave", tc.p.WaveStyle(w)})
		}
		for _, s := range styles {
			testAssertNoPurple(t, tc.name+"/"+s.name, s.out)
		}
		if tc.p.TypeStyle("feature") == tc.p.TypeStyle("chore") ||
			tc.p.TypeStyle("chore") == tc.p.TypeStyle("defect") ||
			tc.p.TypeStyle("feature") == tc.p.TypeStyle("defect") {
			t.Fatalf("%s: type colors must be distinct", tc.name)
		}
	}

	plain := Profile{}
	if plain.Bold("x") != "x" || plain.TypeStyle("feature") != "feature" || plain.StateStyle("active") != "active" {
		t.Fatalf("disabled profile must return input verbatim")
	}
}

func TestLayoutHelpers(t *testing.T) {
	t.Parallel()
	p := Profile{Color: true, Layout: true, Unicode: true, Hyperlinks: true, Width: 60}

	styled := p.Green("hello")
	if got := VisibleWidth(styled); got != 5 {
		t.Fatalf("VisibleWidth(%q) = %d, want 5", styled, got)
	}
	linked := p.Hyperlink("file:///a/b", "f0010")
	if got := VisibleWidth(linked); got != 5 {
		t.Fatalf("VisibleWidth(hyperlink) = %d, want 5", got)
	}
	// Control chars stripped from hyperlink URL.
	dirty := p.Hyperlink("file:///a\x07\x1b\n/b\x7f", "f0010")
	if strings.Contains(dirty, "\n") || strings.Contains(dirty, "\x7f") || strings.Contains(dirty, "a\x07") {
		t.Fatalf("Hyperlink did not sanitize control chars: %q", dirty)
	}

	if got := Truncate("abcdefghij", 6, true); got != "abcde…" {
		t.Fatalf("Truncate unicode = %q, want %q", got, "abcde…")
	}
	if got := Truncate("abcdefghij", 6, false); got != "abc..." {
		t.Fatalf("Truncate ascii = %q, want %q", got, "abc...")
	}
	if got := Truncate("héllo world", 4, true); got != "hél…" {
		t.Fatalf("Truncate utf8 rune = %q, want %q", got, "hél…")
	}

	if got := FileURL("/tmp/my repo/f0010.md"); got != "file:///tmp/my%20repo/f0010.md" {
		t.Fatalf("FileURL = %q", got)
	}
	if got := PRURL("git@github.com:org/repo.git", "42"); got != "https://github.com/org/repo/pull/42" {
		t.Fatalf("PRURL ssh = %q", got)
	}
	if got := PRURL("https://github.com/org/repo.git", "7"); got != "https://github.com/org/repo/pull/7" {
		t.Fatalf("PRURL https = %q", got)
	}
	if got := PRURL("https://gitlab.com/org/repo.git", "7"); got != "" {
		t.Fatalf("PRURL non-github = %q, want empty", got)
	}

	if got := p.Bar(5, 10, 8); testStripANSI(got) != "████░░░░" {
		t.Fatalf("Bar unicode = %q", testStripANSI(got))
	}
	ascii := Profile{Color: false, Layout: true, Unicode: false, Width: 60}
	if got := ascii.Bar(15, 10, 4); got != "####" {
		t.Fatalf("Bar clamp high ascii = %q", got)
	}
	if got := ascii.Bar(-1, 10, 4); got != "----" {
		t.Fatalf("Bar clamp low ascii = %q", got)
	}

	cols := []Column{
		{Header: "ID", MinWidth: 5},
		{Header: "TITLE", Flex: true},
	}
	rows := [][]string{
		{"f0010", strings.Repeat("word ", 20)},
	}
	tbl := p.RenderTable(cols, rows)
	for _, line := range strings.Split(strings.TrimRight(tbl, "\n"), "\n") {
		if w := VisibleWidth(line); w > p.Width {
			t.Fatalf("table line width %d > %d: %q", w, p.Width, testStripANSI(line))
		}
	}
	if !strings.Contains(testStripANSI(tbl), "…") {
		t.Fatalf("expected ellipsis in wrapped flex table:\n%s", testStripANSI(tbl))
	}
}

func TestLineWriter(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	lw := NewLineWriter(&buf, func(line string) string { return "[" + line + "]" })
	if _, err := lw.Write([]byte("hel")); err != nil {
		t.Fatal(err)
	}
	if _, err := lw.Write([]byte("lo\nwor")); err != nil {
		t.Fatal(err)
	}
	if err := lw.Close(); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "[hello]\n[wor]" {
		t.Fatalf("LineWriter = %q, want %q", got, "[hello]\n[wor]")
	}
}

func TestStyleMetrics(t *testing.T) {
	t.Parallel()
	p := Profile{Color: true, Layout: true, Unicode: true, TrueColor: true, Width: 80}
	in := strings.Join([]string{
		"Cost per issue (done issues with spend).",
		"| issue | type | added |",
		"|---|---|---|",
		"| c0014 | chore | 40 |",
		"rework: 15.0% (target 20%)",
	}, "\n") + "\n"
	out := p.StyleMetrics(in)
	testAssertNoPurple(t, "metrics", out)
	plain := testStripANSI(out)
	if !strings.Contains(plain, "c0014") || !strings.Contains(plain, "15.0%") {
		t.Fatalf("StyleMetrics lost content:\n%s", plain)
	}
	if !strings.Contains(out, "\x1b[") {
		t.Fatalf("StyleMetrics produced no ANSI codes")
	}
}

func TestRenderTableTruncatesStyledFlexCellSafely(t *testing.T) {
	t.Parallel()
	p := Profile{Color: true, Layout: true, Unicode: true, Hyperlinks: true, Width: 30}
	cols := []Column{
		{Header: "ID", MinWidth: 5},
		{Header: "TITLE", Flex: true},
	}
	styledCell := p.Hyperlink("https://example.invalid/item", "Very long linked title ") + p.Dim("(won't do: duplicate of another item)")
	tbl := p.RenderTable(cols, [][]string{{"c0010", styledCell}})
	lines := strings.Split(strings.TrimRight(tbl, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d:\n%s", len(lines), tbl)
	}
	row := lines[1]
	if w := VisibleWidth(row); w > p.Width {
		t.Fatalf("row visible width %d > %d: %q", w, p.Width, testStripANSI(row))
	}
	if !strings.Contains(row, "\x1b]8;;\x07") {
		t.Fatalf("expected closed OSC 8 sequence in truncated row: %q", row)
	}
	if strings.Contains(row, "\x1b[2m") && !strings.HasSuffix(strings.TrimRight(row, " "), "\x1b[0m…") {
		t.Fatalf("expected dim SGR reset before ellipsis in row: %q", row)
	}
	if strings.Contains(row, "\x1b[…") || strings.Contains(row, "\x1b[...") {
		t.Fatalf("corrupted escape sequence in row: %q", row)
	}

	// Specifically test truncation inside an active Dim SGR sequence.
	dimOnly := p.Dim("123456789012345678901234567890")
	dimTbl := p.RenderTable(cols, [][]string{{"c0011", dimOnly}})
	dimRow := strings.Split(strings.TrimRight(dimTbl, "\n"), "\n")[1]
	if !strings.Contains(dimRow, "\x1b[0m…") {
		t.Fatalf("expected SGR reset before ellipsis for dim cell: %q", dimRow)
	}
	if w := VisibleWidth(dimRow); w > p.Width {
		t.Fatalf("dim row visible width %d > %d: %q", w, p.Width, testStripANSI(dimRow))
	}
}

func TestStateStyleTextPreservesExactTokenContract(t *testing.T) {
	t.Parallel()
	p := Profile{Color: true, Layout: true, Unicode: true, Width: 80}
	if got := p.StateStyle("active 1"); got != "active 1" {
		t.Fatalf("StateStyle must remain exact-token, got %q", got)
	}
	active := p.StateStyleText("active", "active 1")
	preparing := p.StateStyleText("preparing", "preparing 2")
	prepared := p.StateStyleText("prepared", "prepared 3")
	newItem := p.StateStyleText("new", "new 4")
	for name, s := range map[string]string{
		"active": active, "preparing": preparing, "prepared": prepared, "new": newItem,
	} {
		if !strings.Contains(s, "\x1b[") {
			t.Fatalf("StateStyleText(%s) produced no ANSI escape: %q", name, s)
		}
		testAssertNoPurple(t, name, s)
	}
	if active == preparing || active == prepared || preparing == prepared || active == newItem {
		t.Fatalf("expected distinct styles for states: %q %q %q %q", active, preparing, prepared, newItem)
	}
}

func TestLinkPRs(t *testing.T) {
	t.Parallel()
	p := Profile{Color: true, Layout: true, Unicode: true, Hyperlinks: true, Width: 80}
	got := p.LinkPRs("merge feat (#123) and ref #42, ignore foo#9", "git@github.com:org/repo.git")
	if !strings.Contains(got, "\x1b]8;;https://github.com/org/repo/pull/123\x07#123\x1b]8;;\x07") {
		t.Fatalf("missing OSC 8 link for #123: %q", got)
	}
	if !strings.Contains(got, "\x1b]8;;https://github.com/org/repo/pull/42\x07#42\x1b]8;;\x07") {
		t.Fatalf("missing OSC 8 link for #42: %q", got)
	}
	if strings.Contains(got, "pull/9") {
		t.Fatalf("unexpected PR link for foo#9: %q", got)
	}
	if plain := p.LinkPRs("merge (#123)", "https://gitlab.com/org/repo.git"); plain != "merge (#123)" {
		t.Fatalf("expected unchanged text for non-github remote, got %q", plain)
	}
	noLinks := Profile{Color: true, Layout: true, Unicode: true, Hyperlinks: false, Width: 80}
	if plain := noLinks.LinkPRs("merge (#123)", "git@github.com:org/repo.git"); plain != "merge (#123)" {
		t.Fatalf("expected unchanged text when Hyperlinks=false, got %q", plain)
	}
}
