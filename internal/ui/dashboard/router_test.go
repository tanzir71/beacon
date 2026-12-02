package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/links/router"
)

func TestRouterMutationConsentSmoke(t *testing.T) {
	calls := 0
	h, err := NewWithOptions(nil, Options{Router: RouterActions{
		Snapshot: func(context.Context) (router.Snapshot, error) {
			return router.Snapshot{Available: true, State: "off", MappingLimit: 4, LeaseSeconds: 60}, nil
		},
		Enable: func(context.Context, bool) error { calls++; return nil },
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		body string
		csrf bool
		want int
	}{
		{`{}`, true, 400}, {`{"confirmed":false}`, true, 400},
		{`{"confirmed":true,"port":8080}`, true, 400},
		{`{"confirmed":true,"confirmed":true}`, true, 400},
		{`{"confirmed":true}`, false, 403},
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/network/router/start", strings.NewReader(test.body))
		if test.csrf {
			authorizeTestMutation(request, h.(*handler).csrfToken)
		}
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != test.want || calls != 0 {
			t.Fatal("invalid grant reached owner", response.Code, calls, test)
		}
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/network/router/start", strings.NewReader(`{"confirmed":true}`))
	authorizeTestMutation(request, h.(*handler).csrfToken)
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != 202 || calls != 1 {
		t.Fatal("confirmed action did not reach owner", response.Code, calls)
	}
}
