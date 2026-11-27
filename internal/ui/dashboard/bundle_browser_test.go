package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBundleBrowserModuleAndCatalogsRemainSeparateFromHome(t *testing.T) {
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test"+path, nil))
		return response
	}
	for _, path := range []string{"/_beacon/bundles.js", "/_beacon/bundles.css"} {
		response := get(path)
		if response.Code != http.StatusOK || response.Body.Len() == 0 {
			t.Fatal("missing separately loaded bundle controls", path, response.Code)
		}
	}
	for _, locale := range []string{"en", "bn"} {
		response := get("/_beacon/i18n/bundles/" + locale + ".json")
		var words map[string]string
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &words) != nil || words["title"] == "" || words["deliveryRule"] == "" || words["passphraseHelp"] == "" {
			t.Fatal("bundle browser language is incomplete", locale, response.Code, response.Body.String())
		}
		if strings.Contains(get("/_beacon/i18n/"+locale+".json").Body.String(), `"bundles.title"`) {
			t.Fatal("bundle copy entered the initial Home catalog")
		}
	}
	if strings.Contains(get("/_beacon/app.js").Body.String(), "/_beacon/api/bundle") || strings.Contains(get("/_beacon/").Body.String(), `id="bundle-passphrase"`) {
		t.Fatal("initial Home includes the offline file form or its polling")
	}
}
