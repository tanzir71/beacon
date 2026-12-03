package events

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip44"
)

// Bounds apply before parsing/decryption as well as before archive creation.
// One ciphertext copy serves every selected recipient of the same manifest.
const (
	MaxOfflineAttachmentFiles      = maxAttachmentManifests
	MaxOfflineAttachmentFileBytes  = 24 << 20
	MaxOfflineAttachmentTotalBytes = 80 << 20
	offlineAttachmentDomain        = "beacon/offline-attachment/v1"
	offlineAttachmentKeyDomain     = "beacon/offline-attachment-key/v1"
)

type offlineAttachmentSource struct {
	codec   *Service
	message Message
}

// ID is a fresh random transfer identifier, not a plaintext digest. Filenames,
// manifests, hashes and per-message key grants remain inside SDK encryption.
type offlineAttachmentFile struct {
	Domain   string            `json:"domain"`
	ID       string            `json:"id"`
	Manifest string            `json:"manifest"`
	Chunks   []string          `json:"chunks"`
	Keys     []json.RawMessage `json:"keys"`
}

type offlineAttachmentKey struct {
	Domain     string `json:"domain"`
	File       string `json:"file"`
	Message    string `json:"message"`
	Attachment string `json:"attachment"`
	Key        string `json:"key"`
}

type offlineAttachmentExport struct {
	file offlineAttachmentFile
	key  [32]byte
}

func exportOfflineAttachments(ctx context.Context, tx *sql.Tx, sources []offlineAttachmentSource) ([][]byte, int, error) {
	files := make(map[string]*offlineAttachmentExport)
	checked := make(map[string]error)
	missing, total := 0, 0
	for _, source := range sources {
		for _, ref := range source.message.Attachments {
			if err := ctx.Err(); err != nil {
				return nil, 0, err
			}
			ownerKey := source.message.From + ref.ID
			complete, ok := checked[ownerKey]
			if !ok {
				complete = source.codec.completeAttachment(ctx, tx, ref)
				checked[ownerKey] = complete
			}
			if errors.Is(complete, ErrAttachmentMissing) {
				missing++
				continue
			}
			if complete != nil {
				return nil, 0, complete
			}
			value := files[ref.ID]
			if value == nil {
				if len(files) >= MaxOfflineAttachmentFiles {
					return nil, 0, ErrAttachmentFull
				}
				var err error
				value, err = source.codec.offlineAttachmentCiphertext(ctx, tx, ref)
				if err != nil {
					return nil, 0, err
				}
				files[ref.ID] = value
				// The final exact JSON check below also accounts for key grants.
				total += len(value.file.Manifest)
				for _, chunk := range value.file.Chunks {
					total += len(chunk)
				}
				if total > MaxOfflineAttachmentTotalBytes {
					return nil, 0, ErrAttachmentFull
				}
			}
			if len(value.file.Keys) >= MaxQueued {
				return nil, 0, ErrAttachmentFull
			}
			grant := offlineAttachmentKey{offlineAttachmentKeyDomain, value.file.ID, source.message.ID, ref.ID, hex.EncodeToString(value.key[:])}
			plain, _ := json.Marshal(grant)
			pub, err := nostr.PubKeyFromHex(source.message.To)
			if err != nil {
				return nil, 0, ErrStore
			}
			_, wrap, err := prepareRecipientMessage(ctx, string(plain), nostr.Tags{{"d", offlineAttachmentKeyDomain}}, source.codec.options.Identity.Signer(), pub)
			if err != nil {
				return nil, 0, err
			}
			payload, err := json.Marshal(wrap)
			if err != nil {
				return nil, 0, err
			}
			value.file.Keys = append(value.file.Keys, payload)
		}
	}
	ids := make([]string, 0, len(files))
	for id := range files {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	result := make([][]byte, 0, len(ids))
	total = 0
	for _, id := range ids {
		wire, err := json.Marshal(files[id].file)
		total += len(wire)
		if err != nil || len(wire) > MaxOfflineAttachmentFileBytes || total > MaxOfflineAttachmentTotalBytes {
			return nil, 0, ErrAttachmentFull
		}
		result = append(result, wire)
	}
	return result, missing, nil
}

func (s *Service) offlineAttachmentCiphertext(ctx context.Context, q attachmentQuery, ref Attachment) (*offlineAttachmentExport, error) {
	manifest, wire, err := s.attachmentManifest(ctx, q, ref)
	if err != nil {
		return nil, err
	}
	value := &offlineAttachmentExport{file: offlineAttachmentFile{Domain: offlineAttachmentDomain, Chunks: make([]string, 0, len(manifest.Chunks)), Keys: make([]json.RawMessage, 0)}}
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	value.file.ID = hex.EncodeToString(nonce[:])
	if _, err := rand.Read(value.key[:]); err != nil {
		return nil, err
	}
	value.file.Manifest, err = nip44.Encrypt(offlineAttachmentDomain+":manifest:"+value.file.ID+":"+string(wire), value.key)
	if err != nil {
		return nil, err
	}
	for index, hash := range manifest.Chunks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := s.attachmentChunk(ctx, q, hash, manifest.chunkSize(index))
		if err != nil {
			return nil, err
		}
		sealed, err := nip44.Encrypt(offlineAttachmentDomain+":chunk:"+value.file.ID+":"+hash+":"+string(data), value.key)
		if err != nil {
			return nil, err
		}
		value.file.Chunks = append(value.file.Chunks, sealed)
	}
	return value, nil
}

