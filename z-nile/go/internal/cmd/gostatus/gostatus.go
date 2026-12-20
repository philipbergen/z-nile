// Package gostatus is `zn go-status`: which commands are Go, how much engine Luau is left and which specs still reach it.
// It ports z-nile/engine/goreach.luau, the analyzer reach-check shares, and z-nile/engine/gostatus.luau.
package gostatus

import (
	"context"
	"fmt"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
)

// Format prints the report as plain text.
func Format(res AnalysisResult) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	inGo := 0
	for _, c := range res.Commands {
		if c.Form == "Go" {
			inGo++
		}
	}
	line("Commands (%d Go, %d Luau):", inGo, len(res.Commands)-inGo)
	for _, c := range res.Commands {
		note := ""
		if c.Note != "" {
			note = "  (" + c.Note + ")"
		}
		line("%s  %s%s", c.Name, c.Form, note)
	}

	line("\nEngine Luau lines:")
	var all LineCount
	for _, c := range res.LineCounts {
		all.Files += c.Files
		all.Lines += c.Lines
		line("%s  %d lines (%d files)", c.Dir, c.Lines, c.Files)
	}
	line("total  %d lines (%d files)", all.Lines, all.Files)

	line("\nSpecs reaching engine Luau:")
	tree := func(t TreeCounts) {
		line("%s  total=%d  reaching=%d  naming=%d  through-helper=%d  clean=%d",
			t.Name, t.Total, t.Reaching, t.Naming, t.ThroughHelper, t.Clean)
	}
	sum := TreeCounts{Name: "total"}
	for _, t := range res.Trees {
		sum.Total += t.Total
		sum.Reaching += t.Reaching
		sum.Naming += t.Naming
		sum.ThroughHelper += t.ThroughHelper
		sum.Clean += t.Clean
		tree(t)
	}
	tree(sum)

	helpers := func(title string, list []HelperEntry) {
		line("\n%s (%d):", title, len(list))
		for _, h := range list {
			line("%s: %s", h.File, strings.Join(h.Modules, ", "))
		}
	}
	helpers("Helpers naming engine Luau", res.NamingHelpers)
	if len(res.NamingHelpers) == 0 {
		line("(none)")
	}
	if len(res.ThroughHelpers) > 0 {
		helpers("Helpers reaching engine Luau through another helper", res.ThroughHelpers)
	}
	return b.String()
}

// Run prints the report of the repository it stands in. It takes no argument.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if len(args) > 0 {
		fmt.Fprintln(e.Stderr, "usage: ./zn go-status")
		return 1
	}
	res, err := LoadEnv(ctx, e.Environ, e.RepoRoot, "")
	if err != nil {
		fmt.Fprintf(e.Stderr, "tracker go-status: %v\n", err)
		return 1
	}
	fmt.Fprint(e.Stdout, Format(res))
	return 0
}
