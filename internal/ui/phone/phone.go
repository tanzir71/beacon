// Package phone serves the LAN-only hosted phone interface. It owns no key,
// database, listener or worker, and runs under the existing UI request scope.
package phone

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/shelf"
	"github.com/tanzir71/beacon/internal/ui/resources"
)

const Prefix = "/_beacon/phone/"
const CookieName = "beacon_phone"

var ErrLAN = i18n.Errorf("phone.errorLAN")

//go:embed page.html app.js style.css
var assets embed.FS

type Store interface {
	IssuePhoneInvite(context.Context) (events.PhoneInvitation, error)
	JoinPhone(context.Context, string, string) (events.PhoneSession, error)
	PhoneSession(context.Context, string) (events.PhoneSession, error)
	RevokePhoneSession(context.Context, string, string) error
	PhoneSend(context.Context, string, string, string, string) (events.Message, error)
	PhoneMessages(context.Context, string, string) ([]events.Message, error)
	PhonePeers(context.Context, string) ([]events.PhonePeer, error)
	HostedRoute(context.Context, string) (events.HostedRoute, error)
}

type Options struct {
	Store    Store
	Scope    LANScope
	HostName func() string
	Language func() string
	// Public, fresh authenticated connections only; never saved private names.
	RemotePeers   func(context.Context) ([]events.PhonePeer, error)
	Installers    func() shelf.Summary
	InstallerHTTP http.Handler
}

type Handler struct {
	options  Options
	page     *template.Template
	requests chan struct{}
	fileIO   chan struct{}
}

func New(options Options) *Handler {
	functions := template.FuncMap{"shelfOS": func(value string) string {
		return map[string]string{"windows": "Windows", "linux": "Linux", "darwin": "macOS"}[value]
	}}
	return &Handler{options: options, page: template.Must(template.New("phone").Funcs(functions).ParseFS(assets, "page.html")), requests: make(chan struct{}, 16), fileIO: make(chan struct{}, 1)}
}

// IsRequest is deliberately exact: unrelated paths cannot bypass the PIN gate.
func IsRequest(path string) bool {
	return path == strings.TrimSuffix(Prefix, "/") || strings.HasPrefix(path, Prefix)
}

// GuestDashboardMutation can only add a denial, never grant a capability. A
// phone cookie must not turn a forbidden operator mutation into a PIN prompt.
func GuestDashboardMutation(request *http.Request) bool {
	if request.Method == http.MethodGet || request.Method == http.MethodHead || !strings.HasPrefix(request.URL.Path, "/_beacon/api/") {
		return false
	}
	_, err := request.Cookie(CookieName)
	return err == nil
}

func (h *Handler) Invitation(ctx context.Context) (invite.Invitation, error) {
	if h.options.Store == nil {
		return invite.Invitation{}, events.ErrUnavailable
	}
	origin, err := h.options.Scope.Origin()
	if err != nil {
		return invite.Invitation{}, err
	}
	ticket, err := h.options.Store.IssuePhoneInvite(ctx)
	if err != nil {
		return invite.Invitation{}, err
	}
	text := origin + Prefix + "#join=" + url.QueryEscape(ticket.Token)
	png, err := qrcode.Encode(text, qrcode.Medium, 640)
	if err != nil {
		return invite.Invitation{}, err
	}
	return invite.Invitation{Format: "phone", Text: text, ExpiresAt: ticket.ExpiresAt, PNG: png}, nil
}

func (h *Handler) locale(request *http.Request) string {
	if request.URL.Query().Get("lang") != "" || request.Header.Get("Accept-Language") != "" {
		return i18n.Select(request)
	}
	if h.options.Language != nil {
		if locale := i18n.Normalize(h.options.Language()); locale != "" {
			return locale
		}
	}
	return "en"
}

func (h *Handler) fail(response http.ResponseWriter, request *http.Request, err error, status int) {
	http.Error(response, i18n.ErrorText(h.locale(request), err), status)
}

