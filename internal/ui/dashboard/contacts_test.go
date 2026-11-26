package dashboard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func TestContactMutationsRequireCSRFAndExplicitHumanConfirmation(t *testing.T) {
	calls := 0
	h, err := NewWithOptions(nil, Options{Contacts: ContactActions{
		List: func(context.Context) ([]Contact, error) {
			return []Contact{{PublicKey: "literal-key", Name: "<name>", Verified: false}}, nil
		},
		Invite: func(context.Context) (invite.Invitation, error) {
			return invite.Invitation{Text: "literal-invite"}, nil
		},
		Accept:  func(context.Context, string, string) error { calls++; return nil },
		Confirm: func(context.Context, string, string) error { calls++; return nil },
	}})
	if err != nil {
		t.Fatal(err)
	}
	d := h.(*handler)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		r := httptest.NewRequestWithContext(t.Context(), method, "http://beacon.test/_beacon/api/contacts", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || method == http.MethodHead && w.Body.Len() != 0 {
			t.Fatal("read boundary", w.Code, w.Body.String())
		}
	}
	for _, tc := range []struct {
		path, body, origin string
		token              bool
		status             int
	}{
		{"accept", `{"invite":"text"}`, "", false, 403},
		{"accept", `{"invite":"text"}`, "http://outside.test", true, 403},
		{"accept", `{"invite":"text","extra":true}`, "http://beacon.test", true, 400},
		{"accept", `{"invite":"` + strings.Repeat("a", 41<<10) + `"}`, "http://beacon.test", true, 413},
		{"verify", `{"public_key":"key","safety_number":"number","confirmed":false}`, "http://beacon.test", true, 400},
		{"verify", `{"public_key":"key","safety_number":"number","confirmed":true}`, "http://beacon.test", true, 204},
		{"accept", `{"invite":"text","petname":"local"}`, "http://beacon.test", true, 204},
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/contacts/"+tc.path, strings.NewReader(tc.body))
		if tc.token {
			r.Header.Set("X-Beacon-CSRF", d.csrfToken)
		}
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
	if calls != 2 {
		t.Fatalf("rejected request reached owner: %d", calls)
	}
}

func TestContactStoreFailuresAreUnavailableRatherThanInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{{errors.New("store stopped"), 503}, {addressbook.ErrFull, 409}, {addressbook.ErrSafetyNumber, 400}} {
		h, err := NewWithOptions(nil, Options{Contacts: ContactActions{Confirm: func(context.Context, string, string) error { return tc.err }}})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/contacts/verify", strings.NewReader(`{"confirmed":true}`))
		authorizeTestMutation(r, h.(*handler).csrfToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("error %v returned %d, want %d", tc.err, w.Code, tc.status)
		}
	}
}

func TestInviteFormatDispatchIsExplicitAndReadOnly(t *testing.T) {
	qrCalls, smsCalls := 0, 0
	h, err := NewWithOptions(nil, Options{Contacts: ContactActions{
		Invite: func(context.Context) (invite.Invitation, error) {
			qrCalls++
			return invite.Invitation{Format: "qr", Text: "qr"}, nil
		},
		SMSInvite: func(context.Context) (invite.Invitation, error) {
			smsCalls++
			return invite.Invitation{Format: "sms", Text: "sms", Characters: 3}, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		format string
		status int
	}{{"", 200}, {"qr", 200}, {"sms", 200}, {"SMS", 400}, {"unknown", 400}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/contacts/invite?format="+tc.format, nil))
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("format dispatch", tc.format, w.Code)
		}
	}
	if qrCalls != 2 || smsCalls != 1 {
		t.Fatal("invalid format reached owner", qrCalls, smsCalls)
	}
}
