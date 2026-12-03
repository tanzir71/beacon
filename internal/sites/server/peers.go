package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/sites/app"
	"github.com/tanzir71/beacon/internal/sites/router"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	"github.com/tanzir71/beacon/internal/squares"
)

type peerSiteGrant struct {
	path, visibility string
	kind             app.Kind
	ctx              context.Context
	cancel           context.CancelFunc
	publication      *sitePublication
}

func (g *peerSiteGrant) matches(mount router.Mount) bool {
	return g != nil && g.ctx.Err() == nil && mount.Handler != nil && g.path == mount.App.Path && g.kind == mount.App.Kind && g.visibility == mount.App.Visibility
}

func (s *Server) SharePeerSite(ctx context.Context, slug string, confirmed bool) error {
	if !confirmed {
		return i18n.Errorf("sites.peerConsent")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	current := s.snapshot.Load()
	if current == nil || slug == "" || scanner.Slug(slug) != slug {
		return i18n.Errorf("sites.peerUnavailable")
	}
	mount, found := current.mounts[slug]
	if !found || mount.Handler == nil {
		return i18n.Errorf("sites.peerUnavailable")
	}
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	if s.peerClosed {
		return i18n.Errorf("sites.peerUnavailable")
	}
	if s.peerGrants[slug].matches(mount) {
		return nil
	}
	if s.peerGrants == nil {
		s.peerGrants = make(map[string]*peerSiteGrant)
	}
	if old := s.peerGrants[slug]; old != nil {
		old.cancel()
	}
	grantCtx, cancel := context.WithCancel(context.Background())
	s.peerGrants[slug] = &peerSiteGrant{path: mount.App.Path, visibility: mount.App.Visibility, kind: mount.App.Kind, ctx: grantCtx, cancel: cancel}
	return nil
}

func (s *Server) UnsharePeerSite(_ context.Context, slug string) error {
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	if grant := s.peerGrants[slug]; grant != nil {
		grant.cancel()
		delete(s.peerGrants, slug)
	}
	return nil
}

func (s *Server) retirePeerGrants(mounts map[string]router.Mount) {
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	for key, grant := range s.squareGrants {
		if !grant.matches(mounts[grant.site.Slug]) {
			grant.cancel()
			delete(s.squareGrants, key)
		}
	}
	for slug, grant := range s.peerGrants {
		if !grant.matches(mounts[slug]) {
			grant.cancel()
			delete(s.peerGrants, slug)
		}
	}
}

// SharedPeerSites snapshots only current grants, with no filesystem information.
func (s *Server) SharedPeerSites(ctx context.Context) ([]peerhttp.Site, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	current := s.snapshot.Load()
	result := []peerhttp.Site{}
	if current == nil {
		return result, nil
	}
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	for slug, mount := range current.mounts {
		if !s.peerGrants[slug].matches(mount) {
			continue
		}
		name := []rune(mount.App.Name)
		if len(name) > 120 {
			name = name[:120]
		}
		result = append(result, peerhttp.Site{Slug: slug, Name: string(name), Type: string(mount.App.Kind)})
	}
	slices.SortFunc(result, func(a, b peerhttp.Site) int { return strings.Compare(a.Slug, b.Slug) })
	return result, nil
}

// PeerHTTP is called only by the secured contact or Square boundary, never the
// app's HTTP router. It mounts only the corresponding exact session grant.
func (s *Server) PeerHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, squares.SnapshotPrefix) {
		s.squareSnapshotHTTP(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, squares.SitePrefix) {
		s.squareHTTP(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/_beacon/snapshots/") {
		s.peerSnapshotHTTP(w, r)
		return
	}
	if r.URL.Path == "/_beacon/sites" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		query, queryErr := url.ParseQuery(r.URL.RawQuery)
		after := query.Get("after")
		exact := query.Get("site")
		if queryErr != nil || len(query) > 1 || len(query) == 1 && len(query["after"]) != 1 && len(query["site"]) != 1 || len(after) > 512 || len(exact) > 512 || !utf8.ValidString(after+exact) || after != "" && scanner.Slug(after) != after || exact != "" && scanner.Slug(exact) != exact {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		sites, err := s.SharedPeerSites(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		page := peerhttp.Catalog{Sites: []peerhttp.Site{}}
		for _, site := range sites {
			if exact != "" && site.Slug != exact {
				continue
			}
			if site.Slug <= after {
				continue
			}
			if len(page.Sites) == peerhttp.CatalogPage {
				page.Next = page.Sites[len(page.Sites)-1].Slug
				break
			}
			page.Sites = append(page.Sites, site)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodHead {
			_ = json.NewEncoder(w).Encode(page)
		}
		return
	}
	if !peerhttp.ValidPath(r.URL.Path) || peerhttp.WorkerRequest(r.Header) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	slug, remainder, slash := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	current := s.snapshot.Load()
	if current == nil || slug == "" || scanner.Slug(slug) != slug {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	mount, found := current.mounts[slug]
	s.peerMu.Lock()
	grant := s.peerGrants[slug]
	allowed := found && grant.matches(mount)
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
	if !slash {
		w.Header().Set("Location", "/"+slug+"/")
		w.WriteHeader(http.StatusMovedPermanently)
		return
	}
	request := r.Clone(peerhttp.SiteContext(ctx))
	request.URL.Path, request.URL.RawPath = "/"+remainder, ""
	peerhttp.StripRequest(request.Header)
	mount.Handler.ServeHTTP(w, request)
}
