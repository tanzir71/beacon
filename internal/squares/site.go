package squares

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

const SiteDomain = "beacon/square-site/v1"
const SitePrefix = "/_beacon/square-site/"
const SnapshotPrefix = "/_beacon/square-snapshot/"
const siteMarker = "beacon-square-site:"

// Access is an internal, context-owned capability. It never travels in JSON or
// headers; Acquire rechecks live policy/membership and joins the operation.
type Access interface {
	Context() context.Context
	Scope() string
	Allowed() bool
	Acquire(context.Context) (context.Context, func(), error)
}

type Site struct {
	Domain    string `json:"domain"`
	Scope     string `json:"scope"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Nonce     string `json:"nonce"`
	ExpiresAt int64  `json:"expires_at"`
}

type SharedSite struct {
	Site
	PostID string `json:"post_id"`
}

func ValidSlug(slug string) bool {
	if slug == "" || len(slug) > 512 || slug[0] == '-' || slug[len(slug)-1] == '-' {
		return false
	}
	for _, c := range slug {
		if c != '-' && (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}
func ValidNonce(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == 16 && hex.EncodeToString(decoded) == value
}
func (s Site) Valid() bool {
	return s.Domain == SiteDomain && ValidScope(s.Scope) && ValidSlug(s.Slug) && utf8.ValidString(s.Name) && utf8.RuneCountInString(s.Name) <= 120 && (s.Type == "static" || s.Type == "php" || s.Type == "command") && ValidNonce(s.Nonce) && s.ExpiresAt > 0
}
func (s Site) Path() string         { return SitePrefix + s.Scope + "/" + s.Nonce + "/" + s.Slug }
func (s Site) SnapshotPath() string { return SnapshotPrefix + s.Scope + "/" + s.Nonce + "/" + s.Slug }
func (s Site) Body() (string, error) {
	if !s.Valid() {
		return "", ErrPost
	}
	wire, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	body := siteMarker + string(wire)
	if !validBody(body) {
		return "", ErrPost
	}
	return body, nil
}
func parseSite(body, scope string, created int64) *Site {
	if !strings.HasPrefix(body, siteMarker) {
		return nil
	}
	var site Site
	wire := []byte(strings.TrimPrefix(body, siteMarker))
	if json.Unmarshal(wire, &site) != nil || !site.Valid() || site.Scope != scope || site.ExpiresAt <= created || site.ExpiresAt > created+int64(Lifetime/time.Second) {
		return nil
	}
	canonical, err := json.Marshal(site)
	if err != nil || !bytes.Equal(wire, canonical) {
		return nil
	}
	return &site
}

func ParseSitePath(path string) (scope, nonce, slug, remainder string, ok bool) {
	return parseSitePath(path, SitePrefix, false)
}
func ParseSnapshotPath(path string) (scope, nonce, slug, remainder string, ok bool) {
	return parseSitePath(path, SnapshotPrefix, true)
}
func parseSitePath(path, prefix string, allowRoot bool) (scope, nonce, slug, remainder string, ok bool) {
	if !strings.HasPrefix(path, prefix) {
		return
	}
	parts := strings.SplitN(strings.TrimPrefix(path, prefix), "/", 4)
	if allowRoot && len(parts) == 3 {
		parts = append(parts, "")
	}
	if len(parts) != 4 || !ValidScope(parts[0]) || !ValidNonce(parts[1]) || !ValidSlug(parts[2]) {
		return
	}
	return parts[0], parts[1], parts[2], parts[3], true
}
