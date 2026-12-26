package c0778_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var (
	idMaskRe       = regexp.MustCompile(`[fdcR][0-9]{4}`)
	digestLineRe   = regexp.MustCompile(`(?m)^G=([0-9a-f]{64})$`)
	mockIdeaTagRe  = regexp.MustCompile(`(?s)<script data-mock="idea">.*?</script>\n?`)
	openIdeaBranch = regexp.MustCompile(`(?s)if \(gv && gv\.dataset\.gvAct === "open-idea"\) \{.*?return;\n  \}`)
)

func repoTop(t *testing.T) string {
	t.Helper()
	if top := strings.TrimSpace(os.Getenv("C0778_TOP")); top != "" {
		return top
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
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
		if d.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		info, err := d.Info()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
	if err != nil {
		t.Fatalf("copyDir(%s -> %s): %v", src, dst, err)
	}
}

func runNode(t *testing.T, timeout time.Duration, env []string, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", args...)
	cmd.Env = append(os.Environ(), env...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("node %v timed out after %v:\n%s", args, timeout, buf.String())
	}
	if err == nil {
		return 0, buf.String()
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), buf.String()
	}
	t.Fatalf("node %v failed to start: %v", args, err)
	return -1, ""
}

func patchSyntheticApp(t *testing.T, top, dst, modalExpr string, withTooling bool) string {
	t.Helper()
	appDst := filepath.Join(dst, "app")
	copyDir(t, filepath.Join(top, "z-nile", "app"), appDst)
	if withTooling {
		copyDir(t, filepath.Join(top, "z-nile", "tests", "tooling"), filepath.Join(dst, "tests", "tooling"))
	}
	indexPath := filepath.Join(appDst, "index.html")
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read %s: %v", indexPath, err)
	}
	html := mockIdeaTagRe.ReplaceAllString(string(raw), "")
	repl := "if (gv && gv.dataset.gvAct === \"open-idea\") {\n    const m = $(\"#modal\");\n    modalOf = \"idea\";\n    m.innerHTML = " + modalExpr + ";\n    m.hidden = false;\n    return;\n  }"
	if !openIdeaBranch.MatchString(html) {
		t.Fatalf("open-idea branch not found in %s", indexPath)
	}
	html = openIdeaBranch.ReplaceAllString(html, repl)
	if err := os.WriteFile(indexPath, []byte(html), 0o644); err != nil {
		t.Fatalf("write %s: %v", indexPath, err)
	}
	return appDst
}

func TestC0778AC1_F0482OpenIdeaNarrowed(t *testing.T) {
	top := repoTop(t)
	script := filepath.Join(top, "z-nile", "tests", "acceptance", "f0482", "app-owner-ui.node.js")
	realApp := filepath.Join(top, "z-nile", "app")

	if rc, out := runNode(t, 60*time.Second, nil, script, realApp); rc != 0 {
		t.Fatalf("f0482 app-owner-ui.node.js failed on real z-nile/app (exit %d):\n%s", rc, out)
	}

	indexRaw, err := os.ReadFile(filepath.Join(realApp, "index.html"))
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	if !strings.Contains(string(indexRaw), `<script data-mock="idea">`) {
		return
	}

	cases := []struct {
		name      string
		modalExpr string
		wantPass  bool
		wantSub   string
	}{
		{
			name:      "live owner form and submit",
			modalExpr: `fillSlots('<div class="modal-card owner-idea-form"><div data-slot="idea.attach"></div><button type="button" data-owner-act="idea-submit">Create idea</button></div>', st.route)`,
			wantPass:  true,
		},
		{
			name:      "live read-only form without submit",
			modalExpr: `fillSlots('<div class="modal-card owner-idea-form"><div data-slot="idea.attach"></div><p class="muted">Run zn app --owner</p></div>', st.route)`,
			wantPass:  true,
		},
		{
			name:      "empty modal rejected",
			modalExpr: `'<div class="modal-card"><p>empty</p></div>'`,
			wantPass:  false,
			wantSub:   "open-idea",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			appDst := patchSyntheticApp(t, top, t.TempDir(), tc.modalExpr, true)
			rc, out := runNode(t, 60*time.Second, nil, script, appDst)
			if tc.wantPass && rc != 0 {
				t.Fatalf("expected pass for %s, got exit %d:\n%s", tc.name, rc, out)
			}
			if !tc.wantPass {
				if rc == 0 {
					t.Fatalf("expected failure for %s, got exit 0", tc.name)
				}
				if tc.wantSub != "" && !strings.Contains(out, tc.wantSub) {
					t.Fatalf("expected output for %s to contain %q:\n%s", tc.name, tc.wantSub, out)
				}
			}
		})
	}
}

