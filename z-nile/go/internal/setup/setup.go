package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"znile/internal/harness"
	"znile/internal/host"
)

// State captures the repository's current setup configuration, scanned CLIs, and warnings.
type State struct {
	Root            string `json:"-"`
	LiveDir         string `json:"-"`
	Mode            Mode   `json:"mode"`
	RecommendedMode Mode   `json:"recommended_mode"`
	LookupNotice    string `json:"lookup_notice,omitempty"`
	HasOrigin       bool   `json:"has_origin"`
	HasRemote       bool   `json:"has_remote"`
	TrackerAddress  string `json:"tracker_address,omitempty"`
	Project         string `json:"project"`
	DefaultProject  string `json:"default_project,omitempty"`
	Gitignore       bool   `json:"gitignore"`
	TrackHarness    bool   `json:"track_harness,omitempty"`
	HasProjectsTOML bool   `json:"has_projects_toml"`
	HasSettings     bool   `json:"has_settings"`
	HasModelsTOML   bool   `json:"has_models_toml"`
	ExistingModels  string `json:"-"`
	TestCommand     string `json:"test_command"`
	// Gate switches carry the loaded file's [gate] settings (c0581, c0609) into the file the plan writes; the setup
	// screen neither shows nor edits them.
	LuauSpecs       string            `json:"-"`
	GoTestCache     string            `json:"-"`
	Mutants         string            `json:"-"`
	LessonsHarvest  string            `json:"-"`
	PreCodeApproval string            `json:"-"`
	WebhookURL      string            `json:"webhook_url"`
	Preset          string            `json:"preset"`
	CLIs            []CLIStatus       `json:"clis"`
	SeenModels      SeenModels        `json:"-"`
	Bindings        []ActivityBinding `json:"bindings,omitempty"`
	Warnings        Warnings          `json:"warnings"`
}

// Warnings holds model cost and same-family review alerts.
type Warnings struct {
	XHigh      []XHighWarning      `json:"xhigh"`
	SameFamily []SameFamilyWarning `json:"same_family"`
}

// Update carries requested setup changes from the wizard or Setup UI.
type Update struct {
	ModelsOnly     bool              `json:"-"`
	Mode           Mode              `json:"mode"`
	Project        string            `json:"project"`
	Gitignore      bool              `json:"gitignore"`
	TrackHarness   *bool             `json:"track_harness,omitempty"`
	TrackerAddress string            `json:"tracker_address,omitempty"`
	TestCommand    string            `json:"test_command"`
	WebhookURL     string            `json:"webhook_url"`
	Preset         string            `json:"preset,omitempty"`
	Bindings       []ActivityBinding `json:"bindings,omitempty"`
	ConfirmXHigh   bool              `json:"confirm_xhigh,omitempty"`
	Overrides      host.Overrides    `json:"-"`
	XDGDataHome    string            `json:"-"`
}

// FileWrite describes one normalized file creation or update planned by PlanApply.
type FileWrite struct {
	RelPath string
	Content string
	Mode    os.FileMode
}

// ApplyPlan lists the minimal file writes and deletes required to transition from State to Update.
type ApplyPlan struct {
	Writes              []FileWrite
	Deletes             []string
	HarnessExcludeLines []string
	NeedHostInit        bool
	NeedLocalInit       bool
	PushSettings        bool
	SettingsPath        string
	SettingsBody        string
}

var inRepoIgnoreLines = []string{".worktree/", ".cache/", "/.trackers/*/rafts/active/*/prompt.md"}

// RecommendedMode returns the suggested tracker mode based on remote presence and origin ownership.
func RecommendedMode(hasRemote, ownsOrigin bool) Mode {
	if !hasRemote {
		return ModeLocal
	}
	if ownsOrigin {
		return ModeInRepo
	}
	return ModeSeparate
}

const ghLookupTimeout = 5 * time.Second

