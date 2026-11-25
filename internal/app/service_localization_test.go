package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestServiceFailureKeepsLanguageAndLifecycleFacts(t *testing.T) {
	cause := i18n.Errorf("platform.errorParseState", "raw %v {0} বাংলা", os.ErrPermission)
	runtime, err := NewRuntime(RuntimeOptions{
		Sites:   func(context.Context) (SitesResources, error) { return SitesResources{}, nil },
		Events:  ServiceFunc(func(context.Context) error { return cause }),
		Backoff: Options{MinBackoff: time.Hour, MaxBackoff: time.Hour},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	waitFor(t, func() bool { return runtime.Services().Snapshot()["events"].State == "backoff" })
	before := runtime.Services().Snapshot()["events"]
	for _, language := range []string{"bn", "en", "bn"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_beacon/api/services?lang="+language, nil)
		response := httptest.NewRecorder()
		runtime.Handler().ServeHTTP(response, request)
		var payload map[string]Status
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		status := payload["events"]
		if response.Code != http.StatusOK || status.LastError != i18n.ErrorText(language, cause) || status.State != before.State || status.Starts != before.Starts || status.Failures != before.Failures || status.Enabled != before.Enabled {
			t.Fatalf("service response lost language/facts: %d %#v", response.Code, status)
		}
		if strings.Contains(response.Body.String(), "diagnostic") || strings.Contains(response.Body.String(), "platform.error") {
			t.Fatal("service response exposed internal language bindings")
		}
	}
	if got := runtime.Services().Snapshot()["events"]; got.LastError != cause.Error() || got.Starts != before.Starts || got.Failures != before.Failures {
		t.Fatal("language reads changed supervisor evidence")
	}
}
