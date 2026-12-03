package events

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"sync/atomic"

	"fiatjaf.com/nostr"
)

// MaxOfflinePackets fits the original 4096-entry archive, including its manifest.
// Individual packets retain MaxPayloadBytes; ordinary queue/store caps remain.
const MaxOfflinePackets = 4095

const offlineImportMarker = "beacon/events/offline-import/v1"

// OfflineImportResult describes committed progress, including on partial failure.
// Next checkpoints authenticated terminal/receipt/original order, with outer IDs
// fixing order within each class, so a retry skips the committed prefix.
type OfflineImportResult struct {
	Total          int  `json:"total"`
	Next           int  `json:"next"`
	Processed      int  `json:"processed"`
	Skipped        int  `json:"skipped"`
	Completed      bool `json:"completed"`
	AlreadyApplied bool `json:"already_applied"`
}

type offlineProgress struct {
	Marker string `json:"marker"`
	ID     string `json:"id"`
	Digest string `json:"digest"`
	Total  int    `json:"total"`
	Next   int    `json:"next"`
}

type offlinePacket struct {
	id        string
	recipient string
	payload   []byte
	priority  int
	wrap      nostr.Event
	rumor     nostr.Event
	codec     *Service
}

func acquireOffline(ctx context.Context, a *invocation) (func(), error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case a.offline <- struct{}{}:
		return func() { <-a.offline }, nil
	}
}

// ImportOffline consumes packets from an already verified archive. archiveID is
// its signed manifest ID, not permission to trust its signer. Every selected
// packet still authenticates its SDK seal/rumor at the recipient boundary.
// Callers must not mutate packets during the call. Errors may retain a committed
// prefix; retrying the same archive resumes it without rearming old returns.
// Apply its private control proofs before import to free completion capacity,
// and again afterward to consume proofs matching an exact replayed packet.
func (s *Service) ImportOffline(ctx context.Context, archiveID string, packets [][]byte) (OfflineImportResult, error) {
	var result OfflineImportResult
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
	if !canonicalEventID(archiveID) || len(packets) > MaxOfflinePackets {
		return result, ErrStore
	}
	codecs, err := s.offlinePhoneCodecs(ctx, a, a.db)
	if err != nil {
		return result, err
	}
	items, err := s.prepareOfflinePackets(ctx, packets, codecs)
	if err != nil {
		return result, err
	}
	sort.Slice(items, func(i, j int) bool { return items[i].id < items[j].id })
	hash := sha256.New()
	var size [8]byte
	for index, item := range items {
		if index > 0 && item.id == items[index-1].id {
			return result, ErrStore
		}
		binary.BigEndian.PutUint64(size[:], uint64(len(item.payload)))
		_, _ = hash.Write(size[:])
		_, _ = hash.Write(item.payload)
	}
	progress := offlineProgress{Marker: offlineImportMarker, ID: archiveID, Digest: hex.EncodeToString(hash.Sum(nil)), Total: len(items)}
	// Terminal controls release full ordinary return queues before new work.
	// Class is derived from authenticated rumors, then outer IDs fix stable order.
	sort.Slice(items, func(i, j int) bool {
		if items[i].priority != items[j].priority {
			return items[i].priority < items[j].priority
		}
		return items[i].id < items[j].id
	})
	var encrypted string
	err = a.db.QueryRowContext(ctx, "SELECT record FROM offline_imports WHERE id=?", archiveID).Scan(&encrypted)
	if err == nil {
		stored, err := s.decodeOfflineProgress(ctx, archiveID, encrypted)
		if err != nil || stored.Digest != progress.Digest || stored.Total != progress.Total {
			return result, ErrStore
		}
		progress = stored
	} else if !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	result.Total, result.Next = len(items), progress.Next
	if progress.Next == len(items) {
		result.Completed, result.AlreadyApplied = true, true
		return result, nil
	}
	for index := progress.Next; index < len(items); index++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		next := progress
		next.Next = index + 1
		checkpoint := func(tx *sql.Tx) error { return s.writeOfflineProgress(ctx, tx, next) }
		if items[index].codec == nil {
			tx, err := a.db.BeginTx(ctx, nil)
			if err != nil {
				return result, err
			}
			err = commitCheckpoint(tx, checkpoint)
			_ = tx.Rollback()
			if err != nil {
				return result, err
			}
			result.Skipped++
		} else if items[index].recipient == s.options.Identity.NostrPublicKey().Hex() {
			if _, _, err := s.consumePreparedEvent(ctx, a, nil, items[index].payload, a, PathBundle, "", items[index].wrap, items[index].rumor, checkpoint); err != nil {
				return result, err
			}
			result.Processed++
		} else {
			item := items[index]
			if _, err := s.consumePreparedPhone(ctx, a, item.codec, item.rumor.PubKey.Hex(), item.payload, PathBundle, item.wrap, item.rumor, checkpoint); err != nil {
				return result, err
			}
			result.Processed++
		}
		progress = next
		result.Next = next.Next
	}
	result.Completed = true
	return result, nil
}