// NewGHLookup returns a host.Lookup backed by the provided gh command runner.
func NewGHLookup(gh func(args ...string) ([]byte, error)) host.Lookup {
	viewer := ""
	return func(id host.RemoteID) (host.Facts, error) {
		if id.Host != "github.com" {
			return host.Facts{}, host.ErrNotServed
		}
		notSignedIn := func(err error) error {
			m := strings.ToLower(err.Error())
			if strings.Contains(m, "gh auth login") || strings.Contains(m, "not logged in") || strings.Contains(m, "authentication") || strings.Contains(m, "http 401") {
				return host.ErrNotSignedIn
			}
			return err
		}
		out, err := gh("api", "--hostname", "github.com", "repos/"+id.Owner+"/"+id.Repo)
		if err != nil {
			return host.Facts{}, notSignedIn(err)
		}
		var r struct {
			Parent *struct {
				FullName string `json:"full_name"`
			} `json:"parent"`
			Permissions struct{ Push, Admin bool }   `json:"permissions"`
			Owner       struct{ Login, Type string } `json:"owner"`
		}
		if err := json.Unmarshal(out, &r); err != nil {
			return host.Facts{}, fmt.Errorf("gh answered for %s/%s with something zn cannot read", id.Owner, id.Repo)
		}
		fa := host.Facts{CanPush: r.Permissions.Push}
		if r.Parent != nil {
			if o, n, ok := strings.Cut(r.Parent.FullName, "/"); ok {
				fa.Parent = &host.RemoteID{Host: "github.com", Owner: o, Repo: n}
			}
		}
		if r.Permissions.Push {
			if viewer == "" {
				u, err := gh("api", "--hostname", "github.com", "user")
				if err != nil {
					return host.Facts{}, notSignedIn(err)
				}
				var v struct{ Login string }
				if json.Unmarshal(u, &v) != nil || v.Login == "" {
					return host.Facts{}, errors.New("gh did not say who is signed in")
				}
				viewer = v.Login
			}
			fa.Owned = strings.EqualFold(r.Owner.Login, viewer) || (r.Owner.Type == "Organization" && r.Permissions.Admin)
		}
		return fa, nil
	}
}

// GHLookup returns a context-bounded host.Lookup using the system gh CLI and optional env.
func GHLookup(ctx context.Context, env []string) host.Lookup {
	if ctx == nil {
		ctx = context.Background()
	}
	return NewGHLookup(func(args ...string) ([]byte, error) {
		cctx, cancel := context.WithTimeout(ctx, ghLookupTimeout)
		defer cancel()
		cmd := exec.CommandContext(cctx, "gh", args...)
		cmd.WaitDelay = 300 * time.Millisecond
		if len(env) > 0 {
			cmd.Env = env
		}
		out, err := cmd.Output()
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				return nil, fmt.Errorf("gh %s: %s", args[0], strings.TrimSpace(string(ee.Stderr)))
			}
			return nil, fmt.Errorf("gh could not be run: %w", err)
		}
		return out, nil
	})
}

// LoadState inspects root, liveDir, git remotes, and installed CLIs to build the current State.
func LoadState(root, liveDir string, lookup host.Lookup, runner CLIRunner) (State, error) {
	return LoadStateContext(context.Background(), root, liveDir, lookup, nil, runner)
}

// LoadStateWithLookPath is LoadState with a custom executable lookup function (for testing or scoped PATH).
func LoadStateWithLookPath(root, liveDir string, lookup host.Lookup, lookPath func(string) (string, error), runner CLIRunner) (State, error) {
	return LoadStateContext(context.Background(), root, liveDir, lookup, lookPath, runner)
}

// LoadStateContext inspects root, liveDir, git remotes, and installed CLIs bounded by ctx.
func LoadStateContext(ctx context.Context, root, liveDir string, lookup host.Lookup, lookPath func(string) (string, error), runner CLIRunner) (State, error) {
	var (
		scanned                          []CLIStatus
		hasRemote, hasOrigin, ownsOrigin bool
		originURL, defaultProj, notice   string
	)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		scanned = ScanCLIs(ctx, lookPath, runner)
	}()
	if root != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hasRemote, hasOrigin, originURL, ownsOrigin, defaultProj, notice = inspectGitOrigin(root, lookup)
		}()
	}
	wg.Wait()
	return buildStateWithOrigin(root, liveDir, scanned, hasRemote, hasOrigin, originURL, ownsOrigin, defaultProj, notice)
}

func stripNewFlags(clis []CLIStatus) []CLIStatus {
	out := make([]CLIStatus, len(clis))
	for i, c := range clis {
		cp := c
		cp.Models = make([]ModelInfo, len(c.Models))
		for j, m := range c.Models {
			m.IsNew = false
			cp.Models[j] = m
		}
		out[i] = cp
	}
	return out
}

func buildState(root, liveDir string, lookup host.Lookup, scanned []CLIStatus) (State, error) {
	var hasRemote, hasOrigin, ownsOrigin bool
	var originURL, defaultProj, notice string
	if root != "" {
		hasRemote, hasOrigin, originURL, ownsOrigin, defaultProj, notice = inspectGitOrigin(root, lookup)
	}
	return buildStateWithOrigin(root, liveDir, scanned, hasRemote, hasOrigin, originURL, ownsOrigin, defaultProj, notice)
}

