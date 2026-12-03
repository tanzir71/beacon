package dashboard

import (
	"context"
	"net/http"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/safety"
)

type SafetyActions struct {
	Snapshot func(string) safety.Snapshot
	Backup   func(context.Context) (string, error)
	Wipe     func(context.Context, string) (string, error)
	Start    func()
}

func (h *handler) serveSafety(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	const root = "/_beacon/api/safety"
	if r.URL.Path == root {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if h.safety.Snapshot == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		h.serveJSON(w, r, h.safety.Snapshot(i18n.Select(r)))
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Confirmation string `json:"confirmation"`
	}
	fields := []string{}
	if r.URL.Path == root+"/wipe" {
		fields = []string{"confirmation"}
	} else if r.URL.Path != root+"/backup" {
		http.NotFound(w, r)
		return
	}
	if !h.decodeSeedMutation(w, r, &body, fields) {
		return
	}
	if r.URL.Path == root+"/backup" {
		if h.safety.Backup == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		code, err := h.safety.Backup(r.Context())
		if err != nil {
			http.Error(w, localizedDiagnostic(r, err), http.StatusConflict)
			return
		}
		h.serveJSON(w, r, struct {
			Code string `json:"code"`
		}{code})
		return
	}
	if h.safety.Wipe == nil || h.safety.Start == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	id, err := h.safety.Wipe(r.Context(), body.Confirmation)
	if err != nil {
		http.Error(w, localizedDiagnostic(r, err), http.StatusConflict)
		return
	}
	h.serveJSONStatus(w, r, struct {
		ID string `json:"id"`
	}{id}, http.StatusAccepted)
	_ = http.NewResponseController(w).Flush()
	h.safety.Start()
}
