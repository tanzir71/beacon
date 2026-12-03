package dashboard

import (
	"net/http"

	"github.com/tanzir71/beacon/internal/sites/snapshot"
)

func (h *handler) serveOpenResult(w http.ResponseWriter, r *http.Request, result snapshot.OpenResult) {
	if result.Site != nil && result.Job == nil {
		h.serveJSON(w, r, *result.Site)
		return
	}
	if result.Job != nil && result.Site == nil {
		h.serveJSONStatus(w, r, *result.Job, http.StatusAccepted)
		return
	}
	w.WriteHeader(http.StatusServiceUnavailable)
}
