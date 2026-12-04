package dashboard

import (
	"context"
	"net/http"

	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// PathState separates implemented capability, policy and live transport facts.
type PathState struct {
	Supported   bool `json:"supported"`
	Allowed     bool `json:"allowed"`
	Running     bool `json:"running"`
	Connections int  `json:"connections"`
}

// DeliveryPaths is live message-path evidence; it is not a reach measurement.
type DeliveryPaths struct {
	Policy         delivery.Policy             `json:"policy"`
	SavedMode      string                      `json:"saved_mode,omitempty"`
	SavedPolicy    *delivery.Policy            `json:"saved_policy,omitempty"`
	LAN            PathState                   `json:"lan"`
	Internet       PathState                   `json:"internet"`
	Dialing        *policy.Snapshot            `json:"dialing,omitempty"`
	Traffic        *policy.TrafficSnapshot     `json:"traffic,omitempty"`
	ResourceLimits *policy.ResourceHTTPLimits  `json:"resource_limits,omitempty"`
	SiteLimits     *policy.SiteTransferLimits  `json:"site_limits,omitempty"`
	FileLimits     *policy.FileTransferLimits  `json:"file_limits,omitempty"`
	RelayLimits    *policy.RelayTransferLimits `json:"relay_limits,omitempty"`
}

func (dashboard *handler) serveDeliveryPaths(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	if request.Method == http.MethodPost {
		var payload struct {
			Mode string `json:"mode"`
		}
		if !dashboard.decodeMutation(response, request, &payload) {
			return
		}
		if !(delivery.Policy{Mode: payload.Mode}).Valid() {
			http.Error(response, localizedMessage(request, "paths.chooseMode"), http.StatusBadRequest)
			return
		}
		if dashboard.changeDeliveryMode == nil {
			http.Error(response, localizedMessage(request, "paths.changeUnavailable"), http.StatusServiceUnavailable)
			return
		}
		if err := dashboard.changeDeliveryMode(request.Context(), payload.Mode); err != nil {
			http.Error(response, localizedMessage(request, "paths.changeFailed")+localizedDiagnostic(request, err), http.StatusConflict)
			return
		}
		// Saving acknowledges the preference, not completion of config reload.
		response.WriteHeader(http.StatusNoContent)
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		response.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	if dashboard.deliveryPaths == nil {
		http.Error(response, localizedMessage(request, "paths.unavailable"), http.StatusServiceUnavailable)
		return
	}
	snapshot, err := dashboard.deliveryPaths(request.Context())
	if err != nil || !snapshot.Policy.Valid() {
		http.Error(response, localizedMessage(request, "paths.unavailable"), http.StatusServiceUnavailable)
		return
	}
	dashboard.serveJSON(response, request, snapshot)
}

type pathSnapshot func(context.Context) (DeliveryPaths, error)
