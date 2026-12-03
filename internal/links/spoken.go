package links

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	msmux "github.com/multiformats/go-multistream"
	"github.com/tanzir71/beacon/internal/invite"
)

const spokenProtocol protocol.ID = "/beacon/spoken-invite/1.0.0"
const spokenRooms = 4

type spokenScope struct {
	s           *Service
	r           *serviceScope
	mu          sync.Mutex
	rooms       map[string]*spokenRoom
	offering    bool
	offerCancel context.CancelFunc
	offerDone   chan struct{}
}

type spokenRoom struct {
	owner   peer.ID
	partner chan *spokenJoin
	paired  bool
}

type spokenJoin struct {
	stream network.Stream
	done   chan struct{}
	err    error
}

type spokenRequest struct {
	Version   int    `json:"version"`
	Operation string `json:"operation"`
	Room      string `json:"room"`
}

func decodeSpokenRequest(data []byte) (spokenRequest, error) {
	var request spokenRequest
	decoder := json.NewDecoder(bytes.NewReader(data))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return request, invite.ErrSpoken
	}
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] || key != "version" && key != "operation" && key != "room" {
			return request, invite.ErrSpoken
		}
		seen[key] = true
		if decoder.Decode(new(json.RawMessage)) != nil {
			return request, invite.ErrSpoken
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return request, invite.ErrSpoken
	}
	if _, err := decoder.Token(); err != io.EOF {
		return request, invite.ErrSpoken
	}
	if json.Unmarshal(data, &request) != nil || request.Version != 1 || request.Operation != "offer" && request.Operation != "join" || !invite.ValidSpokenRoom(request.Room) {
		return request, invite.ErrSpoken
	}
	return request, nil
}

// This role uses the existing native owner, request slots, shared exchange and
// physical traffic budgets. The lighthouse sees one public word and opaque
// handshake frames; it never receives PAKE registration material or a phrase.
func (s *Service) prepareSpoken(r *serviceScope) {
	x := &spokenScope{s: s, r: r, rooms: make(map[string]*spokenRoom)}
	r.spoken = x
	if !r.gater.publicRendezvous() || r.exchange == nil {
		return
	}
	r.h.SetStreamHandler(spokenProtocol, x.serve)
}

