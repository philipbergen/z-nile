package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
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

// ParsePostSteps decodes an update_steps hook JSON payload into PostStepsInput, returning ok false on invalid or empty input.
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
			s = s[:480]
			break
		}
		s = s[:len(s)-size]
	}
	return s
}

func isASCIIAlnum(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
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

// BuildZnliveArgs builds the `znlive progress` argument vector for a parsed PostStepsInput.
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

func runPostSteps(ctx context.Context, env guardutil.Env, _ []string) int {
	defer writeString(env.Stdout, "{}\n")

	if cli.EnvLookup(env.Environ, "ZN_LIVE") == "off" ||
		cli.EnvLookup(env.Environ, "ZN_DISPATCH") != "" ||
		cli.EnvLookup(env.Environ, "PICKMAN_FENCE_SPECS") != "" ||
		cli.EnvLookup(env.Environ, "PICKMAN_TEST_FENCE") != "" ||
		cli.EnvLookup(env.Environ, "ZN_BOUNDED_DEADLINE") != "" {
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
	_, common, found := host.LocalGitPlacesWithEnv(startDir, env.Environ)
	if !found {
		return 0
	}
	mainDir := filepath.Dir(common)

	znlive := cli.EnvLookup(env.Environ, "ZN_LIVE_BIN")
	if znlive == "" {
		znlive = filepath.Join(mainDir, ".cache", "bin", "znlive")
	}
	st, err := os.Stat(znlive)
	if err != nil || st.IsDir() || st.Mode()&0o111 == 0 {
		return 0
	}

	runCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, znlive, BuildZnliveArgs(in)...)
	cmd.Dir = mainDir
	cmd.Env = setEnvKey(env.Environ, "ZN_LIVE_CALL_BUDGET", "0.5")
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	_ = cmd.Run()
	return 0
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
