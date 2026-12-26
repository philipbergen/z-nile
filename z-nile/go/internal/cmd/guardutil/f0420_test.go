package guardutil

import (
	"strings"
	"testing"
)

func TestWorkersConfigParseAndMerge(t *testing.T) {
	t.Parallel()

	t.Run("defaults_when_empty", func(t *testing.T) {
		t.Parallel()
		got := WorkersOf(nil)
		if got.GateSlots != 3 || got.RemoteSeconds != 60 {
			t.Fatalf("defaults = %+v, want {GateSlots:3 RemoteSeconds:60}", got)
		}
	})

	t.Run("parse_and_merge", func(t *testing.T) {
		t.Parallel()
		l1, err := Parse("[workers]\ngate_slots = 5\n", ".models.toml")
		if err != nil {
			t.Fatalf("Parse l1: %v", err)
		}
		l2, err := Parse("[workers]\nremote_seconds = 15\n", "z-nile/.models.toml")
		if err != nil {
			t.Fatalf("Parse l2: %v", err)
		}
		got := WorkersOf([]ModelsLayer{l1, l2})
		if got.GateSlots != 5 || got.RemoteSeconds != 15 {
			t.Fatalf("merged = %+v, want {GateSlots:5 RemoteSeconds:15}", got)
		}
	})

	t.Run("refuses_bad_workers_table", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			toml string
			want string
		}{
			{"unknown_key", "[workers]\nbogus = 2\n", "workers.bogus"},
			{"zero_value", "[workers]\ngate_slots = 0\n", "whole number, at least 1"},
			{"non_table", "workers = 3\n", "[workers] is a table"},
		}
		for _, tc := range cases {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				_, err := Parse(tc.toml, ".models.toml")
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("Parse(%q) err = %v, want substring %q", tc.toml, err, tc.want)
				}
			})
		}
	})
}

func TestHostNameSanitization(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		env  []string
		want string
	}{
		{"plain", []string{"ZN_HOST=mac-1.local"}, "mac-1.local"},
		{"sanitized", []string{"ZN_HOST=  --My Host!@#2-- "}, "My-Host-2"},
		{"underscore_ok", []string{"ZN_HOST=host_a-9"}, "host_a-9"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := HostName(tc.env); got != tc.want {
				t.Fatalf("HostName(%v) = %q, want %q", tc.env, got, tc.want)
			}
		})
	}
}
