package links

import (
	"bytes"
	"context"
	"net/netip"
	"slices"
	"sort"
	"sync"
	"time"
	"unicode/utf8"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/skip2/go-qrcode"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

var (
	// ErrContactsUnavailable means the Links contact-store scope is not ready.
	ErrContactsUnavailable = i18n.Errorf("contacts.errorUnavailable")
	// ErrContactsBusy means the bounded contact request queue is full.
	ErrContactsBusy = i18n.Errorf("contacts.errorBusy")
)

// ContactInfo is an explicitly accepted identity and local comparison evidence.
// It carries no network-reach or delivery assertion.
type ContactInfo struct {
	PublicKey    string
	PeerID       string
	Name         string
	VerifiedAt   int64
	ExpiresAt    int64
	SafetyNumber string
}

// ContactsService owns the durable address book within the Links service's
// lifecycle. Network policy can stop transport while this local owner stays ready.
type ContactsService struct {
	id              *identity.Identity
	path            string
	runMu           sync.Mutex
	mu              sync.Mutex
	active          *contactsScope
	changes         chan struct{}
	seedChanges     chan struct{}
	internetChanges chan struct{}
	resourceChanges chan struct{}
	incoming        map[string]bool // explicit actions in this app session; never persisted
	bundledDocument []byte
}

type contactsScope struct {
	ctx      context.Context
	book     *addressbook.Book
	slots    chan struct{}
	requests sync.WaitGroup
	bundled  []byte
}

// ContactsOption is configured by the trusted application root, never a request.
type ContactsOption func(*ContactsService)

// WithBundledInternetSeeds supplies compiled public data. Validation and storage
// belong to Run; construction still has no I/O or introduction authority.
func WithBundledInternetSeeds(document []byte) ContactsOption {
	copy := bytes.Clone(document)
	return func(s *ContactsService) { s.bundledDocument = bytes.Clone(copy) }
}

// NewContactsService performs no I/O. Run owns the trusted local state path.
func NewContactsService(id *identity.Identity, path string, options ...ContactsOption) *ContactsService {
	s := &ContactsService{id: id, path: path, changes: make(chan struct{}, 1), seedChanges: make(chan struct{}, 1), internetChanges: make(chan struct{}, 1), resourceChanges: make(chan struct{}, 1)}
	for _, option := range options {
		option(s)
	}
	return s
}

// Ready reports whether the store accepts operations, independently of transport.
func (s *ContactsService) Ready() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active != nil && s.active.ctx.Err() == nil
}

// Run opens and verifies the store, then joins all operations before closing it.
func (s *ContactsService) Run(ctx context.Context) (result error) {
	if !s.runMu.TryLock() {
		return i18n.Errorf("contacts.errorAlreadyRunning")
	}
	defer s.runMu.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	book, err := addressbook.OpenFor(ctx, ctx, s.path, s.id)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	var bundled []byte
	if s.bundledDocument != nil {
		bundled, _, err = addressbook.ReviewBundledInternetSeeds(s.bundledDocument, time.Now())
		if err == nil && bundled != nil {
			err = book.InstallBundledInternetSeeds(ctx, bundled, time.Now())
		}
		if err != nil {
			return i18n.Join(err, book.Close())
		}
	}
	a := &contactsScope{ctx: ctx, book: book, slots: make(chan struct{}, 16), bundled: bundled}
	s.mu.Lock()
	s.active = a
	s.mu.Unlock()
	s.routingChanged()
	s.seedsChanged()
	s.resourceSeedsChanged()
	defer func() {
		s.mu.Lock()
		s.active = nil
		cancel()
		s.mu.Unlock()
		a.requests.Wait()
		result = i18n.Join(result, book.Close())
	}()
	<-ctx.Done()
	return nil
}

func (s *ContactsService) acquire(ctx context.Context) (*addressbook.Book, context.Context, func(), error) {
	a, ctx, release, err := s.acquireScope(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	return a.book, ctx, release, nil
}

func (s *ContactsService) acquireScope(ctx context.Context) (*contactsScope, context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.active
	if a == nil || a.ctx.Err() != nil {
		return nil, nil, nil, ErrContactsUnavailable
	}
	select {
	case a.slots <- struct{}{}:
	default:
		return nil, nil, nil, ErrContactsBusy
	}
	a.requests.Add(1)
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.ctx, cancel)
	return a, ctx, func() { stop(); cancel(); <-a.slots; a.requests.Done() }, nil
}

// List returns accepted contacts, with expired addresses kept separate from trust.
func (s *ContactsService) List(ctx context.Context) ([]ContactInfo, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	contacts, err := book.Contacts(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]ContactInfo, 0, len(contacts))
	for _, c := range contacts {
		number, err := identity.SafetyNumber(s.id.NostrPublicKey().Hex(), c.Record.PublicKey)
		if err != nil {
			return nil, err
		}
		result = append(result, ContactInfo{PublicKey: c.Record.PublicKey, PeerID: c.Record.PeerID, Name: c.Petname, VerifiedAt: c.VerifiedAt, ExpiresAt: c.Record.ExpiresAt, SafetyNumber: number})
	}
	return result, nil
}

func (s *ContactsService) Accepted(ctx context.Context, public string) (bool, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return book.Accepted(ctx, public)
}

