// Package events owns encrypted local messages and acknowledged delivery retries.
// It opens no listeners; delivery callbacks and its guarded Internet runtime own
// transport I/O.
package events

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip59"
	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	_ "modernc.org/sqlite" // Register the service-owned pure-Go SQLite driver.
)

// Resource limits bound message bodies, persistence and public query results.
const (
	MaxBodyBytes    = delivery.MaxBodyBytes
	MaxPayloadBytes = 32768
	MaxMessages     = 10000
	MaxQueued       = 256
	QueryLimit      = 200
	maxRecordBytes  = 65536 // JSON escaping can expand a 4096-byte private body.
	storeMarker     = "beacon/events/nip44-self/v1:"
)

var (
	// ErrUnavailable means Run has not published a usable message store.
	ErrUnavailable = i18n.Errorf("message.errorMessagesAreNotReadyPleaseTryAgainShortly")
	// ErrBusy means the bounded operation queue is full.
	ErrBusy = i18n.Errorf("message.errorMessagesAreBusyPleaseTryAgainShortly")
	// ErrStore means local encrypted data did not authenticate or validate.
	ErrStore = i18n.Errorf("message.errorTheMessageStoreCouldNotBeVerifiedWithThisIdentity")
	// ErrNoPath means no allowed route is currently available, not rejection.
	// Deliver may wrap it; these attempts do not exhaust the failure budget.
	ErrNoPath = i18n.Errorf("message.errorNoDeliveryPathIsAvailableYourMessageIsQueued")
)

// Message is a canonical private rumor and its locally evidenced delivery state.
type Message struct {
	ID          string          `json:"id"`
	From        string          `json:"from"`
	To          string          `json:"to"`
	Body        string          `json:"body"`
	Attachments []Attachment    `json:"attachments,omitempty"`
	CreatedAt   int64           `json:"created_at"`
	Status      string          `json:"status"`
	Path        string          `json:"path"`
	FirstPath   PathKind        `json:"first_path,omitempty"`
	Paths       []PathOutcome   `json:"paths,omitempty"`
	ConfirmedAt int64           `json:"confirmed_at,omitempty"`
	Receipts    []DeviceReceipt `json:"receipts,omitempty"`
	Mailboxes   []MailboxFact   `json:"mailboxes,omitempty"`
	// Mailbox/expiry are fresh presentation only. Canonical work stays queued
	// until the existing recipient-commit receipt boundary proves delivery.
	Mailbox          string `json:"mailbox,omitempty"`
	MailboxExpiresAt int64  `json:"mailbox_expires_at,omitempty"`
}

// Options selects an installation, local store and optional acknowledged route.
type Options struct {
	Identity     *identity.Identity
	DatabasePath string
	// Deliver must honor ctx and return nil ONLY after recipient Receive commits.
	// A socket write or relay acceptance is not a device acknowledgement.
	Deliver func(context.Context, string, []byte) error
	// Paths snapshots a bounded set of logical delivery lanes, without network I/O.
	// Each callback must honor ctx; only Acknowledged proves recipient persistence.
	Paths  func(context.Context, string) ([]DeliveryPath, error)
	Policy func() delivery.Policy
	// PeerAvailable carries bounded local hints after a transport authenticates
	// a new connection. Hints confer no dial, source or delivery authority.
	PeerAvailable <-chan string
	// Mailboxes returns only currently introduced/authorized sources. Each RPC
	// rechecks its live policy and source; recovery belongs to this Events Run.
	Mailboxes func(context.Context) ([]MailboxSource, error)
	// Internet installs an optional, explicitly approved direct delivery lane.
	Internet *InternetOptions
	// PhonePaths selects already-authorized routes for this exact hosted
	// author/recipient. It must not substitute the host's transport identity.
	PhonePaths func(context.Context, string, string) ([]DeliveryPath, error)
	// AttachmentRoundTrip uses the fastest already-admitted private native path.
	// It must honor ctx and live source/policy limits; it must never dial a peer.
	AttachmentRoundTrip func(context.Context, string, *http.Request) (*http.Response, error)
	Squares             *SquareOptions
}

// Service owns the encrypted message store and its context-bound workers.
type Service struct {
	options           Options
	runMu             sync.Mutex
	mu                sync.Mutex
	active            *invocation
	internet          *internetManager
	signatures        signatureFacts
	host              *Service
	hostScope         *invocation
	attachmentSession *phoneFileSession
}

type invocation struct {
	ctx                context.Context
	db                 *sql.DB
	requests           sync.WaitGroup
	slots              chan struct{}
	wake               chan struct{}
	relay              *relayRuntime
	evidence           sync.Mutex // Serialize short read/merge/write sections, never network I/O.
	admissionMu        sync.Mutex
	admissionChanged   chan struct{}
	offline            chan struct{} // One joined manual import/proof operation per Run.
	attachment         chan struct{} // One bounded manual file operation per Run.
	attachmentJobMu    sync.Mutex
	attachmentJob      *attachmentJob
	attachmentClearing bool
	mailboxSweep       time.Time
	phones             phoneInvitations
	phoneEvidence      sync.Mutex
	mailboxWake        chan struct{}
	squares            *squareState
}

