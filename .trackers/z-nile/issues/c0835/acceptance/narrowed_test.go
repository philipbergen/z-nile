package c0835_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

type hunk struct {
	label   string
	oldText string
	newText string
	comment string
	piece   string
}

type specPin struct {
	owner      string
	specRel    string
	specBase   string
	hunks      []hunk
	blockStart string
	blockEnd   string
	kept       []string
	removed    []string
}

var (
	idMaskRe     = regexp.MustCompile(`\b[fdcR][0-9]+\b`)
	crRe         = regexp.MustCompile(`\r\n?`)
	spaceRunRe   = regexp.MustCompile(`[ \t]+`)
	commaBraceRe = regexp.MustCompile(`,( ?\n?[ ]?)([}])`)
)

func pinNormalise(text string) string {
	text = idMaskRe.ReplaceAllString(text, "ID")
	text = crRe.ReplaceAllString(text, "\n")
	text = spaceRunRe.ReplaceAllString(text, " ")
	text = strings.ReplaceAll(text, " \n", "\n")
	text = commaBraceRe.ReplaceAllString(text, "$1$2")
	text = strings.TrimSpace(text)
	return text
}

func pinDigest(text string) string {
	sum := sha256.Sum256([]byte(pinNormalise(text)))
	return hex.EncodeToString(sum[:])
}

func pinJoined(t *testing.T, text, comment string) string {
	t.Helper()
	src := pinNormalise(text)
	needle := pinNormalise(comment)
	idx := strings.Index(src, needle+"\n")
	if idx < 0 {
		t.Fatalf("no line ends in comment %q", needle)
	}
	cut := idx + len(needle)
	rest := src[cut+1:]
	if strings.HasPrefix(rest, "\n") {
		t.Fatalf("comment %q is followed by a blank line: no line to join", needle)
	}
	return src[:cut] + " " + strings.TrimPrefix(rest, " ")
}

func pinWithout(t *testing.T, text, piece string) string {
	t.Helper()
	src := pinNormalise(text)
	needle := pinNormalise(piece)
	if needle == "" {
		t.Fatalf("empty piece for pinWithout")
	}
	idx := strings.Index(src, needle)
	if idx < 0 {
		t.Fatalf("text has no %q to delete", needle)
	}
	if strings.Index(src[idx+len(needle):], needle) >= 0 {
		t.Fatalf("%q occurs more than once in text: nothing certain to delete", needle)
	}
	return src[:idx] + src[idx+len(needle):]
}

func replaceExactOnce(t *testing.T, text, oldText, newText, label string) string {
	t.Helper()
	idx := strings.Index(text, oldText)
	if idx < 0 {
		t.Fatalf("%s: anchor not found in merge-base text", label)
	}
	if strings.Index(text[idx+len(oldText):], oldText) >= 0 {
		t.Fatalf("%s: anchor matched more than once in merge-base text", label)
	}
	return text[:idx] + newText + text[idx+len(oldText):]
}

