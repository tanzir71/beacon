package main

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	peerlinks "github.com/tanzir71/beacon/internal/links"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
)

func (p *peerRuntime) servePeerHTTP(ctx context.Context, secured string, w http.ResponseWriter, request *http.Request) {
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

func validatePeerLauncher(site peerhttp.RemoteSite, peer, slug string) error {
	u, err := url.Parse(site.LauncherURL)
	if err != nil || site.Peer != peer || site.Slug != slug || !site.Live || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil || u.Path != "/_beacon/launch" || u.RawPath != "" || u.RawQuery != "" || u.Fragment != "" || u.String() != site.LauncherURL {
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
	available := make(map[string]bool)
	for _, peer := range p.links.PrivatePeerFamilies(time.Minute) {
		if peer.NostrPublicKey == public {
			available[peer.Family] = true
		}
	}
	for _, family := range []string{"beacon", "internet"} {
		if !available[family] {
			continue
		}
		response, err := p.links.RoundTripPeerHTTP(ctx, family, public, request)
		if err == nil {
			return response, nil
		}
		// Never replay a form mutation after an ambiguous partial exchange.
		if request.Method != http.MethodGet && request.Method != http.MethodHead {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, peerlinks.ErrPeerUnavailable
}
