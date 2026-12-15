package messagio

import (
	"context"
	"encoding/json"
	"time"
)

// One ingest POST with the contract's retry rule. The ingest listener answers a 200
// ingest_result or the nested {"error":{"code","message"}} envelope; only a code from the
// contract's errors table is surfaced, and the message is dropped because it may echo request
// content. A rejection index outside the request it answers is a protocol failure.

var (
	ingestErrors = wordSet("validation_failed invalid_json invalid_event_name invalid_event_id invalid_anonymous_id " +
		"invalid_user_id invalid_timestamp identity_missing properties_invalid properties_too_large traits_invalid " +
		"trait_reserved consent_invalid context_invalid context_too_large item_invalid too_old attribute_unregistered " +
		"attribute_limit_reached event_name_blocked event_name_limit_reached event_name_unregistered unauthorized " +
		"identity_token_invalid forbidden origin_not_allowed app_id_not_allowed identity_token_required " +
		"consent_not_allowed consent_wording_required not_found method_not_allowed event_id_conflict crm_identity_conflict profile_erasing phone_unlink_denied_consent " +
		"payload_too_large batch_too_large unsupported_media_type rate_limited crm_quota_exceeded profile_cap_reached " +
		"internal_error crm_unavailable")
	ingestRejections = wordSet("item_invalid invalid_event_id invalid_timestamp invalid_anonymous_id invalid_user_id " +
		"identity_missing invalid_event_name properties_invalid properties_too_large traits_invalid trait_reserved " +
		"consent_invalid context_invalid context_too_large identity_token_required consent_not_allowed consent_wording_required too_old " +
		"event_id_conflict dropped_consent attribute_unregistered attribute_limit_reached event_name_blocked " +
		"event_name_limit_reached event_name_unregistered crm_identity_conflict profile_erasing profile_cap_reached phone_unlink_denied_consent")
)

const maxBackoff = 60 * time.Second

type ingestAnswer struct {
	accepted, duplicate int
	rejected            []Rejection
}

// backoff is min(60 s, 1 s * 2^attempt) with equal jitter, and at least Retry-After.
func backoff(attempt int, random float64, retryAfter time.Duration) time.Duration {
	if attempt > 16 {
		attempt = 16
	}
	delay := time.Second << attempt
	if delay > maxBackoff {
		delay = maxBackoff
	}
	jittered := time.Duration(float64(delay)/2 + random*float64(delay)/2)
	if retryAfter > jittered {
		jittered = retryAfter
	}
	if jittered > maxBackoff {
		jittered = maxBackoff
	}
	return jittered
}

func (c *CRMIngestClient) post(ctx context.Context, path string, body func() ([]byte, error), items int) (*ingestAnswer, error) {
	for attempt := 0; ; attempt++ {
		encoded, err := body()
		if err != nil {
			return nil, err
		}
		status, answer, code, retryAfter, err := c.send(ctx, path, encoded)
		if err != nil {
			return nil, err
		}
		if status == 200 {
			return ingestResult(answer, items)
		}
		// A 429 profile_cap_reached is that item's rejection, not back-pressure: only an
		// operator raising the cap changes it, so a retry would be refused again.
		capReached := status == 429 && code == "profile_cap_reached"
		retryable := status == 0 || status == 429 && !capReached || status >= 500
		if !retryable || attempt >= c.maxRetries {
			if status == 0 {
				return nil, newError(KindNetwork)
			}
			return nil, &Error{Kind: KindHTTP, Status: status, Code: code}
		}
		if err := c.sleep(ctx, backoff(attempt, c.random(), retryAfter)); err != nil {
			return nil, err
		}
	}
}

// ingestOperations are the generated operations the ingest paths delegate to.
var ingestOperations = map[string]*operation{
	"/v1/track": opCrmIngestTrack, "/v1/identify": opCrmIngestIdentify, "/v1/batch": opCrmIngestBatch,
}

// send makes one attempt through the generated ingest operation. It answers status 0 for a
// network failure so the retry rule can see it, else the refusal's status, code and Retry-After.
func (c *CRMIngestClient) send(ctx context.Context, path string, body []byte) (int, map[string]any, string, time.Duration, error) {
	var raw json.RawMessage
	err := c.api.invoke(ctx, ingestOperations[path], call{body: jsonBody(body), out: &raw})
	failure, _ := AsError(err)
	switch {
	case err == nil:
		value, parseErr := parseJSON(raw)
		object, isObject := value.(map[string]any)
		if parseErr != nil || !isObject {
			return 0, nil, "", 0, protocol()
		}
		return 200, object, "", 0, nil
	case failure != nil && failure.Kind == KindNetwork:
		return 0, nil, "", 0, nil
	case failure != nil && failure.Kind == KindHTTP:
		code := failure.Code
		if !ingestErrors[code] {
			code = ""
		}
		return failure.Status, nil, code, failure.RetryAfter, nil
	}
	return 0, nil, "", 0, err
}

func ingestCount(value any, max int) (int, bool) {
	n, ok := value.(int64)
	return int(n), ok && n >= 0 && n <= int64(max)
}

func ingestResult(body map[string]any, items int) (*ingestAnswer, error) {
	rows, ok := body["rejected"].([]any)
	if !ok || len(rows) > items {
		return nil, protocol()
	}
	accepted, okAccepted := ingestCount(body["accepted"], items)
	duplicate, okDuplicate := ingestCount(body["duplicate"], items)
	answer := &ingestAnswer{accepted: accepted, duplicate: duplicate, rejected: []Rejection{}}
	for _, row := range rows {
		f := read(row)
		code := f.str("code")
		index, okIndex := ingestCount(f.m["index"], items-1)
		if !f.ok || !okIndex || !ingestRejections[code] {
			return nil, protocol()
		}
		answer.rejected = append(answer.rejected, Rejection{Index: index, Code: code})
	}
	if !okAccepted || !okDuplicate || accepted+duplicate+len(answer.rejected) > items {
		return nil, protocol()
	}
	return answer, nil
}
