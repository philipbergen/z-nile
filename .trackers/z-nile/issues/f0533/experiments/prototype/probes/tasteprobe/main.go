// Command tasteprobe counts owner turns and corrections in Claude sessions (f0533 prototype; prints counts only).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/dream"
)

func main() {
	enc := strings.NewReplacer("/", "-", ".", "-").Replace(os.Args[1])
	days := 60
	w := dream.NewWindow(time.Now(), days)
	dirs, _ := filepath.Glob(filepath.Join(os.Getenv("HOME"), ".claude/projects", enc+"*"))
	turns, corr, files := 0, 0, 0
	var cs []dream.Correction
	for _, d := range dirs {
		base := filepath.Base(d)
		if base != enc && !strings.HasPrefix(base, enc+"--worktree-") {
			continue
		}
		fs, _ := filepath.Glob(filepath.Join(d, "*.jsonl"))
		for _, f := range fs {
			st, err := os.Stat(f)
			if err != nil || st.ModTime().Before(w.From) {
				continue
			}
			files++
			b, _ := os.ReadFile(f)
			for _, t := range dream.ClaudeTurns(string(b)) {
				if !w.Has(t.At) {
					continue
				}
				turns++
				if l, ok := dream.CorrectionLine(t.Text); ok {
					corr++
					cs = append(cs, dream.Correction{Source: "claude/" + strings.TrimSuffix(filepath.Base(f), ".jsonl")[:8], Owner: f, At: t.At, Text: l})
				}
			}
		}
	}
	fmt.Println("dirs", len(dirs), "files", files, "turns", turns, "corrections", corr, "candidates", len(dream.TasteCandidates(cs)))
}
