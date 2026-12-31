package idea

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/doctor"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/ideawork"
	"znile/internal/modelstep"
	"znile/internal/plumbing"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/workprofile"
)

var (
	issueRe = regexp.MustCompile(`^[fdc][0-9]{4}$`)
	roundRe = regexp.MustCompile(`^idea-(review|refute)-([0-9]+)\.md$`)
)

type subRecord struct {
	activity string
	spec     guardutil.Spec
}

// stage is one run of the idea stage on one ticket.
type stage struct {
	ctx         context.Context
	env         guardutil.Env
	id          string
	item        store.Item
	cli         string
	layers      []guardutil.ModelsLayer
	consent     []guardutil.ConsentRow
	subSpecs    []subRecord
	legacy      bool // .models.toml still names roles: an author is then told by its exact id
	settings    guardutil.Settings
	checking    func() bool
	calls       int
	base        string // where the ticket's files are: the checkout, or its stage (f0618)
	staged      bool
	mature      bool
	basisDigest string
	level       string
}

// Run drafts ticket <id>'s idea, has it challenged for up to [rounds] idea rounds and writes the ticket and its review files,
// all of them or none.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := run(ctx, e, args); err != nil {
		var oe ownerExitError
		if errors.As(err, &oe) {
			if oe.msg != "" {
				fmt.Fprintln(e.Stderr, oe.msg)
			}
			return oe.code
		}
		return stateutil.WriteErr(e.Stderr, "idea", err)
	}
	return 0
}

func run(ctx context.Context, env guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, map[string]bool{
		"--stage":           false,
		"--mature":          false,
		"--owner-edit":      false,
		"--owner-challenge": false,
		"--hash":            true,
	})
	if len(opts["--owner-edit"]) > 0 && len(opts["--owner-challenge"]) > 0 {
		return ownerErr(2, "idea takes one of --owner-edit and --owner-challenge")
	}
	if len(opts["--owner-edit"]) > 0 {
		return runOwnerEdit(ctx, env, pos, opts)
	}
	if len(opts["--owner-challenge"]) > 0 {
		return runOwnerChallenge(ctx, env, pos, opts)
	}
	if len(pos) == 0 || !issueRe.MatchString(pos[0]) {
		return stateutil.CLIFail("usage: idea <id> [--text <rough>] [--cli <name>] [--stage] [--mature]")
	}
	s := &stage{ctx: ctx, env: env, id: pos[0], base: env.RepoRoot, mature: len(opts["--mature"]) > 0}
	// f0618: in the main checkout (or with a stage named) the idea is written into the ticket's stage, never the
	// checkout; a capture worktree keeps writing in place.
	st, found, err := stateutil.FindStaged(ctx, env, s.id)
	if err != nil {
		return err
	}
	if !found && (len(opts["--stage"]) > 0 || stateutil.InMain(ctx, env)) {
		main, merr := stateutil.StageMain(ctx, env)
		if merr != nil {
			return merr
		}
		meta, dir, oerr := plumbing.EnsureStage(ctx, main, env.Environ, plumbing.KindCapture, s.id)
		if oerr != nil {
			return stateutil.CLIFail(oerr.Error())
		}
		st, found = stateutil.Staged{Meta: meta, Dir: dir, Main: main}, true
	}
	if found {
		s.base, s.staged = st.Dir, true
	} else if err := cli.RefuseInMainCheckout(ctx, env.RepoRoot, env.Environ, "idea", "", ""); err != nil {
		return stateutil.CLIFail(err.Error())
	}
	doc, err := s.load()
	if err != nil {
		return err
	}
	fm := cli.LenientFront(doc)
	localMode, aerr := trackerfmt.ParseApprovalMode(fm["approval"])
	if aerr != nil {
		return stateutil.CLIFailf("idea: %s: %s", s.id, aerr.Error())
	}
	if orig, _, code, gerr := cli.GitRun(ctx, env.RepoRoot, env.Environ, "show", "origin/main:"+s.item.Doc); gerr == nil && code == 0 {
		ofm := cli.LenientFront(orig)
		preOff := false
		if v := cli.EnvLookup(env.Environ, "ZN_PRE_CODE_APPROVAL"); v != "" {
			preOff = strings.EqualFold(v, "off") || v == "0" || strings.EqualFold(v, "false")
		} else {
			sf, _ := host.ReadOriginSettings(ctx, env.RepoRoot, env.Environ)
			preOff = sf.PreCodeApproval == host.SwitchOff
		}
		oldMode, oerr := trackerfmt.ResolveApprovalMode(ofm["approval"], ofm["risk"], ofm["type"], preOff)
		newMode := localMode
		if newMode == "" {
			newMode, _ = trackerfmt.ResolveApprovalMode("", fm["risk"], fm["type"], preOff)
		}
		if oerr == nil && newMode != "" {
			if prob := trackerfmt.ApprovalDowngradeProblem(s.id, oldMode, newMode, doc); prob != "" {
				return stateutil.CLIFail("idea: " + prob)
			}
		}
	}
	rough := doc
	if text := opts["--text"]; len(text) > 0 {
		rough = text[0]
	}
	flag := ""
	if given := opts["--cli"]; len(given) > 0 {
		flag = given[0]
	}
	s.level = ideaRiskLevel(fm["risk"])
	if err := s.models(flag); err != nil {
		return err
	}
	if err := s.write(doc, rough); err != nil {
		return err
	}
	s.printTributaryHint(doc)
	return nil
}

