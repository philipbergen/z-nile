package release

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seedCheckout(t *testing.T) string {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"z-nile/lib/znbuild.sh", "z-nile/go/cmd/zn/main.go"} {
		p := filepath.Join(top, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return top
}

func TestValidateReleaseCommitAndShouldSyncCommit(t *testing.T) {
	t.Parallel()
	if err := ValidateReleaseCommit(strings.Repeat("a", 40)); err != nil {
		t.Fatalf("valid commit rejected: %v", err)
	}
	for _, bad := range []string{"", "short", strings.Repeat("g", 40), strings.Repeat("a", 40) + "-dirty"} {
		if err := ValidateReleaseCommit(bad); err == nil {
			t.Fatalf("bad commit %q accepted", bad)
		}
	}

	if sync, err := ShouldSyncCommit(nil); err != nil || sync {
		t.Fatalf("nil err -> (%v, %v), want (false, nil)", sync, err)
	}
	if sync, err := ShouldSyncCommit(errors.New("gh api: HTTP 404 Not Found")); err != nil || !sync {
		t.Fatalf("404 err -> (%v, %v), want (true, nil)", sync, err)
	}
	if sync, err := ShouldSyncCommit(errors.New("gh api: HTTP 500 Internal Server Error")); err == nil || sync {
		t.Fatalf("500 err -> (%v, %v), want (false, err)", sync, err)
	}
}

func TestPublishRefusesNonPickmanCheckout(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	err := Publish(context.Background(), PublishOptions{
		TopDir: dir,
		GitRunner: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			return []byte(dir + "\n"), nil
		},
	})
	var ref *RefusalError
	if !errors.As(err, &ref) {
		t.Fatalf("expected RefusalError outside pickman checkout, got %v", err)
	}
}

func TestPublishRefusesExistingTag(t *testing.T) {
	t.Parallel()
	top := seedCheckout(t)
	commit := strings.Repeat("a", 40)
	originMain := strings.Repeat("b", 40)
	built := false

	err := Publish(context.Background(), PublishOptions{
		TopDir: top,
		GitRunner: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			cmd := strings.Join(args, " ")
			switch {
			case strings.Contains(cmd, "--show-toplevel"):
				return []byte(top + "\n"), nil
			case strings.HasPrefix(cmd, "fetch"):
				return nil, nil
			case strings.Contains(cmd, "rev-parse --verify origin/main"):
				return []byte(originMain + "\n"), nil
			case strings.Contains(cmd, "log -1 --format=%H origin/main -- z-nile"):
				return []byte(commit + "\n"), nil
			default:
				return nil, errors.New("unexpected git: " + cmd)
			}
		},
		GHRunner: func(_ context.Context, args ...string) ([]byte, error) {
			if len(args) >= 2 && args[0] == "release" && args[1] == "view" {
				return []byte(`{"tagName":"zn-aaaaaaaaaaaa"}`), nil
			}
			return nil, errors.New("unexpected gh call")
		},
		BuildRunner: func(_ context.Context, _ ...string) ([]byte, error) {
			built = true
			return nil, nil
		},
	})
	var ref *RefusalError
	if !errors.As(err, &ref) {
		t.Fatalf("expected RefusalError for existing tag, got %v", err)
	}
	if built {
		t.Fatal("build ran despite existing tag")
	}
}

