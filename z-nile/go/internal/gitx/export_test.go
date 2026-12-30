package gitx

import (
	"sync/atomic"
	"time"
)

// The native writer's parts, for the external tests that hold them to git (f0643).

var (
	NativeBlobs     = nativeBlobs
	NativeTreeDiff  = nativeTreeDiff
	NativeCommit    = nativeCommit
	NativeUpdateRef = nativeUpdateRef
)

// NativeMktree writes one tree of entries (mode, name, object id; in git's order) as mktree would, and names it.
func NativeMktree(dir string, env []string, entries [][3]string) (string, bool) {
	es := make([]treeEntry, len(entries))
	for i, e := range entries {
		es[i] = treeEntry{Mode: e[0], Name: e[1], OID: e[2]}
	}
	content, err := encodeTreeObject(es)
	if err != nil {
		return "", false
	}
	oid := objectID("tree", content, 40)
	return oid, nativeTrees(dir, env, []treeToWrite{{entries: es, oid: oid}})
}

// IdleOf is how long r's batch process lives without a request.
func IdleOf(r *Reader) time.Duration { return r.opts.Idle }

// HasNativeRepo reports whether r currently holds a cached nativeRepo handle.
func HasNativeRepo(r *Reader) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.nativeRepo != nil
}

// NativeRefLookup opens dir's repository once, as a native write does, and returns a lookup of full ref names in it
// (each answer the ref's object name and whether it is found) and its listing of every ref.
func NativeRefLookup(dir string, env []string) (lookup func(name string) (string, bool, bool), list func() (map[string]string, bool), ok bool) {
	r, _, okRepo := writeRepo(dir, env)
	if !okRepo {
		return nil, nil, false
	}
	return func(name string) (string, bool, bool) { return r.resolveRef(name, 0) },
		func() (map[string]string, bool) { refs, _, okList := r.listRefs(); return refs, okList }, true
}

// AfterFirstRefRead runs step once, after whichever of listRefs' two reads (the loose walk, packed-refs) ends first,
// for a repository whose common folder is common, until the returned function is called.
func AfterFirstRefRead(common string, step func()) func() {
	var ran atomic.Bool
	hook := func(c string) {
		if c == common && ran.CompareAndSwap(false, true) {
			step()
		}
	}
	afterRefRead.Store(&hook)
	return func() { afterRefRead.Store(nil) }
}

// GitVar and GitBuildFilesOK run the native reader's probes of a git program, each bounded by within (f0643 F6).
func GitVar(gitPath string, env []string, name string, within time.Duration) ([]string, error) {
	return gitVarWithin(gitPath, env, lastValues(env), name, within)
}

func GitBuildFilesOK(gitPath string, within time.Duration) bool {
	_, ok := gitBuildFilesWithin(gitPath, within)
	return ok
}

// FetchChangesNothing is true when FetchAnswer answers args as a fetch that changes nothing and says nothing.
func FetchChangesNothing(dir string, env []string, args []string) bool {
	stderr, code, _, ok := FetchAnswer(dir, env, args)
	return ok && code == 0 && stderr == ""
}
