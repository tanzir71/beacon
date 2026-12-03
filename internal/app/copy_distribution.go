package app

import (
	"context"

	"github.com/tanzir71/beacon/internal/sites/snapshot"
)

func (r *Runtime) sharedCopies(ctx context.Context) (snapshot.Offers, error) {
	a := r.sites.acquire()
	if a == nil {
		return snapshot.Offers{}, snapshot.ErrMissing
	}
	defer a.requests.Done()
	if ctx.Err() != nil {
		return snapshot.Offers{}, ctx.Err()
	}
	return a.copies.Local(), nil
}
func (r *Runtime) shareCopy(ctx context.Context, id string, confirmed bool) (snapshot.Offer, error) {
	a := r.sites.acquire()
	if a == nil {
		return snapshot.Offer{}, snapshot.ErrMissing
	}
	defer a.requests.Done()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.ctx, cancel)
	defer func() { stop(); cancel() }()
	return a.copies.Share(ctx, id, confirmed)
}
func (r *Runtime) stopCopy(ctx context.Context, id string) error {
	if !snapshot.ValidHash(id) {
		return snapshot.ErrInvalid
	}
	a := r.sites.acquire()
	if a == nil {
		return snapshot.ErrMissing
	}
	defer a.requests.Done()
	a.copies.StopContact(id)
	return ctx.Err()
}
func (r *Runtime) readCopyOffers(ctx context.Context, provider, after, exact string) (snapshot.Offers, error) {
	if r.saved == nil || !snapshot.ValidHash(provider) {
		return snapshot.Offers{}, snapshot.ErrInvalid
	}
	accepted, err := r.saved.contact(ctx, provider)
	if err != nil || !accepted {
		return snapshot.Offers{}, snapshot.ErrMissing
	}
	a := r.sites.acquire()
	if a == nil {
		return snapshot.Offers{}, snapshot.ErrMissing
	}
	defer a.requests.Done()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.ctx, cancel)
	defer func() { stop(); cancel() }()
	return snapshot.ReadOffers(ctx, provider, after, exact, r.sites.peerSites.RoundTrip)
}
func (r *Runtime) remoteCopies(ctx context.Context, provider, after string) (snapshot.Offers, error) {
	return r.readCopyOffers(ctx, provider, after, "")
}
func (r *Runtime) keepCopyFrom(ctx context.Context, provider, id string) (snapshot.KeepJob, error) {
	if !snapshot.ValidHash(id) {
		return snapshot.KeepJob{}, snapshot.ErrInvalid
	}
	list, err := r.readCopyOffers(ctx, provider, "", id)
	if err != nil {
		return snapshot.KeepJob{}, err
	}
	if len(list.Copies) != 1 || list.Copies[0].ID != id {
		return snapshot.KeepJob{}, snapshot.ErrMissing
	}
	return r.saved.keepOffer(ctx, provider, list.Copies[0])
}