func (s *stage) printTributaryHint(doc string) {
	tributary := cli.LenientFront(doc)["tributary"]
	if tributary == "" || tributary == "unsorted" || tributary == "earlier-work" {
		return
	}
	tracker, err := store.OpenTracker(s.env.RepoRoot)
	if err != nil {
		return
	}
	all, err := tracker.All(store.KindIssue)
	if err != nil {
		return
	}
	cluster := make([]query.ClusterIssue, 0, len(all))
	for _, it := range all {
		raw, rerr := os.ReadFile(filepath.Join(s.env.RepoRoot, filepath.FromSlash(it.Doc)))
		if rerr != nil {
			continue
		}
		fm := cli.LenientFront(string(raw))
		cluster = append(cluster, query.ClusterIssue{
			ID:        it.ID,
			Root:      it.Root,
			Status:    cli.EffectiveStatus(fm, string(it.State)),
			Tributary: fm["tributary"],
		})
	}
	sibs := query.OpenTributarySiblings(tributary, s.item.Root, s.id, cluster)
	if len(sibs) == 0 {
		return
	}
	ids := make([]string, 0, len(sibs))
	for _, sib := range sibs {
		ids = append(ids, sib.ID)
	}
	fmt.Fprintf(s.env.Stdout, "note: open backlog siblings in tributary %s: %s — join them with --cohort <slug> / cohort: if coupled\n", tributary, strings.Join(ids, ", "))
}

// load finds the ticket and returns its document.
func (s *stage) load() (string, error) {
	tracker, err := store.OpenTracker(s.env.RepoRoot)
	if err != nil {
		return "", err
	}
	if s.staged {
		tracker = store.NewTracker(s.base, tracker.Registry)
	}
	item, err := tracker.Find(s.id)
	if err != nil {
		return "", err
	}
	if item == nil || item.Kind != store.KindIssue {
		return "", stateutil.CLIFailf("idea: %s is not an issue in this checkout", s.id)
	}
	s.item = *item
	text, err := os.ReadFile(s.at(item.Doc))
	if err != nil {
		return "", err
	}
	if cli.IsClosed(cli.LenientFront(string(text))) {
		return "", stateutil.CLIFailf("idea: %s is closed (won't do): nothing to write", s.id)
	}
	return string(text), nil
}

func (s *stage) at(rel string) string { return filepath.Join(s.base, filepath.FromSlash(rel)) }

