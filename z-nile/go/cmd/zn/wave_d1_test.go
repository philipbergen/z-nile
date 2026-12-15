package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/livecmd"
	"znile/internal/payload"
)

// Calls that end before their command's real job, so no test starts a gate, a model or a browser.
var (
	waveD1Guarded = [][]string{{"idea"}, {"work", "--nope", "x"}, {"watch-bootstrap"}, {"watch-kick"}, {"watch-net"}}
	waveD1Free    = [][]string{{"affected"}, {"roots"}, {"guard-bash"}, {"preflight", "--nope"}, {"specs", "nope"}, {"reach-check", "nope"}, {"watch-check"}, {"vacuous-exempt", "--nope"}}
	waveD1Lune    = []string{"preflight", "specs", "watch-net"}
)

func TestWaveD1(t *testing.T) {
	t.Parallel()
	checkNative(t, setupWaveCRepo(t), []portedCall{
		{[]string{"preflight", "--nope"}, 2, "usage: zn preflight"},
		{[]string{"specs", "nope"}, 2, "usage: specs"},
		{[]string{"reach-check", "nope"}, 2, "unknown argument nope"},
		{[]string{"vacuous-exempt", "--nope"}, 2, "usage:"},
		{[]string{"idea"}, 1, "usage: idea <id>"},
		{[]string{"work", "--nope", "x"}, 1, "unknown option --nope"},
		{[]string{"work", "queue", "extra"}, 1, "usage: ./zn work queue"},
		{[]string{"watch-bootstrap"}, 0, ""},
	})
}

func TestWaveD1GuardRepoRoot(t *testing.T) {
	t.Parallel()
	checkRepoGuard(t, waveD1Guarded, false)
	checkRepoGuard(t, waveD1Free, true)
}

func TestWaveD1HostRefusal(t *testing.T) {
	t.Parallel()
	var names []string
	for name := range waveD1 {
		names = append(names, name)
	}
	checkHostRefusal(t, names)
}

func TestWaveD1PureGoNoPayloadExtract(t *testing.T) {
	t.Parallel()
	starts := func(call []string) bool { return slices.Contains(waveD1Lune, call[0]) }
	calls := slices.Concat(waveD1Guarded, waveD1Free)
	repo := setupWaveCRepo(t)
	checkExtracts(t, repo, slices.DeleteFunc(slices.Clone(calls), starts), false)
	checkExtracts(t, repo, slices.DeleteFunc(slices.Clone(calls), func(c []string) bool { return !starts(c) }), true)
}

// A repository with nothing of z-nile in it still gets the skill, and the app this binary carries.
func TestWaveD1WorkUIEmptyRepo(t *testing.T) {
	t.Parallel()
	repo := resolved(t)
	gitOut(t, repo, "init", "-q", "-b", "main")
	f, starts := portedFake(t, repo)
	f.d.env = slices.DeleteFunc(f.d.env, func(kv string) bool { return kv == "ZN_LIVE=off" })
	p := packWaveCPayload(t, "#!/bin/sh\nexit 97\n")
	f.d.embedded = func() (payload.Payload, bool) { return p, true }
	root := ""
	f.d.runApp = func(_ []string, opts livecmd.Options) int { root = opts.AppRoot; return 0 }
	if code := run([]string{"work", "--ui"}, f.d); code != 0 || *starts != 0 || !strings.Contains(f.out.String(), "# Work") {
		t.Fatalf("exit %d, %d engines, stderr %q, stdout %.80q", code, *starts, f.errOut.String(), f.out.String())
	}
	if filepath.Base(root) != "app" {
		t.Errorf("the app's root is %q, want the one this binary carries", root)
	}
}

// With a live binary the app is opened through it, on the page of the checkout it was built in.
func TestWaveD1WorkUILiveBinary(t *testing.T) {
	t.Parallel()
	repo, built := resolved(t), resolved(t)
	gitOut(t, repo, "init", "-q", "-b", "main")
	page := filepath.Join(built, "z-nile", "app", "index.html")
	write(t, page, "<html></html>\n")
	bin := filepath.Join(built, ".cache", "bin", "znlive")
	write(t, bin, "#!/bin/sh\necho \"$*\" >> \"$0.calls\"\n[ \"$1\" != app ] || exit 3\n")
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	f, _ := portedFake(t, repo, "ZN_LIVE_BIN="+bin, "ZN_LIVE_CALL_BUDGET=20")
	f.d.env = slices.DeleteFunc(f.d.env, func(kv string) bool { return kv == "ZN_LIVE=off" })
	if code := run([]string{"work", "--ui"}, f.d); code != 0 || !strings.Contains(f.errOut.String(), "the app did not open") {
		t.Errorf("exit %d, stderr %q", code, f.errOut.String())
	}
	calls, err := os.ReadFile(bin + ".calls")
	if want := "app --open --url-stderr --page " + page; err != nil || !strings.HasPrefix(string(calls), want) {
		t.Errorf("the binary was called with %q (%v), want %q first", calls, err, want)
	}
}
