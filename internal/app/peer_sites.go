package app

import (
	"context"
	"net/http"
	"strings"
	"sync"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

func (r *Runtime) sharedPeerSites(ctx context.Context) ([]peerhttp.Site, error) {
	a := r.sites.acquire()
	if a == nil {
		return nil, i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	return a.backend.SharedPeerSites(ctx)
}

func (r *Runtime) remoteSiteCatalog(ctx context.Context, peer, after string) (peerhttp.Catalog, error) {
	a := r.sites.acquire()
	if a == nil {
		return peerhttp.Catalog{}, i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	return a.gateways.Catalog(ctx, peer, after)
}
func (r *Runtime) openRemoteSite(ctx context.Context, peer, slug string) (peerhttp.RemoteSite, error) {
	a := r.sites.acquire()
	if a == nil {
		return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	return a.gateways.Open(ctx, peer, slug)
}
func (r *Runtime) remoteSites(context.Context) ([]peerhttp.RemoteSite, error) {
	a := r.sites.acquire()
	if a == nil {
		return nil, i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	return a.gateways.Snapshot(), nil
}

func (r *Runtime) openSavedSite(ctx context.Context, peer, slug string) (peerhttp.RemoteSite, error) {
	a := r.sites.acquire()
	if a == nil {
		return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	return a.gateways.OpenSaved(ctx, peer, slug)
}

func (r *Runtime) retireSavedSite(id string) {
	a := r.sites.acquire()
	if a == nil {
		return
	}
	defer a.requests.Done()
	a.gateways.DropSaved(id)
	a.copies.Stop(id)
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
// listener. Links supplies its secured peer after contact or Square validation.
func (r *Runtime) PeerSiteHTTP(w http.ResponseWriter, request *http.Request) {
	a := r.sites.acquire()
	if a == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithCancel(request.Context())
	stop := context.AfterFunc(a.ctx, cancel)
	release := sync.OnceFunc(func() { stop(); cancel(); a.requests.Done() })
	if response, ok := w.(*peerhttp.Response); ok {
		// The native writer may still own a queued response after this callback
		// returns. Keep the exact invocation and its context until wire cleanup.
		previous := response.Release
		response.Release = func() {
			release()
			if previous != nil {
				previous()
			}
		}
	} else {
		defer release()
	}
	if strings.HasPrefix(request.URL.Path, squares.CopyFindPrefix) {
		a.copies.ServeFindSquareHTTP(w, request.WithContext(ctx))
		return
	}
	if strings.HasPrefix(request.URL.Path, squares.CopyPrefix) {
		a.copies.ServeSquareHTTP(w, request.WithContext(ctx))
		return
	}
	if request.URL.Path == snapshot.CopiesPath || strings.HasPrefix(request.URL.Path, snapshot.CopiesPath+"/") {
		a.copies.ServeHTTP(w, request.WithContext(ctx))
		return
	}
	a.backend.PeerHTTP(w, request.WithContext(ctx))
}
