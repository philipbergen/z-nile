package c0436_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func envTop(t *testing.T) string {
	t.Helper()
	top := os.Getenv("C0436_TOP")
	if top == "" {
		t.Fatal("C0436_TOP is not set")
	}
	return top
}

func envBin(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("C0436_ZN_BIN")
	if bin == "" {
		t.Fatal("C0436_ZN_BIN is not set")
	}
	return bin
}

func runZN(t *testing.T, bin, dir string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	var env []string
	realGit := os.Getenv("ZN_REAL_GIT")
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case "ZN_DISPATCH", "ZN_DISPATCH_CLI", "ZN_DISPATCH_DIR", "ZN_DISPATCH_HOME", "ZN_DISPATCHER_PID",
			"ZN_HEADLESS", "ZN_PUBLISH_BROKER", "ZN_PUBLISH_TOKEN", "ZN_AGENT_GH_TOKEN",
			"ZN_STAGE_DIR", "ZN_STAGE_ROOT", "ZN_TOP", "ZN_CWD",
			"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
			"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX",
			"GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_KEY_0", "GIT_CONFIG_KEY_1",
			"GIT_CONFIG_VALUE_0", "GIT_CONFIG_VALUE_1":
			continue
		case "PATH":
			if realGit != "" {
				v = filepath.Dir(realGit) + string(os.PathListSeparator) + v
			}
			env = append(env, "PATH="+v)
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env, "PICKMAN_PUBLISH=0", "ZN_LIVE=off")
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run %s %v: %v", bin, args, err)
		}
	}
	return code, out.String(), errBuf.String()
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=c0436@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=c0436@example.invalid",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
}

// AC1: User-facing dispatch messages name z-idea and z-code while stored step keys z-ticket and z-run stay intact.
func TestC0436AC1_DispatchMessagesAndKeys(t *testing.T) {
	top := envTop(t)
	bin := envBin(t)
	fx := t.TempDir()
	writeFile(t, filepath.Join(fx, "z-nile/projects.toml"), "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(fx, ".trackers/next"), "issue 10 alpha-bravo\nraft 10 charlie-delta\n")
	gitRun(t, fx, "init", "-q", "-b", "main")
	gitRun(t, fx, "add", ".")
	gitRun(t, fx, "commit", "-q", "-m", "seed")

	code, _, stderr := runZN(t, bin, fx, "dispatch", "z-nope", "c0010")
	if code == 0 {
		t.Fatalf("expected non-zero exit for unknown step z-nope, got 0")
	}
	if !strings.Contains(stderr, "unknown step z-nope") {
		t.Fatalf("expected unknown step error, got: %q", stderr)
	}
	for _, want := range []string{"z-idea", "z-design", "z-raft", "z-code", "zz-review"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("unknown step error missing %q: %q", want, stderr)
		}
	}
	for _, old := range []string{"z-ticket", "z-run"} {
		if strings.Contains(stderr, old) {
			t.Errorf("unknown step error still names old key %q: %q", old, stderr)
		}
	}

	// Both typed stage names remain accepted (must not fail as unknown step).
	for _, typed := range []string{"z-code", "z-idea"} {
		_, _, stErr := runZN(t, bin, fx, "dispatch", typed, "c0999", "--dry-run")
		if strings.Contains(stErr, "unknown step") {
			t.Errorf("typed step %q was rejected as unknown step: %q", typed, stErr)
		}
	}

	// Stored step keys stay in steps.go, while user-facing dispatch messages stop printing z-ticket / z-run.
	stepsGo := readFile(t, filepath.Join(top, "z-nile/go/internal/dispatch/steps.go"))
	if !strings.Contains(stepsGo, `"z-ticket"`) || !strings.Contains(stepsGo, `"z-run"`) {
		t.Errorf("expected stored dispatch keys z-ticket and z-run to remain in steps.go")
	}
	for _, rel := range []string{
		"z-nile/go/internal/dispatch/chain.go",
		"z-nile/go/internal/cmd/dispatch/step.go",
		"z-nile/go/internal/cmd/dispatch/exchange.go",
	} {
		src := readFile(t, filepath.Join(top, rel))
		for _, forbidden := range []string{
			"z-run ended but ",
			"z-ticket made ",
			"z-ticket pushed ",
			"whether z-ticket pushed",
			"no z-run row in the dispatcher's state",
		} {
			if strings.Contains(src, forbidden) {
				t.Errorf("%s still emits old user-facing message %q", rel, forbidden)
			}
		}
	}
}

