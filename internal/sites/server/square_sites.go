package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/squares"
)

type SquareSite = squares.SharedSite
type squareSiteGrant struct {
	*peerSiteGrant
	site   squares.Site
	postID string
	active bool
}

func squareKey(scope, slug string) string { return scope + "/" + slug }

// Stage publishes no access. Only activation after the signed announcement is
// admitted can expose this exact source/scope/nonce, for this membership lease.
func (s *Server) StageSquareSite(ctx context.Context, slug, scope string, access squares.Access, confirmed bool) (squares.Site, error) {
	if !confirmed {
		return squares.Site{}, i18n.Errorf("sites.squareConsent")
	}
	if !squares.ValidScope(scope) || !squares.ValidSlug(slug) || access == nil || access.Scope() != scope || !access.Allowed() || access.Context().Err() != nil || ctx.Err() != nil {
		return squares.Site{}, i18n.Errorf("sites.peerUnavailable")
	}
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	current := s.snapshot.Load()
	if current == nil {
		return squares.Site{}, i18n.Errorf("sites.peerUnavailable")
	}
	mount, found := current.mounts[slug]
	if !found || mount.Handler == nil {
		return squares.Site{}, i18n.Errorf("sites.peerUnavailable")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return squares.Site{}, err
	}
	name := []rune(mount.App.Name)
	if len(name) > 120 {
		name = name[:120]
	}
	site := squares.Site{Domain: squares.SiteDomain, Scope: scope, Slug: slug, Name: string(name), Type: string(mount.App.Kind), Nonce: hex.EncodeToString(nonce[:]), ExpiresAt: time.Now().Add(squares.Lifetime).Unix()}
	if !site.Valid() {
		return squares.Site{}, squares.ErrPost
	}
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	if s.peerClosed {
		return squares.Site{}, i18n.Errorf("sites.peerUnavailable")
	}
	if s.squareGrants == nil {
		s.squareGrants = make(map[string]*squareSiteGrant)
	}
	for key, grant := range s.squareGrants {
		if grant.ctx.Err() != nil {
			grant.cancel()
			delete(s.squareGrants, key)
		}
	}
	key := squareKey(scope, slug)
	if s.squareGrants[key] == nil && len(s.squareGrants) >= policy.MaxPeers {
		return squares.Site{}, i18n.Errorf("sites.peerBusy")
	}
	if old := s.squareGrants[key]; old != nil {
		old.cancel()
	}
	grantCtx, cancel := context.WithDeadline(access.Context(), time.Unix(site.ExpiresAt, 0))
	s.squareGrants[key] = &squareSiteGrant{peerSiteGrant: &peerSiteGrant{path: mount.App.Path, visibility: mount.App.Visibility, kind: mount.App.Kind, ctx: grantCtx, cancel: cancel}, site: site}
	return site, nil
}

func (s *Server) ActivateSquareSite(ctx context.Context, site squares.Site, postID string) error {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	current := s.snapshot.Load()
	grant := s.squareGrants[squareKey(site.Scope, site.Slug)]
	if s.peerClosed || current == nil || grant == nil || grant.site != site || !grant.matches(current.mounts[site.Slug]) || ctx.Err() != nil || len(postID) != 64 {
		return i18n.Errorf("sites.peerUnavailable")
	}
	grant.active = true
	grant.postID = postID
	return nil
}

func (s *Server) StopSquareSite(_ context.Context, slug, scope, nonce string) error {
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	key := squareKey(scope, slug)
	if grant := s.squareGrants[key]; grant != nil && (nonce == "" || grant.site.Nonce == nonce) {
		grant.cancel()
		delete(s.squareGrants, key)
	}
	return nil
}

func (s *Server) SharedSquareSites(ctx context.Context) ([]SquareSite, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	current := s.snapshot.Load()
	result := []SquareSite{}
	if current == nil {
		return result, nil
	}
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	for key, grant := range s.squareGrants {
		if !grant.matches(current.mounts[grant.site.Slug]) {
			grant.cancel()
			delete(s.squareGrants, key)
			continue
		}
		if grant.active {
			result = append(result, SquareSite{grant.site, grant.postID})
		}
	}
	slices.SortFunc(result, func(a, b SquareSite) int {
		return strings.Compare(squareKey(a.Scope, a.Slug), squareKey(b.Scope, b.Slug))
	})
	return result, nil
}

func (s *Server) squareHTTP(w http.ResponseWriter, r *http.Request) {
	scope, nonce, slug, remainder, valid := squares.ParseSitePath(r.URL.Path)
	if !valid || !peerhttp.ValidPath(r.URL.Path) || peerhttp.WorkerRequest(r.Header) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	current := s.snapshot.Load()
	if current == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	mount, found := current.mounts[slug]
	s.peerMu.Lock()
	grant := s.squareGrants[squareKey(scope, slug)]
	allowed := found && grant != nil && grant.active && grant.site.Nonce == nonce && grant.matches(mount)
	s.peerMu.Unlock()
	if !allowed {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if response, ok := w.(*peerhttp.Response); ok {
		if response.EnableSite(grant.ctx) != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
	}
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(grant.ctx, cancel)
	defer func() { stop(); cancel() }()
	if ctx.Err() != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	request := r.Clone(peerhttp.SiteContext(ctx))
	request.URL.Path, request.URL.RawPath = "/"+remainder, ""
	peerhttp.StripRequest(request.Header)
	mount.Handler.ServeHTTP(w, request)
}
