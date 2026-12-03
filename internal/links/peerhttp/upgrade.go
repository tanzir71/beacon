package peerhttp

import (
	"crypto/sha1" // #nosec G505 -- RFC 6455 handshake, not a password or signature primitive.
	"encoding/base64"
	"net/http"
	"strings"
)

func hasToken(h http.Header, field, token string) bool {
	for _, value := range h.Values(field) {
		for _, item := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(item), token) {
				return true
			}
		}
	}
	return false
}

func WebSocketRequest(r *http.Request) bool {
	if r == nil || r.Method != http.MethodGet || r.ContentLength != 0 || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || !hasToken(r.Header, "Connection", "upgrade") || r.Header.Get("Sec-WebSocket-Version") != "13" {
		return false
	}
	key, err := base64.StdEncoding.DecodeString(r.Header.Get("Sec-WebSocket-Key"))
	return err == nil && len(key) == 16 && len(r.Header.Values("Sec-WebSocket-Key")) == 1
}

// StripRequest preserves only the WebSocket upgrade protocol, while stripping
// credentials and all Connection-named fields at every proxy boundary.
func StripRequest(h http.Header) {
	upgrade := strings.EqualFold(h.Get("Upgrade"), "websocket") && hasToken(h, "Connection", "upgrade")
	Strip(h)
	if upgrade {
		h.Set("Connection", "Upgrade")
		h.Set("Upgrade", "websocket")
	}
}

func ProtectResponse(r *http.Response) {
	upgrade := r.StatusCode == http.StatusSwitchingProtocols && strings.EqualFold(r.Header.Get("Upgrade"), "websocket") && hasToken(r.Header, "Connection", "upgrade")
	Protect(r.Header)
	if upgrade {
		r.Header.Set("Connection", "Upgrade")
		r.Header.Set("Upgrade", "websocket")
	}
}

func validWebSocketResponse(r *http.Response, request *http.Request) bool {
	if !WebSocketRequest(request) || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || !hasToken(r.Header, "Connection", "upgrade") {
		return false
	}
	digest := sha1.Sum([]byte(request.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")) // #nosec G401 -- required RFC 6455 challenge.
	return r.Header.Get("Sec-WebSocket-Accept") == base64.StdEncoding.EncodeToString(digest[:])
}