func buildStateWithOrigin(root, liveDir string, scanned []CLIStatus, hasRemote, hasOrigin bool, originURL string, ownsOrigin bool, defaultProj, notice string) (State, error) {
	st := State{
		Root:    root,
		LiveDir: liveDir,
		Warnings: Warnings{
			XHigh:      []XHighWarning{},
			SameFamily: []SameFamilyWarning{},
		},
	}

	if root != "" {
		seen, err := LoadSeenModels(root)
		if err != nil {
			return st, err
		}
		st.SeenModels = seen
		st.CLIs = MarkNewModels(scanned, seen)
	} else {
		st.CLIs = scanned
	}

	if liveDir != "" {
		wh, err := ReadWebhookURL(liveDir)
		if err != nil {
			return st, err
		}
		st.WebhookURL = wh
	}

	if root == "" {
		st.RecommendedMode = ModeLocal
		st.Mode = ModeLocal
		st.Preset = RecommendedPreset(st.CLIs)
		st.Bindings = PresetBindings(st.Preset)
		return st, nil
	}

	// Inspect existing repository files.
	projectsPath := filepath.Join(root, "z-nile", "projects.toml")
	b, ok, err := readRegularCapped(projectsPath, 256<<10)
	if err != nil {
		return st, err
	}
	if ok {
		st.HasProjectsTOML = true
		if st.DefaultProject == "" {
			st.DefaultProject = parseFirstProjectName(string(b))
		}
	}
	modelsPath := filepath.Join(root, ".models.toml")
	mb, mok, err := readRegularCapped(modelsPath, 512<<10)
	if err != nil {
		return st, err
	}
	if mok {
		st.HasModelsTOML = true
		st.ExistingModels = string(mb)
		st.Bindings = ParseModelsBindings(string(mb))
		st.Preset = detectPresetName(string(mb))
	} else {
		st.Preset = RecommendedPreset(st.CLIs)
		st.Bindings = PresetBindings(st.Preset)
	}
	st.Warnings = Warnings{
		XHigh:      nonNilXHigh(CheckXHigh(st.Bindings)),
		SameFamily: nonNilSameFamily(CheckSameFamily(st.Bindings)),
	}

	inRepoSettings := filepath.Join(root, "z-nile", "settings.toml")
	extSettings := filepath.Join(root, ".trackers", "settings.toml")
	var loadedSettings *SettingsFile
	for _, cand := range []string{inRepoSettings, extSettings} {
		sb, sok, serr := readRegularCapped(cand, 64<<10)
		if serr != nil {
			return st, serr
		}
		if sok {
			parsed, perr := ParseSettings(string(sb))
			if perr != nil {
				return st, fmt.Errorf("%s: %w", cand, perr)
			}
			loadedSettings = &parsed
			st.HasSettings = true
			break
		}
	}

	// Apply pre-inspected git remotes and origin ownership.
	st.HasRemote = hasRemote
	st.HasOrigin = hasOrigin
	st.LookupNotice = notice
	st.RecommendedMode = RecommendedMode(hasRemote, ownsOrigin)
	if defaultProj != "" {
		st.DefaultProject = defaultProj
	}
	if st.DefaultProject == "" {
		if derived, err := host.DeriveProjectName(filepath.Base(root)); err == nil {
			st.DefaultProject = derived
		} else {
			st.DefaultProject = "project"
		}
	}

	if loadedSettings != nil {
		st.Mode = loadedSettings.Mode
		st.Project = loadedSettings.Project
		st.Gitignore = loadedSettings.Gitignore
		st.TrackHarness = loadedSettings.TrackHarness
		st.TestCommand = loadedSettings.TestCommand
		st.LuauSpecs = loadedSettings.LuauSpecs
		st.GoTestCache = loadedSettings.GoTestCache
		st.Mutants = loadedSettings.Mutants
		st.LessonsHarvest = loadedSettings.LessonsHarvest
		st.PreCodeApproval = loadedSettings.PreCodeApproval
	} else {
		if st.HasProjectsTOML && !dirExists(filepath.Join(root, ".trackers", ".git")) {
			st.Mode = ModeInRepo
			st.Gitignore = true
		} else if dirExists(filepath.Join(root, ".trackers", ".git")) {
			st.Mode = ModeSeparate
			if strings.Contains(trackerOrigin(root), "/zn/trackers/") {
				st.Mode = ModeLocal
			}
		} else {
			st.Mode = st.RecommendedMode
			st.Gitignore = st.Mode == ModeInRepo
		}
		st.Project = st.DefaultProject
		st.TestCommand = DetectTestCommand(root)
	}

	if st.Mode == ModeSeparate {
		st.TrackerAddress = trackerOrigin(root)
		if st.TrackerAddress == "" {
			_ = originURL
		}
	}
	if st.Project == "" {
		st.Project = st.DefaultProject
	}
	return st, nil
}

