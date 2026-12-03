package addressbook

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
)

const contactMarker = "beacon/address-book/contact/v1:"

// MaxPetnameCharacters bounds a local name by Unicode code points.
const MaxPetnameCharacters = 80

var (
	// ErrContact means a contact name or stored identity is invalid.
	ErrContact = i18n.Errorf("contacts.errorInvalidContact")
	// ErrSafetyNumber means the supplied comparison does not match both identities.
	ErrSafetyNumber = i18n.Errorf("contacts.errorSafetyMismatch")
)

// Contact is an explicitly accepted identity, including a local encrypted name
// and human-comparison time. Its record may be expired; callers check before dialing.
type Contact struct {
	Record     Record
	Petname    string
	VerifiedAt int64
}

type contactDetails struct {
	PublicKey  string `json:"public_key"`
	Petname    string `json:"petname"`
	VerifiedAt int64  `json:"verified_at"`
}

// Accept atomically stores a valid signed record and an explicit contact choice.
// Reaccepting or refreshing addresses preserves prior identity verification.
func (b *Book) Accept(ctx context.Context, wire []byte, petname string, now time.Time) (bool, error) {
	return b.importRecord(ctx, wire, now, &petname)
}

// Contacts returns explicitly accepted identities, including expired records so
// a temporary route loss never removes a verified person from the address book.
func (b *Book) Contacts(ctx context.Context) ([]Contact, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, ErrClosed
	}
	return b.readContacts(ctx, b.db)
}

// Accepted authenticates one explicit local contact choice without enumerating
// private names or treating fresh discovery/address introduction as friendship.
func (b *Book) Accepted(ctx context.Context, public string) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return false, ErrClosed
	}
	var detailsWire, recordWire string
	err := b.db.QueryRowContext(ctx, "SELECT c.payload,r.payload FROM contacts c JOIN records r ON r.public_key=c.public_key WHERE c.public_key=?", public).Scan(&detailsWire, &recordWire)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, storeError(err)
	}
	if _, err := b.decodeDetails(ctx, public, detailsWire); err != nil {
		return false, err
	}
	if _, err := b.decrypt(ctx, public, recordWire); err != nil {
		return false, err
	}
	return true, nil
}

// Confirm records only an explicit match of the full two-identity safety number.
// Public-key trust survives later record/address updates for the same identity.
func (b *Book) Confirm(ctx context.Context, public, number string, now time.Time) error {
	expected, err := identity.SafetyNumber(b.id.NostrPublicKey().Hex(), public)
	if err != nil || len(number) > 90 || strings.ReplaceAll(number, " ", "") != strings.ReplaceAll(expected, " ", "") || now.Unix() <= 0 {
		return ErrSafetyNumber
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	details, exists, err := b.loadDetails(ctx, tx, public)
	if err != nil {
		return err
	}
	if !exists {
		return ErrContact
	}
	// A contact must still have an authentic signed identity record.
	var payload string
	if err := tx.QueryRowContext(ctx, "SELECT payload FROM records WHERE public_key=?", public).Scan(&payload); err != nil {
		return ErrStore
	}
	if _, err := b.decrypt(ctx, public, payload); err != nil {
		return err
	}
	if details.VerifiedAt > 0 {
		return nil
	}
	details.VerifiedAt = now.Unix()
	if err := b.saveDetails(ctx, tx, details); err != nil {
		return err
	}
	return storeError(tx.Commit())
}

func validPetname(name string) bool {
	if len(name) > 4*MaxPetnameCharacters || !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxPetnameCharacters || name != strings.TrimSpace(name) {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (b *Book) decodeDetails(ctx context.Context, public, payload string) (contactDetails, error) {
	if len(payload) > 4096 {
		return contactDetails{}, ErrStore
	}
	plain, err := b.id.Signer().Decrypt(ctx, payload, b.id.NostrPublicKey())
	if err != nil || !strings.HasPrefix(plain, contactMarker) {
		return contactDetails{}, ErrStore
	}
	encoded := strings.TrimPrefix(plain, contactMarker)
	var details contactDetails
	if json.Unmarshal([]byte(encoded), &details) != nil || details.PublicKey != public || details.VerifiedAt < 0 || !validPetname(details.Petname) {
		return contactDetails{}, ErrStore
	}
	canonical, err := json.Marshal(details)
	if err != nil || string(canonical) != encoded {
		return contactDetails{}, ErrStore
	}
	return details, nil
}

func (b *Book) loadDetails(ctx context.Context, tx *sql.Tx, public string) (contactDetails, bool, error) {
	var payload string
	err := tx.QueryRowContext(ctx, "SELECT payload FROM contacts WHERE public_key=?", public).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return contactDetails{PublicKey: public}, false, nil
	}
	if err != nil {
		return contactDetails{}, false, storeError(err)
	}
	details, err := b.decodeDetails(ctx, public, payload)
	return details, true, err
}

func (b *Book) saveDetails(ctx context.Context, tx *sql.Tx, details contactDetails) error {
	encoded, err := json.Marshal(details)
	if err != nil {
		return err
	}
	payload, err := b.id.Signer().Encrypt(ctx, contactMarker+string(encoded), b.id.NostrPublicKey())
	if err != nil {
		return storeError(err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO contacts(public_key,payload) VALUES(?,?) ON CONFLICT(public_key) DO UPDATE SET payload=excluded.payload`, details.PublicKey, payload)
	return storeError(err)
}

func (b *Book) readContacts(ctx context.Context, reader recordReader) ([]Contact, error) {
	rows, err := reader.QueryContext(ctx, `SELECT c.public_key,c.payload,r.payload FROM contacts c LEFT JOIN records r ON r.public_key=c.public_key ORDER BY c.public_key LIMIT ?`, MaxRecords+1)
	if err != nil {
		return nil, storeError(err)
	}
	defer func() { _ = rows.Close() }()
	result := []Contact{}
	for rows.Next() {
		var public, detailsWire, recordWire string
		if err := rows.Scan(&public, &detailsWire, &recordWire); err != nil {
			return nil, ErrStore
		}
		details, err := b.decodeDetails(ctx, public, detailsWire)
		if err != nil {
			return nil, err
		}
		record, err := b.decrypt(ctx, public, recordWire)
		if err != nil || len(result) >= MaxRecords {
			return nil, ErrStore
		}
		result = append(result, Contact{Record: record.record, Petname: details.Petname, VerifiedAt: details.VerifiedAt})
	}
	if err := rows.Err(); err != nil {
		return nil, storeError(err)
	}
	return result, nil
}
