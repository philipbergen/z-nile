// Package replacefile is `zn replace-file [--] <dest> [<src>]` (c0524): it replaces the file at dest with the bytes of
// src, or of stdin, through fsx.ReplaceFileFromReader, so it never writes through a link that a spec swapped in. It
// replaces z-nile/lib/replace-file.pl. Relative paths are the caller's: the command never changes its folder.
package replacefile

import (
	"fmt"
	"io"
	"os"
	"strings"

	"znile/internal/fsx"
)

const usage = "usage: zn replace-file [--] <dest> [<src>]\n"

// Run replaces dest and is the exit code: 0 on success, 1 on a refusal or a failure (dest untouched), 2 on bad usage.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var pos []string
	for i, a := range args {
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if a == "-h" || a == "--help" {
			fmt.Fprint(stdout, usage)
			return 0
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			fmt.Fprintf(stderr, "replace-file: unknown option %s\n%s", a, usage)
			return 2
		}
		pos = append(pos, a)
	}
	if len(pos) < 1 || len(pos) > 2 || pos[0] == "" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	dest := pos[0]
	in := stdin
	if len(pos) == 2 {
		src := pos[1]
		st, err := os.Stat(src)
		switch {
		case err != nil:
			fmt.Fprintf(stderr, "replace-file: %s: cannot read %s: %v\n", dest, src, err)
			return 1
		case !st.Mode().IsRegular():
			fmt.Fprintf(stderr, "replace-file: %s: %s is not a regular file\n", dest, src)
			return 1
		}
		f, err := os.Open(src)
		if err != nil {
			fmt.Fprintf(stderr, "replace-file: %s: cannot read %s: %v\n", dest, src, err)
			return 1
		}
		defer f.Close()
		in = f
	}
	if err := fsx.ReplaceFileFromReader(dest, in, 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
