package main

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

// The local API returns an origin only when proved, or an owned fallback job.
// Long transfers remain explicit JSON progress when this bounded command ends.
func (api *localAPI) openSiteResult(ctx context.Context, path string, payload any) (snapshot.OpenResult, error) {
	var raw json.RawMessage
	if err := api.postJSONStatus(ctx, path, payload, &raw, http.StatusOK, http.StatusAccepted); err != nil {
		return snapshot.OpenResult{}, err
	}
	var site peerhttp.RemoteSite
	if json.Unmarshal(raw, &site) == nil && site.GatewayURL != "" {
		return snapshot.OpenResult{Site: &site}, nil
	}
	var initial snapshot.KeepJob
	if json.Unmarshal(raw, &initial) != nil || !canonicalDrillJobID(initial.ID) || !initial.Automatic || !squares.ValidPublic(initial.Peer) || !squares.ValidSlug(initial.Slug) {
		return snapshot.OpenResult{}, snapshot.ErrInvalid
	}
	job := initial
	for {
		if ctx.Err() != nil {
			return snapshot.OpenResult{Job: &job}, nil
		}
		var state snapshot.KeptState
		err := api.get(ctx, "/_beacon/api/sites/peers/saved", &state)
		if err != nil {
			if ctx.Err() != nil {
				return snapshot.OpenResult{Job: &job}, nil
			}
			return snapshot.OpenResult{}, err
		}
		if state.Job == nil || state.Job.ID != initial.ID || state.Job.Peer != initial.Peer || state.Job.Slug != initial.Slug {
			return snapshot.OpenResult{}, snapshot.ErrMissing
		}
		job = *state.Job
		switch job.State {
		case "completed":
			if err := api.postJSON(ctx, "/_beacon/api/sites/peers/open-copy", map[string]string{"peer": job.Peer, "slug": job.Slug}, &site); err != nil {
				if ctx.Err() != nil {
					return snapshot.OpenResult{Job: &job}, nil
				}
				return snapshot.OpenResult{}, err
			}
			if !site.Saved || site.Live || validatePeerLauncher(site, job.Peer, job.Slug) != nil {
				return snapshot.OpenResult{}, snapshot.ErrInvalid
			}
			if initial.Scope != "" {
				site.Scope = initial.Scope
				site.Listing = initial.Listing
			}
			return snapshot.OpenResult{Site: &site}, nil
		case "failed":
			return snapshot.OpenResult{}, i18n.Errorf("sites.savedFallbackUnavailable")
		case "canceled":
			return snapshot.OpenResult{}, i18n.Errorf("sites.savedFallbackCanceled")
		}
		timer := time.NewTimer(250 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return snapshot.OpenResult{Job: &job}, nil
		case <-timer.C:
		}
	}
}
