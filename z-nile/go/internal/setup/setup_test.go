package setup_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/scratch"
	"znile/internal/setup"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "zn-setup-home-")
	if err == nil {
		home, err = filepath.EvalSymlinks(home)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Test User\n\temail = test@example.invalid\n"), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var kept []string
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		clean := filepath.ToSlash(strings.TrimRight(entry, "/"))
		if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, entry)
	}
	os.Setenv("PATH", gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator))))
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

func TestParseAndFormatSettings(t *testing.T) {
	t.Parallel()
	in := setup.SettingsFile{
		Mode:        setup.ModeInRepo,
		Project:     "my-app",
		Gitignore:   true,
		TestCommand: "go test ./...",
	}
	txt := setup.FormatSettings(in)
	got, err := setup.ParseSettings(txt)
	if err != nil {
		t.Fatalf("ParseSettings failed: %v\n%s", err, txt)
	}
	if got != in {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", got, in)
	}

	bad := []string{
		"[unknown]\nx = 1\n",
		"[tracker]\nmode = \"bogus\"\n",
		"[tracker]\nmode = \"in-repo\"\nmode = \"local\"\n",
		"[tracker]\nwebhook_url = \"https://evil.example\"\n",
		"[tracker]\ngitignore = \"true\"\n",
		"[test]\ncommand = 123\n",
		// c0581: [gate] has one key, luau_specs, whose one value is "suspended"
		"[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"off\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = true\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nother = \"suspended\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"suspended\"\n[gate]\nluau_specs = \"suspended\"\n",
	}
	for _, b := range bad {
		if _, err := setup.ParseSettings(b); err == nil {
			t.Errorf("expected error for %q, got nil", b)
		}
	}

	// c0581: the switch round-trips, and a file without it has no [gate]
	gated := in
	gated.LuauSpecs = "suspended"
	gtxt := setup.FormatSettings(gated)
	if !strings.HasSuffix(gtxt, "\n[gate]\nluau_specs = \"suspended\"\n") {
		t.Fatalf("no [gate] line at the end of:\n%s", gtxt)
	}
	if got, err := setup.ParseSettings(gtxt); err != nil || got != gated {
		t.Fatalf("gated round trip: got %+v, %v; want %+v", got, err, gated)
	}
	if strings.Contains(txt, "[gate]") {
		t.Fatalf("an unsuspended file has a [gate] section:\n%s", txt)
	}
}

