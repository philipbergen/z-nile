package model

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/store"
)

const maxDispatchFileBytes int64 = 1 << 20

var issueReviewPathRe = regexp.MustCompile(`(?:^|/)issues/(?:active/)?([fdc][0-9]{4})/(review-[0-9]{3})\.md$`)

// GuardExtra carries optional commit/review context for the lifecycle model guard.
type GuardExtra struct {
	Review string
	Issue  string
	Flag   string
	Raft   string
	Phase  string
}

// GuardFacts holds the resolved environment, transcript, and model facts judged by CheckGuard.
type GuardFacts struct {
	Command     string
	ID          string
	Raft        string
	CLI         string
	Clash       string
	Dispatched  bool
	Session     string
	SessionWhy  string
	Expected    string
	ExpectedWhy string
	Also        string
	Phase       string
	Review      string
	ReviewIssue string
	Recorded    string
	Flag        string
	HandOff     string
	Blocked     string
	Worktree    string
}

var (
	guardActivities = map[string]string{
		"status-preparing":      "design",
		"status-prepared":       "design",
		"status-raft-preparing": "raft",
		"status-raft-prepared":  "raft",
		"commit-build":          "code",
		"commit-deliver":        "code",
		"commit-final-review":   "final-review",
		"commit-code-review":    "final-answer",
		"finish":                "code",
	}
	guardLabels = map[string]string{
		"status-preparing":      "status preparing",
		"status-prepared":       "status prepared",
		"status-raft-preparing": "status preparing",
		"status-raft-prepared":  "status prepared",
		"commit-build":          "commit",
		"commit-deliver":        "commit",
		"commit-final-review":   "commit",
		"commit-code-review":    "commit",
		"finish":                "finish",
	}
)

// CheckGuard evaluates the pure lifecycle model guard rules (modelguard.luau), returning "" when allowed or a refusal.
func CheckGuard(f GuardFacts) string {
	if f.Dispatched {
		return ""
	}
	label := guardLabels[f.Command]
	if label == "" {
		label = f.Command
	}
	if f.CLI == "" {
		if f.Clash != "" {
			return fmt.Sprintf("%s: %s", label, f.Clash)
		}
		return ""
	}
	if f.CLI != "agy" && f.CLI != "agent" && f.CLI != "grok" {
		return ""
	}
	who := f.CLI
	activity, ok := guardActivities[f.Command]
	if !ok {
		return fmt.Sprintf("%s is not a guarded command", f.Command)
	}
	isReview := f.Command == "commit-final-review"
	if isReview && f.Phase != "code-review" {
		revName := f.Review
		if revName == "" {
			revName = "final-review-NNN"
		}
		line, noun := reviewDispatchLine(f, who)
		if f.Recorded == "" {
			return fmt.Sprintf("%s: %s (%s.md) is committed with --phase code-review, and no dispatched review recorded it: remove the file, then run %s, and commit the review with the line it prints", label, noun, revName, line)
		}
		return fmt.Sprintf("%s: %s (%s.md) is committed with --phase code-review --model %s, the model the dispatcher recorded for it", label, noun, revName, f.Recorded)
	}
	if f.Expected == "" {
		why := f.ExpectedWhy
		if why == "" {
			why = fmt.Sprintf("%s cannot deliver %s", who, activity)
		}
		return fmt.Sprintf("%s: %s", label, why)
	}
	if f.Session == "" {
		why := f.SessionWhy
		if why == "" {
			why = fmt.Sprintf("this %s session's model cannot be read", who)
		}
		return fmt.Sprintf("%s: %s; the command records %s for %s, which runs on %s", label, why, activity, f.ID, f.Expected)
	}
	if f.Session == f.Expected || (f.Also != "" && f.Session == f.Also) {
		return ""
	}
	if isReview && f.Recorded != "" && f.Flag == f.Recorded {
		return ""
	}
	line, _ := dispatchLine(activity, f.ID, f.Raft, who)
	if isReview {
		line, _ = reviewDispatchLine(f, who)
	}
	needs := f.Expected
	if f.Also != "" && f.Also != f.Expected {
		needs = fmt.Sprintf("%s (the layer's) or %s (the raft's)", f.Expected, f.Also)
	}
	head := fmt.Sprintf("%s: this %s session runs %s, and %s for %s runs on %s", label, who, f.Session, activity, f.ID, needs)
	switch f.Command {
	case "status-preparing", "status-raft-preparing":
		return fmt.Sprintf("%s: nothing is claimed; run %s, which claims it and does the %s on %s", head, line, activity, f.Expected)
	case "status-prepared", "status-raft-prepared":
		if f.Blocked != "" {
			return fmt.Sprintf("%s: %s", head, f.Blocked)
		}
		target := Target(activity, f.ID, f.Raft)
		wt := f.Worktree
		if wt == "" {
			wt = "its worktree"
		}
		return fmt.Sprintf("%s: %srun %s: the step works in %s and starts from what it holds; if another worker claims %s in between, the step stops at its claim and the work stays on that branch", head, f.HandOff, line, wt, target)
	}
	if isReview {
		if f.Recorded != "" {
			return fmt.Sprintf("%s: the dispatcher recorded %s on %s: commit it with --model %s", head, f.Review, f.Recorded, f.Recorded)
		}
		return fmt.Sprintf("%s: no dispatched review recorded %s: remove the file, then run %s, and commit the review with the line it prints", head, f.Review, line)
	}
	return fmt.Sprintf("%s: nothing is committed; run %s: the step works in this same worktree and starts from the changes there", head, line)
}

