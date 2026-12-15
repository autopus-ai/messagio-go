package messagio

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultWebhookTolerance is the window senders and receivers agree on when none is stated.
const DefaultWebhookTolerance = 300 * time.Second

const maxSignatureHeader = 2048

var (
	webhookSecret    = regexp.MustCompile(`^whsec_[A-Za-z0-9_-]{43}$`)
	webhookTimestamp = regexp.MustCompile(`^[0-9]{1,12}$`)
	signatureEntry   = regexp.MustCompile(`^v1=[0-9a-f]{64}$`)
)

// VerifyWebhook checks a webhook delivery against the system clock with
// DefaultWebhookTolerance. See VerifyWebhookAt.
func VerifyWebhook(payload []byte, signatureHeader, timestampHeader, secret string) (bool, error) {
	return VerifyWebhookAt(payload, signatureHeader, timestampHeader, secret, DefaultWebhookTolerance, time.Now())
}

// VerifyWebhookAt checks a delivery's Msgmcp-Signature and Msgmcp-Timestamp headers at now.
//
// The signature header holds one or more comma-separated v1=<64 lowercase hex> entries, each an
// HMAC-SHA256 of "<timestamp>.<raw body>" keyed by the UTF-8 bytes of the whole whsec_ secret.
// Any one matching v1 entry is enough, so a rotation can overlap; other versions are ignored.
//
// Everything that arrived with the request is untrusted, so a missing, oversized or malformed
// header, a stale timestamp, a tampered body or a mismatch answers (false, nil). Only the
// caller's own misuse - a malformed secret, a nil payload or a negative tolerance - returns a
// validation error, so a mis-copied secret surfaces as a defect instead of every delivery
// quietly failing. A timestamp exactly tolerance away from now is still accepted. Verify the raw
// received bytes, never a re-serialisation of parsed JSON.
func VerifyWebhookAt(payload []byte, signatureHeader, timestampHeader, secret string, tolerance time.Duration, now time.Time) (bool, error) {
	if !webhookSecret.MatchString(secret) || tolerance < 0 || payload == nil || now.IsZero() {
		return false, validation()
	}
	if !webhookTimestamp.MatchString(timestampHeader) || len(signatureHeader) > maxSignatureHeader {
		return false, nil
	}
	var candidates [][]byte
	for _, raw := range strings.Split(signatureHeader, ",") {
		entry := strings.TrimSpace(raw)
		if signatureEntry.MatchString(entry) {
			decoded, _ := hex.DecodeString(entry[3:])
			candidates = append(candidates, decoded)
		}
	}
	if len(candidates) == 0 {
		return false, nil
	}
	seconds, _ := strconv.ParseInt(timestampHeader, 10, 64)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestampHeader))
	mac.Write([]byte{'.'})
	mac.Write(payload)
	expected := mac.Sum(nil)
	// The signature is checked even for a stale delivery so the time taken does not tell an
	// attacker which of the two checks refused it.
	matched := false
	for _, candidate := range candidates {
		matched = hmac.Equal(expected, candidate) || matched
	}
	skew := now.Sub(time.Unix(seconds, 0))
	if skew < 0 {
		skew = -skew
	}
	return matched && skew <= tolerance, nil
}
