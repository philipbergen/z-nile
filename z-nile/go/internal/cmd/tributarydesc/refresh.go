package tributarydesc

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/store"
	td "znile/internal/tributarydesc"
)

func shouldAutoRefresh(environ []string) bool {
	switch strings.ToLower(strings.TrimSpace(cli.EnvLookup(environ, "ZN_TRIB_DESC_REFRESH"))) {
	case "off", "0", "false", "no":
		return false
	case "on", "1", "true", "yes":
		return true
	}
	if cli.EnvLookup(environ, "ZN_DISPATCH") == "1" || cli.EnvLookup(environ, "ZN_PUBLISH_BROKER") != "" {
		return false
	}
	return true
}

func cleanDetachEnv(environ []string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == "ZN_BOUNDED_DEADLINE" {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func logPath(cacheBase, project, tributary string) string {
	return filepath.Join(cacheBase, project, tributary+".log")
}

// RunDetach launches the detached session-leader refresh process and exits immediately so the caller reaps it cleanly.
func RunDetach(project, tributary, repoDir string, environ []string) error {
	if err := td.ValidateName(project); err != nil {
		return err
	}
	if err := td.ValidateName(tributary); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if len(environ) == 0 {
		environ = os.Environ()
	}
	mainRoot, mrErr := cli.MainRoot(context.Background(), repoDir, environ)
	if mrErr != nil || mainRoot == "" {
		mainRoot = repoDir
	}
	cmd := exec.Command(exe, "run", "--time", "180", "--", exe, "tributary-describe", "--project", project, "--tributary", tributary, "--refresh", "--quiet", "--repo", repoDir)
	cmd.Dir = mainRoot
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cacheBase := filepath.Join(mainRoot, filepath.FromSlash(td.CacheDirRel))
	if projDir, cerr := ensureCacheDir(cacheBase, project); cerr == nil {
		lp := filepath.Join(projDir, tributary+".log")
		if checkNoSymlink(lp) == nil {
			if lf, lerr := os.OpenFile(lp, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); lerr == nil {
				cmd.Stdout = lf
				cmd.Stderr = lf
				defer func() { _ = lf.Close() }()
			}
		}
	}
	if cmd.Stdout == nil {
		if devNull, derr := os.OpenFile(os.DevNull, os.O_RDWR, 0); derr == nil {
			cmd.Stdin = devNull
			cmd.Stdout = devNull
			cmd.Stderr = devNull
			defer func() { _ = devNull.Close() }()
		}
	} else {
		if devNull, derr := os.OpenFile(os.DevNull, os.O_RDONLY, 0); derr == nil {
			cmd.Stdin = devNull
			defer func() { _ = devNull.Close() }()
		}
	}
	cmd.Env = cleanDetachEnv(environ)
	return cmd.Start()
}

// TriggerAsync silently schedules non-blocking background refreshes for the given targets.
// It never writes to parent stdout/stderr and swallows all errors.
func TriggerAsync(ctx context.Context, env guardutil.Env, targets []td.Target) {
	filtered := td.AffectedTargets(targets)
	if len(filtered) == 0 {
		return
	}
	if !shouldAutoRefresh(env.Environ) {
		return
	}
	if _, err := resolveModel(env.RepoRoot, env.Environ, ""); err != nil {
		return
	}
	mainRoot, err := cli.MainRoot(ctx, env.RepoRoot, env.Environ)
	if err != nil || mainRoot == "" {
		mainRoot = env.RepoRoot
	}
	cacheBase := filepath.Join(mainRoot, filepath.FromSlash(td.CacheDirRel))
	exe, exeErr := os.Executable()
	if exeErr != nil || strings.HasSuffix(exe, ".test") {
		cand := filepath.Join(mainRoot, "zn")
		if info, serr := os.Stat(cand); serr == nil && !info.IsDir() {
			exe = cand
		} else {
			return
		}
	}
	for _, t := range filtered {
		if td.ValidateName(t.Project) != nil || td.ValidateName(t.Tributary) != nil {
			continue
		}
		cmd := exec.Command(exe, "tributary-describe", "--detach", "--project", t.Project, "--tributary", t.Tributary, "--repo", env.RepoRoot)
		cmd.Dir = env.RepoRoot
		cmd.Env = cleanDetachEnv(env.Environ)
		if _, cerr := ensureCacheDir(cacheBase, t.Project); cerr == nil {
			lp := logPath(cacheBase, t.Project, t.Tributary)
			if checkNoSymlink(lp) == nil {
				if lf, lerr := os.OpenFile(lp, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); lerr == nil {
					cmd.Stdout = lf
					cmd.Stderr = lf
					_ = cmd.Run()
					_ = lf.Close()
					continue
				}
			}
		}
		_ = cmd.Run()
	}
}

func targetFromDoc(repoRoot string, reg projects.Registry, docPath string) []td.Target {
	full := filepath.Join(repoRoot, filepath.FromSlash(docPath))
	raw, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	fields := cli.LenientFront(string(raw))
	trib := strings.TrimSpace(fields["tributary"])
	if trib == "" {
		return nil
	}
	var projName string
	for _, p := range reg.Projects {
		if strings.HasPrefix(docPath, p.Root+"/") {
			projName = p.Name
			break
		}
	}
	if projName == "" {
		return nil
	}
	return []td.Target{{Project: projName, Tributary: trib}}
}

// TargetsForHomes resolves defined non-implicit tributary targets for the given item ID -> dir map.
func TargetsForHomes(repoRoot string, homes map[string]string) []td.Target {
	if len(homes) == 0 {
		return nil
	}
	reg, err := projects.Load(repoRoot)
	if err != nil {
		return nil
	}
	var out []td.Target
	for id, dir := range homes {
		if id == "" || dir == "" {
			continue
		}
		out = append(out, targetFromDoc(repoRoot, reg, dir+"/"+id+".md")...)
	}
	return td.AffectedTargets(out)
}

// TargetsForItem resolves tributary targets for one item directory, including raft members when includeMembers is true.
func TargetsForItem(repoRoot, id, itemDir string, includeMembers bool) []td.Target {
	if id == "" || itemDir == "" {
		return nil
	}
	reg, err := projects.Load(repoRoot)
	if err != nil {
		return nil
	}
	docPath := itemDir + "/" + id + ".md"
	out := targetFromDoc(repoRoot, reg, docPath)
	if !includeMembers {
		return td.AffectedTargets(out)
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(docPath)))
	if err != nil {
		return td.AffectedTargets(out)
	}
	fields := cli.LenientFront(string(raw))
	if tracker, terr := store.OpenTracker(repoRoot); terr == nil {
		for _, mid := range frontmatter.IDList(fields["issues"]) {
			if item, ferr := tracker.Find(mid); ferr == nil && item != nil {
				out = append(out, targetFromDoc(repoRoot, reg, item.Doc)...)
			}
		}
	}
	return td.AffectedTargets(out)
}

// TargetsForRaft resolves tributary targets for a landed raft and all of its member issues.
func TargetsForRaft(repoRoot string, tracker *store.Tracker, raft store.Item) []td.Target {
	if tracker == nil {
		return nil
	}
	var out []td.Target
	out = append(out, targetFromDoc(repoRoot, tracker.Registry, raft.Doc)...)
	if raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(raft.Doc))); err == nil {
		fields := cli.LenientFront(string(raw))
		for _, mid := range frontmatter.IDList(fields["issues"]) {
			if item, ferr := tracker.Find(mid); ferr == nil && item != nil {
				out = append(out, targetFromDoc(repoRoot, tracker.Registry, item.Doc)...)
			}
		}
	}
	return td.AffectedTargets(out)
}
