package messagio

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// orderedObject is a JSON object written in a fixed member order, as the contract's wire items
// and identity tokens are.
type orderedObject struct {
	keys   []string
	values map[string]any
}

func newOrdered() *orderedObject { return &orderedObject{values: map[string]any{}} }

func (o *orderedObject) put(key string, value any) {
	if _, present := o.values[key]; !present {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// asObject views a JSON object value, ordered or not, as a map.
func asObject(value any) (map[string]any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		return typed, typed != nil
	case *orderedObject:
		return typed.values, typed != nil
	case map[string]string:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[key] = item
		}
		return out, typed != nil
	}
	return nil, false
}

// asNumber reports a JSON number value and whether it is finite.
func asNumber(value any) (float64, bool, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true, true
	case int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		number, _ := strconv.ParseFloat(fmt.Sprint(typed), 64)
		return number, true, true
	case float32:
		return float64(typed), true, !math.IsInf(float64(typed), 0) && !math.IsNaN(float64(typed))
	case float64:
		return typed, true, !math.IsInf(typed, 0) && !math.IsNaN(typed)
	case json.Number:
		number, err := typed.Float64()
		return number, true, err == nil && !math.IsInf(number, 0)
	}
	return 0, false, false
}

// jsJSON writes compact JSON in the same byte form as JavaScript's JSON.stringify. The contract
// measures ingest bodies in UTF-8 bytes of exactly that form. A plain map is written in sorted
// key order; an orderedObject in its own order. A non-finite number or an unsupported value
// is a validation failure.
func jsJSON(value any) (string, error) {
	var out strings.Builder
	if !jsWrite(value, &out) {
		return "", validation()
	}
	return out.String(), nil
}

func jsSize(value any) int {
	text, err := jsJSON(value)
	if err != nil {
		return math.MaxInt32
	}
	return len(text)
}

func jsWrite(value any, out *strings.Builder) bool {
	switch typed := value.(type) {
	case nil:
		out.WriteString("null")
	case string:
		out.WriteString(jsString(typed))
	case bool:
		out.WriteString(strconv.FormatBool(typed))
	case []any:
		out.WriteByte('[')
		for index, item := range typed {
			if index > 0 {
				out.WriteByte(',')
			}
			if !jsWrite(item, out) {
				return false
			}
		}
		out.WriteByte(']')
	case []string:
		items := make([]any, len(typed))
		for index, item := range typed {
			items[index] = item
		}
		return jsWrite(items, out)
	case *orderedObject:
		return jsObject(typed.keys, typed.values, out)
	default:
		if object, ok := asObject(value); ok {
			keys := make([]string, 0, len(object))
			for key := range object {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			return jsObject(keys, object, out)
		}
		number, isNumber, finite := asNumber(value)
		if !isNumber || !finite {
			return false
		}
		out.WriteString(jsNumber(number))
	}
	return true
}

func jsObject(keys []string, values map[string]any, out *strings.Builder) bool {
	out.WriteByte('{')
	for index, key := range keys {
		if index > 0 {
			out.WriteByte(',')
		}
		out.WriteString(jsString(key))
		out.WriteByte(':')
		if !jsWrite(values[key], out) {
			return false
		}
	}
	out.WriteByte('}')
	return true
}

// jsNumber formats a finite double as ECMAScript Number::toString does.
func jsNumber(value float64) string {
	if value == 0 {
		return "0"
	}
	sign := ""
	if value < 0 {
		sign, value = "-", -value
	}
	scientific := strconv.FormatFloat(value, 'e', -1, 64)
	mantissa, exponentText, _ := strings.Cut(scientific, "e")
	digits := strings.Replace(mantissa, ".", "", 1)
	exponent, _ := strconv.Atoi(exponentText)
	n, k := exponent+1, len(digits)
	switch {
	case k <= n && n <= 21:
		return sign + digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return sign + digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		return sign + "0." + strings.Repeat("0", -n) + digits
	}
	rest := ""
	if k > 1 {
		rest = "." + digits[1:]
	}
	if n-1 >= 0 {
		return sign + digits[:1] + rest + "e+" + strconv.Itoa(n-1)
	}
	return sign + digits[:1] + rest + "e" + strconv.Itoa(n-1)
}

// jsString quotes s as JSON.stringify does: only quote, backslash and control characters are
// escaped, with the short forms where JavaScript uses them.
func jsString(s string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&out, `\u%04x`, r)
			} else {
				out.WriteRune(r)
			}
		}
	}
	out.WriteByte('"')
	return out.String()
}
