package messagio

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Default bounds of a generated operation that declares none. The answer cap and the nesting
// depth (defaultResponseLimit, defaultJSONDepth) are in defaults_generated.go, shared by every SDK.
const defaultErrorLimit = 64 * 1024

var partNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// operation describes one generated API operation; tools/sdkgen emits one per OpenAPI
// operation. success and pending list statuses ("200", "2XX") separated by spaces; result is
// "json", "bytes" or "empty"; codes lists the refusal codes the operation declares. idempotent
// requires the caller's Idempotency-Key; optionalKey accepts one and generates it when absent.
type operation struct {
	id, method, path, origin, credential, credentialQuery string
	workspace, idempotent, optionalKey, multipart, binary bool
	success, pending, result, mediaType, codes            string
	// retry is the contract's x-msgmcp-retry: "safe" or "keyed"; empty means never.
	retry string
	// shape is the JSON status -> answer shape map the answer is checked against (shape_check.go).
	shape                                     string
	maxBody, maxResponse, maxTokens, maxDepth int64
	maxErrorBody                              int64
}

// call carries one invocation's arguments from a generated method to invoke.
type call struct {
	path   []pathValue
	query  *queryBuilder
	header []headerValue
	body   any
	parts  []FilePart
	key    string
	out    any
	// meta, when set, receives the answer's status and headers (compatibility methods).
	meta *response
}

type pathValue struct{ name, value string }

type headerValue struct {
	name  string
	value *string
}

// FilePart is one part of a multipart/form-data upload operation.
type FilePart struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Data        []byte `json:"data_base64"`
}

type scalarValue interface {
	~string | ~int64 | ~float64 | ~bool
}

func pathOf[T scalarValue](name string, value T) pathValue { return pathValue{name, fmt.Sprint(value)} }

// queryBuilder keeps query parameters in call order.
type queryBuilder struct{ pairs []string }

func (q *queryBuilder) add(name, value string) {
	q.pairs = append(q.pairs, escapeSegment(name)+"="+escapeSegment(value))
}

func (q *queryBuilder) encode() string {
	if q == nil || len(q.pairs) == 0 {
		return ""
	}
	return "?" + strings.Join(q.pairs, "&")
}

func required[T scalarValue](q *queryBuilder, name string, value T) { q.add(name, fmt.Sprint(value)) }

func optional[T scalarValue](q *queryBuilder, name string, value *T) {
	if value != nil {
		q.add(name, fmt.Sprint(*value))
	}
}

// escapeSegment percent-encodes every byte outside RFC 3986 unreserved (A-Z a-z 0-9 - . _ ~).
func escapeSegment(value string) string {
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			out.WriteByte(c)
			continue
		}
		fmt.Fprintf(&out, "%%%02X", c)
	}
	return out.String()
}

func validSegment(value string) bool {
	return value != "" && value != "." && value != ".." && len(value) <= 1024 && utf8.ValidString(value)
}

// invoke runs one generated operation. The request is built once; a call the contract marks safe
// may send it again (retry.go), always with the same key and bytes. It never follows redirects. A
// failure after the request is built reports the Idempotency-Key it carried and the attempts.
func (c *Client) invoke(ctx context.Context, op *operation, in call) error {
	r, t, err := c.build(op, in)
	if err != nil {
		return err
	}
	run, err := newRetryRun(ctx, op, t)
	if err != nil {
		return err
	}
	for {
		answer, failure := t.attempt(ctx, r, run.begin())
		if failure == nil {
			failure = answer.into(op, t, in.out)
		}
		if failure == nil {
			if in.meta != nil {
				*in.meta = *answer
			}
			return nil
		}
		wait, again := run.waitAfter(failure)
		if !again {
			return run.report(failure, r.idempotency)
		}
		if stopped := run.sleep(ctx, wait); stopped != nil {
			return run.report(stopped, r.idempotency)
		}
		if run.expired() {
			return run.report(failure, r.idempotency)
		}
	}
}

// route picks the configured origin and credential transport of an operation.
func (c *Client) route(op *operation) (string, *transport) {
	base := map[string]string{"public": c.publicOrigin, "p5": c.p5Origin, "crm_ingest": c.ingestOrigin}[op.origin]
	switch {
	case op.credential == "api_key" && c.http != nil && c.http.key != "":
		return base, c.http
	case op.credential == "crm_ingest_key" && c.ingest != nil && c.ingest.key != "":
		return base, c.ingest
	case op.credential == "crm_publishable_key" && c.anonymous != nil && c.publishableKey != "":
		return base, c.anonymous
	}
	return "", nil
}

