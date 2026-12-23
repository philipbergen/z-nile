package check

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func setupPromoteCheckUnitRepo(t *testing.T, issueIDs ...string) (string, *store.Tracker, []store.Item) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, id := range issueIDs {
		issueDir := filepath.Join(root, ".trackers", "z-nile", "issues", "active", id)
		accDir := filepath.Join(issueDir, "acceptance")
		if err := os.MkdirAll(accDir, 0o755); err != nil {
			t.Fatal(err)
		}
		md := "---\nid: " + id + "\ntype: chore\nslug: demo-" + id + "\nstatus: active\n---\n"
		if err := os.WriteFile(filepath.Join(issueDir, id+".md"), []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(accDir, "smoke.spec.luau"), []byte("--!strict\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tracker, err := store.OpenTracker(root)
	if err != nil {
		t.Fatalf("open tracker: %v", err)
	}
	items := make([]store.Item, 0, len(issueIDs))
	for _, id := range issueIDs {
		it, err := tracker.Get(id)
		if err != nil {
			t.Fatalf("get %s: %v", id, err)
		}
		items = append(items, *it)
	}
	return root, tracker, items
}

func TestWithPromotedCopiesMidLoopErrorCleansUpCreatedDirs(t *testing.T) {
	t.Parallel()
	root, tracker, items := setupPromoteCheckUnitRepo(t, "c0001", "c0002")
	// Make item 2's acceptance/ fail on os.ReadFile reliably across platforms/users.
	badLink := filepath.Join(root, ".trackers", "z-nile", "issues", "active", "c0002", "acceptance", "bad.spec.luau")
	if err := os.Symlink(filepath.Join(root, "does-not-exist"), badLink); err != nil {
		t.Fatal(err)
	}

	env := guardutil.Env{RepoRoot: root, Environ: gittest.Env(t)}
	called := false
	_, ok, err := withPromotedCopiesSig(context.Background(), env, tracker, items[0], items, nil, func(_ context.Context, _ []string) (bool, error) {
		called = true
		return true, nil
	})
	if err == nil || ok || called {
		t.Fatalf("expected mid-loop error with fn uncalled, got ok=%v called=%v err=%v", ok, called, err)
	}
	for _, id := range []string{"c0001", "c0002"} {
		dest := filepath.Join(root, "z-nile", "tests", "acceptance", id)
		if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
			t.Fatalf("expected %s to be removed after mid-loop error, stat err=%v", dest, statErr)
		}
	}
}

func TestWithPromotedCopiesSignalsCancelAndCleanup(t *testing.T) {
	t.Parallel()
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGHUP, syscall.SIGTERM} {
		sig := sig
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()
			root, tracker, items := setupPromoteCheckUnitRepo(t, "c0001")
			env := guardutil.Env{RepoRoot: root, Environ: gittest.Env(t)}
			sigCh := make(chan os.Signal, 1)

			var ctxWasCanceled bool
			_, ok, err := withPromotedCopiesSig(context.Background(), env, tracker, items[0], items, sigCh, func(runCtx context.Context, specs []string) (bool, error) {
				if len(specs) != 1 {
					t.Fatalf("expected 1 copied spec, got %v", specs)
				}
				sigCh <- sig
				<-runCtx.Done()
				ctxWasCanceled = true
				// Simulate deliveryutil.StreamCommand returning (false, nil) when a child is killed.
				return false, nil
			})
			if !ctxWasCanceled {
				t.Fatalf("expected runCtx to be canceled on %s", sig)
			}
			var sigErr *signalInterruptedError
			if ok || !errors.As(err, &sigErr) || sigErr.sig != sig {
				t.Fatalf("expected signalInterruptedError(%s), got ok=%v err=%v", sig, ok, err)
			}
			dest := filepath.Join(root, "z-nile", "tests", "acceptance", "c0001")
			if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
				t.Fatalf("expected %s to be removed after %s, stat err=%v", dest, sig, statErr)
			}
		})
	}
}

func TestWithPromotedCopiesPreservesExistingDirAndFileOnCancelledCtx(t *testing.T) {
	t.Parallel()
	root, tracker, items := setupPromoteCheckUnitRepo(t, "c0001", "c0002")
	// Pre-existing directory for c0001.
	existingDir := filepath.Join(root, "z-nile", "tests", "acceptance", "c0001")
	if err := os.MkdirAll(existingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	keepDirFile := filepath.Join(existingDir, "keep.spec.luau")
	if err := os.WriteFile(keepDirFile, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Pre-existing regular file at c0002's dest path.
	existingFile := filepath.Join(root, "z-nile", "tests", "acceptance", "c0002")
	if err := os.MkdirAll(filepath.Dir(existingFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existingFile, []byte("regular-file\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	env := guardutil.Env{RepoRoot: root, Environ: gittest.Env(t)}
	_, ok, err := withPromotedCopiesSig(ctx, env, tracker, items[0], items, nil, func(_ context.Context, _ []string) (bool, error) {
		t.Fatal("fn should not run when ctx is already canceled")
		return false, nil
	})
	if ok || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got ok=%v err=%v", ok, err)
	}
	if data, rerr := os.ReadFile(keepDirFile); rerr != nil || string(data) != "keep\n" {
		t.Fatalf("pre-existing directory file was modified/deleted: %q err=%v", string(data), rerr)
	}
	if data, rerr := os.ReadFile(existingFile); rerr != nil || string(data) != "regular-file\n" {
		t.Fatalf("pre-existing regular file was modified/deleted: %q err=%v", string(data), rerr)
	}
}

func TestWithPromotedCopiesReturnsContextErrWhenFnReturnsNil(t *testing.T) {
	t.Parallel()
	root, tracker, items := setupPromoteCheckUnitRepo(t, "c0001")
	ctx, cancel := context.WithCancel(context.Background())
	env := guardutil.Env{RepoRoot: root, Environ: gittest.Env(t)}

	_, ok, err := withPromotedCopiesSig(ctx, env, tracker, items[0], items, nil, func(runCtx context.Context, specs []string) (bool, error) {
		if len(specs) != 1 {
			t.Fatalf("expected 1 spec, got %v", specs)
		}
		cancel()
		<-runCtx.Done()
		return true, nil
	})
	if ok || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled when fn returns nil after cancel, got ok=%v err=%v", ok, err)
	}
	dest := filepath.Join(root, "z-nile", "tests", "acceptance", "c0001")
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("expected %s to be removed, stat err=%v", dest, statErr)
	}
}

func TestSignalInterruptedErrorMessage(t *testing.T) {
	t.Parallel()
	err := &signalInterruptedError{sig: syscall.SIGTERM}
	if !strings.Contains(err.Error(), "terminated") {
		t.Fatalf("unexpected error string: %q", err.Error())
	}
}