// NewService does no I/O. Configuration errors are returned by Run.
func NewService(options Options) *Service {
	s := &Service{options: options}
	if options.Squares != nil {
		owned := *options.Squares
		s.options.Squares = &owned
	}
	if options.Internet != nil {
		owned := *options.Internet
		s.options.Internet = &owned
		s.internet = &internetManager{service: s, options: owned, refresh: make(chan struct{}, 1)}
	}
	return s
}

// Ready reports whether the current Run accepts message operations.
func (s *Service) Ready() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active != nil && s.active.ctx.Err() == nil
}

// Run owns the database and retry loop until ctx cancellation or a store failure.
// Overlapping invocations are rejected, including during cancellation cleanup.
func (s *Service) Run(ctx context.Context) (runErr error) {
	if !s.runMu.TryLock() {
		return i18n.Errorf("message.errorMessagesAreAlreadyRunning")
	}
	defer s.runMu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if ctx.Err() != nil {
		return nil
	}
	if s.options.Identity == nil || s.options.Identity.Signer() == nil || s.options.DatabasePath == "" || strings.HasPrefix(s.options.DatabasePath, "file:") || s.options.DatabasePath == ":memory:" {
		return i18n.Errorf("message.errorMessagesNeedAnIdentityAndALocalDatabaseFilePath")
	}
	if s.options.Deliver != nil && s.options.Paths != nil {
		return ErrDeliveryPaths
	}
	if err := os.MkdirAll(filepath.Dir(s.options.DatabasePath), 0700); err != nil {
		return i18n.Errorf("message.errorCreateMessageDirectory", err)
	}
	db, err := sql.Open("sqlite", s.options.DatabasePath)
	if err != nil {
		return i18n.Errorf("message.errorOpenMessageStore", err)
	}
	db.SetMaxOpenConns(1)
	defer func() { runErr = i18n.Join(runErr, db.Close()) }()
	if err := s.initialize(ctx, db); err != nil {
		return err
	}
	a := &invocation{ctx: ctx, db: db, slots: make(chan struct{}, 32), wake: make(chan struct{}, 1), admissionChanged: make(chan struct{}), offline: make(chan struct{}, 1), attachment: make(chan struct{}, 1), mailboxWake: make(chan struct{}, 1)}
	a.squares = &squareState{joined: make(map[string]bool), wake: make(chan struct{}, 1), peers: make(map[string]*squarePeer), version: 1, membership: newSquareMembership(ctx)}
	a.squares.scopes = make(map[string]*squareMembership)
	var phoneCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM phone_guests").Scan(&phoneCount); err != nil {
		return err
	}
	a.phones.available.Store(phoneCount > 0)
	a.phones.changed = make(chan struct{})
	a.relay = s.newRelay(a)
	s.mu.Lock()
	s.active = a
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.active = nil
		cancel()
		s.mu.Unlock()
		a.relay.close()
		a.requests.Wait()
	}()
	if s.internet != nil {
		finished := make(chan error, 1)
		go func() {
			var err error
			defer func() {
				if recover() != nil {
					err = ErrUnavailable
				}
				if ctx.Err() == nil && err == nil {
					err = ErrUnavailable
				}
				finished <- err
				cancel()
			}()
			err = s.internet.run(ctx)
		}()
		defer func() {
			cancel()
			runErr = i18n.Join(runErr, <-finished)
		}()
	}
	if s.options.Mailboxes != nil {
		finished := make(chan error, 1)
		go func() {
			var err error
			defer func() {
				if recover() != nil || ctx.Err() == nil && err == nil {
					err = ErrUnavailable
				}
				finished <- err
				cancel()
			}()
			err = s.recoverMailboxes(ctx, a)
		}()
		defer func() { cancel(); runErr = i18n.Join(runErr, <-finished) }()
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	peerAvailable := s.options.PeerAvailable
	if s.options.Squares != nil && s.options.Squares.Exchange != nil {
		finished := make(chan error, 1)
		go func() {
			var err error
			defer func() {
				if recover() != nil {
					err = ErrUnavailable
				}
				finished <- err
				cancel()
			}()
			err = s.runSquares(ctx, a)
		}()
		defer func() { cancel(); runErr = i18n.Join(runErr, <-finished) }()
	}
	for {
		if now := time.Now(); !now.Before(a.mailboxSweep) {
			prune, stop := context.WithTimeout(ctx, 2*time.Second)
			_, err := a.db.ExecContext(prune, "DELETE FROM mailbox_events WHERE expires<=?", now.Unix())
			timedOut := errors.Is(prune.Err(), context.DeadlineExceeded)
			stop()
			if err != nil && ctx.Err() == nil {
				if !timedOut && !errors.Is(err, context.DeadlineExceeded) {
					return err
				}
				// A busy store can retry housekeeping; expired rows are already
				// excluded from fetches and fresh storage removes them atomically.
				a.mailboxSweep = now.Add(5 * time.Second)
			} else {
				a.mailboxSweep = now.Add(time.Minute)
			}
		}
		if err := s.retry(ctx, a); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if err := s.retryReceipt(ctx, a); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if err := s.retryControl(ctx, a, true); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if err := s.retryPhone(ctx, a); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		case <-a.wake:
		case public, open := <-peerAvailable:
			if !open {
				peerAvailable = nil
				continue
			}
			if err := a.wakePeerDelivery(ctx, public); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			select {
			case a.mailboxWake <- struct{}{}:
			default:
			}
		}
	}
}

