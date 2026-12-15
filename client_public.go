package messagio

import (
	"context"
	"strconv"
	"time"
)

// ListSenders reads one page of the workspace's sender numbers (public origin).
func (c *Client) ListSenders(ctx context.Context, query PageQuery) (*Page, error) {
	values, err := pageValues(query, "cursor", 256)
	if err != nil {
		return nil, err
	}
	answer, err := c.get(ctx, opSendersListSenders, call{query: queryOf(values)})
	if err != nil {
		return nil, err
	}
	return pageResult(answer, "senders", "next_cursor", false)
}

// GetSender reads one sender number.
func (c *Client) GetSender(ctx context.Context, senderID string) (*Sender, error) {
	if _, err := segment(senderID); err != nil {
		return nil, err
	}
	answer, err := c.get(ctx, opSendersGetSender, call{path: []pathValue{{"sender_id", senderID}}})
	if err != nil {
		return nil, err
	}
	f := read(answer)
	sender := senderFields(f)
	f.check(sender.SenderID == senderID)
	return &sender, f.err()
}

// CreateSender registers a canonical E.164 sender number for review.
func (c *Client) CreateSender(ctx context.Context, canonicalSender string) (*Sender, error) {
	if !e164Pattern.MatchString(canonicalSender) {
		return nil, validation()
	}
	body, err := boundedJSON(map[string]any{"canonical_sender": canonicalSender})
	if err != nil {
		return nil, err
	}
	_, answer, err := c.answerOf(ctx, opSendersCreateSender, call{body: jsonBody(body)})
	if err != nil {
		return nil, err
	}
	f := read(answer)
	sender := senderFields(f)
	f.check(len(sender.SenderMask) == 12 && sender.SenderMask[8:] == canonicalSender[len(canonicalSender)-4:])
	return &sender, f.err()
}

// ListSuppressions reads one page of suppressions, optionally for one sender.
func (c *Client) ListSuppressions(ctx context.Context, query SuppressionQuery) (*Page, error) {
	values, err := pageValues(PageQuery{Limit: query.Limit, Cursor: query.Cursor}, "cursor", 256)
	if err != nil {
		return nil, err
	}
	if query.SenderID != "" {
		if err := visible(query.SenderID, 128); err != nil {
			return nil, err
		}
		values.set("sender_id", query.SenderID)
	}
	answer, err := c.get(ctx, opSuppressionsListSuppressions, call{query: queryOf(values)})
	if err != nil {
		return nil, err
	}
	page, err := pageResult(answer, "suppressions", "next_cursor", false)
	if err != nil {
		return nil, err
	}
	limit := query.Limit
	if limit == 0 {
		limit = 50
	}
	ok := len(page.Items) <= limit
	for _, row := range page.Items {
		ok = ok && (query.SenderID == "" || row["sender_id"] == query.SenderID)
	}
	return page, protocolUnless(ok)
}

// CreateSuppression stops sends from senderID to an E.164 recipient. A new suppression answers
// 201; a replay of the same request answers 200 with the stored suppression.
func (c *Client) CreateSuppression(ctx context.Context, senderID, recipient string) (*Suppression, error) {
	if visible(senderID, 128) != nil || !e164Pattern.MatchString(recipient) {
		return nil, validation()
	}
	body, err := boundedJSON(map[string]any{"sender_id": senderID, "recipient": recipient})
	if err != nil {
		return nil, err
	}
	status, answer, err := c.answerOf(ctx, opSuppressionsCreateSuppression, call{body: jsonBody(body)})
	if err != nil {
		return nil, err
	}
	f := read(answer)
	s := suppressionFields(f)
	f.check(s.SenderID == senderID && len(s.RecipientMask) == len(recipient) &&
		s.RecipientMask[len(s.RecipientMask)-4:] == recipient[len(recipient)-4:] && s.State == "ACTIVE" &&
		(status == 200 || s.Source == "customer" && s.Version == 1))
	return &s, f.err()
}

