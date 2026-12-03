package events

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"fiatjaf.com/nostr"
)

const AttachmentAccessHeader = "X-Beacon-File-Access"
const attachmentAccessDomain = "beacon/file-access/v1"

type attachmentAccess struct {
	Host   string `json:"host"`
	Path   string `json:"path"`
	Method string `json:"method"`
}

// A hosted recipient proves its own identity for this exact immutable object
// and secured transport host. The existing SDK signs/verifies the event. This
// short-lived read proof contains no address and confers no connection authority.
func (s *Service) signAttachmentAccess(ctx context.Context, request *http.Request) error {
	if s.host == nil {
		return nil
	}
	content, err := json.Marshal(attachmentAccess{Host: s.host.options.Identity.NostrPublicKey().Hex(), Path: request.URL.Path, Method: request.Method})
	if err != nil {
		return err
	}
	event := nostr.Event{Kind: nostr.KindApplicationSpecificData, CreatedAt: nostr.Now(), Tags: nostr.Tags{{"d", attachmentAccessDomain}}, Content: string(content)}
	if err := s.options.Identity.Signer().SignEvent(ctx, &event); err != nil {
		return err
	}
	wire, err := json.Marshal(event)
	if err != nil {
		return err
	}
	request.Header.Set(AttachmentAccessHeader, base64.RawURLEncoding.EncodeToString(wire))
	return nil
}

func (s *Service) attachmentRecipient(request *http.Request, secured, recipient string) bool {
	proof := request.Header.Get(AttachmentAccessHeader)
	if proof == "" {
		return secured == recipient
	}
	if len(proof) > 2048 {
		return false
	}
	wire, err := base64.RawURLEncoding.DecodeString(proof)
	if err != nil {
		return false
	}
	var event nostr.Event
	if json.Unmarshal(wire, &event) != nil {
		return false
	}
	canonical, err := json.Marshal(event)
	now := time.Now().Unix()
	if err != nil || !bytes.Equal(canonical, wire) || event.Kind != nostr.KindApplicationSpecificData || event.PubKey.Hex() != recipient || len(event.Content) > 512 || len(event.Tags) != 1 || !slices.Equal(event.Tags[0], []string{"d", attachmentAccessDomain}) || int64(event.CreatedAt) > now+5 || int64(event.CreatedAt) < now-30 || event.ID != event.GetID() {
		return false
	}
	var access attachmentAccess
	if json.Unmarshal([]byte(event.Content), &access) != nil {
		return false
	}
	content, err := json.Marshal(access)
	return err == nil && bytes.Equal(content, []byte(event.Content)) && access.Host == secured && access.Path == request.URL.Path && access.Method == request.Method && s.verifySignature(event)
}

// A local on-computer copy takes the identical authorization path without
// inventing a socket, contact dial, HTTP listener or test-only transport.
type attachmentResponse struct {
	header http.Header
	status int
	data   []byte
	limit  int
}

func (r *attachmentResponse) Header() http.Header { return r.header }
func (r *attachmentResponse) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}
func (r *attachmentResponse) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	if len(data) > r.limit-len(r.data) {
		return 0, ErrAttachment
	}
	r.data = append(r.data, data...)
	return len(data), nil
}
