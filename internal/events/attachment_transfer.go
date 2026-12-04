package events

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/tanzir71/beacon/internal/links/peerhttp"
)

func acquireAttachment(ctx context.Context, a *invocation) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case a.attachment <- struct{}{}:
		return func() { <-a.attachment }, nil
	default:
		return nil, ErrBusy
	}
}

func (s *Service) attachmentMessage(ctx context.Context, q attachmentQuery, id string) (Message, error) {
	if !canonicalEventID(id) {
		return Message{}, ErrAttachmentMissing
	}
	if s.host != nil {
		entry, err := s.phoneEntry(ctx, q, s.options.Identity.NostrPublicKey().Hex(), id)
		if errors.Is(err, sql.ErrNoRows) {
			return Message{}, ErrAttachmentMissing
		}
		return entry.message, err
	}
	var record string
	err := q.QueryRowContext(ctx, "SELECT CASE WHEN length(record)<=? THEN record ELSE '' END FROM messages WHERE id=?", maxRecordBytes, id).Scan(&record)
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, ErrAttachmentMissing
	}
	if err != nil {
		return Message{}, err
	}
	return s.decrypt(ctx, id, record)
}

func attachmentPath(message Message, ref Attachment, object string) string {
	return AttachmentPrefix + message.From + "/" + message.ID + "/" + ref.ID + "/" + object
}

