package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/tanzir71/beacon/internal/links/lighthouse"
)

// LighthouseActions connects private UI requests to the existing Links owner.
type LighthouseActions struct {
	Snapshot    func(context.Context) (lighthouse.Snapshot, error)
	Enable      func(context.Context, string, bool) error
	Disable     func(context.Context) error
	DisableRole func(context.Context, string) error
}

func (dashboard *handler) serveLighthouse(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	const root = "/_beacon/api/network/lighthouse"
	if dashboard.lighthouse.Snapshot == nil {
		http.Error(response, localizedDiagnostic(request, lighthouse.ErrClosed), http.StatusServiceUnavailable)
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
			Role      json.RawMessage `json:"role"`
			Confirmed bool            `json:"confirmed"`
		}
		fields := []string{"role"}
		if request.URL.Path == root+"/start" {
			fields = []string{"role", "confirmed"}
		}
		if !dashboard.decodeSeedMutation(response, request, &payload, fields) {
			return
		}
		var role string
		if len(payload.Role) > 0 && json.Unmarshal(payload.Role, &role) != nil {
			http.Error(response, localizedDiagnostic(request, lighthouse.ErrRole), http.StatusBadRequest)
			return
		}
		if request.URL.Path == root+"/start" {
			if !lighthouse.SupportedRole(role) {
				err = lighthouse.ErrRole
			} else if !payload.Confirmed {
				err = lighthouse.ErrConsent
			} else if dashboard.lighthouse.Enable == nil {
				err = lighthouse.ErrClosed
			} else {
				err = dashboard.lighthouse.Enable(request.Context(), role, payload.Confirmed)
			}
		} else {
			if len(payload.Role) > 0 {
				if !lighthouse.SupportedRole(role) {
					err = lighthouse.ErrRole
				} else if dashboard.lighthouse.DisableRole == nil {
					err = lighthouse.ErrClosed
				} else {
					err = dashboard.lighthouse.DisableRole(request.Context(), role)
				}
			} else if dashboard.lighthouse.Disable == nil {
				err = lighthouse.ErrClosed
			} else {
				err = dashboard.lighthouse.Disable(request.Context())
			}
		}
		status = http.StatusAccepted
	default:
		http.NotFound(response, request)
		return
	}
	if err == nil {
		var snapshot lighthouse.Snapshot
		snapshot, err = dashboard.lighthouse.Snapshot(request.Context())
		if err == nil {
			dashboard.serveJSONStatus(response, request, snapshot, status)
			return
		}
	}
	status = http.StatusServiceUnavailable
	if errors.Is(err, lighthouse.ErrConsent) || errors.Is(err, lighthouse.ErrRole) {
		status = http.StatusBadRequest
	}
	http.Error(response, localizedDiagnostic(request, err), status)
}
