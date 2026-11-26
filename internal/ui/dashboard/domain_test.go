package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPeopleAPIReportsDiscoveryAvailabilityAndServerObservation(t *testing.T) {
	h, err := NewWithOptions(nil, Options{People: func(context.Context) (PeopleSnapshot, error) {
		return PeopleSnapshot{Available: true, DiscoveryAvailable: false, ObservedAt: 1, Identity: IdentityInfo{PublicKey: "own"}}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().Unix()
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/_beacon/api/people", nil))
	var snapshot PeopleSnapshot
	if err := json.Unmarshal(r.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusOK || !snapshot.Available || snapshot.DiscoveryAvailable || snapshot.Identity.PublicKey != "own" || snapshot.ObservedAt < before || snapshot.ObservedAt > time.Now().Unix() {
		t.Fatalf("incorrect discovery/clock facts: %d %+v", r.Code, snapshot)
	}
}

func TestDomainAPIsAreExplicitlyUnavailableWithoutCallbacks(t *testing.T) {
	t.Parallel()
	h, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"people", "messages?peer=abc"} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/_beacon/api/"+path, nil))
		if r.Code != http.StatusServiceUnavailable || !strings.Contains(r.Body.String(), "unavailable") {
			t.Errorf("%s: %d %s", path, r.Code, r.Body)
		}
	}
}

func TestDomainAPIsReturnStoredFactsAndEmptyArrays(t *testing.T) {
	t.Parallel()
	var requested string
	h, err := NewWithOptions(nil, Options{
		People: func(ctx context.Context) (PeopleSnapshot, error) {
			if ctx == nil {
				t.Fatal("missing request context")
			}
			return PeopleSnapshot{Available: true, Identity: IdentityInfo{PublicKey: "own", PeerID: "own-peer", Name: "Owner"}, People: []Person{{ID: "contact", Name: "<script>name</script>", PeerID: "transport-id", LastSeen: 123, Reachable: false, Transport: "LAN"}}}, nil
		},
		Messages: func(_ context.Context, peer string) ([]Message, error) {
			requested = peer
			return []Message{{ID: "event", From: "own", To: peer, Body: "<img src=x onerror=alert(1)>", CreatedAt: 456, Status: "queued", Path: ""}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/_beacon/api/people", nil))
	var people PeopleSnapshot
	if err := json.Unmarshal(r.Body.Bytes(), &people); err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusOK || !people.Available || people.People[0].Reachable || people.Identity.PublicKey != "own" || people.People[0].LastSeen != 123 {
		t.Fatalf("incorrect stored people facts: %d %+v", r.Code, people)
	}
	r = httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/_beacon/api/messages?peer=contact", nil))
	var payload struct {
		Messages []Message `json:"messages"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusOK || requested != "contact" || payload.Messages[0].Status != "queued" || payload.Messages[0].Path != "" || payload.Messages[0].CreatedAt != 456 {
		t.Fatalf("incorrect stored messages: %d %+v", r.Code, payload)
	}
	if r.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("private message response is cacheable")
	}
	for _, path := range []string{"people", "messages?peer=contact"} {
		empty, err := NewWithOptions(nil, Options{People: func(context.Context) (PeopleSnapshot, error) { return PeopleSnapshot{Available: true}, nil }, Messages: func(context.Context, string) ([]Message, error) { return nil, nil }})
		if err != nil {
			t.Fatal(err)
		}
		r = httptest.NewRecorder()
		empty.ServeHTTP(r, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/_beacon/api/"+path, nil))
		if r.Code != 200 || !strings.Contains(r.Body.String(), "[]") || strings.Contains(r.Body.String(), "null") {
			t.Errorf("empty %s not represented as available empty array: %s", path, r.Body)
		}
	}
}

func TestSendMessageUsesExistingMutationBoundaryAndStrictBudgets(t *testing.T) {
	t.Parallel()
	calls := 0
	h, err := NewWithOptions(nil, Options{SendMessage: func(_ context.Context, recipient, body string) (Message, error) {
		calls++
		return Message{ID: "accepted", From: "own", To: recipient, Body: body, CreatedAt: 789, Status: "queued"}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	token := h.(*handler).csrfToken
	for _, tc := range []struct {
		name, body, token, origin string
		code                      int
	}{
		{"missing csrf", `{"recipient":"contact","body":"hello"}`, "", "http://beacon.test", 403},
		{"foreign origin", `{"recipient":"contact","body":"hello"}`, token, "http://elsewhere.test", 403},
		{"missing origin", `{"recipient":"contact","body":"hello"}`, token, "", 403},
		{"malformed", `{`, token, "http://beacon.test", 400},
		{"unknown field", `{"recipient":"contact","body":"hello","delivered":true}`, token, "http://beacon.test", 400},
		{"trailing object", `{"recipient":"contact","body":"hello"}{}`, token, "http://beacon.test", 400},
		{"empty recipient", `{"recipient":"","body":"hello"}`, token, "http://beacon.test", 400},
		{"empty body", `{"recipient":"contact","body":"  "}`, token, "http://beacon.test", 400},
		{"body budget", `{"recipient":"contact","body":"` + strings.Repeat("x", 4097) + `"}`, token, "http://beacon.test", 413},
		{"utf8 byte budget", `{"recipient":"contact","body":"` + strings.Repeat("\u20ac", 1365) + `ab"}`, token, "http://beacon.test", 413},
		{"four byte budget", `{"recipient":"contact","body":"` + strings.Repeat(`\ud83d\ude00`, 1024) + `a"}`, token, "http://beacon.test", 413},
		{"request budget", strings.Repeat(" ", 50<<10), token, "http://beacon.test", 413},
		{"exact body budget", `{"recipient":"contact","body":"` + strings.Repeat("x", 4096) + `"}`, token, "http://beacon.test", 202},
		{"exact utf8 byte budget", `{"recipient":"contact","body":"` + strings.Repeat("\u20ac", 1365) + `a"}`, token, "http://beacon.test", 202},
		{"exact four byte budget", `{"recipient":"contact","body":"` + strings.Repeat(`\ud83d\ude00`, 1024) + `"}`, token, "http://beacon.test", 202},
		{"escaped body budget", `{"recipient":"contact","body":"` + strings.Repeat(`\u0001`, 4096) + `"}`, token, "http://beacon.test", 202},
		{"accepted", `{"recipient":"contact","body":"<script>text</script>"}`, token, "http://beacon.test", 202},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://beacon.test/_beacon/api/messages", strings.NewReader(tc.body))
			req.Header.Set("X-Beacon-CSRF", tc.token)
			req.Header.Set("Origin", tc.origin)
			h.ServeHTTP(r, req)
			if r.Code != tc.code {
				t.Fatalf("got %d: %s, want %d", r.Code, r.Body, tc.code)
			}
			if tc.code == 202 {
				var message Message
				if err := json.Unmarshal(r.Body.Bytes(), &message); err != nil {
					t.Fatal(err)
				}
				var submitted struct {
					Body string `json:"body"`
				}
				if err := json.Unmarshal([]byte(tc.body), &submitted); err != nil {
					t.Fatal(err)
				}
				if message.Status != "queued" || message.Path != "" || message.Body != submitted.Body {
					t.Fatalf("accepted != stored result: %+v", message)
				}
			}
		})
	}
	if calls != 5 {
		t.Fatalf("send callback invoked %d times; invalid requests must not reach domain", calls)
	}
}

func TestDomainErrorsMethodsAndCancellationStayExplicit(t *testing.T) {
	t.Parallel()
	h, err := NewWithOptions(nil, Options{People: func(context.Context) (PeopleSnapshot, error) { return PeopleSnapshot{}, nil }, Messages: func(ctx context.Context, _ string) ([]Message, error) { return nil, ctx.Err() }, SendMessage: func(context.Context, string, string) (Message, error) { return Message{}, errors.New("not accepted") }})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		method, path string
		code         int
	}{{"GET", "people", 503}, {"GET", "messages?peer=contact", 503}, {"GET", "messages", 400}, {"DELETE", "messages", 405}, {"POST", "people", 405}} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequestWithContext(ctx, tc.method, "http://beacon.test/_beacon/api/"+tc.path, nil))
		if r.Code != tc.code {
			t.Errorf("%s %s: %d want %d", tc.method, tc.path, r.Code, tc.code)
		}
	}
	for _, options := range []Options{{}, {SendMessage: func(context.Context, string, string) (Message, error) { return Message{}, errors.New("not accepted") }}} {
		h, err = NewWithOptions(nil, options)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://beacon.test/_beacon/api/messages", strings.NewReader(`{"recipient":"contact","body":"hello"}`))
		req.Header.Set("Origin", "http://beacon.test")
		req.Header.Set("X-Beacon-CSRF", h.(*handler).csrfToken)
		h.ServeHTTP(r, req)
		if r.Code != 503 {
			t.Errorf("nil/failed send accepted: %d %s", r.Code, r.Body)
		}
	}
}
