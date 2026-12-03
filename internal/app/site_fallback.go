package app

import (
	"context"
	"errors"
	"sort"

	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

const maxCopyProviders = 4

type copyTarget struct {
	provider string
	offer    snapshot.Offer
	public   *publicKeep
}
type copySearch struct {
	peer, slug    string
	find          func(context.Context) ([]copyTarget, error)
	hadCandidates bool
}

func (s *copySearch) download(ctx context.Context, saved *savedSites, store *snapshot.Store, progress func(snapshot.Progress)) (snapshot.SavedSite, error) {
	saved.mu.Lock()
	saved.state.Job.State = "running"
	saved.state.Job.Phase = "search"
	saved.mu.Unlock()
	targets, err := s.find(ctx)
	if err != nil {
		return snapshot.SavedSite{}, err
	}
	if len(targets) == 0 {
		if s.hadCandidates {
			return snapshot.SavedSite{}, snapshot.ErrTransferUnavailable
		}
		return snapshot.SavedSite{}, snapshot.ErrMissing
	}
	transient := false
	last := snapshot.ErrMissing
	for i, target := range targets {
		if i >= maxCopyProviders {
			break
		}
		if ctx.Err() != nil {
			return snapshot.SavedSite{}, ctx.Err()
		}
		if target.offer.Signer != s.peer || target.offer.Slug != s.slug || !target.offer.Valid() {
			continue
		}
		s.hadCandidates = true
		saved.mu.Lock()
		saved.state.Job.Provider = target.provider
		saved.state.Job.CopyID = target.offer.ID
		if target.public != nil {
			saved.state.Job.Listing = target.public.listing
		}
		saved.mu.Unlock()
		var copy snapshot.SavedSite
		if target.public != nil {
			copy, err = target.public.download(ctx, store, target.provider, saved.roundTrip, progress)
		} else {
			accepted, checkErr := saved.contact(ctx, target.provider)
			if checkErr != nil || !accepted {
				last = snapshot.ErrMissing
				continue
			}
			copy, err = store.DownloadCopy(ctx, target.provider, target.offer, saved.roundTrip, progress)
		}
		if err == nil {
			return copy, nil
		}
		last = err
		transient = transient || errors.Is(err, snapshot.ErrTransferUnavailable)
	}
	if transient {
		return snapshot.SavedSite{}, errors.Join(snapshot.ErrTransferUnavailable, last)
	}
	return snapshot.SavedSite{}, last
}

func (r *Runtime) connectedCopyProviders() []string {
	if r.siteProviders == nil {
		return nil
	}
	result := []string{}
	seen := map[string]bool{}
	for _, peer := range r.siteProviders() {
		if len(result) >= policy.MaxConnections {
			break
		}
		if !squares.ValidPublic(peer) || seen[peer] {
			continue
		}
		seen[peer] = true
		result = append(result, peer)
	}
	return result
}
func (r *Runtime) contactCopyTargets(ctx context.Context, peer, slug string) ([]copyTarget, error) {
	result := []copyTarget{}
	queries := 0
	for _, provider := range r.connectedCopyProviders() {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		accepted, err := r.saved.contact(ctx, provider)
		if err != nil || !accepted {
			continue
		}
		if queries >= maxCopyProviders {
			break
		}
		queries++
		offers, err := snapshot.FindOffers(ctx, provider, peer, slug, r.sites.peerSites.RoundTrip)
		if err != nil {
			continue
		}
		for _, o := range offers.Copies {
			result = append(result, copyTarget{provider: provider, offer: o})
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].offer.AsOf > result[j].offer.AsOf })
	return result, nil
}
func (r *Runtime) openAvailableSite(ctx context.Context, peer, slug string) (snapshot.OpenResult, error) {
	if !squares.ValidPublic(peer) || !squares.ValidSlug(slug) {
		return snapshot.OpenResult{}, snapshot.ErrInvalid
	}
	site, err := r.openRemoteSite(ctx, peer, slug)
	if err == nil {
		return snapshot.OpenResult{Site: &site}, nil
	}
	if ctx.Err() != nil || r.saved == nil || len(r.connectedCopyProviders()) == 0 {
		return snapshot.OpenResult{}, err
	}
	search := &copySearch{peer: peer, slug: slug, find: func(ctx context.Context) ([]copyTarget, error) { return r.contactCopyTargets(ctx, peer, slug) }}
	job, startErr := r.saved.beginKeep(ctx, "", peer, slug, nil, nil, search)
	if startErr != nil {
		return snapshot.OpenResult{}, startErr
	}
	return snapshot.OpenResult{Job: &job}, nil
}
func (r *Runtime) publicCopyTargets(ctx context.Context, source squares.Post) ([]copyTarget, error) {
	if r.squareSites.CopyCandidates == nil || r.squareSites.CopyAccess == nil {
		return nil, snapshot.ErrMissing
	}
	posts, err := r.squareSites.CopyCandidates(ctx, source.Scope, source.Author, source.Site.Slug)
	if err != nil {
		return nil, err
	}
	connected := r.connectedCopyProviders()
	allowed := map[string]bool{}
	for _, p := range connected {
		allowed[p] = true
	}
	ordered := []string{}
	seen := map[string]bool{}
	for _, post := range posts {
		if allowed[post.Author] && !seen[post.Author] {
			ordered = append(ordered, post.Author)
			seen[post.Author] = true
		}
	}
	for _, provider := range connected {
		if !seen[provider] {
			ordered = append(ordered, provider)
			seen[provider] = true
		}
	}
	targets := []copyTarget{}
	queries := 0
	for _, provider := range ordered {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		access, err := r.squareSites.CopyAccess(ctx, source.Scope, provider)
		if err != nil {
			continue
		}
		if queries >= maxCopyProviders {
			break
		}
		queries++
		current, findErr := func() (squares.SharedCopy, error) {
			op, release, err := access.Acquire(ctx)
			if err != nil {
				return squares.SharedCopy{}, err
			}
			defer release()
			if err = r.squareSites.Prepare(op, provider, source.Scope); err != nil {
				return squares.SharedCopy{}, err
			}
			return snapshot.FindSquareCopy(op, provider, source.Scope, source.Author, source.Site.Slug, r.sites.peerSites.RoundTrip)
		}()
		if findErr != nil {
			continue
		}
		o, err := snapshot.SquareOffer(current.Copy)
		if err != nil {
			continue
		}
		c := current.Copy
		p := &publicKeep{copy: &c, access: access, listing: current.PostID, expires: c.ExpiresAt, prepare: r.squareSites.Prepare}
		targets = append(targets, copyTarget{provider: provider, offer: o, public: p})
	}
	sort.SliceStable(targets, func(i, j int) bool { return targets[i].offer.AsOf > targets[j].offer.AsOf })
	return targets, nil
}
func (r *Runtime) openAvailableSquare(ctx context.Context, id string) (snapshot.OpenResult, error) {
	if r.squareSites.ResolveListing == nil {
		return snapshot.OpenResult{}, snapshot.ErrMissing
	}
	post, access, err := r.squareSites.ResolveListing(ctx, id)
	if err != nil || post.Site == nil {
		if err == nil {
			err = snapshot.ErrInvalid
		}
		return snapshot.OpenResult{}, err
	}
	site, liveErr := r.openSquareSite(ctx, id)
	if liveErr == nil {
		return snapshot.OpenResult{Site: &site}, nil
	}
	if ctx.Err() != nil {
		return snapshot.OpenResult{}, ctx.Err()
	}
	if local, err := r.openSavedSite(ctx, post.Author, post.Site.Slug); err == nil {
		local.Scope = post.Scope
		local.Listing = id
		return snapshot.OpenResult{Site: &local}, nil
	}
	if r.saved == nil || len(r.connectedCopyProviders()) == 0 {
		return snapshot.OpenResult{}, liveErr
	}
	guard := &publicKeep{site: post.Site, access: access, listing: id, expires: post.Site.ExpiresAt, prepare: r.squareSites.Prepare}
	search := &copySearch{peer: post.Author, slug: post.Site.Slug, find: func(ctx context.Context) ([]copyTarget, error) { return r.publicCopyTargets(ctx, post) }}
	job, err := r.saved.beginKeep(ctx, "", post.Author, post.Site.Slug, nil, guard, search)
	if err != nil {
		return snapshot.OpenResult{}, err
	}
	return snapshot.OpenResult{Job: &job}, nil
}
