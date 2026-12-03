package events

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
)

const (
	PhoneJoinLifetime      = 10 * time.Minute
	PhoneSessionLifetime   = 30 * 24 * time.Hour
	MaxPhoneInvites        = 8
	MaxPhoneGuests         = 32
	MaxPhoneSessions       = 64
	MaxPhoneNameCharacters = 80
	phoneRecordBytes       = 8 << 10
	phoneKeyFormat         = "beacon/hosted-phone-key/v1"
	phoneSessionFormat     = "beacon/phone-session/v1"
)

var (
	ErrPhoneInvite  = i18n.Errorf("phone.errorInvite")
	ErrPhoneSession = i18n.Errorf("phone.errorSession")
	ErrPhoneName    = i18n.Errorf("phone.errorName")
	ErrPhoneFull    = i18n.Errorf("phone.errorFull")
	ErrPhoneMessage = i18n.Errorf("phone.errorMessage")
)

// PhoneInvitation is an operator-created one-use capability. The caller must
// deliberately encode Token into its private QR; ordinary JSON omits it.
type PhoneInvitation struct {
	Token     string `json:"-"`
	ExpiresAt int64  `json:"expires_at"`
}

// PhoneGuest is public metadata for a host-held signing identity. No key leaves
// Events. A guest account does not itself grant a session or any network path.
type PhoneGuest struct {
	PublicKey string `json:"public_key"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
}

// PhoneSession is an authenticated fact, never a caller-selectable principal.
// Future phone operations must resolve their credential inside their own owned
// operation, rather than accepting this public projection as authorization.
type PhoneSession struct {
	Guest     PhoneGuest `json:"identity"`
	ExpiresAt int64      `json:"expires_at"`
	CSRFToken string     `json:"csrf_token"`
	// Credential is returned only at join, for the HTTP-only cookie boundary.
	Credential string `json:"-"`
}

type phoneInvitations struct {
	mu        sync.Mutex
	pending   map[[32]byte]time.Time
	available atomic.Bool
	changed   chan struct{} // Membership only; shared WSS subscriptions, no worker.
	files     map[string]*phoneFileSession
}

type phoneKeyRecord struct {
	Format    string `json:"format"`
	PublicKey string `json:"public_key"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	Secret    string `json:"secret"`
}

