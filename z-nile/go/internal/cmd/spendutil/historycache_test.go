package spendutil

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestHistoryCacheBothWriters pins that a cache file Luau wrote (an empty list is `{}`) is read, and that what Go writes reads back.
func TestHistoryCacheBothWriters(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "tracker-history.json")
	luau := `{"sha":"k","parsed":{"closed":{},"spells":{"c0001":{},"c0002":[{"state":"new","from":"2026-12-01T00:00:00Z"}]},"today":"2026-12-13","doneAt":{"c0002":5},"activeAt":{},"warnings":{}}}`
	if err := os.WriteFile(path, []byte(luau), 0o600); err != nil {
		t.Fatal(err)
	}
	got := loadHistoryCache(path, "k")
	if got == nil || len(got.Spells) != 2 || len(got.Spells["c0001"]) != 0 || got.Spells["c0002"][0].State != "new" || got.DoneAt["c0002"] != 5 {
		t.Fatalf("read %+v", got)
	}
	if loadHistoryCache(path, "other") != nil {
		t.Error("another commit's cache was read")
	}
	if err := storeHistoryCache(path, "k2", got); err != nil {
		t.Fatal(err)
	}
	if again := loadHistoryCache(path, "k2"); !reflect.DeepEqual(again, got) {
		t.Errorf("read back %+v, wrote %+v", again, got)
	}
	bad := `{"sha":"k","parsed":{"closed":{},"spells":{"c0001":{"x":1}}}}`
	if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if loadHistoryCache(path, "k") != nil {
		t.Error("a cache that is not a history was read")
	}
}