func nonNilXHigh(in []XHighWarning) []XHighWarning {
	if in == nil {
		return []XHighWarning{}
	}
	return in
}

func nonNilSameFamily(in []SameFamilyWarning) []SameFamilyWarning {
	if in == nil {
		return []SameFamilyWarning{}
	}
	return in
}

func detectPresetName(text string) string {
	if len(RotatingLevels(text)) > 0 {
		return "keep" // f0661: a rotating file is kept unless the person picks a preset
	}
	t := strings.TrimSpace(text)
	if t == strings.TrimSpace(RenderPresetTOML("agy")) {
		return "agy"
	}
	if t == strings.TrimSpace(RenderPresetTOML("claude")) {
		return "claude"
	}
	return "custom"
}

func parseFirstProjectName(text string) string {
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "name") {
			if _, v, ok := strings.Cut(line, "="); ok {
				name := unquoteSimpleTOML(strings.TrimSpace(v))
				if name != "" && name != "z-nile" {
					return name
				}
			}
		}
	}
	return ""
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func pathExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func trackerOriginID(root string) (host.RemoteID, bool) {
	trDir := filepath.Join(root, ".trackers")
	if !dirExists(filepath.Join(trDir, ".git")) {
		return host.RemoteID{}, false
	}
	r, err := host.Open(trDir, trDir, filepath.Join(trDir, ".cache", "nohooks"))
	if err != nil {
		return host.RemoteID{}, false
	}
	remotes, err := r.Remotes()
	if err != nil {
		return host.RemoteID{}, false
	}
	for _, rm := range remotes {
		if rm.Name == "origin" && rm.Err == nil {
			return rm.Fetch, true
		}
	}
	return host.RemoteID{}, false
}

func inspectGitOrigin(root string, lookup host.Lookup) (hasRemote, hasOrigin bool, originURL string, ownsOrigin bool, defaultProj string, notice string) {
	if !dirExists(filepath.Join(root, ".git")) {
		return false, false, "", false, "", ""
	}
	r, err := host.Open(root, root, filepath.Join(root, ".cache", "nohooks"))
	if err != nil {
		return false, false, "", false, "", ""
	}
	remotes, err := r.Remotes()
	if err != nil || len(remotes) == 0 {
		return false, false, "", false, "", ""
	}
	var usable []host.Remote
	var origin *host.Remote
	for i := range remotes {
		rm := &remotes[i]
		if rm.Err == nil && rm.NoIdentity == nil {
			usable = append(usable, *rm)
			if rm.Name == "origin" {
				origin = rm
			}
		}
	}
	if len(usable) == 0 {
		return false, false, "", false, "", ""
	}
	hasRemote = true
	if origin != nil {
		hasOrigin = true
		originURL = origin.Fetch.Repo
		if p, perr := host.DeriveProjectName(origin.Fetch.Repo); perr == nil {
			defaultProj = p
		}
		if lookup != nil {
			facts, lerr := lookup(origin.Fetch)
			if lerr != nil {
				notice = fmt.Sprintf("could not verify origin ownership (%v); defaulting to separate tracker", lerr)
			} else {
				ownsOrigin = facts.Owned
			}
		}
	} else {
		if p, perr := host.DeriveProjectName(usable[0].Fetch.Repo); perr == nil {
			defaultProj = p
		}
	}
	return hasRemote, hasOrigin, originURL, ownsOrigin, defaultProj, notice
}

func trackerOrigin(root string) string {
	trDir := filepath.Join(root, ".trackers")
	if !dirExists(filepath.Join(trDir, ".git")) {
		return ""
	}
	r, err := host.Open(trDir, trDir, filepath.Join(trDir, ".cache", "nohooks"))
	if err != nil {
		return ""
	}
	remotes, err := r.Remotes()
	if err != nil {
		return ""
	}
	for _, rm := range remotes {
		if rm.Name == "origin" && rm.Err == nil {
			if rm.Fetch.Host != "" {
				return rm.Fetch.HTTPSURL()
			}
			return rm.Fetch.Repo
		}
	}
	return ""
}