type phoneSessionRecord struct {
	Format    string `json:"format"`
	Digest    string `json:"digest"`
	Guest     string `json:"guest"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	CSRF      string `json:"csrf"`
}

func phoneToken() (string, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	defer clear(secret[:])
	return base64.RawURLEncoding.EncodeToString(secret[:]), nil
}

func phoneTokenHash(token string) ([32]byte, bool) {
	if len(token) != 43 {
		return [32]byte{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	defer clear(raw)
	if err != nil || len(raw) != 32 || base64.RawURLEncoding.EncodeToString(raw) != token {
		return [32]byte{}, false
	}
	return sha256.Sum256(raw), true
}

func phoneDigest(token string) (string, bool) {
	hash, ok := phoneTokenHash(token)
	return hex.EncodeToString(hash[:]), ok
}

func validPhoneName(name string) bool {
	if len(name) > 4*MaxPhoneNameCharacters || !utf8.ValidString(name) || name == "" || strings.TrimSpace(name) != name || utf8.RuneCountInString(name) > MaxPhoneNameCharacters {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (s *Service) IssuePhoneInvite(ctx context.Context) (PhoneInvitation, error) {
	return s.issuePhoneInvite(ctx, time.Now())
}

func (s *Service) issuePhoneInvite(ctx context.Context, now time.Time) (PhoneInvitation, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return PhoneInvitation{}, err
	}
	defer release()
	if err := ctx.Err(); err != nil {
		return PhoneInvitation{}, err
	}
	token, err := phoneToken()
	if err != nil {
		return PhoneInvitation{}, err
	}
	hash, _ := phoneTokenHash(token)
	a.phones.mu.Lock()
	defer a.phones.mu.Unlock()
	for key, until := range a.phones.pending {
		if !now.Before(until) {
			delete(a.phones.pending, key)
		}
	}
	if len(a.phones.pending) >= MaxPhoneInvites {
		return PhoneInvitation{}, ErrPhoneFull
	}
	if a.phones.pending == nil {
		a.phones.pending = make(map[[32]byte]time.Time)
	}
	if _, exists := a.phones.pending[hash]; exists {
		return PhoneInvitation{}, ErrPhoneInvite
	}
	until := now.Add(PhoneJoinLifetime)
	a.phones.pending[hash] = until
	return PhoneInvitation{Token: token, ExpiresAt: until.Unix()}, nil
}

// JoinPhone atomically consumes a current Run's invitation and stores a fresh
// guest key plus session under host-self NIP-44 encryption. No partial key/session
// or consumed invitation remains if the transaction fails. It opens no listener.
func (s *Service) JoinPhone(ctx context.Context, token, name string) (PhoneSession, error) {
	if len(name) > 4*MaxPhoneNameCharacters {
		return PhoneSession{}, ErrPhoneName
	}
	name = strings.TrimSpace(name)
	if !validPhoneName(name) {
		return PhoneSession{}, ErrPhoneName
	}
	hash, ok := phoneTokenHash(token)
	if !ok {
		return PhoneSession{}, ErrPhoneInvite
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return PhoneSession{}, err
	}
	defer release()
	a.phones.mu.Lock()
	defer a.phones.mu.Unlock()
	until, known := a.phones.pending[hash]
	if !known || !time.Now().Before(until) {
		delete(a.phones.pending, hash)
		return PhoneSession{}, ErrPhoneInvite
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return PhoneSession{}, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx, "DELETE FROM phone_sessions WHERE expires<=?", now); err != nil {
		return PhoneSession{}, err
	}
	var guests, sessions int
	if err := tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM phone_guests),(SELECT count(*) FROM phone_sessions)").Scan(&guests, &sessions); err != nil {
		return PhoneSession{}, err
	}
	if guests >= MaxPhoneGuests || sessions >= MaxPhoneSessions {
		return PhoneSession{}, ErrPhoneFull
	}
	secret := nostr.Generate()
	defer clear(secret[:])
	key := phoneKeyRecord{Format: phoneKeyFormat, PublicKey: secret.Public().Hex(), Name: name, CreatedAt: now, Secret: secret.Hex()}
	if key.PublicKey == s.options.Identity.NostrPublicKey().Hex() {
		return PhoneSession{}, ErrStore
	}
	credential, err := phoneToken()
	if err != nil {
		return PhoneSession{}, err
	}
	digest, _ := phoneDigest(credential)
	csrf, err := phoneToken()
	if err != nil {
		return PhoneSession{}, err
	}
	session := phoneSessionRecord{Format: phoneSessionFormat, Digest: digest, Guest: key.PublicKey, CreatedAt: now, ExpiresAt: now + int64(PhoneSessionLifetime/time.Second), CSRF: csrf}
	keyCipher, err := s.encryptPhone(ctx, key)
	if err != nil {
		return PhoneSession{}, err
	}
	sessionCipher, err := s.encryptPhone(ctx, session)
	if err != nil {
		return PhoneSession{}, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO phone_guests(public,record) VALUES(?,?)", key.PublicKey, keyCipher); err != nil {
		return PhoneSession{}, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO phone_sessions(digest,guest,expires,record) VALUES(?,?,?,?)", digest, key.PublicKey, session.ExpiresAt, sessionCipher); err != nil {
		return PhoneSession{}, err
	}
	if !time.Now().Before(until) {
		return PhoneSession{}, ErrPhoneInvite
	}
	if err := tx.Commit(); err != nil {
		return PhoneSession{}, err
	}
	delete(a.phones.pending, hash)
	a.phones.available.Store(true)
	close(a.phones.changed)
	a.phones.changed = make(chan struct{})
	return PhoneSession{Guest: phoneGuest(key), ExpiresAt: session.ExpiresAt, CSRFToken: csrf, Credential: credential}, nil
}

func phoneGuest(key phoneKeyRecord) PhoneGuest {
	return PhoneGuest{PublicKey: key.PublicKey, Name: key.Name, CreatedAt: key.CreatedAt}
}

func (s *Service) encryptPhone(ctx context.Context, record any) (string, error) {
	plain, err := json.Marshal(record)
	if err != nil {
		return "", err
	}
	defer clear(plain)
	if len(plain) > phoneRecordBytes/2 {
		return "", ErrStore
	}
	return s.options.Identity.Signer().Encrypt(ctx, string(plain), s.options.Identity.NostrPublicKey())
}

func (s *Service) decryptPhone(ctx context.Context, record string, out any) error {
	if len(record) == 0 || len(record) > phoneRecordBytes {
		return ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, record, s.options.Identity.NostrPublicKey())
	if err != nil || len(plain) > phoneRecordBytes/2 || json.Unmarshal([]byte(plain), out) != nil {
		return ErrStore
	}
	return nil
}

func (s *Service) decodePhoneKey(ctx context.Context, public, encrypted string) (phoneKeyRecord, *identity.Identity, error) {
	var key phoneKeyRecord
	if s.decryptPhone(ctx, encrypted, &key) != nil || key.Format != phoneKeyFormat || key.PublicKey != public || key.CreatedAt <= 0 || !validPhoneName(key.Name) || len(key.Secret) != 64 {
		return phoneKeyRecord{}, nil, ErrStore
	}
	var secret nostr.SecretKey
	if _, err := hex.Decode(secret[:], []byte(key.Secret)); err != nil {
		return phoneKeyRecord{}, nil, ErrStore
	}
	defer clear(secret[:])
	if secret.Hex() != key.Secret {
		return phoneKeyRecord{}, nil, ErrStore
	}
	id, err := identity.FromSecret(secret)
	if err != nil || id.NostrPublicKey().Hex() != public || public == s.options.Identity.NostrPublicKey().Hex() {
		return phoneKeyRecord{}, nil, ErrStore
	}
	return key, id, nil
}

func (s *Service) decodePhoneSession(ctx context.Context, digest, guest string, expires int64, encrypted string) (phoneSessionRecord, error) {
	var session phoneSessionRecord
	if s.decryptPhone(ctx, encrypted, &session) != nil || session.Format != phoneSessionFormat || session.Digest != digest || session.Guest != guest || session.CreatedAt <= 0 || session.ExpiresAt <= session.CreatedAt || session.ExpiresAt != expires || session.ExpiresAt != session.CreatedAt+int64(PhoneSessionLifetime/time.Second) {
		return phoneSessionRecord{}, ErrStore
	}
	if _, ok := phoneTokenHash(session.CSRF); !ok {
		return phoneSessionRecord{}, ErrStore
	}
	if hash, err := hex.DecodeString(digest); err != nil || len(hash) != 32 || hex.EncodeToString(hash) != digest {
		return phoneSessionRecord{}, ErrStore
	}
	return session, nil
}

// phoneSession joins both authenticated rows; changing an index cannot select a
// different identity. The private key is retained only inside the Events owner.
func (s *Service) phoneSession(ctx context.Context, a *invocation, credential string) (PhoneSession, *identity.Identity, string, error) {
	digest, ok := phoneDigest(credential)
	if !ok {
		return PhoneSession{}, nil, "", ErrPhoneSession
	}
	var guest, sessionCipher, keyCipher string
	var expires int64
	err := a.db.QueryRowContext(ctx, "SELECT s.guest,s.expires,s.record,g.record FROM phone_sessions s JOIN phone_guests g ON g.public=s.guest WHERE s.digest=?", digest).Scan(&guest, &expires, &sessionCipher, &keyCipher)
	if errors.Is(err, sql.ErrNoRows) {
		return PhoneSession{}, nil, "", ErrPhoneSession
	}
	if err != nil {
		return PhoneSession{}, nil, "", err
	}
	session, err := s.decodePhoneSession(ctx, digest, guest, expires, sessionCipher)
	if err != nil {
		return PhoneSession{}, nil, "", err
	}
	now := time.Now().Unix()
	if now < session.CreatedAt || now >= expires {
		return PhoneSession{}, nil, "", ErrPhoneSession
	}
	key, id, err := s.decodePhoneKey(ctx, guest, keyCipher)
	if err != nil {
		return PhoneSession{}, nil, "", err
	}
	if key.CreatedAt > session.CreatedAt {
		return PhoneSession{}, nil, "", ErrStore
	}
	return PhoneSession{Guest: phoneGuest(key), ExpiresAt: expires, CSRFToken: session.CSRF}, id, digest, nil
}

func (s *Service) PhoneSession(ctx context.Context, credential string) (PhoneSession, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return PhoneSession{}, err
	}
	defer release()
	session, _, _, err := s.phoneSession(ctx, a, credential)
	return session, err
}

func phoneCSRF(session PhoneSession, csrf string) bool {
	return len(csrf) == 43 && subtle.ConstantTimeCompare([]byte(session.CSRFToken), []byte(csrf)) == 1
}

func (s *Service) AuthorizePhoneMutation(ctx context.Context, credential, csrf string) (PhoneSession, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return PhoneSession{}, err
	}
	defer release()
	session, _, _, err := s.phoneSession(ctx, a, credential)
	if err != nil {
		return PhoneSession{}, err
	}
	if !phoneCSRF(session, csrf) {
		return PhoneSession{}, ErrPhoneSession
	}
	return session, nil
}

func (s *Service) RevokePhoneSession(ctx context.Context, credential, csrf string) error {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	a.phoneEvidence.Lock()
	defer a.phoneEvidence.Unlock()
	session, _, digest, err := s.phoneSession(ctx, a, credential)
	if err != nil {
		return err
	}
	if !phoneCSRF(session, csrf) {
		return ErrPhoneSession
	}
	_, err = a.db.ExecContext(ctx, "DELETE FROM phone_sessions WHERE digest=?", digest)
	if err == nil {
		a.revokePhoneFiles(digest, "")
	}
	return err
}

// RevokePhoneGuestSessions is an operator capability, not a phone mutation. It
// keeps the host-held key for the future message owner while revoking all access.
func (s *Service) RevokePhoneGuestSessions(ctx context.Context, public string) error {
	key, err := hex.DecodeString(public)
	if err != nil || len(key) != 32 || hex.EncodeToString(key) != public {
		return ErrPhoneSession
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	a.phoneEvidence.Lock()
	defer a.phoneEvidence.Unlock()
	_, err = a.db.ExecContext(ctx, "DELETE FROM phone_sessions WHERE guest=?", public)
	if err == nil {
		a.revokePhoneFiles("", public)
	}
	return err
}

func (s *Service) PhoneGuests(ctx context.Context) ([]PhoneGuest, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	rows, err := a.db.QueryContext(ctx, "SELECT public,record FROM phone_guests ORDER BY public LIMIT ?", MaxPhoneGuests+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	guests := make([]PhoneGuest, 0)
	for rows.Next() {
		var public, cipher string
		if err := rows.Scan(&public, &cipher); err != nil {
			return nil, err
		}
		key, _, err := s.decodePhoneKey(ctx, public, cipher)
		if err != nil || len(guests) >= MaxPhoneGuests {
			return nil, ErrStore
		}
		guests = append(guests, phoneGuest(key))
	}
	return guests, rows.Err()
}

func (s *Service) validatePhoneStore(ctx context.Context, tx *sql.Tx) error {
	guests := make(map[string]int64)
	rows, err := tx.QueryContext(ctx, "SELECT public,record FROM phone_guests LIMIT ?", MaxPhoneGuests+1)
	if err != nil {
		return err
	}
	for rows.Next() {
		var public, encrypted string
		if err := rows.Scan(&public, &encrypted); err != nil {
			_ = rows.Close()
			return err
		}
		key, _, err := s.decodePhoneKey(ctx, public, encrypted)
		_, duplicate := guests[public]
		if err != nil || duplicate || len(guests) >= MaxPhoneGuests {
			_ = rows.Close()
			return ErrStore
		}
		guests[public] = key.CreatedAt
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	rows, err = tx.QueryContext(ctx, "SELECT digest,guest,expires,record FROM phone_sessions LIMIT ?", MaxPhoneSessions+1)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	seen := make(map[string]struct{})
	for rows.Next() {
		var digest, guest, encrypted string
		var expires int64
		if err := rows.Scan(&digest, &guest, &expires, &encrypted); err != nil {
			return err
		}
		count++
		created, known := guests[guest]
		_, duplicate := seen[digest]
		if !known || duplicate || count > MaxPhoneSessions {
			return ErrStore
		}
		session, err := s.decodePhoneSession(ctx, digest, guest, expires, encrypted)
		if err != nil {
			return err
		}
		if session.CreatedAt < created {
			return ErrStore
		}
		seen[digest] = struct{}{}
	}
	return rows.Err()
}
