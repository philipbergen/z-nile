// Package locallimit is `zn local-limit`: no Luau file may hold more column-0 `local` lines than Luau has registers for.
// It ports z-nile/local-limit.luau and z-nile/lib/locallimit.luau.
package locallimit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"znile/internal/cmd/guardutil"
	"znile/internal/watchmap"
)

// Max is the most lines starting with local a file may have when --max does not say.
const Max = 150

var (
	localLine = regexp.MustCompile(`(?m)^local[ \t\r\v\f]`)
	digits    = regexp.MustCompile(`^\d+$`)
)

// Count is how many lines of text start with `local` and white space in column 0.
func Count(text string) int { return len(localLine.FindAllStringIndex(text, -1)) }

func parse(args []string) (dir string, limit int, err error) {
	dir, limit = "z-nile/engine", Max
	flag := ""
	for _, a := range args {
		switch {
		case flag == "--dir":
			dir, flag = a, ""
		case flag == "--max":
			n, err := strconv.Atoi(a)
			if !digits.MatchString(a) || n < 1 || err != nil && !errors.Is(err, strconv.ErrRange) {
				return "", 0, fmt.Errorf("bad --max value: %s", a)
			}
			limit, flag = n, "" // a value past the largest int is the largest int: no file reaches it
		case a == "--":
		case a == "--dir" || a == "--max":
			flag = a
		default:
			return "", 0, fmt.Errorf("unknown argument: %s", a)
		}
	}
	if flag != "" {
		return "", 0, fmt.Errorf("missing value for %s", flag)
	}
	return dir, limit, nil
}

// Run names each file over the limit and returns 1; 2 when the command line or the folder gives it nothing to count.
func Run(_ context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	usage := func(msg string) int {
		fmt.Fprintf(e.Stderr, "local-limit: %s\n", msg)
		return 2
	}
	dir, limit, err := parse(args)
	if err != nil {
		return usage(err.Error())
	}
	at := dir
	if !filepath.IsAbs(at) {
		at = filepath.Join(e.RepoRoot, e.RelCwd, dir)
	}
	if !guardutil.IsDir(at) {
		return usage("no .luau files under " + dir)
	}
	files := watchmap.ListLuau(at, ".")
	if len(files) == 0 {
		return usage("no .luau files under " + dir)
	}
	code := 0
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(at, file))
		if err != nil {
			return usage(err.Error())
		}
		if n := Count(string(raw)); n > limit {
			fmt.Fprintf(e.Stderr, "%s/%s: %d lines start with local (limit %d)\n", dir, file, n, limit)
			code = 1
		}
	}
	return code
}
