package main

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/livecmd"
)

// openWorkUI opens the live app when `work` was given --ui, or says that the live layer is off. The command then starts with
// ZN_WORK_UI_OPENED=1. An app that does not open is told on stderr and never stops the worker.
func openWorkUI(rest []string, d deps) deps {
	appArgs, wantUI, liveOff := workUIAppArgs(rest, d)
	if !wantUI {
		return d
	}
	if liveOff {
		fmt.Fprintln(d.stderr, "zn work --ui: live UI disabled (ZN_LIVE=off)")
	} else {
		openApp(appArgs, d)
	}
	d.env = withEnv(d.env, map[string]string{"ZN_WORK_UI_OPENED": "1"})
	return d
}

func isTestBinary(path string) bool {
	if path == "" {
		return false
	}
	if strings.HasSuffix(filepath.Base(filepath.Clean(path)), ".test") {
		return true
	}
	if realPath, err := filepath.EvalSymlinks(path); err == nil {
		if strings.HasSuffix(filepath.Base(filepath.Clean(realPath)), ".test") {
			return true
		}
	}
	return false
}

func openApp(appArgs []string, d deps) {
	appRoot, err := workUIRoot(d)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn work --ui: %v\n", err)
		return
	}
	bin := cli.EnvLookup(d.env, "ZN_LIVE_BIN")
	switch {
	case d.runApp != nil:
		d.runApp(appArgs, liveOpts(d, appRoot))
	case bin == "" && d.shimTop != "":
		// a checkout's zn opens the app as the shell launcher did: through the checkout's own ./zn app
		ctx, cancel := context.WithTimeout(context.Background(), stateutil.LiveCallBudget(d.env))
		defer cancel()
		cmd := exec.CommandContext(ctx, filepath.Join(d.shimTop, "zn"), append([]string{"app"}, appArgs...)...)
		cmd.Env, cmd.Stdout, cmd.Stderr = d.env, d.stdout, d.stderr
		cmd.WaitDelay = time.Second
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(d.stderr, "zn work --ui: the app did not open: %v\n", err)
		}
	case bin != "":
		if isTestBinary(bin) {
			fmt.Fprintf(d.stderr, "zn work --ui: refusing .test ZN_LIVE_BIN %q\n", bin)
			return
		}
		if appRoot != "" {
			appArgs = append(appArgs, "--page", appPageOf(appRoot))
		}
		ctx, cancel := context.WithTimeout(context.Background(), stateutil.LiveCallBudget(d.env))
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, append([]string{"app"}, appArgs...)...)
		cmd.Env, cmd.Stdout, cmd.Stderr = d.env, d.stdout, d.stderr
		cmd.WaitDelay = time.Second
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(d.stderr, "zn work --ui: the app did not open: %v\n", err)
		}
	default:
		livecmd.RunApp(appArgs, liveOpts(d, appRoot))
	}
}

func appPageOf(root string) string { return filepath.Join(root, "z-nile", "app", "index.html") }

// workUIRoot is the first folder that has the app's page: the repository, the live layer's root, the launcher's checkout, the checkout
// the live binary was built in, then the app this binary carries. "" when none has it.
func workUIRoot(d deps) (string, error) {
	var roots []string
	if cwd := callerCwd(d); cwd != "" {
		if top, _, ok := d.repoTop(cwd, d.env); ok {
			roots = append(roots, top)
		}
	}
	roots = append(roots, cli.EnvLookup(d.env, "ZN_LIVE_ROOT"), d.shimTop)
	if bin := cli.EnvLookup(d.env, "ZN_LIVE_BIN"); bin != "" {
		if dir := filepath.Dir(bin); filepath.Base(dir) == "bin" && filepath.Base(filepath.Dir(dir)) == ".cache" {
			roots = append(roots, filepath.Dir(filepath.Dir(dir)))
		}
	}
	for _, root := range roots {
		if root != "" && guardutil.IsFile(appPageOf(root)) {
			return root, nil
		}
	}
	if !d.hasAssets() {
		return "", nil
	}
	return extractedApp(d)
}
