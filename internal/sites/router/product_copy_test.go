package router_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/app"
	"github.com/tanzir71/beacon/internal/sites/router"
)

func TestVisibilityDeniedPageUsesBeaconManifestCopy(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		handler := router.New([]router.Mount{{App: app.App{Slug: "notes", Visibility: "local"}, Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("visibility denial reached the site") })}})
		request := httptest.NewRequestWithContext(context.Background(), method, "http://beacon.test/notes/", nil)
		request.RemoteAddr = "192.168.1.40:5000"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Fatalf("visibility boundary changed: %d", response.Code)
		}
		if method == http.MethodHead {
			if response.Body.Len() != 0 {
				t.Fatal("HEAD denial included a body")
			}
			continue
		}
		body := response.Body.String()
		if strings.Contains(strings.ToLower(body), "dropserve") || !strings.Contains(body, "beacon.json") {
			t.Fatalf("access denial advertises another product: %s", body)
		}
		if response.Header().Get("Content-Length") != strconv.Itoa(len(body)) {
			t.Fatal("denial content length is stale")
		}
	}
}
