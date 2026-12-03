package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
	"github.com/tanzir71/beacon/internal/ui/phone"
)

func startPhoneApplication(t *testing.T) pathApplication {
	t.Helper()
	return startPathApplicationConfigured(t, t.TempDir(), func(c *config.Config) {
		c.Security.PINEnabled = true
		hash := sha256.Sum256([]byte("123456"))
		c.Security.PINHash = hex.EncodeToString(hash[:])
	})
}

func phoneInvitation(t *testing.T, app pathApplication) invite.Invitation {
	t.Helper()
	var out, diagnostic bytes.Buffer
	if code := areaCommand("people", []string{"phone-invite", "--state", app.State}, &out, &diagnostic); code != 0 {
		t.Fatal("phone invitation", code, diagnostic.String())
	}
	var result invite.Invitation
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Format != "phone" || len(result.PNG) == 0 || result.ExpiresAt > time.Now().Add(events.PhoneJoinLifetime).Unix() || result.ExpiresAt < time.Now().Add(events.PhoneJoinLifetime-time.Second).Unix() {
		t.Fatal("phone invitation shape/deadline")
	}
	return result
}

func phoneClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Transport: &http.Transport{Proxy: nil}, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func phoneRequest(t *testing.T, client *http.Client, method, address string, body any, csrf string) (int, []byte, []*http.Cookie) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		wire, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		payload = bytes.NewReader(wire)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, address, payload)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", req.URL.Scheme+"://"+req.URL.Host)
	}
	if csrf != "" {
		req.Header.Set("X-Beacon-Phone-CSRF", csrf)
	}
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	wire, err := io.ReadAll(io.LimitReader(response.Body, 128<<10))
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, wire, response.Cookies()
}

