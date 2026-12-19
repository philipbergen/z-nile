package gitx

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// catResult is one answer of git cat-file --batch: the object's id, type and content, or missing.
type catResult struct {
	Spec    string
	OID     string
	Type    string
	Content []byte
	Missing bool
}

// catFileBatch reads every spec through ONE git cat-file --batch process. A spec git cannot resolve is Missing; a
// malformed header or a failing git is an error (fail closed).
func catFileBatch(ctx context.Context, dir string, env []string, specs []string) ([]catResult, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	var in bytes.Buffer
	for _, s := range specs {
		if s == "" || strings.ContainsAny(s, "\n\r\x00") {
			return nil, fmt.Errorf("git cat-file --batch: invalid object name %q", s)
		}
		in.WriteString(s)
		in.WriteByte('\n')
	}
	if objs, found, ok := ReadObjects(ctx, dir, env, specs); ok {
		results := make([]catResult, len(specs))
		for i, spec := range specs {
			if !found[i] {
				results[i] = catResult{Spec: spec, Missing: true}
				continue
			}
			results[i] = catResult{Spec: spec, OID: objs[i].OID, Type: objs[i].Type, Content: objs[i].Data}
		}
		return results, nil
	}
	stdout, stderr, err := RunEnv(ctx, dir, env, in.Bytes(), "cat-file", "--batch")
	if err != nil {
		return nil, fmt.Errorf("git cat-file --batch: %s (%w)", strings.TrimSpace(stderr), err)
	}
	return parseCatFileBatch(specs, []byte(stdout))
}

// ReadObjects reads every rev through ctx's Reader (its session's, else the process's pooled one): found[i] is false
// for a rev that names nothing, as `git cat-file --batch` answers "missing" or "ambiguous". ok is false when no Reader
// serves (a stand-in git, no folder), a rev reads the index or starts with "-", or any read fails: the caller then
// reads as it always did.
func ReadObjects(ctx context.Context, dir string, env []string, revs []string) (objs []Object, found []bool, ok bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	for _, rev := range revs {
		if rev == "" || strings.HasPrefix(rev, ":") || strings.HasPrefix(rev, "-") || strings.ContainsAny(rev, "\n\r\x00") {
			return nil, nil, false
		}
	}
	r := ReaderFor(ctx, ReaderOptions{Dir: dir, Env: env})
	if r == nil {
		return nil, nil, false
	}
	objs = make([]Object, len(revs))
	found = make([]bool, len(revs))
	for i, rev := range revs {
		obj, has, err := r.Read(rev)
		if err != nil {
			return nil, nil, false
		}
		objs[i], found[i] = obj, has
	}
	return objs, found, true
}

// parseCatFileBatch is the one reader of git cat-file --batch output for the specs asked, in order.
func parseCatFileBatch(specs []string, out []byte) ([]catResult, error) {
	r := bufio.NewReader(bytes.NewReader(out))
	results := make([]catResult, 0, len(specs))
	for _, spec := range specs {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("git cat-file --batch: no answer for %q", spec)
		}
		header = strings.TrimSuffix(header, "\n")
		if strings.HasSuffix(header, " missing") || strings.HasSuffix(header, " ambiguous") {
			results = append(results, catResult{Spec: spec, Missing: true})
			continue
		}
		fields := strings.Fields(header)
		if len(fields) != 3 || !isHexOID(fields[0]) {
			return nil, fmt.Errorf("git cat-file --batch: malformed header %q for %q", header, spec)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 {
			return nil, fmt.Errorf("git cat-file --batch: malformed size in %q", header)
		}
		content := make([]byte, size)
		if _, err := io.ReadFull(r, content); err != nil {
			return nil, fmt.Errorf("git cat-file --batch: short object %s: %w", fields[0], err)
		}
		if nl, err := r.ReadByte(); err != nil || nl != '\n' {
			return nil, fmt.Errorf("git cat-file --batch: object %s is not newline-terminated", fields[0])
		}
		results = append(results, catResult{Spec: spec, OID: strings.ToLower(fields[0]), Type: fields[1], Content: content})
	}
	return results, nil
}

