package messagio

import "math/bits"

var (
	registrationStates = setOf("pending", "approved", "rejected")
	reviewStates       = setOf("pending", "in_review", "approved", "rejected")
	effectiveStates    = setOf("pending", "in_review", "approved", "rejected", "blocked")
	quoteProducts      = setOf("message.sms", "message.lms")
)

func money(value any, signed bool) Money {
	f := read(value)
	m := Money{Currency: f.str("currency"), Scale: int(f.num("scale"))}
	if signed {
		m.AmountMinor = f.signed("amount_minor")
	} else {
		m.AmountMinor = f.num("amount_minor")
	}
	if !f.ok || m.Currency != "KRW" || m.Scale != 2 {
		return Money{Scale: -1}
	}
	return m
}

func (m Money) valid() bool { return m.Scale == 2 }

func walletResult(body map[string]any) (*WalletBalance, error) {
	f := read(body)
	w := &WalletBalance{Posted: money(body["posted"], false), Held: money(body["held"], false),
		Available: money(body["available"], false)}
	f.check(w.Posted.valid() && w.Held.valid() && w.Available.valid() &&
		w.Posted.AmountMinor-w.Held.AmountMinor == w.Available.AmountMinor)
	return w, f.err()
}

// quoteResult binds the answer to the request: same product and quantity, an exact
// unit*quantity total, and 201/fresh or 200/replayed.
func quoteResult(status int, body map[string]any, input QuoteInput) (*Quote, error) {
	f := read(body)
	q := &Quote{QuoteID: f.str("quote_id"), ProductCode: f.str("product_code"), Quantity: f.num("quantity"),
		Unit: money(body["unit"], false), Total: money(body["total"], false), Replayed: f.flag("replayed")}
	at, ok := instant(f.str("expires_at"))
	q.ExpiresAt = at
	f.check(ok && visiblePattern.MatchString(q.QuoteID) && quoteProducts[q.ProductCode] &&
		q.ProductCode == input.ProductCode && q.Quantity == input.Quantity && q.Unit.valid() && q.Total.valid() &&
		q.Unit.AmountMinor > 0 && q.Total.AmountMinor > 0)
	if f.ok {
		high, low := bits.Mul64(uint64(q.Unit.AmountMinor), uint64(q.Quantity))
		f.check(high == 0 && low <= 1<<63-1 && int64(low) == q.Total.AmountMinor)
		f.check(status == 201 && !q.Replayed || status == 200 && q.Replayed)
	}
	return q, f.err()
}

func walletEntriesResult(body map[string]any, limit int) (*WalletEntriesPage, error) {
	f := read(body)
	for key := range body {
		f.check(key == "entries" || key == "next_cursor")
	}
	rows := f.list("entries")
	if limit == 0 {
		limit = 50
	}
	f.check(len(rows) <= limit)
	page := &WalletEntriesPage{Entries: []WalletEntry{}}
	if _, present := body["next_cursor"]; present {
		page.NextCursor = f.str("next_cursor")
		f.check(validWalletCursor(page.NextCursor))
	}
	for _, row := range rows {
		e := read(row)
		entry := WalletEntry{EntryID: e.str("entry_id"), Delta: money(e.m["delta"], true)}
		at, ok := instant(e.str("created_at"))
		entry.CreatedAt = at
		e.check(ok && entry.EntryID != "" && entry.Delta.valid())
		f.ok = f.ok && e.ok
		page.Entries = append(page.Entries, entry)
	}
	return page, f.err()
}

func senderFields(f *fields) Sender {
	s := Sender{SenderID: f.str("sender_id"), SenderMask: f.str("sender_mask"),
		RegistrationStatus: f.str("registration_status"), RegistrationVersion: f.num("registration_version"),
		ReviewState: f.str("review_state"), PolicyVersion: f.num("policy_version"),
		EffectiveState: f.str("effective_state")}
	f.check(s.SenderID != "" && messageMask.MatchString(s.SenderMask) && registrationStates[s.RegistrationStatus] &&
		s.RegistrationVersion > 0 && reviewStates[s.ReviewState] && s.PolicyVersion > 0 &&
		effectiveStates[s.EffectiveState])
	return s
}

func suppressionFields(f *fields) Suppression {
	s := Suppression{SuppressionID: f.str("suppression_id"), SenderID: f.str("sender_id"),
		RecipientMask: f.str("recipient_mask"), Source: f.str("source"), State: f.str("state"),
		Version: f.num("version")}
	f.check(s.SuppressionID != "" && s.SenderID != "" && suppressionMask.MatchString(s.RecipientMask) &&
		(s.Source == "customer" || s.Source == "provider_opt_out") && (s.State == "ACTIVE" || s.State == "RELEASED") &&
		s.Version > 0)
	return s
}

// pricingResult checks the current rate card: SMS and LMS (MMS optional), each effective now.
func pricingResult(body map[string]any) (map[string]any, error) {
	f := read(body)
	now, ok := looseInstant(f.str("as_of"))
	f.check(ok)
	rates := f.list("rates")
	f.check(len(rates) >= 2 && len(rates) <= 3)
	products := map[string]bool{}
	for _, value := range rates {
		r := read(value)
		code := r.str("product_code")
		from, fromOK := looseInstant(r.str("effective_from"))
		scope := r.str("scope")
		r.check(fromOK && (code == "message.sms" || code == "message.lms" || code == "message.mms") && !products[code] &&
			(scope == "GLOBAL" || scope == "WORKSPACE") && r.str("rate_id") != "" && r.str("version_id") != "" &&
			!now.Before(from))
		unit := money(r.m["unit"], false)
		r.check(unit.valid() && unit.AmountMinor > 0)
		if until, present := r.m["effective_until"]; present && until != nil {
			end, endOK := looseInstant(r.str("effective_until"))
			r.check(endOK && now.Before(end))
		} else {
			r.check(present)
		}
		products[code] = true
		f.ok = f.ok && r.ok
	}
	f.check(products["message.sms"] && products["message.lms"])
	return body, f.err()
}