func (h *Handler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	select {
	case h.requests <- struct{}{}:
		defer func() { <-h.requests }()
	default:
		h.fail(response, request, events.ErrBusy, http.StatusServiceUnavailable)
		return
	}
	if strings.HasPrefix(request.URL.Path, Prefix+"installers/") {
		// Installer downloads retain the LAN/Host boundary and UI request owner.
		// They use their own bounded, cancellable streaming/range owner rather
		// than the five-second phone API body deadline below.
		if !h.options.Scope.Allows(request) {
			h.fail(response, request, ErrLAN, http.StatusForbidden)
			return
		}
		if h.options.InstallerHTTP == nil {
			http.NotFound(response, request)
			return
		}
		h.options.InstallerHTTP.ServeHTTP(response, request)
		return
	}
	// A slow unauthenticated body must not hold the UI's joined request scope.
	// Native server deadlines also let UI cancellation interrupt that read.
	operationTime := 5 * time.Second
	if h.fileIOAllowed(request) {
		operationTime = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(request.Context(), operationTime)
	defer cancel()
	request = request.WithContext(ctx)
	controller := http.NewResponseController(response)
	deadline, _ := ctx.Deadline()
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
	finished := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(finished)
		defer func() { _ = recover() }()
		if controller.SetReadDeadline(time.Now()) != nil && request.Body != nil {
			_ = request.Body.Close()
		}
		_ = controller.SetWriteDeadline(time.Now())
	})
	defer func() {
		if !stop() {
			<-finished
		}
		if ctx.Err() == nil {
			// Leave a body request's deadline in place for net/http's final
			// unread-body drain. Its next request installs its own deadline.
			if request.Body == nil || request.Body == http.NoBody || request.ContentLength == 0 {
				_ = controller.SetReadDeadline(time.Time{})
			}
			_ = controller.SetWriteDeadline(time.Time{})
		}
	}()
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.Header().Set("Referrer-Policy", "no-referrer")
	response.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	response.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
	if !h.options.Scope.Allows(request) {
		h.fail(response, request, ErrLAN, http.StatusForbidden)
		return
	}
	path := request.URL.Path
	if path == strings.TrimSuffix(Prefix, "/") {
		http.Redirect(response, request, Prefix, http.StatusTemporaryRedirect)
		return
	}
	if path == Prefix {
		if !readMethod(response, request) {
			return
		}
		h.servePage(response, request)
		return
	}
	if path == Prefix+"app.js" || path == Prefix+"style.css" || path == Prefix+"beam.svg" || strings.HasPrefix(path, Prefix+"fonts/") {
		if !readMethod(response, request) {
			return
		}
		h.asset(response, request, strings.TrimPrefix(path, Prefix))
		return
	}
	if path != Prefix+"api/join" && path != Prefix+"api/session" && path != Prefix+"api/logout" && path != Prefix+"api/messages" && path != Prefix+"api/people" && !fileEndpoint(path) {
		http.NotFound(response, request)
		return
	}
	if h.options.Store == nil {
		h.fail(response, request, events.ErrUnavailable, http.StatusServiceUnavailable)
		return
	}
	if fileEndpoint(path) {
		h.serveAttachments(response, request)
		return
	}
	if path == Prefix+"api/messages" || path == Prefix+"api/people" {
		h.serveMessages(response, request)
		return
	}
	if path == Prefix+"api/session" {
		if !readMethod(response, request) {
			return
		}
		session, err := h.session(request)
		if err != nil {
			h.sessionError(response, request, err)
			return
		}
		h.sessionJSON(response, request, session, http.StatusOK)
		return
	}
	if request.Method != http.MethodPost {
		response.Header().Set("Allow", "POST")
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !sameOrigin(request) {
		h.fail(response, request, events.ErrPhoneSession, http.StatusForbidden)
		return
	}
	if path == Prefix+"api/join" {
		var payload struct {
			Token string `json:"token"`
			Name  string `json:"name"`
		}
		if !h.mutation(response, request, &payload, []string{"token", "name"}) {
			return
		}
		session, err := h.options.Store.JoinPhone(request.Context(), payload.Token, payload.Name)
		if err != nil {
			h.sessionError(response, request, err)
			return
		}
		// #nosec G124 -- HTTP-only/Strict are fixed; Secure follows the actual
		// listener because the documented plain-HTTP LAN origin must work.
		http.SetCookie(response, &http.Cookie{Name: CookieName, Value: session.Credential, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: request.TLS != nil, Expires: time.Unix(session.ExpiresAt, 0), MaxAge: int(time.Until(time.Unix(session.ExpiresAt, 0)) / time.Second)})
		h.sessionJSON(response, request, session, http.StatusCreated)
		return
	}
	var payload struct{}
	if !h.mutation(response, request, &payload, nil) {
		return
	}
	credential, err := phoneCookie(request)
	if err != nil {
		h.sessionError(response, request, err)
		return
	}
	if _, err := h.options.Store.PhoneSession(request.Context(), credential); err != nil {
		h.sessionError(response, request, err)
		return
	}
	if err := h.options.Store.RevokePhoneSession(request.Context(), credential, request.Header.Get("X-Beacon-Phone-CSRF")); err != nil {
		if errors.Is(err, events.ErrPhoneSession) {
			h.fail(response, request, err, http.StatusForbidden)
			return
		}
		h.sessionError(response, request, err)
		return
	}
	http.SetCookie(response, &http.Cookie{Name: CookieName, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: request.TLS != nil})
	response.WriteHeader(http.StatusNoContent)
}

