// Package access implements Beacon's optional non-loopback PIN gate.
package access

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/ui/resources"
)

const sessionCookie = "beacon_session"

const sessionLifetime = 30 * 24 * time.Hour

type settings struct {
	enabled bool
	pinHash [sha256.Size]byte
	key     [sha256.Size]byte
}

// Gate protects all non-loopback routes except the health endpoint.
type Gate struct {
	next http.Handler
	now  func() time.Time
	live atomic.Pointer[settings]
}

// New creates a gate and validates the configured PIN digest.
func New(next http.Handler, enabled bool, pinHash string) (*Gate, error) {
	gate := &Gate{next: next, now: time.Now}
	if err := gate.Update(enabled, pinHash); err != nil {
		return nil, err
	}
	return gate, nil
}

// Update atomically applies a hot-reloaded PIN policy. Existing sessions are
// invalidated when the digest changes and remain valid across process restarts.
func (gate *Gate) Update(enabled bool, pinHash string) error {
	current := &settings{enabled: enabled}
	if enabled {
		decoded, err := hex.DecodeString(strings.TrimSpace(pinHash))
		if err != nil || len(decoded) != sha256.Size {
			return i18n.Errorf("platform.errorPINHashMustBeA64CharacterSHA256HexDigest")
		}
		copy(current.pinHash[:], decoded)
		current.key = sha256.Sum256(append([]byte("beacon-session-v1:"), decoded...))
	}
	gate.live.Store(current)
	return nil
}

// ServeHTTP enforces the live policy.
func (gate *Gate) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	current := gate.live.Load()
	if current == nil || !current.enabled || request.URL.Path == "/_beacon/healthz" || request.URL.Path == "/_beacon/login" || isLoopback(request.RemoteAddr) {
		if current != nil && current.enabled && request.URL.Path == "/_beacon/login" && !isLoopback(request.RemoteAddr) {
			gate.serveLogin(response, request, current)
			return
		}
		gate.next.ServeHTTP(response, request)
		return
	}
	if gate.hasValidSession(request, current) {
		gate.next.ServeHTTP(response, request)
		return
	}
	gate.writeLogin(response, request, request.URL.RequestURI(), "", http.StatusUnauthorized)
}

