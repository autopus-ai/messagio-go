package messagio

import (
	"context"
	"encoding/json"
)

// The hand-written compatibility methods on Client (Send, ListSenders, ...) keep their input
// validation and result projections but send through the generated operation descriptors, so
// origins, credentials, statuses, the 202 hold, bounds and error parsing are the generated
// operations' and the conformance suite covers them.

// answerOf runs a generated operation and returns its answer as the strict map the
// hand-written projections read (integers as int64, no duplicate members).
func (c *Client) answerOf(ctx context.Context, op *operation, in call) (int, map[string]any, error) {
	var raw json.RawMessage
	var meta response
	in.out, in.meta = &raw, &meta
	if err := c.invoke(ctx, op, in); err != nil {
		return 0, nil, err
	}
	value, err := parseJSON(raw)
	if err != nil {
		return 0, nil, err
	}
	body, ok := value.(map[string]any)
	if !ok || c.http != nil && c.http.key != "" && containsText(value, c.http.key) {
		return 0, nil, protocol()
	}
	return meta.status, body, nil
}

// get reads a JSON object through a generated operation.
func (c *Client) get(ctx context.Context, op *operation, in call) (map[string]any, error) {
	_, body, err := c.answerOf(ctx, op, in)
	return body, err
}

// jsonBody wraps an already-encoded canonical body for a generated operation.
func jsonBody(encoded []byte) json.RawMessage { return json.RawMessage(encoded) }

// queryOf converts the compatibility methods' validated query values, keeping their order.
func queryOf(values *queryValues) *queryBuilder {
	query := &queryBuilder{}
	for _, key := range values.keys {
		query.add(key, values.values[key])
	}
	return query
}
