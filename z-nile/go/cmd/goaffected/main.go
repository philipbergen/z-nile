// Command goaffected prints the Go packages a change affects (f0615), one `./<folder>` pattern per line, `./...` when the
// whole module must run, or nothing when no package is affected:
//
//	goaffected [--base <ref>] [--repo-root <dir>] [--go-dir <dir>] [--go-prefix <rel>] [--] [changed ...]
//
// The changed paths are repository-relative; with none given they are read from git (watchmap.ChangedFiles) against
// --base. z-nile/check.sh runs it with `go run` in --affected and --static. A bad flag exits 2; a module that go list
// cannot load exits 1, naming go list -deps.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"znile/internal/goaffected"
	"znile/internal/watchmap"
)

const usage = "usage: goaffected [--base <ref>] [--repo-root <dir>] [--go-dir <dir>] [--go-prefix <rel>] [--] [changed ...]"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("goaffected", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	base := fs.String("base", "", "the ref the change is measured against")
	root := fs.String("repo-root", ".", "the repository's top folder")
	goDir := fs.String("go-dir", "", "the module's folder (default <repo-root>/<go-prefix>)")
	prefix := fs.String("go-prefix", "z-nile/go", "the module's repository-relative folder")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, "goaffected: %v\n%s\n", err, usage)
		return 2
	}
	if *goDir == "" {
		*goDir = filepath.Join(*root, filepath.FromSlash(*prefix))
	}
	ctx := context.Background()
	changed := fs.Args()
	if len(changed) == 0 {
		changed = watchmap.ChangedFiles(ctx, *root, os.Environ(), *base)
	}
	g, err := goaffected.LoadGraph(ctx, *goDir, os.Environ())
	if err != nil {
		fmt.Fprintf(stderr, "goaffected: %v\n", err)
		return 1
	}
	r := goaffected.Select(g, *prefix, changed)
	if r.All {
		fmt.Fprintln(stdout, "./...")
		return 0
	}
	for _, p := range r.Packages {
		fmt.Fprintln(stdout, p)
	}
	return 0
}
