// E5 probe for f0563 design-review-003 F1: the AC2 start-up block, run against today's znlive serve (no --repo).
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	znlive := os.Args[1]
	long := len(os.Args) > 2 && os.Args[2] == "long"
	base, _ := os.MkdirTemp("", "TestAC2_IdeasMaturationAndOwnerRoutes1234567890")
	base, _ = filepath.EvalSymlinks(base)
	defer os.RemoveAll(base)
	stateDir := filepath.Join(base, "001", ".cache", "fx", "d")
	_ = os.MkdirAll(stateDir, 0o755)

	// The changed block: a short sock dir of its own.
	var sockDir string
	if long {
		sockDir = filepath.Join(base, "001", "s") // the old, long sock dir: the daemon falls back to /tmp
		_ = os.MkdirAll(sockDir, 0o755)
	} else {
		var err error
		sockDir, err = os.MkdirTemp("", "s")
		if err != nil {
			panic(err)
		}
		if real, rerr := filepath.EvalSymlinks(sockDir); rerr == nil {
			sockDir = real
		}
	}
	defer os.RemoveAll(sockDir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	daemon := exec.CommandContext(ctx, znlive, "serve", "--dir", stateDir, "--sock-dir", sockDir)
	var dErr bytes.Buffer
	daemon.Stderr = &dErr
	if err := daemon.Start(); err != nil {
		panic(err)
	}
	defer func() {
		_ = daemon.Process.Signal(syscall.SIGTERM)
		_ = daemon.Wait()
	}()

	ptrPath := filepath.Join(stateDir, "socket")
	sockPath := ""
	start := time.Now()
	for i := 0; i < 300; i++ {
		if raw, rerr := os.ReadFile(ptrPath); rerr == nil {
			if p := strings.TrimSpace(string(raw)); p != "" {
				if c, derr := net.DialTimeout("unix", p, 100*time.Millisecond); derr == nil {
					_ = c.Close()
					sockPath = p
					break
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if sockPath == "" {
		fmt.Printf("FAIL: daemon socket not ready; stderr:\n%s\n", dErr.String())
		os.Exit(1)
	}
	entries, _ := os.ReadDir(sockDir)
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	_, oldErr := os.Stat(filepath.Join(sockDir, "sock"))
	fmt.Printf("sockDir=%s (%d bytes) holds %v; <sockDir>/sock exists=%v\n", sockDir, len(sockDir), names, oldErr == nil)
	fmt.Printf("pointer -> %s (%d bytes), dialled after %s\n", sockPath, len(sockPath), time.Since(start).Round(time.Millisecond))

	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
	if err != nil {
		fmt.Println("FAIL dial:", err)
		os.Exit(1)
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	raw, _ := json.Marshal(map[string]any{"op": "app", "proto": 1, "dir": stateDir, "page": filepath.Join(base, "index.html"), "owner": false})
	_, _ = conn.Write(append(raw, '\n'))
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	conn.Close()
	if err != nil {
		fmt.Println("FAIL read:", err)
		os.Exit(1)
	}
	fmt.Printf("reply: %s", line)
	fmt.Println("PASS")
}
