package dashboard

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/tanzir71/beacon/internal/app/drill"
)

// DrillActions admits root-owned work; the UI invocation only authorizes it.
type DrillActions struct {
	Start func(context.Context, int) (string, error)
	Stop  func(context.Context, string) error
}

func (dashboard *handler) serveDrillMutation(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	start := request.URL.Path == "/_beacon/api/drill/start"
	if !start && request.URL.Path != "/_beacon/api/drill/stop" {
		http.NotFound(response, request)
		return
	}
	if request.Method != http.MethodPost {
		response.Header().Set("Allow", "POST")
		http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	fields := []string{"id"}
	if start {
		fields = []string{"duration_seconds"}
	}
	var payload struct {
		Duration int    `json:"duration_seconds"`
		ID       string `json:"id"`
	}
	if !dashboard.decodeSeedMutation(response, request, &payload, fields) {
		return
	}
	var id string
	var err error
	if start {
		if payload.Duration < drill.MinDurationSeconds || payload.Duration > drill.MaxDurationSeconds {
			err = drill.ErrDuration
		} else if dashboard.drill.Start == nil {
			err = drill.ErrUnavailable
		} else {
			id, err = dashboard.drill.Start(request.Context(), payload.Duration)
		}
	} else {
		decoded, decodeErr := hex.DecodeString(payload.ID)
		if decodeErr != nil || len(decoded) != 16 || hex.EncodeToString(decoded) != payload.ID {
			err = drill.ErrNotFound
		} else if dashboard.drill.Stop == nil {
			err = drill.ErrUnavailable
		} else {
			id, err = payload.ID, dashboard.drill.Stop(request.Context(), payload.ID)
		}
	}
	if err != nil {
		code := http.StatusServiceUnavailable
		if errors.Is(err, drill.ErrDuration) {
			code = http.StatusBadRequest
		} else if errors.Is(err, drill.ErrBusy) {
			code = http.StatusConflict
		} else if errors.Is(err, drill.ErrNotFound) {
			code = http.StatusNotFound
		}
		http.Error(response, localizedDiagnostic(request, err), code)
		return
	}
	dashboard.serveJSONStatus(response, request, struct {
		ID string `json:"id"`
	}{id}, http.StatusAccepted)
}
