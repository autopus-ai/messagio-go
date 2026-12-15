package messagio

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"time"
)

var ingestSecretKey = regexp.MustCompile(`^msk_ev_[0-9a-f]{32}\.[A-Za-z0-9_-]{43}$`)

const (
	singleMaxBytes = 32_768
	batchMaxItems  = 500
	batchMaxBytes  = 524_288
	// A runaway caller list must not become an unbounded request loop.
	callMaxItems = 10_000
)

// batchEnvelope is the byte size of {"batch":[],"sent_at":"<24 characters>"}.
var batchEnvelope = len(`{"batch":[],"sent_at":"0000-00-00T00:00:00.000Z"}`)

// CRMIngestClient writes CRM track and identify events from a customer backend with a secret
// ingest key (msk_ev_<id>.<secret>), per contracts/v1/crm-ingest.schema.json. The routes are
// write-only. Items are checked locally in the contract's precedence order, and a batch is cut
// into requests within the 500-item and 512 KB caps.
//
// Like the rest of this SDK it does not retry unless asked. Ingest is deduplicated by event_id,
// so a caller may opt in to up to ten retries of 429, 5xx and network failures; a retry resends
// the identical item and only sent_at changes.
type CRMIngestClient struct {
	api        *Client
	maxRetries int
	sleep      func(context.Context, time.Duration) error
	random     func() float64
	now        func() time.Time
}

// NewCRMIngestClient validates the ingest origin and secret key. maxRetries is 0-10.
func NewCRMIngestClient(ingestOrigin, secretKey string, maxRetries int, options ...Option) (*CRMIngestClient, error) {
	base, err := origin(ingestOrigin)
	if err != nil {
		return nil, err
	}
	if !ingestSecretKey.MatchString(secretKey) || maxRetries < 0 || maxRetries > 10 {
		return nil, validation()
	}
	api, err := New(Config{IngestOrigin: base, IngestKey: secretKey}, options...)
	if err != nil {
		return nil, err
	}
	return &CRMIngestClient{api: api, maxRetries: maxRetries, sleep: pause, random: jitter, now: time.Now}, nil
}

// String never reveals the credential.
func (c *CRMIngestClient) String() string { return "messagio.CRMIngestClient[credentials=redacted]" }

// Track sends one event to /v1/track.
func (c *CRMIngestClient) Track(ctx context.Context, item Track) (*IngestResult, error) {
	return c.single(ctx, "/v1/track", item)
}

// Identify sends one identity item to /v1/identify.
func (c *CRMIngestClient) Identify(ctx context.Context, item Identify) (*IngestResult, error) {
	return c.single(ctx, "/v1/identify", item)
}

func (c *CRMIngestClient) single(ctx context.Context, path string, input CRMItem) (*IngestResult, error) {
	item := c.wire(input)
	if code := c.refusal(item); code != "" {
		return nil, &Error{Kind: KindValidation, Code: code}
	}
	body := func() ([]byte, error) {
		copy := newOrdered()
		for _, key := range item.keys {
			copy.put(key, item.values[key])
		}
		copy.put("sent_at", formatCRM(c.now()))
		text, err := jsJSON(copy)
		return []byte(text), err
	}
	if encoded, err := body(); err != nil || len(encoded) > singleMaxBytes {
		return nil, &Error{Kind: KindValidation, Code: "item_too_large"}
	}
	answer, err := c.post(ctx, path, body, 1)
	if err != nil {
		return nil, err
	}
	return &IngestResult{Accepted: answer.accepted, Duplicate: answer.duplicate, Rejected: answer.rejected,
		EventID: item.values["event_id"].(string)}, nil
}

