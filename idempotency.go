package messagio

import (
	"crypto/rand"
	"encoding/hex"
)

// Idempotency-Key bounds: a required key is 1-128 visible ASCII; an optional key (the customer
// email writes) is 1-256 visible ASCII, Resend's rule.
const (
	requiredKeyMax = 128
	optionalKeyMax = 256
)

// idempotencyKeyOf fixes the Idempotency-Key one call sends. A required key must be supplied. An
// optional key is used verbatim when supplied; otherwise a fresh UUID v4 is generated for this
// call only. Every attempt of that call repeats it and no other call reuses it; a failure reports
// it (Error.IdempotencyKey) for the caller to reconcile with.
func idempotencyKeyOf(op *operation, supplied string) (string, error) {
	switch {
	case op.idempotent:
		return supplied, visible(supplied, requiredKeyMax)
	case op.optionalKey && supplied == "":
		return newIdempotencyKey()
	case op.optionalKey:
		return supplied, visible(supplied, optionalKeyMax)
	}
	return supplied, nil
}

// newIdempotencyKey returns a lowercase random (version 4) UUID from crypto/rand.
func newIdempotencyKey() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", validation()
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

// keyed reports the Idempotency-Key a failed request carried on its SDK error. The error is
// copied, so a shared error value is never changed.
func keyed(err error, key string) error {
	target, ok := AsError(err)
	if !ok || key == "" {
		return err
	}
	copied := *target
	copied.IdempotencyKey = key
	return &copied
}
