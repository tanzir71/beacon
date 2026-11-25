package events

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
)

func TestMessageValidationAndRelayHTTPKeepLanguageAndProtocol(t *testing.T) {
	s := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	stop := start(t, s)
	defer stop()
	_, err := s.Send(t.Context(), "invalid %v {0} বাংলা", "unchanged data")
	if err == nil || i18n.ErrorText("bn", err) != "Sothik recipient public key bachhun" {
		t.Fatalf("validation stayed English: %v", err)
	}
	protocol := s.validateRelayFilter(nostr.Filter{Search: "unbounded query"})
	if protocol == nil || protocol.Error() != "invalid: query only bounded recipient gift wraps" {
		t.Fatalf("protocol fallback changed: %v", protocol)
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/_beacon/relay?lang=bn", nil)
	request.RemoteAddr = "192.0.2.1:1234"
	response := httptest.NewRecorder()
	s.RelayHandler().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "shudhu ei computer-e") {
		t.Fatalf("relay refusal lost language/status: %d %s", response.Code, response.Body.String())
	}
	metadata := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:8080/relay", nil)
	metadata.RemoteAddr = "127.0.0.1:1234"
	metadata.Header.Set("Accept", "application/nostr+json")
	metadata.Header.Set("Accept-Language", "bn-Latn")
	information := httptest.NewRecorder()
	s.RelayHandler().ServeHTTP(information, metadata)
	var payload struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(information.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if information.Code != http.StatusOK || payload.Name != "Beacon local recipient relay" {
		t.Fatalf("UI language changed protocol metadata: %d %#v", information.Code, payload)
	}
}
