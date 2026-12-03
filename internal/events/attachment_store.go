package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"lukechampine.com/blake3"
)

func (s *Service) sealAttachment(ctx context.Context, kind, key string, data []byte) (string, error) {
	return s.options.Identity.Signer().Encrypt(ctx, attachmentStoreDomain+kind+":"+key+":"+string(data), s.options.Identity.NostrPublicKey())
}

func (s *Service) unsealAttachment(ctx context.Context, kind, key, record string, limit int) ([]byte, error) {
	if len(record) == 0 || len(record) > 4*(limit+256) {
		return nil, ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, record, s.options.Identity.NostrPublicKey())
	prefix := attachmentStoreDomain + kind + ":" + key + ":"
	if err != nil || !strings.HasPrefix(plain, prefix) || len(plain)-len(prefix) > limit {
		return nil, ErrStore
	}
	return []byte(strings.TrimPrefix(plain, prefix)), nil
}

// StageAttachment atomically saves bounded file bytes as an encrypted manifest
// and encrypted BLAKE3 chunks. It opens no path or socket. Callers retain data
// unchanged until return. Staging alone grants no recipient access.
func (s *Service) StageAttachment(ctx context.Context, name string, data []byte) (Attachment, error) {
	if !validAttachmentName(name) || len(data) > MaxAttachmentBytes {
		return Attachment{}, ErrAttachment
	}
	a, ctx, release, err := s.acquireAttachmentScope(ctx)
	if err != nil {
		return Attachment{}, err
	}
	defer release()
	unlock, err := acquireAttachment(ctx, a)
	if err != nil {
		return Attachment{}, err
	}
	defer unlock()
	manifest := attachmentManifest{Domain: attachmentDomain, Size: int64(len(data)), BLAKE3: attachmentHash(data), Chunks: make([]string, 0, (len(data)+AttachmentChunkBytes-1)/AttachmentChunkBytes)}
	for offset := 0; offset < len(data); offset += AttachmentChunkBytes {
		manifest.Chunks = append(manifest.Chunks, attachmentHash(data[offset:min(offset+AttachmentChunkBytes, len(data))]))
	}
	wire, err := json.Marshal(manifest)
	if err != nil {
		return Attachment{}, err
	}
	ref := Attachment{ID: attachmentHash(wire), Name: name, Size: manifest.Size, BLAKE3: manifest.BLAKE3}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return Attachment{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.putAttachmentManifest(ctx, tx, ref, wire); err != nil {
		return Attachment{}, err
	}
	for index, hash := range manifest.Chunks {
		offset := index * AttachmentChunkBytes
		if err := s.putAttachmentChunk(ctx, tx, hash, data[offset:offset+manifest.chunkSize(index)]); err != nil {
			return Attachment{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Attachment{}, err
	}
	return ref, nil
}

type attachmentQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Service) attachmentManifest(ctx context.Context, q attachmentQuery, ref Attachment) (attachmentManifest, []byte, error) {
	var record string
	owner := s.options.Identity.NostrPublicKey().Hex()
	err := q.QueryRowContext(ctx, "SELECT CASE WHEN length(record)<=? THEN record ELSE '' END FROM attachment_manifests WHERE owner=? AND id=?", 4*(maxAttachmentManifest+256), owner, ref.ID).Scan(&record)
	if errors.Is(err, sql.ErrNoRows) {
		return attachmentManifest{}, nil, ErrAttachmentMissing
	}
	if err != nil {
		return attachmentManifest{}, nil, err
	}
	wire, err := s.unsealAttachment(ctx, "manifest", ref.ID, record, maxAttachmentManifest)
	if err != nil {
		return attachmentManifest{}, nil, err
	}
	manifest, err := verifyAttachmentManifest(ref, wire)
	return manifest, wire, err
}

func (s *Service) attachmentChunk(ctx context.Context, q attachmentQuery, hash string, size int) ([]byte, error) {
	var record string
	var storedSize int
	owner := s.options.Identity.NostrPublicKey().Hex()
	err := q.QueryRowContext(ctx, "SELECT size,CASE WHEN length(record)<=? THEN record ELSE '' END FROM attachment_chunks WHERE owner=? AND hash=?", 4*(AttachmentChunkBytes+256), owner, hash).Scan(&storedSize, &record)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAttachmentMissing
	}
	if err != nil {
		return nil, err
	}
	data, err := s.unsealAttachment(ctx, "chunk", hash, record, AttachmentChunkBytes)
	if err != nil || size != storedSize || len(data) != size || attachmentHash(data) != hash {
		return nil, ErrStore
	}
	return data, nil
}

func (s *Service) putAttachmentManifest(ctx context.Context, tx *sql.Tx, ref Attachment, wire []byte) error {
	if _, err := verifyAttachmentManifest(ref, wire); err != nil {
		return err
	}
	_, existing, err := s.attachmentManifest(ctx, tx, ref)
	if err == nil {
		if !bytes.Equal(existing, wire) {
			return ErrStore
		}
		return nil
	}
	if !errors.Is(err, ErrAttachmentMissing) {
		return err
	}
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM attachment_manifests").Scan(&count); err != nil {
		return err
	}
	if count >= maxAttachmentManifests {
		return ErrAttachmentFull
	}
	record, err := s.sealAttachment(ctx, "manifest", ref.ID, wire)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO attachment_manifests(owner,id,record) VALUES(?,?,?)", s.options.Identity.NostrPublicKey().Hex(), ref.ID, record)
	return err
}

func (s *Service) putAttachmentChunk(ctx context.Context, tx *sql.Tx, hash string, data []byte) error {
	if len(data) == 0 || len(data) > AttachmentChunkBytes || attachmentHash(data) != hash {
		return ErrAttachment
	}
	_, err := s.attachmentChunk(ctx, tx, hash, len(data))
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrAttachmentMissing) {
		return err
	}
	var stored int64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(sum(size),0) FROM attachment_chunks").Scan(&stored); err != nil {
		return err
	}
	if stored < 0 || stored+int64(len(data)) > maxAttachmentStoreBytes {
		return ErrAttachmentFull
	}
	record, err := s.sealAttachment(ctx, "chunk", hash, data)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO attachment_chunks(owner,hash,size,record) VALUES(?,?,?,?)", s.options.Identity.NostrPublicKey().Hex(), hash, len(data), record)
	return err
}

func (s *Service) completeAttachment(ctx context.Context, q attachmentQuery, ref Attachment) error {
	manifest, _, err := s.attachmentManifest(ctx, q, ref)
	if err != nil {
		return err
	}
	hash := blake3.New(32, nil)
	for index, chunk := range manifest.Chunks {
		data, err := s.attachmentChunk(ctx, q, chunk, manifest.chunkSize(index))
		if err != nil {
			return err
		}
		_, _ = hash.Write(data)
	}
	if hex.EncodeToString(hash.Sum(nil)) != ref.BLAKE3 {
		return ErrAttachment
	}
	return nil
}