// PlanApply computes the minimal set of file writes and deletes needed to apply upd to cur.
func PlanApply(cur State, upd Update) (ApplyPlan, error) {
	var plan ApplyPlan
	mode := upd.Mode
	if mode == "" {
		mode = cur.Mode
	}
	if !upd.ModelsOnly {
		switch mode {
		case ModeInRepo, ModeSeparate, ModeLocal:
		default:
			return plan, fmt.Errorf("unknown tracker mode %q", mode)
		}
		// c0581, c0609: [gate] switches live in z-nile/settings.toml (the in-repo mode) alone; another mode would delete them.
		for _, sw := range []struct {
			name string
			val  string
		}{
			{"luau_specs", cur.LuauSpecs},
			{"go_test_cache", cur.GoTestCache},
			{"mutants", cur.Mutants},
			{"lessons_harvest", cur.LessonsHarvest},
			{"pre_code_approval", cur.PreCodeApproval},
		} {
			if sw.val != "" && mode != ModeInRepo {
				return plan, fmt.Errorf("z-nile/settings.toml has [gate] %s = %q: only the owner removes it, so the tracker mode stays %s until they do", sw.name, sw.val, ModeInRepo)
			}
		}
		project := strings.TrimSpace(upd.Project)
		if project == "" {
			project = cur.Project
		}
		if project == "" {
			project = cur.DefaultProject
		}
		if project == "" {
			project = "project"
		}
		if err := host.ValidateProjectName(project); err != nil {
			return plan, err
		}
		if err := ValidateWebhookURL(upd.WebhookURL); err != nil {
			return plan, err
		}

		trackHarness := cur.TrackHarness
		if upd.TrackHarness != nil {
			trackHarness = *upd.TrackHarness
		}
		sf := SettingsFile{
			Mode:            mode,
			Project:         project,
			Gitignore:       upd.Gitignore,
			TrackHarness:    trackHarness,
			TestCommand:     strings.TrimSpace(upd.TestCommand),
			LuauSpecs:       cur.LuauSpecs,
			GoTestCache:     cur.GoTestCache,
			Mutants:         cur.Mutants,
			LessonsHarvest:  cur.LessonsHarvest,
			PreCodeApproval: cur.PreCodeApproval,
		}
		settingsBody := FormatSettings(sf)
		plan.SettingsBody = settingsBody

		switch mode {
		case ModeInRepo:
			if cur.Root != "" && dirExists(filepath.Join(cur.Root, ".trackers", ".git")) {
				trDir := filepath.Join(cur.Root, ".trackers")
				return plan, fmt.Errorf("%s already holds an external tracker clone (.git): move %s aside before switching to in-repo mode", trDir, trDir)
			}
			plan.SettingsPath = "z-nile/settings.toml"
			if !cur.HasProjectsTOML {
				plan.Writes = append(plan.Writes,
					FileWrite{
						RelPath: "z-nile/projects.toml",
						Content: fmt.Sprintf("retired = []\n\n[[project]]\nname = %s\nroot = \".trackers/__root__\"\n", quoteTOML(project)),
						Mode:    0o644,
					},
					FileWrite{RelPath: ".trackers/next", Content: "issue 1 start\nraft 1 start\n", Mode: 0o644},
					FileWrite{RelPath: ".trackers/__root__/issues/.gitkeep", Content: "", Mode: 0o644},
					FileWrite{RelPath: ".trackers/__root__/rafts/.gitkeep", Content: "", Mode: 0o644},
				)
			}
			if cur.Root == "" || fileDiffers(filepath.Join(cur.Root, "z-nile", "settings.toml"), settingsBody) {
				plan.Writes = append(plan.Writes, FileWrite{RelPath: "z-nile/settings.toml", Content: settingsBody, Mode: 0o644})
			}
			ignoreRel := ".git/info/exclude"
			if upd.Gitignore {
				ignoreRel = ".gitignore"
			}
			if cur.Root != "" {
				if nextIgn, changed := missingIgnoreContent(filepath.Join(cur.Root, filepath.FromSlash(ignoreRel)), inRepoIgnoreLines); changed {
					plan.Writes = append(plan.Writes, FileWrite{RelPath: ignoreRel, Content: nextIgn, Mode: 0o644})
				}
			}
		case ModeSeparate:
			trDir := filepath.Join(cur.Root, ".trackers")
			if cur.Root != "" && dirExists(trDir) && !dirExists(filepath.Join(trDir, ".git")) {
				return plan, fmt.Errorf("%s is an in-repo tracker folder (no .git): move %s aside before switching to separate mode", trDir, trDir)
			}
			plan.SettingsPath = ".trackers/settings.toml"
			if cur.Root == "" || !dirExists(filepath.Join(trDir, ".git")) {
				if strings.TrimSpace(upd.TrackerAddress) == "" {
					return plan, errors.New("separate tracker mode requires a tracker repository address")
				}
				plan.NeedHostInit = true
			} else {
				curOrig := trackerOrigin(cur.Root)
				if strings.Contains(curOrig, "/zn/trackers/") {
					return plan, fmt.Errorf("%s holds a local bare tracker (%s): move %s aside before switching to separate mode", trDir, curOrig, trDir)
				}
				if addr := strings.TrimSpace(upd.TrackerAddress); addr != "" {
					wantID, werr := host.ParseRemote(addr)
					if werr != nil {
						return plan, werr
					}
					curID, ok := trackerOriginID(cur.Root)
					if !ok || curID != wantID {
						return plan, fmt.Errorf("%s already tracks %q, not %q: move %s aside to change tracker address", trDir, curOrig, addr, trDir)
					}
				}
			}
			if cur.Root != "" && pathExists(filepath.Join(cur.Root, "z-nile", "settings.toml")) {
				plan.Deletes = append(plan.Deletes, "z-nile/settings.toml")
			}
			if cur.Root == "" || fileDiffers(filepath.Join(cur.Root, ".trackers", "settings.toml"), settingsBody) {
				plan.PushSettings = true
				plan.Writes = append(plan.Writes, FileWrite{RelPath: ".trackers/settings.toml", Content: settingsBody, Mode: 0o644})
			}
		case ModeLocal:
			trDir := filepath.Join(cur.Root, ".trackers")
			if cur.Root != "" && dirExists(trDir) && !dirExists(filepath.Join(trDir, ".git")) {
				return plan, fmt.Errorf("%s is an in-repo tracker folder (no .git): move %s aside before switching to local mode", trDir, trDir)
			}
			plan.SettingsPath = ".trackers/settings.toml"
			if cur.Root == "" || !dirExists(filepath.Join(trDir, ".git")) {
				plan.NeedLocalInit = true
			} else {
				curOrig := trackerOrigin(cur.Root)
				if !strings.Contains(curOrig, "/zn/trackers/") {
					return plan, fmt.Errorf("%s holds an external tracker clone (%s): move %s aside before switching to local mode", trDir, curOrig, trDir)
				}
			}
			if cur.Root != "" && pathExists(filepath.Join(cur.Root, "z-nile", "settings.toml")) {
				plan.Deletes = append(plan.Deletes, "z-nile/settings.toml")
			}
			if cur.Root == "" || fileDiffers(filepath.Join(cur.Root, ".trackers", "settings.toml"), settingsBody) {
				plan.PushSettings = true
				plan.Writes = append(plan.Writes, FileWrite{RelPath: ".trackers/settings.toml", Content: settingsBody, Mode: 0o644})
			}
		}
	}

	bindings := resolveUpdateBindings(cur, upd)
	// f0661: this page writes one model per level, so a save over a models file whose levels rotate would flatten them
	if cur.HasModelsTOML && upd.Preset != "keep" {
		if rot := RotatingLevels(cur.ExistingModels); len(rot) > 0 {
			if body := renderUpdateModels(cur, upd, bindings); body != "" && normalizeTOML(body) != normalizeTOML(cur.ExistingModels) {
				return plan, fmt.Errorf("the models file rotates (%s): this page writes one model per level and would flatten them; choose Keep current .models.toml, or edit .models.toml by hand", strings.Join(rot, ", "))
			}
		}
	}
	if upd.Preset == "custom" && len(bindings) == 0 {
		return plan, errors.New("custom model configuration requires at least one activity binding")
	}
	if len(CheckXHigh(bindings)) > 0 && !upd.ConfirmXHigh {
		return plan, errors.New("xhigh model selected without confirmation (confirm_xhigh required)")
	}

	modelsBody := renderUpdateModels(cur, upd, bindings)
	if modelsBody != "" {
		if err := ValidateBindings(bindings); err != nil {
			return plan, err
		}
		if cur.Root == "" || !cur.HasModelsTOML || normalizeTOML(cur.ExistingModels) != normalizeTOML(modelsBody) {
			plan.Writes = append(plan.Writes, FileWrite{RelPath: ".models.toml", Content: modelsBody, Mode: 0o644})
		}
	}

	if !upd.ModelsOnly && cur.Root != "" {
		trackHarness := cur.TrackHarness
		if upd.TrackHarness != nil {
			trackHarness = *upd.TrackHarness
		}
		harnesses := harness.DetectHarnesses(cur.Root, nil, cur.ExistingModels)
		for _, c := range cur.CLIs {
			if !c.Installed {
				continue
			}
			switch c.Name {
			case "agy":
				harnesses.Agy = true
			case "agent":
				harnesses.Cursor = true
			}
		}
		hp, herr := harness.PlanRepoWiringFromDisk(harness.RepoWiringOptions{
			Root:         cur.Root,
			TrackHarness: trackHarness,
			Harnesses:    harnesses,
			HasHarnesses: true,
		})
		if herr != nil {
			return plan, herr
		}
		for _, w := range hp.Writes {
			plan.Writes = append(plan.Writes, FileWrite{RelPath: w.RelPath, Content: w.Content, Mode: w.Mode})
		}
		plan.HarnessExcludeLines = hp.ExcludeLines
	}

	if !upd.ModelsOnly && cur.LiveDir != "" {
		notifyPath := filepath.Join(cur.LiveDir, "notify.toml")
		if upd.WebhookURL == "" {
			if _, err := os.Lstat(notifyPath); err == nil {
				plan.Deletes = append(plan.Deletes, "notify.toml")
			}
		} else {
			nb := FormatNotifyTOML(upd.WebhookURL)
			if fileDiffers(notifyPath, nb) {
				plan.Writes = append(plan.Writes, FileWrite{RelPath: "live:notify.toml", Content: nb, Mode: 0o600})
			}
		}
	}
	return plan, nil
}