func TestPhoneJoinApplicationSmoke(t *testing.T) {
	app := startPhoneApplication(t)
	invitation := phoneInvitation(t, app)
	address, err := url.Parse(invitation.Text)
	if err != nil {
		t.Fatal(err)
	}
	fragment, err := url.ParseQuery(address.Fragment)
	if err != nil || len(fragment.Get("join")) != 43 || address.RawQuery != "" || address.Path != phone.Prefix {
		t.Fatal("QR token location")
	}
	token := fragment.Get("join")
	address.Fragment = ""
	base := address.Scheme + "://" + address.Host
	client := phoneClient()
	defer client.CloseIdleConnections()
	if code, wire, _ := phoneRequest(t, client, "GET", address.String(), nil, ""); code != 200 || !strings.Contains(string(wire), "can read your messages") {
		t.Fatal("disclosure/PIN-independent join", code, string(wire))
	}
	if code, _, _ := phoneRequest(t, client, "POST", base+phone.Prefix+"api/join", map[string]string{"token": token, "name": "Wrong acting identity", "from": "another-identity"}, ""); code != 400 {
		t.Fatal("caller supplied an acting identity", code)
	}
	body, _ := json.Marshal(map[string]string{"token": token, "name": "Wrong origin"})
	foreign, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+phone.Prefix+"api/join", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	foreign.Header.Set("Origin", "http://outside.example")
	foreign.Header.Set("Content-Type", "application/json")
	refused, err := client.Do(foreign)
	if err != nil {
		t.Fatal(err)
	}
	_ = refused.Body.Close()
	if refused.StatusCode != http.StatusForbidden {
		t.Fatal("cross-origin join accepted", refused.StatusCode)
	}
	code, wire, cookies := phoneRequest(t, client, "POST", base+phone.Prefix+"api/join", map[string]string{"token": token, "name": "Phone HTTP smoke"}, "")
	if code != http.StatusCreated {
		t.Fatal("join", code, string(wire))
	}
	var session events.PhoneSession
	if err := json.Unmarshal(wire, &session); err != nil {
		t.Fatal(err)
	}
	if session.Guest.Name != "Phone HTTP smoke" || len(session.Guest.PublicKey) != 64 || session.Credential != "" {
		t.Fatal("phone's public projection")
	}
	validCookie := false
	for _, cookie := range cookies {
		if cookie.Name == phone.CookieName {
			validCookie = len(cookie.Value) == 43 && cookie.HttpOnly && cookie.Path == "/" && cookie.SameSite == http.SameSiteStrictMode && !cookie.Secure && cookie.MaxAge > 0
			if bytes.Contains(wire, []byte(cookie.Value)) {
				t.Fatal("session credential reached browser JSON")
			}
		}
		if cookie.Name == "beacon_session" {
			t.Fatal("QR granted PIN authority")
		}
	}
	if !validCookie {
		t.Fatal("guest cookie contract")
	}
	api, err := newLocalAPI(app.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	var people dashboard.PeopleSnapshot
	if err := api.get(t.Context(), "/_beacon/api/people", &people); err != nil || people.Identity.PublicKey == session.Guest.PublicKey {
		t.Fatal("guest used desktop identity", err)
	}
	if code, wire, _ := phoneRequest(t, client, "GET", base+phone.Prefix+"api/people", nil, ""); code != 200 || !bytes.Contains(wire, []byte(people.Identity.PublicKey)) {
		t.Fatal("phone reachables", code, string(wire))
	}
	messageBody := "Phone HTTP smoke " + strings.Repeat("\"", events.MaxBodyBytes-len("Phone HTTP smoke "))
	send := map[string]string{"recipient": people.Identity.PublicKey, "body": messageBody}
	if code, _, _ := phoneRequest(t, client, "POST", base+phone.Prefix+"api/messages", send, strings.Repeat("x", 43)); code != 403 {
		t.Fatal("message without own CSRF", code)
	}
	forged := map[string]string{"recipient": people.Identity.PublicKey, "body": "forged", "from": people.Identity.PublicKey}
	if code, _, _ := phoneRequest(t, client, "POST", base+phone.Prefix+"api/messages", forged, session.CSRFToken); code != 400 {
		t.Fatal("caller chose message author", code)
	}
	code, wire, _ = phoneRequest(t, client, "POST", base+phone.Prefix+"api/messages", send, session.CSRFToken)
	var message events.Message
	if code != 201 || json.Unmarshal(wire, &message) != nil || message.From != session.Guest.PublicKey || message.Body != messageBody {
		t.Fatal("phone send", code, string(wire))
	}
	confirmed := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		var inbox struct {
			Messages []events.Message `json:"messages"`
		}
		if err := api.get(t.Context(), "/_beacon/api/messages?peer="+session.Guest.PublicKey, &inbox); err != nil {
			t.Fatal(err)
		}
		if len(inbox.Messages) == 1 && inbox.Messages[0].ID == message.ID && inbox.Messages[0].From == session.Guest.PublicKey {
			confirmed = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !confirmed {
		t.Fatal("host did not see phone-authored message")
	}
	if code, wire, _ := phoneRequest(t, client, "GET", base+phone.Prefix+"api/messages?peer="+people.Identity.PublicKey+"&owner="+people.Identity.PublicKey, nil, ""); code != 200 || !bytes.Contains(wire, []byte(message.ID)) {
		t.Fatal("phone own messages", code, string(wire))
	}
	if code, _, _ := phoneRequest(t, client, "POST", base+phone.Prefix+"api/join", map[string]string{"token": token, "name": "Replay"}, ""); code != 400 {
		t.Fatal("single-use QR replay", code)
	}
	if code, wire, _ := phoneRequest(t, client, "GET", base+phone.Prefix+"api/session?guest="+people.Identity.PublicKey, nil, ""); code != 200 || !bytes.Contains(wire, []byte(session.Guest.PublicKey)) {
		t.Fatal("caller selected another acting identity", code)
	}
	if code, _, _ := phoneRequest(t, client, "POST", base+"/_beacon/api/rescan", struct{}{}, session.CSRFToken); code != 403 {
		t.Fatal("guest dashboard mutation bypass/PIN prompt", code)
	}
	if code, _, _ := phoneRequest(t, client, "GET", base+"/", nil, ""); code != 401 {
		t.Fatal("guest session unlocked PIN-protected routes", code)
	}
	if code, _, _ := phoneRequest(t, client, "POST", base+phone.Prefix+"api/logout", struct{}{}, strings.Repeat("x", 43)); code != 403 {
		t.Fatal("missing session CSRF accepted", code)
	}
	if code, _, _ := phoneRequest(t, client, "GET", base+phone.Prefix+"api/session", nil, ""); code != 200 {
		t.Fatal("failed mutation revoked session", code)
	}
	if code, wire, _ := phoneRequest(t, client, "POST", base+phone.Prefix+"api/logout", struct{}{}, session.CSRFToken); code != 204 {
		t.Fatal("logout", code, string(wire))
	}
	if code, _, _ := phoneRequest(t, client, "GET", base+phone.Prefix+"api/session", nil, ""); code != 401 {
		t.Fatal("logged-out cookie retained access", code)
	}
}