// Batch sends every valid item in order to /v1/batch. A request that fails as a whole stops
// delivery: the remaining caller indexes are returned as unsent with that failure, and nothing
// already committed is hidden. Resending the same items with the returned event ids is safe.
func (c *CRMIngestClient) Batch(ctx context.Context, items []CRMItem) (*BatchResult, error) {
	if len(items) == 0 || len(items) > callMaxItems {
		return nil, validation()
	}
	prepared := make([]*orderedObject, len(items))
	result := &BatchResult{Rejected: []Rejection{}, Unsent: []int{}}
	var valid, sizes []int
	for index, input := range items {
		prepared[index] = c.wire(input)
		if code := c.refusal(prepared[index]); code != "" {
			result.Rejected = append(result.Rejected, Rejection{Index: index, Code: code})
		} else {
			valid = append(valid, index)
			sizes = append(sizes, jsSize(prepared[index]))
		}
	}
	chunks, oversize := splitBatch(sizes, batchMaxItems, batchMaxBytes, batchEnvelope)
	for _, position := range oversize {
		result.Rejected = append(result.Rejected, Rejection{Index: valid[position], Code: "item_too_large"})
	}
	for _, positions := range chunks {
		chunk := make([]int, len(positions))
		batch := make([]any, len(positions))
		for i, position := range positions {
			chunk[i] = valid[position]
			batch[i] = prepared[chunk[i]]
		}
		if result.Err != nil {
			result.Unsent = append(result.Unsent, chunk...)
			continue
		}
		answer, err := c.post(ctx, "/v1/batch", func() ([]byte, error) {
			envelope := newOrdered()
			envelope.put("batch", batch)
			envelope.put("sent_at", formatCRM(c.now()))
			text, err := jsJSON(envelope)
			return []byte(text), err
		}, len(chunk))
		if err != nil {
			result.Err = err
			result.Unsent = append(result.Unsent, chunk...)
			continue
		}
		result.Accepted += answer.accepted
		result.Duplicate += answer.duplicate
		for _, row := range answer.rejected {
			result.Rejected = append(result.Rejected, Rejection{Index: chunk[row.Index], Code: row.Code})
		}
	}
	sort.SliceStable(result.Rejected, func(i, j int) bool { return result.Rejected[i].Index < result.Rejected[j].Index })
	for _, item := range prepared {
		id, _ := item.values["event_id"].(string)
		result.EventIDs = append(result.EventIDs, id)
	}
	return result, nil
}

func (c *CRMIngestClient) refusal(item *orderedObject) string {
	if code := crmRefusal(item, false, false); code != "" {
		return code
	}
	now := formatCRM(c.now())
	if adjustClock(now, now, item.values["timestamp"].(string)).outcome == "too_old" {
		return "too_old"
	}
	return ""
}

// wire writes the item in the contract's member order, minting event_id and timestamp when
// absent. A caller's malformed event id is kept so validation refuses it.
func (c *CRMIngestClient) wire(input CRMItem) *orderedObject {
	item := newOrdered()
	put := func(key string, value string) {
		if value != "" {
			item.put(key, value)
		}
	}
	stamp := func(at time.Time) string {
		if at.IsZero() {
			return formatCRM(c.now())
		}
		return formatCRM(at)
	}
	switch typed := input.(type) {
	case Track:
		item.put("type", "track")
		item.put("event_id", mintID(typed.EventID))
		put("event", typed.Event)
		put("anonymous_id", typed.AnonymousID)
		put("user_id", typed.UserID)
		item.put("timestamp", stamp(typed.Timestamp))
		if typed.Properties != nil {
			item.put("properties", typed.Properties)
		}
		if typed.Context != nil {
			item.put("context", typed.Context)
		}
	case Identify:
		item.put("type", "identify")
		item.put("event_id", mintID(typed.EventID))
		put("anonymous_id", typed.AnonymousID)
		put("user_id", typed.UserID)
		item.put("timestamp", stamp(typed.Timestamp))
		if typed.Traits != nil {
			item.put("traits", typed.Traits)
		}
		if typed.Consent != nil {
			consent := newOrdered()
			if typed.Consent.Analytics != "" {
				consent.put("analytics", string(typed.Consent.Analytics))
			}
			if typed.Consent.Marketing != "" {
				consent.put("marketing", string(typed.Consent.Marketing))
			}
			item.put("consent", consent)
		}
		if typed.Context != nil {
			item.put("context", typed.Context)
		}
	case *Track:
		if typed != nil {
			return c.wire(*typed)
		}
	case *Identify:
		if typed != nil {
			return c.wire(*typed)
		}
	}
	return item
}

func mintID(id string) string {
	if id != "" {
		return id
	}
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	random[6] = random[6]&0x0f | 0x40
	random[8] = random[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", random[0:4], random[4:6], random[6:8], random[8:10], random[10:16])
}

func jitter() float64 {
	n, err := rand.Int(rand.Reader, big.NewInt(1<<53))
	if err != nil {
		return 0.5
	}
	return float64(n.Int64()) / float64(1<<53)
}

func pause(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return newError(KindAborted)
	case <-timer.C:
		return nil
	}
}
