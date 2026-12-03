package main

import (
	"context"
	"net/http"

	"github.com/tanzir71/beacon/internal/i18n"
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
