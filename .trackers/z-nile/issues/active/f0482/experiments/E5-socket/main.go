// E5 probe for f0482's acceptance fixtures (f0563 design-review-003 F1): the AC2/AC3 daemon start-up block, run against
// today's znlive serve (no --repo: f0482 adds it). "old" is the block f0482's tests had (a <t.TempDir()>/s sock dir and a
// wait for <sockDir>/sock); "new" is the fixed block (a short sock dir of its own, then a poll of the pointer
// <stateDir>/socket that dials the path it names).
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

func main() { os.Exit(run()) }

// run returns the exit code, so every defer (daemon stop, folder removal) runs before the process exits.
func run() int {
	znlive := os.Args[1]
	mode := os.Args[2] // old | new
	base, _ := os.MkdirTemp("", "TestAC2_OwnerToken")
	base, _ = filepath.EvalSymlinks(base)
	defer os.RemoveAll(base)
	tmp := filepath.Join(base, "001") // the shape of t.TempDir()
	stateDir := filepath.Join(tmp, "d")
	_ = os.MkdirAll(stateDir, 0o700)

	var sockDir string
	if mode == "old" {
		sockDir = filepath.Join(tmp, "s")
		_ = os.MkdirAll(sockDir, 0o700)
	} else {
		var err error
		sockDir, err = os.MkdirTemp("", "s")
		if err != nil {
			panic(err)
		}
		if real, rerr := filepath.EvalSymlinks(sockDir); rerr == nil {
			sockDir = real
		}
		defer os.RemoveAll(sockDir)
	}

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

	start := time.Now()
	sockPath := ""
	if mode == "old" {
		p := filepath.Join(sockDir, "sock")
		for i := 0; i < 150; i++ {
			if c, err := net.DialTimeout("unix", p, 100*time.Millisecond); err == nil {
				_ = c.Close()
				sockPath = p
				break
			}
			time.Sleep(30 * time.Millisecond)
		}
	} else {
		ptrPath := filepath.Join(stateDir, "socket")
		for i := 0; i < 300 && sockPath == ""; i++ {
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
	}
	entries, _ := os.ReadDir(sockDir)
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	ptr, _ := os.ReadFile(filepath.Join(stateDir, "socket"))
	fmt.Printf("[%s] sockDir=%s (%d bytes) holds %v; pointer names %q\n", mode, sockDir, len(sockDir), names, strings.TrimSpace(string(ptr)))
	if sockPath == "" {
		fmt.Printf("[%s] FAIL: no socket became dialable after %s; stderr:\n%s\n", mode, time.Since(start).Round(time.Millisecond), dErr.String())
		return 1
	}
	fmt.Printf("[%s] dialled %s (%d bytes) after %s\n", mode, sockPath, len(sockPath), time.Since(start).Round(time.Millisecond))
	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
	if err != nil {
		fmt.Println("FAIL dial:", err)
		return 1
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	raw, _ := json.Marshal(map[string]any{"op": "app", "proto": 1, "dir": stateDir, "page": filepath.Join(base, "index.html"), "owner": false})
	_, _ = conn.Write(append(raw, '\n'))
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	conn.Close()
	if err != nil {
		fmt.Println("FAIL read:", err)
		return 1
	}
	fmt.Printf("[%s] reply: %s", mode, line)
	fmt.Printf("[%s] PASS\n", mode)
	return 0
}
