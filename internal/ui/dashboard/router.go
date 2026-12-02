package dashboard

import (
	"context"
	"errors"
	"net/http"

	"github.com/tanzir71/beacon/internal/links/router"
)

type RouterActions struct {
	Snapshot func(context.Context) (router.Snapshot, error)
	Enable   func(context.Context, bool) error
	Disable  func(context.Context) error
}

func (dashboard *handler) serveRouter(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	const root = "/_beacon/api/network/router"
	if dashboard.router.Snapshot == nil {
		http.Error(response, localizedDiagnostic(request, router.ErrClosed), http.StatusServiceUnavailable)
		return
	}
	var err error
	status := http.StatusOK
	switch request.URL.Path {
	case root:
		if request.Method != http.MethodGet && request.Method != http.MethodHead {
			response.Header().Set("Allow", "GET, HEAD")
			http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
			return
		}
	case root + "/start", root + "/stop":
		if request.Method != http.MethodPost {
			response.Header().Set("Allow", "POST")
			http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
			return
		}
		var payload struct {
			Confirmed bool `json:"confirmed"`
		}
		var fields []string
		if request.URL.Path == root+"/start" {
			fields = []string{"confirmed"}
		}
		if !dashboard.decodeSeedMutation(response, request, &payload, fields) {
			return
		}
		if request.URL.Path == root+"/start" {
			if !payload.Confirmed {
				err = router.ErrConsent
			} else if dashboard.router.Enable == nil {
				err = router.ErrClosed
			} else {
				err = dashboard.router.Enable(request.Context(), true)
			}
		} else if dashboard.router.Disable == nil {
			err = router.ErrClosed
		} else {
			err = dashboard.router.Disable(request.Context())
		}
		status = http.StatusAccepted
	default:
		http.NotFound(response, request)
		return
	}
	if err == nil {
		var snapshot router.Snapshot
		snapshot, err = dashboard.router.Snapshot(request.Context())
		if err == nil {
			dashboard.serveJSONStatus(response, request, snapshot, status)
			return
		}
	}
	status = http.StatusServiceUnavailable
	if errors.Is(err, router.ErrConsent) {
		status = http.StatusBadRequest
	}
	http.Error(response, localizedDiagnostic(request, err), status)
}