// models settles the one CLI that runs the stage: --cli, then ZN_CLI, then, where .models.toml still names roles, the idea
// role's own. A CLI that cannot deliver an activity is an error, never a move to another.
func (s *stage) models(flag string) error {
	layers, err := guardutil.WalkLayers(s.env.RepoRoot, s.item.Dir)
	if err != nil {
		return err
	}
	consent, err := guardutil.LoadConsentAt(func(rel string) (string, bool) {
		out, _, code, gerr := cli.GitRun(s.ctx, s.env.RepoRoot, s.env.Environ, "show", "origin/main:"+rel)
		if gerr != nil || code != 0 {
			return "", false
		}
		return out, true
	})
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	name, problem, err := guardutil.CLIFor(layers, "idea", flag, cli.EnvLookup(s.env.Environ, "ZN_CLI"), "idea")
	if err != nil {
		return err
	}
	if name == "" {
		return stateutil.CLIFail(problem)
	}
	cfg, err := guardutil.Config(layers)
	if err != nil {
		return err
	}
	s.cli, s.layers, s.consent, s.legacy, s.settings = name, layers, consent, cfg.Legacy, guardutil.SettingsOf(layers)
	var inCheck *bool
	s.checking = func() bool {
		if inCheck == nil {
			said := doctor.Checking(s.ctx, s.env.RepoRoot, s.env.Environ)
			inCheck = &said
		}
		return *inCheck
	}
	return nil
}

func ideaRiskLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "easy", "normal", "risky":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "normal"
	}
}

func (s *stage) spec(activity, author string) (guardutil.Spec, error) {
	// f0661: idea and idea-challenge take the idea's own number; the challenge steps past the idea's model
	var authors []string
	if author != "" {
		authors = []string{author}
	}
	level := ideaRiskLevel(s.level)
	spec, why, err := guardutil.ResolveReviewWithConsent(s.layers, s.cli, activity, level, authors, "", guardutil.TurnOf(s.id, nil), s.consent)
	if err != nil {
		return guardutil.Spec{}, err
	}
	if spec == nil {
		refusal, err := guardutil.Refusal(s.layers, s.cli, activity, level, why)
		if err != nil {
			return guardutil.Spec{}, err
		}
		return guardutil.Spec{}, stateutil.CLIFail("idea: " + refusal)
	}
	return *spec, nil
}

// guard refuses a real CLI inside a check run: only one under this checkout's .cache may start there.
func (s *stage) guard(bin string) string {
	if !s.checking() {
		return ""
	}
	return doctor.OutsideCache(s.env.RepoRoot, bin, bin)
}

// preflight checks the CLI's configured models against its live catalog before the first token is spent.
func (s *stage) preflight() error {
	path := s.path()
	bin := guardutil.ResolveBinInDir(s.env.RepoRoot, s.cli, path)
	if bin == "" {
		return nil
	}
	environ := modelstep.WithEnv(s.env.Environ, map[string]string{"PATH": path})
	check, err := guardutil.PreflightCLI(s.ctx, s.cli, bin, s.layers, environ, s.guard)
	if err != nil {
		return err
	}
	if why := guardutil.FormatRefusal("idea", check); why != "" {
		return stateutil.CLIFail(why)
	}
	return nil
}

func (s *stage) path() string {
	if path := cli.EnvLookup(s.env.Environ, "PATH"); path != "" {
		return path
	}
	return "/usr/bin:/bin"
}