func phoneCookie(request *http.Request) (string, error) {
	var credential string
	count := 0
	for _, cookie := range request.Cookies() {
		if cookie.Name == CookieName {
			credential = cookie.Value
			count++
		}
	}
	if count != 1 || len(credential) != 43 {
		return "", events.ErrPhoneSession
	}
	return credential, nil
}

func (h *Handler) session(request *http.Request) (events.PhoneSession, error) {
	credential, err := phoneCookie(request)
	if err != nil {
		return events.PhoneSession{}, err
	}
	return h.options.Store.PhoneSession(request.Context(), credential)
}

func (h *Handler) sessionError(response http.ResponseWriter, request *http.Request, err error) {
	status := http.StatusServiceUnavailable
	if errors.Is(err, events.ErrPhoneSession) {
		status = http.StatusUnauthorized
	}
	if errors.Is(err, events.ErrPhoneInvite) || errors.Is(err, events.ErrPhoneName) || errors.Is(err, events.ErrPhoneMessage) {
		status = http.StatusBadRequest
	}
	if errors.Is(err, events.ErrPhoneFull) {
		status = http.StatusConflict
	}
	h.fail(response, request, err, status)
}

func sameOrigin(request *http.Request) bool {
	scheme := "http"
	if request.TLS != nil {
		scheme = "https"
	}
	return request.Header.Get("Origin") == scheme+"://"+request.Host
}

func readMethod(response http.ResponseWriter, request *http.Request) bool {
	if request.Method == http.MethodGet || request.Method == http.MethodHead {
		return true
	}
	response.Header().Set("Allow", "GET, HEAD")
	response.WriteHeader(http.StatusMethodNotAllowed)
	return false
}

func (h *Handler) json(response http.ResponseWriter, request *http.Request, value any, status int) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	if request.Method != http.MethodHead {
		_ = json.NewEncoder(response).Encode(value)
	}
}

func (h *Handler) sessionJSON(response http.ResponseWriter, request *http.Request, session events.PhoneSession, status int) {
	h.json(response, request, struct {
		events.PhoneSession
		ObservedAt int64 `json:"observed_at"`
	}{session, time.Now().Unix()}, status)
}

func (h *Handler) mutation(response http.ResponseWriter, request *http.Request, out any, fields []string, maximum ...int64) bool {
	media, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		h.fail(response, request, events.ErrPhoneSession, http.StatusUnsupportedMediaType)
		return false
	}
	limit := int64(4 << 10)
	if len(maximum) == 1 {
		limit = maximum[0]
	}
	data, err := io.ReadAll(http.MaxBytesReader(response, request.Body, limit))
	if err != nil {
		status := http.StatusBadRequest
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			status = http.StatusRequestEntityTooLarge
		}
		if request.Context().Err() != nil {
			status = http.StatusRequestTimeout
		}
		h.fail(response, request, events.ErrPhoneSession, status)
		return false
	}
	if !utf8.Valid(data) {
		h.fail(response, request, events.ErrPhoneSession, http.StatusBadRequest)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	first, err := decoder.Token()
	valid := err == nil && first == json.Delim('{')
	seen := map[string]bool{}
	allowed := map[string]bool{}
	for _, field := range fields {
		allowed[field] = true
	}
	for valid && decoder.More() {
		token, err := decoder.Token()
		field, ok := token.(string)
		if err != nil || !ok || !allowed[field] || seen[field] {
			valid = false
			break
		}
		seen[field] = true
		if decoder.Decode(new(json.RawMessage)) != nil {
			valid = false
		}
	}
	last, err := decoder.Token()
	if !valid || err != nil || last != json.Delim('}') {
		h.fail(response, request, events.ErrPhoneSession, http.StatusBadRequest)
		return false
	}
	if _, err := decoder.Token(); err != io.EOF || json.Unmarshal(data, out) != nil {
		h.fail(response, request, events.ErrPhoneSession, http.StatusBadRequest)
		return false
	}
	return true
}

