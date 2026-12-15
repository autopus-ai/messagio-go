package messagio

import "time"

// ConsentValue is a consent state change.
type ConsentValue string

const (
	ConsentGranted ConsentValue = "GRANTED"
	ConsentDenied  ConsentValue = "DENIED"
)

// Consent changes analytics and/or marketing consent; an empty member is left unchanged and at
// least one must be stated.
type Consent struct {
	Analytics ConsentValue
	Marketing ConsentValue
}

// CRMItem is a Track or an Identify; a batch may mix both.
type CRMItem interface{ crmItem() }

// Track is a named event. Properties and Context hold JSON values (string, number, bool, nil,
// []any and map[string]any). An empty EventID or zero Timestamp is minted by the client: a
// lowercase UUIDv4 and the current instant. Keep the returned id to resend the same event.
type Track struct {
	Event       string
	UserID      string
	AnonymousID string
	EventID     string
	Timestamp   time.Time
	Properties  map[string]any
	Context     map[string]any
}

// Identify attaches traits and consent to a user or anonymous profile.
type Identify struct {
	UserID      string
	AnonymousID string
	EventID     string
	Timestamp   time.Time
	Traits      map[string]any
	Consent     *Consent
	Context     map[string]any
}

func (Track) crmItem()    {}
func (Identify) crmItem() {}

// Rejection is a refused item. Index points into the caller's own list. Code is a contract
// rejection code, or item_too_large for an item that could not fit in a request body and was
// never sent. dropped_consent is not a failure: the profile denied analytics, the call still
// answered 200, and the item must not be retried.
type Rejection struct {
	Index int
	Code  string
}

// IngestResult is the answer to one track or identify call.
type IngestResult struct {
	Accepted  int
	Duplicate int
	Rejected  []Rejection
	EventID   string
}

// BatchResult sums the requests a batch was cut into; each commits independently. Unsent lists
// caller indexes never delivered because a request failed as a whole, and Err is that failure.
type BatchResult struct {
	Accepted  int
	Duplicate int
	Rejected  []Rejection
	EventIDs  []string
	Unsent    []int
	Err       error
}
