package messagio

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// parseJSON is the strict bounded decoder every answer goes through. It rejects invalid UTF-8,
// duplicate members, unpaired surrogate escapes, nesting deeper than 32 and any number that is
// not an integer within int64. Objects decode to map[string]any, arrays to []any, numbers to
// int64.
func parseJSON(raw []byte) (any, error) {
	if !utf8.Valid(raw) {
		return nil, protocol()
	}
	p := &jsonParser{text: string(raw)}
	value, ok := p.value(0)
	p.space()
	if !ok || p.pos != len(p.text) {
		return nil, protocol()
	}
	return value, nil
}

type jsonParser struct {
	text string
	pos  int
}

func (p *jsonParser) space() {
	for p.pos < len(p.text) && strings.IndexByte(" \t\r\n", p.text[p.pos]) >= 0 {
		p.pos++
	}
}

func (p *jsonParser) peek(c byte) bool {
	if p.pos < len(p.text) && p.text[p.pos] == c {
		p.pos++
		return true
	}
	return false
}

func (p *jsonParser) value(depth int) (any, bool) {
	if depth > 32 {
		return nil, false
	}
	p.space()
	if p.pos >= len(p.text) {
		return nil, false
	}
	switch c := p.text[p.pos]; {
	case c == '"':
		p.pos++
		return p.string()
	case c == '{':
		p.pos++
		return p.object(depth)
	case c == '[':
		p.pos++
		return p.array(depth)
	case strings.HasPrefix(p.text[p.pos:], "true"):
		p.pos += 4
		return true, true
	case strings.HasPrefix(p.text[p.pos:], "false"):
		p.pos += 5
		return false, true
	case strings.HasPrefix(p.text[p.pos:], "null"):
		p.pos += 4
		return nil, true
	default:
		return p.number()
	}
}

func (p *jsonParser) object(depth int) (any, bool) {
	result := map[string]any{}
	p.space()
	if p.peek('}') {
		return result, true
	}
	for {
		p.space()
		if !p.peek('"') {
			return nil, false
		}
		key, ok := p.string()
		if !ok {
			return nil, false
		}
		if _, duplicate := result[key]; duplicate {
			return nil, false
		}
		p.space()
		if !p.peek(':') {
			return nil, false
		}
		value, ok := p.value(depth + 1)
		if !ok {
			return nil, false
		}
		result[key] = value
		p.space()
		if p.peek('}') {
			return result, true
		}
		if !p.peek(',') {
			return nil, false
		}
	}
}

func (p *jsonParser) array(depth int) (any, bool) {
	result := []any{}
	p.space()
	if p.peek(']') {
		return result, true
	}
	for {
		value, ok := p.value(depth + 1)
		if !ok {
			return nil, false
		}
		result = append(result, value)
		p.space()
		if p.peek(']') {
			return result, true
		}
		if !p.peek(',') {
			return nil, false
		}
	}
}

func (p *jsonParser) number() (any, bool) {
	start := p.pos
	for p.pos < len(p.text) && strings.IndexByte("0123456789.eE+-", p.text[p.pos]) >= 0 {
		p.pos++
	}
	text := p.text[start:p.pos]
	if !integerPattern.MatchString(text) {
		return nil, false
	}
	value, err := strconv.ParseInt(text, 10, 64)
	return value, err == nil
}

func (p *jsonParser) string() (string, bool) {
	var out strings.Builder
	for p.pos < len(p.text) {
		c := p.text[p.pos]
		p.pos++
		switch {
		case c == '"':
			return out.String(), true
		case c < 0x20:
			return "", false
		case c != '\\':
			out.WriteByte(c)
			continue
		}
		if p.pos >= len(p.text) {
			return "", false
		}
		escaped := p.text[p.pos]
		p.pos++
		switch escaped {
		case '"', '\\', '/':
			out.WriteByte(escaped)
		case 'b':
			out.WriteByte('\b')
		case 'f':
			out.WriteByte('\f')
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case 'u':
			r, ok := p.unicode()
			if !ok {
				return "", false
			}
			out.WriteRune(r)
		default:
			return "", false
		}
	}
	return "", false
}

// unicode reads one \u escape, pairing a surrogate with the low half that must follow it.
func (p *jsonParser) unicode() (rune, bool) {
	high, ok := p.hex()
	if !ok {
		return 0, false
	}
	if !utf16.IsSurrogate(high) {
		return high, true
	}
	if high >= 0xDC00 || !strings.HasPrefix(p.text[p.pos:], `\u`) {
		return 0, false
	}
	p.pos += 2
	low, ok := p.hex()
	if !ok || low < 0xDC00 || low > 0xDFFF {
		return 0, false
	}
	return utf16.DecodeRune(high, low), true
}

func (p *jsonParser) hex() (rune, bool) {
	if p.pos+4 > len(p.text) {
		return 0, false
	}
	value, err := strconv.ParseUint(p.text[p.pos:p.pos+4], 16, 32)
	if err != nil || strings.ContainsAny(p.text[p.pos:p.pos+4], "+-") {
		return 0, false
	}
	p.pos += 4
	return rune(value), true
}

// containsText reports whether any string or member name inside value contains needle.
func containsText(value any, needle string) bool {
	switch typed := value.(type) {
	case string:
		return strings.Contains(typed, needle)
	case []any:
		for _, item := range typed {
			if containsText(item, needle) {
				return true
			}
		}
	case map[string]any:
		for key, item := range typed {
			if strings.Contains(key, needle) || containsText(item, needle) {
				return true
			}
		}
	}
	return false
}
