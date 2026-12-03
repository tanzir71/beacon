package gateway

import (
	"context"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/squares"
)

// A public listing gets a distinct browser origin for its exact scope/nonce.
// It cannot inherit a contact grant or fall back to a contact's saved copy.
func (m *Manager) OpenSquare(ctx context.Context, peer, id string, site squares.Site, access squares.Access) (peerhttp.RemoteSite, error) {
	if !validPeer(peer) || !validPeer(id) || !site.Valid() || site.ExpiresAt <= time.Now().Unix() || access == nil || access.Scope() != site.Scope || !access.Allowed() {
		return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerUnavailable")
	}
	ctx, release, err := m.begin(ctx)
	if err != nil {
		return peerhttp.RemoteSite{}, err
	}
	defer release()
	entryKey := key(peer, site.Slug) + "/square/" + site.Scope + "/" + site.Nonce
	m.mu.Lock()
	existing := m.entries[entryKey]
	if existing != nil && existing.scopeCtx.Err() != nil {
		delete(m.entries, entryKey)
	}
	m.mu.Unlock()
	if existing != nil {
		if existing.scopeCtx.Err() == nil {
			if !m.probe(ctx, existing) {
				return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerUnavailable")
			}
			return m.fact(existing), nil
		}
		existing.close()
	}
	scopeCtx, cancel := context.WithDeadline(access.Context(), time.Unix(site.ExpiresAt, 0))
	provisional := &entry{RemoteSite: peerhttp.RemoteSite{Peer: peer, Site: peerhttp.Site{Slug: site.Slug, Name: site.Name, Type: site.Type}, Scope: site.Scope, Listing: id}, square: &site, access: access, scopeCtx: scopeCtx, cancelScope: cancel}
	result, err := m.bind(ctx, provisional, entryKey, true)
	if err != nil || result.GatewayURL != provisional.GatewayURL {
		cancel()
	}
	return result, err
}