func resolveUpdateBindings(cur State, upd Update) []ActivityBinding {
	if upd.Preset == "agy" || upd.Preset == "claude" {
		return PresetBindings(upd.Preset)
	}
	if upd.Preset == "keep" {
		return cur.Bindings
	}
	if len(upd.Bindings) > 0 {
		return upd.Bindings
	}
	if upd.Preset == "" && cur.HasModelsTOML {
		return cur.Bindings
	}
	preset := RecommendedPreset(cur.CLIs)
	return PresetBindings(preset)
}

func renderUpdateModels(cur State, upd Update, bindings []ActivityBinding) string {
	if upd.Preset == "keep" && cur.HasModelsTOML {
		return ""
	}
	if upd.Preset == "agy" || upd.Preset == "claude" {
		return RenderPresetTOML(upd.Preset)
	}
	if upd.Preset == "" && len(upd.Bindings) == 0 && cur.HasModelsTOML {
		return ""
	}
	if len(upd.Bindings) > 0 {
		return RenderModelsTOML(upd.Bindings)
	}
	if len(bindings) > 0 {
		return RenderModelsTOML(bindings)
	}
	return RenderPresetTOML(RecommendedPreset(cur.CLIs))
}

func normalizeTOML(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

func fileDiffers(path, want string) bool {
	b, ok, err := readRegularCapped(path, 512<<10)
	if err != nil || !ok {
		return true
	}
	return normalizeTOML(string(b)) != normalizeTOML(want)
}

func missingIgnoreContent(path string, lines []string) (string, bool) {
	var text string
	if b, ok, _ := readRegularCapped(path, 512<<10); ok {
		text = string(b)
	}
	have := map[string]bool{}
	for _, l := range strings.Split(text, "\n") {
		have[strings.Trim(strings.TrimRight(l, " \t\r"), "/")] = true
	}
	var add []string
	for _, l := range lines {
		if !have[strings.Trim(l, "/")] {
			add = append(add, l)
		}
	}
	if len(add) == 0 {
		return "", false
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text + strings.Join(add, "\n") + "\n", true
}

// Apply executes PlanApply atomically against root and liveDir and returns the refreshed State and summary steps.
func Apply(root, liveDir string, cur State, upd Update, lookup host.Lookup) (State, []string, error) {
	return ApplyContext(context.Background(), root, liveDir, cur, upd, lookup)
}

// ApplyContext executes PlanApply atomically against root and liveDir and refreshes State bounded by ctx.
func ApplyContext(ctx context.Context, root, liveDir string, cur State, upd Update, lookup host.Lookup) (State, []string, error) {
	if root == "" {
		return cur, nil, errors.New("setup apply requires a repository root")
	}
	plan, err := PlanApply(cur, upd)
	if err != nil {
		return cur, nil, err
	}
	var steps []string
	if plan.NeedHostInit {
		initSteps, ierr := host.Init(host.InitOptions{
			Root:      root,
			Tracker:   upd.TrackerAddress,
			Gitignore: upd.Gitignore,
			Overrides: upd.Overrides,
			Project:   upd.Project,
			Lookup:    lookup,
		})
		steps = append(steps, initSteps...)
		if ierr != nil {
			return cur, steps, ierr
		}
	}
	if plan.NeedLocalInit {
		initSteps, ierr := host.InitLocal(host.InitLocalOptions{
			Root:        root,
			Project:     upd.Project,
			Gitignore:   upd.Gitignore,
			Overrides:   upd.Overrides,
			XDGDataHome: upd.XDGDataHome,
		})
		steps = append(steps, initSteps...)
		if ierr != nil {
			return cur, steps, ierr
		}
	}

	for _, w := range plan.Writes {
		switch {
		case w.RelPath == ".trackers/settings.toml":
			continue
		case w.RelPath == "live:notify.toml":
			if liveDir == "" {
				continue
			}
			if err := writeFileAtomic(filepath.Join(liveDir, "notify.toml"), w.Content, w.Mode); err != nil {
				return cur, steps, err
			}
			steps = append(steps, "wrote notify.toml")
		default:
			dest := filepath.Join(root, filepath.FromSlash(w.RelPath))
			if err := writeFileAtomic(dest, w.Content, w.Mode); err != nil {
				return cur, steps, err
			}
			steps = append(steps, "wrote "+w.RelPath)
		}
	}

	if len(plan.HarnessExcludeLines) > 0 {
		wrote, err := harness.AppendExcludeLines(root, plan.HarnessExcludeLines)
		if err != nil {
			return cur, steps, err
		}
		if wrote {
			steps = append(steps, "updated .git/info/exclude")
		}
	}

	if plan.PushSettings && (upd.Mode == ModeSeparate || upd.Mode == ModeLocal || cur.Mode == ModeSeparate || cur.Mode == ModeLocal) {
		proj := strings.TrimSpace(upd.Project)
		if proj == "" {
			proj = cur.Project
		}
		if err := host.CommitAndPushSettings(filepath.Join(root, ".trackers"), proj, plan.SettingsBody); err != nil {
			return cur, steps, err
		}
		steps = append(steps, "committed and pushed .trackers/settings.toml")
	}

	for _, del := range plan.Deletes {
		switch del {
		case "notify.toml":
			if liveDir != "" {
				if err := os.Remove(filepath.Join(liveDir, "notify.toml")); err != nil && !os.IsNotExist(err) {
					return cur, steps, err
				}
				steps = append(steps, "removed notify.toml")
			}
		case "z-nile/settings.toml":
			p := filepath.Join(root, "z-nile", "settings.toml")
			if st, err := os.Lstat(p); err == nil {
				if st.Mode()&os.ModeSymlink != 0 {
					return cur, steps, fmt.Errorf("%s is a symbolic link: refusing to remove", p)
				}
				if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
					return cur, steps, err
				}
				steps = append(steps, "removed z-nile/settings.toml")
			}
		}
	}

	if err := SaveSeenModels(root, cur.CLIs); err != nil {
		return cur, steps, err
	}

	_ = ctx
	next, err := buildState(root, liveDir, lookup, stripNewFlags(cur.CLIs))
	if err != nil {
		return cur, steps, err
	}
	return next, steps, nil
}

// LoadSeenModels loads <root>/.cache/zn/seen-models.json if present.
func LoadSeenModels(root string) (SeenModels, error) {
	out := SeenModels{Version: 1, CLIs: map[string][]string{}}
	if root == "" {
		return out, nil
	}
	p := filepath.Join(root, ".cache", "zn", "seen-models.json")
	b, exists, err := readRegularCapped(p, 512<<10)
	if err != nil || !exists {
		return out, err
	}
	if err := json.Unmarshal(b, &out); err != nil || out.CLIs == nil {
		if err != nil {
			return SeenModels{Version: 1, CLIs: map[string][]string{}}, fmt.Errorf("%s: %w", p, err)
		}
		return SeenModels{Version: 1, CLIs: map[string][]string{}}, fmt.Errorf("%s: missing clis map", p)
	}
	if out.Version == 0 {
		out.Version = 1
	}
	return out, nil
}

// SaveSeenModels writes <root>/.cache/zn/seen-models.json atomically (mode 0600) only when changed.
func SaveSeenModels(root string, clis []CLIStatus) error {
	if root == "" {
		return nil
	}
	prev, _ := LoadSeenModels(root)
	nextMap := make(map[string][]string, len(prev.CLIs))
	for k, v := range prev.CLIs {
		nextMap[k] = append([]string(nil), v...)
	}
	for _, c := range clis {
		if !c.Installed || len(c.Models) == 0 {
			continue
		}
		ids := make([]string, len(c.Models))
		for i, m := range c.Models {
			ids[i] = m.ID
		}
		sort.Strings(ids)
		nextMap[c.Name] = ids
	}
	next := SeenModels{Version: 1, CLIs: nextMap}
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	content := string(b) + "\n"
	p := filepath.Join(root, ".cache", "zn", "seen-models.json")
	if !fileDiffers(p, content) {
		return nil
	}
	return writeFileAtomic(p, content, 0o600)
}

func writeFileAtomic(dest, content string, mode os.FileMode) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if st, err := os.Lstat(dest); err == nil {
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symbolic link: refusing to overwrite", dest)
		}
	}
	tmp, err := os.CreateTemp(dir, ".zn-setup-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, werr := tmp.WriteString(content)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmpName, mode)); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dest); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
