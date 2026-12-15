package messagio

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// ErrorKind is the closed failure classification every SDK shares.
type ErrorKind string

const (
	// KindValidation is a caller input refused before any request was sent.
	KindValidation ErrorKind = "validation"
	// KindHTTP is a well-formed refusal answered by the server.
	KindHTTP ErrorKind = "http"
	// KindNetwork is a transport failure. After a mutation its outcome is unknown: reconcile
	// with the same idempotency key instead of minting a new one.
	KindNetwork ErrorKind = "network"
	// KindAborted is a request stopped by the caller's context.
	KindAborted ErrorKind = "aborted"
	// KindProtocol is an answer that does not match the contract.
	KindProtocol ErrorKind = "protocol"
)

// PendingApproval describes a send held for a workspace administrator (전송자격인증 사후승인).
// Nothing was sent; an OWNER or ADMIN approves or rejects it in the console.
type PendingApproval struct {
	ApprovalID string
	ExpiresAt  string
	Replayed   bool
}

// SendAuthRequirement says why 추가인증 is needed (new_sender, expired, ip_changed,
// device_changed or bulk) and, when stated, for which sender.
type SendAuthRequirement struct {
	Reason   string
	SenderID string
	Bulk     bool
}

// Error is the one sanitized failure type. It never carries the API key, a URL, request data,
// upstream prose or the original transport error.
type Error struct {
	Kind   ErrorKind
	Status int
	// Code is the declared refusal code when the server stated one this client recognises, and
	// empty otherwise. CRM ingest validation also reports its contract code here.
	Code string
	// RequestID is the server's request identifier when it supplied a bounded one.
	RequestID string
	// Approval is set only for CodePostApprovalPending (HTTP 202).
	Approval *PendingApproval
	// SendAuth is set only for CodeSendAuthRequired.
	SendAuth *SendAuthRequirement
	// Reason is the bounded reason token of a foreign_access_denied refusal.
	Reason string
	// Envelope is the refusal body shape of an http error answered to a generated operation:
	// "p1" {code,message}, "p2" {error:{code,...}} or "error_string" {error:"code",...}.
	Envelope string
	// RetryAfter is the server's Retry-After (delta seconds) on an http error, else zero.
	RetryAfter time.Duration
	// Fault narrows a protocol failure: FaultRedirect, FaultResponseTooLarge or FaultDecode.
	Fault string
	// Detail is the bounded reason of a FaultDecode: duplicate_key, depth_exceeded,
	// token_limit, invalid_json or shape_mismatch.
	Detail string
	// IdempotencyKey is the Idempotency-Key the failed request carried (the caller's, or the one
	// the client generated for an optional key), empty when it sent none. After an ambiguous
	// failure, call again with this key. The idempotency key deduplicates acceptance of a request;
	// it does not make delivery exactly-once.
	IdempotencyKey string
	// Attempts is how many attempts this call started; zero when it was refused before sending.
	Attempts int

	// noRetry records a P1 guidance of retryable false, the one guidance value the client obeys.
	noRetry bool
	// cause is the caller's own context error on an aborted call.
	cause error
}

// Unwrap exposes context.Canceled or context.DeadlineExceeded of an aborted call.
func (e *Error) Unwrap() error { return e.cause }

// Protocol fault classes (Error.Fault).
const (
	FaultRedirect         = "redirect"
	FaultResponseTooLarge = "response_too_large"
	FaultDecode           = "decode"
)

func (e *Error) Error() string {
	text := "msgmcp " + string(e.Kind) + " error"
	if e.Status != 0 {
		text += fmt.Sprintf(" (status %d)", e.Status)
	}
	if e.Code != "" {
		text += ": " + e.Code
	}
	return text
}

// AsError unwraps err into the SDK error type.
func AsError(err error) (*Error, bool) {
	var target *Error
	ok := errors.As(err, &target)
	return target, ok
}

// HasCode reports whether err is an SDK error carrying code.
func HasCode(err error, code string) bool {
	target, ok := AsError(err)
	return ok && target.Code == code
}

// Codes a caller can branch on. The set mirrors packages/sdk/src/errors.ts.
const (
	CodeSendAuthRequired        = "send_auth_required"
	CodePostApprovalPending     = "post_approval_pending"
	CodePostApprovalRateLimited = "post_approval_rate_limited"
	CodePostApprovalConflict    = "post_approval_conflict"
	CodeContentHeld             = "content_held"
	CodeContentBlocked          = "content_blocked"
	CodeContentHoldFailed       = "content_hold_failed"
	CodeForeignAccessDenied     = "foreign_access_denied"
	CodeSendBodyNoncanonical    = "send_body_noncanonical"
	CodeSendBodyUnreadable      = "send_body_unreadable"
	CodeSendBodyTooLarge        = "send_body_too_large"
	CodeSendSenderRequired      = "send_sender_required"
	CodeBodySearchNotEnabled    = "body_search_not_enabled"
	CodeIdempotencyConflict     = "idempotency_conflict"
)

