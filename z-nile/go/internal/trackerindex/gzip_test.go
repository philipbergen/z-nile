package trackerindex

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"znile/internal/gittest"
	"znile/internal/live"
	"znile/internal/statebus"
	"znile/internal/stats"
)

func gunzipPayload(t *testing.T, gz []byte) []byte {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer r.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("gunzip read: %v", err)
	}
	return out
}

func TestPreGzipDeterminismAndWeakETag(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want string
	}{
		{in: "", want: ""},
		{in: "   ", want: ""},
		{in: `W/"idx-abc123"`, want: `W/"idx-abc123-gzip"`},
		{in: `"idx-abc123"`, want: `W/"idx-abc123-gzip"`},
		{in: `idx-abc123`, want: `W/"idx-abc123-gzip"`},
		{in: ` W/"stats-deadbeef" `, want: `W/"stats-deadbeef-gzip"`},
	}
	for _, tc := range cases {
		if got := gzipWeakETag(tc.in); got != tc.want {
			t.Errorf("gzipWeakETag(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	body := []byte(`{"state":"ok","items":["alpha","alpha","alpha","beta","beta"]}`)
	p1 := preGzip(body, `W/"idx-1234"`)
	p2 := preGzip(body, `W/"idx-1234"`)
	if !bytes.Equal(p1.Body, body) {
		t.Fatalf("Body mismatch")
	}
	if p1.ETag != `W/"idx-1234"` {
		t.Fatalf("ETag = %q, want W/\"idx-1234\"", p1.ETag)
	}
	if p1.GzipETag != `W/"idx-1234-gzip"` {
		t.Fatalf("GzipETag = %q, want W/\"idx-1234-gzip\"", p1.GzipETag)
	}
	if p1.GzipETag == p1.ETag {
		t.Fatalf("GzipETag must differ from plain ETag")
	}
	if len(p1.GzipBody) == 0 {
		t.Fatalf("GzipBody is empty")
	}
	if !bytes.Equal(p1.GzipBody, p2.GzipBody) {
		t.Fatalf("preGzip is not deterministic across identical calls")
	}
	if got := gunzipPayload(t, p1.GzipBody); !bytes.Equal(got, body) {
		t.Fatalf("gunzip(GzipBody) = %q, want %q", got, body)
	}

	// Verify gzip header ModTime is zero for determinism.
	r, err := gzip.NewReader(bytes.NewReader(p1.GzipBody))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if !r.Header.ModTime.IsZero() && r.Header.ModTime.Unix() != 0 {
		t.Errorf("gzip Header.ModTime = %v, want zero", r.Header.ModTime)
	}
}

func setupGzipTestRepo(t *testing.T) (string, []string) {
	t.Helper()
	env := gittest.Env(t)
	repo := t.TempDir()
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")
	writeFile := func(rel, content string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")
	writeFile(".trackers/z-nile/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Item v1\nslug: item-v1\ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Item v1\n\n## Problem\nProblem text.\n")
	writeFile(".trackers/z-nile/issues/f0010/explainer.html",
		"<!doctype html><html><body><h1>f0010 explainer</h1></body></html>")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	return repo, env
}

func TestEncodedFastCachingAndCounters(t *testing.T) {
	t.Parallel()
	repo, env := setupGzipTestRepo(t)
	core := live.New(live.Config{Host: "host-a"})
	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	idx := New(Config{RepoRoot: repo, Env: env, LiveCore: core, Bus: bus})
	defer idx.Close()

	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("warm Get: %v", err)
	}

	// First calls warm all 5 encoded views.
	u1, stU, okU := idx.UnitsEncodedFast()
	if !okU || stU != IndexFresh || len(u1.GzipBody) == 0 || u1.ETag == u1.GzipETag {
		t.Fatalf("UnitsEncodedFast: ok=%v st=%q etag=%q gz=%q", okU, stU, u1.ETag, u1.GzipETag)
	}
	t1, stT, okT := idx.ThemesEncodedFast()
	if !okT || stT != IndexFresh || len(t1.GzipBody) == 0 || t1.ETag == t1.GzipETag {
		t.Fatalf("ThemesEncodedFast: ok=%v st=%q etag=%q gz=%q", okT, stT, t1.ETag, t1.GzipETag)
	}
	a1, stA, okA := idx.ApprovalsEncodedFast()
	if !okA || stA != IndexFresh || len(a1.GzipBody) == 0 || a1.ETag == a1.GzipETag {
		t.Fatalf("ApprovalsEncodedFast: ok=%v st=%q etag=%q gz=%q", okA, stA, a1.ETag, a1.GzipETag)
	}
	i1, stI, okI := idx.ItemEncodedFast("f0010")
	if !okI || stI != IndexFresh || len(i1.GzipBody) == 0 || i1.ETag == i1.GzipETag {
		t.Fatalf("ItemEncodedFast: ok=%v st=%q etag=%q gz=%q", okI, stI, i1.ETag, i1.GzipETag)
	}
	e1, stE, okE := idx.ExplainerEncodedFast("f0010")
	if !okE || stE != IndexFresh || len(e1.GzipBody) == 0 || e1.ETag == e1.GzipETag {
		t.Fatalf("ExplainerEncodedFast: ok=%v st=%q etag=%q gz=%q", okE, stE, e1.ETag, e1.GzipETag)
	}

	// Verify gunzip matches plain body for all 5.
	for name, p := range map[string]EncodedPayload{"units": u1, "themes": t1, "approvals": a1, "item": i1, "explainer": e1} {
		if !bytes.Equal(gunzipPayload(t, p.GzipBody), p.Body) {
			t.Errorf("%s gunzipped body != plain body", name)
		}
	}

	warmStats := idx.Stats()
	if warmStats.ViewEncodes < 4 || warmStats.GzipEncodes < 5 {
		t.Fatalf("unexpected warm counters: view=%d gzip=%d", warmStats.ViewEncodes, warmStats.GzipEncodes)
	}

	// Repeated calls on the same snapshot must incur 0 additional encodes or gzips.
	for n := 0; n < 3; n++ {
		_, _, _ = idx.UnitsEncodedFast()
		_, _, _ = idx.ThemesEncodedFast()
		_, _, _ = idx.ApprovalsEncodedFast()
		_, _, _ = idx.ItemEncodedFast("f0010")
		_, _, _ = idx.ExplainerEncodedFast("f0010")
	}
	afterStats := idx.Stats()
	if afterStats.ViewEncodes != warmStats.ViewEncodes || afterStats.GzipEncodes != warmStats.GzipEncodes {
		t.Fatalf("cache hits incremented counters: (%d,%d) -> (%d,%d)",
			warmStats.ViewEncodes, warmStats.GzipEncodes, afterStats.ViewEncodes, afterStats.GzipEncodes)
	}

	// Dispatch questions memoization: add a dispatch questions.md file and verify repeated calls incur 0 extra gzips.
	qDir := filepath.Join(repo, ".cache", "dispatch", "f0010")
	if err := os.MkdirAll(qDir, 0o755); err != nil {
		t.Fatal(err)
	}
	qPath := filepath.Join(qDir, "questions.md")
	if err := os.WriteFile(qPath, []byte("## Q1\nPick one.\n- A: one\n- B: two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ad1, _, okAD1 := idx.ApprovalsEncodedFast()
	if !okAD1 || len(ad1.GzipBody) == 0 || ad1.ETag == a1.ETag {
		t.Fatalf("ApprovalsEncodedFast with dispatch question: ok=%v etag=%q (base=%q)", okAD1, ad1.ETag, a1.ETag)
	}
	beforeDispatchHit := idx.Stats()
	ad2, _, okAD2 := idx.ApprovalsEncodedFast()
	if !okAD2 || ad2.ETag != ad1.ETag || !bytes.Equal(ad2.GzipBody, ad1.GzipBody) {
		t.Fatalf("ApprovalsEncodedFast dispatch cache miss on unchanged questions")
	}
	afterDispatchHit := idx.Stats()
	if afterDispatchHit.ViewEncodes != beforeDispatchHit.ViewEncodes || afterDispatchHit.GzipEncodes != beforeDispatchHit.GzipEncodes {
		t.Fatalf("unchanged dispatch questions re-encoded/re-gzipped: (%d,%d) -> (%d,%d)",
			beforeDispatchHit.ViewEncodes, beforeDispatchHit.GzipEncodes, afterDispatchHit.ViewEncodes, afterDispatchHit.GzipEncodes)
	}

	// Updating dispatch questions.md invalidates the memoized dispatch payload.
	if err := os.WriteFile(qPath, []byte("## Q1\nPick one updated.\n- A: one\n- B: two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ad3, _, okAD3 := idx.ApprovalsEncodedFast()
	if !okAD3 || ad3.ETag == ad1.ETag {
		t.Fatalf("updated dispatch questions did not advance ETag: %q", ad3.ETag)
	}

	// A live poke (e.g., POST /api/stats/views) that leaves MainCommitSHA, TrackerTreeSHA,
	// and SpendRefSHA unchanged must preserve StatsJSONFast's ETag across overlay rebuilds.
	_, statsTagBefore, _, okS1 := idx.StatsJSONFast()
	if !okS1 || statsTagBefore == "" {
		t.Fatalf("StatsJSONFast before poke: ok=%v tag=%q", okS1, statsTagBefore)
	}
	core.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "stats-views"})
	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("overlay Get after poke: %v", err)
	}
	_, statsTagAfter, _, okS2 := idx.StatsJSONFast()
	if !okS2 || statsTagAfter != statsTagBefore {
		t.Fatalf("StatsJSONFast ETag changed across live poke: %q -> %q", statsTagBefore, statsTagAfter)
	}
}

func TestStatsOverlayLazinessAndBusSpendPreservation(t *testing.T) {
	t.Parallel()
	repo, env := setupGzipTestRepo(t)
	ctx := context.Background()
	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	row := statebus.SpendHeader + "\n2026-12-06 10:00\tbuild f0010\t20\t5\tbuild\t500\tclaude-opus-4-6\t10.000\t1.000\t5.000\t\t\t\t300\t200\t0\t0.100000\tfirst-pass\taabbccddeeff\tclaude\tw1\theavy\n"
	if _, err := bus.AppendLocalSpend(ctx, map[string]map[string]string{"f0010": {"host-a": row}}, "seed bus spend"); err != nil {
		t.Fatalf("AppendLocalSpend: %v", err)
	}

	core := live.New(live.Config{Host: "host-a"})
	idx := New(Config{RepoRoot: repo, Env: env, LiveCore: core, Bus: bus})
	defer idx.Close()

	// 1. Cold full rebuild must stay lazy (statsCached == nil) until StatsJSONFast is requested.
	snap1, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatalf("cold Get: %v", err)
	}
	if snap1.statsCached.Load() != nil {
		t.Fatalf("cold full rebuild eagerly computed statsCached")
	}

	// 2. A live poke when /api/stats has never been requested must NOT eagerly compute stats.
	core.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "stats-views"})
	snap2, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatalf("lazy overlay Get: %v", err)
	}
	if snap2.statsCached.Load() != nil {
		t.Fatalf("overlay rebuild eagerly computed statsCached when /api/stats was never requested")
	}

	assertHasBusSpend := func(label string, body []byte) {
		t.Helper()
		var facts stats.StatsFacts
		if err := json.Unmarshal(body, &facts); err != nil {
			t.Fatalf("%s unmarshal stats: %v", label, err)
		}
		for _, sr := range facts.Steps {
			if sr.TicketID == "f0010" && sr.ReworkKind == stats.ReworkFirstPass && sr.TokensTotal == 500 {
				return
			}
		}
		t.Fatalf("%s missing f0010 first-pass 500-token BusSpend row in %+v", label, facts.Steps)
	}

	// 3. Cold StatsJSONFast must include f0010's BusSpend row.
	body1, tag1, _, ok1 := idx.StatsJSONFast()
	if !ok1 || tag1 == "" {
		t.Fatalf("StatsJSONFast cold: ok=%v tag=%q", ok1, tag1)
	}
	assertHasBusSpend("cold full rebuild", body1)

	// 4. Once warmed, concurrent StatsJSONFast readers + live pokes preserve statsETag and BusSpend under -race.
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_, tag, _, ok := idx.StatsJSONFast()
					if !ok || tag != tag1 {
						t.Errorf("concurrent StatsJSONFast tag = %q (ok=%v), want %q", tag, ok, tag1)
						return
					}
				}
			}
		}()
	}
	for i := 0; i < 3; i++ {
		core.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "stats-views"})
		if _, _, err := idx.Get(ctx); err != nil {
			close(stop)
			wg.Wait()
			t.Fatalf("overlay Get %d: %v", i, err)
		}
	}
	close(stop)
	wg.Wait()

	body2, tag2, _, ok2 := idx.StatsJSONFast()
	if !ok2 || tag2 != tag1 {
		t.Fatalf("after warm poke: tag=%q, want %q", tag2, tag1)
	}
	assertHasBusSpend("warm overlay poke", body2)

	// 5. Incremental rebuild (new commit touching f0010.md) must also include BusSpend and advance ETag.
	docPath := filepath.Join(repo, ".trackers", "z-nile", "issues", "f0010", "f0010.md")
	if err := os.WriteFile(docPath, []byte("---\nid: f0010\ntype: feature\ntitle: Item v2\nslug: item-v2\ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Item v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "update f0010")
	snap3, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatalf("incremental Get: %v", err)
	}
	if snap3.statsCached.Load() != nil {
		t.Fatalf("incremental rebuild eagerly computed statsCached")
	}
	body3, tag3, _, ok3 := idx.StatsJSONFast()
	if !ok3 || tag3 == tag1 {
		t.Fatalf("incremental StatsJSONFast: ok=%v tag=%q (old=%q)", ok3, tag3, tag1)
	}
	assertHasBusSpend("incremental rebuild", body3)
}
