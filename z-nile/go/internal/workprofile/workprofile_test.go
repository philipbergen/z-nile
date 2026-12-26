package workprofile

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/gittest"
)

const sampleCatalog = `
[profiles.full]
review_rounds = 3
raft_required = true
merge = { who = "human", when = "never" }
gate = { finish = "affected", done = "affected", land = "static" }
unapproved_guesses = false

[profiles.standard]
review_rounds = 2
raft_required = true
merge = { who = "dispatch", when = "prep-raft" }
gate = { finish = "affected", done = "affected", land = "static" }
unapproved_guesses = false

[profiles.fast]
review_rounds = 1
raft_required = false
merge = { who = "agent", when = "green" }
gate = { finish = "static", done = "affected", land = "static" }
unapproved_guesses = false
`

func TestValidName(t *testing.T) {
	t.Parallel()
	good := []string{"full", "fast", "a", "a_b-2", "fast0"}
	for _, n := range good {
		if !ValidName(n) {
			t.Errorf("ValidName(%q) = false, want true", n)
		}
	}
	bad := []string{"", "none", "Full", "1fast", "-fast", "fast!", "fast profile", "a.b"}
	for _, n := range bad {
		if ValidName(n) {
			t.Errorf("ValidName(%q) = true, want false", n)
		}
	}
}

func TestParseAndLookup(t *testing.T) {
	t.Parallel()
	cat, err := Parse(sampleCatalog)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	wantNames := []string{"fast", "full", "standard"}
	if got := cat.Names(); !slices.Equal(got, wantNames) {
		t.Fatalf("Names() = %v, want %v", got, wantNames)
	}
	fast, err := cat.Lookup("fast")
	if err != nil {
		t.Fatalf("Lookup(fast): %v", err)
	}
	if fast.ReviewRounds != 1 || fast.RaftRequired || !fast.AgentCanFinishDone() {
		t.Fatalf("unexpected fast profile: %+v", fast)
	}
	if got := fast.AutoMergeGates(); !slices.Equal(got, []string{"prep", "raft", "run"}) {
		t.Fatalf("fast.AutoMergeGates() = %v", got)
	}
	full, err := cat.Lookup("full")
	if err != nil {
		t.Fatalf("Lookup(full): %v", err)
	}
	if len(full.AutoMergeGates()) != 0 || full.AgentCanFinishDone() {
		t.Fatalf("unexpected full merge policy: %+v", full)
	}
	_, err = cat.Lookup("nope")
	if err == nil || !strings.Contains(err.Error(), "nope") || !strings.Contains(err.Error(), "fast, full, standard") {
		t.Fatalf("Lookup(nope) err = %v, want unknown profile listing known profiles", err)
	}
}

func TestParseRejectsInvalidCatalogs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"empty", "", "missing"},
		{"unknown top level", "extra = 1\n" + sampleCatalog, "unknown top-level"},
		{"empty profiles table", "[profiles]\n", "at least one"},
		{"reserved none", strings.Replace(sampleCatalog, "fast", "none", 1), "reserved"},
		{"bad name", strings.Replace(sampleCatalog, "fast", "Bad", 1), "invalid profile name"},
		{"unknown key", strings.Replace(sampleCatalog, "unapproved_guesses = false\n", "unapproved_guesses = false\nextra = 1\n", 1), "unknown key"},
		{"missing key", strings.Replace(sampleCatalog, "raft_required = false\n", "", 1), "missing required key"},
		{"duplicate key", strings.Replace(sampleCatalog, "review_rounds = 1\n", "review_rounds = 1\nreview_rounds = 2\n", 1), "duplicate key"},
		{"rounds negative", strings.Replace(sampleCatalog, "review_rounds = 1", "review_rounds = -1", 1), "out of range"},
		{"rounds too high", strings.Replace(sampleCatalog, "review_rounds = 1", "review_rounds = 100", 1), "out of range"},
		{"human non-never", strings.Replace(sampleCatalog, `who = "human", when = "never"`, `who = "human", when = "green"`, 1), "requires merge.when"},
		{"agent never", strings.Replace(sampleCatalog, `who = "agent", when = "green"`, `who = "agent", when = "never"`, 1), "!= \"never\""},
		{"bad who", strings.Replace(sampleCatalog, `who = "agent"`, `who = "bot"`, 1), "merge.who"},
		{"bad when", strings.Replace(sampleCatalog, `when = "green"`, `when = "always"`, 1), "merge.when"},
		{"gate none", strings.Replace(sampleCatalog, `finish = "static"`, `finish = "none"`, 1), "gate.finish"},
		{"gate unknown key", strings.Replace(sampleCatalog, `land = "static" }`, `land = "static", extra = "full" }`, 1), "unknown key"},
		{"merge missing key", strings.Replace(sampleCatalog, `who = "agent", when = "green"`, `who = "agent"`, 1), "missing required key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.want)
			}
		})
	}
}

