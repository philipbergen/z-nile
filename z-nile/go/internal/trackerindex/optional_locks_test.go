package trackerindex

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestReadOnlyGitEnv(t *testing.T) {
	t.Parallel()

	countKey := func(env []string, key string) []string {
		prefix := key + "="
		var vals []string
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, prefix); ok {
				vals = append(vals, v)
			}
		}
		return vals
	}

	t.Run("nil_uses_os_environ_and_defaults_optional_locks", func(t *testing.T) {
		t.Parallel()
		got := readOnlyGitEnv(nil)
		vals := countKey(got, "GIT_OPTIONAL_LOCKS")
		if cur, ok := os.LookupEnv("GIT_OPTIONAL_LOCKS"); ok {
			if !slices.Equal(vals, []string{cur}) {
				t.Fatalf("GIT_OPTIONAL_LOCKS values = %v, want [%q]", vals, cur)
			}
		} else {
			if !slices.Equal(vals, []string{"0"}) {
				t.Fatalf("GIT_OPTIONAL_LOCKS values = %v, want [\"0\"]", vals)
			}
		}
	})

	t.Run("omitted_appends_zero", func(t *testing.T) {
		t.Parallel()
		in := []string{"PATH=/usr/bin", "HOME=/tmp/home"}
		got := readOnlyGitEnv(in)
		want := []string{"PATH=/usr/bin", "HOME=/tmp/home", "GIT_OPTIONAL_LOCKS=0"}
		if !slices.Equal(got, want) {
			t.Fatalf("readOnlyGitEnv(%v) = %v, want %v", in, got, want)
		}
	})

	t.Run("explicit_one_preserved", func(t *testing.T) {
		t.Parallel()
		in := []string{"PATH=/usr/bin", "GIT_OPTIONAL_LOCKS=1"}
		got := readOnlyGitEnv(in)
		if !slices.Equal(got, in) {
			t.Fatalf("readOnlyGitEnv(%v) = %v, want %v", in, got, in)
		}
	})

	t.Run("explicit_zero_preserved_without_duplicate", func(t *testing.T) {
		t.Parallel()
		in := []string{"GIT_OPTIONAL_LOCKS=0", "PATH=/usr/bin"}
		got := readOnlyGitEnv(in)
		if !slices.Equal(got, in) {
			t.Fatalf("readOnlyGitEnv(%v) = %v, want %v", in, got, in)
		}
	})

	t.Run("explicit_empty_preserved", func(t *testing.T) {
		t.Parallel()
		in := []string{"PATH=/usr/bin", "GIT_OPTIONAL_LOCKS="}
		got := readOnlyGitEnv(in)
		if !slices.Equal(got, in) {
			t.Fatalf("readOnlyGitEnv(%v) = %v, want %v", in, got, in)
		}
	})

	t.Run("does_not_mutate_caller_slice_or_backing_array", func(t *testing.T) {
		t.Parallel()
		backing := []string{"PATH=/usr/bin", "SENTINEL=keep"}
		in := backing[:1] // len=1, cap=2: appending directly would clobber backing[1]
		got := readOnlyGitEnv(in)
		if backing[1] != "SENTINEL=keep" {
			t.Fatalf("caller backing array mutated: backing[1] = %q, want SENTINEL=keep", backing[1])
		}
		got[0] = "PATH=/mutated"
		if in[0] != "PATH=/usr/bin" {
			t.Fatalf("caller slice element mutated: in[0] = %q, want PATH=/usr/bin", in[0])
		}
	})

	t.Run("index_gitEnv_delegates_to_readOnlyGitEnv", func(t *testing.T) {
		t.Parallel()
		in := []string{"PATH=/usr/bin"}
		idx := &Index{cfg: Config{Env: in}}
		got := idx.gitEnv()
		want := []string{"PATH=/usr/bin", "GIT_OPTIONAL_LOCKS=0"}
		if !slices.Equal(got, want) {
			t.Fatalf("idx.gitEnv() = %v, want %v", got, want)
		}
		if len(idx.cfg.Env) != 1 || idx.cfg.Env[0] != "PATH=/usr/bin" {
			t.Fatalf("idx.cfg.Env mutated: %v", idx.cfg.Env)
		}
	})
}