func reviewDispatchLine(f GuardFacts, who string) (line, noun string) {
	if f.ReviewIssue != "" {
		return fmt.Sprintf("zn dispatch zz-review %s --mode code --cli %s", f.ReviewIssue, who), "a code review's file"
	}
	line, _ = dispatchLine("final-review", f.ID, f.Raft, who)
	return line, "a final review's file"
}

func recordedModelInBuffer(lines []BufferLine, id, stem string) string {
	found := ""
	for _, l := range lines {
		named := l.Subject == stem || strings.HasPrefix(l.Subject, stem+" ")
		if l.Kind == "row" && l.Phase == "code-review" && l.ID == id && named {
			found = l.Model
		}
	}
	return found
}

func recordedModelInDispatch(stateJSON, filedLog, issue, stem string) string {
	var st struct {
		ID         string `json:"id"`
		Step       string `json:"step"`
		ReviewMode string `json:"reviewMode"`
		Outcome    string `json:"outcome"`
		Model      string `json:"model"`
	}
	if err := json.Unmarshal([]byte(stateJSON), &st); err != nil {
		return ""
	}
	if st.ID != issue || st.Step != "zz-review" || st.ReviewMode != "code" || st.Outcome != "ok" || st.Model == "" {
		return ""
	}
	const prefix = "dispatch: the review is "
	last := ""
	for _, line := range strings.Split(filedLog, "\n") {
		trimmed := strings.TrimLeft(strings.TrimSuffix(line, "\r"), " \t")
		if strings.HasPrefix(trimmed, prefix) {
			last = strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
		}
	}
	if last == "" {
		return ""
	}
	m := issueReviewPathRe.FindStringSubmatch(filepath.ToSlash(last))
	if m == nil || m[1] != issue || m[2] != stem {
		return ""
	}
	return st.Model
}

func isNonSymlinkDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink == 0 && info.IsDir()
}

func readRegularCapped(path string, maxBytes int64) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", path, maxBytes)
	}
	return data, nil
}

func recordedIssueReviewModel(ctx context.Context, env guardutil.Env, bufPath, issue, stem string) string {
	if raw, rerr := os.ReadFile(bufPath); rerr == nil {
		if m := recordedModelInBuffer(parseBufferLines(string(raw)), issue, stem); m != "" {
			return m
		}
	}
	mainDir, err := cli.MainRoot(ctx, env.RepoRoot, env.Environ)
	if err != nil {
		return ""
	}
	dispatchHome := spendutil.DispatchHomeAt(mainDir)
	dispatchDir := filepath.Join(dispatchHome, issue)
	if !isNonSymlinkDir(filepath.Dir(dispatchHome)) || !isNonSymlinkDir(dispatchHome) || !isNonSymlinkDir(dispatchDir) {
		return ""
	}
	stateRaw, err := readRegularCapped(filepath.Join(dispatchDir, "state.json"), maxDispatchFileBytes)
	if err != nil {
		return ""
	}
	filedRaw, err := readRegularCapped(filepath.Join(dispatchDir, "filed.log"), maxDispatchFileBytes)
	if err != nil {
		return ""
	}
	return recordedModelInDispatch(string(stateRaw), string(filedRaw), issue, stem)
}

func handOffFirstWithName(ctx context.Context, dir string, env []string, tracker *store.Tracker, activity string, item *store.Item, raft string) (first, blocked, name string, err error) {
	step, ok := guardutil.DispatchSteps[guardutil.WriterOf(activity)]
	giveBack := GiveBack(activity, item.ID, raft)
	if !ok || giveBack == "" {
		return "", "", "", nil
	}
	targetID := Target(activity, item.ID, raft)
	target, err := tracker.Get(targetID)
	if err != nil {
		return "", "", "", err
	}
	name = "raft-" + strings.ToLower(targetID)
	if step.Step == "z-design" {
		name = "prep-" + target.Slug
	}
	first, blocked, err = handOffFirst(ctx, dir, env, tracker, activity, item, raft)
	return first, blocked, name, err
}