func repoTop(t *testing.T) string {
	t.Helper()
	if envTop := strings.TrimSpace(os.Getenv("C0835_TOP")); envTop != "" {
		return envTop
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func isSequestered() bool {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return false
	}
	return strings.Contains(filepath.ToSlash(file), "/.trackers/")
}

func narrowedSpecs() []specPin {
	accDir := filepath.Join("z-nile", "tests", "acceptance")
	const overrideComment = "// c0835 override: keep only commands remaining refused after f0427 widens allowedInAHost"
	return []specPin{
		{
			owner:    "c0522",
			specRel:  filepath.ToSlash(filepath.Join(accDir, "c0522", "cmd-dispatch.spec.luau")),
			specBase: "cmd-dispatch.spec.luau",
			hunks: []hunk{
				{
					label: "c0522-host-refused-commands",
					oldText: "\t\tfor _, args := range [][]string{\n" +
						"\t\t\t{\"new\", \"raft\", \"chore\", \"x\", \"c0001\"},\n" +
						"\t\t\t{\"status\", \"f0001\", \"prepared\"},\n" +
						"\t\t\t{\"close\", \"f0001\", \"--reason\", \"x\"},\n" +
						"\t\t\t{\"fold\", \"R0001\", \"f0001\"},\n" +
						"\t\t\t{\"unfold\", \"R0001\", \"f0001\"},\n" +
						"\t\t\t{\"recombine\", \"R0001\", \"R0002\"},\n" +
						"\t\t\t{\"release\", \"R0001\"},\n" +
						"\t\t\t{\"guess\", \"f0001\", \"--step\", \"design\", \"--open\", \"a\", \"--chose\", \"b\", \"--why\", \"c\"},\n" +
						"\t\t\t{\"rework\", \"f0001\", \"--stage\", \"design\", \"--note\", \"x\"},\n" +
						"\t\t} {",
					newText: "\t\t" + overrideComment + "\n" +
						"\t\tfor _, args := range [][]string{\n" +
						"\t\t\t{\"close\", \"f0001\", \"--reason\", \"x\"},\n" +
						"\t\t\t{\"release\", \"R0001\"},\n" +
						"\t\t\t{\"rework\", \"f0001\", \"--stage\", \"design\", \"--note\", \"x\"},\n" +
						"\t\t} {",
					comment: overrideComment,
					piece:   "{\"close\", \"f0001\", \"--reason\", \"x\"},\n\t\t\t{\"release\", \"R0001\"},",
				},
			},
			blockStart: overrideComment,
			blockEnd:   "if n := starts(); n != 0 {",
			kept: []string{
				`{"close", "f0001", "--reason", "x"},`,
				`{"release", "R0001"},`,
				`{"rework", "f0001", "--stage", "design", "--note", "x"},`,
			},
			removed: []string{
				`{"new", "raft", "chore", "x", "c0001"},`,
				`{"status", "f0001", "prepared"},`,
				`{"fold", "R0001", "f0001"},`,
				`{"unfold", "R0001", "f0001"},`,
				`{"recombine", "R0001", "R0002"},`,
				`{"guess", "f0001", "--step", "design", "--open", "a", "--chose", "b", "--why", "c"},`,
			},
		},
		{
			owner:    "c0523",
			specRel:  filepath.ToSlash(filepath.Join(accDir, "c0523", "cmd-dispatch.spec.luau")),
			specBase: "cmd-dispatch.spec.luau",
			hunks: []hunk{
				{
					label: "c0523-host-refused-commands",
					oldText: "\tallCmds := []string{\n" +
						"\t\t\"worktree\", \"worktree-prune\", \"focus\", \"check\", \"promote-check\",\n" +
						"\t\t\"ready\", \"stop\", \"start\", \"commit\", \"finish\", \"restack\", \"salvage\", \"done\",\n" +
						"\t}",
					newText: "\t" + overrideComment + "\n" +
						"\tallCmds := []string{\n" +
						"\t\t\"worktree-prune\", \"focus\", \"check\", \"promote-check\",\n" +
						"\t\t\"start\", \"finish\", \"restack\", \"salvage\", \"done\",\n" +
						"\t}",
					comment: overrideComment,
					piece:   `"worktree-prune", "focus", "check", "promote-check",`,
				},
			},
			blockStart: overrideComment,
			blockEnd:   `t.Run("R1_GuardRepoRoot_non_readonly_refused_readonly_exempt"`,
			kept: []string{
				`"worktree-prune"`, `"focus"`, `"check"`, `"promote-check"`,
				`"start"`, `"finish"`, `"restack"`, `"salvage"`, `"done"`,
			},
			removed: []string{
				`"worktree",`, `"ready",`, `"stop",`, `"commit",`,
			},
		},
		{
			owner:    "c0547",
			specRel:  filepath.ToSlash(filepath.Join(accDir, "c0547", "cmd-dispatch.spec.luau")),
			specBase: "cmd-dispatch.spec.luau",
			hunks: []hunk{
				{
					label: "c0547-host-refused-commands",
					oldText: "\tt.Run(\"Host_front_door_refuses_9_disallowed_commands\", func(t *testing.T) {\n" +
						"\t\tdisallowed := [][]string{\n" +
						"\t\t\t{\"skills\", \"--check\"},\n" +
						"\t\t\t{\"doctor\", \"--parity\"},\n" +
						"\t\t\t{\"model\", \"--can\"},\n" +
						"\t\t\t{\"capture\", \"f0001\"},\n" +
						"\t\t\t{\"stack\", \"R0001\"},\n" +
						"\t\t\t{\"busy\"},\n" +
						"\t\t\t{\"check-design\", \"f0001\"},\n" +
						"\t\t\t{\"lessons\", \"--check\"},\n" +
						"\t\t\t{\"trace\", \"R0001\"},\n" +
						"\t\t}",
					newText: "\t" + overrideComment + "\n" +
						"\tt.Run(\"Host_front_door_refuses_8_disallowed_commands\", func(t *testing.T) {\n" +
						"\t\tdisallowed := [][]string{\n" +
						"\t\t\t{\"skills\", \"--check\"},\n" +
						"\t\t\t{\"model\", \"--can\"},\n" +
						"\t\t\t{\"capture\", \"f0001\"},\n" +
						"\t\t\t{\"stack\", \"R0001\"},\n" +
						"\t\t\t{\"busy\"},\n" +
						"\t\t\t{\"check-design\", \"f0001\"},\n" +
						"\t\t\t{\"lessons\", \"--check\"},\n" +
						"\t\t\t{\"trace\", \"R0001\"},\n" +
						"\t\t}",
					comment: overrideComment,
					piece:   "{\"skills\", \"--check\"},\n\t\t\t{\"model\", \"--can\"},",
				},
			},
			blockStart: overrideComment,
			blockEnd:   `t.Run("Host_front_door_native_audit"`,
			kept: []string{
				`Host_front_door_refuses_8_disallowed_commands`,
				`{"skills", "--check"},`,
				`{"model", "--can"},`,
				`{"capture", "f0001"},`,
				`{"stack", "R0001"},`,
				`{"busy"},`,
				`{"check-design", "f0001"},`,
				`{"lessons", "--check"},`,
				`{"trace", "R0001"},`,
			},
			removed: []string{
				`Host_front_door_refuses_9_disallowed_commands`,
				`{"doctor", "--parity"},`,
			},
		},
	}
}

// TestC0835AC1_NarrowedSpecsPinned checks that the three host-allowlist dispatch specs
// match their whole-file narrowed pins (while sequestered) and retain only the 20 remaining
// refused commands with owner check.sh links intact and zero undeclared or runtime edits.
func TestC0835AC1_NarrowedSpecsPinned(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	specs := narrowedSpecs()
	seq := isSequestered()
	baseSha := ""
	if seq {
		baseSha = strings.TrimSpace(gitOut(t, top, "merge-base", "origin/main", "HEAD"))
	}

	allowed := make(map[string]bool, len(specs))
	for _, s := range specs {
		allowed[s.specRel] = true
		specPath := filepath.Join(top, filepath.FromSlash(s.specRel))
		raw, err := os.ReadFile(specPath)
		if err != nil {
			t.Fatalf("read %s: %v", s.specRel, err)
		}
		text := string(raw)

		// Owner check.sh still references the narrowed spec basename.
		ownerCheck := filepath.Join(top, ".trackers", "z-nile", "issues", "done", s.owner, "check.sh")
		checkRaw, err := os.ReadFile(ownerCheck)
		if err != nil {
			t.Fatalf("read owner check %s: %v", ownerCheck, err)
		}
		if !strings.Contains(string(checkRaw), s.specBase) {
			t.Fatalf("owner check %s no longer references %s", ownerCheck, s.specBase)
		}

		// Narrowed refused-command block assertions.
		si := strings.Index(text, s.blockStart)
		if si < 0 {
			t.Fatalf("%s: missing override marker %q", s.specRel, s.blockStart)
		}
		rest := text[si:]
		ei := strings.Index(rest, s.blockEnd)
		if ei < 0 {
			t.Fatalf("%s: missing block end marker %q", s.specRel, s.blockEnd)
		}
		block := rest[:ei]
		for _, want := range s.kept {
			if !strings.Contains(block, want) {
				t.Errorf("%s: narrowed block missing kept entry %q", s.specRel, want)
			}
		}
		for _, gone := range s.removed {
			if strings.Contains(block, gone) {
				t.Errorf("%s: narrowed block still contains removed entry %q", s.specRel, gone)
			}
		}

		if seq {
			want := gitOut(t, top, "show", baseSha+":"+s.specRel)
			for _, h := range s.hunks {
				want = replaceExactOnce(t, want, h.oldText, h.newText, s.specRel+" "+h.label)
			}
			wantDigest := pinDigest(want)
			if got := pinDigest(text); got != wantDigest {
				t.Errorf("%s: whole-file pin digest mismatch (got %s, want %s)", s.specRel, got, wantDigest)
			}
			for _, h := range s.hunks {
				if pinDigest(pinJoined(t, text, h.comment)) == wantDigest {
					t.Errorf("%s %s: joined-comment mutant was not rejected by whole-file pin", s.specRel, h.label)
				}
				if pinDigest(pinWithout(t, text, h.piece)) == wantDigest {
					t.Errorf("%s %s: deleted-assertion mutant was not rejected by whole-file pin", s.specRel, h.label)
				}
			}
		}
	}

	if seq {
		accRel := filepath.ToSlash(filepath.Join("z-nile", "tests", "acceptance"))
		diff := gitOut(t, top, "diff", "--no-renames", "--name-only", baseSha, "--", accRel)
		untracked := gitOut(t, top, "ls-files", "--others", "--exclude-standard", "--", accRel)
		ownPrefix := accRel + "/c0835/"
		for _, out := range []string{diff, untracked} {
			for _, rel := range strings.Split(out, "\n") {
				rel = strings.TrimSpace(rel)
				if rel == "" || strings.HasPrefix(rel, ownPrefix) {
					continue
				}
				if !allowed[rel] {
					t.Errorf("undeclared promoted acceptance spec changed: %s", rel)
				}
			}
		}
		runtimeDiff := strings.TrimSpace(gitOut(t, top, "diff", "--no-renames", "--name-only", baseSha, "--",
			"z-nile/engine", "z-nile/go", "z-nile/skills", "z-nile/lib", "zn"))
		if runtimeDiff != "" {
			t.Errorf("runtime source files must stay untouched, changed:\n%s", runtimeDiff)
		}
	}
}
