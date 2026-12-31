package board

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type fieldInfo struct {
	index     int
	name      string
	omitempty bool
}

var structFieldsCache sync.Map // reflect.Type -> []fieldInfo

func cachedStructFields(t reflect.Type) []fieldInfo {
	if cached, ok := structFieldsCache.Load(t); ok {
		return cached.([]fieldInfo)
	}
	fields := make([]fieldInfo, 0, t.NumField())
	for i := range t.NumField() {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}
		name, opts, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		fields = append(fields, fieldInfo{
			index:     i,
			name:      name,
			omitempty: opts == "omitempty",
		})
	}
	slices.SortFunc(fields, func(a, b fieldInfo) int {
		return strings.Compare(a.name, b.name)
	})
	actual, _ := structFieldsCache.LoadOrStore(t, fields)
	return actual.([]fieldInfo)
}

const hexDigits = "0123456789abcdef"

func writeJSONString(buf *bytes.Buffer, s string) {
	buf.WriteByte('"')
	start := 0
	for i := range len(s) {
		c := s[i]
		if c != '"' && c != '\\' && c != '\n' && c != '\r' && c != '\t' && c != '<' && c >= 0x20 && c != 0x7f {
			continue
		}
		if i > start {
			buf.WriteString(s[start:i])
		}
		switch c {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		default:
			var esc [6]byte
			esc[0] = '\\'
			esc[1] = 'u'
			esc[2] = '0'
			esc[3] = '0'
			esc[4] = hexDigits[c>>4]
			esc[5] = hexDigits[c&0x0f]
			buf.Write(esc[:])
		}
		start = i + 1
	}
	if start < len(s) {
		buf.WriteString(s[start:])
	}
	buf.WriteByte('"')
}

func writeJSONValue(buf *bytes.Buffer, v reflect.Value) (bool, error) {
	switch v.Kind() {
	case reflect.Invalid:
		return false, nil
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return false, nil
		}
		return writeJSONValue(buf, v.Elem())
	case reflect.String:
		writeJSONString(buf, v.String())
		return true, nil
	case reflect.Bool:
		if v.Bool() {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
		return true, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		var tmp [24]byte
		buf.Write(strconv.AppendInt(tmp[:0], v.Int(), 10))
		return true, nil
	case reflect.Float32, reflect.Float64:
		if f := v.Float(); !math.IsNaN(f) && !math.IsInf(f, 0) {
			var tmp [32]byte
			buf.Write(strconv.AppendFloat(tmp[:0], f, 'f', -1, 64))
			return true, nil
		}
		return false, fmt.Errorf("board data holds a number JSON cannot write: %v", v.Float())
	case reflect.Slice, reflect.Array:
		buf.WriteByte('[')
		wroteAny := false
		for i := range v.Len() {
			saved := buf.Len()
			if wroteAny {
				buf.WriteByte(',')
			}
			wrote, err := writeJSONValue(buf, v.Index(i))
			if err != nil {
				return false, err
			}
			if !wrote {
				buf.Truncate(saved)
				continue
			}
			wroteAny = true
		}
		buf.WriteByte(']')
		return true, nil
	case reflect.Map:
		n := v.Len()
		if n == 0 {
			buf.WriteString("[]")
			return true, nil
		}
		keys := make([]string, 0, n)
		for it := v.MapRange(); it.Next(); {
			if it.Key().Kind() != reflect.String {
				return false, fmt.Errorf("board data cannot hold a map with %s keys", it.Key().Kind())
			}
			keys = append(keys, it.Key().String())
		}
		slices.Sort(keys)
		startObj := buf.Len()
		buf.WriteByte('{')
		wroteAny := false
		for _, k := range keys {
			mv := v.MapIndex(reflect.ValueOf(k))
			saved := buf.Len()
			if wroteAny {
				buf.WriteByte(',')
			}
			writeJSONString(buf, k)
			buf.WriteByte(':')
			wrote, err := writeJSONValue(buf, mv)
			if err != nil {
				return false, err
			}
			if !wrote {
				buf.Truncate(saved)
				continue
			}
			wroteAny = true
		}
		if !wroteAny {
			buf.Truncate(startObj)
			buf.WriteString("[]")
			return true, nil
		}
		buf.WriteByte('}')
		return true, nil
	case reflect.Struct:
		fields := cachedStructFields(v.Type())
		startObj := buf.Len()
		buf.WriteByte('{')
		wroteAny := false
		for i := range fields {
			f := fields[i]
			fv := v.Field(f.index)
			if f.omitempty && (fv.IsZero() || fv.Kind() == reflect.Slice && fv.Len() == 0) {
				continue
			}
			saved := buf.Len()
			if wroteAny {
				buf.WriteByte(',')
			}
			writeJSONString(buf, f.name)
			buf.WriteByte(':')
			wrote, err := writeJSONValue(buf, fv)
			if err != nil {
				return false, err
			}
			if !wrote {
				buf.Truncate(saved)
				continue
			}
			wroteAny = true
		}
		if !wroteAny {
			buf.Truncate(startObj)
			buf.WriteString("[]")
			return true, nil
		}
		buf.WriteByte('}')
		return true, nil
	}
	return false, fmt.Errorf("board data cannot hold a %s", v.Kind())
}

// EncodeJSONTo writes v as deterministic JSON directly into buf: keys sorted, unset fields left out,
// empty lists and objects as `[]`, and `<` escaped so that no text of the data can end the page's <script>.
func EncodeJSONTo(buf *bytes.Buffer, v any) error {
	_, err := writeJSONValue(buf, reflect.ValueOf(v))
	return err
}

// EncodeJSON writes v as JSON that is the same for the same data: keys sorted, unset fields left out, empty lists and objects as `[]`,
// and `<` escaped so that no text of the data can end the page's <script>.
func EncodeJSON(v any) (string, error) {
	var buf bytes.Buffer
	if err := EncodeJSONTo(&buf, v); err != nil {
		return "", err
	}
	return buf.String(), nil
}
