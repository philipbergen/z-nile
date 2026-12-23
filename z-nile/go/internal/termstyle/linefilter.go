package termstyle

import (
	"bytes"
	"io"
)

type lineWriter struct {
	dst       io.Writer
	styleLine func(string) string
	buf       bytes.Buffer
}

// NewLineWriter wraps dst and applies styleLine to every complete line while preserving newlines.
func NewLineWriter(dst io.Writer, styleLine func(string) string) io.WriteCloser {
	return &lineWriter{
		dst:       dst,
		styleLine: styleLine,
	}
}

func (lw *lineWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		idx := bytes.IndexByte(p, '\n')
		if idx < 0 {
			lw.buf.Write(p)
			break
		}
		lw.buf.Write(p[:idx])
		line := lw.buf.String()
		lw.buf.Reset()
		if lw.styleLine != nil {
			line = lw.styleLine(line)
		}
		if _, err := io.WriteString(lw.dst, line+"\n"); err != nil {
			return total - len(p), err
		}
		p = p[idx+1:]
	}
	return total, nil
}

func (lw *lineWriter) Close() error {
	if lw.buf.Len() == 0 {
		return nil
	}
	line := lw.buf.String()
	lw.buf.Reset()
	if lw.styleLine != nil {
		line = lw.styleLine(line)
	}
	_, err := io.WriteString(lw.dst, line)
	return err
}