func TestC0778AC2_F0630GodviewAC9Narrowed(t *testing.T) {
	top := repoTop(t)
	spec := filepath.Join(top, "z-nile", "tests", "acceptance", "f0630", "godview.test.mjs")
	realApp := filepath.Join(top, "z-nile", "app")

	if rc, out := runNode(t, 60*time.Second, []string{"ZN_APP_DIR=" + realApp}, "--test", "--test-name-pattern", "^AC9:", spec); rc != 0 {
		t.Fatalf("f0630 godview AC9 failed on real z-nile/app (exit %d):\n%s", rc, out)
	}

	indexRaw, err := os.ReadFile(filepath.Join(realApp, "index.html"))
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	if !strings.Contains(string(indexRaw), `<script data-mock="idea">`) {
		return
	}

	cases := []struct {
		name      string
		modalExpr string
		wantPass  bool
		wantSub   string
	}{
		{
			name:      "live owner form with idea.attach",
			modalExpr: `fillSlots('<div class="modal-card owner-idea-form"><div data-slot="idea.attach"></div><button type="button" data-owner-act="idea-submit">Create idea</button></div>', st.route)`,
			wantPass:  true,
		},
		{
			name:      "live read-only form with idea.attach",
			modalExpr: `fillSlots('<div class="modal-card owner-idea-form"><div data-slot="idea.attach"></div><p class="muted">Run zn app --owner</p></div>', st.route)`,
			wantPass:  true,
		},
		{
			name:      "missing idea.attach rejected",
			modalExpr: `'<div class="modal-card owner-idea-form"><button type="button" data-owner-act="idea-submit">Create idea</button></div>'`,
			wantPass:  false,
			wantSub:   "f0438",
		},
		{
			name:      "neither mock nor live idea surface rejected",
			modalExpr: `fillSlots('<div class="modal-card"><div data-slot="idea.attach"></div></div>', st.route)`,
			wantPass:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			appDst := patchSyntheticApp(t, top, t.TempDir(), tc.modalExpr, false)
			rc, out := runNode(t, 60*time.Second, []string{"ZN_APP_DIR=" + appDst}, "--test", "--test-name-pattern", "^AC9:", spec)
			if tc.wantPass && rc != 0 {
				t.Fatalf("expected pass for %s, got exit %d:\n%s", tc.name, rc, out)
			}
			if !tc.wantPass {
				if rc == 0 {
					t.Fatalf("expected failure for %s, got exit 0", tc.name)
				}
				if tc.wantSub != "" && !strings.Contains(out, tc.wantSub) {
					t.Fatalf("expected output for %s to contain %q:\n%s", tc.name, tc.wantSub, out)
				}
			}
		})
	}
}

func TestC0778AC3_F0630DigestAndGodviewGreen(t *testing.T) {
	top := repoTop(t)
	f630Dir := filepath.Join(top, "z-nile", "tests", "acceptance", "f0630")
	checkPath := filepath.Join(top, ".trackers", "z-nile", "issues", "done", "f0630", "check.sh")

	checkRaw, err := os.ReadFile(checkPath)
	if err != nil {
		t.Fatalf("read %s: %v", checkPath, err)
	}
	checkText := string(checkRaw)
	m := digestLineRe.FindStringSubmatch(checkText)
	if m == nil {
		t.Fatalf("no G=<sha256> line found in %s", checkPath)
	}
	if !strings.Contains(checkText, `pinned "$G" "$A/godview.test.mjs" AC9`) {
		t.Fatalf("%s missing pinned \"$G\" \"$A/godview.test.mjs\" AC9", checkPath)
	}

	var combined strings.Builder
	for _, name := range []string{"godview.test.mjs", "page-harness.mjs", "facts.mjs"} {
		b, err := os.ReadFile(filepath.Join(f630Dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		combined.Write(b)
	}
	masked := idMaskRe.ReplaceAllString(combined.String(), "ID")
	sum := sha256.Sum256([]byte(masked))
	want := hex.EncodeToString(sum[:])
	if got := m[1]; got != want {
		t.Fatalf("done/f0630/check.sh G= mismatch: got %s, want %s", got, want)
	}

	realApp := filepath.Join(top, "z-nile", "app")
	spec := filepath.Join(f630Dir, "godview.test.mjs")
	if rc, out := runNode(t, 120*time.Second, []string{"ZN_APP_DIR=" + realApp}, "--test", spec); rc != 0 {
		t.Fatalf("f0630 godview.test.mjs failed (exit %d):\n%s", rc, out)
	}
}