// ReleaseSuppression releases a customer suppression at its expected version.
func (c *Client) ReleaseSuppression(ctx context.Context, suppressionID string, expectedVersion int64) (*Suppression, error) {
	if _, err := segment(suppressionID); err != nil {
		return nil, err
	}
	if expectedVersion <= 0 || expectedVersion == 1<<63-1 {
		return nil, validation()
	}
	body, err := boundedJSON(map[string]any{"expected_version": expectedVersion})
	if err != nil {
		return nil, err
	}
	_, answer, err := c.answerOf(ctx, opSuppressionsReleaseSuppression,
		call{path: []pathValue{{"suppression_id", suppressionID}}, body: jsonBody(body)})
	if err != nil {
		return nil, err
	}
	f := read(answer)
	s := suppressionFields(f)
	f.check(s.SuppressionID == suppressionID && s.Source == "customer" && s.State == "RELEASED" &&
		s.Version == expectedVersion+1)
	return &s, f.err()
}

// GetWalletBalance reads posted, held and available KRW.
func (c *Client) GetWalletBalance(ctx context.Context) (*WalletBalance, error) {
	answer, err := c.get(ctx, opBillingGetWalletBalance, call{})
	if err != nil {
		return nil, err
	}
	return walletResult(answer)
}

// ListWalletEntries reads one page of signed ledger rows, newest first. limit is 1-100 (0 means 50).
// Separate pages and balance calls are not an atomic snapshot.
func (c *Client) ListWalletEntries(ctx context.Context, query PageQuery) (*WalletEntriesPage, error) {
	return c.ListWalletEntriesSorted(ctx, query, "", "")
}

// ListWalletEntriesSorted reads one ledger page sorted by sort ("created_at", or "" for it) in order
// ("asc", "desc", or "" for newest first). A cursor only continues the sort and order it was made for.
func (c *Client) ListWalletEntriesSorted(ctx context.Context, query PageQuery, sort, order string) (*WalletEntriesPage, error) {
	if (sort != "" && sort != "created_at") || (order != "" && order != "asc" && order != "desc") {
		return nil, validation()
	}
	values := &queryValues{}
	if query.Limit != 0 {
		if query.Limit < 1 || query.Limit > 100 {
			return nil, validation()
		}
		values.set("limit", strconv.Itoa(query.Limit))
	}
	if query.Cursor != "" {
		if !validWalletCursor(query.Cursor) {
			return nil, validation()
		}
		values.set("cursor", query.Cursor)
	}
	if sort != "" {
		values.set("sort", sort)
	}
	if order != "" {
		values.set("order", order)
	}
	answer, err := c.get(ctx, opBillingListWalletEntries, call{query: queryOf(values)})
	if err != nil {
		return nil, err
	}
	return walletEntriesResult(answer, query.Limit)
}

// GetCurrentPricing reads the rate card in effect now.
func (c *Client) GetCurrentPricing(ctx context.Context) (map[string]any, error) {
	answer, err := c.get(ctx, opBillingGetCurrentPricing, call{})
	if err != nil {
		return nil, err
	}
	return pricingResult(answer)
}

// CreateQuote prices message.sms or message.lms for 1-1,000,000 messages. It does not debit
// the wallet; a replay with the same key answers the stored quote with Replayed set.
func (c *Client) CreateQuote(ctx context.Context, input QuoteInput, idempotencyKey string) (*Quote, error) {
	if err := visible(idempotencyKey, 128); err != nil {
		return nil, err
	}
	if !quoteProducts[input.ProductCode] || input.Quantity < 1 || input.Quantity > 1000000 {
		return nil, validation()
	}
	body, err := boundedJSON(map[string]any{"product_code": input.ProductCode, "quantity": input.Quantity})
	if err != nil {
		return nil, err
	}
	status, answer, err := c.answerOf(ctx, opBillingCreateQuote, call{body: jsonBody(body), key: idempotencyKey})
	if err != nil {
		return nil, err
	}
	return quoteResult(status, answer, input)
}

// ExportMessages downloads the validated message-results.xlsx for a window.
func (c *Client) ExportMessages(ctx context.Context, filter MessageFilter) (*Download, error) {
	values, err := filterValues(filter)
	if err != nil {
		return nil, err
	}
	return c.download(ctx, opMessagesExportMessages, queryOf(values), "message-results.xlsx", filter)
}

// ExportWalletEntries downloads the validated wallet-ledger.xlsx for [from, until).
func (c *Client) ExportWalletEntries(ctx context.Context, from, until time.Time) (*Download, error) {
	filter := MessageFilter{From: from, To: until}
	values, err := filterValues(filter)
	if err != nil {
		return nil, err
	}
	window := &queryValues{}
	window.set("from", values.values["from"])
	window.set("until", values.values["to"])
	return c.download(ctx, opBillingExportWalletEntries, queryOf(window), "wallet-ledger.xlsx", filter)
}