func TestInspectTestCommand(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		files     map[string]bool
		pkgJSON   string
		makefile  string
		goMod     string
		cargoToml string
		want      string
	}{
		{
			name:  "z-nile check.sh wins over everything",
			files: map[string]bool{"z-nile/check.sh": true, "check.sh": true, "go.mod": true},
			want:  "z-nile/check.sh",
		},
		{
			name:  "check.sh",
			files: map[string]bool{"check.sh": true, "go.mod": true},
			want:  "./check.sh",
		},
		{
			name:  "test/all",
			files: map[string]bool{"test/all": true, "go.mod": true},
			want:  "./test/all",
		},
		{
			name:    "package.json with pnpm",
			files:   map[string]bool{"package.json": true, "pnpm-lock.yaml": true},
			pkgJSON: `{"scripts":{"test":"vitest"}}`,
			want:    "pnpm test",
		},
		{
			name:    "package.json with yarn",
			files:   map[string]bool{"package.json": true, "yarn.lock": true},
			pkgJSON: `{"scripts":{"test":"jest"}}`,
			want:    "yarn test",
		},
		{
			name:    "package.json with bun",
			files:   map[string]bool{"package.json": true, "bun.lock": true},
			pkgJSON: `{"scripts":{"test":"bun test"}}`,
			want:    "bun test",
		},
		{
			name:    "package.json with npm",
			files:   map[string]bool{"package.json": true},
			pkgJSON: `{"scripts":{"test":"mocha"}}`,
			want:    "npm test",
		},
		{
			name:    "package.json empty test script skipped",
			files:   map[string]bool{"package.json": true, "go.mod": true},
			pkgJSON: `{"scripts":{"test":"  "}}`,
			goMod:   "module x\n",
			want:    "go test ./...",
		},
		{
			name:  "go.mod",
			files: map[string]bool{"go.mod": true},
			goMod: "module demo\n",
			want:  "go test ./...",
		},
		{
			name:      "Cargo.toml",
			files:     map[string]bool{"Cargo.toml": true},
			cargoToml: "[package]\nname=\"demo\"\n",
			want:      "cargo test",
		},
		{
			name:  "pyproject.toml",
			files: map[string]bool{"pyproject.toml": true},
			want:  "pytest",
		},
		{
			name:     "Makefile test target",
			files:    map[string]bool{"Makefile": true},
			makefile: "all:\n\techo hi\ntest:\n\tgo test\n",
			want:     "make test",
		},
		{
			name:     "Makefile without test target",
			files:    map[string]bool{"Makefile": true},
			makefile: "build:\n\techo build\n",
			want:     "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := setup.InspectTestCommand(tc.files, tc.pkgJSON, tc.makefile, tc.goMod, tc.cargoToml)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateWebhookURL(t *testing.T) {
	t.Parallel()
	if err := setup.ValidateWebhookURL(""); err != nil {
		t.Errorf("empty should be allowed: %v", err)
	}
	if err := setup.ValidateWebhookURL("https://hooks.slack.com/services/T0/B0/SECRET"); err != nil {
		t.Errorf("valid https rejected: %v", err)
	}
	for _, bad := range []string{
		"http://hooks.slack.com/services/T0/B0/SECRET_PATH",
		"https:///missing-host/secret_query?tok=xyz",
		"https://hooks.slack.com/bad path?q=secret",
		"https://hooks.slack.com/bad\n?q=secret",
	} {
		err := setup.ValidateWebhookURL(bad)
		if err == nil {
			t.Errorf("expected error for %q", bad)
			continue
		}
		if strings.Contains(err.Error(), "SECRET_PATH") || strings.Contains(err.Error(), "secret") {
			t.Errorf("error leaked URL path/query: %v", err)
		}
	}
}

func TestNotifyTomlSecretIsolation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	liveDir := t.TempDir()
	secret := "https://hooks.slack.com/services/T00/B00/SECRET_ABC"
	cur, err := setup.LoadState(root, liveDir, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	upd := setup.Update{
		Mode:        setup.ModeInRepo,
		Project:     "demo-app",
		Gitignore:   true,
		TestCommand: "go test ./...",
		WebhookURL:  secret,
		Preset:      "claude",
	}
	_, _, err = setup.Apply(root, liveDir, cur, upd, nil)
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(root, "z-nile", "settings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "SECRET_ABC") || strings.Contains(string(b), "webhook_url") {
		t.Fatalf("settings.toml leaked webhook secret:\n%s", b)
	}
	nb, err := os.ReadFile(filepath.Join(liveDir, "notify.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(nb), secret) {
		t.Fatalf("notify.toml missing webhook:\n%s", nb)
	}
}

func TestScanCLIsAndParsers(t *testing.T) {
	t.Parallel()
	agyOut := "\x1b[2K\rLoading...\rgemini-3.8-flash-high  Gemini 3.8 Flash High\ngemini-helium-xhigh  Gemini Helium XHigh\n"
	agyModels := setup.ParseAgyModels(agyOut)
	if len(agyModels) != 2 || agyModels[0].ID != "gemini-3.8-flash-high" || !agyModels[1].IsXHigh {
		t.Fatalf("ParseAgyModels: %+v", agyModels)
	}
	grokOut := "Available models:\n  * grok-4.7 (default)\n  - grok-4.7-mini\n"
	grokModels := setup.ParseGrokModels(grokOut)
	if len(grokModels) != 2 || grokModels[0].ID != "grok-4.7" || grokModels[1].ID != "grok-4.7-mini" {
		t.Fatalf("ParseGrokModels: %+v", grokModels)
	}
	agentOut := "Available models\n\nauto - Automatic\nclaude-opus-5-5-high - Claude Opus 5.5 High\n"
	agentModels := setup.ParseAgentModels(agentOut)
	if len(agentModels) != 1 || agentModels[0].ID != "claude-opus-5-5-high" {
		t.Fatalf("ParseAgentModels: %+v", agentModels)
	}
	bulletOut := "Available models:\n  - default\n  * grok-4.7 (default)\n  - gemini-4-neon\n  - gemini-4-carbon\n"
	bulletModels := setup.ParseAgentModels(bulletOut)
	if len(bulletModels) != 3 || bulletModels[0].ID != "grok-4.7" || bulletModels[1].ID != "gemini-4-neon" || bulletModels[2].ID != "gemini-4-carbon" {
		t.Fatalf("ParseAgentModels bullets: %+v", bulletModels)
	}

	look := func(name string) (string, error) {
		if name == "agy" || name == "claude" || name == "kimi" {
			return "/usr/local/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
	run := func(_ context.Context, name string, args ...string) (string, error) {
		if strings.HasSuffix(name, "agy") {
			return agyOut, nil
		}
		return "", errors.New("unexpected call")
	}
	scanned := setup.ScanCLIs(context.Background(), look, run)
	byName := map[string]setup.CLIStatus{}
	for _, c := range scanned {
		byName[c.Name] = c
	}
	if !byName["agy"].Installed || len(byName["agy"].Models) != 2 {
		t.Fatalf("agy status: %+v", byName["agy"])
	}
	if !byName["claude"].Installed || len(byName["claude"].Models) == 0 {
		t.Fatalf("claude status: %+v", byName["claude"])
	}
	if !byName["kimi"].Installed || len(byName["kimi"].Models) != 1 {
		t.Fatalf("kimi status: %+v", byName["kimi"])
	}
	if byName["grok"].Installed {
		t.Fatalf("grok should not be installed")
	}
}

func TestPresetsAndNewModelsAndWarnings(t *testing.T) {
	t.Parallel()
	agyTOML := setup.RenderPresetTOML("agy")
	if !strings.Contains(agyTOML, "gemini-helium-high") || strings.Contains(agyTOML, "xhigh") {
		t.Fatalf("unexpected agy preset:\n%s", agyTOML)
	}
	claudeTOML := setup.RenderPresetTOML("claude")
	if !strings.Contains(claudeTOML, "claude-opus-5-5") || strings.Contains(claudeTOML, "xhigh") {
		t.Fatalf("unexpected claude preset:\n%s", claudeTOML)
	}

	seen := setup.SeenModels{
		Version: 1,
		CLIs:    map[string][]string{"agy": {"gemini-3.8-flash-high"}},
	}
	scanned := []setup.CLIStatus{
		{
			Name:      "agy",
			Installed: true,
			Models: []setup.ModelInfo{
				{ID: "gemini-3.8-flash-high"},
				{ID: "gemini-4-xenon-high"},
			},
		},
		{
			Name:      "claude",
			Installed: true,
			Models:    []setup.ModelInfo{{ID: "claude-opus-5-5-high"}},
		},
	}
	marked := setup.MarkNewModels(scanned, seen)
	if marked[0].Models[0].IsNew || !marked[0].Models[1].IsNew {
		t.Fatalf("expected second agy model IsNew=true: %+v", marked[0].Models)
	}
	if marked[1].Models[0].IsNew {
		t.Fatalf("first run for claude should not mark IsNew: %+v", marked[1].Models)
	}

	fam, eff, xh := setup.SplitModelFamily("gemini-helium-xhigh-fast", "")
	if fam != "gemini-helium" || eff != "xhigh" || !xh {
		t.Fatalf("SplitModelFamily got (%q, %q, %v)", fam, eff, xh)
	}

	bindings := []setup.ActivityBinding{
		{Activity: "code", Level: "normal", CLI: "agy", Model: "gemini-helium-xhigh"},
		{Activity: "final-review", Level: "normal", CLI: "agy", Model: "gemini-helium-high"},
	}
	if xw := setup.CheckXHigh(bindings); len(xw) != 1 || xw[0].Activity != "code" {
		t.Fatalf("CheckXHigh: %+v", xw)
	}
	if sw := setup.CheckSameFamily(bindings); len(sw) != 1 || sw[0].Family != "gemini-helium" {
		t.Fatalf("CheckSameFamily: %+v", sw)
	}
}

func TestRecommendedModeAndWizardModes(t *testing.T) {
	t.Parallel()
	if m := setup.RecommendedMode(true, true); m != setup.ModeInRepo {
		t.Fatalf("owned remote should recommend in-repo, got %q", m)
	}
	if m := setup.RecommendedMode(true, false); m != setup.ModeSeparate {
		t.Fatalf("unowned remote should recommend separate, got %q", m)
	}
	if m := setup.RecommendedMode(false, false); m != setup.ModeLocal {
		t.Fatalf("no remote should recommend local, got %q", m)
	}
	if m := setup.RecommendedMode(false, true); m != setup.ModeLocal {
		t.Fatalf("no remote should recommend local, got %q", m)
	}
	// Verify lookup error leaves RecommendedMode falling back to separate without aborting.
	root := t.TempDir()
	st, err := setup.LoadState(root, t.TempDir(), func(host.RemoteID) (host.Facts, error) {
		return host.Facts{}, host.ErrNotSignedIn
	}, nil)
	if err != nil {
		t.Fatalf("LoadState should not abort on lookup error: %v", err)
	}
	if st.RecommendedMode != setup.ModeLocal {
		t.Fatalf("empty dir with no remote should recommend local, got %q", st.RecommendedMode)
	}
}

func TestRerunAndPlanApply(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	liveDir := t.TempDir()
	cur, err := setup.LoadState(root, liveDir, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	upd := setup.Update{
		Mode:        setup.ModeInRepo,
		Project:     "demo-app",
		Gitignore:   true,
		TestCommand: "go test ./...",
		Preset:      "claude",
	}
	next, changed, err := setup.Apply(root, liveDir, cur, upd, nil)
	if err != nil {
		t.Fatalf("Apply 1: %v", err)
	}
	if len(changed) == 0 {
		t.Fatal("expected writes on initial Apply")
	}
	if proj, err := os.ReadFile(filepath.Join(root, "z-nile", "projects.toml")); err != nil || !strings.Contains(string(proj), ".trackers/__root__") {
		t.Fatalf("expected z-nile/projects.toml with .trackers/__root__, got %q (err=%v)", proj, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".trackers", "next")); err != nil {
		t.Fatalf("expected .trackers/next: %v", err)
	}
	plan, err := setup.PlanApply(next, upd)
	if err != nil {
		t.Fatalf("PlanApply no-op: %v", err)
	}
	if len(plan.Writes) != 0 || len(plan.Deletes) != 0 {
		t.Fatalf("expected zero changes on no-op, got %+v", plan)
	}
	upd2 := upd
	upd2.TestCommand = "go test -race ./..."
	plan2, err := setup.PlanApply(next, upd2)
	if err != nil {
		t.Fatalf("PlanApply partial: %v", err)
	}
	if len(plan2.Writes) != 1 || plan2.Writes[0].RelPath != "z-nile/settings.toml" {
		t.Fatalf("expected only z-nile/settings.toml to change, got %+v", plan2.Writes)
	}

	// Switching preset overrides prior bindings even if caller echoes old bindings, and unconfirmed xhigh is rejected.
	updPreset := upd
	updPreset.Preset = "agy"
	updPreset.Bindings = setup.PresetBindings("claude")
	plan3, err := setup.PlanApply(next, updPreset)
	if err != nil {
		t.Fatalf("PlanApply preset switch: %v", err)
	}
	var modelsWrite string
	for _, w := range plan3.Writes {
		if w.RelPath == ".models.toml" {
			modelsWrite = w.Content
		}
	}
	if !strings.Contains(modelsWrite, "gemini-helium-high") {
		t.Fatalf("expected agy preset to win over echoed bindings, got:\n%s", modelsWrite)
	}

	updXHigh := upd
	updXHigh.Preset = "custom"
	updXHigh.Bindings = []setup.ActivityBinding{{Activity: "code", Level: "normal", CLI: "agy", Model: "gemini-helium-xhigh"}}
	updXHigh.ConfirmXHigh = false
	if _, err := setup.PlanApply(next, updXHigh); err == nil {
		t.Fatalf("expected PlanApply to reject unconfirmed xhigh binding")
	}
	updXHigh.ConfirmXHigh = true
	if _, err := setup.PlanApply(next, updXHigh); err != nil {
		t.Fatalf("expected PlanApply to accept confirmed xhigh binding, got: %v", err)
	}
}

func initTestRepoWithBareTracker(t *testing.T) (root, bareTracker string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(base, "host")
	bareTracker = filepath.Join(base, "tracker.git")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "--bare", "-q", "-b", "main", bareTracker},
		{"-C", root, "init", "-q", "-b", "main"},
		{"-C", root, "config", "user.name", "Test User"},
		{"-C", root, "config", "user.email", "test@example.invalid"},
		{"-C", root, "remote", "add", "origin", "https://github.com/owner/demo-host.git"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return root, bareTracker
}

func TestWizardModes(t *testing.T) {
	t.Parallel()
	noBin := func(string) (string, error) { return "", errors.New("not found") }

	// 1. Separate mode via RunWizard + webhook creation, then clearing test_command ('-') and webhook ('-') removes notify.toml.
	root, bareTracker := initTestRepoWithBareTracker(t)
	liveDir := filepath.Join(root, ".cache", "live")
	xdgDir := filepath.Join(filepath.Dir(root), "xdg")
	var out, errOut bytes.Buffer
	// Inputs: mode=separate, project=default, tracker_address=bareTracker, gitignore=n, models=preset, test_cmd=go test ./..., webhook=https://hooks.slack.com/services/T1/B1/S1
	in := strings.NewReader("separate\n\n" + bareTracker + "\nn\npreset\ngo test ./...\nhttps://hooks.slack.com/services/T1/B1/S1\n")
	code := setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:        root,
		LiveDir:     liveDir,
		Lookup:      func(host.RemoteID) (host.Facts, error) { return host.Facts{CanPush: true, Owned: false}, nil },
		LookPath:    noBin,
		Stdin:       in,
		Stdout:      &out,
		Stderr:      &errOut,
		XDGDataHome: xdgDir,
	})
	if code != 0 {
		t.Fatalf("RunWizard separate: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	sb, err := os.ReadFile(filepath.Join(root, ".trackers", "settings.toml"))
	if err != nil || !strings.Contains(string(sb), `mode = "separate"`) || !strings.Contains(string(sb), `command = "go test ./..."`) {
		t.Fatalf("separate settings.toml=%q err=%v", sb, err)
	}
	if _, err := os.Stat(filepath.Join(liveDir, "notify.toml")); err != nil {
		t.Fatalf("expected notify.toml after wizard: %v", err)
	}

	// Re-run keeping separate mode, clearing test_command with '-' and webhook_url with '-'.
	out.Reset()
	errOut.Reset()
	in2 := strings.NewReader("\n\n\n\nkeep\n-\n-\n")
	code2 := setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:        root,
		LiveDir:     liveDir,
		Lookup:      func(host.RemoteID) (host.Facts, error) { return host.Facts{CanPush: true, Owned: false}, nil },
		LookPath:    noBin,
		Stdin:       in2,
		Stdout:      &out,
		Stderr:      &errOut,
		XDGDataHome: xdgDir,
	})
	if code2 != 0 {
		t.Fatalf("RunWizard clear: code=%d out=%s err=%s", code2, out.String(), errOut.String())
	}
	sb2, err := os.ReadFile(filepath.Join(root, ".trackers", "settings.toml"))
	if err != nil || strings.Contains(string(sb2), "go test ./...") {
		t.Fatalf("expected cleared test command in settings.toml:\n%s (err=%v)", sb2, err)
	}
	if _, err := os.Stat(filepath.Join(liveDir, "notify.toml")); !os.IsNotExist(err) {
		t.Fatalf("expected notify.toml to be removed on '-' webhook, err=%v", err)
	}

	// 2. Local mode via RunWizard in a repo without remotes.
	localRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if outG, err := exec.Command("git", "-C", localRoot, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, outG)
	}
	localXDG := filepath.Join(localRoot, "xdg")
	out.Reset()
	errOut.Reset()
	code3 := setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:        localRoot,
		LiveDir:     filepath.Join(localRoot, ".cache", "live"),
		LookPath:    noBin,
		Stdin:       strings.NewReader("local\n\nn\npreset\n\n\n"),
		Stdout:      &out,
		Stderr:      &errOut,
		XDGDataHome: localXDG,
	})
	if code3 != 0 {
		t.Fatalf("RunWizard local: code=%d out=%s err=%s", code3, out.String(), errOut.String())
	}
	lb, err := os.ReadFile(filepath.Join(localRoot, ".trackers", "settings.toml"))
	if err != nil || !strings.Contains(string(lb), `mode = "local"`) {
		t.Fatalf("local settings.toml=%q err=%v", lb, err)
	}
}