// BatchReadOIDsEnv reads every blob named by oids through one git cat-file --batch --buffer process.
func BatchReadOIDsEnv(ctx context.Context, dir string, env []string, oids []string) (map[string][]byte, error) {
	if len(oids) == 0 {
		return map[string][]byte{}, nil
	}
	seen := make(map[string]bool, len(oids))
	unique := make([]string, 0, len(oids))
	var in bytes.Buffer
	for _, raw := range oids {
		if !isHexOID(raw) {
			return nil, fmt.Errorf("git cat-file --batch: invalid object id %q", raw)
		}
		oid := strings.ToLower(raw)
		if seen[oid] {
			continue
		}
		seen[oid] = true
		unique = append(unique, oid)
		in.WriteString(oid)
		in.WriteByte('\n')
	}
	stdout, stderr, err := RunEnv(ctx, dir, env, in.Bytes(), "cat-file", "--batch", "--buffer")
	if err != nil {
		return nil, fmt.Errorf("git cat-file --batch --buffer: %s (%w)", strings.TrimSpace(stderr), err)
	}
	results, err := parseCatFileBatch(unique, []byte(stdout))
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(results))
	for _, res := range results {
		if res.Missing {
			return nil, fmt.Errorf("git cat-file --batch: object %s is missing", res.Spec)
		}
		if res.Type != "blob" {
			return nil, fmt.Errorf("git cat-file --batch: object %s is a %s, not a blob", res.Spec, res.Type)
		}
		out[res.Spec] = res.Content
	}
	return out, nil
}

// BatchReadEnv reads every rev:path blob in paths through ONE git cat-file --batch process. A path absent at rev is
// left out of the map; a path that names a tree, a malformed answer or a failing git is an error.
func BatchReadEnv(ctx context.Context, dir string, env []string, rev string, paths []string) (map[string][]byte, error) {
	if rev == "" || strings.HasPrefix(rev, "-") {
		return nil, fmt.Errorf("invalid revision %q", rev)
	}
	specs := make([]string, len(paths))
	for i, p := range paths {
		if _, err := validateTreePath(p); err != nil {
			return nil, err
		}
		specs[i] = rev + ":" + p
	}
	results, err := catFileBatch(ctx, dir, env, specs)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(paths))
	for i, res := range results {
		if res.Missing {
			continue
		}
		if res.Type != "blob" {
			return nil, fmt.Errorf("%s:%s is a %s, not a file", rev, paths[i], res.Type)
		}
		out[paths[i]] = res.Content
	}
	return out, nil
}

// HashObjectsEnv writes every content into git's object store as a blob and returns their object IDs in order: one
// git hash-object for one blob, and ONE git hash-object -w --stdin-paths for several, from a private temporary folder
// (under TMPDIR) removed before it returns.
func HashObjectsEnv(ctx context.Context, dir string, env []string, contents [][]byte) ([]string, error) {
	switch len(contents) {
	case 0:
		return nil, nil
	}
	if oids, ok := nativeBlobs(dir, env, contents); ok {
		return oids, nil
	}
	switch len(contents) {
	case 1:
		oid, err := HashObjectEnv(ctx, dir, env, contents[0])
		if err != nil {
			return nil, err
		}
		return []string{oid}, nil
	}
	tmp, err := os.MkdirTemp("", "zn-blobs-*")
	if err != nil {
		return nil, fmt.Errorf("hash objects: %w", err)
	}
	defer os.RemoveAll(tmp)
	var in bytes.Buffer
	for i, c := range contents {
		p := filepath.Join(tmp, strconv.Itoa(i))
		if err := os.WriteFile(p, c, 0o600); err != nil {
			return nil, fmt.Errorf("hash objects: %w", err)
		}
		in.WriteString(p)
		in.WriteByte('\n')
	}
	stdout, stderr, err := RunEnv(ctx, dir, env, in.Bytes(), "hash-object", "-w", "--no-filters", "--stdin-paths")
	if err != nil {
		return nil, fmt.Errorf("git hash-object --stdin-paths: %s (%w)", strings.TrimSpace(stderr), err)
	}
	oids := strings.Fields(stdout)
	if len(oids) != len(contents) {
		return nil, fmt.Errorf("git hash-object --stdin-paths returned %d ids for %d blobs", len(oids), len(contents))
	}
	for _, oid := range oids {
		if !isHexOID(oid) {
			return nil, fmt.Errorf("git hash-object returned invalid oid %q", oid)
		}
	}
	return oids, nil
}

