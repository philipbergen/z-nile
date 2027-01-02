package trackerindex

import (
	"bytes"
	"compress/gzip"
	"strings"
	"time"
)

// EncodedPayload holds pre-encoded plain and pre-gzipped HTTP response bodies alongside their distinct weak ETags.
type EncodedPayload struct {
	Body     []byte
	ETag     string
	GzipBody []byte
	GzipETag string
}

// gzipWeakETag derives a weak gzip ETag W/"<opaque>-gzip" from plainTag, returning "" when plainTag is empty.
func gzipWeakETag(plainTag string) string {
	s := strings.TrimSpace(plainTag)
	if s == "" {
		return ""
	}
	s = strings.TrimPrefix(s, "W/")
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"`)
	if s == "" {
		return ""
	}
	return `W/"` + s + `-gzip"`
}

// preGzip deterministically compresses body with gzip.DefaultCompression and zero Header.ModTime,
// pairing it with a distinct weak gzip ETag derived from plainETag.
func preGzip(body []byte, plainETag string) EncodedPayload {
	ep := EncodedPayload{
		Body:     body,
		ETag:     plainETag,
		GzipETag: gzipWeakETag(plainETag),
	}
	if len(body) == 0 {
		return ep
	}
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
	if err != nil {
		return ep
	}
	gw.Header.ModTime = time.Time{}
	if _, err := gw.Write(body); err != nil {
		_ = gw.Close()
		return ep
	}
	if err := gw.Close(); err != nil {
		return ep
	}
	ep.GzipBody = buf.Bytes()
	return ep
}
