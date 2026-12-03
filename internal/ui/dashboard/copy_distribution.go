package dashboard

import (
	"net/http"

	"github.com/tanzir71/beacon/internal/i18n"
)

func (h *handler) serveCopyDistribution(w http.ResponseWriter, r *http.Request) {
	const root = "/_beacon/api/sites/peers"
	if r.URL.RawQuery != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if r.URL.Path == root+"/shared-copies" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if h.peerSites.CopyList == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		result, err := h.peerSites.CopyList(r.Context())
		if err != nil {
			http.Error(w, localizedDiagnostic(r, err), http.StatusServiceUnavailable)
			return
		}
		h.serveJSON(w, r, result)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var payload struct {
		ID        string `json:"id"`
		Provider  string `json:"provider"`
		After     string `json:"after"`
		Confirmed bool   `json:"confirmed"`
	}
	fields := []string{"id"}
	switch r.URL.Path {
	case root + "/share-copy":
		fields = append(fields, "confirmed")
	case root + "/remote-copies":
		fields = []string{"provider", "after"}
	case root + "/keep-copy":
		fields = []string{"provider", "id"}
	}
	if !h.decodeSeedMutation(w, r, &payload, fields) {
		return
	}
	var result any
	var err error
	status := http.StatusOK
	switch r.URL.Path {
	case root + "/share-copy":
		if !payload.Confirmed {
			http.Error(w, localizedDiagnostic(r, i18n.Errorf("sites.copyShareConsent")), http.StatusForbidden)
			return
		}
		if h.peerSites.CopyShare == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		result, err = h.peerSites.CopyShare(r.Context(), payload.ID, payload.Confirmed)
	case root + "/stop-copy":
		if h.peerSites.CopyStop == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		err = h.peerSites.CopyStop(r.Context(), payload.ID)
		result = struct {
			ID string `json:"id"`
		}{payload.ID}
	case root + "/remote-copies":
		if h.peerSites.CopyCatalog == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		result, err = h.peerSites.CopyCatalog(r.Context(), payload.Provider, payload.After)
	case root + "/keep-copy":
		if h.peerSites.KeepFrom == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		result, err = h.peerSites.KeepFrom(r.Context(), payload.Provider, payload.ID)
		status = http.StatusAccepted
	}
	if err != nil {
		http.Error(w, localizedDiagnostic(r, err), http.StatusConflict)
		return
	}
	h.serveJSONStatus(w, r, result, status)
}
