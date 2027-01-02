package setup

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"znile/internal/host"
	"znile/internal/scratch"
)

// WizardConfig configures an interactive `zn init` or `zn init --models` terminal session.
type WizardConfig struct {
	Root                  string
	LiveDir               string
	ModelsOnly            bool
	Project               string
	Gitignore             bool
	HasGitignoreFlag      bool
	TrackHarness          *bool
	Overrides             host.Overrides
	Lookup                host.Lookup
	LookPath              func(string) (string, error)
	Runner                CLIRunner
	Stdin                 io.Reader
	Stdout                io.Writer
	Stderr                io.Writer
	XDGDataHome           string
	EnvLookup             func(string) (string, bool)
	ScratchInit           func(scratch.InitOptions) (scratch.VolumeStatus, error)
	ScratchProtectedRoots []string
}

// RunWizard runs the interactive setup or model configurator wizard and returns a CLI exit code.
func RunWizard(ctx context.Context, cfg WizardConfig) int {
	in := cfg.Stdin
	if in == nil {
		in = os.Stdin
	}
	out := cfg.Stdout
	if out == nil {
		out = os.Stdout
	}
	errOut := cfg.Stderr
	if errOut == nil {
		errOut = os.Stderr
	}
	_ = ctx

	cur, err := LoadStateWithLookPath(cfg.Root, cfg.LiveDir, cfg.Lookup, cfg.LookPath, cfg.Runner)
	if err != nil {
		fmt.Fprintf(errOut, "zn init: %v\n", err)
		return 4
	}
	if cur.LookupNotice != "" {
		fmt.Fprintln(out, "Note: "+cur.LookupNotice)
	}

	reader := bufio.NewReader(in)
	upd := Update{
		ModelsOnly:     cfg.ModelsOnly,
		Mode:           cur.Mode,
		Project:        cur.Project,
		Gitignore:      cur.Gitignore,
		TrackerAddress: cur.TrackerAddress,
		TestCommand:    cur.TestCommand,
		WebhookURL:     cur.WebhookURL,
		Overrides:      cfg.Overrides,
		XDGDataHome:    cfg.XDGDataHome,
	}
	if cfg.Project != "" {
		upd.Project = cfg.Project
	}
	if cfg.HasGitignoreFlag {
		upd.Gitignore = cfg.Gitignore
	}

	if !cfg.ModelsOnly {
		// Step 1: Tracker mode
		mode := promptMode(reader, out, cur)
		upd.Mode = mode
		if mode == ModeInRepo && !cfg.HasGitignoreFlag && !cur.HasSettings {
			upd.Gitignore = true
		}

		// Step 2: Project name
		upd.Project = promptString(reader, out, fmt.Sprintf("Project name [%s]: ", upd.Project), upd.Project)

		// Step 3: Tracker address when separate
		if mode == ModeSeparate {
			fmt.Fprintln(out, "Separate repository: create an EMPTY repository on GitHub (no README, no licence, no .gitignore).")
			defAddr := upd.TrackerAddress
			for {
				prompt := "Tracker address: "
				if defAddr != "" {
					prompt = fmt.Sprintf("Tracker address [%s]: ", defAddr)
				}
				ans := promptString(reader, out, prompt, defAddr)
				if ans != "" {
					upd.TrackerAddress = ans
					break
				}
				fmt.Fprintln(out, "Tracker repository address is required for separate mode.")
			}
		}

		// Step 4: Ignore target
		ignDef := "n"
		if upd.Gitignore {
			ignDef = "y"
		}
		upd.Gitignore = promptYesNo(reader, out, fmt.Sprintf("Add ignore rules to tracked .gitignore instead of .git/info/exclude? [%s]: ", ignDef), upd.Gitignore)
	}

	// Step 5: AI CLIs & models
	printCLIInventory(out, cur.CLIs)
	recommended := RecommendedPreset(cur.CLIs)
	preset, bindings, confirmXHigh := promptModels(reader, out, cur, recommended)
	upd.Preset = preset
	upd.Bindings = bindings
	upd.ConfirmXHigh = confirmXHigh

	if !cfg.ModelsOnly {
		// Step 6: Test command
		defTest := upd.TestCommand
		prompt := "Test command (enter '-' to clear) []: "
		if defTest != "" {
			prompt = fmt.Sprintf("Test command (enter '-' to clear) [%s]: ", defTest)
		}
		testAns := promptString(reader, out, prompt, defTest)
		if testAns == "-" || strings.EqualFold(testAns, "none") {
			testAns = ""
		}
		upd.TestCommand = testAns

		// Step 7: Optional webhook URL
		for {
			whPrompt := "Optional https:// webhook URL (enter '-' to clear) []: "
			if upd.WebhookURL != "" {
				whPrompt = "Optional https:// webhook URL (enter '-' to clear) [configured]: "
			}
			whAns := promptString(reader, out, whPrompt, upd.WebhookURL)
			if whAns == "-" || strings.EqualFold(whAns, "none") {
				whAns = ""
			}
			if err := ValidateWebhookURL(whAns); err != nil {
				fmt.Fprintf(out, "Invalid webhook URL: %v\n", err)
				continue
			}
			upd.WebhookURL = whAns
			break
		}

		// Step 8: Track harness integration files
		trackDef := cur.TrackHarness
		if cfg.TrackHarness != nil {
			trackDef = *cfg.TrackHarness
		}
		trackFlag := "n"
		if trackDef {
			trackFlag = "y"
		}
		trackAns := promptYesNo(reader, out, fmt.Sprintf("Leave generated harness integration files unexcluded so you can commit them (--track-harness)? [%s]: ", trackFlag), trackDef)
		upd.TrackHarness = &trackAns
	}

	plan, err := PlanApply(cur, upd)
	if err != nil {
		fmt.Fprintf(errOut, "zn init: %v\n", err)
		return 4
	}
	if len(plan.Writes) == 0 && len(plan.Deletes) == 0 && len(plan.HarnessExcludeLines) == 0 && !plan.NeedHostInit && !plan.NeedLocalInit && !plan.PushSettings {
		_ = SaveSeenModels(cfg.Root, cur.CLIs)
		fmt.Fprintln(out, "zn is already set up here: nothing changed")
		maybePromptScratchVolume(reader, out, errOut, cfg)
		return 0
	}

	_, steps, err := Apply(cfg.Root, cfg.LiveDir, cur, upd, cfg.Lookup)
	for _, s := range steps {
		fmt.Fprintln(out, s)
	}
	if err != nil {
		fmt.Fprintf(errOut, "zn init: %v\n", err)
		return 4
	}
	maybePromptScratchVolume(reader, out, errOut, cfg)
	return 0
}

