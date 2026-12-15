package messagio

import "time"

// AdOptions are the advertising request fields. Each is valid only with the ADVERTISEMENT
// classification; empty means absent, so the server default applies.
type AdOptions struct {
	Compose     string // "auto" (server default) inserts the label, sender name and footer; "manual" checks them
	SenderName  string // 1-20 characters, at most 60 UTF-8 bytes; overrides the workspace display name
	NightPolicy string // "defer" (server default), "refuse" or "allow" inside 20:50-08:01 KST
}

// Deferral is an advertising send asked inside the night window and reserved for later: the
// status is SCHEDULED, ScheduledAt the next 08:01 KST and DeferredFrom the moment it was asked.
type Deferral struct {
	Status       string
	ScheduledAt  time.Time
	DeferredFrom time.Time
}

// AdvertisingComposition is what the server did to an ADVERTISEMENT message. RenderedPrefix and
// RenderedSuffix are the exact text put before and after the member's body.
type AdvertisingComposition struct {
	Applied        bool
	Compose        string // "auto", "manual" or "" when absent
	SenderName     string
	OptOutNumber   string
	TitleLabelFix  string // "" when there is no title
	LabelFix       string
	SenderInserted bool
	FooterAppended bool
	RenderedPrefix string
	RenderedSuffix string
	AddedBytes     int64 // rendered body bytes minus member body bytes; may be negative
	TypeBefore     MessageType
	TypeAfter      MessageType
}

// MessagePrice is a KRW price in minor units (scale 2). UnitMinor and CostMinor are nil while the
// product has no published rate; Before is set only when the advertising text changed the type.
type MessagePrice struct {
	ResolvedType MessageType
	UnitMinor    *int64
	CostMinor    *int64
	Before       *PriceBefore
}

// PriceBefore is the type and unit price before the advertising text changed the type.
type PriceBefore struct {
	ResolvedType MessageType
	UnitMinor    *int64
}
