package messagio

import "time"

// Classification states whether a message is transactional or advertising.
type Classification string

// Mode selects a normal send or a test send.
type Mode string

// MessageType is a composition request type (SMS, LMS, MMS, AUTO) or, on the reporting axes,
// any stored channel the contract declares.
type MessageType string

// MessageSort is the page order of a message search.
type MessageSort string

const (
	Transactional Classification = "TRANSACTIONAL"
	Advertisement Classification = "ADVERTISEMENT"

	ModeNormal Mode = "NORMAL"
	ModeTest   Mode = "TEST"

	TypeSMS        MessageType = "SMS"
	TypeLMS        MessageType = "LMS"
	TypeMMS        MessageType = "MMS"
	TypeAuto       MessageType = "AUTO"
	TypeAlimtalk   MessageType = "ALIMTALK"
	TypeFriendtalk MessageType = "FRIENDTALK"
	TypeRCS        MessageType = "RCS"
	TypeNavertalk  MessageType = "NAVERTALK"

	// SortIdentifier is the default identifier order.
	SortIdentifier MessageSort = ""
	// SortRecent is newest first, paged on the creation-instant and identifier keyset.
	SortRecent MessageSort = "recent"
)

// Composition is a single-recipient send or preview request.
type Composition struct {
	SenderID       string
	Recipient      string
	Classification Classification
	Mode           Mode
	RequestedType  MessageType
	Title          string // optional; empty means absent
	Body           string
	Variables      map[string]string
	AssetID        string // optional MMS/AUTO media asset
	Advertising    AdOptions
}

// RecipientVariables is one recipient of a group send with its own variables.
type RecipientVariables struct {
	Recipient string
	Variables map[string]string
}

// GroupComposition addresses one to a hundred distinct recipients under one idempotency key.
type GroupComposition struct {
	SenderID       string
	Recipients     []RecipientVariables
	Classification Classification
	Mode           Mode
	RequestedType  MessageType
	Title          string
	Body           string
	AssetID        string
	Advertising    AdOptions
}

// PageQuery is an optional limit (0 means the server default) and an opaque cursor.
type PageQuery struct {
	Limit  int
	Cursor string
}

// MessageFilter is a half-open window of at most 31 days with optional state and type.
type MessageFilter struct {
	From   time.Time
	To     time.Time
	Status string
	Type   MessageType
}

// SearchOptions selects the search order and the opt-in body content axis (2-100 characters).
type SearchOptions struct {
	Sort         MessageSort
	BodyContains string
}

// MetricsWindow is a closed monthly window of 1-12 months ending at Until (0 means 1).
type MetricsWindow struct {
	Until  time.Time
	Months int
	Type   MessageType
}

// SuppressionQuery filters the suppression list by sender.
type SuppressionQuery struct {
	SenderID string
	Limit    int
	Cursor   string
}

// QuoteInput requests a price quote for message.sms or message.lms, quantity 1-1,000,000.
type QuoteInput struct {
	ProductCode string
	Quantity    int64
}

// Message is the safe projection of one accepted message. delivery_unknown is a state, not a
// retry signal.
type Message struct {
	MessageID     string
	State         string
	Replayed      bool
	ResolvedType  MessageType
	Mode          Mode
	TitleBytes    int64
	BodyBytes     int64
	MediaCount    int64
	RecipientMask string
	// Deferred is set only on a send answer an advertising night deferral reserved for later.
	Deferred *Deferral
	// The send answer's advertising findings; empty on reads and when there is no finding.
	ComplianceWarnings []ComplianceWarning
	Advertising        *AdvertisingComposition // present only for ADVERTISEMENT send answers
	Price              *MessagePrice           // present only on single send answers that price it
}

// MessageGroup is the answer of a group send: one masked status per recipient, in order. An
// ADVERTISEMENT recipient the consent rules skip answers state "excluded" with only its mask.
type MessageGroup struct {
	Replayed           bool
	Statuses           []Message // Replayed is false on each element; the group carries it once.
	Deferred           *Deferral
	ComplianceWarnings []ComplianceWarning
}

// ComplianceWarning is one advisory or enforced advertising finding of a preview.
type ComplianceWarning struct {
	Code     string
	Severity string
}

// Preview is a composed message as the server would send it.
type Preview struct {
	ResolvedType       MessageType
	Title              string
	Body               string
	TitleBytes         int64
	BodyBytes          int64
	MediaCount         int64
	CompositionDigest  string
	ComplianceWarnings []ComplianceWarning
	AdKeywords         []string // present only with looks_like_advertisement
	Advertising        *AdvertisingComposition
	Price              *MessagePrice
}

// Page is one page of rows with the server cursor for the next page, if any.
type Page struct {
	Items      []map[string]any
	NextCursor string
}

// MediaAsset is an uploaded JPEG.
type MediaAsset struct {
	AssetID   string
	MimeType  string
	ByteCount int64
}

// Money is an exact KRW amount in minor units (scale 2).
type Money struct {
	Currency    string
	Scale       int
	AmountMinor int64
}

// WalletBalance is posted minus held equals available.
type WalletBalance struct {
	Posted, Held, Available Money
}

// Quote is a priced quote; creating one does not debit the wallet.
type Quote struct {
	QuoteID     string
	ProductCode string
	Quantity    int64
	Unit        Money
	Total       Money
	ExpiresAt   time.Time
	Replayed    bool
}

// WalletEntry is one signed ledger row.
type WalletEntry struct {
	EntryID   string
	Delta     Money
	CreatedAt time.Time
}

// WalletEntriesPage is one page of ledger rows.
type WalletEntriesPage struct {
	Entries    []WalletEntry
	NextCursor string
}

// Sender is a registered sender number projection.
type Sender struct {
	SenderID            string
	SenderMask          string
	RegistrationStatus  string
	RegistrationVersion int64
	ReviewState         string
	PolicyVersion       int64
	EffectiveState      string
}

// Suppression is one recipient suppression row.
type Suppression struct {
	SuppressionID string
	SenderID      string
	RecipientMask string
	Source        string
	State         string
	Version       int64
}

// Download is a validated XLSX export.
type Download struct {
	Bytes       []byte
	Filename    string
	ContentType string
}
