package messagio

import (
	"regexp"
	"unicode/utf8"
)

var (
	publishablePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	controlPattern     = regexp.MustCompile(`[\x00-\x1f\x7f]`)
)

// Config configures New. Every field is optional on its own, but at least one credential is
// required. An operation whose origin, credential or workspace is not configured is refused
// with kind validation before anything is sent.
type Config struct {
	// PublicOrigin serves the public API-key routes (workspace resources, senders, wallet).
	PublicOrigin string
	// P5Origin serves the message routes (/v1/messages, /v1/media).
	P5Origin string
	// IngestOrigin serves CRM ingest (/v1/track, /v1/identify, /v1/batch, /v1/client/batch).
	IngestOrigin string
	// APIKey is the workspace API key <key_id>.<secret>, sent as Authorization: Bearer.
	APIKey string
	// WorkspaceID is bound once and fills {workspace_id} of every workspace operation; it is
	// never a method argument.
	WorkspaceID string
	// IngestKey is the secret CRM ingest key, sent as Authorization: Bearer on ingest calls.
	IngestKey string
	// PublishableKey is the publishable CRM key, sent as the query parameter its operation
	// names (browser-style client batch).
	PublishableKey string
}

// New builds a client for the generated operation services (client.Messages(),
// client.Webhooks(), ...) and the hand-written compatibility methods. Like NewClient it never
// retries, never follows redirects and bounds every answer.
func New(config Config, options ...Option) (*Client, error) {
	c := &Client{workspaceID: config.WorkspaceID, publishableKey: config.PublishableKey}
	for _, field := range []struct {
		value  string
		target *string
	}{{config.PublicOrigin, &c.publicOrigin}, {config.P5Origin, &c.p5Origin}, {config.IngestOrigin, &c.ingestOrigin}} {
		if field.value == "" {
			continue
		}
		valid, err := origin(field.value)
		if err != nil {
			return nil, err
		}
		*field.target = valid
	}
	if config.APIKey == "" && config.IngestKey == "" && config.PublishableKey == "" ||
		config.APIKey != "" && !validKey(config.APIKey) || config.IngestKey != "" && !validKey(config.IngestKey) ||
		config.PublishableKey != "" && !publishablePattern.MatchString(config.PublishableKey) ||
		config.WorkspaceID != "" && !validWorkspace(config.WorkspaceID) {
		return nil, validation()
	}
	base, err := newTransport(config.APIKey, options)
	if err != nil {
		return nil, err
	}
	c.http = base
	ingest, anonymous := *base, *base
	ingest.key, anonymous.key = config.IngestKey, ""
	c.ingest, c.anonymous = &ingest, &anonymous
	return c, nil
}

// validWorkspace accepts 1-128 bytes of valid UTF-8 without control characters, refusing the
// dot segments; the value is percent-encoded into the path, so it cannot change the URL.
func validWorkspace(id string) bool {
	return len(id) <= 128 && id != "." && id != ".." && utf8.ValidString(id) && !controlPattern.MatchString(id)
}