func (x *spokenScope) read(stream network.Stream) ([]byte, func(), error) {
	var header [4]byte
	if _, err := io.ReadFull(stream, header[:]); err != nil {
		return nil, nil, err
	}
	n := binary.BigEndian.Uint32(header[:])
	if n == 0 || n > invite.SpokenFrameBytes {
		return nil, nil, invite.ErrSpoken
	}
	length := int(n) // #nosec G115 -- bounded to 8192 above.
	now := time.Now()
	if !x.s.exchangeBudget.resume(stream.Conn().RemotePeer(), now) || !x.s.exchangeBudget.spend(stream.Conn().RemotePeer(), now, true, length+4, 0) {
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

func (x *spokenScope) write(stream network.Stream, data []byte) error {
	if len(data) > invite.SpokenFrameBytes {
		return invite.ErrSpoken
	}
	if !x.s.exchangeBudget.resume(stream.Conn().RemotePeer(), time.Now()) {
		return ErrExchangeQuota
	}
	return x.r.exchange.writeFrame(stream, data)
}

func (x *spokenScope) serve(stream network.Stream) {
	defer func() {
		if recover() != nil {
			_ = stream.Reset()
		}
	}()
	if !x.r.gater.publicRendezvous() || !x.r.gater.permitsRoute(stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) || !x.r.gater.connectionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) || !x.s.exchangeBudget.request(stream.Conn().RemotePeer(), time.Now()) || !x.r.admit() {
		_ = stream.Reset()
		return
	}
	defer x.r.release()
	ctx, cancel := context.WithTimeout(x.r.ctx, invite.SpokenLifetime)
	stopGrant := context.AfterFunc(x.r.gater.lighthouse.Context, cancel)
	watch := watchStream(ctx, stream)
	defer func() { watch(); stopGrant(); cancel(); _ = stream.Close() }()
	// Unknown clients have only the ordinary request deadline to name a room.
	if err := stream.SetDeadline(time.Now().Add(requestTimeout)); err != nil {
		_ = stream.Reset()
		return
	}
	data, release, err := x.read(stream)
	if err != nil {
		_ = stream.Reset()
		return
	}
	request, err := decodeSpokenRequest(data)
	release()
	if err != nil || !x.r.gater.publicRendezvous() {
		_ = stream.Reset()
		return
	}
	if request.Operation == "offer" {
		err = x.offer(ctx, stream, request.Room)
	} else {
		joining, stopJoining := context.WithTimeout(ctx, requestTimeout)
		err = x.join(joining, stream, request.Room)
		stopJoining()
	}
	if err != nil {
		_ = stream.Reset()
	}
}

func (x *spokenScope) offer(ctx context.Context, stream network.Stream, name string) error {
	room := &spokenRoom{owner: stream.Conn().RemotePeer(), partner: make(chan *spokenJoin, 1)}
	x.mu.Lock()
	available := len(x.rooms) < spokenRooms && x.rooms[name] == nil
	for _, existing := range x.rooms {
		if existing.owner == room.owner {
			available = false
		}
	}
	if available {
		x.rooms[name] = room
	}
	x.mu.Unlock()
	if !available {
		return invite.ErrSpoken
	}
	defer func() {
		x.mu.Lock()
		delete(x.rooms, name)
		// An owner can close just as a joiner is queued. Retire that waiter
		// even if the offer's select took its EOF/cancellation branch first.
		select {
		case waiting := <-room.partner:
			waiting.err = invite.ErrSpoken
			close(waiting.done)
		default:
		}
		x.mu.Unlock()
	}()
	if deadline, ok := ctx.Deadline(); ok {
		if err := stream.SetDeadline(deadline); err != nil {
			return err
		}
	}
	if err := x.write(stream, []byte("ready")); err != nil {
		return err
	}
	// Read the owner's next frame while waiting for a partner. A reset/close
	// must retire a cancelled room immediately, rather than occupying its slot
	// until expiry. If paired, this exact read becomes the KE2 forwarding read.
	type response struct {
		data    []byte
		release func()
		err     error
	}
	next := make(chan response, 1)
	x.r.wg.Add(1) // The admitted owner keeps WaitGroup.Add inside its live scope.
	go func() {
		var value response
		defer x.r.wg.Done()
		defer func() {
			if recover() != nil {
				value.err = invite.ErrSpoken
			}
			next <- value
		}()
		value.data, value.release, value.err = x.read(stream)
	}()
	consumed := false
	defer func() {
		if !consumed {
			_ = stream.Reset()
			value := <-next
			if value.release != nil {
				value.release()
			}
		}
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case value := <-next:
		consumed = true
		if value.release != nil {
			value.release()
		}
		return invite.ErrSpoken // Owner closed, or sent a frame before pairing.
	case partner := <-room.partner:
		defer close(partner.done)
		// Waiting for a human is bounded separately. Once paired, all four
		// fixed frames must complete within the unchanged request deadline.
		if err := stream.SetDeadline(time.Now().Add(requestTimeout)); err != nil {
			partner.err = err
			return err
		}
		for index := 0; index < 4; index++ {
			from, to := partner.stream, stream
			if index%2 == 1 {
				from, to = stream, partner.stream
			}
			var data []byte
			var release func()
			var err error
			if index == 1 {
				value := <-next
				consumed = true
				data, release, err = value.data, value.release, value.err
			} else {
				data, release, err = x.read(from)
			}
			if err == nil {
				err = x.write(to, data)
				release()
			}
			if err != nil {
				partner.err = err
				return err
			}
		}
		return nil
	}
}

func (x *spokenScope) join(ctx context.Context, stream network.Stream, name string) error {
	partner := &spokenJoin{stream: stream, done: make(chan struct{})}
	x.mu.Lock()
	room := x.rooms[name]
	allowed := room != nil && !room.paired && room.owner != stream.Conn().RemotePeer()
	if allowed {
		room.paired = true // One online guess, including a failed PAKE.
		room.partner <- partner
	}
	x.mu.Unlock()
	if !allowed {
		return invite.ErrSpoken
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-partner.done:
		return partner.err
	}
}

// A spoken flow selects a current, subject-signed rendezvous on an already
// secured direct connection. It cannot dial, resolve a name or invent a seed.
// The exact record lease also applies to LAN sockets and stops work on revoke.
func (s *Service) spokenConnection(ctx context.Context, r *serviceScope, public string) (network.Conn, context.Context, context.CancelFunc, error) {
	store, ok := s.opts.Records.(relaySourceStore)
	if !ok {
		return nil, nil, nil, ErrNoIntroduction
	}
	wire, err := store.Record(ctx, public, time.Now())
	if err != nil {
		return nil, nil, nil, err
	}
	info, proof, _, err := recordIntroduction(wire, time.Now())
	if err != nil || !proof.Rendezvous || proof.PublicKey != public {
		return nil, nil, nil, ErrNoIntroduction
	}
	for _, conn := range r.h.Network().ConnsToPeer(info.ID) {
		if conn.IsClosed() || conn.Stat().Limited {
			continue
		}
		key, authenticated := r.exchange.authenticated(conn)
		if !authenticated || key != public {
			continue
		}
		match := conn.Stat().Direction == network.DirInbound && r.gater.permits(conn.RemoteMultiaddr())
		for _, address := range info.Addrs {
			match = match || address.Equal(conn.RemoteMultiaddr())
		}
		if !match {
			continue
		}
		if !r.gater.permits(conn.RemoteMultiaddr()) {
			source := r.gater.outgoingSession(conn.RemoteMultiaddr())
			if source == nil || !source.lease.proof.Rendezvous || source.lease.proof.PublicKey != public || source.check() != nil || source.source.Load() == nil {
				continue
			}
		}
		lease, cancel, err := store.AuthorizePeerRecordFor(ctx, ctx, wire, time.Now())
		if err != nil {
			return nil, nil, nil, err
		}
		return conn, lease, cancel, nil
	}
	return nil, nil, nil, ErrPeerUnavailable
}

func (s *Service) openSpoken(ctx context.Context, r *serviceScope, public, operation, room string) (network.Stream, func(), error) {
	conn, lease, cancel, err := s.spokenConnection(ctx, r, public)
	if err != nil {
		return nil, nil, err
	}
	if !s.exchangeBudget.request(conn.RemotePeer(), time.Now()) {
		cancel()
		return nil, nil, ErrExchangeQuota
	}
	stream, err := conn.NewStream(network.WithNoDial(lease, "current signed rendezvous"))
	if err != nil {
		cancel()
		return nil, nil, err
	}
	watch := watchStream(lease, stream)
	cleanup := func() { watch(); cancel(); _ = stream.Close() }
	if err := stream.SetDeadline(time.Now().Add(requestTimeout)); err != nil {
		cleanup()
		return nil, nil, err
	}
	if _, err := msmux.SelectOneOf([]protocol.ID{spokenProtocol}, stream); err != nil {
		cleanup()
		return nil, nil, err
	}
	if err := stream.SetProtocol(spokenProtocol); err != nil {
		cleanup()
		return nil, nil, err
	}
	data, err := json.Marshal(spokenRequest{Version: 1, Operation: operation, Room: room})
	if err == nil {
		err = r.spoken.write(stream, data)
	}
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return stream, cleanup, nil
}

// OfferSpoken starts one Run-owned invitation. Returning from an HTTP/CLI
// request does not abandon the pending phrase; shutdown, source revocation,
// the two-minute deadline or one join attempt does. Nothing is persisted.
func (s *Service) OfferSpoken(ctx context.Context, public string) (invite.Invitation, error) {
	s.mu.Lock()
	r := s.scope
	s.mu.Unlock()
	if r == nil || r.spoken == nil || r.exchange == nil || !r.admit() {
		return invite.Invitation{}, ErrNotRunning
	}
	transferred := false
	defer func() {
		if !transferred {
			r.release()
		}
	}()
	x := r.spoken
	x.mu.Lock()
	available := !x.offering
	if available {
		x.offering = true
		x.offerDone = make(chan struct{})
	}
	x.mu.Unlock()
	if !available {
		return invite.Invitation{}, ErrBusy
	}
	releaseOffer := func() {
		x.mu.Lock()
		x.offering = false
		x.offerCancel = nil
		close(x.offerDone)
		x.mu.Unlock()
	}
	defer func() {
		if !transferred {
			releaseOffer()
		}
	}()
	words, err := invite.GenerateWords()
	if err != nil {
		return invite.Invitation{}, err
	}
	wire, err := s.LocalRecord(ctx)
	if err != nil {
		return invite.Invitation{}, err
	}
	sender, err := invite.NewSpokenSender(ctx, words, public, wire, time.Now())
	if err != nil {
		return invite.Invitation{}, err
	}
	defer func() {
		if !transferred {
			sender.Close()
		}
	}()
	op, cancel := context.WithDeadline(r.ctx, sender.ExpiresAt())
	x.mu.Lock()
	x.offerCancel = cancel
	x.mu.Unlock()
	startup := context.AfterFunc(ctx, cancel)
	defer startup()
	defer func() {
		if !transferred {
			cancel()
		}
	}()
	room, _ := invite.SpokenRoom(words)
	stream, cleanup, err := s.openSpoken(op, r, public, "offer", room)
	if err != nil {
		return invite.Invitation{}, err
	}
	defer func() {
		if !transferred {
			cleanup()
		}
	}()
	ready, release, err := x.read(stream)
	if err != nil {
		return invite.Invitation{}, err
	}
	defer release()
	if string(ready) != "ready" {
		return invite.Invitation{}, invite.ErrSpoken
	}
	if !startup() && ctx.Err() != nil {
		return invite.Invitation{}, ctx.Err()
	}
	if err := stream.SetDeadline(sender.ExpiresAt()); err != nil {
		return invite.Invitation{}, err
	}
	expires := sender.ExpiresAt().Unix()
	transferred = true
	go func() {
		defer r.release()
		defer func() {
			if recover() != nil {
				r.exchange.failure(invite.ErrSpoken)
			}
		}()
		defer releaseOffer()
		defer cancel()
		defer cleanup()
		defer sender.Close()
		data, release, err := x.read(stream)
		if err != nil {
			return
		}
		challenge, err := sender.Challenge(data, time.Now())
		release()
		if err != nil {
			return
		}
		if err := stream.SetDeadline(time.Now().Add(requestTimeout)); err != nil {
			return
		}
		if err := x.write(stream, challenge); err != nil {
			return
		}
		data, release, err = x.read(stream)
		if err != nil {
			return
		}
		sealed, err := sender.Seal(data, time.Now())
		release()
		if err != nil {
			return
		}
		if err := x.write(stream, sealed); err == nil {
			_ = stream.CloseWrite()
		}
	}()
	return invite.Invitation{Format: "spoken", Text: words, ExpiresAt: expires}, nil
}

// JoinSpoken returns only an authenticated, current signed record. Accepting
// it as a human contact remains the caller's separate unverified-contact step.
func (s *Service) JoinSpoken(ctx context.Context, public, words string) ([]byte, error) {
	room, err := invite.SpokenRoom(words)
	if err != nil {
		return nil, invite.ErrSpoken
	}
	s.mu.Lock()
	r := s.scope
	s.mu.Unlock()
	if r == nil || r.spoken == nil || r.exchange == nil || !r.admit() {
		return nil, ErrNotRunning
	}
	defer r.release()
	receiver, ke1, err := invite.NewSpokenReceiver(words, public)
	if err != nil {
		return nil, err
	}
	defer receiver.Close()
	op, cancel := context.WithTimeout(ctx, requestTimeout)
	stop := context.AfterFunc(r.ctx, cancel)
	defer func() { stop(); cancel() }()
	stream, cleanup, err := s.openSpoken(op, r, public, "join", room)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	x := r.spoken
	if err := x.write(stream, ke1); err != nil {
		return nil, err
	}
	ke2, release, err := x.read(stream)
	if err != nil {
		return nil, err
	}
	ke3, err := receiver.Confirm(op, ke2)
	release()
	if err != nil {
		return nil, invite.ErrSpoken
	}
	if err := x.write(stream, ke3); err != nil {
		return nil, err
	}
	sealed, release, err := x.read(stream)
	if err != nil {
		return nil, err
	}
	defer release()
	if err := op.Err(); err != nil {
		return nil, err
	}
	return receiver.Open(sealed, time.Now())
}

// CancelSpoken joins this Run's pending offer; there is no persisted permission.
func (s *Service) CancelSpoken(ctx context.Context) error {
	s.mu.Lock()
	r := s.scope
	s.mu.Unlock()
	if r == nil || r.spoken == nil {
		return ErrNotRunning
	}
	x := r.spoken
	x.mu.Lock()
	cancel, done, active := x.offerCancel, x.offerDone, x.offering
	x.mu.Unlock()
	if !active {
		return nil
	}
	if cancel == nil {
		return ErrBusy
	}
	cancel()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return nil
	}
}

// SpokenTargets lists at most four already connected, currently signed
// rendezvous identities. Reading the list performs no dial or discovery.
func (s *Service) SpokenTargets(ctx context.Context) ([]string, error) {
	s.mu.Lock()
	r := s.scope
	s.mu.Unlock()
	if r == nil || r.ctx.Err() != nil || r.spoken == nil || r.exchange == nil {
		return nil, ErrNotRunning
	}
	keys := make([]string, 0)
	for index, conn := range r.h.Network().Conns() {
		if index >= r.gater.connectionCapacity() {
			break
		}
		if conn.IsClosed() {
			continue
		}
		if key, err := transportNostrKey(conn.RemotePublicKey()); err == nil {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	var targets []string
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, _, cancel, err := s.spokenConnection(ctx, r, key); err == nil {
			cancel()
			targets = append(targets, key)
			if len(targets) == 4 {
				break
			}
		}
	}
	return targets, nil
}
