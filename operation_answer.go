package messagio

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

var maxRetryAfter = int64(7 * 24 * time.Hour / time.Second)

// into maps one answer of a generated operation: a held send becomes an *Error with Approval,
// a declared success status is decoded into out, and anything else is a sanitized *Error.
func (a *response) into(op *operation, t *transport, out any) error {
	if listed(op.pending, a.status) {
		var body map[string]any
		if jsonMedia.MatchString(a.header.Get("Content-Type")) && checkJSON(a.body, jsonLimits{depth: defaultJSONDepth}) == "" &&
			json.Unmarshal(a.body, &body) == nil {
			if held := pendingApproval(a.status, body); held != nil {
				return held
			}
		}
	}
	if !listed(op.success, a.status) {
		if a.status >= 200 && a.status < 300 {
			return protocol()
		}
		return a.failure(op)
	}
	switch op.result {
	case "empty":
		return protocolUnless(len(bytes.TrimSpace(a.body)) == 0)
	case "bytes":
		media, _, _ := strings.Cut(a.header.Get("Content-Type"), ";")
		target, ok := out.(*[]byte)
		if !ok || !strings.EqualFold(strings.TrimSpace(media), op.mediaType) {
			return protocol()
		}
		*target = a.body
		return nil
	}
	if !jsonMedia.MatchString(a.header.Get("Content-Type")) {
		return protocol()
	}
	limits := jsonLimits{depth: op.maxDepth, tokens: op.maxTokens}
	if limits.depth == 0 {
		limits.depth = defaultJSONDepth
	}
	if detail := checkJSON(a.body, limits); detail != "" {
		return decodeFault(detail)
	}
	if t.key != "" && bytes.Contains(a.body, []byte(t.key)) {
		return protocol()
	}
	if !answerConforms(op, a.status, a.body) || json.Unmarshal(a.body, out) != nil {
		return decodeFault("shape_mismatch")
	}
	return nil
}

// listed reports whether status is one of the space-separated statuses ("200", "2XX").
func listed(statuses string, status int) bool {
	for _, item := range strings.Fields(statuses) {
		if item == "2XX" && status >= 200 && status < 300 || item == strconv.Itoa(status) {
			return true
		}
	}
	return false
}

// failure parses a refusal: the P1 {code,message}, P2 {error:{code,...}} and error-string
// {error:"code",...} envelopes. A code is kept only when the SDK knows it or the operation
// declares it; upstream prose never reaches the error.
func (a *response) failure(op *operation) *Error {
	var body map[string]any
	limit := op.maxErrorBody
	if limit == 0 {
		limit = defaultErrorLimit
	}
	if jsonMedia.MatchString(a.header.Get("Content-Type")) && int64(len(a.body)) <= limit &&
		checkJSON(a.body, jsonLimits{depth: defaultJSONDepth}) == "" {
		_ = json.Unmarshal(a.body, &body)
	}
	failure := httpError(a.status, body, a.requestID)
	var code any
	switch inner := body["error"].(type) {
	case map[string]any:
		failure.Envelope, code = "p2", inner["code"]
	case string:
		failure.Envelope, code = "error_string", inner
	default:
		if flatP1(body) {
			failure.Envelope, code = "p1", body["code"]
			failure.noRetry = body["retryable"] == false
		}
	}
	if text, ok := code.(string); ok && failure.Code == "" && (knownCodes[text] || declared(op.codes, text)) {
		failure.Code = text
	}
	if seconds, err := strconv.ParseInt(a.header.Get("Retry-After"), 10, 64); err == nil && seconds >= 0 && seconds <= maxRetryAfter {
		failure.RetryAfter = time.Duration(seconds) * time.Second
	}
	return failure
}

func declared(codes, code string) bool {
	for _, item := range strings.Fields(codes) {
		if item == code {
			return true
		}
	}
	return false
}

// unionAs decodes a union's raw JSON as one member type.
func unionAs[T any](raw json.RawMessage) (*T, error) {
	out := new(T)
	if json.Unmarshal(raw, out) != nil {
		return nil, decodeFault("shape_mismatch")
	}
	return out, nil
}

// unionFrom encodes one member as a union's raw JSON.
func unionFrom(member any) (json.RawMessage, error) {
	raw, err := canonicalJSON(member)
	if err != nil {
		return nil, err
	}
	return raw, nil
}