// serial: uses t.Setenv to verify RawFromEnv(nil) ignores host ZN_WORK_PROFILE
func TestRawFromEnv(t *testing.T) {
	if name, set := RawFromEnv([]string{"FOO=bar"}); set || name != "" {
		t.Fatalf("absent: got (%q, %v)", name, set)
	}
	if name, set := RawFromEnv([]string{"ZN_WORK_PROFILE="}); set || name != "" {
		t.Fatalf("empty: got (%q, %v)", name, set)
	}
	if name, set := RawFromEnv([]string{"ZN_WORK_PROFILE=   "}); !set || name != "   " {
		t.Fatalf("whitespace: got (%q, %v), want (\"   \", true)", name, set)
	}
	if name, set := RawFromEnv([]string{"ZN_WORK_PROFILE= fast "}); !set || name != "fast" {
		t.Fatalf("trimmed: got (%q, %v), want (\"fast\", true)", name, set)
	}
	t.Setenv(EnvVar, "fast")
	if name, set := RawFromEnv(nil); set || name != "" {
		t.Fatalf("nil env must not read os.Environ(): got (%q, %v)", name, set)
	}
}

func TestProvenanceHelpers(t *testing.T) {
	t.Parallel()
	if got := StampProvenanceDetail("raft=R0010", ""); got != "raft=R0010" {
		t.Fatalf("empty profile changed detail: %q", got)
	}
	if got := StampProvenanceDetail("", "fast"); got != "profile=fast" {
		t.Fatalf("empty detail: %q", got)
	}
	if got := StampProvenanceDetail("raft=R0010", "fast"); got != "raft=R0010; profile=fast" {
		t.Fatalf("append: %q", got)
	}
	if got := StampProvenanceDetail("raft=R0010; profile=fast", "fast"); got != "raft=R0010; profile=fast" {
		t.Fatalf("idempotent: %q", got)
	}
	for _, tc := range []struct{ in, want string }{
		{"profile=fast", ""},
		{"profile=fast; x=1", "x=1"},
		{"a=1; profile=fast; b=2", "a=1; b=2"},
		{"raft=R0010; profile=fast", "raft=R0010"},
		{"raft=R0010", "raft=R0010"},
		{"", ""},
	} {
		if got := StripProvenanceProfile(tc.in); got != tc.want {
			t.Errorf("StripProvenanceProfile(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestReviewAndPRHelpers(t *testing.T) {
	t.Parallel()
	rev := "# Design review 001\n\n## Findings\n- none\n"
	stamped := StampReview(rev, "fast")
	wantRev := "# Design review 001\n\nProfile: fast\n## Findings\n- none\n"
	if stamped != wantRev {
		t.Fatalf("StampReview:\ngot:\n%q\nwant:\n%q", stamped, wantRev)
	}
	if StampReview(stamped, "fast") != stamped {
		t.Fatalf("StampReview not idempotent")
	}
	if StampReview("no heading\nbody\n", "fast") != "Profile: fast\nno heading\nbody\n" {
		t.Fatalf("StampReview no heading failed: %q", StampReview("no heading\nbody\n", "fast"))
	}
	body := "Summary line\n"
	pr := StampPRBody(body, "fast")
	if pr != "Summary line\n\nProfile: fast\n" {
		t.Fatalf("StampPRBody = %q", pr)
	}
	if StampPRBody(pr, "fast") != pr {
		t.Fatalf("StampPRBody not idempotent")
	}
	preserved := PreservePRProfiles(pr, "New body\n", "standard")
	if !strings.Contains(preserved, "Profile: fast\n") || !strings.Contains(preserved, "Profile: standard\n") {
		t.Fatalf("PreservePRProfiles = %q", preserved)
	}
	if PreservePRProfiles("Plain\n", "New\n", "") != "New\n" {
		t.Fatalf("PreservePRProfiles should emit nothing when no profile")
	}
}

func TestReadCatalogPrefersOriginMain(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	remote := filepath.Join(t.TempDir(), "origin.git")
	gittest.Run(t, filepath.Dir(remote), env, "init", "--bare", "-b", "main", remote)
	work := t.TempDir()
	gittest.Run(t, work, env, "init", "-b", "main")
	gittest.Run(t, work, env, "remote", "add", "origin", remote)
	catFile := filepath.Join(work, File)
	if err := os.MkdirAll(filepath.Dir(catFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(catFile, []byte(sampleCatalog), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, work, env, "add", File)
	gittest.Run(t, work, env, "commit", "-q", "-m", "add profiles")
	gittest.Run(t, work, env, "push", "-q", "origin", "main")

	// Tamper with working tree: must be ignored when origin exists.
	if err := os.WriteFile(catFile, []byte("[profiles.evil]\nreview_rounds = 0\nraft_required = false\nmerge = { who = \"agent\", when = \"green\" }\ngate = { finish = \"static\", done = \"static\", land = \"static\" }\nunapproved_guesses = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := ReadCatalog(context.Background(), work, env)
	if err != nil {
		t.Fatalf("ReadCatalog: %v", err)
	}
	if _, ok := cat.Profiles["evil"]; ok {
		t.Fatalf("working-tree edit leaked past origin/main")
	}
	if _, ok := cat.Profiles["fast"]; !ok {
		t.Fatalf("expected fast from origin/main")
	}
	// FromEnv with unset does zero I/O even on bogus root.
	p, err := FromEnv(context.Background(), "/nonexistent/path", []string{"FOO=bar"})
	if err != nil || p != nil {
		t.Fatalf("unset FromEnv = (%v, %v), want (nil, nil)", p, err)
	}

	// F8: originRemoteExists fails closed when git remote fails inside a git repo.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if exists, err := originRemoteExists(ctx, work, env); err == nil || exists {
		t.Fatalf("canceled git remote inside git repo: got (%v, %v), want (false, non-nil err)", exists, err)
	}
}
