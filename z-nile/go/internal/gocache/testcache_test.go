package gocache_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"znile/internal/gocache"
)

func TestResolveTestCacheDir(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		env    []string
		want   string
		wantOK bool
	}{
		{
			name:   "disabled by ZN_GO_TEST_CACHE=off even with explicit dir",
			env:    []string{"ZN_GO_TEST_CACHE=off", "ZN_GO_TEST_CACHE_DIR=/tmp/explicit", "HOME=/Users/tester"},
			want:   "",
			wantOK: false,
		},
		{
			name:   "explicit absolute dir overrides jail",
			env:    []string{"PICKMAN_TEST_JAIL=sandbox-exec", "ZN_GO_TEST_CACHE_DIR=/tmp/explicit//"},
			want:   "/tmp/explicit",
			wantOK: true,
		},
		{
			name:   "explicit relative dir fails closed",
			env:    []string{"ZN_GO_TEST_CACHE_DIR=relative/cache", "HOME=/Users/tester"},
			want:   "",
			wantOK: false,
		},
		{
			name:   "disabled inside jail without explicit dir",
			env:    []string{"PICKMAN_TEST_JAIL=sandbox-exec", "HOME=/Users/tester", "XDG_CACHE_HOME=/Users/tester/xdg"},
			want:   "",
			wantOK: false,
		},
		{
			name:   "XDG_CACHE_HOME wins over HOME",
			env:    []string{"XDG_CACHE_HOME=/Users/tester/xdg", "HOME=/Users/tester"},
			want:   "/Users/tester/xdg/zn/go-test-pass",
			wantOK: true,
		},
		{
			name:   "HOME fallback",
			env:    []string{"HOME=/Users/tester"},
			want:   "/Users/tester/.cache/zn/go-test-pass",
			wantOK: true,
		},
		{
			name:   "relative HOME fails closed",
			env:    []string{"HOME=relative/home"},
			want:   "",
			wantOK: false,
		},
		{
			name:   "empty env fails closed",
			env:    nil,
			want:   "",
			wantOK: false,
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := gocache.ResolveTestCacheDir(tc.env)
			if got != tc.want || ok != tc.wantOK {
				t.Fatalf("ResolveTestCacheDir(%v) = (%q, %v), want (%q, %v)", tc.env, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestFilterTestEnv(t *testing.T) {
	t.Parallel()
	env := []string{
		"TMPDIR=/tmp/a",
		"GOTMPDIR=/tmp/b",
		"GOCACHE=/tmp/c",
		"ZN_BIND_MEMBERS=c0001",
		"ZN_BIND_EARLY=1",
		"UNRELATED=foo",
		"GOOS=darwin",
		"ZN_TEST_SALT=one",
		"ZN_TEST_SALT=two",
		"ZN_TEST_POOL=off",
		"GOFLAGS=-mod=readonly",
		"CGO_ENABLED=0",
	}
	got := gocache.FilterTestEnv(env)
	want := []string{
		"CGO_ENABLED=0",
		"GOFLAGS=-mod=readonly",
		"GOOS=darwin",
		"ZN_TEST_POOL=off",
		"ZN_TEST_SALT=two",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FilterTestEnv = %v, want %v", got, want)
	}
}

func TestComputeTestKeyDeterminismAndSensitivity(t *testing.T) {
	t.Parallel()
	base := gocache.TestKeyInput{
		Version:    gocache.TestCacheVersion,
		ImportPath: "example.invalid/pkg",
		GoVersion:  "go1.27.4",
		Flags:      "-count=1   -timeout 300s",
		Env:        []string{"GOOS=darwin", "GOARCH=arm64"},
		ModuleFiles: []gocache.HashedFile{
			{RelPath: "go.mod", Mode: 0o644, SHA256: "aaa"},
		},
		PkgFiles: []gocache.HashedFile{
			{RelPath: "b.go", Mode: 0o644, SHA256: "222"},
			{RelPath: "a.go", Mode: 0o644, SHA256: "111"},
		},
		DepFiles: []gocache.HashedFile{
			{RelPath: "dep/d.go", Mode: 0o644, SHA256: "333"},
		},
		WatchedFiles: []gocache.HashedFile{
			{RelPath: "z-nile/check.sh", Mode: 0o755, SHA256: "444"},
		},
	}
	k1 := gocache.ComputeTestKey(base)
	if !gocache.IsValidTestKey(k1) {
		t.Fatalf("ComputeTestKey returned invalid key %q", k1)
	}

	// Reordered slices and equivalent whitespace in flags yield the identical key.
	reordered := base
	reordered.Flags = "  -count=1 -timeout   300s "
	reordered.Env = []string{"GOARCH=arm64", "GOOS=darwin"}
	reordered.PkgFiles = []gocache.HashedFile{base.PkgFiles[1], base.PkgFiles[0]}
	if k2 := gocache.ComputeTestKey(reordered); k2 != k1 {
		t.Fatalf("reordered input changed key: %q != %q", k2, k1)
	}

	// Mutating any field changes the key.
	muts := []struct {
		name string
		fn   func(*gocache.TestKeyInput)
	}{
		{"version", func(in *gocache.TestKeyInput) { in.Version = 2 }},
		{"importPath", func(in *gocache.TestKeyInput) { in.ImportPath = "example.invalid/other" }},
		{"goVersion", func(in *gocache.TestKeyInput) { in.GoVersion = "go1.27.5" }},
		{"flags", func(in *gocache.TestKeyInput) { in.Flags = "-count=1 -short" }},
		{"env", func(in *gocache.TestKeyInput) { in.Env = []string{"GOOS=linux", "GOARCH=arm64"} }},
		{"moduleFile", func(in *gocache.TestKeyInput) {
			in.ModuleFiles = []gocache.HashedFile{{RelPath: "go.mod", Mode: 0o644, SHA256: "bbb"}}
		}},
		{"pkgFile", func(in *gocache.TestKeyInput) {
			in.PkgFiles = []gocache.HashedFile{{RelPath: "a.go", Mode: 0o644, SHA256: "999"}}
		}},
		{"depFile", func(in *gocache.TestKeyInput) {
			in.DepFiles = []gocache.HashedFile{{RelPath: "dep/d.go", Mode: 0o644, SHA256: "999"}}
		}},
		{"watchedFile", func(in *gocache.TestKeyInput) {
			in.WatchedFiles = []gocache.HashedFile{{RelPath: "z-nile/check.sh", Mode: 0o755, SHA256: "999"}}
		}},
	}
	for _, m := range muts {
		cp := base
		m.fn(&cp)
		if got := gocache.ComputeTestKey(cp); got == k1 {
			t.Errorf("mutating %s did not change key %q", m.name, k1)
		}
	}
}

func TestParseTestReceiptStrict(t *testing.T) {
	t.Parallel()
	key := strings.Repeat("a", 64)
	pkg := "example.invalid/pkg"
	valid := []byte(`{"version":1,"key":"` + key + `","pkg":"` + pkg + `","ok":true}`)
	got, err := gocache.ParseTestReceipt(valid, key, pkg)
	if err != nil {
		t.Fatalf("ParseTestReceipt(valid) failed: %v", err)
	}
	if got.Version != 1 || got.Key != key || got.Pkg != pkg || !got.OK {
		t.Fatalf("ParseTestReceipt(valid) = %+v", got)
	}

	badCases := []struct {
		name string
		data []byte
	}{
		{"unknown field", []byte(`{"version":1,"key":"` + key + `","pkg":"` + pkg + `","ok":true,"extra":1}`)},
		{"trailing token", []byte(`{"version":1,"key":"` + key + `","pkg":"` + pkg + `","ok":true}{}`)},
		{"wrong version", []byte(`{"version":2,"key":"` + key + `","pkg":"` + pkg + `","ok":true}`)},
		{"ok false", []byte(`{"version":1,"key":"` + key + `","pkg":"` + pkg + `","ok":false}`)},
		{"wrong key", []byte(`{"version":1,"key":"` + strings.Repeat("b", 64) + `","pkg":"` + pkg + `","ok":true}`)},
		{"wrong pkg", []byte(`{"version":1,"key":"` + key + `","pkg":"example.invalid/other","ok":true}`)},
		{"oversized", append(valid, []byte(strings.Repeat(" ", gocache.MaxTestReceiptBytes+1))...)},
	}
	for _, tc := range badCases {
		if _, err := gocache.ParseTestReceipt(tc.data, key, pkg); err == nil {
			t.Errorf("ParseTestReceipt(%s) succeeded, want error", tc.name)
		}
	}
}

func TestReadWriteReceiptAndSymlinkSafety(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	cacheDir := filepath.Join(base, "cache")
	key := strings.Repeat("c", 64)
	pkg := "example.invalid/pkg"

	if gocache.ReadTestReceipt(cacheDir, key, pkg) {
		t.Fatalf("expected miss before write")
	}
	if err := gocache.WriteTestReceipt(cacheDir, key, pkg); err != nil {
		t.Fatalf("WriteTestReceipt: %v", err)
	}
	if !gocache.ReadTestReceipt(cacheDir, key, pkg) {
		t.Fatalf("expected hit after write")
	}
	if gocache.ReadTestReceipt(cacheDir, key, "example.invalid/other") {
		t.Fatalf("expected miss on wrong pkg")
	}

	// Symlinked cache dir must be refused for both read and write.
	symCache := filepath.Join(base, "sym-cache")
	if err := os.Symlink(cacheDir, symCache); err != nil {
		t.Fatal(err)
	}
	if err := gocache.CheckSafeCacheDir(symCache, nil); err == nil {
		t.Fatalf("CheckSafeCacheDir accepted symlink %s", symCache)
	}
	if gocache.ReadTestReceipt(symCache, key, pkg) {
		t.Fatalf("ReadTestReceipt accepted symlinked cache dir")
	}
	if err := gocache.WriteTestReceipt(symCache, key, pkg); err == nil {
		t.Fatalf("WriteTestReceipt accepted symlinked cache dir")
	}

	// Symlinked receipt file must fail closed on read.
	receiptPath := filepath.Join(cacheDir, key[:2], key+".json")
	altPath := filepath.Join(base, "alt.json")
	data, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(altPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(receiptPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(altPath, receiptPath); err != nil {
		t.Fatal(err)
	}
	if gocache.ReadTestReceipt(cacheDir, key, pkg) {
		t.Fatalf("ReadTestReceipt accepted symlinked receipt file")
	}
}

func TestPlanPackagesBasic(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mod := filepath.Join(base, "mod")
	cacheDir := filepath.Join(base, "cache")
	if err := os.MkdirAll(filepath.Join(mod, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mod, "go.mod"), []byte("module example.invalid/plan\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mod, "p", "p.go"), []byte("package p\n\nfunc X() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	env := append(os.Environ(), "ZN_GO_TEST_CACHE_DIR="+cacheDir, "GOTOOLCHAIN=local")
	plans, err := gocache.PlanPackages(context.Background(), mod, "", "-count=1 -timeout 300s", []string{"./p"}, env)
	if err != nil {
		t.Fatalf("PlanPackages: %v", err)
	}
	if len(plans) != 1 || plans[0].Pattern != "./p" || plans[0].ImportPath != "example.invalid/plan/p" || plans[0].Hit || !gocache.IsValidTestKey(plans[0].Key) {
		t.Fatalf("unexpected cold plan: %+v", plans)
	}
	if err := gocache.WriteTestReceipt(cacheDir, plans[0].Key, plans[0].ImportPath); err != nil {
		t.Fatalf("WriteTestReceipt: %v", err)
	}
	plans2, err := gocache.PlanPackages(context.Background(), mod, "", "-count=1 -timeout 300s", []string{"./p"}, env)
	if err != nil {
		t.Fatalf("PlanPackages 2: %v", err)
	}
	if len(plans2) != 1 || !plans2[0].Hit || plans2[0].Key != plans[0].Key {
		t.Fatalf("unexpected warm plan: %+v", plans2)
	}
}
