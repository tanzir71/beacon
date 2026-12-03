package app

import (
	"context"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/squares"
)

type SquareSiteOptions struct {
	Access         func(context.Context, string, string) (squares.Access, error)
	Publish        func(context.Context, string, string) (squares.Post, error)
	Resolve        func(context.Context, string) (string, squares.Site, squares.Access, error)
	ResolveListing func(context.Context, string) (squares.Post, squares.Access, error)
	CopyCandidates func(context.Context, string, string, string) ([]squares.Post, error)
	CopyAccess     func(context.Context, string, string) (squares.Access, error)
	Prepare        func(context.Context, string, string) error
}

func (r *Runtime) sharedSquareSites(ctx context.Context) ([]beaconr.SquareSite, error) {
	a := r.sites.acquire()
	if a == nil {
		return nil, i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	return a.backend.SharedSquareSites(ctx)
}

func (r *Runtime) shareSquareSite(ctx context.Context, slug, scope string, confirmed bool) (squares.Post, error) {
	if !confirmed {
		return squares.Post{}, i18n.Errorf("sites.squareConsent")
	}
	if r.squareSites.Access == nil || r.squareSites.Publish == nil {
		return squares.Post{}, i18n.Errorf("sites.peerUnavailable")
	}
	a := r.sites.acquire()
	if a == nil {
		return squares.Post{}, i18n.Errorf("sites.peerUnavailable")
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
	site, err := a.backend.StageSquareSite(ctx, slug, scope, access, true)
	if err != nil {
		return squares.Post{}, err
	}
	activated := false
	defer func() {
		if !activated {
			_ = a.backend.StopSquareSite(context.Background(), slug, scope, site.Nonce)
		}
	}()
	body, err := site.Body()
	if err != nil {
		return squares.Post{}, err
	}
	post, err := r.squareSites.Publish(ctx, scope, body)
	if err != nil {
		return squares.Post{}, err
	}
	if err = a.backend.ActivateSquareSite(ctx, site, post.ID); err != nil {
		return squares.Post{}, err
	}
	activated = true
	return post, nil
}

func (r *Runtime) stopSquareSite(ctx context.Context, slug, scope string) error {
	if !squares.ValidScope(scope) || !squares.ValidSlug(slug) {
		return squares.ErrScope
	}
	a := r.sites.acquire()
	if a == nil {
		return i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	return a.backend.StopSquareSite(ctx, slug, scope, "")
}

func (r *Runtime) openSquareSite(ctx context.Context, id string) (peerhttp.RemoteSite, error) {
	if r.squareSites.Resolve == nil || r.squareSites.Prepare == nil {
		return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerUnavailable")
	}
	a := r.sites.acquire()
	if a == nil {
		return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerUnavailable")
	}
	defer a.requests.Done()
	peer, site, access, err := r.squareSites.Resolve(ctx, id)
	if err != nil {
		return peerhttp.RemoteSite{}, err
	}
	ctx, release, err := access.Acquire(ctx)
	if err != nil {
		return peerhttp.RemoteSite{}, err
	}
	defer release()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.ctx, cancel)
	defer func() { stop(); cancel() }()
	if err = r.squareSites.Prepare(ctx, peer, site.Scope); err != nil {
		return peerhttp.RemoteSite{}, err
	}
	return a.gateways.OpenSquare(ctx, peer, id, site, access)
}
