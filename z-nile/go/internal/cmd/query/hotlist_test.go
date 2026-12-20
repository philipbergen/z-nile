package query

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"znile/internal/gittest"
	"znile/internal/live"
	"znile/internal/trackerindex"
	"znile/internal/wire"
)

func listenTempSocket(t *testing.T, liveDir string) (net.Listener, string) {
	t.Helper()
	base := filepath.Clean(os.TempDir())
	if strings.HasPrefix(base, "/private/var/") {
		base = strings.TrimPrefix(base, "/private")
	}
	var ln net.Listener
	var sock string
	var err error
	for range 16 {
		var b [4]byte
		if _, rerr := rand.Read(b[:]); rerr != nil {
			t.Fatalf("rand: %v", rerr)
		}
		sock = filepath.Join(base, "s"+hex.EncodeToString(b[:]))
		if len(sock) > 100 {
			t.Fatalf("socket path too long (%d bytes): %s", len(sock), sock)
		}
		ln, err = net.Listen("unix", sock)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			t.Fatalf("listen %s: %v", sock, err)
		}
	}
	if err != nil {
		t.Fatalf("listen after 16 attempts: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(sock) })
	if err := os.WriteFile(filepath.Join(liveDir, "socket"), []byte(sock+"\n"), 0o600); err != nil {
		_ = ln.Close()
		t.Fatalf("write socket pointer: %v", err)
	}
	return ln, sock
}

func TestHotListFallsBackInCleanDivergedLinkedWorktree(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	wtDir := filepath.Join(tmp, "wt-diverged")
	liveDir := filepath.Join(tmp, "live")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if realLive, err := filepath.EvalSymlinks(liveDir); err == nil {
		liveDir = realLive
	}
	env := gittest.Env(t, "ZN_LIVE=", "ZN_LIVE_DIR="+liveDir) // a live-layer test opts in: the check fence exports ZN_LIVE=off (f0424)

	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, mainDir)
	writeFile := func(root, rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(mainDir, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(mainDir, ".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Main item\nslug: main-item\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-18\nidea: challenged\nrisk: normal\nsize: 20\nstatus: new\n---\n\n# c0010: Main item\n")
	gittest.Run(t, mainDir, env, "add", "-A")
	gittest.Run(t, mainDir, env, "commit", "-qm", "seed")
	gittest.Run(t, mainDir, env, "push", "-q", "-u", "origin", "main")

	// Create a clean linked worktree with a committed new issue c0099 ahead of origin/main.
	gittest.Run(t, mainDir, env, "worktree", "add", "-q", "-b", "feat/c0099", wtDir, "HEAD")
	writeFile(wtDir, ".trackers/z-nile/issues/c0099/c0099.md", "---\nid: c0099\ntype: chore\ntitle: Branch item\nslug: branch-item\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-18\nidea: challenged\nrisk: normal\nsize: 20\nstatus: new\n---\n\n# c0099: Branch item\n")
	gittest.Run(t, wtDir, env, "add", "-A")
	gittest.Run(t, wtDir, env, "commit", "-qm", "add c0099")

	// Start an in-process wire.Server backed by trackerindex on mainDir.
	idx := trackerindex.New(trackerindex.Config{RepoRoot: mainDir, Env: env})
	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("idx.Get warm: %v", err)
	}
	core := live.New(live.Config{Host: "test"})
	ln, sock := listenTempSocket(t, liveDir)
	srv := &wire.Server{
		Core:     core,
		Dir:      liveDir,
		SockPath: sock,
		IndexList: func(ctx context.Context, r live.Request) live.Reply {
			snap, hit, err := idx.Get(ctx)
			if err != nil {
				return live.Reply{"ok": false, "why": err.Error()}
			}
			res, err := trackerindex.QueryList(snap, trackerindex.ListQuery{
				ProjectRoot: r.Project, State: r.State, Tributary: r.Tributary, AbsPaths: r.AbsPaths, RepoRoot: r.RepoRoot,
			})
			if err != nil {
				return live.Reply{"ok": false, "why": err.Error()}
			}
			return live.Reply{"ok": true, "hit": hit, "lines": res.Lines, "problems": res.Problems, "warnings": res.Warnings}
		},
	}
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.Serve(srvCtx, ln)
	}()
	defer func() {
		cancelSrv()
		_ = ln.Close()
		<-srvDone
	}()

	// 1. Clean main checkout uses hot index-list and increments idx.Stats().Hits.
	var outMain, errMain bytes.Buffer
	hitsBefore := idx.Stats().Hits
	if err := RunList(context.Background(), nil, map[string][]string{}, Options{
		Dir: mainDir, Env: env, Stdout: &outMain, Stderr: &errMain,
	}); err != nil {
		t.Fatalf("RunList(main): %v (stderr=%q)", err, errMain.String())
	}
	if !strings.Contains(outMain.String(), "c0010") || strings.Contains(outMain.String(), "c0099") {
		t.Fatalf("unexpected main list output:\n%s", outMain.String())
	}
	if idx.Stats().Hits <= hitsBefore {
		t.Fatalf("expected hot index hit on clean main checkout; hits before=%d after=%d", hitsBefore, idx.Stats().Hits)
	}

	// 2. Clean diverged linked worktree (loose ref) must fall back and report c0099 without hitting daemon.
	var outWT, errWT bytes.Buffer
	hitsBeforeWT := idx.Stats().Hits
	if err := RunList(context.Background(), nil, map[string][]string{}, Options{
		Dir: wtDir, Env: env, Stdout: &outWT, Stderr: &errWT,
	}); err != nil {
		t.Fatalf("RunList(wt loose): %v (stderr=%q)", err, errWT.String())
	}
	if !strings.Contains(outWT.String(), "c0099") {
		t.Fatalf("clean diverged linked worktree missed committed c0099 (served stale origin/main):\n%s", outWT.String())
	}
	if idx.Stats().Hits != hitsBeforeWT {
		t.Fatalf("clean diverged linked worktree should not have hit hot index; hits before=%d after=%d", hitsBeforeWT, idx.Stats().Hits)
	}

	// 3. Same clean diverged linked worktree after git pack-refs --all --prune (packed ref).
	gittest.Run(t, mainDir, env, "pack-refs", "--all", "--prune")
	var outPacked, errPacked bytes.Buffer
	hitsBeforePacked := idx.Stats().Hits
	if err := RunList(context.Background(), nil, map[string][]string{}, Options{
		Dir: wtDir, Env: env, Stdout: &outPacked, Stderr: &errPacked,
	}); err != nil {
		t.Fatalf("RunList(wt packed): %v (stderr=%q)", err, errPacked.String())
	}
	if !strings.Contains(outPacked.String(), "c0099") {
		t.Fatalf("clean diverged linked worktree (packed refs) missed committed c0099:\n%s", outPacked.String())
	}
	if idx.Stats().Hits != hitsBeforePacked {
		t.Fatalf("clean diverged linked worktree (packed refs) should not have hit hot index")
	}
}
