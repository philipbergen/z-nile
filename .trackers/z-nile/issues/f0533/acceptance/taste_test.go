package f0533_acceptance_test

// AC3: Taste candidates from Claude sessions and guess ruling changes, inside the window, counted by distinct tickets and
// sessions, quoting only a correction's first line, in f0531's candidate form.

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tasteSessions writes two sessions, one in the main checkout's projects folder and one in a worktree's, with one correction
// repeated in both, and turns that must not count.
func tasteSessions(f *fixture) {
	now := f.now
	f.session(f.main, "aaaaaaaa-1111",
		userTurn(now.Add(-1*time.Hour), "No, keep the schedule in this ticket\nSECRET-SECOND-LINE of the correction", nil),
		userTurn(now.Add(-50*time.Minute), "please do the thing SECRET-PLAIN-TURN", nil),
		userTurn(now.Add(-40*time.Minute), "Nothing to add SECRET-NOTHING", nil),
		userTurn(now.Add(-39*time.Minute), "notable SECRET-NOTABLE", nil),
		userTurn(now.Add(-30*time.Minute), "no, sidechain SECRET-SIDECHAIN", map[string]any{"isSidechain": true}),
		userTurn(now.Add(-29*time.Minute), "no, meta SECRET-META", map[string]any{"isMeta": true}),
		userTurn(now.Add(-28*time.Minute), "no, sdk SECRET-SDK", map[string]any{"entrypoint": "sdk-cli"}),
		userTurn(now.Add(-27*time.Minute), []any{map[string]any{"type": "tool_result", "tool_use_id": "u1", "content": "no, tool SECRET-TOOL"}}, nil),
		userTurn(now.Add(-26*time.Minute), "<command-name>no</command-name> SECRET-COMMAND", nil),
		userTurn(now.Add(-10*24*time.Hour), "Instead use cron SECRET-OLD", nil),
		`{"type":"user", not json SECRET-BROKEN`,
	)
	f.session(filepath.Join(f.main, ".worktree", "demo"), "bbbbbbbb-2222",
		userTurn(now.Add(-2*time.Hour), []any{map[string]any{"type": "text", "text": "no,  keep the SCHEDULE in this ticket"}}, nil),
		userTurn(now.Add(-2*time.Hour), "Nothing to add SECRET-NOTHING", nil),
		userTurn(now.Add(-2*time.Hour), "notable SECRET-NOTABLE", nil),
		userTurn(now.Add(-2*time.Hour), "no, sidechain SECRET-SIDECHAIN", map[string]any{"isSidechain": true}),
		userTurn(now.Add(-2*time.Hour), "no, meta SECRET-META", map[string]any{"isMeta": true}),
		userTurn(now.Add(-2*time.Hour), "no, sdk SECRET-SDK", map[string]any{"entrypoint": "sdk-cli"}),
		userTurn(now.Add(-2*time.Hour), []any{map[string]any{"type": "tool_result", "tool_use_id": "u1", "content": "no, tool SECRET-TOOL"}}, nil),
		userTurn(now.Add(-2*time.Hour), "instead use cron", nil),
	)
}

// utcDate is t's UTC date, the date f0531's candidate lines carry.
func utcDate(t time.Time) string { return t.UTC().Format("2006-01-02") }

func TestF0533TasteFromTwoSessions(t *testing.T) {
	f := newFixture(t)
	tasteSessions(f)
	sec := section(f.mustDream(nil), "Taste candidates")
	want := "- " + utcDate(f.now.Add(-time.Hour)) + ", dream claude/aaaaaaaa, claude/bbbbbbbb: No, keep the schedule in this ticket"
	if !strings.Contains(sec, want+"\n") {
		t.Errorf("Taste candidates lacks %q:\n%s", want, sec)
	}
	if strings.Count(sec, "- ") != 1 {
		t.Errorf("Taste candidates holds more than the one candidate:\n%s", sec)
	}
}

