package metrics

// f0706 AC4 (sequestered): ./zn metrics prints the Post-merge outcomes section after Trust streaks, reports reviewer
// miss share and per-risk-tier rates and recommendations, leaves the checkout clean, falls back cleanly without git
// history, and fails loudly naming the malformed outcomes.md.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/outcomes"
)

func f0706MetPut(t *testing.T, repo, rel, text string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func f0706MetRun(t *testing.T, repo string, env []string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut, SkipBeat: true,
	}, nil)
	return code, out.String(), errOut.String()
}

func TestF0706AC4_MetricsOutcomes(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t, "ZN_LIVE=off")
	repo := t.TempDir()
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")
	f0706MetPut(t, repo, ".gitignore", ".cache/\n")
	f0706MetPut(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "init")

	// Seed 5 qualifying normal changes; 1 has an unflagged revert (20% -> tighten).
	var shas []string
	var mergedAt int64
	for i := 0; i < 5; i++ {
		id := "f010" + string(rune('1'+i))
		rid := "R010" + string(rune('1'+i))
		f0706MetPut(t, repo, "z-nile/go/internal/p/"+id+".go", "package p\n")
		f0706MetPut(t, repo, ".trackers/z-nile/issues/done/"+id+"/"+id+".md", "---\nid: "+id+"\ntype: feature\ntitle: F\nslug: f\nraft: "+rid+"\nrisk: normal\nstatus: done-a-b-c\n---\n")
		f0706MetPut(t, repo, ".trackers/z-nile/rafts/done/"+rid+"/"+rid+".md", "---\nid: "+rid+"\ntype: feature\ntitle: R\nslug: r\nissues: ["+id+"]\nstatus: done-a-b-c\n---\n")
		gittest.Run(t, repo, env, "add", "-A")
		gittest.Run(t, repo, env, "commit", "-qm", rid+": bind "+id)
		sha := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))
		shas = append(shas, sha)
		if i == 0 {
			ts, err := time.Parse(time.RFC3339, strings.TrimSpace(gittest.Run(t, repo, env, "log", "-1", "--format=%cI", sha)))
			if err != nil {
				t.Fatal(err)
			}
			mergedAt = ts.UTC().Unix()
		}
	}
	text, err := outcomes.Append("", false, outcomes.Record{
		Merged:   shas[0],
		MergedAt: mergedAt,
		FiledAt:  mergedAt + 86400,
		Kind:     "revert",
		Ref:      "d0901",
		Risk:     "normal",
		Approval: "post-code:unapproved",
		Flagged:  false,
		Summary:  "post-merge revert",
	})
	if err != nil {
		t.Fatal(err)
	}
	f0706MetPut(t, repo, ".trackers/z-nile/outcomes.md", text)
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "tracker: record outcome")

	code, out, errS := f0706MetRun(t, repo, env)
	if code != 0 {
		t.Fatalf("metrics failed: code=%d err=%q", code, errS)
	}
	iOut := strings.Index(out, "\nPost-merge outcomes (")
	iTrust := strings.Index(out, "\nTrust streaks (")
	if iOut < 0 || iTrust < 0 || iOut < iTrust {
		t.Fatalf("Post-merge outcomes must follow Trust streaks:\n%s", out)
	}
	sec := out[iOut:]
	for _, want := range []string{
		"Reviewer miss share: 1/1 (100.0% not flagged by review)",
		"| normal | 5 | 1 | 1 | 20.0% | tighten |",
		"Outcomes read: 1",
	} {
		if !strings.Contains(sec, want) {
			t.Errorf("outcomes section missing %q:\n%s", want, sec)
		}
	}
	if status := strings.TrimSpace(gittest.Run(t, repo, env, "status", "--porcelain")); status != "" {
		t.Fatalf("metrics dirtied checkout: %q", status)
	}

	// Malformed outcomes.md fails loudly naming the file.
	f0706MetPut(t, repo, ".trackers/z-nile/outcomes.md", "# Outcomes\nbad row\n")
	if code, _, errS = f0706MetRun(t, repo, env); code == 0 || !strings.Contains(errS, "outcomes") {
		t.Fatalf("malformed outcomes.md must fail loudly: code=%d err=%q", code, errS)
	}

	// .git-less sandbox falls back cleanly.
	sandbox := t.TempDir()
	f0706MetPut(t, sandbox, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	code, out, errS = f0706MetRun(t, sandbox, env)
	if code != 0 || !strings.Contains(out, "no readable git history here: no post-merge outcomes") {
		t.Fatalf(".git-less fallback failed: code=%d out=%q err=%q", code, out, errS)
	}
}
