package trackerstate

import (
	"testing"
)

func TestC0135AC5(t *testing.T) {
	t.Parallel()
	r := newWNRepo(t)
	base := r.commit("", "seed", map[string]wnFile{
		"z-nile/projects.toml": {content: wnProjectsTOML},
		wnCounter:              {content: "issue 600 amber-walrus\nraft 100 amber-walrus\n"},
	})

	// Suffixed slugs (n >= 2) are accepted for all three automated watch-net slugs.
	wnWant(t, r, "slow-tier-red-2 accepted", r.commit(base, wnSubjSlowRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red-2", "Slow red 2")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
	}), true, "")
	wnWant(t, r, "suite-red-10 accepted", r.commit(base, wnSubjSuiteRed, map[string]wnFile{
		wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "suite-red-10", "Suite red 10")},
		wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckFull, mode: 0o755},
	}), true, "")
	wnWant(t, r, "extend watch-map-miss-2 and suite-red-3 accepted", r.commit(base, wnSubjExtend, map[string]wnFile{
		"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
		wnCounter:                            {content: "issue 602 amber-walrus\nraft 100 amber-walrus\n"},
		wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-map-miss-2", "Miss 2")},
		wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
		wnZRoot + "/issues/d0601/d0601.md":   {content: wnDefectDoc("d0601", "suite-red-3", "Suite red 3")},
		wnZRoot + "/issues/d0601/check.sh":   {content: wnStubCheckFull, mode: 0o755},
	}), true, "")

	// Invalid suffixes must be rejected across all three automated watch-net slugs.
	for _, bad := range []string{"0", "1", "02", "abc", "2-extra"} {
		wnWant(t, r, "slow-tier-red-"+bad+" rejected", r.commit(base, wnSubjSlowRed, map[string]wnFile{
			wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
			wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "slow-tier-red-"+bad, "Bad slow")},
			wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckSlow, mode: 0o755},
		}), false, "unsupported")
		wnWant(t, r, "suite-red-"+bad+" rejected", r.commit(base, wnSubjSuiteRed, map[string]wnFile{
			wnCounter:                          {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
			wnZRoot + "/issues/d0600/d0600.md": {content: wnDefectDoc("d0600", "suite-red-"+bad, "Bad suite")},
			wnZRoot + "/issues/d0600/check.sh": {content: wnStubCheckFull, mode: 0o755},
		}), false, "unsupported")
		wnWant(t, r, "watch-map-miss-"+bad+" rejected", r.commit(base, wnSubjExtend, map[string]wnFile{
			"z-nile/tests/tooling/new.watch.txt": {content: "z-nile/lib/x.sh\n"},
			wnCounter:                            {content: "issue 601 amber-walrus\nraft 100 amber-walrus\n"},
			wnZRoot + "/issues/c0600/c0600.md":   {content: wnChoreDoc("c0600", "watch-map-miss-"+bad, "Bad miss")},
			wnZRoot + "/issues/c0600/check.sh":   {content: wnStubCheckMapMiss, mode: 0o755},
		}), false, "unsupported")
	}
}