// OfflineAttachmentResult counts fully verified owner/file copies. Message
// receipt checkpoints never claim that these independently applied bytes exist.
type OfflineAttachmentResult struct {
	Files   int   `json:"files"`
	Skipped int   `json:"skipped"`
	Bytes   int64 `json:"bytes"`
}

func decodeOfflineAttachmentFiles(data [][]byte) ([]offlineAttachmentFile, error) {
	if len(data) > MaxOfflineAttachmentFiles {
		return nil, ErrAttachment
	}
	files := make([]offlineAttachmentFile, 0, len(data))
	seen := make(map[string]bool)
	total, boxes := 0, 0
	for _, wire := range data {
		total += len(wire)
		if len(wire) == 0 || len(wire) > MaxOfflineAttachmentFileBytes || total > MaxOfflineAttachmentTotalBytes {
			return nil, ErrAttachment
		}
		var value offlineAttachmentFile
		if json.Unmarshal(wire, &value) != nil {
			return nil, ErrAttachment
		}
		canonical, err := json.Marshal(value)
		if err != nil || !bytes.Equal(canonical, wire) || value.Domain != offlineAttachmentDomain || !canonicalEventID(value.ID) || seen[value.ID] || len(value.Manifest) < 132 || len(value.Manifest) > 4*(maxAttachmentManifest+256) || len(value.Chunks) > MaxAttachmentBytes/AttachmentChunkBytes || len(value.Keys) == 0 || len(value.Keys) > MaxQueued {
			return nil, ErrAttachment
		}
		seen[value.ID] = true
		boxes += len(value.Keys)
		if boxes > MaxQueued*MaxAttachments {
			return nil, ErrAttachment
		}
		for _, chunk := range value.Chunks {
			if len(chunk) < 132 || len(chunk) > 4*(AttachmentChunkBytes+256) {
				return nil, ErrAttachment
			}
		}
		for _, box := range value.Keys {
			if len(box) == 0 || len(box) > MaxPayloadBytes {
				return nil, ErrAttachment
			}
		}
		files = append(files, value)
	}
	return files, nil
}