// ServeAttachment is called only with the actual secured native peer identity.
// The stored outgoing message grants its exact recipient this one attachment;
// site permissions, directory presence and knowledge of a hash confer nothing.
// Hosted phones require their own object/host-bound signed recipient proof.
func (s *Service) ServeAttachment(ctx context.Context, secured string, w http.ResponseWriter, request *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if request == nil || request.URL == nil || request.Method != http.MethodGet && request.Method != http.MethodHead || request.ContentLength != 0 || request.URL.RawQuery != "" || request.URL.RawPath != "" || request.Header.Get("Upgrade") != "" || !strings.HasPrefix(request.URL.Path, AttachmentPrefix) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	parts := strings.Split(strings.TrimPrefix(request.URL.Path, AttachmentPrefix), "/")
	if len(parts) != 4 || !canonicalPublic(parts[0]) || !canonicalEventID(secured) || !canonicalEventID(parts[1]) || !canonicalEventID(parts[2]) || parts[3] != "manifest" && !canonicalEventID(parts[3]) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	a, ctx, release, err := s.acquireAttachmentScope(ctx)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer func() {
		if release != nil {
			release()
		}
	}()
	key, err := s.heldPhone(ctx, a.db, parts[0])
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	codec := s
	if parts[0] != s.options.Identity.NostrPublicKey().Hex() {
		codec = s.phoneCodec(a, key)
	}
	message, err := codec.attachmentMessage(ctx, a.db, parts[1])
	if err != nil || message.From != parts[0] || !s.attachmentRecipient(request, secured, message.To) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	ref, err := attachmentReference(message, parts[2])
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	manifest, data, err := codec.attachmentManifest(ctx, a.db, ref)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if parts[3] != "manifest" {
		found := false
		for index, hash := range manifest.Chunks {
			if hash == parts[3] {
				data, err = codec.attachmentChunk(ctx, a.db, hash, manifest.chunkSize(index))
				found = true
				break
			}
		}
		if !found {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if response, ok := w.(*peerhttp.Response); ok {
		if err := response.EnableFile(ctx, int64(len(data))); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		previous, held := response.Release, release
		response.Release = func() {
			if previous != nil {
				previous()
			}
			held()
		}
		release = nil // Transport completion retains the captured store epoch.
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func (s *Service) requestAttachment(ctx context.Context, message Message, ref Attachment, object string, limit int) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, attachmentPath(message, ref, object), nil)
	if err != nil {
		return nil, err
	}
	if err := s.signAttachmentAccess(ctx, request); err != nil {
		return nil, err
	}
	root := s
	if s.host != nil {
		root = s.host
	}
	a, ctx, release, err := s.acquireAttachmentScope(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	_, heldErr := root.heldPhone(ctx, a.db, message.From)
	if heldErr == nil {
		response := &attachmentResponse{header: make(http.Header), limit: limit}
		root.ServeAttachment(ctx, root.options.Identity.NostrPublicKey().Hex(), response, request)
		if response.status != http.StatusOK || ctx.Err() != nil {
			return nil, ErrAttachmentMissing
		}
		return response.data, nil
	}
	if !errors.Is(heldErr, sql.ErrNoRows) {
		return nil, heldErr
	}
	route, err := root.HostedRouteHint(ctx, message.From)
	if err != nil {
		return nil, err
	}
	if root.options.AttachmentRoundTrip == nil {
		return nil, ErrNoPath
	}
	// The signed historical host is a non-dialing hint. The callback must still
	// use only an independently current admitted private native connection.
	request = request.WithContext(peerhttp.FileContext(ctx, int64(limit)))
	response, err := root.options.AttachmentRoundTrip(ctx, route.Host, request)
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		return nil, err
	}
	if response == nil || response.Body == nil {
		return nil, ErrAttachment
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK || response.ContentLength > int64(limit) {
		return nil, ErrAttachmentMissing
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit || ctx.Err() != nil {
		return nil, ErrAttachment
	}
	return data, nil
}

// FetchAttachment is an explicit, resumable receive operation. Each verified
// chunk commits independently; cancellation, path loss or restart retains that
// prefix. Only the message author on a currently admitted native path is used.
// No SQL transaction is retained while waiting for network I/O.
func (s *Service) FetchAttachment(ctx context.Context, messageID, attachmentID string) error {
	return s.fetchAttachment(ctx, messageID, attachmentID, nil)
}

func (s *Service) fetchAttachment(ctx context.Context, messageID, attachmentID string, progress func(int64, int64)) error {
	a, ctx, release, err := s.acquireAttachmentScope(ctx)
	if err != nil {
		return err
	}
	defer release()
	unlock, err := acquireAttachment(ctx, a)
	if err != nil {
		return err
	}
	defer unlock()
	message, err := s.attachmentMessage(ctx, a.db, messageID)
	owner := s.options.Identity.NostrPublicKey().Hex()
	if err != nil || message.To != owner && message.From != owner {
		return ErrAttachmentMissing
	}
	ref, err := attachmentReference(message, attachmentID)
	if err != nil {
		return err
	}
	if progress != nil {
		progress(0, ref.Size)
	}
	if message.From == owner {
		return s.completeAttachment(ctx, a.db, ref)
	}
	manifest, _, err := s.attachmentManifest(ctx, a.db, ref)
	if errors.Is(err, ErrAttachmentMissing) {
		wire, err := s.requestAttachment(ctx, message, ref, "manifest", maxAttachmentManifest)
		if err != nil {
			return err
		}
		manifest, err = verifyAttachmentManifest(ref, wire)
		if err != nil {
			return err
		}
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		err = s.putAttachmentManifest(ctx, tx, ref, wire)
		if err == nil {
			err = tx.Commit()
		}
		_ = tx.Rollback()
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	var received int64
	for index, hash := range manifest.Chunks {
		_, err := s.attachmentChunk(ctx, a.db, hash, manifest.chunkSize(index))
		if err == nil {
			received += int64(manifest.chunkSize(index))
			if progress != nil {
				progress(received, ref.Size)
			}
			continue
		}
		if !errors.Is(err, ErrAttachmentMissing) {
			return err
		}
		data, err := s.requestAttachment(ctx, message, ref, hash, manifest.chunkSize(index))
		if err != nil {
			return err
		}
		if len(data) != manifest.chunkSize(index) || attachmentHash(data) != hash {
			return ErrAttachment
		}
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		err = s.putAttachmentChunk(ctx, tx, hash, data)
		if err == nil {
			err = tx.Commit()
		}
		_ = tx.Rollback()
		if err != nil {
			return err
		}
		received += int64(len(data))
		if progress != nil {
			progress(received, ref.Size)
		}
	}
	return s.completeAttachment(ctx, a.db, ref)
}

// ReadAttachment returns only a complete locally verified file referenced by
// this identity's actual message. A chat receipt never substitutes for bytes.
func (s *Service) ReadAttachment(ctx context.Context, messageID, attachmentID string) ([]byte, error) {
	_, data, err := s.ReadAttachmentFile(ctx, messageID, attachmentID)
	return data, err
}

// ReadAttachmentFile also returns the authenticated filename for an explicit
// operator download. Client-supplied names never select a file or response name.
func (s *Service) ReadAttachmentFile(ctx context.Context, messageID, attachmentID string) (Attachment, []byte, error) {
	a, ctx, release, err := s.acquireAttachmentScope(ctx)
	if err != nil {
		return Attachment{}, nil, err
	}
	defer release()
	unlock, err := acquireAttachment(ctx, a)
	if err != nil {
		return Attachment{}, nil, err
	}
	defer unlock()
	message, err := s.attachmentMessage(ctx, a.db, messageID)
	owner := s.options.Identity.NostrPublicKey().Hex()
	if err != nil || message.From != owner && message.To != owner {
		return Attachment{}, nil, ErrAttachmentMissing
	}
	ref, err := attachmentReference(message, attachmentID)
	if err != nil {
		return Attachment{}, nil, err
	}
	manifest, _, err := s.attachmentManifest(ctx, a.db, ref)
	if err != nil {
		return Attachment{}, nil, err
	}
	data := make([]byte, 0, ref.Size)
	for index, hash := range manifest.Chunks {
		chunk, err := s.attachmentChunk(ctx, a.db, hash, manifest.chunkSize(index))
		if err != nil {
			return Attachment{}, nil, err
		}
		data = append(data, chunk...)
	}
	if int64(len(data)) != ref.Size || attachmentHash(data) != ref.BLAKE3 {
		return Attachment{}, nil, ErrAttachment
	}
	return ref, data, nil
}