// CreateInvite captures current signed listener addresses without dialing them.
// The caller supplies only this installation's current public listener snapshot.
func (s *ContactsService) CreateInvite(ctx context.Context, addresses []string) (invite.Invitation, error) {
	_, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return invite.Invitation{}, err
	}
	defer release()
	if len(addresses) == 0 {
		return invite.Invitation{}, i18n.Errorf("contacts.errorNoAddresses")
	}
	now := time.Now()
	r := addressbook.Record{PublicKey: s.id.NostrPublicKey().Hex(), PeerID: s.id.PeerID().String(), Addresses: addresses, Roles: []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(24 * time.Hour).Unix()}
	wire, err := addressbook.Sign(ctx, s.id, r, now)
	if err != nil {
		return invite.Invitation{}, err
	}
	return s.qrInviteForRecord(wire, now)
}

// CreateInviteRecord encodes this Run owner's actual signed self publication;
// it neither restores a stored role nor signs an independent competing record.
func (s *ContactsService) CreateInviteRecord(ctx context.Context, wire []byte) (invite.Invitation, error) {
	_, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return invite.Invitation{}, err
	}
	defer release()
	if err := ctx.Err(); err != nil {
		return invite.Invitation{}, err
	}
	return s.qrInviteForRecord(wire, time.Now())
}

func (s *ContactsService) qrInviteForRecord(wire []byte, now time.Time) (invite.Invitation, error) {
	r, err := addressbook.Verify(wire, now)
	if err != nil {
		return invite.Invitation{}, err
	}
	if r.PublicKey != s.id.NostrPublicKey().Hex() || r.PeerID != s.id.PeerID().String() {
		return invite.Invitation{}, addressbook.ErrRecord
	}
	text, err := invite.EncodeQR(wire, now)
	if err != nil {
		return invite.Invitation{}, err
	}
	png, err := qrcode.Encode(text, qrcode.Medium, 640)
	if err != nil {
		return invite.Invitation{}, err
	}
	return invite.Invitation{Format: "qr", Text: text, ExpiresAt: r.ExpiresAt, PNG: png}, nil
}

// CreateSMSInvite signs one current direct listener endpoint and carries its
// complete existing event signature in one GSM7 message, without a lookup.
func (s *ContactsService) CreateSMSInvite(ctx context.Context, addresses []string) (invite.Invitation, error) {
	_, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return invite.Invitation{}, err
	}
	defer release()
	if len(addresses) == 0 {
		return invite.Invitation{}, i18n.Errorf("contacts.errorNoAddresses")
	}
	if len(addresses) > addressbook.MaxAddresses {
		return invite.Invitation{}, addressbook.ErrRecord
	}
	addresses = slices.Clone(addresses)
	sort.SliceStable(addresses, func(i, j int) bool { return smsAddressRank(addresses[i]) < smsAddressRank(addresses[j]) })
	now := time.Now()
	for _, addr := range addresses {
		if smsAddressRank(addr) >= 100 {
			continue
		}
		r := addressbook.Record{PublicKey: s.id.NostrPublicKey().Hex(), PeerID: s.id.PeerID().String(), Addresses: []string{addr}, Roles: []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(addressbook.MaxLifetime).Unix()}
		wire, err := addressbook.Sign(ctx, s.id, r, now)
		if err != nil {
			return invite.Invitation{}, err
		}
		text, err := invite.EncodeSMS(wire, now)
		if err != nil {
			return invite.Invitation{}, err
		}
		return invite.Invitation{Format: "sms", Text: text, ExpiresAt: r.ExpiresAt, Characters: utf8.RuneCountInString(text)}, nil
	}
	return invite.Invitation{}, addressbook.ErrCompact
}

func smsAddressRank(text string) int {
	if len(text) > 512 {
		return 100
	}
	addr, err := ma.NewMultiaddr(text)
	if err != nil {
		return 100
	}
	var parts []ma.Component
	ma.ForEach(addr, func(c ma.Component) bool { parts = append(parts, c); return true })
	if len(parts) != 3 && len(parts) != 4 {
		return 100
	}
	if parts[0].Protocol().Code != ma.P_IP4 && parts[0].Protocol().Code != ma.P_IP6 {
		return 100
	}
	ip, err := netip.ParseAddr(parts[0].Value())
	if err != nil {
		return 100
	}
	rank := 6
	switch {
	case ip.IsLoopback():
		rank = 8
	case ip.IsGlobalUnicast() && !ip.IsPrivate() && ip.Is6():
		rank = 0
	case ip.IsGlobalUnicast() && !ip.IsPrivate() && ip.Is4():
		rank = 2
	case ip.Is4():
		rank = 4
	}
	if parts[1].Protocol().Code == ma.P_TCP {
		rank++
	}
	return rank
}

// Accept imports a valid invite as an unverified contact. It performs no dial.
func (s *ContactsService) Accept(ctx context.Context, text, petname string) error {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	now := time.Now()
	wire, err := invite.Decode(text, now)
	if err != nil {
		return err
	}
	r, err := addressbook.Verify(wire, now)
	if err != nil {
		return err
	}
	if r.PublicKey == s.id.NostrPublicKey().Hex() {
		return invite.ErrOwn
	}
	changed, err := book.Accept(ctx, wire, petname, now)
	if err == nil {
		// Reaccepting an unchanged saved invitation is still a specific action
		// in this session. Historical saved contacts do not recreate this grant.
		s.AllowIncoming(r.PublicKey)
		if changed {
			s.routingChanged()
		}
	}
	return err
}

// Confirm persists an explicit safety-number match for an accepted identity.
func (s *ContactsService) Confirm(ctx context.Context, public, number string) error {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return book.Confirm(ctx, public, number, time.Now())
}
