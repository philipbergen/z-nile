--!strict
-- c0520 AC2: z-nile/go/internal/frontmatter and z-nile/go/internal/store parse and serialize YAML frontmatter
-- losslessly and resolve issue/raft records under .trackers/<proj>/{issues,rafts} matching z-nile/engine/store.luau.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local FRONTMATTER_ACCEPTANCE_GO = [==[
package frontmatter_test

import (
	"reflect"
	"strings"
	"testing"

	"znile/internal/frontmatter"
)

func TestC0520FrontmatterRoundTripAndMutations(t *testing.T) {
	orig := strings.Join([]string{
		"---",
		"id: c0520",
		"type: chore",
		"# keep comment line",
		"title: Status: keep body and title untouched",
		"slug: go-core-foundations",
		"designed-by: claude-opus-5-5",
		"raft: ",
		"depends_on: [c0441, c0447]",
		"status: new-toucan-indigo-lynx",
		"---",
		"",
		"# c0520: Go core foundations",
		"",
		"status: body-line-must-not-change",
		"",
	}, "\n")

	doc, err := frontmatter.Parse(orig)
	if err != nil {
		t.Fatalf("Parse valid doc: %v", err)
	}
	if got := doc.Format(); got != orig {
		t.Fatalf("round-trip mismatch:\ngot:\n%q\nwant:\n%q", got, orig)
	}
	if got := string(doc.Bytes()); got != orig {
		t.Fatalf("Bytes() mismatch")
	}
	if v, ok := doc.Get("designed-by"); !ok || v != "claude-opus-5-5" {
		t.Fatalf("Get(designed-by) = %q, %v", v, ok)
	}
	if v, ok := doc.Get("raft"); !ok || v != "" {
		t.Fatalf("Get(raft) = %q, %v", v, ok)
	}

	// Set existing key preserves order, comments, and body
	if err := doc.Set("status", "preparing-quiet-copper-falcon"); err != nil {
		t.Fatalf("Set(status): %v", err)
	}
	if !strings.Contains(doc.Format(), "status: preparing-quiet-copper-falcon\n---") {
		t.Fatalf("status not updated in place:\n%s", doc.Format())
	}
	if !strings.Contains(doc.Format(), "status: body-line-must-not-change") {
		t.Fatalf("body line was corrupted:\n%s", doc.Format())
	}
	if !strings.Contains(doc.Format(), "# keep comment line\n") {
		t.Fatalf("comment line was dropped:\n%s", doc.Format())
	}

	// Set new key appends at end of frontmatter
	if err := doc.Set("risk", "risky"); err != nil {
		t.Fatalf("Set(risk): %v", err)
	}
	if !strings.Contains(doc.Format(), "status: preparing-quiet-copper-falcon\nrisk: risky\n---") {
		t.Fatalf("new key not appended before closing fence:\n%s", doc.Format())
	}

	// Delete key
	if !doc.Delete("risk") || doc.Delete("risk") {
		t.Fatalf("Delete(risk) returned unexpected bool")
	}
	if _, ok := doc.Get("risk"); ok {
		t.Fatalf("deleted key still present")
	}

	// SetField anchored convenience
	updated, err := frontmatter.SetField(orig, "status", "prepared-brisk-amber-otter")
	if err != nil {
		t.Fatalf("SetField: %v", err)
	}
	if !strings.Contains(updated, "title: Status: keep body and title untouched\n") {
		t.Fatalf("SetField touched title")
	}
	if !strings.Contains(updated, "status: body-line-must-not-change\n") {
		t.Fatalf("SetField touched body")
	}

	// IDList / FormatIDList
	ids := frontmatter.IDList("[f0010, d0020, c0030, R0040]")
	if !reflect.DeepEqual(ids, []string{"f0010", "d0020", "c0030", "R0040"}) {
		t.Fatalf("IDList = %v", ids)
	}
	if got := frontmatter.FormatIDList(ids); got != "[f0010, d0020, c0030, R0040]" {
		t.Fatalf("FormatIDList = %q", got)
	}

	// Malformed inputs
	badInputs := []struct {
		name string
		text string
	}{
		{"no-fence", "id: c0010\n"},
		{"unclosed", "---\nid: c0010\nslug: a\n"},
		{"empty-block", "---\n---\nbody\n"},
		{"crlf-fence", "---\r\nid: c0010\r\n---\r\n"},
		{"interior-cr", "---\nid: c0010\r\n---\n"},
		{"blank-line", "---\nid: c0010\n\nslug: a\n---\n"},
		{"dup-key", "---\nid: c0010\nid: c0011\n---\n"},
		{"malformed-line", "---\nid: c0010\nnot a key value line\n---\n"},
	}
	for _, tc := range badInputs {
		if _, err := frontmatter.Parse(tc.text); err == nil {
			t.Errorf("Parse(%s) succeeded, want error", tc.name)
		}
	}

	// Invalid Set key / value
	if err := doc.Set("bad key", "x"); err == nil {
		t.Errorf("Set invalid key succeeded")
	}
	if err := doc.Set("status", "line1\nline2"); err == nil {
		t.Errorf("Set multiline value succeeded")
	}
}
]==]