func TestPublishDryRunAndFullRelease(t *testing.T) {
	t.Parallel()
	top := seedCheckout(t)
	commit := strings.Repeat("c", 40)
	originMain := strings.Repeat("d", 40)

	outDir := filepath.Join(t.TempDir(), "out")
	var stdout bytes.Buffer
	err := Publish(context.Background(), PublishOptions{
		TopDir: top,
		OutDir: outDir,
		DryRun: true,
		Stdout: &stdout,
		GitRunner: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			cmd := strings.Join(args, " ")
			switch {
			case strings.Contains(cmd, "--show-toplevel"):
				return []byte(top + "\n"), nil
			case strings.HasPrefix(cmd, "fetch"):
				return nil, nil
			case strings.Contains(cmd, "rev-parse --verify origin/main"):
				return []byte(originMain + "\n"), nil
			case strings.Contains(cmd, "log -1 --format=%H origin/main -- z-nile"):
				return []byte(commit + "\n"), nil
			default:
				return nil, errors.New("unexpected git: " + cmd)
			}
		},
		GHRunner: func(_ context.Context, args ...string) ([]byte, error) {
			return nil, errors.New("dry-run must not call gh")
		},
		BuildRunner: func(_ context.Context, args ...string) ([]byte, error) {
			for i := 0; i+1 < len(args); i++ {
				if args[i] == "--out" {
					if err := os.WriteFile(args[i+1], []byte("binary"), 0o755); err != nil {
						return nil, err
					}
				}
			}
			return []byte("built\n"), nil
		},
		VersionRunner: func(_ context.Context, _ string) (string, error) {
			return "zn " + commit[:12] + " darwin/arm64 payload p lune s (bin pin) z-nile " + commit + "\n", nil
		},
	})
	if err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "zn-"+commit[:12]) || !strings.Contains(stdout.String(), DefaultRepo) {
		t.Fatalf("dry-run stdout missing details:\n%s", stdout.String())
	}
	sumsBytes, err := os.ReadFile(filepath.Join(outDir, "SHA256SUMS"))
	if err != nil {
		t.Fatalf("missing SHA256SUMS: %v", err)
	}
	if _, err := ParseSHA256SUMS(string(sumsBytes)); err != nil {
		t.Fatalf("invalid SHA256SUMS: %v", err)
	}

	var pushed, created string
	stdout.Reset()
	err = Publish(context.Background(), PublishOptions{
		TopDir:        top,
		ReleaseRemote: "https://example.invalid/repo.git",
		Stdout:        &stdout,
		GitRunner: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			cmd := strings.Join(args, " ")
			switch {
			case strings.Contains(cmd, "--show-toplevel"):
				return []byte(top + "\n"), nil
			case strings.HasPrefix(cmd, "fetch"):
				return nil, nil
			case strings.Contains(cmd, "rev-parse --verify origin/main"):
				return []byte(originMain + "\n"), nil
			case strings.Contains(cmd, "log -1 --format=%H origin/main -- z-nile"):
				return []byte(commit + "\n"), nil
			case strings.HasPrefix(cmd, "push "):
				pushed = cmd
				return nil, nil
			default:
				return nil, errors.New("unexpected git: " + cmd)
			}
		},
		GHRunner: func(_ context.Context, args ...string) ([]byte, error) {
			cmd := strings.Join(args, " ")
			switch {
			case strings.HasPrefix(cmd, "release view "):
				return nil, errors.New("gh release: release not found")
			case strings.HasPrefix(cmd, "api repos/"):
				return nil, errors.New("gh api: HTTP 404 Not Found")
			case strings.HasPrefix(cmd, "release create "):
				created = cmd
				return []byte("https://github.com/philipbergen/z-nile/releases/tag/zn-" + commit[:12] + "\n"), nil
			default:
				return nil, errors.New("unexpected gh: " + cmd)
			}
		},
		BuildRunner: func(_ context.Context, args ...string) ([]byte, error) {
			for i := 0; i+1 < len(args); i++ {
				if args[i] == "--out" {
					if err := os.WriteFile(args[i+1], []byte("binary"), 0o755); err != nil {
						return nil, err
					}
				}
			}
			return nil, nil
		},
		VersionRunner: func(_ context.Context, _ string) (string, error) {
			return "zn " + commit[:12] + " darwin/arm64 payload p lune s (bin pin) z-nile " + commit + "\n", nil
		},
	})
	if err != nil {
		t.Fatalf("Publish failed: %v", err)
	}
	if pushed != "push https://example.invalid/repo.git "+originMain+":refs/heads/main" {
		t.Fatalf("pushed = %q", pushed)
	}
	if !strings.Contains(created, "--repo philipbergen/z-nile") || !strings.Contains(created, "--target "+commit) {
		t.Fatalf("created = %q", created)
	}
}

func TestPublishResolvesRelativeOutDir(t *testing.T) {
	top := seedCheckout(t)
	commit := strings.Repeat("e", 40)
	originMain := strings.Repeat("f", 40)

	for _, relOut := range []string{"rel-out", "."} {
		work, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Chdir(work)

		wantDir := work
		if relOut != "." {
			wantDir = filepath.Join(work, relOut)
		}
		wantBin := filepath.Join(wantDir, "zn-darwin-arm64")

		var gotOutArg, gotVerBin string
		var stdout bytes.Buffer
		err = Publish(context.Background(), PublishOptions{
			TopDir: top,
			OutDir: relOut,
			DryRun: true,
			Stdout: &stdout,
			GitRunner: func(_ context.Context, _ string, args ...string) ([]byte, error) {
				cmd := strings.Join(args, " ")
				switch {
				case strings.Contains(cmd, "--show-toplevel"):
					return []byte(top + "\n"), nil
				case strings.HasPrefix(cmd, "fetch"):
					return nil, nil
				case strings.Contains(cmd, "rev-parse --verify origin/main"):
					return []byte(originMain + "\n"), nil
				case strings.Contains(cmd, "log -1 --format=%H origin/main -- z-nile"):
					return []byte(commit + "\n"), nil
				default:
					return nil, errors.New("unexpected git: " + cmd)
				}
			},
			BuildRunner: func(_ context.Context, args ...string) ([]byte, error) {
				for i := 0; i+1 < len(args); i++ {
					if args[i] == "--out" {
						gotOutArg = args[i+1]
						if err := os.WriteFile(args[i+1], []byte("binary"), 0o755); err != nil {
							return nil, err
						}
					}
				}
				return nil, nil
			},
			VersionRunner: func(_ context.Context, binPath string) (string, error) {
				gotVerBin = binPath
				return "zn " + commit[:12] + " darwin/arm64 payload p lune s (bin pin) z-nile " + commit + "\n", nil
			},
		})
		if err != nil {
			t.Fatalf("OutDir=%q failed: %v", relOut, err)
		}
		if !filepath.IsAbs(gotOutArg) || gotOutArg != wantBin {
			t.Fatalf("OutDir=%q: build --out = %q, want %q", relOut, gotOutArg, wantBin)
		}
		if !filepath.IsAbs(gotVerBin) || gotVerBin != wantBin {
			t.Fatalf("OutDir=%q: version bin = %q, want %q", relOut, gotVerBin, wantBin)
		}
		if _, err := os.Stat(filepath.Join(wantDir, "SHA256SUMS")); err != nil {
			t.Fatalf("OutDir=%q: missing SHA256SUMS in %s: %v", relOut, wantDir, err)
		}
	}
}
