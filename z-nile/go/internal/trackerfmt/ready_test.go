package trackerfmt

import (
	"reflect"
	"testing"
)

func TestParseReadyTrailers(t *testing.T) {
	t.Parallel()

	t.Run("single_base_and_flags", func(t *testing.T) {
		t.Parallel()
		body := "tracker: ready R0020 Foo\n\nLands: approved\nOn: R0010\nStack: optimistic\nHost: mac-1.local\n"
		got := ParseReadyTrailers(body)
		want := ReadyTrailers{
			Lands:      true,
			Ons:        []string{"R0010"},
			Optimistic: true,
			Host:       "mac-1.local",
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("multi_base_sorted_and_deduped", func(t *testing.T) {
		t.Parallel()
		body := "tracker: ready R0040 Foo\n\nOn: R0030 R0010 R0020 R0010\nHost: host_a-2\n"
		got := ParseReadyTrailers(body)
		wantOns := []string{"R0010", "R0020", "R0030"}
		if !reflect.DeepEqual(got.Ons, wantOns) {
			t.Fatalf("Ons = %v, want %v", got.Ons, wantOns)
		}
		if got.Host != "host_a-2" {
			t.Fatalf("Host = %q, want %q", got.Host, "host_a-2")
		}
	})

	t.Run("ignores_malformed_lines", func(t *testing.T) {
		t.Parallel()
		body := "tracker: ready R0040 Foo\n\nOn: R0010 bad\nHost: bad host!\nLands: maybe\n"
		got := ParseReadyTrailers(body)
		if got.Lands || got.Optimistic || len(got.Ons) != 0 || got.Host != "" {
			t.Fatalf("expected empty trailers for malformed lines, got %+v", got)
		}
	})
}