// At most four SDK operations run at once. Every worker joins before any SQL
// work or return, including failure/cancellation; no partial preflight is applied.
func (s *Service) prepareOfflinePackets(ctx context.Context, packets [][]byte, codecs map[string]*Service) ([]offlinePacket, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	items := make([]offlinePacket, len(packets))
	var next atomic.Int32
	var workers sync.WaitGroup
	var failed sync.Once
	var firstErr error
	for range min(len(packets), MaxDeliveryPaths) {
		workers.Go(func() {
			for ctx.Err() == nil {
				index := int(next.Add(1) - 1)
				if index >= len(packets) {
					return
				}
				item, err := s.prepareOfflinePacket(ctx, packets[index], codecs)
				if err != nil {
					failed.Do(func() { firstErr = err; cancel() })
					return
				}
				items[index] = item
			}
		})
	}
	workers.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return items, ctx.Err()
}

func (s *Service) prepareOfflinePacket(ctx context.Context, packet []byte, codecs map[string]*Service) (offlinePacket, error) {
	var event nostr.Event
	if len(packet) == 0 || len(packet) > MaxPayloadBytes || json.Unmarshal(packet, &event) != nil || event.Kind != nostr.KindGiftWrap || len(event.Tags) != 1 || len(event.Tags[0]) != 2 || event.Tags[0][0] != "p" || !canonicalEventID(event.Tags[0][1]) {
		return offlinePacket{}, ErrStore
	}
	item := offlinePacket{id: event.ID.Hex(), recipient: event.Tags[0][1], payload: packet, priority: 3}
	if codec := codecs[item.recipient]; codec != nil {
		rumor, err := codec.unwrap(ctx, event)
		if err != nil || !hasRecipient(rumor.Tags, codec.options.Identity.NostrPublicKey()) {
			return offlinePacket{}, ErrStore
		}
		item.wrap, item.rumor, item.priority = event, rumor, 2
		item.codec = codec
		if isReceiptCompletion(rumor) {
			item.priority = 0
		} else if isReceipt(rumor) {
			item.priority = 1
		}
	} else if !s.validOuter(event, false) {
		return offlinePacket{}, ErrStore
	}
	return item, nil
}

func (s *Service) decodeOfflineProgress(ctx context.Context, id, encrypted string) (offlineProgress, error) {
	var value offlineProgress
	if len(encrypted) > 2048 {
		return value, ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, encrypted, s.options.Identity.NostrPublicKey())
	if err != nil || json.Unmarshal([]byte(plain), &value) != nil || value.Marker != offlineImportMarker || value.ID != id || !canonicalEventID(id) || !canonicalEventID(value.Digest) || value.Total < 1 || value.Total > MaxOfflinePackets || value.Next < 1 || value.Next > value.Total {
		return offlineProgress{}, ErrStore
	}
	canonical, err := json.Marshal(value)
	if err != nil || !bytes.Equal(canonical, []byte(plain)) {
		return offlineProgress{}, ErrStore
	}
	return value, nil
}

func (s *Service) writeOfflineProgress(ctx context.Context, tx *sql.Tx, value offlineProgress) error {
	if value.Next == 1 {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM offline_imports").Scan(&count); err != nil {
			return err
		}
		if count >= MaxMessages {
			return ErrBusy
		}
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	encrypted, err := s.options.Identity.Signer().Encrypt(ctx, string(data), s.options.Identity.NostrPublicKey())
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO offline_imports(id,record) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET record=excluded.record", value.ID, encrypted)
	return err
}

func (s *Service) validateOfflineProgress(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "SELECT id,record FROM offline_imports LIMIT ?", MaxMessages+1)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var id, record string
		if err := rows.Scan(&id, &record); err != nil {
			return err
		}
		count++
		if _, err := s.decodeOfflineProgress(ctx, id, record); err != nil || count > MaxMessages {
			return ErrStore
		}
	}
	return rows.Err()
}
