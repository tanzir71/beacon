package app

import (
	"encoding/json"
	"net/http"

	"github.com/tanzir71/beacon/internal/i18n"
)

func (r *Runtime) serveDrillRead(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		response.Header().Set("Allow", "GET, HEAD")
		http.Error(response, i18n.Text(i18n.Select(request), "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	if request.URL.RawQuery != "" {
		http.Error(response, i18n.Text(i18n.Select(request), "drill.errorNotFound"), http.StatusBadRequest)
		return
	}
	snapshot, err := r.drill.Snapshot(request.Context(), i18n.Select(request))
	if err != nil {
		http.Error(response, i18n.ErrorText(i18n.Select(request), err), http.StatusServiceUnavailable)
		return
	}
	response.Header().Set("Content-Type", "application/json")
	if request.Method != http.MethodHead {
		_ = json.NewEncoder(response).Encode(snapshot)
	}
}