// call makes one supervised call (with ordered cross-CLI quota fallback on verified quota), records what it cost, and returns prose and model id.
func (s *stage) call(spec guardutil.Spec, activity, author, prompt, phase string, accept func(string) bool) (string, string, error) {
	runPath := s.path()
	driveAndRecord := func(callSpec guardutil.Spec, stateDir string) (modelstep.Driven, error) {
		driven := modelstep.Drive(s.ctx, modelstep.DriveRequest{
			Spec: modelstep.ModelSpec{CLI: callSpec.CLI, Runtime: callSpec.Runtime, Model: callSpec.Model, Effort: callSpec.Effort,
				MaxTokens: callSpec.MaxTokens, MaxCalls: callSpec.MaxCalls, MaxMinutes: callSpec.MaxMinutes},
			Settings: modelstep.Settings{StallSeconds: s.settings.StallSeconds, ToolSeconds: s.settings.ToolSeconds},
			Prompt:   prompt,
			Cwd:      s.env.RepoRoot,
			StateDir: stateDir,
			Path:     runPath,
			Env:      s.env.Environ,
			Guard:    s.guard,
			Accept:   func(raw string) bool { return accept(Prose(raw)) },
		})
		branch, head := spendutil.BranchOf(s.ctx, s.env.RepoRoot, s.env.Environ)
		for _, a := range driven.Attempts {
			s.calls++
			subject := s.id + " " + a.Outcome
			if callSpec.SameAsAuthor && callSpec.Writer != "" {
				subject += " " + spendutil.ReviewRecNote(callSpec.Writer)
			}
			if subNote := guardutil.SubstitutionNote(callSpec); subNote != "" {
				subject += " " + subNote
				if a.Outcome == "ok" {
					s.subSpecs = append(s.subSpecs, subRecord{activity: activity, spec: callSpec})
				}
			}
			profile, _ := workprofile.RawFromEnv(s.env.Environ)
			line := spendutil.BufferLine{Kind: "row", Phase: phase, Subject: subject, Wall: a.Wall, CPU: a.CPU,
				Model: driven.Model, ID: s.id, Branch: branch, Head: head, WorkProfile: profile}
			var missing []string
			shown := map[string]string{"tokens": "unmeasured", "wall": "unmeasured", "cpu": "unmeasured"}
			if a.CPU != nil {
				shown["cpu"] = fmt.Sprintf("%.3f", *a.CPU)
			} else {
				missing = append(missing, "cpu")
			}
			if a.Tokens > 0 {
				n := int64(a.Tokens)
				line.Tokens = &n
				shown["tokens"] = strconv.Itoa(a.Tokens)
			} else {
				missing = append(missing, "tokens")
			}
			if a.Wall != nil {
				shown["wall"] = fmt.Sprintf("%.1f", *a.Wall)
			} else {
				missing = append(missing, "wall")
			}
			line.Unmeasured = strings.Join(missing, ",")
			if err := spendutil.AppendBufferLine(s.env.RepoRoot, line); err != nil {
				return driven, err
			}
			note := ""
			if a.Outcome != "ok" {
				note = " " + a.Detail
			}
			fmt.Fprintf(s.env.Stdout, "idea: %s model %s tokens %s wall %s cpu %s %s%s\n",
				phase, driven.Model, shown["tokens"], shown["wall"], shown["cpu"], a.Outcome, note)
		}
		return driven, nil
	}
	driven, err := driveAndRecord(spec, filepath.Join(s.env.RepoRoot, ".cache", "idea-run", s.id, phase))
	if err != nil {
		return "", "", err
	}
	if driven.Outcome == "ok" {
		return Prose(driven.Prose), driven.Model, nil
	}
	if driven.Outcome != "quota" {
		return "", "", stateutil.CLIFailf("idea: %s: %s", phase, driven.Detail)
	}
	lastDetail := driven.Detail
	prevCLI := spec.CLI
	var authors []string
	if author != "" {
		authors = []string{author}
	}
	fallbacks, err := guardutil.FallbackSpecsAt(s.layers, s.cli, activity, "normal", authors, guardutil.TurnOf(s.id, nil))
	if err != nil {
		return "", "", err
	}
	for _, fb := range fallbacks {
		fmt.Fprintf(s.env.Stderr, "idea: %s hit quota; falling back to %s (%s)\n", prevCLI, fb.CLI, guardutil.SpecID(fb))
		fbBin := guardutil.ResolveBinInDir(s.env.RepoRoot, fb.CLI, runPath)
		if fbBin == "" {
			continue
		}
		if why := s.guard(fbBin); why != "" {
			return "", "", stateutil.CLIFailf("idea: %s: %s", phase, why)
		}
		fbCheck, perr := guardutil.PreflightCLI(s.ctx, fb.CLI, fbBin, s.layers, modelstep.WithEnv(s.env.Environ, map[string]string{"PATH": runPath}), s.guard)
		if perr != nil {
			return "", "", perr
		}
		if guardutil.FormatRefusal("idea", fbCheck) != "" {
			continue
		}
		fbDriven, derr := driveAndRecord(fb, filepath.Join(s.env.RepoRoot, ".cache", "idea-run", s.id, phase+"-"+fb.CLI))
		if derr != nil {
			return "", "", derr
		}
		if fbDriven.Outcome == "ok" {
			return Prose(fbDriven.Prose), fbDriven.Model, nil
		}
		if fbDriven.Outcome != "quota" {
			return "", "", stateutil.CLIFailf("idea: %s: %s", phase, fbDriven.Detail)
		}
		lastDetail = fbDriven.Detail
		prevCLI = fb.CLI
	}
	return "", "", stateutil.CLIFailf("idea: %s: %s", phase, lastDetail)
}

