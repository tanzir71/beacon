package links

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func hostedClaimCount(wire []byte) int {
	var set struct {
		Version int               `json:"version"`
		Claims  []json.RawMessage `json:"claims"`
	}
	if len(wire) == 0 || len(wire) > policy.ExchangeFrameBytes-4 || json.Unmarshal(wire, &set) != nil || set.Version != 1 || len(set.Claims) == 0 || len(set.Claims) > policy.Exchange().RecordsPerFrame {
		return 0
	}
	return len(set.Claims)
}

// HostedMailboxSupported reads authenticated SDK protocol evidence and current
// source admission. It neither probes nor dials and grants no recipient rights.
func (s *Service) HostedMailboxSupported(ctx context.Context, mailbox string) bool {
	s.mu.Lock()
	r := s.scope
	s.mu.Unlock()
	if r == nil || r.ctx.Err() != nil || r.exchange == nil {
		return false
	}
	conn, _, err := s.mailboxConnection(ctx, r, mailbox)
	if err != nil {
		return false
	}
	protocols, err := r.h.Peerstore().SupportsProtocols(conn.RemotePeer(), hostedMailboxProtocol)
	return err == nil && len(protocols) > 0 && r.ctx.Err() == nil
}

func (s *Service) FetchHostedMailbox(ctx context.Context, mailbox string, claims []byte, after string) (policy.MailboxPage, error) {
	if hostedClaimCount(claims) == 0 {
		return policy.MailboxPage{}, ErrRecordExchange
	}
	response, err := s.mailboxRPC(ctx, mailbox, mailboxRequest{Version: 2, Operation: "page", Hosted: bytes.Clone(claims), After: after})
	if err != nil {
		return policy.MailboxPage{}, err
	}
	if response.Page == nil || response.Acceptance != nil || response.Deleted {
		return policy.MailboxPage{}, ErrRecordExchange
	}
	return *response.Page, nil
}

func (s *Service) RemoveHostedMailbox(ctx context.Context, mailbox string, claims []byte, items []policy.MailboxDelete) error {
	if hostedClaimCount(claims) == 0 || len(items) == 0 || len(items) > policy.MailboxPageEvents {
		return ErrRecordExchange
	}
	response, err := s.mailboxRPC(ctx, mailbox, mailboxRequest{Version: 2, Operation: "delete", Hosted: bytes.Clone(claims), Deletes: append([]policy.MailboxDelete(nil), items...)})
	if err != nil {
		return err
	}
	if !response.Deleted || response.Acceptance != nil || response.Page != nil {
		return ErrRecordExchange
	}
	return nil
}
