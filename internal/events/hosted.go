package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/identity"
)

const (
	hostedRouteDomain    = "beacon/hosted-identity/v1"
	hostedRouteLifetime  = 24 * time.Hour
	MaxHostedRoutes      = 500
	MaxHostedPacketBytes = 40 << 10
)

type hostedClaim struct {
	Version   int    `json:"version"`
	Host      string `json:"host"`
	ExpiresAt int64  `json:"expires_at"`
}

type hostedPacket struct {
	Version   int             `json:"version"`
	Author    string          `json:"author"`
	Recipient string          `json:"recipient"`
	Claim     *nostr.Event    `json:"claim,omitempty"`
	Payload   json.RawMessage `json:"payload"`
}

type originalOfferIDKey struct{}
type hostedControlKey struct{}
type hostedControlRef struct {
	id         string
	kind       PathKind
	generation int64
	completion bool
}

// OriginalOfferID identifies the already committed original claimed by Events'
// worker. Controls have no ID here. Adapters cannot set this private context key.
func OriginalOfferID(ctx context.Context) string {
	id, _ := ctx.Value(originalOfferIDKey{}).(string)
	return id
}

func canonicalPublic(value string) bool {
	public, err := nostr.PubKeyFromHex(value)
	return err == nil && public.Hex() == value
}

func (s *Service) verifyHostedClaim(event nostr.Event, author, host string, now time.Time) (hostedClaim, error) {
	var claim hostedClaim
	if len(event.Content) > 512 || event.Kind != nostr.KindApplicationSpecificData || event.PubKey.Hex() != author || event.ID != event.GetID() || !s.verifySignature(event) || len(event.Tags) != 1 || !slices.Equal(event.Tags[0], []string{"d", hostedRouteDomain}) || json.Unmarshal([]byte(event.Content), &claim) != nil {
		return claim, errReceipt
	}
	canonical, err := json.Marshal(claim)
	issued := int64(event.CreatedAt)
	if err != nil || !bytes.Equal(canonical, []byte(event.Content)) || claim.Version != 1 || !canonicalPublic(claim.Host) || claim.Host != host || host == author || issued <= 0 || issued > now.Unix()+5 || claim.ExpiresAt != issued+int64(hostedRouteLifetime/time.Second) || claim.ExpiresAt <= now.Unix() {
		return claim, errReceipt
	}
	return claim, nil
}

// PrepareHosted wraps an existing SDK packet for a held author. A phone signs a
// separate, expiring host binding; a computer uses its secured transport key.
// This contains no addresses and grants no connection or dial authority.
func (s *Service) PrepareHosted(ctx context.Context, author, recipient string, payload []byte) ([]byte, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.prepareHosted(ctx, a, author, recipient, payload)
}

func (s *Service) prepareHosted(ctx context.Context, a *invocation, author, recipient string, payload []byte) ([]byte, error) {
	if !canonicalPublic(author) || !canonicalPublic(recipient) || len(payload) == 0 || len(payload) > MaxPayloadBytes {
		return nil, ErrStore
	}
	key, err := s.heldPhone(ctx, a.db, author)
	if err != nil {
		return nil, errReceipt
	}
	to, _ := nostr.PubKeyFromHex(recipient)
	if _, err := s.storedWrap(to, payload, s.verifySignature); err != nil {
		return nil, err
	}
	packet := hostedPacket{Version: 1, Author: author, Recipient: recipient, Payload: bytes.Clone(payload)}
	host := s.options.Identity.NostrPublicKey().Hex()
	if author != host {
		event, err := s.hostedPhoneClaim(ctx, key)
		if err != nil {
			return nil, err
		}
		packet.Claim = &event
	}
	wire, err := json.Marshal(packet)
	if err != nil || len(wire) > MaxHostedPacketBytes {
		return nil, ErrStore
	}
	return wire, nil
}

func (s *Service) hostedPhoneClaim(ctx context.Context, key *identity.Identity) (nostr.Event, error) {
	// Stable within an hour, renewed by actual outgoing/explicit export work.
	issued := time.Now().Truncate(time.Hour).Unix()
	content, err := json.Marshal(hostedClaim{Version: 1, Host: s.options.Identity.NostrPublicKey().Hex(), ExpiresAt: issued + int64(hostedRouteLifetime/time.Second)})
	if err != nil {
		return nostr.Event{}, err
	}
	event := nostr.Event{Kind: nostr.KindApplicationSpecificData, CreatedAt: nostr.Timestamp(issued), Tags: nostr.Tags{{"d", hostedRouteDomain}}, Content: string(content)}
	err = key.Signer().SignEvent(ctx, &event)
	return event, err
}

