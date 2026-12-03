package dashboard

import (
	"context"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
)

type PeerSiteActions struct {
	List    func(context.Context) ([]peerhttp.Site, error)
	Share   func(context.Context, string, bool) error
	Stop    func(context.Context, string) error
	Catalog func(context.Context, string, string) (peerhttp.Catalog, error)
	Open    func(context.Context, string, string) (peerhttp.RemoteSite, error)
	Remote  func(context.Context) ([]peerhttp.RemoteSite, error)
}

func (h *handler) servePeerSites(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	const root = "/_beacon/api/sites/peers"
	if h.peerSites.List == nil {
		http.Error(w, localizedDiagnostic(r, i18n.Errorf("sites.peerUnavailable")), http.StatusServiceUnavailable)
		return
	}
	var err error
	switch r.URL.Path {
	case root + "/remote":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if h.peerSites.Remote == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		sites, err := h.peerSites.Remote(r.Context())
		if err != nil {
			http.Error(w, localizedDiagnostic(r, err), http.StatusServiceUnavailable)
			return
		}
		h.serveJSON(w, r, struct {
			Sites      []peerhttp.RemoteSite `json:"sites"`
			ObservedAt int64                 `json:"observed_at"`
		}{sites, time.Now().Unix()})
		return
	case root + "/catalog", root + "/open":
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Peer  string `json:"peer"`
			Slug  string `json:"slug"`
			After string `json:"after"`
		}
		fields := []string{"peer", "after"}
		if r.URL.Path == root+"/open" {
			fields = []string{"peer", "slug"}
		}
		if !h.decodeSeedMutation(w, r, &body, fields) {
			return
		}
		var result any
		if r.URL.Path == root+"/open" {
			if h.peerSites.Open == nil {
				err = i18n.Errorf("sites.peerUnavailable")
			} else {
				result, err = h.peerSites.Open(r.Context(), body.Peer, body.Slug)
			}
		} else {
			if h.peerSites.Catalog == nil {
				err = i18n.Errorf("sites.peerUnavailable")
			} else {
				result, err = h.peerSites.Catalog(r.Context(), body.Peer, body.After)
			}
		}
		if err != nil {
			http.Error(w, localizedDiagnostic(r, err), http.StatusBadRequest)
			return
		}
		h.serveJSON(w, r, result)
		return
	case root:
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
	case root + "/share", root + "/stop":
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Slug      string `json:"slug"`
			Confirmed bool   `json:"confirmed"`
		}
		fields := []string{"slug"}
		if r.URL.Path == root+"/share" {
			fields = append(fields, "confirmed")
		}
		if !h.decodeSeedMutation(w, r, &body, fields) {
			return
		}
		if body.Slug == "" || len(body.Slug) > 512 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Path == root+"/share" {
			if h.peerSites.Share == nil {
				err = i18n.Errorf("sites.peerUnavailable")
			} else {
				err = h.peerSites.Share(r.Context(), body.Slug, body.Confirmed)
			}
		} else {
			if h.peerSites.Stop == nil {
				err = i18n.Errorf("sites.peerUnavailable")
			} else {
				err = h.peerSites.Stop(r.Context(), body.Slug)
			}
		}
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, localizedDiagnostic(r, err), http.StatusBadRequest)
		return
	}
	sites, err := h.peerSites.List(r.Context())
	if err != nil {
		http.Error(w, localizedDiagnostic(r, err), http.StatusServiceUnavailable)
		return
	}
	h.serveJSON(w, r, struct {
		Sites []peerhttp.Site `json:"sites"`
	}{sites})
}