func maybePromptScratchVolume(reader *bufio.Reader, out, errOut io.Writer, cfg WizardConfig) {
	if cfg.ModelsOnly || runtime.GOOS != "darwin" {
		return
	}
	envLookup := cfg.EnvLookup
	if envLookup == nil {
		envLookup = os.LookupEnv
	}
	if existing, _, err := scratch.LoadConfig(envLookup); err == nil && existing.Dir != "" {
		fmt.Fprintf(out, "macOS APFS scratch volume configured: %s (run `zn init --scratch` to verify)\n", existing.Dir)
		return
	}
	fmt.Fprintf(out, "Configure macOS APFS scratch volume (%s)? [Y/n]: ", scratch.DefaultScratchDir)
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	if ans != "" && ans != "y" && ans != "yes" && ans != "true" {
		return
	}
	protected := cfg.ScratchProtectedRoots
	if len(protected) == 0 && cfg.Root != "" {
		protected = []string{cfg.Root}
	}
	initFn := cfg.ScratchInit
	if initFn == nil {
		initFn = scratch.InitScratch
	}
	st, serr := initFn(scratch.InitOptions{
		ProtectedRoots: protected,
		EnvLookup:      envLookup,
	})
	if serr != nil {
		fmt.Fprintf(errOut, "zn init: scratch setup warning: %v\n", serr)
		return
	}
	io.WriteString(out, scratch.FormatVolumeStatus(st))
}

func promptString(r *bufio.Reader, out io.Writer, prompt, def string) string {
	fmt.Fprint(out, prompt)
	line, err := r.ReadString('\n')
	if err != nil && line == "" {
		return def
	}
	s := strings.TrimSpace(line)
	if s == "" {
		return def
	}
	return s
}

func promptYesNo(r *bufio.Reader, out io.Writer, prompt string, def bool) bool {
	for {
		fmt.Fprint(out, prompt)
		line, err := r.ReadString('\n')
		if err != nil && line == "" {
			return def
		}
		s := strings.ToLower(strings.TrimSpace(line))
		switch s {
		case "":
			return def
		case "y", "yes", "true":
			return true
		case "n", "no", "false":
			return false
		default:
			fmt.Fprintln(out, "Please enter y or n.")
		}
	}
}