func TestWizardModels(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	liveDir := t.TempDir()
	lookClaude := func(name string) (string, error) {
		if name == "claude" {
			return "/usr/bin/claude", nil
		}
		return "", errors.New("not found")
	}

	// 1. Custom bindings: decline xhigh first, then pick non-xhigh, keep rest as defaults (preserving claude effort), and trigger same-model=yes warning.
	// PresetBindings("claude") has 20 entries:
	//   [0] idea/all (claude-opus-5-5-high)
	//   [1] idea-challenge/all (claude-fable-5-2-high)
	// Provide:
	//   [0] claude-opus-5-5-xhigh -> decline 'n' -> re-prompt claude-opus-5-5-medium
	//   [1] claude-opus-5-5-high (same family claude-opus-5-5 as [0] -> triggers same-model=yes!)
	//   [2..19] Enter (preserves defaults including effort!)
	var lines []string
	lines = append(lines, "custom")
	lines = append(lines, "claude-opus-5-5-xhigh", "n", "claude-opus-5-5-medium")
	lines = append(lines, "claude-opus-5-5-high")
	for i := 2; i < 20; i++ {
		lines = append(lines, "")
	}
	var out, errOut bytes.Buffer
	code := setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:       root,
		LiveDir:    liveDir,
		ModelsOnly: true,
		LookPath:   lookClaude,
		Stdin:      strings.NewReader(strings.Join(lines, "\n") + "\n"),
		Stdout:     &out,
		Stderr:     &errOut,
	})
	if code != 0 {
		t.Fatalf("RunWizard custom decline xhigh: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	s := out.String()
	if !strings.Contains(s, "Confirm xhigh model choice? [y/N]:") {
		t.Fatalf("expected xhigh confirmation prompt:\n%s", s)
	}
	if !strings.Contains(s, "Warning: same-model=yes for idea/all and idea-challenge") {
		t.Fatalf("expected same-model=yes warning:\n%s", s)
	}
	mb, err := os.ReadFile(filepath.Join(root, ".models.toml"))
	if err != nil {
		t.Fatal(err)
	}
	txt := string(mb)
	if strings.Contains(txt, "xhigh") {
		t.Fatalf("declined xhigh must not be written to .models.toml:\n%s", txt)
	}
	if !strings.Contains(txt, `effort = "medium"`) || !strings.Contains(txt, `effort = "high"`) {
		t.Fatalf("expected preserved effort fields in .models.toml:\n%s", txt)
	}
	if !strings.Contains(txt, "models = [") {
		t.Fatalf("expected models list in [clis.claude]:\n%s", txt)
	}

	// 2. Confirm xhigh ('y') writes xhigh into .models.toml.
	lines2 := []string{"custom", "claude-opus-5-5-xhigh", "y"}
	for i := 1; i < 20; i++ {
		lines2 = append(lines2, "")
	}
	out.Reset()
	errOut.Reset()
	code2 := setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:       root,
		LiveDir:    liveDir,
		ModelsOnly: true,
		LookPath:   lookClaude,
		Stdin:      strings.NewReader(strings.Join(lines2, "\n") + "\n"),
		Stdout:     &out,
		Stderr:     &errOut,
	})
	if code2 != 0 {
		t.Fatalf("RunWizard custom confirm xhigh: code=%d out=%s err=%s", code2, out.String(), errOut.String())
	}
	mb2, _ := os.ReadFile(filepath.Join(root, ".models.toml"))
	if !strings.Contains(string(mb2), `effort = "xhigh"`) {
		t.Fatalf("confirmed xhigh missing from .models.toml:\n%s", mb2)
	}
}