func (h *Handler) servePage(response http.ResponseWriter, request *http.Request) {
	locale := h.locale(request)
	copy := map[string]string{}
	for _, key := range []string{"title", "intro", "disclosure", "name", "nameHelp", "start", "working", "joined", "unavailable", "leave", "errorInvite", "errorSession", "errorMessage", "key", "javascript", "reachable", "computerHelp", "computer", "noPath", "messages", "profile", "navigation", "back", "empty", "write", "send", "queued", "delivered", "failed", "inMailbox"} {
		copy[key] = i18n.Text(locale, "phone."+key)
	}
	for _, key := range []string{"computer", "beacon", "internet", "bundle"} {
		copy["path-"+key] = i18n.Text(locale, "delivery."+key)
	}
	for _, key := range []string{"attachFiles", "attachmentHelp", "fileBytes", "fileRemove", "getFile", "fileSave", "fileUploading", "fileUploadCount", "fileStopUpload", "fileUploadStopped", "fileStorage", "fileUsage", "fileReceiving", "fileProgress", "fileStopReceive", "fileCancelling", "fileReady", "fileStopped", "fileUnavailable", "fileInvalid", "fileClearHelp", "fileClear", "fileCleared"} {
		copy[key] = i18n.Text(locale, key)
	}
	for _, key := range []string{"title", "help", "signer", "manifest"} {
		copy["shelf-"+key] = i18n.Text(locale, "shelf."+key)
	}
	words, err := json.Marshal(copy)
	if err != nil {
		h.fail(response, request, events.ErrUnavailable, http.StatusServiceUnavailable)
		return
	}
	name := "Beacon"
	if h.options.HostName != nil {
		name = h.options.HostName()
	}
	data := struct {
		Locale, Host, Words string
		Copy                map[string]string
		Shelf               shelf.Summary
	}{Locale: locale, Host: name, Words: string(words), Copy: copy, Shelf: shelf.Summary{Files: []shelf.File{}}}
	if h.options.Installers != nil {
		data.Shelf = h.options.Installers()
	}
	var page bytes.Buffer
	if err := h.page.ExecuteTemplate(&page, "page.html", data); err != nil {
		h.fail(response, request, events.ErrUnavailable, http.StatusServiceUnavailable)
		return
	}
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	if request.Method != http.MethodHead {
		_, _ = response.Write(page.Bytes())
	}
}

func (h *Handler) asset(response http.ResponseWriter, request *http.Request, name string) {
	var data []byte
	var err error
	switch {
	case name == "app.js":
		data, err = assets.ReadFile(name)
		response.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case name == "style.css":
		data, err = resources.Read("theme.css")
		if err == nil {
			data = bytes.ReplaceAll(data, []byte("/_beacon/anek-latin.woff2"), []byte(Prefix+"fonts/anek-latin.woff2"))
			data = bytes.ReplaceAll(data, []byte("/_beacon/jetbrains-mono.woff2"), []byte(Prefix+"fonts/jetbrains-mono.woff2"))
			var styles []byte
			styles, err = assets.ReadFile(name)
			data = append(data, styles...)
		}
		response.Header().Set("Content-Type", "text/css; charset=utf-8")
	case name == "beam.svg":
		data, err = resources.Read(name)
		response.Header().Set("Content-Type", "image/svg+xml")
	case strings.HasPrefix(name, "fonts/") && !strings.Contains(strings.TrimPrefix(name, "fonts/"), "/"):
		data, err = resources.Read(name)
		response.Header().Set("Content-Type", "font/woff2")
	default:
		http.NotFound(response, request)
		return
	}
	if err != nil {
		http.NotFound(response, request)
		return
	}
	if request.Method != http.MethodHead {
		_, _ = response.Write(data)
	}
}
