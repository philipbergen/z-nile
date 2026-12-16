// Command dreamprobe runs the lesson rule over a tree's done harvests (f0533 prototype).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/cmd/lessons"
	"znile/internal/dream"
)

func main() {
	root := os.Args[1]
	files, _ := filepath.Glob(filepath.Join(root, ".trackers/*/*/done/*/harvest.md"))
	var all []dream.OneOff
	for _, f := range files {
		item := filepath.Base(filepath.Dir(f))
		b, _ := os.ReadFile(f)
		es, _ := lessons.ParseHarvest(item, string(b))
		for _, e := range es {
			if e.OneOff != "" {
				all = append(all, dream.OneOff{Item: item, Ref: strings.TrimSpace(e.Review + " " + e.Finding), Cause: e.OneOff, Erred: e.Erred})
			}
		}
	}
	known := map[string]bool{}
	ls, _ := filepath.Glob(filepath.Join(root, "*/skills/*/lessons/*.md"))
	ls2, _ := filepath.Glob(filepath.Join(root, "z-nile/skills/*/lessons/*.md"))
	for _, l := range append(ls, ls2...) {
		known[filepath.Base(filepath.Dir(filepath.Dir(l)))+"/"+strings.TrimSuffix(filepath.Base(l), ".md")] = true
	}
	delivery := map[string]string{}
	rafts, _ := filepath.Glob(filepath.Join(root, ".trackers/*/rafts/done/*/*.md"))
	issuesRe := regexp.MustCompile(`(?m)^issues:\s*\[([^\]]*)\]`)
	for _, p := range rafts {
		id := filepath.Base(filepath.Dir(p))
		if filepath.Base(p) != id+".md" {
			continue
		}
		b, _ := os.ReadFile(p)
		if m := issuesRe.FindStringSubmatch(string(b)); m != nil {
			for _, s := range strings.Split(m[1], ",") {
				if s = strings.TrimSpace(s); s != "" {
					delivery[s] = id
				}
			}
		}
	}
	cs := dream.LessonCandidates(all, known, map[string]bool{"c0581": true}, delivery)
	fmt.Println("harvests", len(files), "one-offs", len(all), "lessons", len(known), "candidates", len(cs))
	for _, c := range cs {
		fmt.Println(c.New, c.Items, c.NotePath(map[string]string{"zz-test": "z-nile/skills/zz-test", "zz-review": "z-nile/skills/zz-review"}, "2026-12-15"))
	}
}
