package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/invite"
)

func TestSpokenMutationSmoke(t *testing.T) {
	calls := 0
	h, err := NewWithOptions(nil, Options{Contacts: ContactActions{SpokenOffer: func(context.Context, string) (invite.Invitation, error) {
		calls++
		return invite.Invitation{Format: "spoken", Text: "abandon ability able"}, nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	d := h.(*handler)
	key := strings.Repeat("ab", 32)
	for _, tc := range []struct {
		body, origin string
		csrf         bool
		status       int
	}{
		{`{"lighthouse":"` + key + `"}`, "", false, 403},
		{`{"lighthouse":"` + key + `"}`, "http://outside.test", true, 403},
		{`{"lighthouse":"` + key + `","lighthouse":"` + key + `"}`, "http://beacon.test", true, 400},
		{`{"Lighthouse":"` + key + `"}`, "http://beacon.test", true, 400},
		{`{"lighthouse":"` + key + `","words":"secret"}`, "http://beacon.test", true, 400},
		{`{"lighthouse":"` + key + `"}`, "http://beacon.test", true, 200},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/contacts/spoken/offer", strings.NewReader(tc.body))
		req.Header.Set("Origin", tc.origin)
		if tc.csrf {
			req.Header.Set("X-Beacon-CSRF", d.csrfToken)
		}
		response := httptest.NewRecorder()
		h.ServeHTTP(response, req)
		if response.Code != tc.status {
			t.Fatal(response.Code, tc.status, response.Body.String())
		}
	}
	if calls != 1 {
		t.Fatal("rejected request invoked network owner", calls)
	}
}
