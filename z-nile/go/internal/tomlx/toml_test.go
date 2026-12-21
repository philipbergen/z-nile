package tomlx_test

import (
	"testing"

	"znile/internal/tomlx"
)

func TestParseBasicAndLists(t *testing.T) {
	t.Parallel()
	doc, err := tomlx.Parse("[clis.agy]\nheavy = [\"a\", { model = \"b\", effort = \"high\" }]\n")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	clis, ok := doc["clis"].(map[string]any)
	if !ok {
		t.Fatalf("missing clis table: %#v", doc)
	}
	agy, ok := clis["agy"].(map[string]any)
	if !ok {
		t.Fatalf("missing agy table: %#v", clis)
	}
	heavy, ok := agy["heavy"].([]any)
	if !ok || len(heavy) != 2 {
		t.Fatalf("heavy = %#v, want 2-element slice", agy["heavy"])
	}
	if heavy[0] != "a" {
		t.Errorf("heavy[0] = %#v, want \"a\"", heavy[0])
	}
	if _, err := tomlx.Parse("[broken\nkey = ["); err == nil {
		t.Error("expected parse error for malformed TOML")
	}
}
