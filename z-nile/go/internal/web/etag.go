package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// BuildID names this build of the daemon. It is in every entity tag, so a page that outlives a daemon upgrade asks again.
var BuildID = buildID()

func buildID() string {
	h := sha256.New()
	if bi, ok := debug.ReadBuildInfo(); ok {
		fmt.Fprint(h, bi.Main.Version)
		for _, s := range bi.Settings {
			if strings.HasPrefix(s.Key, "vcs.") {
				fmt.Fprint(h, s.Key, s.Value)
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		if st, err := os.Stat(exe); err == nil {
			fmt.Fprint(h, st.Size(), st.ModTime().UnixNano())
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// tagOf is the entity tag of the bytes a facts route read: the build and a hash of the file.
func tagOf(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + BuildID + "-" + hex.EncodeToString(sum[:16]) + `"`
}

func opaqueETagToken(tag string) string {
	s := strings.TrimSpace(tag)
	if s == "" {
		return ""
	}
	s = strings.TrimPrefix(s, "W/")
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"`)
	return s
}

// plainWeakETag normalizes any non-empty entity tag to weak form W/"<opaque>".
func plainWeakETag(tag string) string {
	tok := opaqueETagToken(tag)
	if tok == "" {
		return ""
	}
	return `W/"` + tok + `"`
}

// gzipWeakETag derives a weak gzip ETag W/"<opaque>-gzip" from plainTag, returning "" when empty.
func gzipWeakETag(plainTag string) string {
	tok := opaqueETagToken(plainTag)
	if tok == "" {
		return ""
	}
	return `W/"` + tok + `-gzip"`
}

// gzipBytes deterministically compresses plain with gzip.DefaultCompression and zero Header.ModTime.
func gzipBytes(plain []byte) ([]byte, error) {
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
	if err != nil {
		return nil, err
	}
	gw.Header.ModTime = time.Time{}
	if _, err := gw.Write(plain); err != nil {
		_ = gw.Close()
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// acceptsGzip parses an RFC 9110 Accept-Encoding header and reports whether gzip or x-gzip is accepted.
func acceptsGzip(header string) bool {
	if strings.TrimSpace(header) == "" {
		return false
	}
	accepted := false
	for _, item := range strings.Split(header, ",") {
		parts := strings.Split(item, ";")
		coding := strings.ToLower(strings.TrimSpace(parts[0]))
		if coding != "gzip" && coding != "x-gzip" {
			continue
		}
		q := 1.0
		valid := true
		for _, param := range parts[1:] {
			k, v, ok := strings.Cut(param, "=")
			if !ok {
				continue
			}
			if !strings.EqualFold(strings.TrimSpace(k), "q") {
				continue
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 1 {
				valid = false
				break
			}
			q = f
		}
		if !valid {
			continue
		}
		if q == 0 {
			return false
		}
		accepted = true
	}
	return accepted
}

// etagMatches reports whether an If-None-Match header names tag (any entry of a list, weak or strong).
func etagMatches(header, tag string) bool {
	want := strings.TrimPrefix(strings.TrimSpace(tag), "W/")
	if want == "" {
		return false
	}
	for _, p := range strings.Split(header, ",") {
		if strings.TrimPrefix(strings.TrimSpace(p), "W/") == want {
			return true
		}
	}
	return false
}

// headerCSV joins multiple RFC 9110 §5.3 header field lines with "," without allocating on the single-header fast path.
func headerCSV(h http.Header, key string) string {
	vals := h.Values(key)
	switch len(vals) {
	case 0:
		return ""
	case 1:
		return vals[0]
	default:
		return strings.Join(vals, ",")
	}
}

// servePreEncodedGzip serves a pre-encoded plain or pre-gzipped payload with Vary: Accept-Encoding and distinct weak ETags.
func servePreEncodedGzip(w http.ResponseWriter, r *http.Request, contentType string, resp PreEncodedResponse) {
	w.Header().Set("Vary", "Accept-Encoding")
	useGzip := acceptsGzip(headerCSV(r.Header, "Accept-Encoding")) && len(resp.GzipBody) > 0
	body := resp.Body
	tag := plainWeakETag(resp.ETag)
	if useGzip {
		body = resp.GzipBody
		tag = resp.GzipETag
		if tag == "" {
			tag = gzipWeakETag(resp.ETag)
		}
	}
	if tag != "" {
		w.Header().Set("ETag", tag)
		if etagMatches(headerCSV(r.Header, "If-None-Match"), tag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", contentType)
	if useGzip {
		w.Header().Set("Content-Encoding", "gzip")
	}
	_, _ = w.Write(body)
}

// serveFacts answers a facts route: the view as JSON, with its tag, Vary: Accept-Encoding, gzip negotiation,
// or 304 to a page that holds the matching representation's tag. A view with no tag is never answered with 304.
func serveFacts(w http.ResponseWriter, r *http.Request, view any, tag string) {
	w.Header().Set("Vary", "Accept-Encoding")
	useGzip := acceptsGzip(headerCSV(r.Header, "Accept-Encoding"))
	selectedTag := plainWeakETag(tag)
	if useGzip {
		selectedTag = gzipWeakETag(tag)
	}
	if selectedTag != "" {
		w.Header().Set("ETag", selectedTag)
		if etagMatches(headerCSV(r.Header, "If-None-Match"), selectedTag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	plain, err := json.Marshal(view)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(view)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if useGzip && len(plain) > 0 {
		if gz, gerr := gzipBytes(plain); gerr == nil {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(gz)
			return
		}
		if plainTag := plainWeakETag(tag); plainTag != "" {
			w.Header().Set("ETag", plainTag)
		}
	}
	_, _ = w.Write(plain)
}

// servePreEncoded answers a facts route from pre-encoded JSON bytes in RAM with ETag / 304 and gzip negotiation.
func servePreEncoded(w http.ResponseWriter, r *http.Request, body []byte, tag string) {
	servePreEncodedWithType(w, r, "application/json", body, tag)
}

func servePreEncodedWithType(w http.ResponseWriter, r *http.Request, contentType string, body []byte, tag string) {
	w.Header().Set("Vary", "Accept-Encoding")
	useGzip := acceptsGzip(headerCSV(r.Header, "Accept-Encoding")) && len(body) > 0
	selectedTag := plainWeakETag(tag)
	if useGzip {
		selectedTag = gzipWeakETag(tag)
	}
	if selectedTag != "" {
		w.Header().Set("ETag", selectedTag)
		if etagMatches(headerCSV(r.Header, "If-None-Match"), selectedTag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", contentType)
	if useGzip {
		if gz, err := gzipBytes(body); err == nil {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(gz)
			return
		}
		if plainTag := plainWeakETag(tag); plainTag != "" {
			w.Header().Set("ETag", plainTag)
		}
	}
	_, _ = w.Write(body)
}
