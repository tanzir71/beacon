package links

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/event"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const recordExchangeProtocol protocol.ID = "/beacon/peer-records/1.0.0"

type recordExchangeStore interface {
	Import(context.Context, []byte, time.Time) (bool, error)
	PublishLocal(context.Context, []string, time.Time) ([]byte, bool, error)
	ExchangePage(context.Context, int, int) ([][]byte, int, error)
}

type roleExchangeStore interface {
	recordExchangeStore
	PublishLocalRoles(context.Context, []string, []string, time.Time) ([]byte, bool, error)
}

type recordExchangeScope struct {
	s                            *Service
	r                            *serviceScope
	store                        recordExchangeStore
	mu                           sync.Mutex
	wire                         []byte
	addresses                    []string
	roles                        []string
	revision                     uint64
	issued, expires              int64
	completed, imported, refused uint64
	wake                         chan struct{}
	subscription                 event.Subscription
	addressChanges               chan struct{}
	closeOnce                    sync.Once
	outbound                     map[peer.ID]*recordExchangeOperation
}

func (x *recordExchangeScope) allowed() bool {
	return x.r.ctx.Err() == nil && (x.r.gater.ordinaryLANAllowed() || x.r.gater.ordinaryWANAllowed() || x.r.gater.mailboxAllowed())
}
func (x *recordExchangeScope) signal() {
	select {
	case x.wake <- struct{}{}:
	default:
	}
}
func (x *recordExchangeScope) refuse() { x.mu.Lock(); x.refused++; x.mu.Unlock() }
func (x *recordExchangeScope) close()  { x.closeOnce.Do(func() { _ = x.subscription.Close() }) }
func (x *recordExchangeScope) current() ([]byte, uint64) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if time.Now().Unix() >= x.expires || time.Now().Unix() < x.issued-int64(addressbook.FutureSkew/time.Second) || !slices.Equal(x.roles, x.r.gater.publishedRoles()) {
		return nil, x.revision
	}
	return bytes.Clone(x.wire), x.revision
}
func (x *recordExchangeScope) snapshot() policy.RecordSnapshot {
	x.mu.Lock()
	defer x.mu.Unlock()
	current := time.Now().Unix() < x.expires && time.Now().Unix() >= x.issued-int64(addressbook.FutureSkew/time.Second) && slices.Equal(x.roles, x.r.gater.publishedRoles())
	return policy.RecordSnapshot{Available: x.allowed() && len(x.wire) > 0 && current, IssuedAt: x.issued, ExpiresAt: x.expires, Completed: x.completed, Imported: x.imported, Refused: x.refused, Limits: policy.Exchange()}
}

// RecordSnapshot reads only the live scope's owned in-memory facts.
func (s *Service) RecordSnapshot() policy.RecordSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scope == nil || s.scope.ctx.Err() != nil || s.scope.exchange == nil {
		return policy.RecordSnapshot{Limits: policy.Exchange()}
	}
	return s.scope.exchange.snapshot()
}

func (x *recordExchangeScope) authenticated(conn network.Conn) (string, bool) {
	if !x.allowed() || !x.r.gater.permitsRoute(conn.RemoteMultiaddr(), conn.LocalMultiaddr()) || !x.r.gater.connectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
		return "", false
	}
	public, err := transportNostrKey(conn.RemotePublicKey())
	if err != nil {
		return "", false
	}
	if !x.r.gater.permits(conn.RemoteMultiaddr()) {
		return public, x.r.gater.publicLighthouse() || x.r.gater.rendezvousPeer(conn.RemotePeer()) || x.r.gater.observationPeer(conn.RemotePeer()) || x.r.gater.relayPeer(conn.RemotePeer()) || x.r.gater.mailboxPeer(conn.RemotePeer())
	}
	x.r.mu.Lock()
	defer x.r.mu.Unlock()
	known, ok := x.r.peers[public]
	age := time.Since(known.LastSeen)
	return public, ok && known.PeerID == conn.RemotePeer().String() && age >= 0 && age < peerFreshness
}

