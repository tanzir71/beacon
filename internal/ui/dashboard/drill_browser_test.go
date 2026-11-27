package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDrillBrowserAssetsAndWordsStaySeparateFromInitialHome(t *testing.T) {
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test"+path, nil))
		return response
	}
	for _, name := range []string{"drills.js", "drills.css"} {
		response := get("/_beacon/" + name)
		if response.Code != 200 || response.Body.Len() == 0 {
			t.Fatal("missing lazy drill assets", name, response.Code)
		}
	}
	for _, locale := range []string{"en", "bn"} {
		response := get("/_beacon/i18n/drills/" + locale + ".json")
		var words map[string]string
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &words) != nil || words["title"] == "" || words["scope"] == "" || words["evidenceRule"] == "" {
			t.Fatal("incomplete scoped drill words", locale, response.Code)
		}
		if strings.Contains(get("/_beacon/i18n/"+locale+".json").Body.String(), `"drills.title"`) {
			t.Fatal("drill words entered the initial Home catalog")
		}
	}
	if strings.Contains(get("/_beacon/app.js").Body.String(), "/_beacon/api/drill") || strings.Contains(get("/_beacon/").Body.String(), `id="drill-form"`) {
		t.Fatal("Home loaded drill controls or private polling")
	}
}
