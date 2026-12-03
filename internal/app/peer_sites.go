package app

import (
	"context"
	"net/http"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
)

func (r *Runtime) sharedPeerSites(ctx context.Context) ([]peerhttp.Site, error) {
	a := r.sites.acquire()
	if a == nil {
		return nil, i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	return a.backend.SharedPeerSites(ctx)
}

func (r *Runtime) sharePeerSite(ctx context.Context, slug string, confirmed bool) error {
	a := r.sites.acquire()
	if a == nil {
		return i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	return a.backend.SharePeerSite(ctx, slug, confirmed)
}

func (r *Runtime) stopPeerSite(ctx context.Context, slug string) error {
	a := r.sites.acquire()
	if a == nil {
		return i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	return a.backend.UnsharePeerSite(ctx, slug)
}

// PeerSiteHTTP is a distinct internal boundary, never mounted on the shared HTTP
// listener. Links supplies its secured contact after current-source validation.
func (r *Runtime) PeerSiteHTTP(w http.ResponseWriter, request *http.Request) {
	a := r.sites.acquire()
	if a == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer a.requests.Done()
	ctx, cancel := context.WithCancel(request.Context())
	stop := context.AfterFunc(a.ctx, cancel)
	defer func() { stop(); cancel() }()
	a.backend.PeerHTTP(w, request.WithContext(ctx))
}
