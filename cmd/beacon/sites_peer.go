package main

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

func (p *peerRuntime) servePeerHTTP(ctx context.Context, secured string, w http.ResponseWriter, request *http.Request) {
	if strings.HasPrefix(request.URL.Path, events.AttachmentPrefix) {
		p.events.ServeAttachment(ctx, secured, w, request)
		return
	}
	// File access proofs belong only to the file owner, never to Sites or other
	// forwarded application handlers.
	request.Header.Del(events.AttachmentAccessHeader)
	if request.URL.Path == squares.Endpoint {
		p.serveSquareExchange(ctx, secured, w, request)
		return
	}
	if strings.HasPrefix(request.URL.Path, squares.SitePrefix) || strings.HasPrefix(request.URL.Path, squares.SnapshotPrefix) || strings.HasPrefix(request.URL.Path, squares.CopyPrefix) || strings.HasPrefix(request.URL.Path, squares.CopyFindPrefix) {
		parse := squares.ParseSitePath
		if strings.HasPrefix(request.URL.Path, squares.SnapshotPrefix) {
			parse = squares.ParseSnapshotPath
		} else if strings.HasPrefix(request.URL.Path, squares.CopyPrefix) {
			parse = squares.ParseCopyPath
		}
		scope, _, _, _, valid := parse(request.URL.Path)
		if strings.HasPrefix(request.URL.Path, squares.CopyFindPrefix) {
			scope, _, _, valid = squares.ParseCopyFindPath(request.URL.Path)
		}
		if !valid || p.siteHTTP == nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		access, err := p.events.SquareAccess(ctx, scope, secured)
		if err != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		ctx, release, err := access.Acquire(ctx)
		if err != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if response, ok := w.(*peerhttp.Response); ok {
			response.Release = release
			response.Owner = ctx
		} else {
			defer release()
		}
		p.siteHTTP.ServeHTTP(w, request.WithContext(ctx))
		return
	}
	accepted, err := p.contacts.Accepted(ctx, secured)
	if err != nil || !accepted {
		http.Error(w, i18n.Text(i18n.Select(request), "sites.peerDenied"), http.StatusForbidden)
		return
	}
	if p.siteHTTP == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	p.siteHTTP.ServeHTTP(w, request)
}

func (p *peerRuntime) prepareSquareSite(ctx context.Context, author, scope string) error {
	state, err := p.events.Squares(ctx, "")
	if err != nil {
		return err
	}
	response, err := p.exchangeSquare(ctx, author, squares.Exchange{Domain: squares.Domain, Scopes: state.Scopes})
	if err != nil {
		return err
	}
	for _, joined := range response.Scopes {
		if joined == scope {
			return nil
		}
	}
	return i18n.Errorf("sites.peerUnavailable")
}

func validatePeerLauncher(site peerhttp.RemoteSite, peer, slug string) error {
	u, err := url.Parse(site.LauncherURL)
	available := site.Live || site.Saved && snapshot.ValidHash(site.SavedID) && site.SavedAt > 0
	if err != nil || site.Peer != peer || site.Slug != slug || !available || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil || u.Path != "/_beacon/launch" || u.RawPath != "" || u.RawQuery != "" || u.Fragment != "" || u.String() != site.LauncherURL {
		return i18n.Errorf("sites.peerUnavailable")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 7400 || port > 7999 {
		return i18n.Errorf("sites.peerUnavailable")
	}
	if site.GatewayURL != "http://"+u.Host+"/" {
		return i18n.Errorf("sites.peerUnavailable")
	}
	return nil
}

func (p *peerRuntime) sitePeerConnected(public string) bool {
	for _, peer := range p.links.PrivatePeerFamilies(time.Minute) {
		if peer.NostrPublicKey == public {
			return true
		}
	}
	return false
}

func (p *peerRuntime) siteRoundTrip(ctx context.Context, public string, request *http.Request) (*http.Response, error) {
	return p.links.RoundTripSiteHTTP(ctx, public, request)
}
