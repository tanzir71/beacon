package links

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"slices"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	ma "github.com/multiformats/go-multiaddr"
	msmux "github.com/multiformats/go-multistream"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const mailboxProtocol protocol.ID = "/beacon/mailbox/1.0.0"
const hostedMailboxProtocol protocol.ID = "/beacon/mailbox-hosted/1.0.0"

// MailboxBackend belongs to Events. Readiness is local and performs no I/O;
// operations honor the native Run's captured permission/request context.
type MailboxBackend interface {
	Ready() bool
	StoreMailbox(context.Context, []byte) (policy.MailboxAcceptance, error)
	MailboxPage(context.Context, string, string) (policy.MailboxPage, error)
	DeleteMailbox(context.Context, string, string) error
}

type hostedMailboxBackend interface {
	HostedMailboxPage(context.Context, string, []byte, string) (policy.MailboxPage, error)
	DeleteHostedMailbox(context.Context, string, []byte, []policy.MailboxDelete) error
}

type mailboxReadiness struct{ ready func() bool }

type mailboxRequest struct {
	Version   int                    `json:"version"`
	Operation string                 `json:"operation"`
	Payload   json.RawMessage        `json:"payload,omitempty"`
	After     string                 `json:"after,omitempty"`
	ID        string                 `json:"id,omitempty"`
	Hosted    json.RawMessage        `json:"hosted,omitempty"`
	Deletes   []policy.MailboxDelete `json:"deletes,omitempty"`
}

type mailboxResponse struct {
	Version    int                       `json:"version"`
	Operation  string                    `json:"operation"`
	Acceptance *policy.MailboxAcceptance `json:"acceptance,omitempty"`
	Page       *policy.MailboxPage       `json:"page,omitempty"`
	Deleted    bool                      `json:"deleted,omitempty"`
}

// Refuse duplicate/unknown fields before invoking persistence. Legacy recipients
// come from the secured connection; hosted recipients must sign that exact host.
func decodeMailboxRequest(data []byte) (mailboxRequest, error) {
	var request mailboxRequest
	decoder := json.NewDecoder(bytes.NewReader(data))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return request, ErrRecordExchange
	}
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] || key != "version" && key != "operation" && key != "payload" && key != "after" && key != "id" && key != "hosted" && key != "deletes" {
			return request, ErrRecordExchange
		}
		seen[key] = true
		var raw json.RawMessage
		if decoder.Decode(&raw) != nil {
			return request, ErrRecordExchange
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return request, ErrRecordExchange
	}
	if _, err := decoder.Token(); err != io.EOF {
		return request, ErrRecordExchange
	}
	if json.Unmarshal(data, &request) != nil || request.Version != 1 && request.Version != 2 {
		return request, ErrRecordExchange
	}
	if request.Version == 2 {
		// Closed canonical group format rejects nested aliases/unknown fields.
		canonical, err := json.Marshal(request)
		if err != nil || !bytes.Equal(canonical, data) || seen["payload"] || seen["id"] || !seen["hosted"] || hostedClaimCount(request.Hosted) == 0 {
			return request, ErrRecordExchange
		}
		if request.Operation == "page" && !seen["deletes"] {
			return request, nil
		}
		if request.Operation == "delete" && !seen["after"] && len(request.Deletes) > 0 && len(request.Deletes) <= policy.MailboxPageEvents {
			return request, nil
		}
		return request, ErrRecordExchange
	}
	if seen["hosted"] || seen["deletes"] {
		return request, ErrRecordExchange
	}
	switch request.Operation {
	case "store":
		if !seen["payload"] || seen["after"] || seen["id"] || len(request.Payload) == 0 || len(request.Payload) > policy.MailboxPayloadBytes || bytes.Equal(request.Payload, []byte("null")) {
			return request, ErrRecordExchange
		}
	case "page":
		if seen["payload"] || seen["id"] {
			return request, ErrRecordExchange
		}
	case "delete":
		if seen["payload"] || seen["after"] || !seen["id"] || request.ID == "" {
			return request, ErrRecordExchange
		}
	default:
		return request, ErrRecordExchange
	}
	return request, nil
}