func TestF0533TasteFromRulingChanges(t *testing.T) {
	f := newFixture(t)
	now := f.now
	f.seedItem("f0110", false, "", map[string]string{"rework.md": reworkText([3]string{isoUTC(now.Add(-time.Hour)), "G1", "Don't add a flag"})})
	f.seedItem("f0111", false, "", map[string]string{"rework.md": reworkText([3]string{isoUTC(now.Add(-30 * time.Minute)), "G3", "don't add a FLAG"})})
	f.seedItem("f0112", false, "", map[string]string{"rework.md": reworkText([3]string{isoUTC(now.Add(-20 * time.Minute)), "none", "don't add a flag"})})
	f.seedItem("f0113", false, "", map[string]string{"rework.md": reworkText([3]string{isoUTC(now.Add(-9 * 24 * time.Hour)), "G2", "don't add a flag"})})
	// two entries of one ticket are one ticket: alone they make no candidate
	f.seedItem("f0114", false, "", map[string]string{"rework.md": reworkText(
		[3]string{isoUTC(now.Add(-3 * time.Hour)), "G1", "Instead split it"}, [3]string{isoUTC(now.Add(-2 * time.Hour)), "G2", "instead split it"})})
	// one ticket's entry and one session make two sources
	f.seedItem("f0115", false, "", map[string]string{"rework.md": reworkText([3]string{isoUTC(now.Add(-4 * time.Hour)), "G1", "wrong folder"})})
	f.session(f.main, "dddddddd-4444", userTurn(now.Add(-5*time.Hour), "Wrong folder", nil))
	// two older candidates whose newest occurrences are at one time: they follow the newer ones and sort by their text, so
	// neither the text order alone nor the time order alone gives the order the report prints
	f.seedItem("f0116", false, "", map[string]string{"rework.md": reworkText([3]string{isoUTC(now.Add(-6 * time.Hour)), "G1", "instead keep both"})})
	f.seedItem("f0117", false, "", map[string]string{"rework.md": reworkText([3]string{isoUTC(now.Add(-8 * time.Hour)), "G1", "Instead keep both"})})
	f.seedItem("f0118", false, "", map[string]string{"rework.md": reworkText([3]string{isoUTC(now.Add(-6 * time.Hour)), "G1", "no, add a note"})})
	f.seedItem("f0119", false, "", map[string]string{"rework.md": reworkText([3]string{isoUTC(now.Add(-7 * time.Hour)), "G1", "No, add a note"})})
	f.commitPush("rework entries")
	sec := section(f.mustDream(nil), "Taste candidates")
	for _, want := range []string{
		"- " + utcDate(now.Add(-30*time.Minute)) + ", dream f0110 rework W1, f0111 rework W1: don't add a FLAG\n",
		"- " + utcDate(now.Add(-4*time.Hour)) + ", dream claude/dddddddd, f0115 rework W1: wrong folder\n",
	} {
		if !strings.Contains(sec, want) {
			t.Errorf("Taste candidates lacks %q:\n%s", want, sec)
		}
	}
	order := []string{": don't add a FLAG\n", ": wrong folder\n", ": instead keep both\n", ": no, add a note\n"}
	for i := 1; i < len(order); i++ {
		if a, b := strings.Index(sec, order[i-1]), strings.Index(sec, order[i]); a < 0 || b < 0 || a > b {
			t.Errorf("Taste candidates are not newest first, then by text (%q before %q):\n%s", order[i-1], order[i], sec)
		}
	}
	for _, never := range []string{"f0112", "f0113", "f0114"} {
		if strings.Contains(sec, never) {
			t.Errorf("Taste candidates holds %s (a rework naming no guess, one outside the window, or two entries of one ticket):\n%s", never, sec)
		}
	}
}

func TestF0533TasteKeepsOutsideTheWindowAndNonTurns(t *testing.T) {
	f := newFixture(t)
	tasteSessions(f)
	sec := section(f.mustDream(nil), "Taste candidates")
	for _, never := range []string{"Instead use cron", "instead use cron", "Nothing to add", "notable", "sidechain", "meta", "sdk", "tool", "command-name"} {
		if strings.Contains(sec, never) {
			t.Errorf("Taste candidates holds %q, which is outside the window or not a person's correction:\n%s", never, sec)
		}
	}
	report := f.mustDream(nil, "--since", "1d")
	if !strings.Contains(section(report, "Taste candidates"), "claude/aaaaaaaa, claude/bbbbbbbb") {
		t.Errorf("with --since 1d the two corrections of the last hours are not a candidate:\n%s", report)
	}
}

func TestF0533TasteQuotesOnlyTheCorrectionLine(t *testing.T) {
	f := newFixture(t)
	tasteSessions(f)
	report := f.mustDream(nil)
	if strings.Contains(report, "SECRET-") {
		t.Errorf("the report quotes transcript text that is not a candidate's first line:\n%s", report)
	}
	if !strings.Contains(report, "2 claude sessions") {
		t.Errorf("the Read line does not count the 2 claude sessions:\n%s", report)
	}
	if !strings.Contains(report, "\nNot read: grok, cursor, kimi and agy sessions") {
		t.Errorf("the report does not say which sessions it did not read:\n%s", report)
	}
}
