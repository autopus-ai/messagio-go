package messagio

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strconv"
	"time"
)

// MaxIdentityTokenTTL is the longest identity-token lifetime the server accepts.
const MaxIdentityTokenTTL = 7 * 24 * time.Hour

var (
	identitySecret = regexp.MustCompile(`^msk_id_[A-Za-z0-9_-]{43}$`)
	identityKid    = regexp.MustCompile(`^ik_[0-9a-f]{16}$`)
)

// SignIdentityToken signs a token issued now. See SignIdentityTokenAt.
func SignIdentityToken(externalID, workspaceID string, ttl time.Duration, secret, kid string) (string, error) {
	return SignIdentityTokenAt(externalID, workspaceID, ttl, time.Now(), secret, kid)
}

// SignIdentityTokenAt signs the identity token a browser or app presents with a publishable
// ingest key to attach a user id. The customer's backend holds the workspace identity secret
// (msk_id_...); the device holds only the token. The token is a compact HS256 JWS whose header
// is exactly {"alg","kid"} and whose claims are exactly {"wid","sub","iat","exp"}, in that order,
// so every SDK emits byte-identical tokens. issuedAt is truncated to whole seconds; ttl is whole
// seconds from one second to seven days. The secret never appears in an error.
func SignIdentityTokenAt(externalID, workspaceID string, ttl time.Duration, issuedAt time.Time, secret, kid string) (string, error) {
	if !identitySecret.MatchString(secret) || !identityKid.MatchString(kid) || !validUserID(externalID) ||
		!visiblePattern.MatchString(workspaceID) || ttl%time.Second != 0 || ttl < time.Second ||
		ttl > MaxIdentityTokenTTL || issuedAt.Unix() < 0 {
		return "", validation()
	}
	iat := issuedAt.Unix()
	header := `{"alg":"HS256","kid":` + jsString(kid) + `}`
	claims := `{"wid":` + jsString(workspaceID) + `,"sub":` + jsString(externalID) + `,"iat":` +
		strconv.FormatInt(iat, 10) + `,"exp":` + strconv.FormatInt(iat+int64(ttl/time.Second), 10) + `}`
	encoding := base64.RawURLEncoding
	signing := encoding.EncodeToString([]byte(header)) + "." + encoding.EncodeToString([]byte(claims))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signing))
	return signing + "." + encoding.EncodeToString(mac.Sum(nil)), nil
}