func (x *recordExchangeScope) readFrame(stream network.Stream) ([]byte, func(), error) {
	if !x.allowed() {
		return nil, nil, ErrDialPolicy
	}
	var header [4]byte
	if _, err := io.ReadFull(stream, header[:]); err != nil {
		return nil, nil, err
	}
	n := binary.BigEndian.Uint32(header[:])
	if n == 0 || n > policy.ExchangeFrameBytes-4 {
		return nil, nil, ErrRecordExchange
	}
	length := int(n) // #nosec G115 -- bounded to 65532 above on every platform.
	if !x.s.exchangeBudget.spend(stream.Conn().RemotePeer(), time.Now(), true, length+4, 0) {
		return nil, nil, ErrExchangeQuota
	}
	if err := stream.Scope().ReserveMemory(length, network.ReservationPriorityAlways); err != nil {
		return nil, nil, err
	}
	release := func() { stream.Scope().ReleaseMemory(length) }
	data := make([]byte, length)
	if _, err := io.ReadFull(stream, data); err != nil {
		release()
		return nil, nil, err
	}
	return data, release, nil
}
func (x *recordExchangeScope) writeFrame(stream network.Stream, data []byte) error {
	if !x.allowed() {
		return ErrDialPolicy
	}
	if len(data) == 0 || len(data) > policy.Exchange().FrameBytes-4 {
		return ErrRecordExchange
	}
	if !x.s.exchangeBudget.spend(stream.Conn().RemotePeer(), time.Now(), false, len(data)+4, 0) {
		return ErrExchangeQuota
	}
	if err := stream.Scope().ReserveMemory(len(data)+4, network.ReservationPriorityAlways); err != nil {
		return err
	}
	defer stream.Scope().ReleaseMemory(len(data) + 4)
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(data))) // #nosec G115 -- the frame size bound above is less than uint32.
	if _, err := io.Copy(stream, bytes.NewReader(header[:])); err != nil {
		return err
	}
	_, err := io.Copy(stream, bytes.NewReader(data))
	return err
}

func (x *recordExchangeScope) importRecords(ctx context.Context, wires []json.RawMessage) error {
	for _, wire := range wires {
		r, err := addressbook.Verify(wire, time.Now())
		if err != nil {
			return x.storeFailure(ctx, err)
		}
		if r.PublicKey == x.s.opts.Identity.NostrPublicKey().Hex() {
			continue
		}
		changed, err := x.store.Import(ctx, wire, time.Now())
		if errors.Is(err, addressbook.ErrFull) || errors.Is(err, addressbook.ErrExpired) {
			continue
		}
		if err != nil {
			return x.storeFailure(ctx, err)
		}
		if changed {
			x.mu.Lock()
			x.imported++
			x.mu.Unlock()
			x.r.wakeRecordRouting()
		}
	}
	return nil
}

func (x *recordExchangeScope) response(ctx context.Context, request exchangeRequest, remote string) (exchangeResponse, error) {
	own, _ := x.current()
	if len(own) == 0 {
		return exchangeResponse{}, ErrContactsUnavailable
	}
	response := exchangeResponse{Records: []json.RawMessage{own}, Next: request.Cursor}
	if !x.r.gater.ordinaryLANAllowed() && !x.r.gater.ordinaryWANAllowed() {
		return response, nil
	}
	page, next, err := x.store.ExchangePage(ctx, request.Cursor, request.Want-1)
	if err != nil {
		return exchangeResponse{}, x.storeFailure(ctx, err)
	}
	seen := map[string]bool{x.s.opts.Identity.NostrPublicKey().Hex(): true, remote: true}
	for i, wire := range page {
		r, err := addressbook.Verify(wire, time.Now())
		if err != nil {
			if errors.Is(err, addressbook.ErrExpired) {
				continue
			}
			return exchangeResponse{}, err
		}
		if seen[r.PublicKey] {
			continue
		}
		seen[r.PublicKey] = true
		response.Records = append(response.Records, json.RawMessage(wire))
		encoded, err := json.Marshal(response)
		if err != nil {
			return exchangeResponse{}, ErrRecordExchange
		}
		if len(encoded) > policy.Exchange().FrameBytes-4 {
			response.Records = response.Records[:len(response.Records)-1]
			response.Next = request.Cursor + i
			return response, nil
		}
	}
	response.Next = next
	return response, nil
}

