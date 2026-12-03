package dashboard

import (
	"context"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

type PeerSiteActions struct {
	OpenAvailable   func(context.Context, string, string) (snapshot.OpenResult, error)
	List            func(context.Context) ([]peerhttp.Site, error)
	Share           func(context.Context, string, bool) error
	Stop            func(context.Context, string) error
	Catalog         func(context.Context, string, string) (peerhttp.Catalog, error)
	Open            func(context.Context, string, string) (peerhttp.RemoteSite, error)
	Remote          func(context.Context) ([]peerhttp.RemoteSite, error)
	Saved           func(context.Context) (snapshot.KeptState, error)
	Keep            func(context.Context, string, string) (snapshot.KeepJob, error)
	Cancel          func(context.Context, string) error
	Forget          func(context.Context, string) error
	OpenCopy        func(context.Context, string, string) (peerhttp.RemoteSite, error)
	Discard         func(context.Context, string, string) error
	SquareList      func(context.Context) ([]squares.SharedSite, error)
	SquareShare     func(context.Context, string, string, bool) (squares.Post, error)
	SquareStop      func(context.Context, string, string) error
	CopyList        func(context.Context) (snapshot.Offers, error)
	CopyShare       func(context.Context, string, bool) (snapshot.Offer, error)
	CopyStop        func(context.Context, string) error
	CopyCatalog     func(context.Context, string, string) (snapshot.Offers, error)
	KeepFrom        func(context.Context, string, string) (snapshot.KeepJob, error)
	SquareCopyList  func(context.Context) ([]squares.SharedCopy, error)
	SquareCopyShare func(context.Context, string, string, bool) (squares.Post, error)
	SquareCopyStop  func(context.Context, string, string) error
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
	case root + "/square-copies", root + "/square-copies/share", root + "/square-copies/stop":
		h.serveSquareCopies(w, r)
		return
	case root + "/shared-copies", root + "/share-copy", root + "/stop-copy", root + "/remote-copies", root + "/keep-copy":
		h.serveCopyDistribution(w, r)
		return
	case root + "/squares", root + "/squares/share", root + "/squares/stop":
		if r.URL.RawQuery != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Path != root+"/squares" {
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			var body struct {
				Slug      string `json:"slug"`
				Scope     string `json:"scope"`
				Confirmed bool   `json:"confirmed"`
			}
			fields := []string{"slug", "scope"}
			if r.URL.Path == root+"/squares/share" {
				fields = append(fields, "confirmed")
			}
			if !h.decodeSeedMutation(w, r, &body, fields) {
				return
			}
			if r.URL.Path == root+"/squares/share" {
				if !body.Confirmed {
					http.Error(w, localizedDiagnostic(r, i18n.Errorf("sites.squareConsent")), http.StatusForbidden)
					return
				}
				if h.peerSites.SquareShare == nil {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				post, err := h.peerSites.SquareShare(r.Context(), body.Slug, body.Scope, body.Confirmed)
				if err != nil {
					h.squareError(w, r, err)
					return
				}
				h.serveJSONStatus(w, r, post, http.StatusAccepted)
				return
			}
			if h.peerSites.SquareStop == nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			if err = h.peerSites.SquareStop(r.Context(), body.Slug, body.Scope); err != nil {
				h.squareError(w, r, err)
				return
			}
		} else if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if h.peerSites.SquareList == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		sites, err := h.peerSites.SquareList(r.Context())
		if err != nil {
			h.squareError(w, r, err)
			return
		}
		h.serveJSON(w, r, struct {
			Sites []squares.SharedSite `json:"sites"`
		}{sites})
		return
	case root + "/saved":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if h.peerSites.Saved == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		state, err := h.peerSites.Saved(r.Context())
		if err != nil {
			http.Error(w, localizedDiagnostic(r, err), http.StatusServiceUnavailable)
			return
		}
		h.serveJSON(w, r, state)
		return
	case root + "/keep", root + "/cancel", root + "/forget", root + "/discard":
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Peer string `json:"peer"`
			Slug string `json:"slug"`
			ID   string `json:"id"`
		}
		fields := []string{"id"}
		if r.URL.Path == root+"/keep" || r.URL.Path == root+"/discard" {
			fields = []string{"peer", "slug"}
		}
		if !h.decodeSeedMutation(w, r, &body, fields) {
			return
		}
		if r.URL.Path == root+"/keep" {
			if h.peerSites.Keep == nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			job, err := h.peerSites.Keep(r.Context(), body.Peer, body.Slug)
			if err != nil {
				http.Error(w, localizedDiagnostic(r, err), http.StatusConflict)
				return
			}
			h.serveJSONStatus(w, r, job, http.StatusAccepted)
			return
		}
		if r.URL.Path == root+"/discard" && h.peerSites.Discard != nil {
			err = h.peerSites.Discard(r.Context(), body.Peer, body.Slug)
		} else if r.URL.Path == root+"/cancel" && h.peerSites.Cancel != nil {
			err = h.peerSites.Cancel(r.Context(), body.ID)
		} else if r.URL.Path == root+"/forget" && h.peerSites.Forget != nil {
			err = h.peerSites.Forget(r.Context(), body.ID)
		} else {
			err = snapshot.ErrMissing
		}
		if err != nil {
			http.Error(w, localizedDiagnostic(r, err), http.StatusConflict)
			return
		}
		h.serveJSONStatus(w, r, struct {
			ID string `json:"id"`
		}{body.ID}, http.StatusAccepted)
		return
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
	case root + "/catalog", root + "/open", root + "/open-copy":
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
		if r.URL.Path != root+"/catalog" {
			fields = []string{"peer", "slug"}
		}
		if !h.decodeSeedMutation(w, r, &body, fields) {
			return
		}
		var result any
		if r.URL.Path == root+"/open-copy" {
			if h.peerSites.OpenCopy == nil {
				err = snapshot.ErrMissing
			} else {
				result, err = h.peerSites.OpenCopy(r.Context(), body.Peer, body.Slug)
			}
		} else if r.URL.Path == root+"/open" {
			if h.peerSites.OpenAvailable != nil {
				var opened snapshot.OpenResult
				opened, err = h.peerSites.OpenAvailable(r.Context(), body.Peer, body.Slug)
				if err == nil {
					h.serveOpenResult(w, r, opened)
					return
				}
			} else if h.peerSites.Open == nil {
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
