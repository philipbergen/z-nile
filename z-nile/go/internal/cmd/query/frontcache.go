package query

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var listKeys = []string{"slug", "title", "type", "raft", "tributary", "status", "wont_do", "issues"}

const (
	listCacheHeader   = "zn-list-front v1 slug,title,type,raft,tributary,status,wont_do,issues"
	listCacheFileName = "list-front.v1"
	maxListCacheBytes = 32 << 20
	listCacheRacyAge  = 2 * time.Second
)

type docStatKey struct {
	ino     uint64
	size    uint64
	mtimeNs int64
	ctimeNs int64
	ok      bool
}

type cachedDocEntry struct {
	key    docStatKey
	fields [8]string
}

type frontCache struct {
	entries map[string]cachedDocEntry
	valid   bool
}

func fieldsFromMap(fm map[string]string) [8]string {
	var out [8]string
	for i, k := range listKeys {
		out[i] = fm[k]
	}
	return out
}

func listCachePaths(dir string) (cacheDir, znDir, filePath string) {
	znDir = filepath.Join(dir, ".cache", "zn")
	cacheDir = filepath.Dir(znDir)
	filePath = filepath.Join(znDir, listCacheFileName)
	return cacheDir, znDir, filePath
}

func isPlainCacheDir(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&fs.ModeSymlink == 0 && st.IsDir()
}

func readFrontCache(dir string) *frontCache {
	cacheDir, znDir, filePath := listCachePaths(dir)
	if !isPlainCacheDir(cacheDir) || !isPlainCacheDir(znDir) {
		return &frontCache{}
	}
	f, err := os.OpenFile(filePath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return &frontCache{}
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxListCacheBytes {
		return &frontCache{}
	}
	buf, ok := readExactCapped(f, st.Size(), maxListCacheBytes)
	if !ok {
		return &frontCache{}
	}
	entries, ok := parseFrontCache(buf)
	if !ok {
		return &frontCache{}
	}
	return &frontCache{entries: entries, valid: true}
}

func readExactCapped(r io.Reader, size, capBytes int64) ([]byte, bool) {
	if size < 0 || size > capBytes {
		return nil, false
	}
	buf := make([]byte, size+1)
	n, err := io.ReadFull(r, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, false
	}
	if int64(n) != size || int64(n) > capBytes {
		return nil, false
	}
	return buf[:n], true
}

func parseFrontCache(raw []byte) (map[string]cachedDocEntry, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	data := string(raw)
	data = strings.TrimSuffix(data, "\n")
	nl := strings.IndexByte(data, '\n')
	header := data
	rest := ""
	if nl >= 0 {
		header = data[:nl]
		rest = data[nl+1:]
	}
	if header != listCacheHeader {
		return nil, false
	}
	entries := make(map[string]cachedDocEntry, strings.Count(rest, "\n")+1)
	if nl < 0 {
		return entries, true
	}
	for {
		var line string
		if idx := strings.IndexByte(rest, '\n'); idx >= 0 {
			line = rest[:idx]
			rest = rest[idx+1:]
		} else {
			line = rest
			rest = ""
		}
		var cols [13]string
		rem := line
		for c := 0; c < 12; c++ {
			tab := strings.IndexByte(rem, '\t')
			if tab < 0 {
				return nil, false
			}
			cols[c] = rem[:tab]
			rem = rem[tab+1:]
		}
		if strings.IndexByte(rem, '\t') >= 0 {
			return nil, false
		}
		cols[12] = rem

		rel := cols[0]
		if rel == "" {
			return nil, false
		}
		ino, err1 := strconv.ParseUint(cols[1], 10, 64)
		size, err2 := strconv.ParseUint(cols[2], 10, 64)
		mtimeNs, err3 := strconv.ParseInt(cols[3], 10, 64)
		ctimeNs, err4 := strconv.ParseInt(cols[4], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			return nil, false
		}
		var fields [8]string
		for i := range listKeys {
			v, ok := unescapeCacheVal(cols[5+i])
			if !ok {
				return nil, false
			}
			fields[i] = v
		}
		entries[rel] = cachedDocEntry{
			key: docStatKey{
				ino:     ino,
				size:    size,
				mtimeNs: mtimeNs,
				ctimeNs: ctimeNs,
				ok:      true,
			},
			fields: fields,
		}
		if rest == "" {
			break
		}
	}
	return entries, true
}

func writeFrontCache(dir string, docs []scannedDoc, start time.Time) {
	cacheDir, znDir, filePath := listCachePaths(dir)
	if !isPlainCacheDir(cacheDir) {
		return
	}
	if st, err := os.Lstat(znDir); errors.Is(err, fs.ErrNotExist) {
		if err := os.Mkdir(znDir, 0o755); err != nil {
			return
		}
	} else if err != nil || st.Mode()&fs.ModeSymlink != 0 || !st.IsDir() {
		return
	}
	if !isPlainCacheDir(znDir) {
		return
	}
	if st, err := os.Lstat(filePath); err == nil {
		if st.Mode()&fs.ModeSymlink != 0 || !st.Mode().IsRegular() {
			return
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return
	}

	cutoff := start.Add(-listCacheRacyAge).UnixNano()
	var buf bytes.Buffer
	buf.Grow(len(docs)*160 + len(listCacheHeader) + 2)
	buf.WriteString(listCacheHeader)
	buf.WriteByte('\n')
	for i := range docs {
		d := &docs[i]
		if !d.exists || d.readErr != nil || !d.key.ok || d.relDoc == "" {
			continue
		}
		if d.key.mtimeNs >= cutoff || d.key.ctimeNs >= cutoff {
			continue
		}
		if strings.ContainsAny(d.relDoc, "\t\n\r") {
			continue
		}
		buf.WriteString(d.relDoc)
		buf.WriteByte('\t')
		buf.WriteString(strconv.FormatUint(d.key.ino, 10))
		buf.WriteByte('\t')
		buf.WriteString(strconv.FormatUint(d.key.size, 10))
		buf.WriteByte('\t')
		buf.WriteString(strconv.FormatInt(d.key.mtimeNs, 10))
		buf.WriteByte('\t')
		buf.WriteString(strconv.FormatInt(d.key.ctimeNs, 10))
		for _, v := range d.fields {
			buf.WriteByte('\t')
			writeEscapedCacheVal(&buf, v)
		}
		buf.WriteByte('\n')
	}

	var rnd [4]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return
	}
	tmpPath := filepath.Join(znDir, fmt.Sprintf("%s.%d.%s", listCacheFileName, os.Getpid(), hex.EncodeToString(rnd[:])))
	f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return
	}
	_, werr := f.Write(buf.Bytes())
	cerr := f.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmpPath)
		return
	}
	if err := os.Rename(tmpPath, filePath); err != nil {
		_ = os.Remove(tmpPath)
	}
}

func writeEscapedCacheVal(buf *bytes.Buffer, s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			buf.WriteString(`\\`)
		case '\t':
			buf.WriteString(`\t`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		default:
			buf.WriteByte(s[i])
		}
	}
}

func unescapeCacheVal(s string) (string, bool) {
	if !strings.ContainsRune(s, '\\') {
		return s, true
	}
	var out strings.Builder
	out.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			out.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			return "", false
		}
		i++
		switch s[i] {
		case '\\':
			out.WriteByte('\\')
		case 't':
			out.WriteByte('\t')
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		default:
			return "", false
		}
	}
	return out.String(), true
}