func (x *recordExchangeScope) serve(stream network.Stream) {
	if !x.r.gater.permits(stream.Conn().RemoteMultiaddr()) && !x.r.gater.publicLighthouse() {
		x.refuse()
		_ = stream.Reset()
		return
	}
	remote, ok := x.authenticated(stream.Conn())
	if !ok || !x.s.exchangeBudget.backgroundRequest(stream.Conn().RemotePeer(), time.Now()) || !x.r.admit() {
		x.refuse()
		_ = stream.Reset()
		return
	}
	defer x.r.release()
	ctx, cancel := context.WithTimeout(x.r.ctx, requestTimeout)
	defer cancel()
	stop := watchStream(ctx, stream)
	defer stop()
	defer func() { _ = stream.Close() }()
	if err := x.handle(ctx, stream, remote); err != nil {
		x.refuse()
		_ = stream.Reset()
	}
}
func (x *recordExchangeScope) handle(ctx context.Context, stream network.Stream, remote string) error {
	data, release, err := x.readFrame(stream)
	if err != nil {
		return err
	}
	defer release()
	request, err := decodeExchangeRequest(data)
	if err != nil {
		return err
	}
	r, err := addressbook.Verify(request.Self, time.Now())
	if err != nil || r.PublicKey != remote || r.PeerID != stream.Conn().RemotePeer().String() {
		return ErrRecordExchange
	}
	if !x.s.exchangeBudget.spend(stream.Conn().RemotePeer(), time.Now(), true, 0, 1) {
		return ErrExchangeQuota
	}
	if err := x.importRecords(ctx, []json.RawMessage{request.Self}); err != nil {
		return err
	}
	localExchange := x.r.gater.ordinaryConnectionPolicy(stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) && x.r.gater.permits(stream.Conn().RemoteMultiaddr())
	if !localExchange && !x.r.gater.publicRendezvous() {
		request.Cursor, request.Want = 0, 1 // Non-directory roles serve only their signed self record.
	}
	response, err := x.response(ctx, request, remote)
	if err != nil {
		return err
	}
	if !x.s.exchangeBudget.spend(stream.Conn().RemotePeer(), time.Now(), false, 0, len(response.Records)) {
		return ErrExchangeQuota
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		return ErrRecordExchange
	}
	if err := x.writeFrame(stream, encoded); err != nil {
		return err
	}
	x.mu.Lock()
	x.completed++
	x.mu.Unlock()
	return nil
}

func validateExchangeRecords(records []json.RawMessage, remote peer.ID, now time.Time) error {
	seen := make(map[string]bool, len(records))
	for i, wire := range records {
		r, err := addressbook.Verify(wire, now)
		if err != nil || seen[r.PublicKey] || i == 0 && r.PeerID != remote.String() {
			return ErrRecordExchange
		}
		seen[r.PublicKey] = true
	}
	return nil
}