var knownCodes = wordSet("message_export_limit body_search_not_enabled validation_failed invalid_utf8 " +
	"body_required sms_body_too_large message_body_too_large title_too_large type_content_mismatch " +
	"variable_invalid variable_missing variable_unused media_invalid unsupported_scope unauthorized " +
	"authentication_busy insufficient_scope not_found method_not_allowed idempotency_conflict " +
	"sender_version_conflict suppression_version_conflict suppression_release_forbidden sender_not_approved " +
	"sender_review_not_approved sender_blocked recipient_suppressed product_not_found rate_not_found " +
	"money_overflow quote_expired insufficient_funds not_ready media_contract_unavailable policy_unavailable " +
	"billing_busy internal_error rate_limited compliance_overloaded content_blocked content_held " +
	"content_hold_failed foreign_access_denied foreign_access_unavailable " +
	// The step-up gate's refusals (전송자격인증 3.4/3.5).
	"send_auth_required mfa_required step_up_required identity_verification_required " +
	"credential_binding_mismatch unbound_credential_blocked connector_approval_pending " +
	"connector_send_blocked post_approval_conflict post_approval_rate_limited send_body_unreadable " +
	"send_body_too_large send_sender_required send_body_noncanonical step_up_unavailable")

var (
	visiblePattern = regexp.MustCompile(`^[!-~]{1,128}$`)
	reasonPattern  = regexp.MustCompile(`^[a-z_]{1,32}$`)
)

func newError(kind ErrorKind) *Error { return &Error{Kind: kind} }
func validation() *Error             { return newError(KindValidation) }
func protocol() *Error               { return newError(KindProtocol) }
func decodeFault(detail string) *Error {
	return &Error{Kind: KindProtocol, Fault: FaultDecode, Detail: detail}
}
func require(ok bool) error        { return when(!ok, validation()) }
func protocolUnless(ok bool) error { return when(!ok, protocol()) }
func when(failed bool, err *Error) error {
	if failed {
		return err
	}
	return nil
}
func wordSet(words string) map[string]bool { return setOf(splitWords(words)...) }

// httpError maps a refusal body to a sanitized error. It reads the nested envelope
// {"error":{"code","message","request_id",...}}, the flat public {"code","message"} and the
// foreign-access {"error":"foreign_access_denied","reason"} forms; unknown codes are dropped.
func httpError(status int, body map[string]any, headerRequestID string) *Error {
	failure := &Error{Kind: KindHTTP, Status: status}
	inner, nested := body["error"].(map[string]any)
	var code any
	switch {
	case nested:
		code = inner["code"]
		if id, ok := inner["request_id"].(string); ok && visiblePattern.MatchString(id) {
			failure.RequestID = id
		}
	case body["error"] == CodeForeignAccessDenied:
		code = CodeForeignAccessDenied
		if reason, ok := body["reason"].(string); ok && reasonPattern.MatchString(reason) {
			failure.Reason = reason
		}
	case flatP1(body):
		code = body["code"]
	}
	if text, ok := code.(string); ok && knownCodes[text] {
		failure.Code = text
	}
	if failure.RequestID == "" && visiblePattern.MatchString(headerRequestID) {
		failure.RequestID = headerRequestID
	}
	// A flat P1 body's request_id stands in when the answer carries no X-Request-Id.
	if id, ok := body["request_id"].(string); ok && failure.RequestID == "" && !nested && flatP1(body) &&
		visiblePattern.MatchString(id) {
		failure.RequestID = id
	}
	if failure.Code == CodeSendAuthRequired && nested {
		if reason, ok := inner["reason"].(string); ok && reasonPattern.MatchString(reason) {
			requirement := &SendAuthRequirement{Reason: reason, Bulk: inner["bulk"] == true}
			if sender, ok := inner["sender_id"].(string); ok && visiblePattern.MatchString(sender) {
				requirement.SenderID = sender
			}
			failure.SendAuth = requirement
		}
	}
	return failure
}

// pendingApproval turns a held send's 202 into the typed post_approval_pending error, so a
// caller can never mistake "waiting for an administrator" for "accepted". A malformed hold is
// a protocol failure.
func pendingApproval(status int, body map[string]any) error {
	if status != 202 || body["status"] != CodePostApprovalPending {
		return nil
	}
	id, ok := body["approval_id"].(string)
	expires, dated := body["expires_at"].(string)
	if !ok || !visiblePattern.MatchString(id) || !dated || len(expires) == 0 || len(expires) > 64 {
		return protocol()
	}
	return &Error{Kind: KindHTTP, Status: 202, Code: CodePostApprovalPending,
		Approval: &PendingApproval{ApprovalID: id, ExpiresAt: expires, Replayed: body["replayed"] == true}}
}