func promptMode(r *bufio.Reader, out io.Writer, cur State) Mode {
	def := cur.Mode
	if def == "" {
		def = cur.RecommendedMode
	}
	fmt.Fprintln(out, "Tracker storage mode:")
	for _, opt := range []struct {
		mode  Mode
		label string
	}{
		{ModeInRepo, "in-repo  (keep .trackers inside this repository)"},
		{ModeSeparate, "separate (clone an external tracker repository)"},
		{ModeLocal, "local    (local-only bare tracker in user data directory)"},
	} {
		mark := ""
		if opt.mode == cur.RecommendedMode {
			mark = " (recommended)"
		}
		fmt.Fprintf(out, "  - %s%s\n", opt.label, mark)
	}
	for {
		ans := strings.ToLower(promptString(r, out, fmt.Sprintf("Tracker mode (in-repo/separate/local) [%s]: ", def), string(def)))
		switch ans {
		case "1", "in-repo", "inrepo":
			return ModeInRepo
		case "2", "separate":
			return ModeSeparate
		case "3", "local":
			return ModeLocal
		default:
			fmt.Fprintln(out, "Please choose in-repo, separate, or local.")
		}
	}
}

func printCLIInventory(out io.Writer, clis []CLIStatus) {
	fmt.Fprintln(out, "Installed AI CLIs:")
	for _, c := range clis {
		if !c.Installed {
			fmt.Fprintf(out, "  - %s: not installed\n", c.Name)
			continue
		}
		if c.Error != "" {
			fmt.Fprintf(out, "  - %s: installed (model scan failed: %s)\n", c.Name, c.Error)
			continue
		}
		var names []string
		for _, m := range c.Models {
			tag := ""
			if m.IsNew {
				tag = " [NEW]"
			}
			names = append(names, m.ID+tag)
		}
		fmt.Fprintf(out, "  - %s: %d models (%s)\n", c.Name, len(c.Models), strings.Join(names, ", "))
	}
}

func promptModels(r *bufio.Reader, out io.Writer, cur State, recommended string) (preset string, bindings []ActivityBinding, confirmXHigh bool) {
	presetLabel := "Claude Cost-Optimal (zero xhigh)"
	if recommended == "agy" {
		presetLabel = "Gemini 4 Cost-Optimal (zero xhigh)"
	}
	fmt.Fprintf(out, "Preset #1 (recommended): %s\n", presetLabel)

	defAction := "preset"
	if cur.HasModelsTOML {
		defAction = "keep"
		fmt.Fprintf(out, "Model configuration (keep/preset/custom) [%s]: ", defAction)
	} else {
		fmt.Fprintf(out, "Model configuration (preset/custom) [%s]: ", defAction)
	}
	line, _ := r.ReadString('\n')
	choice := strings.ToLower(strings.TrimSpace(line))
	if choice == "" {
		choice = defAction
	}
	if choice == "keep" && cur.HasModelsTOML {
		return "keep", cur.Bindings, false
	}
	if choice == "custom" {
		return promptCustomBindings(r, out, cur, recommended)
	}
	return recommended, PresetBindings(recommended), false
}

func promptCustomBindings(r *bufio.Reader, out io.Writer, cur State, recommended string) (string, []ActivityBinding, bool) {
	base := PresetBindings(recommended)
	if len(cur.Bindings) > 0 {
		base = append([]ActivityBinding(nil), cur.Bindings...)
	}
	for i := range base {
		b := &base[i]
		displayDefault := b.Model
		if b.Effort != "" && !strings.HasSuffix(strings.ToLower(b.Model), "-"+strings.ToLower(b.Effort)) {
			displayDefault = b.Model + "-" + b.Effort
		}
		for {
			ans := promptString(r, out, fmt.Sprintf("Model for %s/%s (%s) [%s]: ", b.Activity, b.Level, b.CLI, displayDefault), displayDefault)
			rawEffort := ""
			if ans == b.Model && b.Effort != "" {
				rawEffort = b.Effort
			}
			normModel, normEffort := NormalizeModelBinding(b.CLI, ans, rawEffort)
			cand := ActivityBinding{
				Activity: b.Activity,
				Level:    b.Level,
				CLI:      b.CLI,
				Model:    normModel,
				Effort:   normEffort,
			}
			if err := ValidateBinding(cand); err != nil {
				fmt.Fprintf(out, "Invalid model: %v\n", err)
				continue
			}
			_, _, isXH := SplitModelFamily(normModel, normEffort)
			if isXH {
				fmt.Fprintf(out, "Warning: %s uses xhigh reasoning effort and incurs significantly higher token costs.\n", ans)
				if !promptYesNo(r, out, "Confirm xhigh model choice? [y/N]: ", false) {
					continue
				}
			}
			b.Model = normModel
			b.Effort = normEffort
			break
		}
	}
	for _, sf := range CheckSameFamily(base) {
		fmt.Fprintf(out, "Warning: same-model=yes for %s/%s and %s (family %s).\n", sf.Writer, sf.Level, sf.Reviewer, sf.Family)
	}
	return "custom", base, len(CheckXHigh(base)) > 0
}