// file is one review or refute file of the run.
type file struct{ path, text string }

// result is what the rounds gave: the last draft, the files and what stays open.
type result struct {
	draft   Draft
	files   []file
	open    []string
	reviews []string
	refutes []string
	last    int
	verdict string
}

// write runs the draft and its rounds, then writes everything: a challenger that fails in a later round leaves the folder
// as it was.
func (s *stage) write(doc, rough string) error {
	preserved := PreservedProblemLines(doc)
	isDefect := cli.LenientFront(doc)["type"] == "defect"
	if s.mature {
		s.basisDigest = ideawork.BasisDigest(doc)
	}
	out, err := s.rounds(rough, preserved, isDefect)
	if err != nil {
		return err
	}
	applied := Apply(doc, out.draft, out.open)
	applied = ideawork.PreserveScopeDecisions(doc, applied)
	if len(preserved) > 0 {
		probBody, _ := section(led(applied), "Problem")
		if missing := MissingPreservedLines(preserved, probBody); len(missing) > 0 {
			return stateutil.CLIFailf("idea: ## Problem dropped preserved line(s): %s", strings.Join(missing, " | "))
		}
	}
	text, err := stateutil.WithFront(applied, "idea", "challenged")
	if err != nil {
		return err
	}
	written := map[string]bool{}
	for _, f := range append([]file{{s.item.Doc, text}}, out.files...) {
		if err := fsx.ReplaceFile(s.at(f.path), []byte(f.text), 0o644); err != nil {
			return err
		}
		written[f.path] = true
	}
	if err := s.removeStale(written, out.last); err != nil {
		return err
	}
	if len(s.subSpecs) > 0 {
		gPath := s.at(s.item.Dir + "/" + trackerfmt.GuessesFile)
		existing := ""
		if raw, rerr := os.ReadFile(gPath); rerr == nil {
			existing = string(raw)
		}
		when := stateutil.TodayUTC()
		changed := false
		for _, rec := range s.subSpecs {
			updated, _, added, aerr := trackerfmt.AppendSubstitutionGuess(existing, "design", when, rec.activity, rec.spec.SubstitutedFrom, rec.spec.StandInAlias, guardutil.SpecID(rec.spec))
			if aerr != nil {
				return aerr
			}
			if added {
				existing = updated
				changed = true
			}
		}
		if changed {
			if err := fsx.ReplaceFile(gPath, []byte(existing), 0o644); err != nil {
				return err
			}
		}
	}
	for _, path := range append(append(out.refutes, s.item.Doc), out.reviews...) {
		fmt.Fprintln(s.env.Stdout, path)
	}
	verdict := out.verdict
	if verdict == "" {
		verdict = "nil"
	}
	fmt.Fprintf(s.env.Stdout, "idea: calls %d\n", s.calls)
	if s.mature {
		fmt.Fprintf(s.env.Stdout, "idea: open %d\n", len(out.open))
	}
	if s.staged {
		if s.mature {
			fmt.Fprintf(s.env.Stdout, "idea: verdict %s; written in its stage: publish them with zn publish --capture %s -m \"tracker: new %s <title>\" before zn status %s preparing\n", verdict, s.id, s.id, s.id)
			return nil
		}
		fmt.Fprintf(s.env.Stdout, "idea: verdict %s; written in its stage: publish them with zn publish --capture %s before zn status %s preparing\n", verdict, s.id, s.id)
		return nil
	}
	fmt.Fprintf(s.env.Stdout, "idea: verdict %s; commit these and push them to origin/main before zn status %s preparing\n", verdict, s.id)
	return nil
}

// removeStale removes the files an earlier run wrote above, or beside, the rounds this one wrote.
func (s *stage) removeStale(written map[string]bool, last int) error {
	entries, err := os.ReadDir(s.at(s.item.Dir))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		m := roundRe.FindStringSubmatch(entry.Name())
		path := s.item.Dir + "/" + entry.Name()
		if m == nil || written[path] {
			continue
		}
		if n, _ := strconv.Atoi(m[2]); m[1] == "refute" || n > last {
			if err := os.Remove(s.at(path)); err != nil {
				return err
			}
		}
	}
	return nil
}