func (x *recordExchangeScope) exchange(ctx context.Context, id peer.ID, cursor int) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	for {
		if err := ctx.Err(); err != nil {
			return cursor, err
		}
		own, revision := x.current()
		if len(own) == 0 {
			return cursor, ErrContactsUnavailable
		}
		x.mu.Lock()
		if previous := x.outbound[id]; previous != nil {
			select {
			case <-previous.done:
				if previous.err == nil && previous.revision == revision && previous.cursor == cursor && time.Now().Before(previous.until) && previous.conn != nil && !previous.conn.IsClosed() {
					if _, valid := x.authenticated(previous.conn); valid {
						next := previous.next
						x.mu.Unlock()
						return next, nil
					}
				}
			default:
				done := previous.done
				x.mu.Unlock()
				select {
				case <-ctx.Done():
					return cursor, ctx.Err()
				case <-done:
					continue
				}
			}
		}
		if x.outbound == nil {
			x.outbound = make(map[peer.ID]*recordExchangeOperation)
		}
		for key, previous := range x.outbound {
			select {
			case <-previous.done:
				if previous.err != nil || !time.Now().Before(previous.until) || previous.conn == nil || previous.conn.IsClosed() {
					delete(x.outbound, key)
				}
			default:
			}
		}
		if x.outbound[id] == nil && len(x.outbound) >= x.r.gater.peerCapacity() {
			x.mu.Unlock()
			return cursor, ErrBusy
		}
		operation := &recordExchangeOperation{done: make(chan struct{}), revision: revision, cursor: cursor}
		x.outbound[id] = operation
		x.mu.Unlock()
		next, err := x.exchangeOnce(ctx, id, cursor, own, operation)
		x.mu.Lock()
		operation.next, operation.err, operation.until = next, err, time.Now().Add(15*time.Second)
		close(operation.done)
		x.mu.Unlock()
		return next, err
	}
}

// One successful response acknowledges the exact self publication on this live
// authenticated connection. Concurrent owners share it for the scheduler's
// existing 15-second refresh interval; neither a new revision nor a replacement
// connection can borrow that registration. The map is bounded to the peer cap.
type recordExchangeOperation struct {
	done         chan struct{}
	revision     uint64
	cursor, next int
	until        time.Time
	conn         network.Conn
	err          error
}

func (x *recordExchangeScope) exchangeOnce(ctx context.Context, id peer.ID, cursor int, own []byte, operation *recordExchangeOperation) (int, error) {
	if !x.allowed() || !x.r.admit() {
		return cursor, ErrBusy
	}
	defer x.r.release()
	if !x.s.exchangeBudget.backgroundRequest(id, time.Now()) {
		return cursor, ErrExchangeQuota
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	stream, err := x.r.h.NewStream(network.WithNoDial(network.WithAllowLimitedConn(ctx, "introduced relay circuit"), "authenticated peer-record exchange"), id, recordExchangeProtocol)
	if err != nil {
		return cursor, err
	}
	defer func() { _ = stream.Close() }()
	stop := watchStream(ctx, stream)
	defer stop()
	if _, ok := x.authenticated(stream.Conn()); !ok {
		_ = stream.Reset()
		return cursor, ErrPeerUnavailable
	}
	operation.conn = stream.Conn()
	request := exchangeRequest{Self: own, Cursor: cursor, Want: policy.Exchange().RecordsPerFrame}
	if !x.s.exchangeBudget.spend(id, time.Now(), false, 0, 1) {
		return cursor, ErrExchangeQuota
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return cursor, ErrRecordExchange
	}
	if err := x.writeFrame(stream, encoded); err != nil {
		return cursor, err
	}
	data, release, err := x.readFrame(stream)
	if err != nil {
		return cursor, err
	}
	defer release()
	response, err := decodeExchangeResponse(data)
	if err != nil || len(response.Records) > request.Want {
		return cursor, ErrRecordExchange
	}
	if err := validateExchangeRecords(response.Records, id, time.Now()); err != nil {
		return cursor, err
	}
	if !x.s.exchangeBudget.spend(id, time.Now(), true, 0, len(response.Records)) {
		return cursor, ErrExchangeQuota
	}
	if err := x.importRecords(ctx, response.Records); err != nil {
		return cursor, err
	}
	x.mu.Lock()
	x.completed++
	x.mu.Unlock()
	return response.Next, nil
}
