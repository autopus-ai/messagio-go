package messagio

import (
	"context"
	"strconv"
	"unicode/utf8"
)

// Client is the API-key client. Messages and media go to the P5 origin; senders,
// suppressions, wallet, pricing and quotes go to the public origin. It retries only the calls the
// contract marks safe (see WithMaxRetries) and never follows redirects: after an ambiguous
// mutation failure, reconcile with the same idempotency key, because a new key can duplicate the
// effect. A Client is safe for concurrent use.
type Client struct {
	publicOrigin string
	p5Origin     string
	http         *transport
	// The generated operation services (Client.Messages(), ...) also use these; see New.
	ingestOrigin   string
	workspaceID    string
	publishableKey string
	ingest         *transport
	anonymous      *transport
}

// NewClient validates both origins and the caller-owned API key (<id>.<secret>).
func NewClient(publicOrigin, p5Origin, apiKey string, options ...Option) (*Client, error) {
	if publicOrigin == "" || p5Origin == "" || apiKey == "" {
		return nil, validation()
	}
	return New(Config{PublicOrigin: publicOrigin, P5Origin: p5Origin, APIKey: apiKey}, options...)
}

// String never reveals the credential.
func (c *Client) String() string { return "messagio.Client[credentials=redacted]" }

// GoString never reveals the credential.
func (c *Client) GoString() string { return c.String() }

// Send submits one message under a caller-supplied idempotency key (1-128 visible ASCII).
// Persist the key before calling; a held send returns an *Error with CodePostApprovalPending.
func (c *Client) Send(ctx context.Context, input Composition, idempotencyKey string) (*Message, error) {
	if err := visible(idempotencyKey, 128); err != nil {
		return nil, err
	}
	body, err := compositionJSON(input)
	if err != nil {
		return nil, err
	}
	_, answer, err := c.answerOf(ctx, opMessagesSend, call{body: jsonBody(body), key: idempotencyKey})
	if err != nil {
		return nil, err
	}
	return messageResult(answer)
}

// SendGroup submits one to a hundred recipients that each carry their own variables.
func (c *Client) SendGroup(ctx context.Context, input GroupComposition, idempotencyKey string) (*MessageGroup, error) {
	if err := visible(idempotencyKey, 128); err != nil {
		return nil, err
	}
	body, err := groupJSON(input)
	if err != nil {
		return nil, err
	}
	_, answer, err := c.answerOf(ctx, opMessagesSend, call{body: jsonBody(body), key: idempotencyKey})
	if err != nil {
		return nil, err
	}
	return groupResult(answer)
}

// Preview composes without sending.
func (c *Client) Preview(ctx context.Context, input Composition) (*Preview, error) {
	body, err := compositionJSON(input)
	if err != nil {
		return nil, err
	}
	_, answer, err := c.answerOf(ctx, opMessagesPreview, call{body: jsonBody(body)})
	if err != nil {
		return nil, err
	}
	return previewResult(answer)
}

// GetMessage reads one message's safe status.
func (c *Client) GetMessage(ctx context.Context, messageID string) (*Message, error) {
	if _, err := segment(messageID); err != nil {
		return nil, err
	}
	answer, err := c.get(ctx, opMessagesGetMessage, call{path: []pathValue{{"message_id", messageID}}})
	if err != nil {
		return nil, err
	}
	return detailResult(answer)
}

// ListMessages reads one page; pass the returned cursor to request the next page.
func (c *Client) ListMessages(ctx context.Context, query PageQuery) (*Page, error) {
	values, err := pageValues(query, "after_id", 128)
	if err != nil {
		return nil, err
	}
	answer, err := c.get(ctx, opMessagesListMessages, call{query: queryOf(values)})
	if err != nil {
		return nil, err
	}
	return pageResult(answer, "messages", "next_after_id", false)
}

