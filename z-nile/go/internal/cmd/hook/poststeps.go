package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/host"
)

// PostStepsInput holds the parsed Antigravity update_steps hook payload and derived progress fields.
type PostStepsInput struct {
	ConvID    string
	Cwd       string
	LastDone  string
	Now       string
	Next      string
	Status    string
	Unit      string
	DoneCount int
	Total     int
}

var (
	postStepsConvRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@:/-]{0,127}$`)
	ctrlRunRe       = regexp.MustCompile(`[\x00-\x1f\x7f]+`)
)

// ParsePostSteps decodes an update_steps hook JSON payload into PostStepsInput.
func ParsePostSteps(raw []byte) (PostStepsInput, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return PostStepsInput{}, false
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil || payload == nil {
		return PostStepsInput{}, false
	}
	conv, _ := payload["conversationId"].(string)
	if !postStepsConvRe.MatchString(conv) || strings.Contains(conv, "..") {
		return PostStepsInput{}, false
	}
	var args map[string]any
	if tc, ok := payload["toolCall"].(map[string]any); ok {
		if a, ok := tc["args"].(map[string]any); ok {
			args = a
		}
	}
	if args == nil {
		if ti, ok := payload["tool_input"].(map[string]any); ok {
			args = ti
		}
	}
	var steps []any
	if args != nil {
		if s, ok := args["steps"].([]any); ok {
			steps = s
		}
	}

	var (
		doneCount int
		total     int
		lastDone  string
		nextStep  string
		failed    string
		unit      string
		blocked   bool
		nowList   []string
	)
	for _, rawStep := range steps {
		step, ok := rawStep.(map[string]any)
		if !ok {
			continue
		}
		titleRaw, _ := step["title"].(string)
		title := cleanStepText(titleRaw)
		state, _ := step["status"].(string)
		total++
		if state == "done" || state == "skipped" {
			doneCount++
		}
		if state == "done" {
			lastDone = title
		}
		if state == "in_progress" {
			nowList = append(nowList, title)
		}
		if state == "failed" {
			blocked = true
			failed = title
		}
		if state == "pending" && nextStep == "" {
			nextStep = title
		}
		if unit == "" {
			unit = extractUnitID(title)
		}
	}
	if total == 0 {
		return PostStepsInput{}, false
	}

	status := "waiting"
	switch {
	case blocked:
		status = "blocked"
	case len(nowList) > 0:
		status = "working"
	case doneCount == total:
		status = "done"
	}
	nowText := cleanStepText(strings.Join(nowList, ", "))
	if blocked {
		nowText = cleanStepText(failed)
	}
	cwd, _ := payload["cwd"].(string)
	return PostStepsInput{
		ConvID:    conv,
		Cwd:       stripCRLF(cwd),
		LastDone:  lastDone,
		Now:       nowText,
		Next:      nextStep,
		Status:    status,
		Unit:      unit,
		DoneCount: doneCount,
		Total:     total,
	}, true
}

func cleanStepText(s string) string {
	s = ctrlRunRe.ReplaceAllString(s, " ")
	for len(s) > 480 {
		_, size := utf8.DecodeLastRuneInString(s)
		if size <= 0 {
			break
		}
		s = s[:len(s)-size]
	}
	return s
}

func isASCIIAlnum(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

func extractUnitID(s string) string {
	for i := 0; i+5 <= len(s); i++ {
		c := s[i]
		if c != 'f' && c != 'd' && c != 'c' && c != 'R' {
			continue
		}
		if i > 0 && isASCIIAlnum(s[i-1]) {
			continue
		}
		if i+5 < len(s) && isASCIIAlnum(s[i+5]) {
			continue
		}
		digits := true
		for j := 1; j <= 4; j++ {
			if s[i+j] < '0' || s[i+j] > '9' {
				digits = false
				break
			}
		}
		if digits {
			return s[i : i+5]
		}
	}
	return ""
}

// BuildZnliveArgs builds the command-line arguments passed to `znlive` for a parsed PostStepsInput.
func BuildZnliveArgs(in PostStepsInput) []string {
	args := []string{
		"progress",
		"--session", in.ConvID,
		"--status", in.Status,
		"--done-count", strconv.Itoa(in.DoneCount),
		"--total", strconv.Itoa(in.Total),
	}
	if in.Unit != "" {
		args = append(args, "--unit", in.Unit)
	}
	if in.LastDone != "" {
		args = append(args, "--done", in.LastDone)
	}
	if in.Now != "" {
		args = append(args, "--now", in.Now)
	}
	if in.Next != "" {
		args = append(args, "--next", in.Next)
	}
	return args
}

func runPostSteps(ctx context.Context, env guardutil.Env, _ []string, d Deps) int {
	defer writeString(env.Stdout, "{}\n")

	if cli.EnvLookup(env.Environ, "ZN_LIVE") == "off" ||
		cli.EnvLookup(env.Environ, "ZN_DISPATCH") != "" ||
		cli.EnvLookup(env.Environ, "PICKMAN_FENCE_SPECS") != "" ||
		cli.EnvLookup(env.Environ, "PICKMAN_TEST_FENCE") != "" ||
		cli.EnvLookup(env.Environ, "ZN_BOUNDED_DEADLINE") != "" {
		drainPipeStdin(env.Stdin)
		return 0
	}

	raw, ok := readHookStdin(env.Stdin)
	if !ok || len(raw) == 0 {
		return 0
	}
	in, ok := ParsePostSteps(raw)
	if !ok {
		return 0
	}

	startDir := in.Cwd
	if startDir == "" {
		startDir = env.RelCwd
	}
	if startDir == "" {
		if wd, err := os.Getwd(); err == nil {
			startDir = wd
		}
	}
	if startDir == "" {
		return 0
	}

	mainDir := ""
	switch foundTop, foundCommon, place := host.LocalGitPlaces(startDir, env.Environ); place {
	case host.PlaceFound:
		if filepath.Base(foundCommon) == ".git" {
			mainDir = filepath.Dir(foundCommon)
		} else if foundTop != "" && isDirectSeparateGitDir(foundTop, foundCommon) {
			mainDir = foundTop
		} else {
			return 0
		}
	case host.PlaceNone:
		return 0
	default:
		if d.Git == nil {
			return 0
		}
		out, err := d.Git(ctx, startDir, env.Environ, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir")
		if err != nil || out == "" {
			return 0
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 3 {
			return 0
		}
		top := filepath.Clean(strings.TrimSpace(lines[0]))
		gitDir := filepath.Clean(strings.TrimSpace(lines[1]))
		common := filepath.Clean(strings.TrimSpace(lines[2]))
		if common == "" {
			return 0
		}
		if filepath.Base(common) == ".git" {
			mainDir = filepath.Dir(common)
		} else if top != "" && sameResolvedPath(gitDir, common) {
			mainDir = top
		} else {
			return 0
		}
	}

	znlive := cli.EnvLookup(env.Environ, "ZN_LIVE_BIN")
	if znlive == "" {
		znlive = filepath.Join(mainDir, ".cache", "bin", "znlive")
	}
	st, err := os.Stat(znlive)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
		return 0
	}
	if d.Live == nil {
		return 0
	}
	_ = d.Live(ctx, znlive, mainDir, setEnvKey(env.Environ, "ZN_LIVE_CALL_BUDGET", "0.5"), BuildZnliveArgs(in))
	return 0
}

func isDirectSeparateGitDir(top, common string) bool {
	dotGit := filepath.Join(top, ".git")
	st, err := os.Lstat(dotGit)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	if _, err := os.Lstat(filepath.Join(common, "commondir")); err == nil {
		return false
	}
	raw, err := os.ReadFile(dotGit)
	if err != nil {
		return false
	}
	line := strings.TrimSpace(string(raw))
	target, ok := strings.CutPrefix(line, "gitdir:")
	if !ok {
		return false
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(top, target)
	}
	return sameResolvedPath(target, common)
}

func sameResolvedPath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	ra, errA := filepath.EvalSymlinks(ca)
	rb, errB := filepath.EvalSymlinks(cb)
	return errA == nil && errB == nil && ra == rb
}

func setEnvKey(environ []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(environ)+1)
	replaced := false
	for _, kv := range environ {
		if strings.HasPrefix(kv, prefix) {
			if !replaced {
				out = append(out, prefix+val)
				replaced = true
			}
			continue
		}
		out = append(out, kv)
	}
	if !replaced {
		out = append(out, prefix+val)
	}
	return out
}
