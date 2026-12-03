package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
)

const receiptOutboxMarker = "beacon/events/receipt-outbox/v1"
const receiptCompletionOutboxMarker = "beacon/events/receipt-completions/v1"
const maxReceiptPacketBytes = 4096

// ReceiptOffer is a private copy and an invocation-bound completion lease.
// Kind describes original arrival, not the policy for returning the control.
type ReceiptOffer struct {
	Recipient     string
	Payload       []byte
	Kind          PathKind
	NextAttemptAt int64
	id            string
	kind          PathKind
	generation    int64
	scope         *invocation
	completion    bool
	parent        string
}

type receiptReturn struct {
	Kind         PathKind      `json:"kind"`
	Packet       []byte        `json:"packet"`
	Generation   int64         `json:"generation"`
	Pending      bool          `json:"pending"`
	Next         int64         `json:"next"`
	ReceiptID    string        `json:"receipt_id,omitempty"`
	Consumed     bool          `json:"consumed,omitempty"`
	OfflineProof []byte        `json:"offline_proof,omitempty"`
	Mailboxes    []MailboxFact `json:"mailboxes,omitempty"`
}

type receiptOutbox struct {
	Marker    string          `json:"marker"`
	MessageID string          `json:"message_id"`
	Recipient string          `json:"recipient"`
	Returns   []receiptReturn `json:"returns"`
}

func (value receiptOutbox) index() (pending int, next int64) {
	for _, item := range value.Returns {
		if item.Pending {
			pending++
			if next == 0 || item.Next < next {
				next = item.Next
			}
		}
	}
	return pending, next
}

func (s *Service) decryptControlOutbox(ctx context.Context, id, encrypted string, pending int, next int64, completion bool) (receiptOutbox, error) {
	return s.decryptControlOutboxWith(ctx, id, encrypted, pending, next, completion, s.verifySignature)
}

func (s *Service) decryptControlOutboxWith(ctx context.Context, id, encrypted string, pending int, next int64, completion bool, signature func(nostr.Event) bool) (receiptOutbox, error) {
	var value receiptOutbox
	marker := receiptOutboxMarker
	if completion {
		marker = receiptCompletionOutboxMarker
	}
	if len(encrypted) > maxRecordBytes {
		return value, ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, encrypted, s.options.Identity.NostrPublicKey())
	if err != nil || json.Unmarshal([]byte(plain), &value) != nil || value.Marker != marker || value.MessageID != id || !canonicalEventID(id) || len(value.Returns) == 0 || len(value.Returns) > MaxDeliveryPaths {
		return receiptOutbox{}, ErrStore
	}
	pub, err := nostr.PubKeyFromHex(value.Recipient)
	if err != nil || pub.Hex() != value.Recipient {
		return receiptOutbox{}, ErrStore
	}
	mailboxFacts := 0
	for index, item := range value.Returns {
		if completion && (!canonicalEventID(item.ReceiptID) || item.Consumed) || !completion && item.ReceiptID != "" || item.Consumed && item.Pending {
			return receiptOutbox{}, ErrStore
		}
		family, _ := item.Kind.policy()
		var wrap nostr.Event
		if family == "" || index > 0 && item.Kind <= value.Returns[index-1].Kind || item.Generation <= 0 || item.Pending && item.Next <= 0 || !item.Pending && item.Next != 0 || len(item.Packet) == 0 || len(item.Packet) > maxReceiptPacketBytes || json.Unmarshal(item.Packet, &wrap) != nil || !s.validOuterWith(wrap, false, signature) || !hasRecipient(wrap.Tags, pub) {
			return receiptOutbox{}, ErrStore
		}
		mailboxFacts += len(item.Mailboxes)
		if mailboxFacts > MaxMailboxFacts {
			return receiptOutbox{}, ErrStore
		}
		for i, fact := range item.Mailboxes {
			_, mailbox := fact.Kind.policy()
			if !mailbox || i > 0 && mailboxFactOrder(item.Mailboxes[i-1], fact) >= 0 || !validMailboxAcceptance(fact.Acceptance, fact.Acceptance.Mailbox, value.Recipient, wrap.ID.Hex(), time.Unix(fact.Acceptance.StoredAt, 0), false, signature) {
				return receiptOutbox{}, ErrStore
			}
		}
		if len(item.OfflineProof) > 0 {
			proof, err := parseOfflineProof(item.OfflineProof, signature)
			if err != nil || completion || !item.Consumed || proof.PubKey != s.options.Identity.NostrPublicKey() || proof.Tags[2][1] != value.Recipient || proof.Tags[3][1] != id || PathKind(proof.Tags[4][1]) != item.Kind {
				return receiptOutbox{}, ErrStore
			}
		}
	}
	actualPending, actualNext := value.index()
	if actualPending != pending || actualNext != next {
		return receiptOutbox{}, ErrStore
	}
	return value, nil
}