func (s *Service) prepareMailbox(r *serviceScope) {
	if !r.gater.lighthouse.Has(lighthouse.Mailbox) || s.opts.Mailbox == nil || r.exchange == nil {
		return
	}
	// Only this captured native epoch installs/advertises the handler. A later
	// Session.Enable cannot revive the former host after its grant is revoked.
	serve := func(hosted bool) func(network.Stream) {
		return func(stream network.Stream) {
			if !r.gater.publicMailbox() || !r.gater.permitsRoute(stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) || !r.gater.connectionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) || !s.exchangeBudget.request(stream.Conn().RemotePeer(), time.Now()) || !r.admit() {
				_ = stream.Reset()
				return
			}
			defer r.release()
			ctx, cancel := context.WithTimeout(r.ctx, requestTimeout)
			stopGrant := context.AfterFunc(r.gater.lighthouse.Context, cancel)
			watch := watchStream(ctx, stream)
			defer func() { watch(); stopGrant(); cancel() }()
			if err := stream.SetDeadline(time.Now().Add(requestTimeout)); err != nil {
				_ = stream.Reset()
				return
			}
			remote, err := transportNostrKey(stream.Conn().RemotePublicKey())
			if err != nil {
				_ = stream.Reset()
				return
			}
			data, release, err := r.exchange.readFrame(stream)
			if err != nil {
				_ = stream.Reset()
				return
			}
			defer release()
			request, err := decodeMailboxRequest(data)
			if err != nil || (request.Version == 2) != hosted || !r.gater.publicMailbox() {
				_ = stream.Reset()
				return
			}
			response := mailboxResponse{Version: request.Version, Operation: request.Operation}
			if hosted {
				backend, ok := s.opts.Mailbox.(hostedMailboxBackend)
				count := hostedClaimCount(request.Hosted)
				if !ok || count == 0 || !s.exchangeBudget.spend(stream.Conn().RemotePeer(), time.Now(), true, 0, count) {
					_ = stream.Reset()
					return
				}
				if request.Operation == "page" {
					var value policy.MailboxPage
					value, err = backend.HostedMailboxPage(ctx, remote, request.Hosted, request.After)
					response.Page = &value
				} else {
					err = backend.DeleteHostedMailbox(ctx, remote, request.Hosted, request.Deletes)
					response.Deleted = err == nil
				}
			} else {
				switch request.Operation {
				case "store":
					var value policy.MailboxAcceptance
					value, err = s.opts.Mailbox.StoreMailbox(ctx, request.Payload)
					response.Acceptance = &value
				case "page":
					var value policy.MailboxPage
					value, err = s.opts.Mailbox.MailboxPage(ctx, remote, request.After)
					response.Page = &value
				case "delete":
					err = s.opts.Mailbox.DeleteMailbox(ctx, remote, request.ID)
					response.Deleted = err == nil
				}
			}
			if err != nil || ctx.Err() != nil || !r.gater.publicMailbox() {
				_ = stream.Reset()
				return
			}
			encoded, err := json.Marshal(response)
			if err != nil || r.exchange.writeFrame(stream, encoded) != nil {
				_ = stream.Reset()
				return
			}
			_ = stream.Close()
		}
	}
	r.h.SetStreamHandler(mailboxProtocol, serve(false))
	if _, ok := s.opts.Mailbox.(hostedMailboxBackend); ok {
		r.h.SetStreamHandler(hostedMailboxProtocol, serve(true))
	}
	r.gater.mailboxReady.Store(&mailboxReadiness{ready: s.opts.Mailbox.Ready})
}

// mailboxConnection requires a current signed mailbox record and authenticated
// direct or limited connection. A circuit retains independent relay/destination
// authority. Selection and every RPC repeat this check, preferring direct paths.
func (s *Service) mailboxConnection(ctx context.Context, r *serviceScope, public string) (network.Conn, dialProvenance, error) {
	var empty dialProvenance
	if err := ctx.Err(); err != nil {
		return nil, empty, err
	}
	store, ok := s.opts.Records.(interface {
		Record(context.Context, string, time.Time) ([]byte, error)
	})
	if !ok {
		return nil, empty, ErrNoIntroduction
	}
	wire, err := store.Record(ctx, public, time.Now())
	if err != nil {
		return nil, empty, err
	}
	info, proof, _, err := recordIntroduction(wire, time.Now())
	if err != nil || !proof.Mailbox || proof.PublicKey != public {
		return nil, empty, ErrNoIntroduction
	}
	var conn network.Conn
	for _, limited := range []bool{false, true} {
		for _, candidate := range r.h.Network().ConnsToPeer(info.ID) {
			if candidate.IsClosed() || candidate.Stat().Limited != limited || !r.gater.permitsRoute(candidate.RemoteMultiaddr(), candidate.LocalMultiaddr()) || !r.gater.connectionAllowed(info.ID, candidate.RemoteMultiaddr(), candidate.LocalMultiaddr()) {
				continue
			}
			key, err := transportNostrKey(candidate.RemotePublicKey())
			if err != nil || key != public {
				continue
			}
			if candidate.Stat().Limited {
				if s.mailboxCircuit(r, candidate, proof, info.Addrs) != nil {
					conn = candidate
					break
				}
				continue
			}
			// A secured incoming LAN connection uses the mailbox's ephemeral source
			// port, not its advertised listener. Its authenticated identity/current
			// signed role and ordinary LAN admission are sufficient authority here.
			// Wider connections still require the exact advertised destination and
			// typed live source lease below; no new dial or address authority is added.
			if candidate.Stat().Direction == network.DirInbound && r.gater.permits(candidate.RemoteMultiaddr()) {
				conn = candidate
				break
			}
			for _, address := range info.Addrs {
				if address.Equal(candidate.RemoteMultiaddr()) {
					conn = candidate
					break
				}
			}
			if conn != nil {
				break
			}
		}
		if conn != nil {
			break
		}
	}
	if conn == nil {
		return nil, empty, ErrPeerUnavailable
	}
	return conn, proof, nil
}