// rounds drafts the idea and has it challenged: it stops at the first approval with no findings, and a round whose
// findings were answered files the next one, up to [rounds] idea.
func (s *stage) rounds(rough string, preserved []string, isDefect bool) (result, error) {
	var out result
	author, err := s.spec("idea", "")
	if err != nil {
		return out, err
	}
	// refused before the draft spends a token when this CLI cannot challenge at all
	writer := author.Model
	if s.legacy {
		writer = guardutil.SpecID(author)
	}
	challenger, err := s.spec("idea-challenge", writer)
	if err != nil {
		return out, err
	}
	if challenger.SameAsAuthor {
		fmt.Fprintln(s.env.Stderr, "idea: idea-challenge runs on the model that wrote the text (same-model=yes): another model is preferred and none is free")
	}
	if err := s.preflight(); err != nil {
		return out, err
	}
	var draft *Draft
	var draftWhy string
	drafted := func(text string) bool {
		draft, draftWhy = ParseDraftPreserving(text, preserved)
		return draft != nil
	}
	draftWhy = ""
	current, wrote, err := s.call(author, "idea", "", AuthorPromptFor(rough, preserved, isDefect), "idea", drafted)
	if err != nil {
		if draftWhy != "" && strings.Contains(err.Error(), "the answer was not in the required shape") {
			return out, stateutil.CLIFailf("idea: idea: %s", draftWhy)
		}
		return out, err
	}
	out.draft = *draft
	limit, basis := guardutil.RoundsOf(s.layers).Idea, rough
	if prof, perr := workprofile.FromEnv(s.ctx, s.env.RepoRoot, s.env.Environ); perr != nil {
		return out, perr
	} else if prof != nil {
		limit = prof.ReviewRounds
	}
	var latest *query.RoundInfo
	for range limit {
		step := query.NextRoundStep(latest, limit)
		if step.Kind != "file" {
			break
		}
		var findings []Finding
		// a challenger never challenges its own model's text: the author is whoever wrote what it reads
		challenger, err := s.spec("idea-challenge", wrote)
		if err != nil {
			return out, err
		}
		project := ""
		if tr, terr := store.OpenTracker(s.env.RepoRoot); terr == nil {
			if p, ok := tr.Registry.ProjectOf(s.item.Root); ok {
				project = p.Name
			}
		}
		if _, _, err := s.call(challenger, "idea-challenge", wrote, ChallengePromptFor(current, project), "idea-challenge", func(text string) bool {
			findings, out.verdict = ParseReview(text)
			return out.verdict != ""
		}); err != nil {
			return out, err
		}
		answers := map[string]string{}
		if !query.VerdictApproves(out.verdict) || len(findings) > 0 {
			draftWhy = ""
			current, wrote, err = s.call(author, "idea", "", AnswerPromptFor(basis, findings, preserved, isDefect), "idea", func(text string) bool {
				answers = ParseAnswers(text)
				return drafted(text)
			})
			if err != nil {
				if draftWhy != "" && strings.Contains(err.Error(), "the answer was not in the required shape") {
					return out, stateutil.CLIFailf("idea: idea: %s", draftWhy)
				}
				return out, err
			}
			out.draft, basis = *draft, current
		}
		name := fmt.Sprintf("idea-review-%03d", step.Number)
		review := s.item.Dir + "/" + name + ".md"
		profile, _ := workprofile.RawFromEnv(s.env.Environ)
		basis := ""
		if s.mature {
			basis = s.basisDigest
		}
		out.files = append(out.files, file{review, workprofile.StampReview(ReviewTextWithBasis(findings, out.verdict, step.Number, basis), profile)})
		out.reviews = append(out.reviews, review)
		if len(findings) > 0 {
			refute := fmt.Sprintf("%s/idea-refute-%03d.md", s.item.Dir, step.Number)
			out.files = append(out.files, file{refute, RefuteText(findings, answers, step.Number)})
			out.refutes = append(out.refutes, refute)
		}
		out.open = append(out.open, OpenLines(findings, answers, name)...)
		out.last = step.Number
		latest = &query.RoundInfo{Number: step.Number, File: name + ".md", Verdict: out.verdict, Responded: true,
			Answered: true, Serious: len(findings) > 0, SeriousCount: len(findings)}
	}
	return out, nil
}
