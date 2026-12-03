package squares

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

const CopyDomain = "beacon/square-copy/v1"
const CopyPrefix = "/_beacon/square-copy/"
const CopyFindPrefix = "/_beacon/square-copy-find/"
const copyMarker = "beacon-square-copy:"

// A keeper signs its public offer. The referenced immutable manifest still
// needs independent verification under Signer after a deliberate download.
type Copy struct {
	Domain    string `json:"domain"`
	Scope     string `json:"scope"`
	ID        string `json:"id"`
	Signer    string `json:"signer"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	AsOf      int64  `json:"as_of"`
	Bytes     int64  `json:"bytes"`
	Nonce     string `json:"nonce"`
	ExpiresAt int64  `json:"expires_at"`
}
type SharedCopy struct {
	Copy
	PostID string `json:"post_id"`
}

func (c Copy) Valid() bool {
	return c.Domain == CopyDomain && ValidScope(c.Scope) && ValidID(c.ID) && ValidPublic(c.Signer) && ValidSlug(c.Slug) && utf8.ValidString(c.Name) && utf8.RuneCountInString(c.Name) <= 120 && c.AsOf > 0 && c.AsOf <= c.ExpiresAt && c.Bytes >= 0 && ValidNonce(c.Nonce) && c.ExpiresAt > 0
}
func (c Copy) Path() string { return CopyPrefix + c.Scope + "/" + c.Nonce + "/" + c.ID }
func (c Copy) Body() (string, error) {
	if !c.Valid() {
		return "", ErrPost
	}
	wire, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	body := copyMarker + string(wire)
	if !validBody(body) {
		return "", ErrPost
	}
	return body, nil
}
func parseCopy(body, scope string, created int64) *Copy {
	if !strings.HasPrefix(body, copyMarker) {
		return nil
	}
	wire := []byte(strings.TrimPrefix(body, copyMarker))
	var c Copy
	if json.Unmarshal(wire, &c) != nil || !c.Valid() || c.Scope != scope || c.ExpiresAt <= created || c.ExpiresAt > created+int64(Lifetime/time.Second) {
		return nil
	}
	canonical, err := json.Marshal(c)
	if err != nil || !bytes.Equal(wire, canonical) {
		return nil
	}
	return &c
}
func ParseCopyPath(path string) (scope, nonce, id, remainder string, ok bool) {
	if !strings.HasPrefix(path, CopyPrefix) {
		return
	}
	parts := strings.SplitN(strings.TrimPrefix(path, CopyPrefix), "/", 4)
	if len(parts) < 3 || !ValidScope(parts[0]) || !ValidNonce(parts[1]) || !ValidID(parts[2]) {
		return
	}
	if len(parts) == 4 {
		remainder = parts[3]
	}
	return parts[0], parts[1], parts[2], remainder, true
}
func CopyFindPath(scope, signer, slug string) string {
	return CopyFindPrefix + scope + "/" + signer + "/" + slug
}
func ParseCopyFindPath(path string) (scope, signer, slug string, ok bool) {
	if !strings.HasPrefix(path, CopyFindPrefix) {
		return
	}
	parts := strings.Split(strings.TrimPrefix(path, CopyFindPrefix), "/")
	if len(parts) != 3 || !ValidScope(parts[0]) || !ValidPublic(parts[1]) || !ValidSlug(parts[2]) {
		return
	}
	return parts[0], parts[1], parts[2], true
}
