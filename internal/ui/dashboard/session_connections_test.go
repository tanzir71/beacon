package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSessionConnectionPermissionIsExplainedAtBothActions(t *testing.T) {
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range []string{"en", "bn"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_beacon/?lang="+locale, nil))
		if response.Code != 200 || !strings.Contains(response.Body.String(), `id="message-connection"`) || !strings.Contains(response.Body.String(), `aria-describedby="message-limit message-connection send-state"`) {
			t.Fatal("composer omitted its current-session connection permission", locale, response.Code)
		}
		catalog := httptest.NewRecorder()
		handler.ServeHTTP(catalog, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_beacon/i18n/contacts/"+locale+".json", nil))
		var words map[string]string
		if catalog.Code != 200 || json.Unmarshal(catalog.Body.Bytes(), &words) != nil || words["sessionPermission"] == "" {
			t.Fatal("acceptance omitted its localized session permission", locale)
		}
	}
}