func TestCustomModelsRoundTripAndValidation(t *testing.T) {
	t.Parallel()
	// Custom multi-CLI bindings including agent running claude-opus-5-5-high and agy running multiple models.
	custom := append([]setup.ActivityBinding(nil), setup.PresetBindings("agy")...)
	custom[1] = setup.ActivityBinding{Activity: "idea-challenge", Level: "all", CLI: "agy", Model: "gemini-4-xenon-high"}
	custom[18] = setup.ActivityBinding{Activity: "code", Level: "risky", CLI: "agent", Model: "claude-opus-5-5-high"}
	if err := setup.ValidateBindings(custom); err != nil {
		t.Fatalf("ValidateBindings valid custom failed: %v", err)
	}
	rendered := setup.RenderModelsTOML(custom)
	if !strings.Contains(rendered, `models = ["claude-opus-5-5-high"]`) {
		t.Fatalf("expected [clis.agent] models list:\n%s", rendered)
	}
	if !strings.Contains(rendered, `"gemini-4-xenon-high"`) {
		t.Fatalf("expected gemini-4-xenon-high in rendered TOML:\n%s", rendered)
	}
	parsed := setup.ParseModelsBindings(rendered)
	foundAgent := false
	for _, b := range parsed {
		if b.Activity == "code" && b.Level == "risky" {
			foundAgent = b.CLI == "agent" && b.Model == "claude-opus-5-5-high"
		}
	}
	if !foundAgent {
		t.Fatalf("expected ParseModelsBindings to keep agent CLI for code/risky, got: %+v", parsed)
	}

	// Invalid model for CLI must be rejected.
	bad := []setup.ActivityBinding{{Activity: "code", Level: "normal", CLI: "claude", Model: "gemini-helium-high"}}
	if err := setup.ValidateBindings(bad); err == nil {
		t.Fatalf("expected ValidateBindings to reject gemini model on claude CLI")
	}
	badEff := []setup.ActivityBinding{{Activity: "code", Level: "normal", CLI: "claude", Model: "claude-opus-5-5", Effort: "bogus"}}
	if err := setup.ValidateBindings(badEff); err == nil {
		t.Fatalf("expected ValidateBindings to reject bogus effort")
	}
}