func (s *Service) writeReceiptOutbox(ctx context.Context, tx *sql.Tx, value receiptOutbox) error {
	return s.writeControlOutbox(ctx, tx, value, false)
}

func (s *Service) writeControlOutbox(ctx context.Context, tx *sql.Tx, value receiptOutbox, completion bool) error {
	plain, err := json.Marshal(value)
	if err != nil {
		return err
	}
	encrypted, err := s.options.Identity.Signer().Encrypt(ctx, string(plain), s.options.Identity.NostrPublicKey())
	if err != nil || len(encrypted) > maxRecordBytes {
		return ErrStore
	}
	pending, next := value.index()
	query := `INSERT INTO receipt_outbox(id,record,pending,next) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET record=excluded.record,pending=excluded.pending,next=excluded.next`
	if completion {
		query = `INSERT INTO receipt_completions(id,record,pending,next) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET record=excluded.record,pending=excluded.pending,next=excluded.next`
	}
	_, err = tx.ExecContext(ctx, query, value.MessageID, encrypted, pending, next)
	return err
}

func (s *Service) readReceiptOutbox(ctx context.Context, tx *sql.Tx, id string) (receiptOutbox, error) {
	return s.readControlOutbox(ctx, tx, id, false)
}

func (s *Service) readControlOutbox(ctx context.Context, q phoneQuery, id string, completion bool) (receiptOutbox, error) {
	var encrypted string
	var pending int
	var next int64
	query := "SELECT record,pending,next FROM receipt_outbox WHERE id=?"
	if completion {
		query = "SELECT record,pending,next FROM receipt_completions WHERE id=?"
	}
	if err := q.QueryRowContext(ctx, query, id).Scan(&encrypted, &pending, &next); err != nil {
		return receiptOutbox{}, err
	}
	return s.decryptControlOutbox(ctx, id, encrypted, pending, next, completion)
}

func (s *Service) queueReceipt(ctx context.Context, tx *sql.Tx, m Message, rumor nostr.Event, kind PathKind) ([]byte, error) {
	value, err := s.readReceiptOutbox(ctx, tx, m.ID)
	if errors.Is(err, sql.ErrNoRows) {
		var rows int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM receipt_outbox").Scan(&rows); err != nil {
			return nil, err
		}
		if rows >= MaxMessages {
			return nil, ErrBusy
		}
		value = receiptOutbox{Marker: receiptOutboxMarker, MessageID: m.ID, Recipient: m.From}
	} else if err != nil {
		return nil, err
	}
	if value.Recipient != m.From || m.To != s.options.Identity.NostrPublicKey().Hex() {
		return nil, ErrStore
	}
	index := slices.IndexFunc(value.Returns, func(item receiptReturn) bool { return item.Kind == kind })
	if index >= 0 && value.Returns[index].Consumed {
		return bytes.Clone(value.Returns[index].Packet), nil
	}
	if index < 0 && len(value.Returns) >= MaxDeliveryPaths {
		// A fifth actual arrival cannot expand retained lane evidence. The
		// existing canonical message and four authenticated returns stay intact.
		return nil, nil
	}
	if index < 0 || !value.Returns[index].Pending {
		var pending int
		if err := tx.QueryRowContext(ctx, "SELECT (SELECT coalesce(sum(pending),0) FROM receipt_outbox)+(SELECT coalesce(sum(receipt_pending),0) FROM phone_messages)").Scan(&pending); err != nil {
			return nil, err
		}
		if pending >= MaxQueued {
			return nil, ErrBusy
		}
	}
	if index < 0 {
		if len(value.Returns) >= MaxDeliveryPaths {
			return nil, ErrStore
		}
		packet, err := s.prepareReceipt(ctx, rumor, kind)
		if err != nil {
			return nil, err
		}
		if len(packet) > maxReceiptPacketBytes {
			return nil, ErrStore
		}
		value.Returns = append(value.Returns, receiptReturn{Kind: kind, Packet: packet})
		index = len(value.Returns) - 1
	}
	item := &value.Returns[index]
	if item.Generation == math.MaxInt64 {
		return nil, ErrStore
	}
	item.Generation++
	item.Mailboxes = nil // An original replay explicitly requests another return.
	item.Pending, item.Next = true, max(time.Now().UnixMilli(), int64(1))
	packet := bytes.Clone(item.Packet)
	slices.SortFunc(value.Returns, func(a, b receiptReturn) int { return strings.Compare(string(a.Kind), string(b.Kind)) })
	if err := s.writeReceiptOutbox(ctx, tx, value); err != nil {
		return nil, err
	}
	return packet, nil
}

