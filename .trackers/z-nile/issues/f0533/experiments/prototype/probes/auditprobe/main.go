// Command auditprobe runs the model-free doc audit over a checkout's working tree (f0533 prototype).
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"znile/internal/dream"
)

func main() {
	top := os.Args[1]
	known := map[string]bool{}
	b, _ := os.ReadFile(os.Args[2])
	for _, w := range strings.Fields(string(b)) {
		known[w] = true
	}
	homes := []string{"z-nile", "pickman", "arcade", "portal", "snake", "invaders", "asteroids", "artillery"}
	docs := []string{"AGENTS.md", "z-nile/README.md"}
	for _, h := range homes {
		m, _ := filepath.Glob(filepath.Join(top, h, "skills/*/SKILL.md"))
		for _, x := range m {
			r, _ := filepath.Rel(top, x)
			docs = append(docs, r)
		}
		if _, err := os.Stat(filepath.Join(top, h, "game-design.md")); err == nil {
			docs = append(docs, h+"/game-design.md")
		}
	}
	bases := []string{top}
	for _, h := range homes {
		bases = append(bases, filepath.Join(top, h))
	}
	exists := func(rel string) bool {
		for _, b := range bases {
			if _, err := os.Lstat(filepath.Join(b, rel)); err == nil {
				return true
			}
		}
		return false
	}
	lit := func(seg string) bool {
		return exec.Command("git", "-C", top, "grep", "-qF", "\""+seg+"\"", "--", "z-nile/go/*.go", ":!*_test.go").Run() == nil
	}
	p := dream.Paths{First: exists, Exists: exists, Known: known, Literal: lit,
		Ignored: func(rel string) bool {
			return exec.Command("git", "-C", top, "check-ignore", "-q", "--no-index", rel).Run() == nil
		}}
	n := 0
	for _, d := range docs {
		t, _ := os.ReadFile(filepath.Join(top, d))
		for _, r := range dream.DeadRefs(d, string(t), p) {
			n++
			fmt.Printf("%s:%d %s %s\n", r.Doc, r.Line, r.Kind, r.Span)
		}
	}
	fmt.Println("docs", len(docs), "dead", n)
}
