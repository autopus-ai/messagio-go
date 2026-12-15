package messagio

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var numberPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

// jsonLimits bound checkJSON: depth counts nested containers (the outermost object or array is
// 1), tokens counts values and member names (0 means unbounded), and fold refuses member names
// that differ only in case (request bodies).
type jsonLimits struct {
	depth, tokens int64
	fold          bool
}

// checkJSON validates raw as one strict JSON text within limits, without building values. It
// returns "" or the failure: invalid_json, duplicate_key, depth_exceeded or token_limit.
// Unlike parseJSON it accepts every JSON number; typed decoding happens afterwards.
func checkJSON(raw []byte, limits jsonLimits) string {
	if !utf8.Valid(raw) {
		return "invalid_json"
	}
	c := &jsonChecker{p: jsonParser{text: string(raw)}, limits: limits}
	c.value(0)
	c.p.space()
	if c.fault == "" && c.p.pos != len(c.p.text) {
		c.fault = "invalid_json"
	}
	return c.fault
}

type jsonChecker struct {
	p      jsonParser
	limits jsonLimits
	tokens int64
	fault  string
}

func (c *jsonChecker) fail(fault string) bool {
	if c.fault == "" {
		c.fault = fault
	}
	return false
}

func (c *jsonChecker) count() bool {
	c.tokens++
	return c.limits.tokens == 0 || c.tokens <= c.limits.tokens || c.fail("token_limit")
}

func (c *jsonChecker) value(level int64) bool {
	p := &c.p
	p.space()
	if p.pos >= len(p.text) || !c.count() {
		return c.fail("invalid_json")
	}
	rest := p.text[p.pos:]
	switch {
	case rest[0] == '"':
		p.pos++
		_, ok := p.string()
		return ok || c.fail("invalid_json")
	case rest[0] == '{' || rest[0] == '[':
		if level+1 > c.limits.depth {
			return c.fail("depth_exceeded")
		}
		p.pos++
		if rest[0] == '{' {
			return c.object(level + 1)
		}
		return c.array(level + 1)
	}
	for _, literal := range []string{"true", "false", "null"} {
		if strings.HasPrefix(rest, literal) {
			p.pos += len(literal)
			return true
		}
	}
	start := p.pos
	for p.pos < len(p.text) && strings.IndexByte("0123456789.eE+-", p.text[p.pos]) >= 0 {
		p.pos++
	}
	return numberPattern.MatchString(p.text[start:p.pos]) || c.fail("invalid_json")
}

func (c *jsonChecker) object(level int64) bool {
	p := &c.p
	seen := map[string]bool{}
	p.space()
	if p.peek('}') {
		return true
	}
	for {
		p.space()
		if !p.peek('"') {
			return c.fail("invalid_json")
		}
		key, ok := p.string()
		if !ok {
			return c.fail("invalid_json")
		}
		if !c.count() {
			return false
		}
		if c.limits.fold {
			key = strings.ToLower(key)
		}
		if seen[key] {
			return c.fail("duplicate_key")
		}
		seen[key] = true
		p.space()
		if !p.peek(':') {
			return c.fail("invalid_json")
		}
		if !c.value(level) {
			return false
		}
		p.space()
		if p.peek('}') {
			return true
		}
		if !p.peek(',') {
			return c.fail("invalid_json")
		}
	}
}

func (c *jsonChecker) array(level int64) bool {
	p := &c.p
	p.space()
	if p.peek(']') {
		return true
	}
	for {
		if !c.value(level) {
			return false
		}
		p.space()
		if p.peek(']') {
			return true
		}
		if !p.peek(',') {
			return c.fail("invalid_json")
		}
	}
}
