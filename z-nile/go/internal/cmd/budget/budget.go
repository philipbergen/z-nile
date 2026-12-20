// Package budget implements the read-only `./zn budget [<tributary>]` command.
package budget

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"znile/internal/budget"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
)

// Run executes `./zn budget [<tributary>]` and returns its exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx)
	defer endSession()
	e := env.Normalized()

	var pos []string
	for _, a := range args {
		if a == "--help" || a == "-h" {
			fmt.Fprintln(e.Stdout, "usage: ./zn budget [<tributary>]")
			return 0
		}
		if strings.HasPrefix(a, "-") {
			fmt.Fprintf(e.Stderr, "budget: unknown flag %q\nusage: ./zn budget [<tributary>]\n", a)
			return 2
		}
		pos = append(pos, a)
	}
	if len(pos) > 1 {
		fmt.Fprintln(e.Stderr, "usage: ./zn budget [<tributary>]")
		return 2
	}

	cfg, err := budget.ReadOriginConfig(ctx, e.RepoRoot, e.Environ, "origin/main")
	if err != nil {
		fmt.Fprintf(e.Stderr, "budget: %s\n", err.Error())
		return 1
	}
	if !cfg.Present || len(cfg.Tributaries) == 0 {
		if len(pos) == 1 {
			fmt.Fprintf(e.Stderr, "budget: tributary %q is not configured (origin/main:%s absent)\n", pos[0], budget.ConfigPath)
			return 1
		}
		fmt.Fprintln(e.Stdout, "budgets: none configured")
		return 0
	}

	rows, err := budget.ReadLedger(ctx, e.RepoRoot, e.Environ, true)
	if err != nil {
		fmt.Fprintf(e.Stderr, "budget: cannot read ledger: %v\n", err)
		return 1
	}

	names := make([]string, 0, len(cfg.Tributaries))
	if len(pos) == 1 {
		if _, ok := cfg.Tributaries[pos[0]]; !ok {
			fmt.Fprintf(e.Stderr, "budget: tributary %q is not configured in origin/main:%s\n", pos[0], budget.ConfigPath)
			return 1
		}
		names = append(names, pos[0])
	} else {
		for name := range cfg.Tributaries {
			names = append(names, name)
		}
		sort.Strings(names)
	}

	now := time.Now().UTC()
	for _, name := range names {
		tc := cfg.Tributaries[name]
		st, eerr := budget.Evaluate(tc, rows, now)
		if eerr != nil {
			fmt.Fprintf(e.Stderr, "budget: %s: %v\n", name, eerr)
			return 1
		}
		line := fmt.Sprintf("%s %s %s $%.2f / $%.2f (%.0f%%) hard_cap=$%.2f state=%s",
			st.Tributary, st.Period, st.PeriodKey, st.SpentUSD, st.EnvelopeUSD, st.Pct, st.HardCapUSD, st.State)
		if st.Reason != "" {
			line += " " + st.Reason
		}
		fmt.Fprintln(e.Stdout, line)
	}
	return 0
}
