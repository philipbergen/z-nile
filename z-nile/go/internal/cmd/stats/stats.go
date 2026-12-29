package stats

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	st "znile/internal/stats"
)

// Run executes `./zn stats` and returns its CLI exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx)
	defer endSession()
	e := env.Normalized()

	var (
		measure    string
		divideBy   string
		sliceBy    string
		bucket     string
		rangeName  string
		fromDate   string
		toDate     string
		viewName   string
		saveName   string
		deleteName string
		wantJSON   bool
		wantRef    bool
		wantViews  bool
	)

	for i := 0; i < len(args); i++ {
		a := args[i]
		needVal := func(flagName string) (string, bool) {
			if i+1 >= len(args) {
				fmt.Fprintf(e.Stderr, "stats: %s requires a value\n", flagName)
				return "", false
			}
			i++
			return args[i], true
		}
		var ok bool
		switch a {
		case "--measure":
			if measure, ok = needVal(a); !ok {
				return 2
			}
		case "--divide-by":
			if divideBy, ok = needVal(a); !ok {
				return 2
			}
		case "--slice":
			if sliceBy, ok = needVal(a); !ok {
				return 2
			}
		case "--bucket":
			if bucket, ok = needVal(a); !ok {
				return 2
			}
		case "--range":
			if rangeName, ok = needVal(a); !ok {
				return 2
			}
		case "--from":
			if fromDate, ok = needVal(a); !ok {
				return 2
			}
		case "--to":
			if toDate, ok = needVal(a); !ok {
				return 2
			}
		case "--view":
			if viewName, ok = needVal(a); !ok {
				return 2
			}
		case "--save":
			if saveName, ok = needVal(a); !ok {
				return 2
			}
		case "--delete-view":
			if deleteName, ok = needVal(a); !ok {
				return 2
			}
		case "--json":
			wantJSON = true
		case "--refresh":
			wantRef = true
		case "--views":
			wantViews = true
		case "--help", "-h":
			fmt.Fprintln(e.Stdout, "usage: zn stats [--measure <m>] [--divide-by <d>] [--slice <s>] [--bucket <hour|day|week|month|year>] [--range <24h|7d|30d|90d|1y|all|week|month|quarter|half|year|6mo|12mo|ytd|2year|3year>] [--from <date>] [--to <date>] [--json] [--refresh] [--views] [--view <name>] [--save <name>] [--delete-view <name>]")
			return 0
		default:
			fmt.Fprintf(e.Stderr, "stats: unknown flag %q\n", a)
			return 2
		}
	}

	if wantRef {
		facts, err := RefreshFacts(ctx, e)
		if err != nil {
			fmt.Fprintf(e.Stderr, "stats: %v\n", err)
			return 1
		}
		if !wantViews && deleteName == "" && saveName == "" && viewName == "" && measure == "" && !wantJSON {
			fmt.Fprintf(e.Stdout, "stats: refreshed (%d steps, %d tickets)\n", len(facts.Steps), len(facts.Tickets))
			return 0
		}
	}

	if wantViews {
		views, err := LoadViews(e.RepoRoot, e.Environ)
		if err != nil {
			fmt.Fprintf(e.Stderr, "stats: %v\n", err)
			return 1
		}
		if wantJSON {
			b, _ := json.MarshalIndent(views, "", "  ")
			fmt.Fprintln(e.Stdout, string(b))
			return 0
		}
		if len(views) == 0 {
			fmt.Fprintln(e.Stdout, "(no saved views)")
			return 0
		}
		for _, v := range views {
			fmt.Fprintf(e.Stdout, "%s\t%s\t%s\t%s\t%s\t%s\n", v.Name, v.Measure, v.DivideBy, v.Slice, v.TimeBucket, v.Range)
		}
		return 0
	}

	if deleteName != "" {
		views, err := LoadViews(e.RepoRoot, e.Environ)
		if err != nil {
			fmt.Fprintf(e.Stderr, "stats: %v\n", err)
			return 1
		}
		next, err := st.DeleteView(views, deleteName)
		if err != nil {
			fmt.Fprintf(e.Stderr, "stats: %v\n", err)
			return 1
		}
		if err := SaveViews(ctx, e, next); err != nil {
			fmt.Fprintf(e.Stderr, "stats: %v\n", err)
			return 1
		}
		fmt.Fprintf(e.Stdout, "deleted saved view %s\n", deleteName)
		return 0
	}

	q := st.Query{
		Measure:    measure,
		DivideBy:   divideBy,
		Slice:      sliceBy,
		TimeBucket: bucket,
		Range:      rangeName,
		From:       fromDate,
		To:         toDate,
	}

	if viewName != "" {
		views, err := LoadViews(e.RepoRoot, e.Environ)
		if err != nil {
			fmt.Fprintf(e.Stderr, "stats: %v\n", err)
			return 1
		}
		found := false
		for _, v := range views {
			if strings.EqualFold(v.Name, viewName) {
				q = st.Query{
					Measure:    v.Measure,
					DivideBy:   v.DivideBy,
					Slice:      v.Slice,
					TimeBucket: v.TimeBucket,
					Range:      v.Range,
					From:       v.From,
					To:         v.To,
				}
				found = true
				break
			}
		}
		if !found {
			fmt.Fprintf(e.Stderr, "stats: saved view %q not found\n", viewName)
			return 1
		}
	}

	if saveName != "" {
		if q.Measure == "" {
			q.Measure = "tokens_total"
		}
		if q.DivideBy == "" {
			q.DivideBy = "none"
		}
		if q.Slice == "" {
			q.Slice = "stage"
		}
		if q.TimeBucket == "" {
			q.TimeBucket = "day"
		}
		if q.Range == "" {
			q.Range = "30d"
		}
		views, err := LoadViews(e.RepoRoot, e.Environ)
		if err != nil {
			fmt.Fprintf(e.Stderr, "stats: %v\n", err)
			return 1
		}
		next, err := st.UpsertView(views, st.SavedView{
			Name:       saveName,
			Measure:    q.Measure,
			DivideBy:   q.DivideBy,
			Slice:      q.Slice,
			TimeBucket: q.TimeBucket,
			Range:      q.Range,
			From:       q.From,
			To:         q.To,
		})
		if err != nil {
			fmt.Fprintf(e.Stderr, "stats: %v\n", err)
			return 1
		}
		if err := SaveViews(ctx, e, next); err != nil {
			fmt.Fprintf(e.Stderr, "stats: %v\n", err)
			return 1
		}
	}

	facts, err := Collect(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		fmt.Fprintf(e.Stderr, "stats: %v\n", err)
		return 1
	}
	res, err := st.QueryFacts(facts, q)
	if err != nil {
		fmt.Fprintf(e.Stderr, "stats: %v\n", err)
		return 1
	}

	if wantJSON {
		b, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			fmt.Fprintf(e.Stderr, "stats: %v\n", err)
			return 1
		}
		fmt.Fprintln(e.Stdout, string(b))
		return 0
	}

	title := fmt.Sprintf("stats: %s (%s) by %s [%s]", res.Measure, res.Unit, res.Slice, res.Range)
	if res.ListPriceLabel != "" {
		title += " — " + res.ListPriceLabel
	}
	fmt.Fprintln(e.Stdout, title)
	if res.Total != nil {
		fmt.Fprintf(e.Stdout, "total: %.4f (first-pass: %.4f, rework: %.4f [review-finding: %.4f, send-back: %.4f, defect: %.4f])\n",
			*res.Total, res.FirstPass, res.Rework.Total, res.Rework.ReviewFinding, res.Rework.SendBack, res.Rework.Defect)
	} else {
		fmt.Fprintln(e.Stdout, "total: n/a")
	}
	if res.CacheHitPct != nil {
		fmt.Fprintf(e.Stdout, "cache_hit_pct: %.2f%%\n", *res.CacheHitPct)
	}
	for _, r := range res.Rows {
		val := "n/a"
		if r.Value != nil {
			val = fmt.Sprintf("%.4f", *r.Value)
		}
		fmt.Fprintf(e.Stdout, "  %s\t%s\n", r.Key, val)
	}
	return 0
}
