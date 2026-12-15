// Command sigguard runs static signal-safety AST checks over a Go module directory.
package main

import (
	"fmt"
	"os"

	"znile/internal/sigguard"
)

func main() {
	dir := "."
	if len(os.Args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: sigguard [dir]")
		os.Exit(2)
	}
	if len(os.Args) == 2 {
		dir = os.Args[1]
	}
	vs, err := sigguard.CheckDir(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sigguard: %v\n", err)
		os.Exit(1)
	}
	if len(vs) > 0 {
		for _, v := range vs {
			fmt.Fprintf(os.Stderr, "%s:%d: %s: %s\n", v.File, v.Line, v.Rule, v.Message)
		}
		os.Exit(1)
	}
}
