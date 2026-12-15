package messagio

import (
	"bytes"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// States is the closed message state set, in contract order.
var States = []string{"accepted", "dispatching", "provider_accepted", "sent", "delivered", "failed", "delivery_unknown"}

var (
	visibleText    = regexp.MustCompile(`^[!-~]+$`)
	e164Pattern    = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
	variableKey    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,31}$`)
	integerPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
	// walletCursor is the signed ledger envelope "<payload>.<signature>", both base64url; validWalletCursor
	// also bounds it to 512 characters.
	walletCursor = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)
)

func splitWords(words string) []string { return strings.Fields(words) }

func setOf(values ...string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

// visible requires 1..max printable ASCII characters with no space.
func visible(value string, max int) error {
	return require(len(value) <= max && visibleText.MatchString(value))
}

// segment validates and escapes one path segment, so no input can change the URL authority,
// path or query.
func segment(value string) (string, error) {
	if err := visible(value, 128); err != nil {
		return "", err
	}
	if value == "." || value == ".." || strings.ContainsAny(value, `\/?#%`) {
		return "", validation()
	}
	return url.PathEscape(value), nil
}

// text requires valid UTF-8 within max bytes, and non-empty when required.
func text(value string, max int, required bool) error {
	return require(utf8.ValidString(value) && len(value) <= max && (!required || value != ""))
}

// timestamp renders an instant as RFC 3339 UTC with at most microsecond precision.
func timestamp(value time.Time) (string, error) {
	value = value.UTC()
	if value.IsZero() || value.Year() < 1 || value.Year() > 9999 || value.Nanosecond()%1000 != 0 {
		return "", validation()
	}
	return value.Format(time.RFC3339Nano), nil
}

type queryValues struct {
	keys   []string
	values map[string]string
}

func (q *queryValues) set(key, value string) {
	if q.values == nil {
		q.values = map[string]string{}
	}
	if _, ok := q.values[key]; !ok {
		q.keys = append(q.keys, key)
	}
	q.values[key] = value
}

// encode keeps insertion order so requests are deterministic.
func (q *queryValues) encode() string {
	if len(q.keys) == 0 {
		return ""
	}
	parts := make([]string, 0, len(q.keys))
	for _, key := range q.keys {
		parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(q.values[key]))
	}
	return "?" + strings.Join(parts, "&")
}

func pageValues(query PageQuery, cursorName string, cursorMax int) (*queryValues, error) {
	values := &queryValues{}
	if query.Limit != 0 {
		if query.Limit < 1 || query.Limit > 100 {
			return nil, validation()
		}
		values.set("limit", strconv.Itoa(query.Limit))
	}
	if query.Cursor != "" {
		if err := visible(query.Cursor, cursorMax); err != nil {
			return nil, err
		}
		values.set(cursorName, query.Cursor)
	}
	return values, nil
}

func filterValues(filter MessageFilter) (*queryValues, error) {
	if filter.From.IsZero() || filter.To.IsZero() || !filter.From.Before(filter.To) ||
		filter.To.Sub(filter.From) > 31*24*time.Hour {
		return nil, validation()
	}
	from, err := timestamp(filter.From)
	if err != nil {
		return nil, err
	}
	to, err := timestamp(filter.To)
	if err != nil {
		return nil, err
	}
	values := &queryValues{}
	values.set("from", from)
	values.set("to", to)
	if filter.Status != "" {
		if !setOf(States...)[filter.Status] {
			return nil, validation()
		}
		values.set("status", filter.Status)
	}
	if filter.Type != "" {
		if !channelSet[string(filter.Type)] {
			return nil, validation()
		}
		values.set("type", string(filter.Type))
	}
	return values, nil
}

func variables(values map[string]string) error {
	if len(values) > 16 {
		return validation()
	}
	for key, value := range values {
		if !variableKey.MatchString(key) || text(value, 512, false) != nil {
			return validation()
		}
	}
	return nil
}

func composable(kind MessageType) bool {
	return kind == TypeSMS || kind == TypeLMS || kind == TypeMMS || kind == TypeAuto
}

// compositionBody writes the shared half of both addressing forms around the addressing that
// fill supplies.
func compositionBody(sender string, classification Classification, mode Mode, kind MessageType,
	title, body, asset string, ad AdOptions, fill func(map[string]any) error) ([]byte, error) {
	if text(sender, 128, true) != nil || (classification != Transactional && classification != Advertisement) ||
		(mode != ModeNormal && mode != ModeTest) || !composable(kind) || text(body, 2000, true) != nil {
		return nil, validation()
	}
	wire := map[string]any{"sender_id": sender, "classification": classification, "mode": mode,
		"requested_type": kind, "body": body}
	if err := fill(wire); err != nil {
		return nil, err
	}
	if err := adOptionsWire(classification, ad, wire); err != nil {
		return nil, err
	}
	if title != "" {
		if text(title, 64, false) != nil {
			return nil, validation()
		}
		wire["title"] = title
	}
	if asset != "" {
		if visible(asset, 128) != nil || (kind != TypeMMS && kind != TypeAuto) {
			return nil, validation()
		}
		wire["media"] = []any{map[string]any{"asset_id": asset}}
	} else if kind == TypeMMS {
		return nil, validation()
	}
	return boundedJSON(wire)
}

func compositionJSON(c Composition) ([]byte, error) {
	return compositionBody(c.SenderID, c.Classification, c.Mode, c.RequestedType, c.Title, c.Body, c.AssetID, c.Advertising,
		func(wire map[string]any) error {
			if !e164Pattern.MatchString(c.Recipient) || variables(c.Variables) != nil {
				return validation()
			}
			wire["recipient"] = c.Recipient
			if len(c.Variables) > 0 {
				wire["variables"] = c.Variables
			}
			return nil
		})
}

func groupJSON(c GroupComposition) ([]byte, error) {
	return compositionBody(c.SenderID, c.Classification, c.Mode, c.RequestedType, c.Title, c.Body, c.AssetID, c.Advertising,
		func(wire map[string]any) error {
			if len(c.Recipients) == 0 || len(c.Recipients) > 100 {
				return validation()
			}
			seen := map[string]bool{}
			entries := make([]any, 0, len(c.Recipients))
			for _, entry := range c.Recipients {
				if !e164Pattern.MatchString(entry.Recipient) || seen[entry.Recipient] || variables(entry.Variables) != nil {
					return validation()
				}
				seen[entry.Recipient] = true
				one := map[string]any{"recipient": entry.Recipient}
				if len(entry.Variables) > 0 {
					one["variables"] = entry.Variables
				}
				entries = append(entries, one)
			}
			wire["recipients"] = entries
			return nil
		})
}

// boundedJSON writes a request body of at most 16 KiB.
func boundedJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(value) != nil {
		return nil, validation()
	}
	encoded := bytes.TrimSuffix(buffer.Bytes(), []byte("\n"))
	if len(encoded) > 16384 {
		return nil, validation()
	}
	return encoded, nil
}

// String keeps recipients and bodies out of logs.
func (Composition) String() string { return "Composition[redacted]" }

// String keeps recipients and bodies out of logs.
func (GroupComposition) String() string { return "GroupComposition[redacted]" }

// GoString keeps recipients and bodies out of %#v output.
func (Composition) GoString() string { return "Composition[redacted]" }

// GoString keeps recipients and bodies out of %#v output.
func (GroupComposition) GoString() string { return "GroupComposition[redacted]" }

// validWalletCursor reports whether cursor is a signed ledger cursor of at most 512 characters.
func validWalletCursor(cursor string) bool {
	return len(cursor) <= 512 && walletCursor.MatchString(cursor)
}
