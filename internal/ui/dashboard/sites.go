package dashboard

import (
	"net/http"
	"path/filepath"
	"strings"
)

// The core router must restrict this host-filesystem mutation to loopback clients.
// Existence, site validation and reference-only config reconciliation belong to RegisterSite.
func (dashboard *handler) serveRegisterSite(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	if request.Method != http.MethodPost {
		response.Header().Set("Allow", "POST")
		http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 16<<10)
	var payload struct {
		Path string `json:"path"`
	}
	if !dashboard.decodeMutation(response, request, &payload) {
		return
	}
	if len(payload.Path) > 4096 {
		http.Error(response, localizedMessage(request, "uiFolderPathExceeds4096Bytes"), http.StatusRequestEntityTooLarge)
		return
	}
	if strings.TrimSpace(payload.Path) == "" || strings.ContainsRune(payload.Path, 0) || !filepath.IsAbs(payload.Path) {
		http.Error(response, localizedMessage(request, "uiEnterTheAbsolutePathOfAnExisting"), http.StatusBadRequest)
		return
	}
	if dashboard.registerSite == nil {
		http.Error(response, localizedMessage(request, "uiSiteRegistrationUnavailableInThisBuild"), http.StatusServiceUnavailable)
		return
	}
	if err := dashboard.registerSite(request.Context(), payload.Path); err != nil {
		http.Error(response, localizedMessage(request, "uiSiteNotRegisteredDetail")+localizedDiagnostic(request, err), http.StatusBadRequest)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
