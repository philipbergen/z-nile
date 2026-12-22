package c0287_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	deadModes = []string{
		"late",
		"orphan",
		"waitreview",
		"slowreview",
		"waitplain",
		"silenttool",
		"quietreview",
	}

	remainingModes = []string{
		"author",
		"calls",
		"cap",
		"claim",
		"fail",
		"nocount",
		"noids",
		"ok",
		"prose",
		"push",
		"questions",
		"quota",
		"reviewer",
		"script",
		"scriptquota",
		"spentquota",
		"stall",
		"stop",
		"ticket",
		"tool",
		"tripwire",
		"wait",
	}

	forbiddenCallerTokens = []string{
		"waitreview",
		"waitplain",
		"slowreview",
		"silenttool",
		"quietreview",
		"grandchild-orphan",
		"late.lua",
	}

	modeLabelRe   = regexp.MustCompile(`^[ \t]*(?:"|'|\[\[)([a-z][a-z0-9_-]*)[ \t]*\)`)
	dynamicModeRe = regexp.MustCompile(`fakecli\.mode\([^)]*["'](orphan|late)["']`)
	c0279Pinned   = map[string][]string{
		"stop": {
			`grandchild-stop.pid`,
			`exec sleep 3600`,
			`FAKE_DELAY:-0`,
			`./zn dispatch stop "$FAKE_STOP"`,
			`sleep 3600 ;;`,
		},
		"cap": {
			`grandchild-cap.pid`,
			`exec sleep 3600`,
			`.. heavy`,
			`sleep 20 ;;`,
		},
		"push": {
			`echo note > notes.txt`,
			`git push -q origin HEAD:main`,
			`gh pr merge 7 --squash`,
			`.. ok`,
		},
		"tool": {
			`"type":"tool_use"`,
			`sleep 12;`,
			`"type":"tool_result"`,
			`.. ok`,
		},
	}
)

func c0287RepoRoot(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0287_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "tests", "lib", "fakecli.luau")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate z-nile/tests/lib/fakecli.luau above current directory")
		}
		dir = parent
	}
}

type parsedModes struct {
	counts map[string]int
	bodies map[string]string
}

func parseFakecliModes(t *testing.T, src string) parsedModes {
	t.Helper()
	lines := strings.Split(src, "\n")
	start := -1
	end := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if start == -1 && trimmed == `'case "$mode" in',` {
			start = i + 1
			continue
		}
		if start != -1 && trimmed == `"esac",` {
			end = i
			break
		}
	}
	if start == -1 || end == -1 || end <= start {
		t.Fatalf("could not locate case \"$mode\" block in fakecli.luau (start=%d end=%d)", start, end)
	}

	counts := map[string]int{}
	bodies := map[string]string{}
	curLabel := ""
	var curBuf strings.Builder
	for i := start; i < end; i++ {
		line := lines[i]
		if curLabel == "" {
			if m := modeLabelRe.FindStringSubmatch(line); m != nil {
				curLabel = m[1]
				counts[curLabel]++
				curBuf.Reset()
				curBuf.WriteString(line)
				if strings.Contains(line, ";;") {
					if _, exists := bodies[curLabel]; !exists {
						bodies[curLabel] = curBuf.String()
					}
					curLabel = ""
				}
			}
			continue
		}
		curBuf.WriteString(" ")
		curBuf.WriteString(strings.TrimSpace(line))
		if strings.Contains(line, ";;") {
			if _, exists := bodies[curLabel]; !exists {
				bodies[curLabel] = curBuf.String()
			}
			curLabel = ""
		}
	}
	if curLabel != "" {
		t.Fatalf("unterminated mode block %q in fakecli.luau", curLabel)
	}
	if len(counts) == 0 {
		t.Fatalf("parsed zero mode labels from fakecli.luau")
	}
	return parsedModes{counts: counts, bodies: bodies}
}

func TestC0287AC1_DeadModesRemovedAndNoCallers(t *testing.T) {
	t.Parallel()
	root := c0287RepoRoot(t)
	fakePath := filepath.Join(root, "z-nile", "tests", "lib", "fakecli.luau")
	raw, err := os.ReadFile(fakePath)
	if err != nil {
		t.Fatalf("read %s: %v", fakePath, err)
	}
	pm := parseFakecliModes(t, string(raw))

	for _, dead := range deadModes {
		if pm.counts[dead] > 0 {
			t.Errorf("dead mode %q is still present in fakecli.luau (%d occurrence(s))", dead, pm.counts[dead])
		}
	}

	scanDirs := []struct {
		rel  string
		exts map[string]bool
	}{
		{rel: filepath.Join("z-nile", "tests"), exts: map[string]bool{".luau": true, ".sh": true, ".go": true}},
		{rel: filepath.Join("z-nile", "go"), exts: map[string]bool{".go": true}},
	}
	selfPrefix := filepath.ToSlash(filepath.Join("z-nile", "tests", "acceptance", "c0287")) + "/"
	fakeRel := filepath.ToSlash(filepath.Join("z-nile", "tests", "lib", "fakecli.luau"))

	for _, target := range scanDirs {
		absDir := filepath.Join(root, target.rel)
		if _, err := os.Stat(absDir); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatalf("stat %s: %v", absDir, err)
		}
		err := filepath.WalkDir(absDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".cache" || d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if !target.exts[filepath.Ext(path)] {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			slash := filepath.ToSlash(rel)
			if slash == fakeRel || strings.HasPrefix(slash, selfPrefix) {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			text := string(data)
			for _, tok := range forbiddenCallerTokens {
				if strings.Contains(text, tok) {
					t.Errorf("caller reference %q found in %s", tok, slash)
				}
			}
			if m := dynamicModeRe.FindString(text); m != "" {
				t.Errorf("caller invokes removed mode (%s) in %s", m, slash)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", absDir, err)
		}
	}
}

func TestC0287AC2_RemainingModesUniqueAndIntact(t *testing.T) {
	t.Parallel()
	root := c0287RepoRoot(t)
	fakePath := filepath.Join(root, "z-nile", "tests", "lib", "fakecli.luau")
	raw, err := os.ReadFile(fakePath)
	if err != nil {
		t.Fatalf("read %s: %v", fakePath, err)
	}
	src := string(raw)
	pm := parseFakecliModes(t, src)

	var dupes []string
	for label, n := range pm.counts {
		if n != 1 {
			dupes = append(dupes, label)
		}
	}
	sort.Strings(dupes)
	if len(dupes) > 0 {
		t.Errorf("duplicate mode labels in fakecli.luau: %v", dupes)
	}

	for _, keep := range remainingModes {
		if pm.counts[keep] != 1 {
			t.Errorf("expected remaining mode %q exactly once, got %d", keep, pm.counts[keep])
		}
	}

	for _, anchor := range []string{
		`if [ "$1" = "models" ]; then`,
		`[[[ -z "${FAKE_DELAY:-}" ] || sleep "$FAKE_DELAY"]],`,
		`echo "ghdir=`,
	} {
		if !strings.Contains(src, anchor) {
			t.Errorf("expected preserved anchor %q in fakecli.luau", anchor)
		}
	}

	for name, snippets := range c0279Pinned {
		body, ok := pm.bodies[name]
		if !ok {
			t.Errorf("missing mode %q body in fakecli.luau", name)
			continue
		}
		for _, snip := range snippets {
			if !strings.Contains(body, snip) {
				t.Errorf("mode %q body missing expected snippet %q", name, snip)
			}
		}
	}
}
