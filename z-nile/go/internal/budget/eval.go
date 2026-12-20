package budget

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// State describes the current budget envelope state of a tributary.
type State string

const (
	// StateOK indicates spend is below the warning threshold and no earlier period awaits review.
	StateOK State = "ok"
	// StateWarn indicates spend has reached warn_pct of the envelope without yet spending it.
	StateWarn State = "warn"
	// StateWallSpent indicates the current period's spend has reached envelope_usd.
	StateWallSpent State = "wall-spent"
	// StateReview indicates an earlier period spent its envelope and has not been reviewed yet.
	StateReview State = "review"
)

// Status is the evaluated budget status of one tributary at a point in time.
type Status struct {
	Tributary      string  `json:"tributary"`
	Period         string  `json:"period"`
	PeriodKey      string  `json:"period_key"`
	TrippedPeriod  string  `json:"tripped_period,omitempty"`
	ReviewedPeriod string  `json:"reviewed_period,omitempty"`
	SpentUSD       float64 `json:"spent_usd"`
	EnvelopeUSD    float64 `json:"envelope_usd"`
	HardCapUSD     float64 `json:"hard_cap_usd"`
	WarnPct        int     `json:"warn_pct"`
	Pct            float64 `json:"pct"`
	BoardWarning   bool    `json:"board_warning"`
	State          State   `json:"state"`
	Blocked        bool    `json:"blocked"`
	Reason         string  `json:"reason,omitempty"`
}

func parsePeriodKey(kind, key string) ([2]int, error) {
	switch kind {
	case "weekly":
		m := weekKeyRe.FindStringSubmatch(key)
		if m == nil {
			return [2]int{}, fmt.Errorf("expected ISO week YYYY-Www")
		}
		y, _ := strconv.Atoi(m[1])
		w, _ := strconv.Atoi(m[2])
		if w < 1 || w > 53 {
			return [2]int{}, fmt.Errorf("ISO week %02d out of range 01..53", w)
		}
		return [2]int{y, w}, nil
	case "monthly":
		m := monthKeyRe.FindStringSubmatch(key)
		if m == nil {
			return [2]int{}, fmt.Errorf("expected UTC month YYYY-MM")
		}
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		if mo < 1 || mo > 12 {
			return [2]int{}, fmt.Errorf("month %02d out of range 01..12", mo)
		}
		return [2]int{y, mo}, nil
	default:
		return [2]int{}, fmt.Errorf("unknown period kind %q (expected weekly or monthly)", kind)
	}
}

// PeriodFor returns the period key and UTC [start, end) bounds containing t for kind ("weekly" or "monthly").
func PeriodFor(kind string, t time.Time) (key string, start, end time.Time, err error) {
	u := t.UTC()
	switch kind {
	case "weekly":
		y, w := u.ISOWeek()
		key = fmt.Sprintf("%04d-W%02d", y, w)
		wd := int(u.Weekday())
		if wd == 0 {
			wd = 7 // Sunday = 7 so Monday = 1
		}
		start = time.Date(u.Year(), u.Month(), u.Day()-(wd-1), 0, 0, 0, 0, time.UTC)
		end = start.AddDate(0, 0, 7)
		return key, start, end, nil
	case "monthly":
		key = fmt.Sprintf("%04d-%02d", u.Year(), u.Month())
		start = time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
		end = start.AddDate(0, 1, 0)
		return key, start, end, nil
	default:
		return "", time.Time{}, time.Time{}, fmt.Errorf("unknown period kind %q (expected weekly or monthly)", kind)
	}
}

// ComparePeriod compares two period keys of the given kind ("weekly" or "monthly"), returning -1, 0, or 1.
func ComparePeriod(kind, a, b string) (int, error) {
	pa, err := parsePeriodKey(kind, a)
	if err != nil {
		return 0, fmt.Errorf("period %q: %w", a, err)
	}
	pb, err := parsePeriodKey(kind, b)
	if err != nil {
		return 0, fmt.Errorf("period %q: %w", b, err)
	}
	if pa[0] != pb[0] {
		if pa[0] < pb[0] {
			return -1, nil
		}
		return 1, nil
	}
	if pa[1] != pb[1] {
		if pa[1] < pb[1] {
			return -1, nil
		}
		return 1, nil
	}
	return 0, nil
}

