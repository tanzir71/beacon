package app

import (
	"context"
	"errors"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

type publicKeep struct {
	site    *squares.Site
	copy    *squares.Copy
	access  squares.Access
	listing string
	expires int64
	prepare func(context.Context, string, string) error
}

func (p *publicKeep) download(ctx context.Context, store *snapshot.Store, provider string, roundTrip snapshot.RoundTrip, progress func(snapshot.Progress)) (snapshot.SavedSite, error) {
	ctx, release, err := p.access.Acquire(ctx)
	if err != nil {
		return snapshot.SavedSite{}, err
	}
	defer release()
	if err = p.prepare(ctx, provider, p.access.Scope()); err != nil {
		return snapshot.SavedSite{}, errors.Join(snapshot.ErrTransferUnavailable, err)
	}
	if p.copy != nil {
		return store.DownloadSquareCopy(ctx, provider, *p.copy, roundTrip, progress)
	}
	return store.DownloadSquareSite(ctx, provider, *p.site, roundTrip, progress)
}
func (r *Runtime) keepSquareListing(ctx context.Context, id string) (snapshot.KeepJob, error) {
	if r.saved == nil || r.squareSites.ResolveListing == nil || r.squareSites.Prepare == nil {
		return snapshot.KeepJob{}, snapshot.ErrMissing
	}
	post, access, err := r.squareSites.ResolveListing(ctx, id)
	if err != nil {
		return snapshot.KeepJob{}, err
	}
	if post.Author == r.saved.options.Identity.NostrPublicKey().Hex() {
		return snapshot.KeepJob{}, snapshot.ErrInvalid
	}
	if !access.Allowed() {
		return snapshot.KeepJob{}, snapshot.ErrMissing
	}
	public := &publicKeep{site: post.Site, copy: post.Copy, access: access, listing: id, prepare: r.squareSites.Prepare}
	peer, slug := post.Author, ""
	var offer *snapshot.Offer
	if post.Copy != nil {
		converted, err := snapshot.SquareOffer(*post.Copy)
		if err != nil {
			return snapshot.KeepJob{}, err
		}
		offer = &converted
		peer = post.Copy.Signer
		slug = post.Copy.Slug
		public.expires = post.Copy.ExpiresAt
	} else if post.Site != nil && post.Site.Type == "static" {
		slug = post.Site.Slug
		public.expires = post.Site.ExpiresAt
	} else {
		return snapshot.KeepJob{}, snapshot.ErrInvalid
	}
	return r.saved.beginKeep(ctx, post.Author, peer, slug, offer, public, nil)
}
func (r *Runtime) sharedSquareCopies(ctx context.Context) ([]squares.SharedCopy, error) {
	a := r.sites.acquire()
	if a == nil {
		return nil, snapshot.ErrMissing
	}
	defer a.requests.Done()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return a.copies.Squares(), nil
}
func (r *Runtime) shareSquareCopy(ctx context.Context, id, scope string, confirmed bool) (squares.Post, error) {
	if !confirmed {
		return squares.Post{}, i18n.Errorf("sites.squareCopyConsent")
	}
	if r.squareSites.Access == nil || r.squareSites.Publish == nil {
		return squares.Post{}, snapshot.ErrMissing
	}
	a := r.sites.acquire()
	if a == nil {
		return squares.Post{}, snapshot.ErrMissing
	}
	defer a.requests.Done()
	access, err := r.squareSites.Access(ctx, scope, "")
	if err != nil {
		return squares.Post{}, err
	}
	ctx, release, err := access.Acquire(ctx)
	if err != nil {
		return squares.Post{}, err
	}
	defer release()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.ctx, cancel)
	defer func() { stop(); cancel() }()
	c, err := a.copies.StageSquare(ctx, id, scope, access, true)
	if err != nil {
		return squares.Post{}, err
	}
	active := false
	defer func() {
		if !active {
			a.copies.StopSquare(id, scope, c.Nonce)
		}
	}()
	body, err := c.Body()
	if err != nil {
		return squares.Post{}, err
	}
	post, err := r.squareSites.Publish(ctx, scope, body)
	if err != nil {
		return squares.Post{}, err
	}
	if err = a.copies.ActivateSquare(ctx, c, post.ID); err != nil {
		return squares.Post{}, err
	}
	active = true
	return post, nil
}
func (r *Runtime) stopSquareCopy(ctx context.Context, id, scope string) error {
	if !snapshot.ValidHash(id) || !squares.ValidScope(scope) {
		return snapshot.ErrInvalid
	}
	a := r.sites.acquire()
	if a == nil {
		return snapshot.ErrMissing
	}
	defer a.requests.Done()
	a.copies.StopSquare(id, scope, "")
	return ctx.Err()
}