// treeEntry is one entry of a git tree object as stored: its raw mode, its name and its object id (hex).
type treeEntry struct {
	Mode string
	Name string
	OID  string
}

func (e treeEntry) isTree() bool { return e.Mode == "40000" || e.Mode == "040000" }

// parseTreeObject reads the binary content of a tree object whose ids are hexLen hex digits long (40 or 64).
func parseTreeObject(content []byte, hexLen int) ([]treeEntry, error) {
	raw := hexLen / 2
	var out []treeEntry
	for len(content) > 0 {
		sp := bytes.IndexByte(content, ' ')
		if sp <= 0 {
			return nil, errors.New("malformed tree object: no mode")
		}
		mode := string(content[:sp])
		content = content[sp+1:]
		nul := bytes.IndexByte(content, 0)
		if nul <= 0 {
			return nil, errors.New("malformed tree object: no name")
		}
		name := string(content[:nul])
		content = content[nul+1:]
		if len(content) < raw {
			return nil, errors.New("malformed tree object: short id")
		}
		out = append(out, treeEntry{Mode: mode, Name: name, OID: hex.EncodeToString(content[:raw])})
		content = content[raw:]
	}
	return out, nil
}

// treeSortKey is git's order of tree entries: a tree sorts as if its name ended in '/'.
func treeSortKey(e treeEntry) string {
	if e.isTree() {
		return e.Name + "/"
	}
	return e.Name
}

// encodeTreeObject is the canonical content of a tree of entries (sorted in git's order by the caller).
func encodeTreeObject(entries []treeEntry) ([]byte, error) {
	var buf bytes.Buffer
	for _, e := range entries {
		mode := e.Mode
		if mode == "040000" {
			mode = "40000"
		}
		id, err := hex.DecodeString(e.OID)
		if err != nil {
			return nil, fmt.Errorf("invalid object id %q in tree entry %s", e.OID, e.Name)
		}
		buf.WriteString(mode)
		buf.WriteByte(' ')
		buf.WriteString(e.Name)
		buf.WriteByte(0)
		buf.Write(id)
	}
	return buf.Bytes(), nil
}

// objectID is git's id of an object of typ with content, in the hash of an id hexLen digits long.
func objectID(typ string, content []byte, hexLen int) string {
	header := fmt.Sprintf("%s %d\x00", typ, len(content))
	if hexLen == 64 {
		h := sha256.New()
		h.Write([]byte(header))
		h.Write(content)
		return hex.EncodeToString(h.Sum(nil))
	}
	h := sha1.New()
	h.Write([]byte(header))
	h.Write(content)
	return hex.EncodeToString(h.Sum(nil))
}

// BlobID is git's id of a blob with content in a repository whose ids are hexLen digits long (40 or 64), computed
// with no git process and nothing written.
func BlobID(content []byte, hexLen int) string { return objectID("blob", content, hexLen) }

// execErrorCode is the exit code of a finished git, or -1.
func execErrorCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	if err == nil {
		return 0
	}
	return -1
}
