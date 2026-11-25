package access

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPINLanguagePreservesAuthenticationAndSessionBytes(t *testing.T) {
	digest := sha256.Sum256([]byte("123456"))
	called := 0
	gate, err := New(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called++; w.WriteHeader(http.StatusNoContent) }), true, hex.EncodeToString(digest[:]))
	if err != nil {
		t.Fatal(err)
	}
	gate.now = func() time.Time { return time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC) }
	var cookieValue string
	for _, language := range []string{"en", "bn"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/notes/?lang="+language, nil)
		request.RemoteAddr = "192.0.2.1:1234"
		page := httptest.NewRecorder()
		gate.ServeHTTP(page, request)
		want := "Unlock Beacon"
		if language == "bn" {
			want = "Beacon unlock korun"
		}
		if page.Code != http.StatusUnauthorized || !strings.Contains(page.Body.String(), want) || called != 0 || len(page.Result().Cookies()) != 0 {
			t.Fatalf("PIN page language/authorization: %d %q", page.Code, page.Body.String())
		}
		for _, pin := range []string{"000000", "123456"} {
			form := url.Values{"pin": {pin}, "return_to": {"/notes/?raw=%25v&value={0}"}}
			post := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/_beacon/login?lang="+language, strings.NewReader(form.Encode()))
			post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			post.RemoteAddr = request.RemoteAddr
			response := httptest.NewRecorder()
			gate.ServeHTTP(response, post)
			if pin == "000000" {
				if response.Code != http.StatusUnauthorized || len(response.Result().Cookies()) != 0 || language == "bn" && !strings.Contains(response.Body.String(), "PIN meleni.") {
					t.Fatal("wrong PIN changed language/authorization")
				}
				continue
			}
			cookies := response.Result().Cookies()
			if response.Code != http.StatusSeeOther || response.Header().Get("Location") != form.Get("return_to") || len(cookies) != 1 {
				t.Fatal("correct PIN changed redirect/session")
			}
			cookie := cookies[0]
			if cookieValue != "" && cookie.Value != cookieValue || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != int(sessionLifetime.Seconds()) {
				t.Fatal("language changed session construction")
			}
			cookieValue = cookie.Value
		}
	}
}
