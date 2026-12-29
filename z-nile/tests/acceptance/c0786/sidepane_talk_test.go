package c0786

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("C0786_REPO_ROOT"); r != "" {
		return r
	}
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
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

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copyDir %s -> %s: %v", src, dst, err)
	}
}

func stripMockBlock(html, slotID string) string {
	re := regexp.MustCompile(`(?s)<script\s+data-mock="` + regexp.QuoteMeta(slotID) + `">.*?</script>\s*`)
	return re.ReplaceAllString(html, "")
}

func makeAppCopy(t *testing.T, root string, mutate func(idx, live string) (string, string)) string {
	t.Helper()
	dst := t.TempDir()
	copyDir(t, filepath.Join(root, "z-nile", "app"), dst)
	idxPath := filepath.Join(dst, "index.html")
	livePath := filepath.Join(dst, "live.js")
	idx, live := mutate(readFile(t, idxPath), readFile(t, livePath))
	writeFile(t, idxPath, idx)
	writeFile(t, livePath, live)
	return dst
}

func replaceSidepaneSlot(t *testing.T, live, slotID, innerHTML string) string {
	t.Helper()
	needle := fmt.Sprintf(`<div data-slot="%s"></div>`, slotID)
	repl := fmt.Sprintf(`<div data-slot="%s">%s</div>`, slotID, innerHTML)
	if !strings.Contains(live, needle) {
		t.Fatalf("missing slot needle %s in live.js", needle)
	}
	return strings.Replace(live, needle, repl, 1)
}

func runAC8(root, appDir string) (int, string) {
	specPath := filepath.Join(root, "z-nile", "tests", "acceptance", "f0630", "godview.test.mjs")
	cmd := exec.Command("node", "--test", "--test-reporter=tap", "--test-name-pattern", "^AC8:", specPath)
	cmd.Dir = filepath.Join(root, "z-nile")
	env := make([]string, 0, len(os.Environ())+2)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "NODE_TEST_CONTEXT=") || strings.HasPrefix(kv, "ZN_APP_DIR=") || strings.HasPrefix(kv, "ZN_ROOT=") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env, "ZN_APP_DIR="+appDir, "ZN_ROOT="+root)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), buf.String()
		}
		return 1, buf.String() + "\n" + err.Error()
	}
	return 0, buf.String()
}

func TestAC1_SidepaneTalkMockOrLive(t *testing.T) {
	root := repoRoot(t)

	t.Run("live non-empty slot with no mock marker passes", func(t *testing.T) {
		app := makeAppCopy(t, root, func(idx, live string) (string, string) {
			idx = stripMockBlock(idx, "plan.sidepane-talk")
			live = replaceSidepaneSlot(t, live, "plan.sidepane-talk", `<div class="talk-bar"><code>zn talk f0020</code></div>`)
			return idx, live
		})
		code, out := runAC8(root, app)
		if code != 0 || !strings.Contains(out, "ok 1 - AC8:") {
			t.Fatalf("expected AC8 to pass with live plan.sidepane-talk slot (exit %d):\n%s", code, out)
		}
	})

	t.Run("empty or whitespace live slot fails", func(t *testing.T) {
		for _, empty := range []string{"", "   "} {
			app := makeAppCopy(t, root, func(idx, live string) (string, string) {
				idx = stripMockBlock(idx, "plan.sidepane-talk")
				live = replaceSidepaneSlot(t, live, "plan.sidepane-talk", empty)
				return idx, live
			})
			code, out := runAC8(root, app)
			if code == 0 {
				t.Fatalf("expected AC8 to fail for empty/whitespace (%q) plan.sidepane-talk slot:\n%s", empty, out)
			}
			if !strings.Contains(out, "plan.sidepane-talk") {
				t.Fatalf("expected failure output to name plan.sidepane-talk:\n%s", out)
			}
		}
	})

	t.Run("unregistered mock removal (data-not-live) fails", func(t *testing.T) {
		app := makeAppCopy(t, root, func(idx, live string) (string, string) {
			return stripMockBlock(idx, "plan.sidepane-talk"), live
		})
		code, out := runAC8(root, app)
		if code == 0 {
			t.Fatalf("expected AC8 to fail when plan.sidepane-talk mock is removed without live registration:\n%s", out)
		}
		if !strings.Contains(out, "plan.sidepane-talk") {
			t.Fatalf("expected failure output to name plan.sidepane-talk:\n%s", out)
		}
	})

	t.Run("mocked slot with wrong owner fails", func(t *testing.T) {
		app := makeAppCopy(t, root, func(idx, live string) (string, string) {
			idx = strings.Replace(idx, `{ id: "plan.sidepane-talk", title: "Sidepane talk and handover", where: "in Grand Plan Item Sidepane", route: "#/plan", owner: "f0432" }`, `{ id: "plan.sidepane-talk", title: "Sidepane talk and handover", where: "in Grand Plan Item Sidepane", route: "#/plan", owner: "f9999" }`, 1)
			return idx, live
		})
		code, out := runAC8(root, app)
		if code == 0 {
			t.Fatalf("expected AC8 to fail when plan.sidepane-talk mock has wrong owner:\n%s", out)
		}
		if !strings.Contains(out, "plan.sidepane-talk") {
			t.Fatalf("expected failure output to name plan.sidepane-talk:\n%s", out)
		}
	})

	t.Run("live slot containing stray mock marker fails", func(t *testing.T) {
		app := makeAppCopy(t, root, func(idx, live string) (string, string) {
			idx = stripMockBlock(idx, "plan.sidepane-talk")
			live = replaceSidepaneSlot(t, live, "plan.sidepane-talk", `<div class="talk-bar" data-mock-of="plan.sidepane-talk">stale</div>`)
			return idx, live
		})
		code, out := runAC8(root, app)
		if code == 0 {
			t.Fatalf("expected AC8 to fail when live plan.sidepane-talk still contains data-mock-of:\n%s", out)
		}
		if !strings.Contains(out, "plan.sidepane-talk") {
			t.Fatalf("expected failure output to name plan.sidepane-talk:\n%s", out)
		}
	})

	t.Run("sibling sidepane slot remains strict mock", func(t *testing.T) {
		app := makeAppCopy(t, root, func(idx, live string) (string, string) {
			idx = stripMockBlock(idx, "plan.sidepane-tabs")
			live = replaceSidepaneSlot(t, live, "plan.sidepane-tabs", `<div class="live-tabs">tabs</div>`)
			return idx, live
		})
		code, out := runAC8(root, app)
		if code == 0 {
			t.Fatalf("expected AC8 to fail when sibling plan.sidepane-tabs mock is replaced with live HTML:\n%s", out)
		}
		if !strings.Contains(out, "plan.sidepane-tabs") {
			t.Fatalf("expected failure output to name plan.sidepane-tabs:\n%s", out)
		}
	})
}