func (gate *Gate) serveLogin(response http.ResponseWriter, request *http.Request, current *settings) {
	if request.Method == http.MethodGet || request.Method == http.MethodHead {
		gate.writeLogin(response, request, safeReturnTo(request.URL.Query().Get("return_to")), "", http.StatusOK)
		return
	}
	if request.Method != http.MethodPost {
		response.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(response, i18n.Text(i18n.Select(request), "service.httpMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 4<<10)
	if err := request.ParseForm(); err != nil {
		gate.writeLogin(response, request, "/", "access.enterPIN", http.StatusBadRequest)
		return
	}
	pin := request.PostForm.Get("pin")
	digest := sha256.Sum256([]byte(pin))
	if !sixDigits(pin) || subtle.ConstantTimeCompare(digest[:], current.pinHash[:]) != 1 {
		gate.writeLogin(response, request, safeReturnTo(request.PostForm.Get("return_to")), "access.wrongPIN", http.StatusUnauthorized)
		return
	}
	expires := gate.now().Add(sessionLifetime).UTC()
	payload := strconv.FormatInt(expires.Unix(), 10)
	signature := sign(current.key[:], payload)
	// #nosec G124 -- HttpOnly and SameSite are fixed; Secure follows whether the local listener is HTTPS so PIN lock also works on the documented LAN HTTP default.
	http.SetCookie(response, &http.Cookie{
		Name:     sessionCookie,
		Value:    payload + "." + signature,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(sessionLifetime.Seconds()),
		HttpOnly: true,
		Secure:   request.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	})
	// #nosec G710 -- safeReturnTo rejects absolute, authority-bearing, and protocol-relative values.
	http.Redirect(response, request, safeReturnTo(request.PostForm.Get("return_to")), http.StatusSeeOther)
}

func (gate *Gate) hasValidSession(request *http.Request, current *settings) bool {
	cookie, err := request.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	payload, signature, found := strings.Cut(cookie.Value, ".")
	if !found || subtle.ConstantTimeCompare([]byte(signature), []byte(sign(current.key[:], payload))) != 1 {
		return false
	}
	expires, err := strconv.ParseInt(payload, 10, 64)
	return err == nil && gate.now().Before(time.Unix(expires, 0))
}

func sign(key []byte, payload string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = io.WriteString(mac, payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func isLoopback(remoteAddress string) bool {
	host, _, err := net.SplitHostPort(remoteAddress)
	if err != nil {
		host = strings.Trim(remoteAddress, "[]")
	}
	address := net.ParseIP(host)
	return address != nil && address.IsLoopback()
}

func sixDigits(value string) bool {
	if len(value) != 6 {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func safeReturnTo(value string) string {
	if value == "" {
		return "/"
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") || strings.HasPrefix(value, "//") {
		return "/"
	}
	return value
}

var loginPage = template.Must(template.New("login").Parse(`<!doctype html><html lang="{{.Language}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Title}}</title><style>{{.Theme}}
*{box-sizing:border-box}body{min-height:100vh;margin:0;padding:24px 16px;display:grid;place-items:center;background:var(--bg-canvas);color:var(--text-primary)}main{width:min(100%,400px);min-width:0;padding:24px;border:1px solid var(--line-hairline);border-radius:var(--radius-panel);background:var(--bg-surface);overflow-wrap:anywhere}h1{margin-top:0;line-height:1.2}p{color:var(--text-secondary);line-height:1.5}.error{color:var(--signal-negative)}label{display:block;font-weight:700}input{width:100%;margin:8px 0 18px;padding:12px;border:1px solid var(--text-secondary);border-radius:var(--radius-control);background:var(--bg-sunken);color:var(--text-primary);font:22px ui-monospace,monospace;letter-spacing:.3em}button{width:100%;min-height:44px;padding:11px;border:0;border-radius:var(--radius-pill);color:var(--text-on-accent);background:var(--signal-accent);font:inherit;font-weight:700;cursor:pointer}input:focus-visible,button:focus-visible{outline:2px solid var(--text-accent);outline-offset:3px}
</style></head><body><main><h1>{{.Title}}</h1><p>{{.Intro}}</p>{{if .Message}}<p role="alert" class="error">{{.Message}}</p>{{end}}<form method="post" action="{{.Action}}"><input type="hidden" name="return_to" value="{{.ReturnTo}}"><label for="pin">{{.Label}}</label><input id="pin" name="pin" type="password" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" autofocus required><button type="submit">{{.Submit}}</button></form></main></body></html>`))

func (gate *Gate) writeLogin(response http.ResponseWriter, request *http.Request, returnTo, messageKey string, status int) {
	locale := i18n.Select(request)
	message := ""
	if messageKey != "" {
		message = i18n.Text(locale, messageKey)
	}
	var content bytes.Buffer
	if err := loginPage.Execute(&content, struct {
		Language, Title, Intro, Message, Action, ReturnTo, Label, Submit string
		Theme                                                            template.CSS
	}{i18n.Language(locale), i18n.Text(locale, "access.unlockTitle"), i18n.Text(locale, "access.unlockIntro"), message,
		"/_beacon/login?lang=" + locale, safeReturnTo(returnTo), i18n.Text(locale, "access.pinLabel"), i18n.Text(locale, "access.unlockAction"), resources.InlineThemeCSS()}); err != nil {
		http.Error(response, i18n.Text(locale, "access.unlockTitle"), http.StatusInternalServerError)
		return
	}
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	response.Header().Set("Content-Language", i18n.Language(locale))
	response.Header().Add("Vary", "Accept-Language")
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	response.Header().Set("Content-Length", strconv.Itoa(content.Len()))
	response.WriteHeader(status)
	if request.Method != http.MethodHead {
		_, _ = response.Write(content.Bytes())
	}
}
