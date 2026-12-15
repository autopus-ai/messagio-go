package messagio

import (
	"regexp"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// Local CRM item checks in the contract's x-rejection-precedence order, so an item this client
// refuses carries exactly the code the server would answer. The shared vectors under
// contracts/v1/crm-vectors pin every rule; the server stays authoritative.

var (
	eventNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_.:]{0,63}$`)
	sixDigits        = regexp.MustCompile(`[0-9]{6}`)
	anonymousPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	crmTimestamp     = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,3})?Z$`)
	propertyKey      = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)
	traitKey         = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	piiPattern       = regexp.MustCompile(`(?i)(^|[_.:-])(phone|mobile|tel|email|mail|rrn|jumin|ssn|card|password|passwd)([_.:-]|$)`)
	reservedTraits   = setOf("email", "name", "external_id")
	itemKeys         = map[string]map[string]bool{
		"track":    setOf("type", "event_id", "event", "anonymous_id", "user_id", "timestamp", "properties", "context"),
		"identify": setOf("type", "event_id", "anonymous_id", "user_id", "timestamp", "traits", "consent", "context"),
	}
	contextFields = map[string]map[string]bool{
		"library": setOf("name", "version"), "app": setOf("id", "version", "build"), "os": setOf("name", "version"),
	}
)

// ValidEventName reports whether name is a contract event name: lower-case, at most 64
// characters, and without a six-digit run that could be a phone number or code.
func ValidEventName(name string) bool {
	return eventNamePattern.MatchString(name) && !sixDigits.MatchString(name)
}

// PIIHint reports whether a property or trait key looks like personal data; SDKs warn on it.
func PIIHint(key string) bool { return piiPattern.MatchString(key) }

// validUserID is 1-128 UTF-16 units without control characters, as JavaScript counts them.
func validUserID(value string) bool {
	if !utf8.ValidString(value) {
		return false
	}
	units := len(utf16.Encode([]rune(value)))
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return units >= 1 && units <= 128
}

func scalar(value any) bool {
	switch value.(type) {
	case nil, bool, string:
		return true
	}
	_, isNumber, finite := asNumber(value)
	return isNumber && finite
}

// property checks one property value; the properties object is depth 1.
func property(value any, depth int) bool {
	if text, ok := value.(string); ok {
		return len(text) <= 1024
	}
	if scalar(value) {
		return true
	}
	if depth >= 2 {
		return false
	}
	if list, ok := value.([]any); ok {
		if len(list) > 64 {
			return false
		}
		for _, item := range list {
			if !property(item, depth+1) {
				return false
			}
		}
		return true
	}
	object, ok := asObject(value)
	return ok && propertyObject(object, depth+1)
}

func propertyObject(object map[string]any, depth int) bool {
	if len(object) > 64 {
		return false
	}
	for key, item := range object {
		if !propertyKey.MatchString(key) || !property(item, depth) {
			return false
		}
	}
	return true
}

func propertiesCode(value any) string {
	object, ok := asObject(value)
	if !ok || !propertyObject(object, 1) {
		return "properties_invalid"
	}
	if jsSize(object) > 8192 {
		return "properties_too_large"
	}
	return ""
}

// traitsCode validates traits; a secret key's identify may carry traits.email (a non-empty string,
// or null to remove the address) where the email channel runs, while a publishable key's is
// reserved (x-semantics.email_trait).
func traitsCode(value any, secret bool) string {
	object, ok := asObject(value)
	if !ok || len(object) > 100 {
		return "traits_invalid"
	}
	reserved := false
	for key, item := range object {
		if !traitKey.MatchString(key) || !scalar(item) {
			return "traits_invalid"
		}
		if text, ok := item.(string); ok && utf8.RuneCountInString(text) > 256 {
			return "traits_invalid"
		}
		if secret && key == "email" {
			if text, isText := item.(string); item != nil && (!isText || text == "") {
				return "traits_invalid"
			}
			continue
		}
		reserved = reserved || reservedTraits[key]
	}
	if reserved {
		return "trait_reserved"
	}
	return ""
}

func consentCode(value any) string {
	object, ok := asObject(value)
	if !ok || len(object) == 0 {
		return "consent_invalid"
	}
	for key, item := range object {
		if (key != "analytics" && key != "marketing") || (item != "GRANTED" && item != "DENIED") {
			return "consent_invalid"
		}
	}
	return ""
}

func shortString(value any) bool {
	text, ok := value.(string)
	return ok && utf8.RuneCountInString(text) <= 64
}

func contextCode(value any) string {
	object, ok := asObject(value)
	if !ok {
		return "context_invalid"
	}
	for key, item := range object {
		if key == "locale" || key == "timezone" {
			if !shortString(item) {
				return "context_invalid"
			}
			continue
		}
		fields, known := contextFields[key]
		inner, isObject := asObject(item)
		if !known || !isObject {
			return "context_invalid"
		}
		for field, text := range inner {
			if !fields[field] || !shortString(text) {
				return "context_invalid"
			}
		}
		if key == "library" {
			name, _ := inner["name"].(string)
			version, _ := inner["version"].(string)
			if name == "" || version == "" {
				return "context_invalid"
			}
		}
	}
	if jsSize(object) > 1024 {
		return "context_too_large"
	}
	return ""
}

func validCRMTimestamp(value any) bool {
	text, ok := value.(string)
	if !ok || !crmTimestamp.MatchString(text) {
		return false
	}
	_, err := time.Parse(time.RFC3339Nano, text)
	return err == nil
}

// crmRefusal answers the first refusal in precedence order, or "". client selects the
// publishable route rules; token says whether the request carries an identity token.
func crmRefusal(value any, client, token bool) string {
	item, ok := asObject(value)
	kind, typed := item["type"].(string)
	if !ok || !typed || itemKeys[kind] == nil {
		return "item_invalid"
	}
	for key := range item {
		if !itemKeys[kind][key] {
			return "item_invalid"
		}
	}
	if id, ok := item["event_id"].(string); !ok || !visiblePattern.MatchString(id) {
		return "invalid_event_id"
	}
	if !validCRMTimestamp(item["timestamp"]) {
		return "invalid_timestamp"
	}
	anonymousValue, anonymous := item["anonymous_id"]
	userValue, user := item["user_id"]
	if text, ok := anonymousValue.(string); anonymous && (!ok || !anonymousPattern.MatchString(text)) {
		return "invalid_anonymous_id"
	}
	if text, ok := userValue.(string); user && (!ok || !validUserID(text)) {
		return "invalid_user_id"
	}
	if !anonymous && !user {
		return "identity_missing"
	}
	var codes []string
	if kind == "track" {
		name, _ := item["event"].(string)
		if !ValidEventName(name) {
			codes = append(codes, "invalid_event_name")
		}
		if value, present := item["properties"]; present {
			codes = append(codes, propertiesCode(value))
		}
	} else {
		if value, present := item["traits"]; present {
			codes = append(codes, traitsCode(value, !client))
		}
		if value, present := item["consent"]; present {
			codes = append(codes, consentCode(value))
		}
	}
	if value, present := item["context"]; present {
		codes = append(codes, contextCode(value))
	}
	for _, code := range codes {
		if code != "" {
			return code
		}
	}
	_, traits := item["traits"]
	if client && (user || traits) && !token {
		return "identity_token_required"
	}
	if consent, ok := asObject(item["consent"]); client && ok && consent["marketing"] == "GRANTED" {
		return "consent_not_allowed"
	}
	return ""
}
