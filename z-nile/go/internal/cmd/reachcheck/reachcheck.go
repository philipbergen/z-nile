// Package reachcheck is `zn reach-check`: the permanent gate of the Go cutover (c0524). It refuses any Luau or Perl
// engine file, retired standalone script or embedded-Lune packaging that comes back, and any live spec or helper that
// names an engine Luau alias, in z-nile and every registered home. Historical records under .trackers/ are never read.
package reachcheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
)

const usage = "usage: zn reach-check [--root <dir>] [--base <ref>]"

// Problem is one offending path and the rule it breaks.
type Problem struct {
	Path string
	Rule string
}

// String is the line the command prints: `<path>: <rule>`.
func (p Problem) String() string { return p.Path + ": " + p.Rule }

// RetiredScripts are the standalone z-nile/*.luau scripts the cutover deleted (rule 5).
var RetiredScripts = []string{
	"affected", "go-parity", "guard-bash", "local-limit", "proof-cache", "reach-check", "record", "roots", "settings",
	"specs", "static-cache", "vacuous-exempt", "watch-check", "watch-trace",
}

// LunePackaging are the embedded-Lune Go packaging paths the cutover deleted (rule 6).
var LunePackaging = []string{
	"z-nile/go/cmd/znpack", "z-nile/go/cmd/zn/lune.sum", "z-nile/go/internal/payload", "z-nile/go/internal/lunepin",
}

// CheckRoot scans the checkout at root and returns every problem, sorted; the error is a registry it cannot read.
func CheckRoot(root string) ([]Problem, error) {
	reg, err := projects.Load(root)
	if err != nil {
		return nil, err
	}
	var out []Problem
	add := func(rel, rule string) { out = append(out, Problem{Path: rel, Rule: rule}) }
	walkFiles(root, "z-nile/engine", true, func(rel string) {
		if strings.HasSuffix(rel, ".luau") {
			add(rel, "engine Luau is retired (the engine is Go)")
		}
	}, add)
	walkFiles(root, "z-nile/lib", false, func(rel string) {
		switch {
		case strings.HasSuffix(rel, ".luau"):
			add(rel, "z-nile/lib Luau is retired (the engine is Go)")
		case strings.HasSuffix(rel, ".pl"):
			add(rel, "z-nile/lib Perl is retired (the engine is Go)")
		}
	}, add)
	walkFiles(root, "scripts", true, func(rel string) {
		if strings.HasSuffix(rel, ".luau") {
			add(rel, "root scripts Luau is retired (the engine is Go)")
		}
	}, add)
	for _, name := range RetiredScripts {
		rel := "z-nile/" + name + ".luau"
		if isFile(filepath.Join(root, filepath.FromSlash(rel))) {
			add(rel, "a retired standalone script (zn "+name+" is its Go form)")
		}
	}
	for _, rel := range LunePackaging {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			add(rel, "embedded-Lune packaging is retired (zn carries no Lune)")
		}
	}
	for _, home := range testHomes(reg) {
		rootScripts := !hasAlias(filepath.Join(root, filepath.FromSlash(home), ".luaurc"), "scripts")
		walkFiles(root, home+"/tests", true, func(rel string) {
			if !strings.HasSuffix(rel, ".luau") {
				return
			}
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				add(rel, "unreadable: "+err.Error())
				return
			}
			if alias := engineAlias(string(raw), rootScripts); alias != "" {
				add(rel, "names the retired engine alias "+alias)
			}
		}, add)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Rule < out[j].Rule
	})
	return out, nil
}

// testHomes are the homes whose tests/ rule 7 reads: z-nile and every registered project's home, once each.
func testHomes(reg projects.Registry) []string {
	seen := map[string]bool{"z-nile": true}
	homes := []string{"z-nile"}
	for _, p := range reg.Projects {
		home := strings.Trim(p.Home, "/")
		if home == "" || home == "." || seen[home] {
			continue
		}
		seen[home] = true
		homes = append(homes, home)
	}
	return homes
}

// engineAlias is the first retired alias a code line of text names in a string literal, or "" when none does.
// @scripts/ counts only where it resolves to the root's scripts/ (the home defines no scripts alias of its own).
func engineAlias(text string, rootScripts bool) string {
	aliases := []string{"@znile/engine/", "@znile/lib/"}
	if rootScripts {
		aliases = append(aliases, "@scripts/")
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		for _, alias := range aliases {
			for _, quote := range []string{`"`, `'`, "`"} {
				if strings.Contains(line, quote+alias) {
					return alias
				}
			}
		}
	}
	return ""
}

// hasAlias reports whether the .luaurc at path defines alias; an unreadable or malformed file defines none.
func hasAlias(path, alias string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var rc struct {
		Aliases map[string]string `json:"aliases"`
	}
	if json.Unmarshal(raw, &rc) != nil {
		return false
	}
	_, ok := rc.Aliases[alias]
	return ok
}

// walkFiles calls visit with the slash path, from root, of every regular file under dir (only its own files unless
// deep). A missing dir has no files; .trackers/ is never under any dir it is given. What the walk cannot look into fails
// closed through fail (R0319 final-review-001 F5): a symlink, which WalkDir never follows (dir itself, or a folder or
// file under it), and a folder or file it cannot read.
func walkFiles(root, dir string, deep bool, visit func(rel string), fail func(rel, rule string)) {
	base := filepath.Join(root, filepath.FromSlash(dir))
	slash := func(path string) string {
		rel, _ := filepath.Rel(root, path)
		return filepath.ToSlash(rel)
	}
	_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == base && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			fail(slash(path), "cannot be read, so it cannot be checked: "+err.Error())
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			fail(slash(path), "is a symlink, which the check does not follow")
			return nil
		}
		if d.IsDir() {
			if path != base && !deep {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		visit(filepath.ToSlash(rel))
		return nil
	})
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// Run is `zn reach-check [--root <dir>] [--base <ref>]`: it prints each problem on stderr and exits 1 when there is
// one, 0 silently when there is none, and 2 on a bad command line. --base is accepted for the gate's call and unused.
func Run(_ context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	root := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
		case "--root", "--base":
			if i+1 >= len(args) {
				fmt.Fprintln(e.Stderr, usage)
				return 2
			}
			if args[i] == "--root" {
				root = args[i+1]
			}
			i++
		default:
			fmt.Fprintf(e.Stderr, "reach-check: unknown argument %s\n%s\n", args[i], usage)
			return 2
		}
	}
	dir := e.RepoRoot
	if root != "" {
		if dir = root; !filepath.IsAbs(dir) {
			dir = filepath.Join(e.RepoRoot, e.RelCwd, root)
		}
	}
	problems, err := CheckRoot(dir)
	if err != nil {
		text := err.Error()
		if root != "" {
			text = strings.ReplaceAll(text, dir, root) // name the folder as it was given
		}
		fmt.Fprintf(e.Stderr, "reach-check: %s\n", text)
		return 1
	}
	for _, p := range problems {
		fmt.Fprintln(e.Stderr, p.String())
	}
	if len(problems) > 0 {
		return 1
	}
	return 0
}
