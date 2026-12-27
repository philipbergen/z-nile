package porttest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKzoneStderr(t *testing.T) {
	t.Parallel()
	const sampleWarn = "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000)\n"

	t.Run("non-work cases pass through unchanged", func(t *testing.T) {
		t.Parallel()
		rec := "$ zn dispatch new\nexit 0\n--- stdout\n--- stderr\n" + sampleWarn
		for _, name := range []string{"", "dispatch/new", "work", "workx/foo", "a/work/b"} {
			got, err := portKzoneStderr(name, rec)
			if err != nil {
				t.Fatalf("%q: unexpected err: %v", name, err)
			}
			if got != rec {
				t.Errorf("%q: changed record:\n%s", name, portDiff(rec, got))
			}
		}
	})

	t.Run("clean work goldens pass through byte-for-byte", func(t *testing.T) {
		t.Parallel()
		for _, name := range []string{"work/nothing-ready", "work/takes-a-ready-raft"} {
			raw, err := os.ReadFile(filepath.Join("testdata", "port", goldenName(name)))
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			want := string(raw)
			got, err := portKzoneStderr(name, want)
			if err != nil {
				t.Fatalf("%s: unexpected err: %v", name, err)
			}
			if got != want {
				t.Errorf("%s: clean golden changed:\n%s", name, portDiff(want, got))
			}
		}
	})

	t.Run("strips well-formed warning lines in stderr at any position", func(t *testing.T) {
		t.Parallel()
		const want = "$ zn work next\nexit 0\n--- stdout\nok\n--- stderr\n" +
			"zn: note\n" +
			"$ zn work status\nexit 0\n--- stdout\n--- stderr\n"
		cases := map[string]string{
			"before existing stderr": "$ zn work next\nexit 0\n--- stdout\nok\n--- stderr\n" +
				sampleWarn + "zn: note\n" +
				"$ zn work status\nexit 0\n--- stdout\n--- stderr\n",
			"after existing stderr": "$ zn work next\nexit 0\n--- stdout\nok\n--- stderr\n" +
				"zn: note\n" + sampleWarn +
				"$ zn work status\nexit 0\n--- stdout\n--- stderr\n",
			"in empty stderr block": "$ zn work next\nexit 0\n--- stdout\nok\n--- stderr\n" +
				"zn: note\n" +
				"$ zn work status\nexit 0\n--- stdout\n--- stderr\n" + sampleWarn,
			"multiple blocks": "$ zn work next\nexit 0\n--- stdout\nok\n--- stderr\n" +
				sampleWarn + "zn: note\n" +
				"$ zn work status\nexit 0\n--- stdout\n--- stderr\n" + sampleWarn,
			"multiple warnings in one block": "$ zn work next\nexit 0\n--- stdout\nok\n--- stderr\n" +
				sampleWarn + "zn: note\n" + sampleWarn +
				"$ zn work status\nexit 0\n--- stdout\n--- stderr\n",
			"zero values": "$ zn work next\nexit 0\n--- stdout\nok\n--- stderr\n" +
				"data.kalloc.1024: 0 (warn 0, refuse 0)\nzn: note\n" +
				"$ zn work status\nexit 0\n--- stdout\n--- stderr\n",
			"d0426 warn suffix": "$ zn work next\nexit 0\n--- stdout\nok\n--- stderr\n" +
				"data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000) — a reboot is due (panicked at 5000000, d0426)\nzn: note\n" +
				"$ zn work status\nexit 0\n--- stdout\n--- stderr\n",
			"d0426 refuse suffix": "$ zn work next\nexit 0\n--- stdout\nok\n--- stderr\n" +
				"data.kalloc.1024: 10000001 (warn 5000000, refuse 10000000) — not started: reboot now (panicked at 10000000, d0426)\nzn: note\n" +
				"$ zn work status\nexit 0\n--- stdout\n--- stderr\n",
		}
		for label, in := range cases {
			got, err := portKzoneStderr("work/nothing-ready", in)
			if err != nil {
				t.Errorf("%s: unexpected err: %v", label, err)
				continue
			}
			if got != want {
				t.Errorf("%s: diff:\n%s", label, portDiff(want, got))
			}
		}
	})

	t.Run("does not strip kalloc lines outside stderr blocks", func(t *testing.T) {
		t.Parallel()
		sections := []string{
			"--- stdout\n" + sampleWarn,
			"--- file a.txt\n" + sampleWarn,
			"--- git status\n" + sampleWarn,
			"--- origin main\n" + sampleWarn,
		}
		for _, sec := range sections {
			in := "$ zn work next\nexit 0\n" + sec + "--- stderr\n"
			got, err := portKzoneStderr("work/nothing-ready", in)
			if err != nil {
				t.Errorf("%q: unexpected err: %v", sec, err)
				continue
			}
			if got != in {
				t.Errorf("%q: modified non-stderr section:\n%s", sec, portDiff(in, got))
			}
		}
	})

	t.Run("exits stderr state on next command or section header", func(t *testing.T) {
		t.Parallel()
		in := "$ zn work next\nexit 0\n--- stdout\n--- stderr\n" +
			"$ zn work next\nexit 0\n--- stdout\n" + sampleWarn + "--- stderr\n" +
			"--- file out.txt\n" + sampleWarn
		got, err := portKzoneStderr("work/nothing-ready", in)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got != in {
			t.Errorf("stripped line after leaving stderr:\n%s", portDiff(in, got))
		}
	})

	t.Run("does not strip other stderr lines", func(t *testing.T) {
		t.Parallel()
		lines := []string{
			"zn: no CLI is named\n",
			"prefix data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000)\n",
			"data.kalloc.2048: 5000001 (warn 5000000, refuse 10000000)\n",
		}
		for _, l := range lines {
			in := "$ zn work next\nexit 0\n--- stdout\n--- stderr\n" + l
			got, err := portKzoneStderr("work/nothing-ready", in)
			if err != nil {
				t.Errorf("%q: unexpected err: %v", l, err)
				continue
			}
			if got != in {
				t.Errorf("%q: stripped non-matching stderr line:\n%s", l, portDiff(in, got))
			}
		}
	})

	t.Run("fails closed on malformed data.kalloc.1024 lines in work stderr", func(t *testing.T) {
		t.Parallel()
		bad := map[string]string{
			"no trailing newline":  "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000)",
			"non-numeric count":    "data.kalloc.1024: abc (warn 5000000, refuse 10000000)\n",
			"non-numeric warn":     "data.kalloc.1024: 5000001 (warn x, refuse 10000000)\n",
			"non-numeric refuse":   "data.kalloc.1024: 5000001 (warn 5000000, refuse y)\n",
			"trailing junk":        "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000) extra\n",
			"missing spaces":       "data.kalloc.1024: 5000001 (warn 5000000,refuse 10000000)\n",
			"empty value":          "data.kalloc.1024:\n",
			"negative count":       "data.kalloc.1024: -1 (warn 5000000, refuse 10000000)\n",
			"crlf":                 "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000)\r\n",
			"unknown suffix":       "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000) — something else (panicked at 5000000, d0426)\n",
			"wrong ticket id":      "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000) — a reboot is due (panicked at 5000000, d0427)\n",
			"non-numeric panic":    "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000) — not started: reboot now (panicked at abc, d0426)\n",
			"suffix trailing junk": "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000) — a reboot is due (panicked at 5000000, d0426) extra\n",
		}
		for label, line := range bad {
			in := "$ zn work next\nexit 0\n--- stdout\n--- stderr\n" + line
			if _, err := portKzoneStderr("work/nothing-ready", in); err == nil {
				t.Errorf("%s: expected error for malformed line %q, got nil", label, line)
			} else if !strings.Contains(err.Error(), "data.kalloc.1024") {
				t.Errorf("%s: error should name data.kalloc.1024, got %q", label, err.Error())
			}
		}
	})
}