// ReceiveHosted is only for the separately admitted secured host protocol.
// Direct ReceivePeerVia remains author-bound. No arbitrary third-party relay:
// the encrypted recipient must be this computer or one of its held phones.
func (s *Service) ReceiveHosted(ctx context.Context, arrival PathKind, securedHost string, wire []byte) ([]byte, error) {
	if arrival != PathBeacon && arrival != PathInternet {
		return nil, ErrDeliveryPaths
	}
	if !s.currentDeliveryPolicy().Allows(string(arrival), false) {
		return nil, ErrNoPath
	}
	if !canonicalPublic(securedHost) || len(wire) == 0 || len(wire) > MaxHostedPacketBytes {
		return nil, errReceipt
	}
	var packet hostedPacket
	if json.Unmarshal(wire, &packet) != nil || packet.Version != 1 || !canonicalPublic(packet.Author) || !canonicalPublic(packet.Recipient) || len(packet.Payload) == 0 || len(packet.Payload) > MaxPayloadBytes {
		return nil, errReceipt
	}
	canonical, err := json.Marshal(packet)
	if err != nil || !bytes.Equal(canonical, wire) {
		return nil, errReceipt
	}
	var claim hostedClaim
	if packet.Author == securedHost {
		if packet.Claim != nil {
			return nil, errReceipt
		}
	} else {
		if packet.Claim == nil {
			return nil, errReceipt
		}
		claim, err = s.verifyHostedClaim(*packet.Claim, packet.Author, securedHost, time.Now())
		if err != nil {
			return nil, err
		}
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	if _, err := s.heldPhone(ctx, a.db, packet.Recipient); err != nil {
		return nil, errReceipt
	}
	var checkpoint func(*sql.Tx) error
	if packet.Claim != nil {
		checkpoint = func(tx *sql.Tx) error { return s.saveHostedRoute(ctx, tx, *packet.Claim, claim) }
	}
	var reply []byte
	if packet.Recipient == s.options.Identity.NostrPublicKey().Hex() {
		author, _ := nostr.PubKeyFromHex(packet.Author)
		_, reply, err = s.receiveEventCheckpoint(ctx, &author, packet.Payload, a, arrival, "", checkpoint)
	} else {
		reply, err = s.receivePhonePacket(ctx, a, packet.Recipient, packet.Author, packet.Payload, arrival, checkpoint)
	}
	if err != nil || len(reply) == 0 {
		return nil, err
	}
	return s.prepareHosted(ctx, a, packet.Recipient, packet.Author, reply)
}

func (s *Service) saveHostedRoute(ctx context.Context, tx *sql.Tx, event nostr.Event, claim hostedClaim) error {
	public := event.PubKey.Hex()
	var count int
	old, _, err := s.readHostedRoute(ctx, tx, public)
	if err == nil {
		if event.CreatedAt < old.CreatedAt {
			return nil
		}
		if event.CreatedAt == old.CreatedAt && event.ID != old.ID {
			return errReceipt
		}
		if event.ID == old.ID {
			return nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if errors.Is(err, sql.ErrNoRows) {
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM hosted_routes").Scan(&count); err != nil {
			return err
		}
		if count >= MaxHostedRoutes {
			// Retain historical bindings as non-dialing ciphertext hints until
			// capacity is needed. A new signed claim can reclaim one expired slot.
			result, err := tx.ExecContext(ctx, "DELETE FROM hosted_routes WHERE public IN (SELECT public FROM hosted_routes WHERE expires<=? ORDER BY expires,public LIMIT 1)", time.Now().Unix())
			if err != nil {
				return err
			}
			reclaimed, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if reclaimed != 1 {
				return ErrBusy
			}
		}
	}
	plain, err := json.Marshal(event)
	if err != nil {
		return err
	}
	encrypted, err := s.options.Identity.Signer().Encrypt(ctx, string(plain), s.options.Identity.NostrPublicKey())
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO hosted_routes(public,host,expires,record) VALUES(?,?,?,?) ON CONFLICT(public) DO UPDATE SET host=excluded.host,expires=excluded.expires,record=excluded.record`, public, claim.Host, claim.ExpiresAt, encrypted)
	return err
}

func (s *Service) readHostedRoute(ctx context.Context, q phoneQuery, public string) (nostr.Event, hostedClaim, error) {
	var event nostr.Event
	var claim hostedClaim
	var host, record string
	var expires int64
	if err := q.QueryRowContext(ctx, "SELECT host,expires,record FROM hosted_routes WHERE public=?", public).Scan(&host, &expires, &record); err != nil {
		return event, claim, err
	}
	if s.decryptPhone(ctx, record, &event) != nil {
		return event, claim, ErrStore
	}
	// Authenticate expired records too; expiry only affects route selection.
	claim, err := s.verifyHostedClaim(event, public, host, time.Unix(int64(event.CreatedAt), 0))
	if err != nil || claim.ExpiresAt != expires {
		return event, claim, ErrStore
	}
	return event, claim, nil
}

// HostedHost supplies only a phone-signed host key, never dialable addresses.
func (s *Service) HostedHost(ctx context.Context, recipient string) (string, bool, error) {
	route, err := s.HostedRoute(ctx, recipient)
	return route.Host, route.ExpiresAt > 0, err
}

type HostedRoute struct {
	Host      string `json:"host"`
	ExpiresAt int64  `json:"expires_at"`
	issuedAt  int64
}

func (s *Service) HostedRoute(ctx context.Context, recipient string) (HostedRoute, error) {
	route, err := s.HostedRouteHint(ctx, recipient)
	if err != nil {
		return HostedRoute{}, err
	}
	if route.ExpiresAt <= time.Now().Unix() || route.issuedAt > time.Now().Unix()+5 {
		return HostedRoute{Host: recipient}, nil
	}
	return route, nil
}

// HostedRouteHint authenticates a historical binding but grants no live route
// or dial permission. An adapter may offer ciphertext only on an independently
// current admitted connection; a fresh phone-signed response renews the route.
func (s *Service) HostedRouteHint(ctx context.Context, recipient string) (HostedRoute, error) {
	if !canonicalPublic(recipient) {
		return HostedRoute{}, errReceipt
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return HostedRoute{}, err
	}
	defer release()
	event, claim, err := s.readHostedRoute(ctx, a.db, recipient)
	if errors.Is(err, sql.ErrNoRows) {
		return HostedRoute{Host: recipient}, nil
	}
	if err != nil {
		return HostedRoute{}, err
	}
	return HostedRoute{Host: claim.Host, ExpiresAt: claim.ExpiresAt, issuedAt: int64(event.CreatedAt)}, nil
}

// HostedConfirmed prevents an ordinary host ACK or a receipt for some other
// message/lane from completing an original's callback evidence.
func (s *Service) HostedConfirmed(ctx context.Context, author, recipient, id string, kind PathKind) (bool, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	var message Message
	if author == s.options.Identity.NostrPublicKey().Hex() {
		var record string
		if err := a.db.QueryRowContext(ctx, "SELECT record FROM messages WHERE id=? AND outgoing=1", id).Scan(&record); err != nil {
			return false, err
		}
		message, err = s.decrypt(ctx, id, record)
	} else {
		key, keyErr := s.heldPhone(ctx, a.db, author)
		if keyErr != nil {
			return false, keyErr
		}
		entry, entryErr := s.phoneCodec(a, key).phoneEntry(ctx, a.db, author, id)
		if entryErr != nil {
			return false, entryErr
		}
		if entry.outgoing != 1 {
			return false, ErrStore
		}
		message = entry.message
	}
	if err != nil {
		return false, err
	}
	return message.From == author && message.To == recipient && message.Status == "delivered" && slices.ContainsFunc(message.Receipts, func(receipt DeviceReceipt) bool { return receipt.Kind == kind }), nil
}

// HostedAcknowledged binds success to the worker's exact original/control.
// Receipts require a signed terminal proof; a historical host's bare ACK can
// never retire receipt or completion work after its phone binding has expired.
func (s *Service) HostedAcknowledged(ctx context.Context, author, recipient, securedHost string, kind PathKind) (bool, error) {
	if id := OriginalOfferID(ctx); id != "" {
		return s.HostedConfirmed(ctx, author, recipient, id, kind)
	}
	ref, ok := ctx.Value(hostedControlKey{}).(hostedControlRef)
	if !ok {
		return false, nil
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	var value receiptOutbox
	if author == s.options.Identity.NostrPublicKey().Hex() {
		value, err = s.readControlOutbox(ctx, a.db, ref.id, ref.completion)
	} else {
		key, keyErr := s.heldPhone(ctx, a.db, author)
		if keyErr != nil {
			return false, keyErr
		}
		entry, entryErr := s.phoneCodec(a, key).phoneEntry(ctx, a.db, author, ref.id)
		if entryErr != nil {
			return false, entryErr
		}
		value = entry.receipts
		if ref.completion {
			value = entry.completions
		}
	}
	if err != nil {
		return false, err
	}
	item := phoneReturn(&value, ref.kind)
	if item == nil || item.Generation != ref.generation || value.Recipient != recipient {
		return false, nil
	}
	if !ref.completion {
		return item.Consumed, nil
	}
	if recipient == securedHost {
		return true, nil
	}
	event, claim, err := s.readHostedRoute(ctx, a.db, recipient)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return claim.Host == securedHost && claim.ExpiresAt > time.Now().Unix() && int64(event.CreatedAt) <= time.Now().Unix()+5, nil
}

func (s *Service) validateHostedRoutes(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "SELECT public FROM hosted_routes LIMIT ?", MaxHostedRoutes+1)
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var public string
		if err := rows.Scan(&public); err != nil {
			_ = rows.Close()
			return err
		}
		keys = append(keys, public)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	if len(keys) > MaxHostedRoutes {
		return ErrStore
	}
	for _, public := range keys {
		if _, _, err := s.readHostedRoute(ctx, tx, public); err != nil {
			return err
		}
	}
	return nil
}