func TestModeTransitionRefusalsAndCleanup(t *testing.T) {
	t.Parallel()
	noBin := func(string) (string, error) { return "", errors.New("not found") }

	// 1. Setup in-repo first, then attempting to switch to separate while .trackers exists (without .git) refuses naming .trackers.
	root, bareTracker := initTestRepoWithBareTracker(t)
	liveDir := filepath.Join(root, ".cache", "live")
	cur, err := setup.LoadStateWithLookPath(root, liveDir, nil, noBin, nil)
	if err != nil {
		t.Fatal(err)
	}
	inRepoUpd := setup.Update{Mode: setup.ModeInRepo, Project: "demo-host", Gitignore: true, Preset: "claude"}
	cur, _, err = setup.Apply(root, liveDir, cur, inRepoUpd, nil)
	if err != nil {
		t.Fatalf("Apply in-repo: %v", err)
	}
	if _, err := setup.PlanApply(cur, setup.Update{Mode: setup.ModeSeparate, Project: "demo-host", TrackerAddress: bareTracker, Preset: "keep"}); err == nil || !strings.Contains(err.Error(), ".trackers") {
		t.Fatalf("expected refusal switching in-repo -> separate with existing .trackers folder, got: %v", err)
	}

	// Once user moves .trackers aside, switching to separate succeeds and removes stale z-nile/settings.toml.
	if err := os.RemoveAll(filepath.Join(root, ".trackers")); err != nil {
		t.Fatal(err)
	}
	sepUpd := setup.Update{Mode: setup.ModeSeparate, Project: "demo-host", TrackerAddress: bareTracker, Preset: "keep"}
	plan, err := setup.PlanApply(cur, sepUpd)
	if err != nil {
		t.Fatalf("PlanApply separate after moving .trackers aside: %v", err)
	}
	hasDel := false
	for _, d := range plan.Deletes {
		if d == "z-nile/settings.toml" {
			hasDel = true
		}
	}
	if !hasDel {
		t.Fatalf("expected z-nile/settings.toml in plan.Deletes, got %+v", plan.Deletes)
	}
	cur, _, err = setup.Apply(root, liveDir, cur, sepUpd, func(host.RemoteID) (host.Facts, error) {
		return host.Facts{CanPush: true}, nil
	})
	if err != nil {
		t.Fatalf("Apply separate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "z-nile", "settings.toml")); !os.IsNotExist(err) {
		t.Fatalf("expected z-nile/settings.toml removed after separate transition, err=%v", err)
	}

	// 2. Switching from separate to in-repo or local while .trackers/.git exists refuses naming .trackers.
	if _, err := setup.PlanApply(cur, setup.Update{Mode: setup.ModeInRepo, Project: "demo-host", Preset: "keep"}); err == nil || !strings.Contains(err.Error(), ".trackers") {
		t.Fatalf("expected refusal switching separate -> in-repo, got: %v", err)
	}
	if _, err := setup.PlanApply(cur, setup.Update{Mode: setup.ModeLocal, Project: "demo-host", Preset: "keep"}); err == nil || !strings.Contains(err.Error(), ".trackers") {
		t.Fatalf("expected refusal switching separate -> local, got: %v", err)
	}
	otherBare := filepath.Join(filepath.Dir(root), "other.git")
	if _, err := setup.PlanApply(cur, setup.Update{Mode: setup.ModeSeparate, Project: "demo-host", TrackerAddress: otherBare, Preset: "keep"}); err == nil || !strings.Contains(err.Error(), ".trackers") {
		t.Fatalf("expected refusal changing tracker_address on existing separate clone, got: %v", err)
	}
}

func TestLoadStateStrictErrors(t *testing.T) {
	t.Parallel()
	noBin := func(string) (string, error) { return "", errors.New("not found") }

	// 1. Malformed settings.toml returns error instead of resetting to defaults.
	root1 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root1, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root1, "z-nile", "settings.toml"), []byte("[unknown]\nbad = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.LoadStateWithLookPath(root1, t.TempDir(), nil, noBin, nil); err == nil || !strings.Contains(err.Error(), "settings.toml") {
		t.Fatalf("expected malformed settings.toml error, got: %v", err)
	}

	// 2. Symlink settings.toml returns error.
	root2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root2, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	realTarget := filepath.Join(root2, "real.toml")
	if err := os.WriteFile(realTarget, []byte("[tracker]\nmode = \"in-repo\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realTarget, filepath.Join(root2, "z-nile", "settings.toml")); err == nil {
		if _, err := setup.LoadStateWithLookPath(root2, t.TempDir(), nil, noBin, nil); err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Fatalf("expected symlink settings.toml error, got: %v", err)
		}
	}

	// 3. Malformed notify.toml returns error.
	root3 := t.TempDir()
	live3 := t.TempDir()
	if err := os.WriteFile(filepath.Join(live3, "notify.toml"), []byte("unknown_key = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.LoadStateWithLookPath(root3, live3, nil, noBin, nil); err == nil || !strings.Contains(err.Error(), "notify.toml") {
		t.Fatalf("expected malformed notify.toml error, got: %v", err)
	}
}

func TestPresetAgyParsesBackToBindings(t *testing.T) {
	t.Parallel()
	got := setup.ParseModelsBindings("# comment\n" + setup.RenderPresetTOML("agy"))
	key := func(b setup.ActivityBinding) string { return b.Activity + "/" + b.Level }
	gotBy := map[string]string{}
	for _, b := range got {
		gotBy[key(b)] = b.Model
	}
	for _, w := range setup.PresetBindings("agy") {
		if gotBy[key(w)] != w.Model {
			t.Fatalf("%s: parsed %q, preset %q", key(w), gotBy[key(w)], w.Model)
		}
	}
}

func TestTrackHarnessPersistenceAndRerun(t *testing.T) {
	t.Parallel()
	// 1. settings.toml round-trip: false omits track_harness, true writes it.
	base := setup.SettingsFile{Mode: setup.ModeInRepo, Project: "demo", Gitignore: false}
	if strings.Contains(setup.FormatSettings(base), "track_harness") {
		t.Fatal("TrackHarness=false must omit track_harness")
	}
	tracked := base
	tracked.TrackHarness = true
	txt := setup.FormatSettings(tracked)
	if !strings.Contains(txt, "track_harness = true") {
		t.Fatalf("missing track_harness = true:\n%s", txt)
	}
	parsed, err := setup.ParseSettings(txt)
	if err != nil || !parsed.TrackHarness {
		t.Fatalf("ParseSettings round-trip failed: %+v err=%v", parsed, err)
	}

	// 2. PlanApply with empty Root skips harness disk wiring cleanly.
	if _, err := setup.PlanApply(setup.State{Mode: setup.ModeLocal, Project: "demo"}, setup.Update{Mode: setup.ModeLocal, Project: "demo", Preset: "claude"}); err != nil {
		t.Fatalf("PlanApply empty root: %v", err)
	}

	// 3. ModeSeparate and ModeLocal preserve .trackers/ alongside harness paths in .git/info/exclude.
	noBin := func(string) (string, error) { return "", errors.New("not found") }
	rootSep, bareTracker := initTestRepoWithBareTracker(t)
	curSep, err := setup.LoadStateWithLookPath(rootSep, filepath.Join(rootSep, ".cache", "live"), nil, noBin, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := setup.Apply(rootSep, filepath.Join(rootSep, ".cache", "live"), curSep, setup.Update{
		Mode:           setup.ModeSeparate,
		Project:        "demo-host",
		TrackerAddress: bareTracker,
		Preset:         "claude",
	}, func(host.RemoteID) (host.Facts, error) { return host.Facts{CanPush: true}, nil }); err != nil {
		t.Fatalf("Apply separate: %v", err)
	}
	exclSep, err := os.ReadFile(filepath.Join(rootSep, ".git", "info", "exclude"))
	if err != nil {
		t.Fatalf("read separate exclude: %v", err)
	}
	for _, want := range []string{".trackers", ".claude/settings.json"} {
		if !strings.Contains(string(exclSep), want) {
			t.Fatalf("separate exclude missing %q:\n%s", want, exclSep)
		}
	}

	// 4. Local mode preserves .trackers/ and .claude/settings.json; track_harness persists when Update.TrackHarness == nil.
	localRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if outG, err := exec.Command("git", "-C", localRoot, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, outG)
	}
	curLoc, err := setup.LoadStateWithLookPath(localRoot, filepath.Join(localRoot, ".cache", "live"), nil, noBin, nil)
	if err != nil {
		t.Fatal(err)
	}
	trackTrue := true
	nextLoc, _, err := setup.Apply(localRoot, filepath.Join(localRoot, ".cache", "live"), curLoc, setup.Update{
		Mode:         setup.ModeLocal,
		Project:      "demo-local",
		TrackHarness: &trackTrue,
		Preset:       "claude",
		XDGDataHome:  filepath.Join(localRoot, "xdg"),
	}, nil)
	if err != nil {
		t.Fatalf("Apply local track_harness: %v", err)
	}
	if !nextLoc.TrackHarness {
		t.Fatal("expected nextLoc.TrackHarness == true")
	}
	exclLoc, _ := os.ReadFile(filepath.Join(localRoot, ".git", "info", "exclude"))
	if !strings.Contains(string(exclLoc), ".trackers") || strings.Contains(string(exclLoc), ".claude/settings.json") {
		t.Fatalf("local exclude with track_harness wrong:\n%s", exclLoc)
	}
	// Saving with TrackHarness == nil (as /api/setup does) preserves track_harness = true and is a no-op.
	planRerun, err := setup.PlanApply(nextLoc, setup.Update{
		Mode:    setup.ModeLocal,
		Project: "demo-local",
		Preset:  "keep",
	})
	if err != nil {
		t.Fatalf("PlanApply rerun: %v", err)
	}
	if len(planRerun.Writes) != 0 || len(planRerun.HarnessExcludeLines) != 0 {
		t.Fatalf("expected no-op rerun with nil TrackHarness, got %+v", planRerun)
	}
}

func TestWizardTrackHarnessPrompt(t *testing.T) {
	t.Parallel()
	noBin := func(string) (string, error) { return "", errors.New("not found") }
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if outG, err := exec.Command("git", "-C", dir, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, outG)
	}
	trackTrue := true
	var out, errOut bytes.Buffer
	// Steps: mode=in-repo, project="", gitignore=n, models=preset, test="", webhook="", track_harness="" (accepts [y]).
	code := setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:         dir,
		LiveDir:      filepath.Join(dir, ".cache", "live"),
		TrackHarness: &trackTrue,
		LookPath:     noBin,
		Stdin:        strings.NewReader("in-repo\n\nn\npreset\n\n\n\n"),
		Stdout:       &out,
		Stderr:       &errOut,
	})
	if code != 0 {
		t.Fatalf("RunWizard track-harness: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "(--track-harness)? [y]:") {
		t.Fatalf("expected Step 8 prompt defaulting to [y]:\n%s", out.String())
	}
	sb, err := os.ReadFile(filepath.Join(dir, "z-nile", "settings.toml"))
	if err != nil || !strings.Contains(string(sb), "track_harness = true") {
		t.Fatalf("expected track_harness = true in settings.toml, got %q err=%v", sb, err)
	}
	excl, _ := os.ReadFile(filepath.Join(dir, ".git", "info", "exclude"))
	if strings.Contains(string(excl), ".claude/settings.json") {
		t.Fatalf("expected .claude/settings.json unexcluded, got:\n%s", excl)
	}
}