func (s *Service) acquire(ctx context.Context) (*invocation, context.Context, func(), error) {
	return s.acquireFor(ctx, nil)
}

func (s *Service) acquireFor(ctx context.Context, expected *invocation) (*invocation, context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.active
	if a == nil || a.ctx.Err() != nil || (expected != nil && a != expected) {
		return nil, nil, nil, ErrUnavailable
	}
	select {
	case a.slots <- struct{}{}:
	default:
		return nil, nil, nil, ErrBusy
	}
	a.requests.Add(1)
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.ctx, cancel)
	return a, ctx, func() { stop(); cancel(); <-a.slots; a.requests.Done() }, nil
}

func (s *Service) encrypt(ctx context.Context, m Message) (string, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return s.options.Identity.Signer().Encrypt(ctx, string(b), s.options.Identity.NostrPublicKey())
}

func (s *Service) decrypt(ctx context.Context, id, encrypted string) (Message, error) {
	var m Message
	if len(encrypted) > maxRecordBytes {
		return m, ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, encrypted, s.options.Identity.NostrPublicKey())
	if err != nil || json.Unmarshal([]byte(plain), &m) != nil || m.ID != id || !validMessageContent(m.Body, m.Attachments) || (m.Status != "queued" && m.Status != "delivered" && m.Status != "failed") || !validPathEvidence(m) || !s.validMailboxFacts(m) {
		return Message{}, ErrStore
	}
	return m, nil
}