local STORE_ACCEPTANCE_GO = [==[
package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"znile/internal/store"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestC0520StoreLookupListAndErrors(t *testing.T) {
	if !store.IsIssueID("f0010") || !store.IsIssueID("d0020") || !store.IsIssueID("c0030") {
		t.Fatal("IsIssueID false for valid IDs")
	}
	if store.IsIssueID("R0010") || store.IsIssueID("c010") || store.IsIssueID("x0010") {
		t.Fatal("IsIssueID true for invalid IDs")
	}
	if !store.IsRaftID("R0010") || store.IsRaftID("f0010") || store.IsRaftID("R010") {
		t.Fatal("IsRaftID mismatch")
	}
	if _, err := store.KindOf("bad99"); err == nil || !strings.Contains(err.Error(), "not a tracker id") {
		t.Fatalf("KindOf(bad99) = %v", err)
	}
	if store.FormatID("c", 7) != "c0007" {
		t.Fatalf("FormatID = %q", store.FormatID("c", 7))
	}

	base := t.TempDir()
	writeFile(t, base, "z-nile/projects.toml", `
[[project]]
name = "pickman"
root = ".trackers/pickman"

[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`)
	writeFile(t, base, ".trackers/pickman/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\nslug: maze\nraft: R0010\n---\n\n# f0010\n")
	writeFile(t, base, ".trackers/z-nile/issues/active/c0020/c0020.md", "---\nid: c0020\ntype: chore\nslug: gate\nraft: R0010\n---\n\n# c0020\n")
	writeFile(t, base, ".trackers/z-nile/issues/done/d0005/d0005.md", "---\nid: d0005\ntype: defect\nslug: bug\nraft: \n---\n\n# d0005\n")
	writeFile(t, base, ".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\nslug: wave\nissues: [f0010, c0020]\n---\n\n# R0010\n")

	tr, err := store.OpenTracker(base)
	if err != nil {
		t.Fatalf("OpenTracker: %v", err)
	}

	// Find & Get across roots and lifecycle states
	it1, err := tr.Get("c0020")
	if err != nil {
		t.Fatalf("Get(c0020): %v", err)
	}
	if it1.Kind != store.KindIssue || it1.State != store.StateActive || it1.Slug != "gate" || it1.Root != ".trackers/z-nile" || it1.Dir != ".trackers/z-nile/issues/active/c0020" {
		t.Fatalf("Get(c0020) = %+v", it1)
	}
	if none, err := tr.Find("f9999"); err != nil || none != nil {
		t.Fatalf("Find(f9999) = %+v, %v", none, err)
	}
	if _, err := tr.Get("f9999"); err == nil || !strings.Contains(err.Error(), "no such tracker item: f9999") {
		t.Fatalf("Get(f9999) err = %v", err)
	}

	// All sorted by ID
	issues, err := tr.All(store.KindIssue)
	if err != nil {
		t.Fatalf("All(issue): %v", err)
	}
	var ids []string
	for _, it := range issues {
		ids = append(ids, it.ID)
	}
	if !reflect.DeepEqual(ids, []string{"c0020", "d0005", "f0010"}) {
		t.Fatalf("All(issue) IDs = %v", ids)
	}

	// Members, TypeOf, NextNumber, NextAbove, SetFront
	members, err := tr.Members("R0010")
	if err != nil {
		t.Fatalf("Members(R0010): %v", err)
	}
	if len(members) != 2 || members[0].ID != "c0020" || members[1].ID != "f0010" {
		t.Fatalf("Members(R0010) = %+v", members)
	}
	raft, err := tr.Get("R0010")
	if err != nil {
		t.Fatalf("Get(R0010): %v", err)
	}
	if typ, err := tr.TypeOf(*raft); err != nil || typ != "chore" {
		t.Fatalf("TypeOf(R0010) = %q, %v", typ, err)
	}
	if nextN, err := tr.NextNumber(store.KindIssue, []string{"c0025"}); err != nil || nextN != 30 {
		t.Fatalf("NextNumber = %d, %v (want 30)", nextN, err)
	}
	if nextA, err := tr.NextAbove(store.KindIssue, []string{"c0025", "R0099"}); err != nil || nextA != 26 {
		t.Fatalf("NextAbove = %d, %v (want 26)", nextA, err)
	}
	if err := tr.SetFront(it1.Doc, "status", "active-quiet-copper-falcon"); err != nil {
		t.Fatalf("SetFront: %v", err)
	}
	doc, err := tr.ReadFront(it1.Doc)
	if err != nil {
		t.Fatalf("ReadFront: %v", err)
	}
	if v, ok := doc.Get("status"); !ok || v != "active-quiet-copper-falcon" {
		t.Fatalf("ReadFront status = %q, %v", v, ok)
	}

	// ReadFront / SetFront path confinement and symlink-safe atomic write via fsx.ReplaceFile
	if _, err := tr.ReadFront("../outside.md"); err == nil {
		t.Fatal("ReadFront accepted .. path escape")
	}
	if _, err := tr.ReadFront("/etc/passwd"); err == nil {
		t.Fatal("ReadFront accepted absolute path")
	}
	if err := tr.SetFront("../outside.md", "status", "x"); err == nil {
		t.Fatal("SetFront accepted .. path escape")
	}
	victim := filepath.Join(base, "victim.md")
	if err := os.WriteFile(victim, []byte("---\nid: c0099\nslug: v\nstatus: keep\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	symDoc := filepath.Join(base, ".trackers/z-nile/issues/c0099/c0099.md")
	if err := os.MkdirAll(filepath.Dir(symDoc), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, symDoc); err != nil {
		t.Fatal(err)
	}
	if err := tr.SetFront(".trackers/z-nile/issues/c0099/c0099.md", "status", "replaced"); err != nil {
		t.Fatalf("SetFront on symlink: %v", err)
	}
	if info, err := os.Lstat(symDoc); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("SetFront followed symlink instead of atomically replacing it")
	}
	if vb, err := os.ReadFile(victim); err != nil || !strings.Contains(string(vb), "status: keep") {
		t.Fatalf("SetFront mutated symlink target: %q, %v", string(vb), err)
	}

	// Error parity: missing slug, missing doc, legacy doc, duplicate ID
	writeFile(t, base, ".trackers/z-nile/issues/c0030/c0030.md", "---\nid: c0030\ntype: chore\n---\n")
	if _, err := tr.Find("c0030"); err == nil || !strings.Contains(err.Error(), "has no slug:") {
		t.Fatalf("missing slug err = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(base, ".trackers/z-nile/issues/c0031"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Find("c0031"); err == nil || !strings.Contains(err.Error(), "has no c0031.md") {
		t.Fatalf("missing doc err = %v", err)
	}
	writeFile(t, base, ".trackers/z-nile/issues/c0032/c0032-" + "old-slug.md", "---\nid: c0032\nslug: old-slug\n---\n")
	if _, err := tr.Find("c0032"); err == nil || !strings.Contains(err.Error(), "legacy document name") {
		t.Fatalf("legacy doc err = %v", err)
	}
	writeFile(t, base, ".trackers/pickman/issues/c0020/c0020.md", "---\nid: c0020\nslug: dup\n---\n")
	if _, err := tr.Find("c0020"); err == nil || !strings.Contains(err.Error(), "duplicate id c0020") {
		t.Fatalf("duplicate id err = %v", err)
	}
}
]==]

return t.spec("c0520 AC2 Go internal/frontmatter and internal/store", function(it)
	it(
		"z-nile/go/internal/frontmatter and z-nile/go/internal/store pass unit tests and black-box round-trip, malformed-input, and tracker lookup parity checks",
		function()
			local top = checkout()
			local fmSrc = `{top}/z-nile/go/internal/frontmatter`
			local trackerGo = `{top}/z-nile/go/internal/store/tracker.go`
			local trackerTestGo = `{top}/z-nile/go/internal/store/tracker_test.go`
			t.expect(fs.isDir(fmSrc)).toBe(true)
			t.expect(fs.isFile(trackerGo)).toBe(true)
			t.expect(fs.isFile(trackerTestGo)).toBe(true)

			local hasFmTest = false
			for _, name in fs.readDir(fmSrc) do
				if string.match(name, "_test%.go$") then
					hasFmTest = true
				end
			end
			t.expect(hasFmTest).toBe(true)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0520-store`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			-- 1. Own unit tests for frontmatter and store (including existing live store_test.go)
			local ownFm = runGoTest(godir, env, { "-v", "-count=1", "./internal/frontmatter" })
			if not ownFm.ok then
				error(`frontmatter unit tests failed:\n{ownFm.stdout}\n{ownFm.stderr}`, 2)
			end
			t.expect(string.find(ownFm.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)

			local ownStore = runGoTest(godir, env, { "-v", "-count=1", "./internal/store" })
			if not ownStore.ok then
				error(`store unit tests failed:\n{ownStore.stdout}\n{ownStore.stderr}`, 2)
			end
			t.expect(string.find(ownStore.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)

			-- 2. Inject and run sequestered black-box acceptance tests
			fs.writeFile(`{godir}/internal/frontmatter/c0520_acceptance_test.go`, FRONTMATTER_ACCEPTANCE_GO)
			fs.writeFile(`{godir}/internal/store/c0520_acceptance_test.go`, STORE_ACCEPTANCE_GO)

			local accFm =
				runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0520", "./internal/frontmatter" })
			if not accFm.ok then
				error(`frontmatter acceptance failed:\n{accFm.stdout}\n{accFm.stderr}`, 2)
			end
			t.expect(
				string.find(accFm.stdout, "--- PASS: TestC0520FrontmatterRoundTripAndMutations ", 1, true)
					~= nil
			).toBe(true)

			local accStore =
				runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0520", "./internal/store" })
			if not accStore.ok then
				error(`store acceptance failed:\n{accStore.stdout}\n{accStore.stderr}`, 2)
			end
			t.expect(
				string.find(accStore.stdout, "--- PASS: TestC0520StoreLookupListAndErrors ", 1, true) ~= nil
			)
				.toBe(true)
		end
	)
end)