func TestWizardScratchVolumePrompt(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only wizard scratch prompt")
	}
	noBin := func(string) (string, error) { return "", errors.New("not found") }
	mkRepo := func(t *testing.T) string {
		t.Helper()
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if outG, err := exec.Command("git", "-C", dir, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
			t.Fatalf("git init: %v %s", err, outG)
		}
		return dir
	}

	// 1. Accept ("y") invokes injected ScratchInit and prints status without failing exit code on privileged steps.
	dir1 := mkRepo(t)
	xdg1 := filepath.Join(dir1, "xdg")
	var called int
	var gotProtected []string
	var out1, err1 bytes.Buffer
	code := setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:                  dir1,
		LiveDir:               filepath.Join(dir1, ".cache", "live"),
		LookPath:              noBin,
		Stdin:                 strings.NewReader("in-repo\n\nn\npreset\n\n\nn\ny\n"),
		Stdout:                &out1,
		Stderr:                &err1,
		EnvLookup:             scratch.EnvSliceLookup([]string{"XDG_CONFIG_HOME=" + xdg1}),
		ScratchProtectedRoots: []string{dir1, filepath.Join(dir1, ".git")},
		ScratchInit: func(opts scratch.InitOptions) (scratch.VolumeStatus, error) {
			called++
			gotProtected = opts.ProtectedRoots
			return scratch.VolumeStatus{
				Platform:           "darwin",
				Path:               scratch.DefaultScratchDir,
				Quota:              scratch.DefaultQuota,
				Exists:             false,
				PrivilegedCommands: []string{"diskutil apfs addVolume disk3 APFS zn-scratch -quota 20g"},
			}, nil
		},
	})
	if code != 0 || called != 1 || len(gotProtected) != 2 {
		t.Fatalf("accept: code=%d called=%d protected=%v out=%s err=%s", code, called, gotProtected, out1.String(), err1.String())
	}
	if !strings.Contains(out1.String(), "diskutil apfs addVolume disk3 APFS zn-scratch -quota 20g") {
		t.Fatalf("accept output missing privileged command:\n%s", out1.String())
	}

	// 2. Decline ("n") skips ScratchInit.
	dir2 := mkRepo(t)
	xdg2 := filepath.Join(dir2, "xdg")
	called = 0
	var out2, err2 bytes.Buffer
	code = setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:      dir2,
		LiveDir:   filepath.Join(dir2, ".cache", "live"),
		LookPath:  noBin,
		Stdin:     strings.NewReader("in-repo\n\nn\npreset\n\n\nn\nn\n"),
		Stdout:    &out2,
		Stderr:    &err2,
		EnvLookup: scratch.EnvSliceLookup([]string{"XDG_CONFIG_HOME=" + xdg2}),
		ScratchInit: func(scratch.InitOptions) (scratch.VolumeStatus, error) {
			called++
			return scratch.VolumeStatus{}, nil
		},
	})
	if code != 0 || called != 0 {
		t.Fatalf("decline: code=%d called=%d out=%s err=%s", code, called, out2.String(), err2.String())
	}

	// 3. Already configured prints notice without prompting or calling ScratchInit.
	dir3 := mkRepo(t)
	xdg3 := filepath.Join(dir3, "xdg")
	if _, err := scratch.WriteConfig(scratch.EnvSliceLookup([]string{"XDG_CONFIG_HOME=" + xdg3}), scratch.Config{Dir: "/Volumes/zn-scratch"}); err != nil {
		t.Fatal(err)
	}
	called = 0
	var out3, err3 bytes.Buffer
	code = setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:      dir3,
		LiveDir:   filepath.Join(dir3, ".cache", "live"),
		LookPath:  noBin,
		Stdin:     strings.NewReader("in-repo\n\nn\npreset\n\n\nn\n"),
		Stdout:    &out3,
		Stderr:    &err3,
		EnvLookup: scratch.EnvSliceLookup([]string{"XDG_CONFIG_HOME=" + xdg3}),
		ScratchInit: func(scratch.InitOptions) (scratch.VolumeStatus, error) {
			called++
			return scratch.VolumeStatus{}, nil
		},
	})
	if code != 0 || called != 0 || !strings.Contains(out3.String(), "macOS APFS scratch volume configured: /Volumes/zn-scratch") {
		t.Fatalf("already-configured: code=%d called=%d out=%s err=%s", code, called, out3.String(), err3.String())
	}

	// 4. --models skips scratch prompt entirely.
	dir4 := mkRepo(t)
	xdg4 := filepath.Join(dir4, "xdg")
	called = 0
	var out4, err4 bytes.Buffer
	code = setup.RunWizard(context.Background(), setup.WizardConfig{
		Root:       dir4,
		LiveDir:    filepath.Join(dir4, ".cache", "live"),
		ModelsOnly: true,
		LookPath:   noBin,
		Stdin:      strings.NewReader("preset\ny\n"),
		Stdout:     &out4,
		Stderr:     &err4,
		EnvLookup:  scratch.EnvSliceLookup([]string{"XDG_CONFIG_HOME=" + xdg4}),
		ScratchInit: func(scratch.InitOptions) (scratch.VolumeStatus, error) {
			called++
			return scratch.VolumeStatus{}, nil
		},
	})
	if code != 0 || called != 0 || strings.Contains(out4.String(), "Configure macOS APFS scratch volume") {
		t.Fatalf("models-only: code=%d called=%d out=%s err=%s", code, called, out4.String(), err4.String())
	}
}