func (s *Service) initialize(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `PRAGMA busy_timeout=3000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;
		PRAGMA max_page_count=32768;
		CREATE TABLE IF NOT EXISTS owner (singleton INTEGER PRIMARY KEY CHECK(singleton=1), proof TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS messages (
		id TEXT PRIMARY KEY, peer TEXT NOT NULL, created INTEGER NOT NULL,
		status TEXT NOT NULL, record TEXT NOT NULL, wrapped BLOB NOT NULL,
		outgoing INTEGER NOT NULL, attempts INTEGER NOT NULL DEFAULT 0, next INTEGER NOT NULL DEFAULT 0);
		CREATE INDEX IF NOT EXISTS messages_peer ON messages(peer,created,id);
		CREATE INDEX IF NOT EXISTS messages_queue ON messages(outgoing,status,next);
		CREATE TABLE IF NOT EXISTS attachment_manifests(owner TEXT NOT NULL,id TEXT NOT NULL,record TEXT NOT NULL,PRIMARY KEY(owner,id));
		CREATE TABLE IF NOT EXISTS attachment_chunks(owner TEXT NOT NULL,hash TEXT NOT NULL,size INTEGER NOT NULL CHECK(size>0),record TEXT NOT NULL,PRIMARY KEY(owner,hash));
		CREATE TABLE IF NOT EXISTS giftwraps (
		id TEXT PRIMARY KEY, rumor TEXT NOT NULL, recipient TEXT NOT NULL,
		created INTEGER NOT NULL, author TEXT NOT NULL, payload BLOB NOT NULL);
		CREATE INDEX IF NOT EXISTS giftwraps_recipient ON giftwraps(recipient,created DESC,id DESC);
		CREATE TABLE IF NOT EXISTS receipt_outbox (
		id TEXT PRIMARY KEY, record TEXT NOT NULL, pending INTEGER NOT NULL, next INTEGER NOT NULL);
		CREATE INDEX IF NOT EXISTS receipt_outbox_due ON receipt_outbox(pending,next,id);
		CREATE TABLE IF NOT EXISTS receipt_completions (
		id TEXT PRIMARY KEY, record TEXT NOT NULL, pending INTEGER NOT NULL, next INTEGER NOT NULL);
		CREATE INDEX IF NOT EXISTS receipt_completions_due ON receipt_completions(pending,next,id);
		CREATE TABLE IF NOT EXISTS internet_sources (id TEXT PRIMARY KEY, record TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS internet_seen (id TEXT NOT NULL, source TEXT NOT NULL,
		record TEXT NOT NULL, PRIMARY KEY(id,source));
		CREATE INDEX IF NOT EXISTS internet_seen_source ON internet_seen(source,id);
		CREATE TABLE IF NOT EXISTS offline_imports (id TEXT PRIMARY KEY, record TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS mailbox_events(id TEXT PRIMARY KEY,recipient TEXT NOT NULL,size INTEGER NOT NULL,expires INTEGER NOT NULL,record TEXT NOT NULL);
		CREATE INDEX IF NOT EXISTS mailbox_recipient ON mailbox_events(recipient,id);
		CREATE INDEX IF NOT EXISTS mailbox_expiry ON mailbox_events(expires);
		CREATE TABLE IF NOT EXISTS phone_guests(public TEXT PRIMARY KEY,record TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS phone_sessions(digest TEXT PRIMARY KEY,guest TEXT NOT NULL,expires INTEGER NOT NULL,record TEXT NOT NULL);
		CREATE INDEX IF NOT EXISTS phone_sessions_guest ON phone_sessions(guest);
		CREATE INDEX IF NOT EXISTS phone_sessions_expiry ON phone_sessions(expires);
		CREATE TABLE IF NOT EXISTS hosted_routes(public TEXT PRIMARY KEY,host TEXT NOT NULL,expires INTEGER NOT NULL,record TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS phone_messages(owner TEXT NOT NULL,id TEXT NOT NULL,peer TEXT NOT NULL,
		created INTEGER NOT NULL,status TEXT NOT NULL,outgoing INTEGER NOT NULL,record TEXT NOT NULL,wrapped BLOB NOT NULL,
		next INTEGER NOT NULL,attempts INTEGER NOT NULL DEFAULT 0,
		receipt TEXT NOT NULL DEFAULT '',receipt_pending INTEGER NOT NULL DEFAULT 0,receipt_next INTEGER NOT NULL DEFAULT 0,
		completion TEXT NOT NULL DEFAULT '',completion_pending INTEGER NOT NULL DEFAULT 0,completion_next INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(owner,id));
		CREATE INDEX IF NOT EXISTS phone_messages_peer ON phone_messages(owner,peer,created,id);
		CREATE INDEX IF NOT EXISTS phone_messages_due ON phone_messages(outgoing,status,next);
		CREATE INDEX IF NOT EXISTS phone_receipts_due ON phone_messages(receipt_pending,receipt_next,id);
		CREATE INDEX IF NOT EXISTS phone_completions_due ON phone_messages(completion_pending,completion_next,id);
		CREATE TABLE IF NOT EXISTS square_posts(id TEXT PRIMARY KEY,scope TEXT NOT NULL,author TEXT NOT NULL,received INTEGER NOT NULL,expires INTEGER NOT NULL,hops INTEGER NOT NULL,record TEXT NOT NULL);
		CREATE INDEX IF NOT EXISTS square_posts_scope ON square_posts(scope,received,id);
		CREATE TABLE IF NOT EXISTS square_seen(id TEXT PRIMARY KEY,expires INTEGER NOT NULL);
		CREATE TABLE IF NOT EXISTS square_rates(author TEXT PRIMARY KEY,started INTEGER NOT NULL,count INTEGER NOT NULL);
		CREATE TABLE IF NOT EXISTS square_mutes(author TEXT PRIMARY KEY,record TEXT NOT NULL);`)
	if err != nil {
		return i18n.Errorf("message.errorInitializeMessageStore", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var proof string
	err = tx.QueryRowContext(ctx, "SELECT proof FROM owner WHERE singleton=1").Scan(&proof)
	if errors.Is(err, sql.ErrNoRows) {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM messages)+(SELECT count(*) FROM giftwraps)+(SELECT count(*) FROM receipt_outbox)+(SELECT count(*) FROM receipt_completions)+(SELECT count(*) FROM internet_sources)+(SELECT count(*) FROM internet_seen)+(SELECT count(*) FROM offline_imports)+(SELECT count(*) FROM mailbox_events)+(SELECT count(*) FROM phone_guests)+(SELECT count(*) FROM phone_sessions)+(SELECT count(*) FROM phone_messages)+(SELECT count(*) FROM hosted_routes)+(SELECT count(*) FROM square_posts)+(SELECT count(*) FROM square_seen)+(SELECT count(*) FROM square_rates)+(SELECT count(*) FROM square_mutes)").Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return ErrStore
		}
		proof, err = s.options.Identity.Signer().Encrypt(ctx, storeMarker+s.options.Identity.NostrPublicKey().Hex(), s.options.Identity.NostrPublicKey())
		if err != nil {
			return ErrStore
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO owner VALUES(1,?)", proof); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if len(proof) > 1024 {
		return ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, proof, s.options.Identity.NostrPublicKey())
	if err != nil || plain != storeMarker+s.options.Identity.NostrPublicKey().Hex() {
		return ErrStore
	}
	if err := s.validatePhoneStore(ctx, tx); err != nil {
		return err
	}
	if err := s.validateSquareStore(ctx, tx); err != nil {
		return err
	}
	messageIDs := make(map[internetMessageRef]struct{})
	if err := s.validatePhoneMessages(ctx, tx, messageIDs); err != nil {
		return err
	}
	if err := s.validateHostedRoutes(ctx, tx); err != nil {
		return err
	}
	verifier := newStartupVerifierWith(ctx, s.verifySignature)
	defer verifier.close()
	wraps, err := newStartupWrapIndex(ctx, tx)
	if err != nil {
		return err
	}
	defer wraps.close()
	// This bounded set contains only message rows authenticated in this exact
	// startup transaction. Catalog associations need no repeated SQL probes.
	messageBindings := make(map[string]controlMessageBinding)
	rows, err := tx.QueryContext(ctx, "SELECT id,record,wrapped,outgoing FROM messages LIMIT ?", MaxMessages+1)
	if err != nil {
		return err
	}
	count := 0
	for rows.Next() {
		var id, record string
		var wrapped []byte
		var outgoing int
		if err := rows.Scan(&id, &record, &wrapped, &outgoing); err != nil {
			_ = rows.Close()
			return err
		}
		count++
		m, err := s.decrypt(ctx, id, record)
		if err != nil || count > MaxMessages {
			_ = rows.Close()
			return ErrStore
		}
		messageIDs[internetMessageRef{id: m.ID}] = struct{}{}
		messageBindings[m.ID] = messageControlBinding(m, outgoing)
		interrupted := false
		for index := range m.Paths {
			if m.Paths[index].Status == "attempting" {
				m.Paths[index].complete("interrupted", 0)
				interrupted = true
			}
		}
		if interrupted {
			encoded, err := s.encrypt(ctx, m)
			if err != nil {
				_ = rows.Close()
				return err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE messages SET record=? WHERE id=?", encoded, m.ID); err != nil {
				_ = rows.Close()
				return err
			}
		}
		// Backfill the envelope index for stores created before the relay was
		// enabled. Canonical UI messages remain separate from outer event IDs.
		if err := wraps.insert(ctx, s, m.ID, m.To, wrapped, verifier.verify); err != nil {
			_ = rows.Close()
			return err
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM giftwraps").Scan(&count); err != nil {
		return err
	}
	if count > MaxMessages {
		return ErrStore
	}
	if err := s.validateControlOutboxWith(ctx, tx, false, verifier.verify, messageBindings); err != nil {
		return err
	}
	if err := s.validateControlOutboxWith(ctx, tx, true, verifier.verify, messageBindings); err != nil {
		return err
	}
	if err := s.validateInternetInventory(ctx, tx, messageIDs); err != nil {
		return err
	}
	if err := s.validateOfflineProgress(ctx, tx); err != nil {
		return err
	}
	if err := s.validateMailbox(ctx, tx, verifier.verify); err != nil {
		return err
	}
	if err := verifier.finish(); err != nil {
		return err
	}
	return tx.Commit()
}

func validBody(body string) bool {
	return len(body) > 0 && len(body) <= MaxBodyBytes && utf8.ValidString(body) && strings.TrimSpace(body) != ""
}

// Send encrypts and durably queues one explicit message, without claiming ACK.
func (s *Service) Send(ctx context.Context, recipientNostrHex, body string) (Message, error) {
	return s.SendAttachments(ctx, recipientNostrHex, body, nil)
}

// SendAttachments binds locally complete files into the actual SDK-sealed rumor.
// Message delivery evidence covers the rumor; file availability is checked
// separately and is never inferred from a chat receipt.
func (s *Service) SendAttachments(ctx context.Context, recipientNostrHex, body string, attachments []Attachment) (Message, error) {
	peer, err := nostr.PubKeyFromHex(recipientNostrHex)
	if err != nil {
		return Message{}, i18n.Errorf("message.errorChooseAValidRecipientPublicKey")
	}
	if !validMessageContent(body, attachments) {
		return Message{}, i18n.Errorf("message.errorWriteAMessageOfUpTo4096UTF8Bytes")
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return Message{}, err
	}
	defer release()
	attachments = append([]Attachment(nil), attachments...)
	if len(attachments) > 0 {
		unlock, err := acquireAttachment(ctx, a)
		if err != nil {
			return Message{}, err
		}
		defer unlock()
	}
	for _, ref := range attachments {
		if err := s.completeAttachment(ctx, a.db, ref); err != nil {
			return Message{}, err
		}
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return Message{}, err
	}
	tags := append(nostr.Tags{{"nonce", hex.EncodeToString(nonce[:])}}, attachmentTags(attachments)...)
	rumor, toThem, err := prepareRecipientMessage(ctx, body, tags, s.options.Identity.Signer(), peer)
	if err != nil || rumor.PubKey != s.options.Identity.NostrPublicKey() {
		if ctx.Err() != nil {
			return Message{}, ctx.Err()
		}
		return Message{}, i18n.Errorf("message.errorTheMessageCouldNotBeEncrypted")
	}
	m := Message{ID: rumor.ID.Hex(), From: rumor.PubKey.Hex(), To: peer.Hex(), Body: body, Attachments: attachments, CreatedAt: int64(rumor.CreatedAt), Status: "queued", Path: ""}
	payload, err := json.Marshal(toThem)
	if err != nil {
		return Message{}, err
	}
	if _, err := s.insert(ctx, a.db, m, peer.Hex(), payload, true); err != nil {
		return Message{}, err
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
	return m, nil
}

func hasRecipient(tags nostr.Tags, pub nostr.PubKey) bool {
	count := 0
	for _, tag := range tags {
		if len(tag) > 0 && tag[0] == "p" {
			if len(tag) < 2 || tag[1] != pub.Hex() {
				return false
			}
			count++
		}
	}
	return count == 1
}

func (s *Service) unwrap(ctx context.Context, wrap nostr.Event) (nostr.Event, error) {
	if wrap.Kind != nostr.KindGiftWrap || wrap.ID != wrap.GetID() || !s.verifySignature(wrap) || !hasRecipient(wrap.Tags, s.options.Identity.NostrPublicKey()) {
		return nostr.Event{}, i18n.Errorf("message.errorTheEncryptedMessageIsInvalidOrAddressedToSomeoneElse")
	}
	stage := 0
	return nip59.GiftUnwrap(wrap, func(pub nostr.PubKey, ciphertext string) (string, error) {
		plain, err := s.options.Identity.Signer().Decrypt(ctx, ciphertext, pub)
		if err != nil {
			return "", i18n.Errorf("message.errorTheEncryptedMessageCouldNotBeVerified")
		}
		var event nostr.Event
		if err := json.Unmarshal([]byte(plain), &event); err != nil {
			return "", err
		}
		if stage == 0 {
			if event.Kind != nostr.KindSeal || event.ID != event.GetID() || len(event.Tags) != 0 {
				return "", i18n.Errorf("message.errorTheMessageSealIsInvalid")
			}
		} else {
			// The SDK normalizes these fields; reject mismatches before it does.
			if event.PubKey != pub || event.ID != event.GetID() || event.Sig != [64]byte{} || event.Kind != nostr.KindDirectMessage || !validRumorContent(event) {
				return "", i18n.Errorf("message.errorTheMessageAuthorOrContentIsInvalid")
			}
		}
		stage++
		return plain, nil
	})
}

// Receive authenticates the seal/rumor, not the ephemeral outer signing key.
// The transport sender must be the rumor author; nil means durable persistence.
func (s *Service) Receive(ctx context.Context, authenticatedSenderNostrHex string, payload []byte) error {
	sender, err := nostr.PubKeyFromHex(authenticatedSenderNostrHex)
	if err != nil {
		return i18n.Errorf("message.errorTheSenderPublicKeyIsInvalid")
	}
	_, err = s.receiveWrapped(ctx, &sender, payload, nil)
	return err
}

// ReceivePeerVia retains both the authenticated direct sender binding and the
// actual connection family. Forwarding adapters use their separate recipient
// boundary; a direct peer cannot turn public acceptance into device delivery.
func (s *Service) ReceivePeerVia(ctx context.Context, arrival PathKind, authenticatedSenderNostrHex string, payload []byte) error {
	if arrival != PathBeacon && arrival != PathInternet {
		return ErrDeliveryPaths
	}
	family, mailbox := arrival.policy()
	if !s.currentDeliveryPolicy().Allows(family, mailbox) {
		return ErrNoPath
	}
	sender, err := nostr.PubKeyFromHex(authenticatedSenderNostrHex)
	if err != nil {
		return i18n.Errorf("message.errorTheSenderPublicKeyIsInvalid")
	}
	_, _, err = s.receiveEvent(ctx, &sender, payload, nil, arrival)
	return err
}

// ReceiveWrapped imports a recipient-addressed gift wrap from a forwarding
// transport. Authorship comes from the verified seal, never the last-hop peer.
func (s *Service) ReceiveWrapped(ctx context.Context, payload []byte) error {
	_, err := s.receiveWrapped(ctx, nil, payload, nil)
	return err
}

func (s *Service) receiveWrapped(ctx context.Context, sender *nostr.PubKey, payload []byte, expected *invocation) (bool, error) {
	inserted, _, err := s.receiveEvent(ctx, sender, payload, expected, "")
	return inserted, err
}

func (s *Service) receiveEvent(ctx context.Context, sender *nostr.PubKey, payload []byte, expected *invocation, arrival PathKind) (bool, []byte, error) {
	return s.receiveEventFromSource(ctx, sender, payload, expected, arrival, "")
}

func (s *Service) receiveEventFromSource(ctx context.Context, sender *nostr.PubKey, payload []byte, expected *invocation, arrival PathKind, endpoint string) (bool, []byte, error) {
	return s.receiveEventCheckpoint(ctx, sender, payload, expected, arrival, endpoint, nil)
}

func (s *Service) receiveEventCheckpoint(ctx context.Context, sender *nostr.PubKey, payload []byte, expected *invocation, arrival PathKind, endpoint string, extra func(*sql.Tx) error) (bool, []byte, error) {
	if len(payload) == 0 || len(payload) > MaxPayloadBytes {
		return false, nil, i18n.Errorf("message.errorTheEncryptedMessageIsTooLargeOrEmpty")
	}
	a, ctx, release, err := s.acquireFor(ctx, expected)
	if err != nil {
		return false, nil, err
	}
	defer release()
	var wrap nostr.Event
	if err := json.Unmarshal(payload, &wrap); err != nil {
		return false, nil, i18n.Errorf("message.errorTheEncryptedMessageIsNotAValidEvent")
	}
	rumor, err := s.unwrap(ctx, wrap)
	if err != nil {
		return false, nil, err
	}
	return s.consumePreparedEvent(ctx, a, sender, payload, expected, arrival, endpoint, wrap, rumor, extra)
}

// Only SDK-authenticated data from this invocation enters this private boundary.
// Offline preflight can retain that result without repeating expensive crypto.
func (s *Service) consumePreparedEvent(ctx context.Context, a *invocation, sender *nostr.PubKey, payload []byte, expected *invocation, arrival PathKind, endpoint string, wrap, rumor nostr.Event, extra func(*sql.Tx) error) (bool, []byte, error) {
	if (sender != nil && rumor.PubKey != *sender) || !hasRecipient(rumor.Tags, s.options.Identity.NostrPublicKey()) {
		return false, nil, i18n.Errorf("message.errorTheMessageAuthorOrRecipientDoesNotMatch")
	}
	checkpoint := s.internetCheckpoint(ctx, endpoint, wrap, rumor)
	if extra != nil {
		previous := checkpoint
		checkpoint = func(tx *sql.Tx) error {
			if previous != nil {
				if err := previous(tx); err != nil {
					return err
				}
			}
			return extra(tx)
		}
	}
	if isReceiptCompletion(rumor) {
		err := s.receiveReceiptCompletion(ctx, a, rumor, wrap.ID.Hex(), arrival, checkpoint)
		if err == nil && endpoint != "" {
			a.admissionReleased()
		}
		return false, nil, s.deferInternet(ctx, a, endpoint, wrap, rumor, err)
	}
	if isReceipt(rumor) {
		reply, err := s.receiveReceipt(ctx, a, rumor, wrap.ID.Hex(), arrival, checkpoint)
		if err == nil && (endpoint != "" || arrival == PathBundle || arrival == PathComputer) {
			a.admissionReleased()
		}
		if err == nil && arrival != "" {
			select {
			case a.wake <- struct{}{}:
			default:
			}
		}
		return false, reply, s.deferInternet(ctx, a, endpoint, wrap, rumor, err)
	}
	path := ""
	if sender != nil {
		path = "beacon"
	}
	if arrival != "" {
		path, _ = arrival.policy()
	}
	if arrival == PathBundle {
		path = string(PathBundle)
	}
	attachments, err := rumorAttachments(rumor)
	if err != nil {
		return false, nil, err
	}
	m := Message{ID: rumor.ID.Hex(), From: rumor.PubKey.Hex(), To: s.options.Identity.NostrPublicKey().Hex(), Body: rumor.Content, Attachments: attachments, CreatedAt: int64(rumor.CreatedAt), Status: "delivered", Path: path}
	var afterWrite func(*sql.Tx) ([]byte, error)
	if arrival != "" {
		afterWrite = func(tx *sql.Tx) ([]byte, error) {
			reply, err := s.queueReceipt(ctx, tx, m, rumor, arrival)
			if err == nil {
				if checkpoint != nil {
					err = checkpoint(tx)
				}
			}
			return reply, err
		}
	}
	inserted, receipt, err := s.insertAtomic(ctx, a.db, m, rumor.PubKey.Hex(), payload, false, afterWrite)
	if err == nil && endpoint != "" {
		a.admissionReleased()
	}
	if err == nil && arrival != "" {
		select {
		case a.wake <- struct{}{}:
		default:
		}
	}
	if err == nil && inserted && (expected == nil || arrival == PathBundle) {
		select {
		case a.relay.broadcast <- wrap:
		default:
			// A slow subscriber must reconnect/query rather than silently miss an
			// unbounded notification backlog. Persistence already succeeded.
			a.relay.relay.DisconnectAll()
		}
	}
	if err != nil {
		return false, nil, s.deferInternet(ctx, a, endpoint, wrap, rumor, err)
	}
	return inserted, receipt, nil
}

func (s *Service) insert(ctx context.Context, db *sql.DB, m Message, peer string, payload []byte, outgoing bool) (bool, error) {
	inserted, _, err := s.insertAtomic(ctx, db, m, peer, payload, outgoing, nil)
	return inserted, err
}

// afterWrite performs bounded local work within the same transaction; it must
// never perform transport I/O. Nothing is returned until the whole commit succeeds.
func (s *Service) insertAtomic(ctx context.Context, db *sql.DB, m Message, peer string, payload []byte, outgoing bool, afterWrite func(*sql.Tx) ([]byte, error)) (bool, []byte, error) {
	if len(payload) > MaxPayloadBytes {
		return false, nil, i18n.Errorf("message.errorTheEncryptedMessageIsTooLarge")
	}
	record, err := s.encrypt(ctx, m)
	if err != nil {
		return false, nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	commit := func(inserted bool) (bool, []byte, error) {
		var reply []byte
		if afterWrite != nil {
			var err error
			reply, err = afterWrite(tx)
			if err != nil {
				return false, nil, err
			}
		}
		if err := tx.Commit(); err != nil {
			return false, nil, err
		}
		return inserted, reply, nil
	}
	var existing string
	err = tx.QueryRowContext(ctx, "SELECT record FROM messages WHERE id=?", m.ID).Scan(&existing)
	if err == nil {
		stored, err := s.decrypt(ctx, m.ID, existing)
		if err != nil || stored.From != m.From || stored.To != m.To || stored.Body != m.Body || !equalAttachments(stored.Attachments, m.Attachments) || stored.CreatedAt != m.CreatedAt {
			return false, nil, ErrStore
		}
		inserted, err := s.insertWrap(ctx, tx, m.ID, m.To, payload)
		if err != nil {
			return false, nil, err
		}
		return commit(inserted)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, nil, err
	}
	var total, queued int
	if err := tx.QueryRowContext(ctx, sharedMessageCounts).Scan(&total, &queued); err != nil {
		return false, nil, err
	}
	if total >= MaxMessages || (outgoing && queued >= MaxQueued) {
		return false, nil, i18n.Errorf("message.errorTheMessageStoreIsFullFreeSpaceBeforeSendingMoreMessages")
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO messages(id,peer,created,status,record,wrapped,outgoing) VALUES(?,?,?,?,?,?,?)", m.ID, peer, m.CreatedAt, m.Status, record, payload, outgoing)
	if err != nil {
		return false, nil, err
	}
	inserted, err := s.insertWrap(ctx, tx, m.ID, m.To, payload)
	if err != nil {
		return false, nil, err
	}
	return commit(inserted)
}

func (s *Service) insertWrap(ctx context.Context, tx *sql.Tx, rumor, recipient string, payload []byte) (bool, error) {
	return s.insertWrapWith(ctx, tx, rumor, recipient, payload, s.verifySignature)
}

func (s *Service) insertWrapWith(ctx context.Context, tx *sql.Tx, rumor, recipient string, payload []byte, signature func(nostr.Event) bool) (bool, error) {
	pub, err := nostr.PubKeyFromHex(recipient)
	if err != nil {
		return false, ErrStore
	}
	event, err := s.storedWrap(pub, payload, signature)
	if err != nil {
		return false, err
	}
	var existing string
	err = tx.QueryRowContext(ctx, "SELECT rumor FROM giftwraps WHERE id=?", event.ID.Hex()).Scan(&existing)
	if err == nil {
		if existing != rumor {
			return false, ErrStore
		}
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM giftwraps").Scan(&count); err != nil {
		return false, err
	}
	if count >= MaxMessages {
		return false, i18n.Errorf("message.errorTheEncryptedEventStoreIsFullFreeSpaceBeforeImportingMoreMessages")
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO giftwraps(id,rumor,recipient,created,author,payload) VALUES(?,?,?,?,?,?)", event.ID.Hex(), rumor, recipient, int64(event.CreatedAt), event.PubKey.Hex(), payload)
	return err == nil, err
}

func (s *Service) storedWrap(recipient nostr.PubKey, payload []byte, signature func(nostr.Event) bool) (nostr.Event, error) {
	var event nostr.Event
	if len(payload) > MaxPayloadBytes || json.Unmarshal(payload, &event) != nil || !s.validOuterWith(event, false, signature) || !hasRecipient(event.Tags, recipient) {
		return nostr.Event{}, ErrStore
	}
	return event, nil
}

// Messages returns the newest QueryLimit messages in chronological order.
func (s *Service) Messages(ctx context.Context, peerNostrHex string) ([]Message, error) {
	peer, err := nostr.PubKeyFromHex(peerNostrHex)
	if err != nil {
		return nil, i18n.Errorf("message.errorChooseAValidConversationPublicKey")
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	rows, err := a.db.QueryContext(ctx, "SELECT id,record FROM messages WHERE peer=? ORDER BY created DESC,id DESC LIMIT ?", peer.Hex(), QueryLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := make([]Message, 0)
	for rows.Next() {
		var id, record string
		if err := rows.Scan(&id, &record); err != nil {
			return nil, err
		}
		m, err := s.decrypt(ctx, id, record)
		if err != nil {
			return nil, err
		}
		result = append(result, s.mailboxPresentation(m, time.Now()))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result, nil
}

func (s *Service) retry(ctx context.Context, a *invocation) error {
	if !s.hasDeliveryPaths() {
		return nil
	}
	// One bounded, serial worker. No transaction/connection is held over Deliver.
	var id, peer, record string
	var payload []byte
	var attempts int
	err := a.db.QueryRowContext(ctx, "SELECT id,peer,record,wrapped,attempts FROM messages WHERE outgoing=1 AND status='queued' AND next<=? ORDER BY next,created,id LIMIT 1", time.Now().UnixMilli()).Scan(&id, &peer, &record, &payload, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	m, err := s.decrypt(ctx, id, record)
	if err != nil {
		return err
	}
	if len(payload) > MaxPayloadBytes || m.Status != "queued" || peer != m.To {
		return ErrStore
	}
	return s.offerPaths(ctx, a, m, peer, payload, attempts)
}
