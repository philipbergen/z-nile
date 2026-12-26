// Black-box acceptance test for c0189 AC2: pure hooks.Plan, Redirects, BlobIDs, and IsOurs contract.
package hooks_test

import (
	"reflect"
	"strings"
	"testing"

	"znile/internal/cmd/hooks"
)

func TestAC2_HooksPlan(t *testing.T) {
	if hooks.ConfigKey != "core.hooksPath" {
		t.Fatalf("ConfigKey = %q, want core.hooksPath", hooks.ConfigKey)
	}
	if hooks.Name != "reference-transaction" {
		t.Fatalf("Name = %q, want reference-transaction", hooks.Name)
	}
	if hooks.Source != "z-nile/lib/repo-hooks/reference-transaction" {
		t.Fatalf("Source = %q", hooks.Source)
	}

	src := "#!/bin/sh\n" + hooks.Marker + "\necho ok\n"
	if !hooks.IsOurs(src) {
		t.Fatalf("IsOurs should accept exact marker line")
	}
	if hooks.IsOurs("#!/bin/sh\n# " + hooks.Marker + "\n") {
		t.Fatalf("IsOurs must match marker as a whole line")
	}

	// origin/main without hook yet -> none
	res := hooks.Plan(hooks.State{Dest: "/r/.git/hooks/reference-transaction", From: "origin/main", Source: ""})
	if res.Action != "none" || len(res.Problems) != 1 || !strings.Contains(res.Problems[0], "nothing to install or check") {
		t.Fatalf("missing origin/main hook: got %+v", res)
	}

	// ok
	res = hooks.Plan(hooks.State{
		Dest: "/r/.git/hooks/reference-transaction", From: "origin/main",
		Source: src, Kind: "file", Installed: src, Executable: true,
	})
	if res.Action != "ok" || len(res.Problems) != 0 {
		t.Fatalf("exact executable copy should be ok: got %+v", res)
	}

	// missing -> install
	res = hooks.Plan(hooks.State{
		Dest: "/r/.git/hooks/reference-transaction", From: "origin/main",
		Source: src, Kind: "absent",
	})
	if res.Action != "install" || len(res.Problems) != 1 || !strings.Contains(res.Problems[0], "is missing; run ./zn hooks") {
		t.Fatalf("absent hook: got %+v", res)
	}

	// older reviewed executable copy -> install + Older=true
	oldSrc := "#!/bin/sh\n" + hooks.Marker + "\necho old\n"
	res = hooks.Plan(hooks.State{
		Dest: "/r/.git/hooks/reference-transaction", From: "origin/main",
		Source: src, Kind: "file", Installed: oldSrc, Executable: true, Reviewed: true,
	})
	if res.Action != "install" || !res.Older || len(res.Problems) != 1 || !strings.Contains(res.Problems[0], "older reviewed copy") {
		t.Fatalf("older reviewed copy: got %+v", res)
	}

	// unknown file, link, directory, bad source, and redirect -> refuse collecting all problems
	res = hooks.Plan(hooks.State{
		Dest: "/r/.git/hooks/reference-transaction", From: "tree",
		Source: "#!/bin/sh\n", Kind: "link",
		Redirects: []hooks.Redirect{{Scope: "global", Path: "/elsewhere"}},
	})
	if res.Action != "refuse" || len(res.Problems) < 3 {
		t.Fatalf("multiple refusals should all be reported: got %+v", res)
	}

	// Redirects ignores command scope, keeps last effective value, drops own hooks folder.
	own := "/r/.git/hooks"
	got := hooks.Redirects("global\t/other\ncommand\t/fence\nlocal\t/override\n", own)
	want := []hooks.Redirect{{Scope: "local", Path: "/override"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Redirects = %+v, want %+v", got, want)
	}
	if got := hooks.Redirects("global\t/other\nlocal\t"+own+"\n", own); len(got) != 0 {
		t.Fatalf("local override back to own hooks folder should produce no redirect: got %+v", got)
	}

	// BlobIDs parses git log --raw --no-abbrev output and skips zero deletions.
	raw := ":100755 100755 0000000000000000000000000000000000000000 aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa A\tz-nile/lib/repo-hooks/reference-transaction\n" +
		":100755 000000 aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 0000000000000000000000000000000000000000 D\tz-nile/lib/repo-hooks/reference-transaction\n"
	ids := hooks.BlobIDs(raw)
	if !ids["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"] || ids["0000000000000000000000000000000000000000"] {
		t.Fatalf("BlobIDs = %+v", ids)
	}
}