// Guard runs the lifecycle model guard for command on id (returning "" when allowed, or a refusal message).
func Guard(ctx context.Context, env guardutil.Env, command, id string, extra *GuardExtra) (string, error) {
	env = env.Normalized()
	envMap := guardutil.EnvMap(env.Environ)
	if envMap["ZN_DISPATCH"] != "" {
		return "", nil
	}
	cliName, clash := guardutil.CLIOf("", envMap)
	agyClash := ""
	if cliName == "" && clash != "" && (envMap["ANTIGRAVITY_CONVERSATION_ID"] != "" || envMap["GROK_SESSION_ID"] != "") {
		agyClash = clash
	}
	watched := cliName == "agy" || cliName == "agent" || cliName == "grok"
	if !watched && agyClash == "" {
		return "", nil
	}
	facts := GuardFacts{
		Command:    command,
		ID:         id,
		CLI:        cliName,
		Clash:      agyClash,
		Dispatched: false,
	}
	if watched {
		activity, ok := guardActivities[command]
		if !ok {
			return fmt.Sprintf("%s: the model guard cannot judge this %s session: %s is not a guarded command", command, cliName, command), nil
		}
		guardFail := func(err error) (string, error) {
			return fmt.Sprintf("%s: the model guard cannot judge this %s session: %s", command, cliName, err.Error()), nil
		}
		if _, _, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, "rev-parse", "--verify", "-q", "origin/main"); err != nil || code != 0 {
			return guardFail(fmt.Errorf("cannot read .models.toml from origin/main: fetch, or check the remote"))
		}
		tracker, err := store.OpenTracker(env.RepoRoot)
		if err != nil {
			return guardFail(err)
		}
		item, err := tracker.Get(id)
		if err != nil {
			return guardFail(err)
		}
		layers, err := layersAtOrigin(ctx, env.RepoRoot, env.Environ, item.Dir)
		if err != nil {
			return guardFail(err)
		}
		consent, err := consentAtOrigin(ctx, env.RepoRoot, env.Environ)
		if err != nil {
			return guardFail(err)
		}
		if extra != nil && extra.Raft != "" {
			facts.Raft = extra.Raft
		} else {
			facts.Raft = raftOf(env.RepoRoot, item)
		}
		session, sessionWhy, err := SessionModel(envMap, layers, cliName)
		if err != nil {
			return guardFail(err)
		}
		if session == "" && sessionWhy == "" {
			switch cliName {
			case "agent":
				session, sessionWhy = guardutil.AgentModel(envMap)
			case "grok":
				session, sessionWhy = guardutil.GrokModel(envMap)
			default:
				session, sessionWhy = guardutil.AgyModel(envMap)
			}
		}
		facts.Session = session
		facts.SessionWhy = sessionWhy

		level, err := query.ItemRiskLevel(env.RepoRoot, tracker, item)
		if err != nil {
			return guardFail(err)
		}
		turn, err := query.TurnFor(env.RepoRoot, tracker, item, activity)
		if err != nil {
			return guardFail(err)
		}
		authors, _ := authorsOf(env.RepoRoot, tracker, item, activity)
		spec, why, err := guardutil.ResolveReviewWithConsent(layers, cliName, activity, level, authors, "", turn, consent)
		if err != nil {
			return guardFail(err)
		}
		if spec != nil {
			facts.Expected = spec.Model
		}
		facts.ExpectedWhy = why
		if extra != nil {
			facts.Phase = extra.Phase
			facts.Review = extra.Review
			facts.ReviewIssue = extra.Issue
			facts.Flag = extra.Flag
		}
		if command == "status-prepared" || command == "status-raft-prepared" {
			first, blocked, wtName, herr := handOffFirstWithName(ctx, env.RepoRoot, env.Environ, tracker, activity, item, facts.Raft)
			if herr != nil {
				return guardFail(herr)
			}
			facts.HandOff = first
			facts.Blocked = blocked
			facts.Worktree = wtName
		}
		if facts.Raft != "" && facts.Raft != id && item.Kind == store.KindIssue && command != "commit-final-review" {
			raftItem, rerr := tracker.Get(facts.Raft)
			if rerr != nil {
				return guardFail(rerr)
			}
			raftLevel, lerr := query.ItemRiskLevel(env.RepoRoot, tracker, raftItem)
			if lerr != nil {
				return guardFail(lerr)
			}
			raftAuthors, _ := authorsOf(env.RepoRoot, tracker, raftItem, activity)
			raftTurn, terr := query.TurnFor(env.RepoRoot, tracker, raftItem, activity)
			if terr != nil {
				return guardFail(terr)
			}
			raftSpec, _, serr := guardutil.ResolveReviewWithConsent(layers, cliName, activity, raftLevel, raftAuthors, "", raftTurn, consent)
			if serr != nil {
				return guardFail(serr)
			}
			if raftSpec != nil {
				facts.Also = raftSpec.Model
			}
		}
		if extra != nil && extra.Review != "" && (facts.Raft != "" || extra.Issue != "") {
			bufPath := filepath.Join(env.RepoRoot, ".cache", "measure.tsv")
			if extra.Issue != "" {
				facts.Recorded = recordedIssueReviewModel(ctx, env, bufPath, extra.Issue, extra.Review)
			} else if raw, rerr := os.ReadFile(bufPath); rerr == nil {
				facts.Recorded = recordedModelInBuffer(parseBufferLines(string(raw)), facts.Raft, extra.Review)
			}
		}
	}
	return CheckGuard(facts), nil
}
