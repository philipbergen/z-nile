package board

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

func encodeString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := range len(s) {
		switch c := s[i]; {
		case c == '"':
			b.WriteString(`\"`)
		case c == '\\':
			b.WriteString(`\\`)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\r':
			b.WriteString(`\r`)
		case c == '\t':
			b.WriteString(`\t`)
		case c == '<' || c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, `\u%04x`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// encodeObject writes the set members of an object by key; one with none is `[]`, as every empty table is.
func encodeObject(members map[string]reflect.Value) (string, error) {
	keys := make([]string, 0, len(members))
	for k := range members {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := []string{}
	for _, k := range keys {
		text, err := encodeValue(members[k])
		if err != nil {
			return "", err
		}
		if text != "" {
			parts = append(parts, encodeString(k)+":"+text)
		}
	}
	if len(parts) == 0 {
		return "[]", nil
	}
	return "{" + strings.Join(parts, ",") + "}", nil
}

// structMembers returns a struct's fields by their json name: `-` is left out, and `omitempty` leaves out a zero value or empty list.
func structMembers(v reflect.Value) map[string]reflect.Value {
	out := make(map[string]reflect.Value)
	for i := range v.NumField() {
		field := v.Type().Field(i)
		name, opts, _ := strings.Cut(field.Tag.Get("json"), ",")
		value := v.Field(i)
		if !field.IsExported() || name == "-" {
			continue
		}
		if opts == "omitempty" && (value.IsZero() || value.Kind() == reflect.Slice && value.Len() == 0) {
			continue
		}
		if name == "" {
			name = field.Name
		}
		out[name] = value
	}
	return out
}

// encodeValue returns the JSON text of v, "" for an unset pointer or interface, which whoever holds it leaves out.
func encodeValue(v reflect.Value) (string, error) {
	switch v.Kind() {
	case reflect.Invalid:
		return "", nil
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return "", nil
		}
		return encodeValue(v.Elem())
	case reflect.String:
		return encodeString(v.String()), nil
	case reflect.Bool:
		return strconv.FormatBool(v.Bool()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10), nil
	case reflect.Float32, reflect.Float64:
		if f := v.Float(); !math.IsNaN(f) && !math.IsInf(f, 0) {
			return strconv.FormatFloat(f, 'f', -1, 64), nil
		}
		return "", fmt.Errorf("board data holds a number JSON cannot write: %v", v.Float())
	case reflect.Slice, reflect.Array:
		parts := []string{}
		for i := range v.Len() {
			text, err := encodeValue(v.Index(i))
			if err != nil {
				return "", err
			}
			if text != "" {
				parts = append(parts, text)
			}
		}
		return "[" + strings.Join(parts, ",") + "]", nil
	case reflect.Map:
		members := make(map[string]reflect.Value, v.Len())
		for it := v.MapRange(); it.Next(); {
			if it.Key().Kind() != reflect.String {
				return "", fmt.Errorf("board data cannot hold a map with %s keys", it.Key().Kind())
			}
			members[it.Key().String()] = it.Value()
		}
		return encodeObject(members)
	case reflect.Struct:
		return encodeObject(structMembers(v))
	}
	return "", fmt.Errorf("board data cannot hold a %s", v.Kind())
}

// EncodeJSON writes v as JSON that is the same for the same data: keys sorted, unset fields left out, empty lists and objects as `[]`,
// and `<` escaped so that no text of the data can end the page's <script>.
func EncodeJSON(v any) (string, error) {
	return encodeValue(reflect.ValueOf(v))
}