// Startup retains only these associations from message rows authenticated in its
// own transaction. Bodies and decrypted records are not retained in this index.
type controlMessageBinding struct {
	from, to string
	outgoing int
	receipts [MaxDeliveryPaths]PathKind
}

func messageControlBinding(m Message, outgoing int) controlMessageBinding {
	value := controlMessageBinding{from: m.From, to: m.To, outgoing: outgoing}
	for index, receipt := range m.Receipts {
		value.receipts[index] = receipt.Kind
	}
	return value
}

func (s *Service) validateControlOutboxWith(ctx context.Context, tx *sql.Tx, completion bool, signature func(nostr.Event) bool, messages map[string]controlMessageBinding) error {
	query := "SELECT id,record,pending,next FROM receipt_outbox LIMIT ?"
	if completion {
		query = "SELECT id,record,pending,next FROM receipt_completions LIMIT ?"
	}
	rows, err := tx.QueryContext(ctx, query, MaxMessages+1)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	count, totalPending := 0, 0
	for rows.Next() {
		var id, encrypted string
		var pending int
		var next int64
		if err := rows.Scan(&id, &encrypted, &pending, &next); err != nil {
			return err
		}
		value, err := s.decryptControlOutboxWith(ctx, id, encrypted, pending, next, completion, signature)
		if err != nil {
			return err
		}
		count++
		totalPending += pending
		if count > MaxMessages || totalPending > MaxQueued {
			return ErrStore
		}
		binding, exists := messages[value.MessageID]
		if !exists {
			return ErrStore
		}
		if err := s.validateControlMessageBinding(value, completion, binding); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Service) validateControlBinding(ctx context.Context, tx *sql.Tx, value receiptOutbox, completion bool) error {
	var record string
	var outgoing int
	if err := tx.QueryRowContext(ctx, "SELECT record,outgoing FROM messages WHERE id=?", value.MessageID).Scan(&record, &outgoing); err != nil {
		return ErrStore
	}
	m, err := s.decrypt(ctx, value.MessageID, record)
	if err != nil {
		return ErrStore
	}
	return s.validateControlMessageBinding(value, completion, messageControlBinding(m, outgoing))
}

func (s *Service) validateControlMessageBinding(value receiptOutbox, completion bool, binding controlMessageBinding) error {
	if !completion && (binding.from != value.Recipient || binding.to != s.options.Identity.NostrPublicKey().Hex()) || completion && (binding.to != value.Recipient || binding.from != s.options.Identity.NostrPublicKey().Hex()) {
		return ErrStore
	}
	if completion {
		if binding.outgoing != 1 {
			return ErrStore
		}
		for _, item := range value.Returns {
			if !slices.Contains(binding.receipts[:], item.Kind) {
				return ErrStore
			}
		}
	}
	return nil
}

// PendingReceipts returns at most QueryLimit independent, private copies. Due
// times are persisted: selecting a snapshot does not itself claim or send work.
func (s *Service) PendingReceipts(ctx context.Context) ([]ReceiptOffer, error) {
	return s.pendingControls(ctx, false)
}

// PendingReceiptCompletions returns private terminal-control offers. They are
// not receipt-retirement leases and cannot be passed to AcknowledgeReceipt.
func (s *Service) PendingReceiptCompletions(ctx context.Context) ([]ReceiptOffer, error) {
	return s.pendingControls(ctx, true)
}

func (s *Service) pendingControls(ctx context.Context, completion bool) ([]ReceiptOffer, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	query := "SELECT id,record,pending,next FROM receipt_outbox WHERE pending>0 ORDER BY next,id LIMIT ?"
	if completion {
		query = "SELECT id,record,pending,next FROM receipt_completions WHERE pending>0 ORDER BY next,id LIMIT ?"
	}
	rows, err := a.db.QueryContext(ctx, query, QueryLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	offers := make([]ReceiptOffer, 0)
	for len(offers) < QueryLimit && rows.Next() {
		var id, encrypted string
		var pending int
		var next int64
		if err := rows.Scan(&id, &encrypted, &pending, &next); err != nil {
			return nil, err
		}
		value, err := s.decryptControlOutbox(ctx, id, encrypted, pending, next, completion)
		if err != nil {
			return nil, err
		}
		for _, item := range value.Returns {
			if item.Pending && len(offers) < QueryLimit {
				offers = append(offers, ReceiptOffer{Recipient: value.Recipient, Payload: bytes.Clone(item.Packet), Kind: item.Kind, NextAttemptAt: item.Next, id: id, kind: item.Kind, generation: item.Generation, scope: a, completion: completion, parent: item.ReceiptID})
			}
		}
	}
	return offers, rows.Err()
}

// AcknowledgeReceipt retires a return ONLY after the original sender consumed it.
// Relay/forwarding acceptance is insufficient. The signed packet remains stored
// for duplicate originals. Stale generations/invocations cannot clear newer work.
func (s *Service) AcknowledgeReceipt(ctx context.Context, offer ReceiptOffer) (bool, error) {
	if offer.scope == nil || offer.completion {
		return false, ErrStore
	}
	a, ctx, release, err := s.acquireFor(ctx, offer.scope)
	if err != nil {
		return false, err
	}
	defer release()
	return s.updateReceiptOffer(ctx, a, offer, true)
}

func (s *Service) updateReceiptOffer(ctx context.Context, a *invocation, offer ReceiptOffer, acknowledged bool) (bool, error) {
	return s.updateControlOffer(ctx, a, offer, acknowledged, false)
}

func (s *Service) updateControlOffer(ctx context.Context, a *invocation, offer ReceiptOffer, acknowledged, completion bool) (bool, error) {
	if offer.Kind != offer.kind || offer.completion != completion {
		return false, ErrStore
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	value, err := s.readControlOutbox(ctx, tx, offer.id, completion)
	if err != nil {
		return false, err
	}
	index := slices.IndexFunc(value.Returns, func(item receiptReturn) bool { return item.Kind == offer.Kind })
	if index < 0 || value.Recipient != offer.Recipient {
		return false, ErrStore
	}
	item := &value.Returns[index]
	if !item.Pending || item.Generation != offer.generation {
		return false, nil
	}
	if acknowledged {
		item.Pending, item.Next = false, 0
	} else {
		if item.Next > time.Now().UnixMilli() {
			return false, nil
		}
		item.Next = time.Now().Add(4 * time.Second).UnixMilli()
	}
	if err := s.writeControlOutbox(ctx, tx, value, completion); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	if acknowledged {
		a.admissionReleased()
	}
	return true, nil
}

func (s *Service) retryReceipt(ctx context.Context, a *invocation) error {
	return s.retryControl(ctx, a, false)
}

func (s *Service) retryControl(ctx context.Context, a *invocation, completion bool) error {
	if !s.hasDeliveryPaths() {
		return nil
	}
	var id, encrypted string
	var pending int
	var next int64
	query := "SELECT id,record,pending,next FROM receipt_outbox WHERE pending>0 AND next<=? ORDER BY next,id LIMIT 1"
	if completion {
		query = "SELECT id,record,pending,next FROM receipt_completions WHERE pending>0 AND next<=? ORDER BY next,id LIMIT 1"
	}
	err := a.db.QueryRowContext(ctx, query, time.Now().UnixMilli()).Scan(&id, &encrypted, &pending, &next)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	value, err := s.decryptControlOutbox(ctx, id, encrypted, pending, next, completion)
	if err != nil {
		return err
	}
	var offer ReceiptOffer
	var held []MailboxFact
	for _, item := range value.Returns {
		if item.Pending && item.Next == next {
			offer = ReceiptOffer{Recipient: value.Recipient, Payload: bytes.Clone(item.Packet), Kind: item.Kind, NextAttemptAt: item.Next, id: id, kind: item.Kind, generation: item.Generation, scope: a, completion: completion, parent: item.ReceiptID}
			held = item.Mailboxes
			break
		}
	}
	claimed, err := s.updateControlOffer(ctx, a, offer, false, completion)
	if err != nil || !claimed {
		return err
	}
	attemptCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	attemptCtx = context.WithValue(attemptCtx, hostedControlKey{}, hostedControlRef{id: offer.id, kind: offer.Kind, generation: offer.generation, completion: completion})
	sources, err := s.internetReturnSources(attemptCtx, a, offer)
	if err != nil {
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			return nil // This bounded attempt remains queued; the service is healthy.
		}
		return err
	}
	if len(sources) > 0 {
		attemptCtx = context.WithValue(attemptCtx, internetReturnSourcesKey{}, sources)
	}
	paths, err := s.deliveryPaths(attemptCtx, offer.Recipient)
	if err != nil {
		return err
	}
	paths = slices.DeleteFunc(paths, func(path DeliveryPath) bool { return hasLiveMailbox(Message{Mailboxes: held}, path.Kind, time.Now()) })
	results, join := startPathOffers(attemptCtx, paths, offer.Recipient, offer.Payload)
	defer join()
	var saveErr error
	for range paths {
		result := <-results
		if ctx.Err() == nil && saveErr == nil && result.err == nil && result.result.Retained != nil {
			fact, err := s.mailboxOfferFact(result.kind, offer.Recipient, offer.Payload, *result.result.Retained, result.at)
			if err != nil {
				result.err = err
			} else {
				result.result.Accepted = true
				if !completion {
					saveErr = s.retainControlMailbox(ctx, a, offer, fact)
				}
			}
		}
		if ctx.Err() == nil && saveErr == nil && result.err == nil && (result.result.Acknowledged || completion && result.result.Accepted) {
			_, saveErr = s.updateControlOffer(ctx, a, offer, true, completion)
			if saveErr != nil {
				cancel()
			}
		}
	}
	return i18n.Join(ctx.Err(), saveErr)
}

// A retained receipt remains pending until authenticated consumption. This
// private proof suppresses duplicate mailbox stores without clearing the outbox.
func (s *Service) retainControlMailbox(ctx context.Context, a *invocation, offer ReceiptOffer, fact MailboxFact) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	value, err := s.readReceiptOutbox(ctx, tx, offer.id)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(value.Returns, func(item receiptReturn) bool { return item.Kind == offer.kind })
	if index < 0 || value.Recipient != offer.Recipient {
		return ErrStore
	}
	item := &value.Returns[index]
	if !item.Pending || item.Generation != offer.generation {
		return nil
	}
	item.Mailboxes = mergeMailboxFacts(item.Mailboxes, []MailboxFact{fact})
	limitControlMailboxFacts(&value)
	if err := s.writeReceiptOutbox(ctx, tx, value); err != nil {
		return err
	}
	return tx.Commit()
}

// The cap applies across the whole control outbox, keeping four maximum-sized
// returns plus retention evidence within the original encrypted record bound.
func limitControlMailboxFacts(value *receiptOutbox) {
	type held struct {
		index int
		fact  MailboxFact
	}
	var all []held
	for index, item := range value.Returns {
		for _, fact := range item.Mailboxes {
			all = append(all, held{index, fact})
		}
	}
	if len(all) <= MaxMailboxFacts {
		return
	}
	slices.SortFunc(all, func(a, b held) int {
		if a.fact.Acceptance.ExpiresAt > b.fact.Acceptance.ExpiresAt {
			return -1
		}
		if a.fact.Acceptance.ExpiresAt < b.fact.Acceptance.ExpiresAt {
			return 1
		}
		if a.index < b.index {
			return -1
		}
		if a.index > b.index {
			return 1
		}
		return mailboxFactOrder(a.fact, b.fact)
	})
	for index := range value.Returns {
		value.Returns[index].Mailboxes = nil
	}
	for _, item := range all[:MaxMailboxFacts] {
		value.Returns[item.index].Mailboxes = mergeMailboxFacts(value.Returns[item.index].Mailboxes, []MailboxFact{item.fact})
	}
}
