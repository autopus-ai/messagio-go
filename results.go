package messagio

import (
	"regexp"
	"strconv"
	"time"
)

var (
	messageMask     = regexp.MustCompile(`^\*{8}[0-9]{4}$`)
	suppressionMask = regexp.MustCompile(`^\+\*{2,11}[0-9]{4}$`)
	stateSet        = setOf(States...)
)

// fields reads a decoded JSON object with sticky failure: any absent or mistyped member makes
// ok false, so a projection checks once at the end.
type fields struct {
	m  map[string]any
	ok bool
}

// read starts the projection of one answer object. Members the projection does not read are
// tolerated, so a newer server can add response members without breaking the client; every
// member it reads keeps its type, enum and bound checks.
func read(value any) *fields {
	m, ok := value.(map[string]any)
	return &fields{m: m, ok: ok}
}

func (f *fields) str(key string) string {
	value, ok := f.m[key].(string)
	f.ok = f.ok && ok
	return value
}

// num reads a non-negative integer.
func (f *fields) num(key string) int64 {
	value, ok := f.m[key].(int64)
	f.ok = f.ok && ok && value >= 0
	return value
}

func (f *fields) signed(key string) int64 {
	value, ok := f.m[key].(int64)
	f.ok = f.ok && ok
	return value
}

func (f *fields) flag(key string) bool {
	value, ok := f.m[key].(bool)
	f.ok = f.ok && ok
	return value
}

func (f *fields) list(key string) []any {
	value, ok := f.m[key].([]any)
	f.ok = f.ok && ok
	return value
}

func (f *fields) check(condition bool) { f.ok = f.ok && condition }

func (f *fields) err() error { return protocolUnless(f.ok) }

// instant parses a canonical RFC 3339 UTC timestamp that round-trips exactly.
func instant(value string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, false
	}
	canonical, err := timestamp(at)
	return at, err == nil && canonical == value
}

// looseInstant parses any RFC 3339 instant.
func looseInstant(value string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339Nano, value)
	return at, err == nil
}

func messageStatus(f *fields) Message {
	return acceptedStatus(f, stateSet)
}

// acceptedStatus projects one message status whose state belongs to states.
func acceptedStatus(f *fields, states map[string]bool) Message {
	m := Message{MessageID: f.str("message_id"), State: f.str("state"),
		ResolvedType: MessageType(f.str("resolved_type")), Mode: Mode(f.str("mode")),
		TitleBytes: f.num("title_bytes"), BodyBytes: f.num("body_bytes"), MediaCount: f.num("media_count"),
		RecipientMask: f.str("recipient_mask")}
	f.check(states[m.State] && (m.Mode == ModeNormal || m.Mode == ModeTest) && channelSet[string(m.ResolvedType)] &&
		visiblePattern.MatchString(m.MessageID) && messageMask.MatchString(m.RecipientMask))
	return m
}

// A send answer adds the night reservation's scheduled state to the read states; a group status
// may also be an excluded recipient, which carries only its mask.
var acceptStateSet = setOf(append([]string{"scheduled"}, States...)...)

func messageResult(body map[string]any) (*Message, error) {
	f := read(body)
	replayed := f.flag("replayed")
	m := acceptedStatus(f, acceptStateSet)
	m.Replayed = replayed
	m.Deferred, m.ComplianceWarnings = deferral(f), warnings(f)
	m.Advertising, m.Price = advertising(f), price(f)
	f.check(m.Deferred == nil || m.State == "scheduled")
	return &m, f.err()
}

// detailResult projects the GET /v1/messages/{id} answer: the message status a read carries.
// A read is never a replay, so Replayed stays false.
func detailResult(body map[string]any) (*Message, error) {
	f := read(body)
	m := messageStatus(f)
	return &m, f.err()
}

func groupResult(body map[string]any) (*MessageGroup, error) {
	f := read(body)
	group := &MessageGroup{Replayed: f.flag("replayed"), Deferred: deferral(f), ComplianceWarnings: warnings(f)}
	rows := f.list("statuses")
	f.check(len(rows) > 0 && len(rows) <= 100)
	for _, row := range rows {
		inner := read(row)
		if inner.optional("state") == "excluded" {
			status := Message{State: "excluded", RecipientMask: inner.str("recipient_mask")}
			inner.check(messageMask.MatchString(status.RecipientMask))
			group.Statuses = append(group.Statuses, status)
		} else {
			group.Statuses = append(group.Statuses, acceptedStatus(inner, acceptStateSet))
		}
		f.ok = f.ok && inner.ok
	}
	return group, f.err()
}

func previewResult(body map[string]any) (*Preview, error) {
	f := read(body)
	p := &Preview{ResolvedType: MessageType(f.str("resolved_type")), Title: f.str("title"), Body: f.str("body"),
		TitleBytes: f.num("title_bytes"), BodyBytes: f.num("body_bytes"), MediaCount: f.num("media_count"),
		CompositionDigest: f.str("composition_digest")}
	f.check(channelSet[string(p.ResolvedType)])
	p.ComplianceWarnings, p.AdKeywords = warnings(f), adKeywords(f)
	p.Advertising, p.Price = advertising(f), price(f)
	return p, f.err()
}

func mediaResult(body map[string]any) (*MediaAsset, error) {
	f := read(body)
	asset := &MediaAsset{AssetID: f.str("asset_id"), MimeType: f.str("mime_type"), ByteCount: f.num("byte_count")}
	f.check(visiblePattern.MatchString(asset.AssetID) && asset.ByteCount > 0 && asset.ByteCount <= 200000 &&
		asset.MimeType == "image/jpeg")
	return asset, f.err()
}

// pageResult checks a page of messages, senders or suppressions. A message cursor must name
// the last row: its identifier, or for the recent order "<micros>:<identifier>".
func pageResult(body map[string]any, rows, cursor string, recent bool) (*Page, error) {
	f := read(body)
	for key := range body {
		f.check(key == rows || key == cursor)
	}
	values := f.list(rows)
	f.check(len(values) <= 100)
	page := &Page{Items: []map[string]any{}}
	if next, present := body[cursor]; present && next != nil {
		page.NextCursor, _ = next.(string)
		max := 256
		if cursor == "next_after_id" {
			max = 128
		}
		f.check(len(page.NextCursor) <= max && visibleText.MatchString(page.NextCursor))
	}
	ids := map[string]bool{}
	for _, value := range values {
		item := read(value)
		switch rows {
		case "messages":
			m := messageStatus(item)
			item.check(m.TitleBytes <= 64 && m.BodyBytes >= 1 && m.BodyBytes <= BodyByteCeilings[string(m.ResolvedType)] && m.MediaCount <= 1)
			_, ok := instant(item.str("created_at"))
			item.check(ok)
		case "senders":
			senderFields(item)
		default:
			s := suppressionFields(item)
			item.check(!ids[s.SuppressionID])
			ids[s.SuppressionID] = true
		}
		f.ok = f.ok && item.ok
		if item.ok {
			page.Items = append(page.Items, item.m)
		}
	}
	if f.ok && rows == "messages" && page.NextCursor != "" {
		f.check(len(page.Items) > 0)
		if f.ok {
			last := page.Items[len(page.Items)-1]
			expected := last["message_id"].(string)
			if recent {
				at, _ := instant(last["created_at"].(string))
				expected = strconv.FormatInt(at.UnixMicro(), 10) + ":" + expected
			}
			f.check(page.NextCursor == expected)
		}
	}
	return page, f.err()
}