// A circuit's destination and first hop have independent live authorities. The
// relay's key/acceptance cannot replace the mailbox's secured key or record.
func (s *Service) mailboxCircuit(r *serviceScope, conn network.Conn, proof dialProvenance, addresses []ma.Multiaddr) *circuitSession {
	if r.relayClient == nil {
		return nil
	}
	session := r.relayClient.circuit(conn.RemotePeer(), conn.RemoteMultiaddr())
	if session == nil || !session.proof.Mailbox || session.proof.PublicKey != proof.PublicKey {
		return nil
	}
	if session.proof.Source == dialSignedRecord {
		if session.proof.RecordID != proof.RecordID {
			return nil
		}
	} else if session.proof.Source != dialApprovedSeed {
		return nil
	}
	canonical := session.source.address.Encapsulate(ma.StringCast("/p2p/" + session.source.conn.RemotePeer().String() + "/p2p-circuit"))
	for _, address := range addresses {
		if address.Equal(canonical) {
			return session
		}
	}
	return nil
}

// MailboxTargets returns at most four currently connected, introduced mailboxes.
// It performs bounded local record reads, never a dial or peerstore address scan.
// The RPC revalidates the record/source, including revocation between calls.
func (s *Service) MailboxTargets(ctx context.Context) ([]string, error) {
	s.mu.Lock()
	r := s.scope
	s.mu.Unlock()
	if r == nil || r.ctx.Err() != nil || r.exchange == nil {
		return nil, ErrNotRunning
	}
	keys := make([]string, 0)
	for index, conn := range r.h.Network().Conns() {
		if index >= policy.LighthouseConnections {
			break
		}
		if conn.IsClosed() {
			continue
		}
		key, err := transportNostrKey(conn.RemotePublicKey())
		if err == nil {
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
		if _, _, err := s.mailboxConnection(ctx, r, key); err == nil {
			targets = append(targets, key)
			if len(targets) == 4 {
				break
			}
		}
	}
	return targets, nil
}

// mailboxRPC cannot create a connection or turn a contact into a mailbox.
// Events validates the returned commitment against this selected mailbox key.
func (s *Service) mailboxRPC(ctx context.Context, public string, request mailboxRequest) (mailboxResponse, error) {
	var response mailboxResponse
	s.mu.Lock()
	r := s.scope
	s.mu.Unlock()
	if r == nil || r.ctx.Err() != nil || r.exchange == nil {
		return response, ErrNotRunning
	}
	conn, proof, err := s.mailboxConnection(ctx, r, public)
	if err != nil {
		return response, err
	}
	if !r.admit() {
		return response, ErrBusy
	}
	defer r.release()
	op, cancel := context.WithTimeout(ctx, requestTimeout)
	stop := context.AfterFunc(r.ctx, cancel)
	defer func() { stop(); cancel() }()
	if r.gater.permits(conn.RemoteMultiaddr()) && !r.gater.ordinaryLANAllowed() {
		source := r.gater.mailboxConnectionContext(conn.RemotePeer(), conn.RemoteMultiaddr())
		if source == nil {
			return response, ErrNoIntroduction
		}
		stopSource := context.AfterFunc(source, cancel)
		defer stopSource()
	}
	if conn.Stat().Limited {
		session := r.relayClient.circuit(conn.RemotePeer(), conn.RemoteMultiaddr())
		if session == nil {
			return response, ErrNoIntroduction
		}
		stopSource := context.AfterFunc(session.ctx, cancel)
		defer stopSource()
	} else if !r.gater.permits(conn.RemoteMultiaddr()) {
		source := r.gater.outgoingSession(conn.RemoteMultiaddr())
		if source == nil || !source.lease.proof.Mailbox || source.lease.proof.PublicKey != public || source.check() != nil || source.source.Load() == nil {
			return response, ErrNoIntroduction
		}
		if source.lease.proof.Source == dialSignedRecord && source.lease.proof.RecordID != proof.RecordID || source.lease.proof.Source != dialSignedRecord && source.lease.proof.Source != dialApprovedSeed {
			return response, ErrNoIntroduction
		}
		stopSource := context.AfterFunc(source.source.Load().ctx, cancel)
		defer stopSource()
	}
	// Frames spend this service's shared allowance too. Reserve the outgoing
	// request just as record exchange does, so a mailbox RPC owns its current
	// window rather than borrowing a stale allowance from a prior introduction.
	if !s.exchangeBudget.request(conn.RemotePeer(), time.Now()) {
		return response, ErrExchangeQuota
	}
	stream, err := conn.NewStream(network.WithNoDial(network.WithAllowLimitedConn(op, "introduced mailbox circuit"), "current signed mailbox"))
	if err != nil {
		return response, err
	}
	defer func() { _ = stream.Reset() }()
	watch := watchStream(op, stream)
	defer watch()
	selectedProtocol := mailboxProtocol
	if request.Version == 2 {
		selectedProtocol = hostedMailboxProtocol
	}
	if _, err := msmux.SelectOneOf([]protocol.ID{selectedProtocol}, stream); err != nil {
		return response, err
	}
	if err := stream.SetProtocol(selectedProtocol); err != nil {
		return response, err
	}
	if stream.Conn().IsClosed() || !r.gater.permitsRoute(stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		return response, ErrNoIntroduction
	}
	if request.Version == 0 {
		request.Version = 1
	}
	if request.Version == 2 {
		count := hostedClaimCount(request.Hosted)
		if count == 0 || !s.exchangeBudget.spend(conn.RemotePeer(), time.Now(), false, 0, count) {
			return response, ErrExchangeQuota
		}
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return response, err
	}
	if err := r.exchange.writeFrame(stream, encoded); err != nil {
		return response, err
	}
	data, release, err := r.exchange.readFrame(stream)
	if err != nil {
		return response, err
	}
	defer release()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&response) != nil || response.Version != request.Version || response.Operation != request.Operation {
		return response, ErrRecordExchange
	}
	if decoder.Decode(new(any)) != io.EOF {
		return response, ErrRecordExchange
	}
	if err := op.Err(); err != nil {
		return response, err
	}
	return response, nil
}