// SearchMessages reads one page of messages inside a window of at most 31 days. A workspace
// that has not opted in to body search answers BodyContains with CodeBodySearchNotEnabled.
func (c *Client) SearchMessages(ctx context.Context, filter MessageFilter, query PageQuery, options SearchOptions) (*Page, error) {
	values, err := filterValues(filter)
	if err != nil {
		return nil, err
	}
	page, err := pageValues(query, "after_id", 128)
	if err != nil {
		return nil, err
	}
	for _, key := range page.keys {
		values.set(key, page.values[key])
	}
	switch options.Sort {
	case SortIdentifier:
	case SortRecent:
		values.set("sort", "recent")
	default:
		return nil, validation()
	}
	if options.BodyContains != "" {
		// Passed verbatim: the server decides the match, so nothing is trimmed or folded.
		length := utf8.RuneCountInString(options.BodyContains)
		if !utf8.ValidString(options.BodyContains) || length < 2 || length > 100 {
			return nil, validation()
		}
		values.set("body_contains", options.BodyContains)
	}
	answer, err := c.get(ctx, opMessagesSearchMessages, call{query: queryOf(values)})
	if err != nil {
		return nil, err
	}
	result, err := pageResult(answer, "messages", "next_after_id", options.Sort == SortRecent)
	if err != nil {
		return nil, err
	}
	for _, item := range result.Items {
		if item["resolved_type"] == string(TypeMMS) || item["media_count"] != int64(0) {
			return nil, protocol()
		}
	}
	return result, nil
}

// SummarizeMessages returns the state and channel totals of a window.
func (c *Client) SummarizeMessages(ctx context.Context, filter MessageFilter) (map[string]any, error) {
	values, err := filterValues(filter)
	if err != nil {
		return nil, err
	}
	answer, err := c.get(ctx, opMessagesSummarizeMessages, call{query: queryOf(values)})
	if err != nil {
		return nil, err
	}
	return summaryResult(answer, values.values["from"], values.values["to"])
}

// MessageMetrics returns monthly totals for 1-12 months ending at window.Until.
func (c *Client) MessageMetrics(ctx context.Context, window MetricsWindow) (map[string]any, error) {
	months := window.Months
	if months == 0 {
		months = 1
	}
	if window.Until.IsZero() || months < 1 || months > 12 || window.Type != "" && !channelSet[string(window.Type)] {
		return nil, validation()
	}
	until, err := timestamp(window.Until)
	if err != nil {
		return nil, err
	}
	values := &queryValues{}
	values.set("until", until)
	values.set("months", strconv.Itoa(months))
	if window.Type != "" {
		values.set("type", string(window.Type))
	}
	answer, err := c.get(ctx, opMessagesMessageMetrics, call{query: queryOf(values)})
	if err != nil {
		return nil, err
	}
	return metricsResult(answer, months)
}

// CreateMedia uploads one JPEG of 1-200,000 bytes as multipart/form-data.
func (c *Client) CreateMedia(ctx context.Context, jpeg []byte, idempotencyKey string) (*MediaAsset, error) {
	if err := visible(idempotencyKey, 128); err != nil {
		return nil, err
	}
	if len(jpeg) == 0 || len(jpeg) > 200000 {
		return nil, validation()
	}
	parts := []FilePart{{Name: "media", ContentType: "image/jpeg", Data: jpeg}}
	_, answer, err := c.answerOf(ctx, opMessagesCreateMedia, call{parts: parts, key: idempotencyKey})
	if err != nil {
		return nil, err
	}
	return mediaResult(answer)
}

// GetMedia reads one uploaded asset.
func (c *Client) GetMedia(ctx context.Context, assetID string) (*MediaAsset, error) {
	if _, err := segment(assetID); err != nil {
		return nil, err
	}
	answer, err := c.get(ctx, opMessagesGetMedia, call{path: []pathValue{{"media_id", assetID}}})
	if err != nil {
		return nil, err
	}
	return mediaResult(answer)
}
