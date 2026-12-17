// Package livefacts holds the facts the live daemon serves (approvals.json, themes.json, units.json): how each is built from a
// tracker model, how it is read back, and the writers that replace it only when it changed.
package livefacts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"unicode/utf8"

	"znile/internal/cmd/cli"
)

// MaxPrior is the largest earlier facts file that is read back.
const MaxPrior = 8 * 1024 * 1024

// UnmarshalArrayOrEmptyObject reads a JSON list. The Luau engine's encoder writes an empty list as `{}`, so `{}` and null read as
// an empty list too; a non-empty object is refused.
func UnmarshalArrayOrEmptyObject[T any](raw []byte) ([]T, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return nil, err
		}
		if len(obj) != 0 {
			return nil, errors.New("a list was written as a non-empty object")
		}
		return []T{}, nil
	}
	var out []T
	if err := json.Unmarshal(trimmed, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []T{}
	}
	return out, nil
}

// encodeFacts writes v as one line of JSON with `<`, `>` and `&` left as they are. A string that is not valid UTF-8 is an
// error, as it was to the Luau encoder: encoding/json would write U+FFFD in its place, and the caller keeps the earlier
// file on an error (R0319 final-review-001 F2).
func encodeFacts(v any) ([]byte, error) {
	if path, ok := firstInvalidUTF8(reflect.ValueOf(v), "facts"); !ok {
		return nil, fmt.Errorf("%s is not valid UTF-8", path)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// firstInvalidUTF8 walks v's strings, map keys and raw JSON bytes, and names the first that is not valid UTF-8 (false).
func firstInvalidUTF8(v reflect.Value, path string) (string, bool) {
	switch v.Kind() {
	case reflect.String:
		return path, utf8.ValidString(v.String())
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return "", true
		}
		return firstInvalidUTF8(v.Elem(), path)
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Type().Field(i); f.IsExported() {
				if at, ok := firstInvalidUTF8(v.Field(i), path+"."+f.Name); !ok {
					return at, false
				}
			}
		}
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 { // json.RawMessage and []byte
			if v.Kind() == reflect.Slice && !utf8.Valid(v.Bytes()) {
				return path, false
			}
			return "", true
		}
		for i := range v.Len() {
			if at, ok := firstInvalidUTF8(v.Index(i), fmt.Sprintf("%s[%d]", path, i)); !ok {
				return at, false
			}
		}
	case reflect.Map:
		iter := v.MapRange()
		for iter.Next() {
			if at, ok := firstInvalidUTF8(iter.Key(), path+" key"); !ok {
				return at, false
			}
			if at, ok := firstInvalidUTF8(iter.Value(), fmt.Sprintf("%s[%v]", path, iter.Key())); !ok {
				return at, false
			}
		}
	}
	return "", true
}

// list returns a copy of in that is never nil, so it encodes as [] and not null.
func list[T any](in []T) []T {
	return append([]T{}, in...)
}

// readPrior reads a facts file of its own: a regular file, never a link, at most MaxPrior bytes.
func readPrior(path string) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if st.Size() > MaxPrior {
		return nil, fmt.Errorf("%s is too large", path)
	}
	return os.ReadFile(path)
}

// LiveDir is the folder the live daemon reads its facts from: an absolute ZN_LIVE_DIR, else the main checkout's .cache/live. Where the
// live layer is off (ZN_LIVE=off) facts go only to a folder that was named, never to the repository's own state: then it is "".
func LiveDir(root string, env []string) string {
	if named := cli.EnvLookup(env, "ZN_LIVE_DIR"); strings.HasPrefix(named, "/") {
		return named
	}
	if cli.EnvLookup(env, "ZN_LIVE") == "off" {
		return ""
	}
	return filepath.Join(root, ".cache", "live")
}