func (s *Service) StoreInMailbox(ctx context.Context, mailbox string, payload []byte) (policy.MailboxAcceptance, error) {
	if len(payload) == 0 || len(payload) > policy.MailboxPayloadBytes {
		return policy.MailboxAcceptance{}, ErrRecordExchange
	}
	response, err := s.mailboxRPC(ctx, mailbox, mailboxRequest{Operation: "store", Payload: bytes.Clone(payload)})
	if err != nil {
		return policy.MailboxAcceptance{}, err
	}
	if response.Acceptance == nil || response.Page != nil || response.Deleted {
		return policy.MailboxAcceptance{}, ErrRecordExchange
	}
	return *response.Acceptance, nil
}
func (s *Service) FetchMailbox(ctx context.Context, mailbox, after string) (policy.MailboxPage, error) {
	response, err := s.mailboxRPC(ctx, mailbox, mailboxRequest{Operation: "page", After: after})
	if err != nil {
		return policy.MailboxPage{}, err
	}
	if response.Page == nil || response.Acceptance != nil || response.Deleted {
		return policy.MailboxPage{}, ErrRecordExchange
	}
	return *response.Page, nil
}
func (s *Service) RemoveFromMailbox(ctx context.Context, mailbox, id string) error {
	response, err := s.mailboxRPC(ctx, mailbox, mailboxRequest{Operation: "delete", ID: id})
	if err != nil {
		return err
	}
	if !response.Deleted || response.Acceptance != nil || response.Page != nil {
		return ErrRecordExchange
	}
	return nil
}

// mailboxPeer identifies only current native source leases for a signed role.
func (g *lanGater) mailboxPeer(id peer.ID) bool {
	g.mu.Lock()
	for _, session := range g.outgoing {
		if session.id == id && session.lease.proof.Mailbox && session.established.Load() && session.source.Load() != nil && !g.controlOnlySource(session.source.Load()) && session.check() == nil {
			g.mu.Unlock()
			return true
		}
	}
	g.mu.Unlock()
	if owner := g.relayClient.Load(); owner != nil {
		owner.mu.Lock()
		defer owner.mu.Unlock()
		for session := range owner.circuits {
			if session.id == id && session.proof.Mailbox && session.ctx.Err() == nil && session.policyAllowed() && session.source.allowed() {
				return true
			}
		}
	}
	return false
}
