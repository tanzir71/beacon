package links

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	msmux "github.com/multiformats/go-multistream"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const mailboxProtocol protocol.ID = "/beacon/mailbox/1.0.0"

// MailboxBackend belongs to Events. Readiness is local and performs no I/O;
// operations honor the native Run's captured permission/request context.
type MailboxBackend interface {
	Ready() bool
	StoreMailbox(context.Context, []byte) (policy.MailboxAcceptance, error)
	MailboxPage(context.Context, string, string) (policy.MailboxPage, error)
	DeleteMailbox(context.Context, string, string) error
}

type mailboxReadiness struct{ ready func() bool }

type mailboxRequest struct {
	Version   int             `json:"version"`
	Operation string          `json:"operation"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	After     string          `json:"after,omitempty"`
	ID        string          `json:"id,omitempty"`
}

type mailboxResponse struct {
	Version    int                       `json:"version"`
	Operation  string                    `json:"operation"`
	Acceptance *policy.MailboxAcceptance `json:"acceptance,omitempty"`
	Page       *policy.MailboxPage       `json:"page,omitempty"`
	Deleted    bool                      `json:"deleted,omitempty"`
}

// Refuse duplicate/unknown fields before invoking persistence. No request may
// choose a fetch/delete recipient; that key comes from the secure connection.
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
		if err != nil || !ok || seen[key] || key != "version" && key != "operation" && key != "payload" && key != "after" && key != "id" {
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
	if json.Unmarshal(data, &request) != nil || request.Version != 1 {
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
	r.h.SetStreamHandler(mailboxProtocol, func(stream network.Stream) {
		if !r.gater.publicMailbox() || !r.gater.permitsRoute(stream.Conn().RemoteMultiaddr()) || !r.gater.connectionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr()) || !s.exchangeBudget.request(stream.Conn().RemotePeer(), time.Now()) || !r.admit() {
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
		if err != nil || !r.gater.publicMailbox() {
			_ = stream.Reset()
			return
		}
		response := mailboxResponse{Version: 1, Operation: request.Operation}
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
	})
	r.gater.mailboxReady.Store(&mailboxReadiness{ready: s.opts.Mailbox.Ready})
}

// mailboxRPC uses a current signed mailbox record and an already authenticated
// exact connection. This request cannot create a hidden connection or turn a
// personal contact into a mailbox. Events validates the returned commit proof.
func (s *Service) mailboxRPC(ctx context.Context, public string, request mailboxRequest) (mailboxResponse, error) {
	var response mailboxResponse
	s.mu.Lock()
	r := s.scope
	s.mu.Unlock()
	if r == nil || r.ctx.Err() != nil || r.exchange == nil {
		return response, ErrNotRunning
	}
	store, ok := s.opts.Records.(interface {
		Record(context.Context, string, time.Time) ([]byte, error)
	})
	if !ok {
		return response, ErrNoIntroduction
	}
	wire, err := store.Record(ctx, public, time.Now())
	if err != nil {
		return response, err
	}
	info, proof, _, err := recordIntroduction(wire, time.Now())
	if err != nil || !proof.Mailbox || proof.PublicKey != public {
		return response, ErrNoIntroduction
	}
	var conn network.Conn
	for _, candidate := range r.h.Network().ConnsToPeer(info.ID) {
		if candidate.IsClosed() || candidate.Stat().Limited || !r.gater.connectionAllowed(info.ID, candidate.RemoteMultiaddr()) {
			continue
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
	if conn == nil {
		return response, ErrPeerUnavailable
	}
	if !r.admit() {
		return response, ErrBusy
	}
	defer r.release()
	op, cancel := context.WithTimeout(ctx, requestTimeout)
	stop := context.AfterFunc(r.ctx, cancel)
	defer func() { stop(); cancel() }()
	if !r.gater.permits(conn.RemoteMultiaddr()) {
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
	stream, err := conn.NewStream(network.WithNoDial(op, "current signed mailbox"))
	if err != nil {
		return response, err
	}
	defer func() { _ = stream.Reset() }()
	watch := watchStream(op, stream)
	defer watch()
	if _, err := msmux.SelectOneOf([]protocol.ID{mailboxProtocol}, stream); err != nil {
		return response, err
	}
	if err := stream.SetProtocol(mailboxProtocol); err != nil {
		return response, err
	}
	if stream.Conn().IsClosed() {
		return response, ErrNoIntroduction
	}
	request.Version = 1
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
	if decoder.Decode(&response) != nil || response.Version != 1 || response.Operation != request.Operation {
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
	defer g.mu.Unlock()
	for _, session := range g.outgoing {
		if session.id == id && session.lease.proof.Mailbox && session.established.Load() && session.source.Load() != nil && session.check() == nil {
			return true
		}
	}
	return false
}
