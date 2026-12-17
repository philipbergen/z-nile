// Package assets carries the static, non-executable files a standalone zn serves or copies (c0524): the app page and its
// script, the tracker templates and the vendored Markdown renderer. A plain `go build ./cmd/zn` embeds nothing and reads
// those files from the checkout it runs in; znbuild.sh stages them under embedded/ and builds with -tags zn_assets.
package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"path"
	"sort"
)

// source is the embedded tree with embedded/ stripped (app/, templates/, vendor/), or nil in a build without
// -tags zn_assets. Tests swap it.
var source = embeddedFS()

// HasEmbedded reports whether this binary carries the static assets (a standalone znbuild.sh build).
func HasEmbedded() bool {
	return len(files(source)) > 0
}

// AssetID is the first 12 hex digits of the SHA-256 over the embedded files' sorted paths and contents ("" when none).
func AssetID() string {
	names := files(source)
	if len(names) == 0 {
		return ""
	}
	h := sha256.New()
	for _, n := range names {
		b, err := fs.ReadFile(source, n)
		if err != nil {
			return ""
		}
		h.Write([]byte(n))
		h.Write([]byte{0})
		h.Write([]byte(hex.EncodeToString(sumOf(b))))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// AppFile reads app/<name> (index.html, live.js) from the embedded files.
func AppFile(name string) ([]byte, bool) { return read("app", name) }

// Template reads templates/<rel> (issue/doc.md, raft/check.sh, prompt.md, board.html, ...) from the embedded files.
func Template(rel string) ([]byte, bool) { return read("templates", rel) }

// VendorFile reads vendor/<name> (marked.umd.js) from the embedded files.
func VendorFile(name string) ([]byte, bool) { return read("vendor", name) }

// read returns the embedded file dir/rel; a name that escapes dir, or any missing file, is not there.
func read(dir, rel string) ([]byte, bool) {
	if source == nil || rel == "" || !fs.ValidPath(rel) {
		return nil, false
	}
	b, err := fs.ReadFile(source, path.Join(dir, rel))
	if err != nil {
		return nil, false
	}
	return b, true
}

// files lists every regular file in fsys, sorted; nil for no tree.
func files(fsys fs.FS) []string {
	if fsys == nil {
		return nil
	}
	var out []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		return nil
	}
	sort.Strings(out)
	return out
}

// sumOf is the SHA-256 of b.
func sumOf(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}