// AC2: Board renames GROUP_LABEL.done to "Landed", keeps "Ready" column label, and surfaces closed/retired items as "closed" outside the Kanban columns.
func TestC0436AC2_BoardLabelsAndClosed(t *testing.T) {
	top := envTop(t)
	bin := envBin(t)
	fx := t.TempDir()

	writeFile(t, filepath.Join(fx, "z-nile/projects.toml"), "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(fx, ".trackers/next"), "issue 10 alpha-bravo\nraft 10 charlie-delta\n")
	fencePath := filepath.Join(top, "z-nile/lib/fence.sh")
	if data, err := os.ReadFile(fencePath); err == nil {
		writeFile(t, filepath.Join(fx, "z-nile/lib/fence.sh"), string(data))
	} else {
		writeFile(t, filepath.Join(fx, "z-nile/lib/fence.sh"), "# stub\n")
	}
	writeFile(t, filepath.Join(fx, "z-nile/templates/board.html"), readFile(t, filepath.Join(top, "z-nile/templates/board.html")))
	markedPath := filepath.Join(top, "z-nile/vendor/marked.umd.js")
	if data, err := os.ReadFile(markedPath); err == nil {
		writeFile(t, filepath.Join(fx, "z-nile/vendor/marked.umd.js"), string(data))
	} else {
		writeFile(t, filepath.Join(fx, "z-nile/vendor/marked.umd.js"), "/* stub */")
	}
	writeFile(t, filepath.Join(fx, ".trackers/z-nile/issues/c0001/c0001.md"),
		"---\nid: c0001\ntype: chore\ntitle: Open item\nslug: open-item\ndesign: draft\nstatus: new-amber-otter-lynx\n---\n\n# c0001\n")
	writeFile(t, filepath.Join(fx, ".trackers/z-nile/issues/c0002/c0002.md"),
		"---\nid: c0002\ntype: chore\ntitle: Dropped idea\nslug: dropped-idea\ndesign: draft\nstatus: closed-amber-otter-lynx\nwont_do: superseded\n---\n\n# c0002\n")
	writeFile(t, filepath.Join(fx, ".trackers/z-nile/rafts/retired/R0002/R0002.md"),
		"---\nid: R0002\ntitle: Folded raft\nslug: folded-raft\nretired: R0001\n---\n\n# R0002\n")

	gitRun(t, fx, "init", "-q", "-b", "main")
	gitRun(t, fx, "add", ".")
	gitRun(t, fx, "commit", "-q", "-m", "seed")

	outHTML := filepath.Join(t.TempDir(), "board.html")
	code, stdout, stderr := runZN(t, bin, fx, "board", "-O", "--out", outHTML)
	if code != 0 {
		t.Fatalf("zn board exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	page := readFile(t, outHTML)

	groupRe := regexp.MustCompile(`GROUP_LABEL\s*=\s*\{[^}]*done\s*:\s*"([^"]+)"`)
	gm := groupRe.FindStringSubmatch(page)
	if gm == nil || gm[1] != "Landed" {
		t.Errorf("expected GROUP_LABEL.done to be \"Landed\", match=%v", gm)
	}
	for k, want := range map[string]string{
		"ticket": "Idea",
		"design": "Design",
		"raft":   "Bundle",
		"ready":  "Ready",
		"run":    "Code",
		"done":   "Landed",
	} {
		colRe := regexp.MustCompile(`COLUMN_LABEL\s*=\s*\{[^}]*` + k + `\s*:\s*"([^"]+)"`)
		cm := colRe.FindStringSubmatch(page)
		if cm == nil || cm[1] != want {
			t.Errorf("expected COLUMN_LABEL.%s to be %q, match=%v", k, want, cm)
		}
	}

	dataRe := regexp.MustCompile(`(?s)<script[^>]*id="board-data"[^>]*>(.*?)</script>`)
	dm := dataRe.FindStringSubmatch(page)
	if dm == nil {
		t.Fatal("missing #board-data JSON script in board.html")
	}
	var model struct {
		Issues []struct {
			ID string `json:"id"`
		} `json:"issues"`
		Closed []struct {
			ID     string `json:"id"`
			Stage  string `json:"stage"`
			Reason string `json:"reason"`
		} `json:"closed"`
	}
	if err := json.Unmarshal([]byte(dm[1]), &model); err != nil {
		t.Fatalf("unmarshal #board-data: %v", err)
	}
	for _, i := range model.Issues {
		if i.ID == "c0002" {
			t.Errorf("closed issue c0002 must stay out of model.issues")
		}
	}
	gotClosed := map[string]struct{ stage, reason string }{}
	for _, c := range model.Closed {
		gotClosed[c.ID] = struct{ stage, reason string }{c.Stage, c.Reason}
	}
	if c, ok := gotClosed["c0002"]; !ok || c.stage != "closed" || c.reason != "closed" {
		t.Errorf("expected c0002 in model.closed with stage=closed reason=closed, got %+v", gotClosed["c0002"])
	}
	if r, ok := gotClosed["R0002"]; !ok || r.stage != "closed" || r.reason != "retired" {
		t.Errorf("expected R0002 in model.closed with stage=closed reason=retired, got %+v", gotClosed["R0002"])
	}
	if !strings.Contains(page, "model.closed") {
		t.Errorf("board.html template does not render model.closed")
	}
}

// AC3: README.html matches Q1 Option C (stored statuses unchanged) and zz-rules states the canonical seven-stage + closed mapping table.
func TestC0436AC3_DocsAndStageTable(t *testing.T) {
	top := envTop(t)

	readmeHTML := readFile(t, filepath.Join(top, "z-nile/README.html"))
	for _, stale := range []string{
		`<div class="mono">reviewing</div>`,
		`<div class="mono">approval → complete</div>`,
		"Ticket c0436 brings in the new statuses",
	} {
		if strings.Contains(readmeHTML, stale) {
			t.Errorf("README.html still contains superseded stored-status claim %q", stale)
		}
	}
	if !strings.Contains(readmeHTML, "active") || !strings.Contains(readmeHTML, "done") {
		t.Errorf("README.html Status row should show stored active and done values")
	}

	zzRules := readFile(t, filepath.Join(top, "z-nile/skills/zz-rules/SKILL.md"))
	for _, anchor := range []string{
		"## The seven stages",
		"| idea |",
		"| design |",
		"| bundle |",
		"| code |",
		"| review |",
		"| approval |",
		"| landed |",
		"closed-…",
		"rafts/retired/",
	} {
		if !strings.Contains(zzRules, anchor) {
			t.Errorf("zz-rules/SKILL.md missing canonical stage-table anchor %q", anchor)
		}
	}
}