// ImportOfflineAttachments runs after authenticated original packet import.
// Only the actual held recipient of a key wrap can open it, and an extant sealed
// message must grant that exact file. Other recipients' ciphertext stays opaque.
// Each verified chunk commits separately, so retries resume without claiming a
// failed file complete. This operation opens no network path or output file.
func (s *Service) ImportOfflineAttachments(ctx context.Context, data [][]byte) (result OfflineAttachmentResult, err error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return result, err
	}
	defer release()
	unlock, err := acquireOffline(ctx, a)
	if err != nil {
		return result, err
	}
	defer unlock()
	unlockFiles, err := acquireAttachment(ctx, a)
	if err != nil {
		return result, err
	}
	defer unlockFiles()
	files, err := decodeOfflineAttachmentFiles(data)
	if err != nil {
		return result, err
	}
	codecs, err := s.offlinePhoneCodecs(ctx, a, a.db)
	if err != nil {
		return result, err
	}
	for _, file := range files {
		applied := make(map[string]bool)
		for _, box := range file.Keys {
			item, err := s.prepareOfflinePacket(ctx, box, codecs)
			if err != nil {
				return result, err
			}
			if item.codec == nil {
				result.Skipped++
				continue
			}
			grant, key, err := openOfflineAttachmentKey(file.ID, item.rumor, item.recipient)
			if err != nil {
				return result, err
			}
			message, err := item.codec.attachmentMessage(ctx, a.db, grant.Message)
			if errors.Is(err, ErrAttachmentMissing) {
				result.Skipped++
				continue
			}
			if err != nil {
				return result, err
			}
			if message.From != item.rumor.PubKey.Hex() || message.To != item.recipient {
				return result, ErrAttachment
			}
			ref, err := attachmentReference(message, grant.Attachment)
			if err != nil {
				return result, err
			}
			identity := item.recipient + ref.ID
			if applied[identity] {
				continue
			}
			if err := item.codec.applyOfflineAttachment(ctx, a.db, file, key, ref); err != nil {
				return result, err
			}
			applied[identity] = true
			result.Files++
			result.Bytes += ref.Size
		}
	}
	return result, ctx.Err()
}

func openOfflineAttachmentKey(id string, rumor nostr.Event, recipient string) (offlineAttachmentKey, [32]byte, error) {
	var grant offlineAttachmentKey
	var key [32]byte
	plain := rumor.Content
	if len(rumor.Tags) != 2 || len(rumor.Tags[0]) != 2 || rumor.Tags[0][0] != "d" || rumor.Tags[0][1] != offlineAttachmentKeyDomain || len(rumor.Tags[1]) != 2 || rumor.Tags[1][0] != "p" || rumor.Tags[1][1] != recipient || len(plain) > 1024 || json.Unmarshal([]byte(plain), &grant) != nil {
		return grant, key, ErrAttachment
	}
	canonical, err := json.Marshal(grant)
	if err != nil || string(canonical) != plain || grant.Domain != offlineAttachmentKeyDomain || grant.File != id || !canonicalEventID(grant.Message) || !canonicalEventID(grant.Attachment) || !canonicalEventID(grant.Key) {
		return grant, key, ErrAttachment
	}
	decoded, _ := hex.DecodeString(grant.Key)
	copy(key[:], decoded)
	return grant, key, nil
}

func openOfflineAttachmentObject(sealed string, key [32]byte, prefix string, limit int) ([]byte, error) {
	plain, err := nip44.Decrypt(sealed, key)
	if err != nil || !strings.HasPrefix(plain, prefix) || len(plain)-len(prefix) > limit {
		return nil, ErrAttachment
	}
	return []byte(strings.TrimPrefix(plain, prefix)), nil
}

func (s *Service) applyOfflineAttachment(ctx context.Context, db *sql.DB, file offlineAttachmentFile, key [32]byte, ref Attachment) error {
	wire, err := openOfflineAttachmentObject(file.Manifest, key, offlineAttachmentDomain+":manifest:"+file.ID+":", maxAttachmentManifest)
	if err != nil {
		return err
	}
	manifest, err := verifyAttachmentManifest(ref, wire)
	if err != nil || len(manifest.Chunks) != len(file.Chunks) {
		return ErrAttachment
	}
	write := func(apply func(*sql.Tx) error) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := apply(tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	if err := write(func(tx *sql.Tx) error { return s.putAttachmentManifest(ctx, tx, ref, wire) }); err != nil {
		return err
	}
	for index, hash := range manifest.Chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Authenticate the archive's bytes even if this owner already has them.
		data, err := openOfflineAttachmentObject(file.Chunks[index], key, offlineAttachmentDomain+":chunk:"+file.ID+":"+hash+":", AttachmentChunkBytes)
		if err != nil || len(data) != manifest.chunkSize(index) || attachmentHash(data) != hash {
			return ErrAttachment
		}
		if err := write(func(tx *sql.Tx) error { return s.putAttachmentChunk(ctx, tx, hash, data) }); err != nil {
			return err
		}
	}
	return s.completeAttachment(ctx, db, ref)
}
