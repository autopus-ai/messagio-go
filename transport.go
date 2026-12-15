package messagio

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Version is the SDK release this source tree describes.
const Version = "0.1.0"

// UserAgent is sent on every request.
const UserAgent = "msgmcp-sdk-go/" + Version

// defaultTimeout, one attempt's timeout, is in defaults_generated.go, shared by every SDK.
const (
	jsonLimit       = 64 * 1024
	maxCredential   = 249
	contentTypeJSON = "application/json"
)

var (
	apiKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)
	jsonMedia     = regexp.MustCompile(`^(?i)application/json\s*(;.*)?$`)
)

// Option configures a client.
type Option func(*settings)

type settings struct {
	timeout   time.Duration
	transport http.RoundTripper
	retry     retrySettings
}

// WithTimeout bounds each attempt, including reading the answer. The default is 30 seconds; a
// context deadline that is sooner still wins.
func WithTimeout(timeout time.Duration) Option {
	return func(s *settings) { s.timeout = timeout }
}

// WithTransport replaces the HTTP round tripper, for example to add a proxy or custom TLS
// roots. Redirects are still refused and responses still bounded.
func WithTransport(transport http.RoundTripper) Option {
	return func(s *settings) { s.transport = transport }
}

type transport struct {
	http    *http.Client
	key     string
	timeout time.Duration
	retry   retrySettings
}

func newTransport(key string, options []Option) (*transport, error) {
	config := settings{timeout: defaultTimeout}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if config.timeout <= 0 {
		return nil, validation()
	}
	roundTripper := config.transport
	if roundTripper == nil {
		base := http.DefaultTransport.(*http.Transport).Clone()
		// Compressed answers are refused, so transparent decompression stays off.
		base.DisableCompression = true
		roundTripper = base
	}
	client := &http.Client{
		Transport: roundTripper,
		// Never follow redirects: a 3xx is answered as a protocol failure.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &transport{http: client, key: key, timeout: config.timeout, retry: config.retry}, nil
}

// origin accepts an https origin, or http for a literal loopback host, with no credentials,
// path, query or fragment.
func origin(value string) (string, error) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.Fragment != "" || strings.Contains(value, "#") || strings.Contains(value, "?") ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.Opaque != "" {
		return "", validation()
	}
	if port := parsed.Port(); port != "" {
		number, convErr := strconv.Atoi(port)
		if convErr != nil || number < 1 || number > 65535 {
			return "", validation()
		}
	}
	host := parsed.Hostname()
	loopback := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && loopback) {
		return "", validation()
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

type request struct {
	url         string
	method      string
	body        []byte
	contentType string
	idempotency string
	limit       int64
	// header adds request headers (generated operations' header parameters).
	header http.Header
}

type response struct {
	status    int
	header    http.Header
	body      []byte
	requestID string
}

// do sends one request under the transport's timeout. Every failure is sanitized.
func (t *transport) do(ctx context.Context, r request) (*response, error) {
	return t.attempt(ctx, r, t.timeout)
}

// attempt sends one attempt of a request under the given timeout. Retrying is invoke's decision:
// nothing here repeats a request.
func (t *transport) attempt(ctx context.Context, r request, timeout time.Duration) (*response, error) {
	if ctx == nil {
		return nil, validation()
	}
	if ctx.Err() != nil {
		return nil, transportFailure(ctx)
	}
	parent := ctx
	ctx, cancel := t.retry.clock().withTimeout(ctx, timeout)
	defer cancel()
	var reader io.Reader
	if r.body != nil {
		reader = bytes.NewReader(r.body)
	}
	outgoing, err := http.NewRequestWithContext(ctx, r.method, r.url, reader)
	if err != nil {
		return nil, validation()
	}
	outgoing.Header.Set("Accept", contentTypeJSON)
	outgoing.Header.Set("Cache-Control", "no-store")
	outgoing.Header.Set("User-Agent", UserAgent)
	if t.key != "" {
		outgoing.Header.Set("Authorization", "Bearer "+t.key)
	}
	if r.idempotency != "" {
		outgoing.Header.Set("Idempotency-Key", r.idempotency)
	}
	if r.body != nil {
		outgoing.Header.Set("Content-Type", r.contentType)
	}
	for name, values := range r.header {
		outgoing.Header[name] = values
	}
	answer, err := t.http.Do(outgoing)
	if err != nil {
		return nil, transportFailure(parent)
	}
	defer answer.Body.Close()
	if answer.StatusCode >= 300 && answer.StatusCode < 400 {
		return nil, &Error{Kind: KindProtocol, Status: answer.StatusCode, Fault: FaultRedirect}
	}
	if answer.Header.Get("Content-Encoding") != "" {
		return nil, protocol()
	}
	limit := r.limit
	if limit == 0 {
		limit = jsonLimit
	}
	raw, err := io.ReadAll(io.LimitReader(answer.Body, limit+1))
	if err != nil {
		return nil, transportFailure(parent)
	}
	if int64(len(raw)) > limit {
		return nil, &Error{Kind: KindProtocol, Fault: FaultResponseTooLarge}
	}
	if answer.ContentLength >= 0 && answer.ContentLength != int64(len(raw)) {
		return nil, protocol()
	}
	return &response{status: answer.StatusCode, header: answer.Header, body: raw,
		requestID: answer.Header.Get("X-Request-Id")}, nil
}

// transportFailure is aborted when the caller's own context ended, and network otherwise,
// including the client's own timeout. The original error is never attached.
func transportFailure(parent context.Context) error {
	if parent.Err() != nil {
		return &Error{Kind: KindAborted, cause: parent.Err()}
	}
	return newError(KindNetwork)
}

// validKey reports whether key has the API-key shape <id>.<secret>.
func validKey(key string) bool {
	return len(key) <= maxCredential && apiKeyPattern.MatchString(key)
}
