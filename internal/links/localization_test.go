package links

import (
	"errors"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestTransportValidationKeepsLanguageSentinelsAndNoDials(t *testing.T) {
	s := loopbackService(t, "tcp", nil)
	startTestService(t, s)
	err := s.Send(t.Context(), "raw %v {0} বাংলা", make([]byte, MaxPayload+1))
	if !errors.Is(err, ErrTooLarge) || !strings.Contains(i18n.ErrorText("bn", err), "payload 256 KiB-er beshi") || err.Error() != "links: payload exceeds 256 KiB" {
		t.Fatalf("transport diagnostic changed language/identity: %v", err)
	}
	s.scope.gater.mu.Lock()
	defer s.scope.gater.mu.Unlock()
	if s.scope.gater.allowedDials != 0 {
		t.Fatal("oversized validation performed a dial")
	}
}
