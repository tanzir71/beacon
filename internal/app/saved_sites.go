package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
)

// savedSites is a root-owned job/cache owner, not a fifth service. Constructors
// perform no I/O; default startup creates no unused cache or network request.
type savedSites struct {
	options        *BundleOptions
	roundTrip      snapshot.RoundTrip
	contact        func(context.Context, string) (bool, error)
	checkDirectory func() error
	ctx            context.Context
	mu             sync.Mutex
	closing        bool
	state          snapshot.KeptState
	err            error
	cancel         context.CancelFunc
	wg             sync.WaitGroup
	openGate       chan struct{}
	store          *snapshot.Store
	ready          atomic.Bool
	hasContent     atomic.Bool
	bad            map[string]bool
	forgetting     bool
	retire         func(string)
}

func newSavedSites(options *BundleOptions, roundTrip snapshot.RoundTrip, contact func(context.Context, string) (bool, error), check func() error) *savedSites {
	if options == nil || options.Identity == nil || roundTrip == nil || contact == nil {
		return nil
	}
	owned := *options
	return &savedSites{options: &owned, roundTrip: roundTrip, contact: contact, checkDirectory: check, openGate: make(chan struct{}, 1), state: snapshot.KeptState{Available: true, Sites: []snapshot.SavedSite{}, Pending: []snapshot.PendingSite{}}, bad: make(map[string]bool)}
}
func (s *savedSites) start(ctx context.Context) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.ctx = ctx
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		defer s.ready.Store(true)
		if _, err := os.Lstat(filepath.Join(s.options.Directory, "saved-sites.db")); errors.Is(err, os.ErrNotExist) {
			return
		}
		s.hasContent.Store(true)
		_ = s.refresh(ctx)
	}()
}
func (s *savedSites) lease(ctx context.Context) (context.Context, func(), error) {
	if s == nil {
		return nil, nil, snapshot.ErrMissing
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.ctx == nil || s.ctx.Err() != nil {
		return nil, nil, snapshot.ErrMissing
	}
	s.wg.Add(1)
	op, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	return op, func() { stop(); cancel(); s.wg.Done() }, nil
}
func (s *savedSites) open(ctx context.Context) (*snapshot.Store, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case s.openGate <- struct{}{}:
	}
	defer func() { <-s.openGate }()
	if s.store != nil {
		return s.store, nil
	}
	if err := s.checkDirectory(); err != nil {
		return nil, err
	}
	store, err := snapshot.OpenStore(ctx, s.ctx, s.options.Directory, s.options.Identity)
	if err != nil {
		return nil, err
	}
	s.store = store
	s.hasContent.Store(true)
	return store, nil
}
func (s *savedSites) refresh(ctx context.Context) error {
	store, err := s.open(ctx)
	var sites []snapshot.SavedSite
	var pending []snapshot.PendingSite
	if err == nil {
		sites, err = store.List(ctx)
	}
	if err == nil {
		pending, err = store.Pending(ctx)
	}
	s.mu.Lock()
	s.err = err
	if err == nil {
		s.state.Sites = sites
		s.state.Pending = pending
	}
	s.mu.Unlock()
	return err
}
func (s *savedSites) status(context.Context) (snapshot.KeptState, error) {
	if s == nil {
		return snapshot.KeptState{Sites: []snapshot.SavedSite{}, Pending: []snapshot.PendingSite{}}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx == nil || s.ctx.Err() != nil || s.closing {
		return snapshot.KeptState{}, snapshot.ErrMissing
	}
	if s.err != nil {
		return snapshot.KeptState{}, snapshot.ErrInvalid
	}
	state := s.state
	state.Sites = append([]snapshot.SavedSite{}, state.Sites...)
	state.Pending = append([]snapshot.PendingSite{}, state.Pending...)
	for i := range state.Sites {
		if s.bad[state.Sites[i].ID] {
			state.Sites[i].Complete = false
		}
	}
	if state.Job != nil {
		job := *state.Job
		state.Job = &job
	}
	return state, nil
}
func (s *savedSites) keep(ctx context.Context, peer, slug string) (snapshot.KeepJob, error) {
	if s == nil || !snapshot.ValidHash(peer) || slug == "" || len(slug) > 512 || scanner.Slug(slug) != slug {
		return snapshot.KeepJob{}, snapshot.ErrInvalid
	}
	accepted, err := s.contact(ctx, peer)
	if err != nil || !accepted {
		return snapshot.KeepJob{}, i18n.Errorf("sites.savedUnavailable")
	}
	return s.beginKeep(ctx, peer, peer, slug, nil, nil, nil)
}

func (s *savedSites) keepOffer(ctx context.Context, provider string, offer snapshot.Offer) (snapshot.KeepJob, error) {
	if s == nil || !snapshot.ValidHash(provider) || !offer.Valid() {
		return snapshot.KeepJob{}, snapshot.ErrInvalid
	}
	accepted, err := s.contact(ctx, provider)
	if err != nil || !accepted {
		return snapshot.KeepJob{}, i18n.Errorf("sites.savedUnavailable")
	}
	return s.beginKeep(ctx, provider, offer.Signer, offer.Slug, &offer, nil, nil)
}

func (s *savedSites) beginKeep(ctx context.Context, provider, peer, slug string, offer *snapshot.Offer, public *publicKeep, search *copySearch) (snapshot.KeepJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.ctx == nil || s.ctx.Err() != nil {
		return snapshot.KeepJob{}, snapshot.ErrMissing
	}
	if s.cancel != nil || s.forgetting {
		return snapshot.KeepJob{}, ErrBundleBusy
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return snapshot.KeepJob{}, err
	}
	job := snapshot.KeepJob{ID: hex.EncodeToString(token[:]), Peer: peer, Slug: slug, State: "running", Phase: "capture"}
	if search != nil {
		job.Automatic = true
		job.Phase = "search"
	}
	if offer != nil {
		job.Provider = provider
		job.CopyID = offer.ID
	}
	work, cancel := context.WithCancel(s.ctx)
	if public != nil {
		job.Provider = provider
		job.Scope = public.access.Scope()
		job.Listing = public.listing
		deadline, expire := context.WithDeadline(work, time.Unix(public.expires, 0))
		stop := context.AfterFunc(public.access.Context(), cancel)
		parentCancel := cancel
		cancel = func() { stop(); expire(); parentCancel() }
		work = deadline
	}
	s.cancel = cancel
	s.state.Job = &job
	s.wg.Add(1)
	go s.run(work, cancel, job.ID, peer, slug, provider, offer, public, search)
	return job, nil
}
func (s *savedSites) run(ctx context.Context, cancel context.CancelFunc, id, peer, slug, provider string, offer *snapshot.Offer, public *publicKeep, search *copySearch) {
	defer s.wg.Done()
	defer cancel()
	err := func() (err error) {
		defer func() {
			if recover() != nil {
				err = snapshot.ErrInvalid
			}
		}()
		store, err := s.open(ctx)
		if err != nil {
			return err
		}
		var copy snapshot.SavedSite
		for step := 0; ; step++ {
			if public == nil && search == nil {
				accepted, contactErr := s.contact(ctx, provider)
				if contactErr != nil || !accepted {
					return i18n.Errorf("sites.savedUnavailable")
				}
			}
			progress := func(progress snapshot.Progress) {
				s.mu.Lock()
				s.state.Job.State = "running"
				s.state.Job.Phase = progress.Phase
				s.state.Job.CopyID = progress.ID
				s.state.Job.Done = progress.Done
				s.state.Job.Total = progress.Total
				s.mu.Unlock()
			}
			if search != nil {
				copy, err = search.download(ctx, s, store, progress)
			} else if public != nil {
				copy, err = public.download(ctx, store, provider, s.roundTrip, progress)
			} else if offer == nil {
				copy, err = store.Download(ctx, peer, slug, s.roundTrip, progress)
			} else {
				copy, err = store.DownloadCopy(ctx, provider, *offer, s.roundTrip, progress)
			}
			if !errors.Is(err, snapshot.ErrTransferUnavailable) || ctx.Err() != nil {
				break
			}
			s.mu.Lock()
			s.state.Job.State = "waiting"
			s.state.Job.Phase = "waiting"
			s.mu.Unlock()
			timer := time.NewTimer(policy.RetryDelay(step))
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		if err == nil {
			previous, listErr := store.List(ctx)
			if listErr != nil {
				return listErr
			}
			for _, old := range previous {
				if old.Peer == peer && old.Slug == slug && old.ID != copy.ID {
					// A keeper may offer an older signed version. Retain an already
					// newer local copy instead of silently replacing it with that one.
					if (offer != nil || search != nil) && (old.AsOf > copy.AsOf || old.AsOf == copy.AsOf && old.ID > copy.ID) {
						continue
					}
					if err := store.Forget(ctx, old.ID); err != nil {
						return err
					}
					s.mu.Lock()
					s.bad[old.ID] = true
					s.mu.Unlock()
					if s.retire != nil {
						s.retire(old.ID)
					}
				}
			}
			s.mu.Lock()
			s.state.Job.CopyID = copy.ID
			delete(s.bad, copy.ID)
			s.mu.Unlock()
		}
		return err
	}()
	if s.ctx.Err() == nil {
		if refreshErr := s.refresh(s.ctx); err == nil {
			err = refreshErr
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Job != nil && s.state.Job.ID == id {
		s.state.Job.State = "completed"
		if err != nil {
			s.state.Job.State = "failed"
			if errors.Is(err, context.Canceled) || ctx.Err() != nil || public != nil && public.access.Context().Err() != nil {
				s.state.Job.State = "canceled"
			}
		}
	}
	s.cancel = nil
}
func (s *savedSites) cancelJob(ctx context.Context, id string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if s == nil {
		return snapshot.ErrMissing
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Job == nil || s.state.Job.ID != id {
		return snapshot.ErrMissing
	}
	if s.cancel != nil {
		s.state.Job.State = "canceling"
		s.cancel()
	}
	return nil
}
func (s *savedSites) proof(ctx context.Context, peer, slug string) (snapshot.Verified, error) {
	ctx, release, err := s.lease(ctx)
	if err != nil {
		return snapshot.Verified{}, err
	}
	defer release()
	s.mu.Lock()
	var chosen snapshot.SavedSite
	for _, site := range s.state.Sites {
		if site.Peer == peer && site.Slug == slug && site.Complete && !s.bad[site.ID] && (site.AsOf > chosen.AsOf || site.AsOf == chosen.AsOf && site.ID > chosen.ID) {
			chosen = site
		}
	}
	s.mu.Unlock()
	if chosen.ID == "" {
		return snapshot.Verified{}, snapshot.ErrMissing
	}
	store, err := s.open(ctx)
	if err != nil {
		return snapshot.Verified{}, err
	}
	proof, err := store.Copy(ctx, chosen.ID)
	if err != nil {
		s.markBad(chosen.ID)
	}
	return proof, err
}
func (s *savedSites) has(peer, slug, id string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, site := range s.state.Sites {
		if site.ID == id && site.Peer == peer && site.Slug == slug && site.Complete && !s.bad[id] {
			return true
		}
	}
	return false
}

func (s *savedSites) proofID(ctx context.Context, id string) (snapshot.Verified, error) {
	ctx, release, err := s.lease(ctx)
	if err != nil {
		return snapshot.Verified{}, err
	}
	defer release()
	s.mu.Lock()
	found := false
	for _, site := range s.state.Sites {
		if site.ID == id && site.Complete && !s.bad[id] {
			found = true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		return snapshot.Verified{}, snapshot.ErrMissing
	}
	store, err := s.open(ctx)
	if err != nil {
		return snapshot.Verified{}, err
	}
	proof, err := store.Copy(ctx, id)
	if err != nil && ctx.Err() == nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		s.markBad(id)
	}
	return proof, err
}

func (s *savedSites) chunk(ctx context.Context, id, hash string) ([]byte, error) {
	ctx, release, err := s.lease(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	store, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	data, err := store.ReadChunk(ctx, id, hash)
	if err != nil && ctx.Err() == nil && !errors.Is(err, snapshot.ErrMissing) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		s.markBad(id)
	}
	return data, err
}
func (s *savedSites) markBad(id string) { s.mu.Lock(); s.bad[id] = true; s.mu.Unlock() }
func (s *savedSites) read(ctx context.Context, id, path string, offset int64, size int) ([]byte, error) {
	ctx, release, err := s.lease(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	store, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	data, err := store.ReadFile(ctx, id, path, offset, size)
	if err != nil {
		s.markBad(id)
	}
	return data, err
}
func (s *savedSites) forget(ctx context.Context, id string) error {
	return s.remove(ctx, func(store *snapshot.Store) error { return store.Forget(ctx, id) }, id, "", "")
}
func (s *savedSites) discard(ctx context.Context, peer, slug string) error {
	return s.remove(ctx, func(store *snapshot.Store) error { return store.DiscardIncoming(ctx, peer, slug) }, "", peer, slug)
}
func (s *savedSites) remove(ctx context.Context, action func(*snapshot.Store) error, id, peer, slug string) error {
	ctx, release, err := s.lease(ctx)
	if err != nil {
		return err
	}
	defer release()
	s.mu.Lock()
	busy := s.cancel != nil || s.forgetting
	if !busy {
		s.forgetting = true
	}
	s.mu.Unlock()
	if busy {
		return ErrBundleBusy
	}
	defer func() { s.mu.Lock(); s.forgetting = false; s.mu.Unlock() }()
	store, err := s.open(ctx)
	if err != nil {
		return err
	}
	if err := action(store); err != nil {
		return err
	}
	if id != "" {
		s.mu.Lock()
		s.bad[id] = true
		s.mu.Unlock()
		if s.retire != nil {
			s.retire(id)
		}
	}
	s.mu.Lock()
	if job := s.state.Job; job != nil && (id != "" && job.CopyID == id || peer != "" && job.Peer == peer && job.Slug == slug) {
		s.state.Job = nil
	}
	s.mu.Unlock()
	err = s.refresh(ctx)
	if err == nil {
		s.mu.Lock()
		delete(s.bad, id)
		s.mu.Unlock()
	}
	return err
}
func (s *savedSites) close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	s.closing = true
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	s.wg.Wait()
	s.openGate <- struct{}{}
	defer func() { <-s.openGate }()
	if s.store != nil {
		return s.store.Close()
	}
	return nil
}
