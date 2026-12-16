// Command landprobe compares two landing rules over every done item at origin/main (f0533 E13): the oldest first-parent add
// of **/done/X/X.md from one log, and the first done/ add of X's life as guardutil.ReadTrail cuts it. Read-only.
package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
)

func main() {
	ctx, dir, rev := context.Background(), os.Args[1], "origin/main"
	git := func(a ...string) string { o, _, _, _ := cli.GitRun(ctx, dir, nil, a...); return o }
	re := regexp.MustCompile(`^(.+)/(issues|rafts)/done/([^/]+)/([^/]+)\.md$`)
	type it struct{ kind, id string }
	var items []it
	for _, p := range strings.Split(git("ls-tree", "-r", "--name-only", rev, "--", ".trackers"), "\n") {
		if m := re.FindStringSubmatch(p); m != nil && m[3] == m[4] {
			items = append(items, it{m[2], m[3]})
		}
	}
	t0 := time.Now()
	oldest := map[string]string{}
	for _, l := range strings.Split(git("log", rev, "--first-parent", "--no-renames", "--diff-filter=A", "--format=@%H", "--name-only", "--", ":(glob)**/done/*/*.md"), "\n") {
		if strings.HasPrefix(l, "@") {
			oldest["@"] = l[1:]
			continue
		}
		f := strings.Split(l, "/")
		if len(f) >= 3 && f[len(f)-3] == "done" && f[len(f)-1] == f[len(f)-2]+".md" {
			oldest[f[len(f)-2]] = oldest["@"]
		}
	}
	// the map rule (G20): adds of X per first-parent commit, newest first, with commit times; the compaction commits
	// (guardutil.CutFiles) and the ids each one's map renames (guardutil.Renamed, fail closed)
	adds := map[string][][2]string{}
	cur, ct := "", ""
	for _, l := range strings.Split(git("log", rev, "--first-parent", "--no-renames", "--diff-filter=A", "--format=@%H %ct", "--name-only", "--", ":(glob)**/done/*/*.md"), "\n") {
		if strings.HasPrefix(l, "@") {
			f := strings.Fields(l[1:])
			cur, ct = f[0], f[1]
			continue
		}
		f := strings.Split(l, "/")
		if len(f) >= 3 && f[len(f)-3] == "done" && f[len(f)-1] == f[len(f)-2]+".md" {
			adds[f[len(f)-2]] = append(adds[f[len(f)-2]], [2]string{cur, ct})
		}
	}
	cutsAt, _ := guardutil.CutFiles(ctx, dir, nil, rev)
	type cutInfo struct {
		sha, ct string
		ids     map[string]bool
		ok      bool
		done    map[string]bool
	}
	var cutList []cutInfo
	for sha := range cutsAt {
		listed := git("diff-tree", "--root", "-r", "--no-renames", "--diff-filter=AM", "--name-only", "--no-commit-id", sha, "--", ".trackers/compaction.txt", "z-nile/compaction.txt", "tracker/compaction.txt")
		var maps []string
		for _, f := range strings.Fields(listed) {
			maps = append(maps, git("show", sha+":"+f))
		}
		ids, ok := guardutil.Renamed(maps)
		if len(maps) == 0 {
			ok = false
		}
		done := map[string]bool{}
		for _, p := range strings.Split(git("ls-tree", "-r", "--name-only", sha), "\n") {
			if m := re.FindStringSubmatch(p); m != nil && m[3] == m[4] {
				done[m[3]] = true
			}
			if f := strings.Split(p, "/"); len(f) >= 3 && f[len(f)-3] == "done" && f[len(f)-1] == f[len(f)-2]+".md" {
				done[f[len(f)-2]] = true
			}
		}
		cutList = append(cutList, cutInfo{sha, strings.TrimSpace(git("show", "-s", "--format=%ct", sha)), ids, ok, done})
		fmt.Printf("compaction %s (%s) renames %d ids, readable %v\n", sha[:9], strings.TrimSpace(git("show", "-s", "--format=%cs", sha)), len(ids), ok)
	}
	mapSame, mapCut := 0, 0
	for _, x := range items {
		newest, wasDone := "", false
		for _, c := range cutList {
			if guardutil.Resets(c.ids, c.ok, x.id) && c.ct > newest {
				newest, wasDone = c.ct, c.done[x.id]
			}
		}
		land := ""
		if wasDone {
			mapCut++
			if mapCut <= 3 {
				fmt.Printf("map-cut %s %s (done when a compaction renamed it)\n", x.kind, x.id)
			}
			continue
		}
		for _, a := range adds[x.id] {
			if a[1] > newest {
				land = a[0]
			}
		}
		if land == "" {
			mapCut++
			if mapCut <= 5 {
				fmt.Printf("map-cut %s %s\n", x.kind, x.id)
			}
		} else if land == oldest[x.id] {
			mapSame++
		}
	}
	fmt.Printf("map rule: %d as the oldest add, %d cut, %d other; one log %.2fs\n", mapSame, mapCut, len(items)-mapSame-mapCut, time.Since(t0).Seconds())
	if os.Getenv("LANDPROBE_TRAIL") == "" {
		return
	}
	t1 := time.Now()
	same, diff, cut, none := 0, 0, 0, 0
	for _, x := range items {
		life, cuts, ok := guardutil.ReadTrail(ctx, dir, nil, x.kind, x.id, guardutil.IsDoc, rev, nil, true)
		land := ""
		for _, c := range life {
			if c.Status == "A" && strings.Contains(c.Path, "/done/"+x.id+"/") && guardutil.IsDoc(c.Path[strings.LastIndex(c.Path, "/")+1:]) {
				land = c.SHA
				break
			}
		}
		switch {
		case !ok:
			none++
		case land == "" && len(cuts) > 0:
			cut++
			fmt.Printf("cut %s %s at %s\n", x.kind, x.id, cuts[0].SHA)
		case land == "":
			none++
			fmt.Printf("no-add %s %s\n", x.kind, x.id)
		case land == oldest[x.id]:
			same++
		default:
			diff++
			if diff <= 3 {
				fmt.Printf("differ %s %s trail %s oldest %s\n", x.kind, x.id, land[:9], oldest[x.id][:min(9, len(oldest[x.id]))])
			}
		}
	}
	fmt.Printf("items %d same %d differ %d cut %d none %d; one log %.2fs, trail %.1fs\n", len(items), same, diff, cut, none, t1.Sub(t0).Seconds(), time.Since(t1).Seconds())
}