// Evaluate computes the budget Status of cfg from rows at time now.
func Evaluate(cfg TributaryConfig, rows []LedgerRow, now time.Time) (Status, error) {
	curKey, _, _, err := PeriodFor(cfg.Period, now)
	if err != nil {
		return Status{}, err
	}
	byPeriod := make(map[string]float64)
	for _, r := range rows {
		if r.Tributary != cfg.Name {
			continue
		}
		pKey, _, _, perr := PeriodFor(cfg.Period, r.When)
		if perr != nil {
			continue
		}
		byPeriod[pKey] += r.CostUSD
	}
	curSpent := byPeriod[curKey]
	pct := 0.0
	if cfg.EnvelopeUSD > 0 {
		pct = (curSpent / cfg.EnvelopeUSD) * 100.0
	}
	st := Status{
		Tributary:      cfg.Name,
		Period:         cfg.Period,
		PeriodKey:      curKey,
		ReviewedPeriod: cfg.ReviewedPeriod,
		SpentUSD:       curSpent,
		EnvelopeUSD:    cfg.EnvelopeUSD,
		HardCapUSD:     cfg.HardCapUSD,
		WarnPct:        cfg.WarnPct,
		Pct:            pct,
		BoardWarning:   cfg.BoardWarning,
		State:          StateOK,
	}

	// Check current period spend first: reviewed_period = P never bypasses period P's own envelope.
	if curSpent >= cfg.EnvelopeUSD {
		st.State = StateWallSpent
		st.TrippedPeriod = curKey
		st.Blocked = true
		st.Reason = fmt.Sprintf("tributary %s spent $%.2f / $%.2f in %s (review required; origin/main:%s)",
			cfg.Name, curSpent, cfg.EnvelopeUSD, curKey, ConfigPath)
		return st, nil
	}

	// Check earlier periods for any unreviewed envelope trip.
	var unreviewed string
	for pKey, sum := range byPeriod {
		if sum < cfg.EnvelopeUSD {
			continue
		}
		cmpCur, err := ComparePeriod(cfg.Period, pKey, curKey)
		if err != nil || cmpCur >= 0 {
			continue
		}
		reviewed := false
		if cfg.ReviewedPeriod != "" {
			if cmpRev, rerr := ComparePeriod(cfg.Period, cfg.ReviewedPeriod, pKey); rerr == nil && cmpRev >= 0 {
				reviewed = true
			}
		}
		if !reviewed {
			if unreviewed == "" {
				unreviewed = pKey
			} else if c, cerr := ComparePeriod(cfg.Period, pKey, unreviewed); cerr == nil && c > 0 {
				unreviewed = pKey
			}
		}
	}
	if unreviewed != "" {
		st.State = StateReview
		st.TrippedPeriod = unreviewed
		st.Blocked = true
		st.Reason = fmt.Sprintf("tributary %s spent $%.2f / $%.2f in earlier period %s and requires review (set reviewed_period = %q in origin/main:%s)",
			cfg.Name, byPeriod[unreviewed], cfg.EnvelopeUSD, unreviewed, unreviewed, ConfigPath)
		return st, nil
	}

	if cfg.WarnPct > 0 && pct >= float64(cfg.WarnPct) {
		st.State = StateWarn
	}
	return st, nil
}

// CheckStart evaluates every configured tributary in tributaries and reports whether any blocks starting work.
func CheckStart(cfg Config, rows []LedgerRow, tributaries []string, now time.Time) (blocked bool, reason string, statuses []Status) {
	if !cfg.Present || len(cfg.Tributaries) == 0 {
		return false, "", nil
	}
	seen := make(map[string]bool, len(tributaries))
	var reasons []string
	names := make([]string, 0, len(tributaries))
	for _, name := range tributaries {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if _, ok := cfg.Tributaries[name]; ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		tc := cfg.Tributaries[name]
		st, err := Evaluate(tc, rows, now)
		if err != nil {
			blocked = true
			reasons = append(reasons, fmt.Sprintf("tributary %s: %v (origin/main:%s)", name, err, ConfigPath))
			continue
		}
		statuses = append(statuses, st)
		if st.Blocked {
			blocked = true
			reasons = append(reasons, st.Reason)
		}
	}
	return blocked, strings.Join(reasons, "; "), statuses
}

// HardCapFor returns the lowest positive hard_cap_usd across the configured tributaries in tributaries.
func HardCapFor(cfg Config, tributaries []string) (capUSD float64, tributary string, ok bool) {
	if !cfg.Present || len(cfg.Tributaries) == 0 {
		return 0, "", false
	}
	seen := make(map[string]bool, len(tributaries))
	for _, name := range tributaries {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		tc, exists := cfg.Tributaries[name]
		if !exists || tc.HardCapUSD <= 0 {
			continue
		}
		if !ok || tc.HardCapUSD < capUSD || (tc.HardCapUSD == capUSD && name < tributary) {
			capUSD = tc.HardCapUSD
			tributary = name
			ok = true
		}
	}
	return capUSD, tributary, ok
}