// build validates the arguments and assembles the request before anything is sent.
func (c *Client) build(op *operation, in call) (request, *transport, error) {
	base, t := c.route(op)
	key, err := idempotencyKeyOf(op, in.key)
	if base == "" || op.workspace && c.workspaceID == "" || err != nil {
		return request{}, nil, validation()
	}
	path := strings.Replace(op.path, "{workspace_id}", escapeSegment(c.workspaceID), 1)
	for _, p := range in.path {
		if !validSegment(p.value) {
			return request{}, nil, validation()
		}
		path = strings.Replace(path, "{"+p.name+"}", escapeSegment(p.value), 1)
	}
	if strings.ContainsAny(path, "{}") {
		return request{}, nil, validation()
	}
	query := in.query
	if op.credentialQuery != "" {
		if query == nil {
			query = &queryBuilder{}
		}
		query.add(op.credentialQuery, c.publishableKey)
	}
	r := request{url: base + path + query.encode(), method: op.method, idempotency: key,
		limit: op.maxResponse, header: http.Header{}}
	if r.limit == 0 {
		r.limit = defaultResponseLimit
	}
	for _, h := range in.header {
		if h.value != nil {
			if len(*h.value) > 1024 || !utf8.ValidString(*h.value) || controlPattern.MatchString(*h.value) {
				return request{}, nil, validation()
			}
			r.header.Set(h.name, *h.value)
		}
	}
	if op.multipart {
		r.body, r.contentType, err = multipartBody(in.parts)
	} else if op.binary {
		r.body, r.contentType, err = binaryBody(in.parts)
	} else if present(in.body) {
		r.body, err = canonicalJSON(in.body)
		r.contentType = contentTypeJSON
	}
	if err != nil || op.maxBody > 0 && int64(len(r.body)) > op.maxBody {
		return request{}, nil, validation()
	}
	return r, t, nil
}

func present(body any) bool {
	if body == nil {
		return false
	}
	value := reflect.ValueOf(body)
	return value.Kind() != reflect.Pointer || !value.IsNil()
}

// canonicalJSON encodes a request body without HTML escaping and refuses member names that
// repeat or collide case-insensitively.
func canonicalJSON(body any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(body) != nil {
		return nil, validation()
	}
	encoded := bytes.TrimSuffix(buffer.Bytes(), []byte("\n"))
	if checkJSON(encoded, jsonLimits{depth: 64, fold: true}) != "" {
		return nil, validation()
	}
	return encoded, nil
}

func multipartBody(parts []FilePart) ([]byte, string, error) {
	if len(parts) == 0 {
		return nil, "", validation()
	}
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	boundary := "msgmcp-" + hex.EncodeToString(random)
	var body bytes.Buffer
	for _, part := range parts {
		if !partNamePattern.MatchString(part.Name) || visible(strings.ReplaceAll(part.ContentType, " ", ""), 128) != nil ||
			bytes.Contains(part.Data, []byte(boundary)) {
			return nil, "", validation()
		}
		fmt.Fprintf(&body, "--%s\r\nContent-Disposition: form-data; name=%q\r\nContent-Type: %s\r\n\r\n", boundary, part.Name, part.ContentType)
		body.Write(part.Data)
		body.WriteString("\r\n")
	}
	body.WriteString("--" + boundary + "--\r\n")
	return body.Bytes(), "multipart/form-data; boundary=" + boundary, nil
}

// binaryBody sends the one part of a binary upload (an image) as the raw body with its own
// content type; its name is not sent.
func binaryBody(parts []FilePart) ([]byte, string, error) {
	if len(parts) != 1 || visible(strings.ReplaceAll(parts[0].ContentType, " ", ""), 128) != nil {
		return nil, "", validation()
	}
	return parts[0].Data, parts[0].ContentType, nil
}

// done and plain adapt (out, err) to a generated method's results.
func done[T any](out *T, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	return out, nil
}

func plain[T any](out *T, err error) (T, error) {
	if err != nil {
		var zero T
		return zero, err
	}
	return *out, nil
}
