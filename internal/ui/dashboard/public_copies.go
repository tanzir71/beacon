package dashboard

import (
	"net/http"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/squares"
)

func (h *handler) serveSquareCopies(w http.ResponseWriter, r *http.Request) {
	const root = "/_beacon/api/sites/peers/square-copies"
	if r.URL.RawQuery != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if r.URL.Path == root {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if h.peerSites.SquareCopyList == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		copies, err := h.peerSites.SquareCopyList(r.Context())
		if err != nil {
			h.squareError(w, r, err)
			return
		}
		h.serveJSON(w, r, struct {
			Copies []squares.SharedCopy `json:"copies"`
		}{copies})
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var payload struct {
		ID        string `json:"id"`
		Scope     string `json:"scope"`
		Confirmed bool   `json:"confirmed"`
	}
	fields := []string{"id", "scope"}
	if r.URL.Path == root+"/share" {
		fields = append(fields, "confirmed")
	}
	if !h.decodeSeedMutation(w, r, &payload, fields) {
		return
	}
	if r.URL.Path == root+"/share" {
		if !payload.Confirmed {
			http.Error(w, localizedDiagnostic(r, i18n.Errorf("sites.squareCopyConsent")), http.StatusForbidden)
			return
		}
		if h.peerSites.SquareCopyShare == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		post, err := h.peerSites.SquareCopyShare(r.Context(), payload.ID, payload.Scope, true)
		if err != nil {
			h.squareError(w, r, err)
			return
		}
		h.serveJSONStatus(w, r, post, http.StatusAccepted)
		return
	}
	if h.peerSites.SquareCopyStop == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if err := h.peerSites.SquareCopyStop(r.Context(), payload.ID, payload.Scope); err != nil {
		h.squareError(w, r, err)
		return
	}
	h.serveJSON(w, r, struct {
		ID string `json:"id"`
	}{payload.ID})
}
