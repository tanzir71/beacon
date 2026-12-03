package events

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// AttachmentJob is current local file progress, separate from message delivery.
// One job belongs to the current Events invocation; no credentials or filenames
// are placed in its identifier, and a browser request does not own its lifetime.
type AttachmentJob struct {
	ID         string `json:"id"`
	Message    string `json:"message"`
	Attachment string `json:"attachment"`
	State      string `json:"state"`
	Bytes      int64  `json:"bytes"`
	Total      int64  `json:"total"`
	Cancelling bool   `json:"cancelling,omitempty"`
}

type attachmentJob struct {
	mu     sync.Mutex
	view   AttachmentJob
	owner  string
	cancel context.CancelFunc
}

func (j *attachmentJob) snapshot() AttachmentJob {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.view
}

// AttachmentStorage reports content bytes, not ciphertext/database allocation.
// Shared pool aggregates reveal no other identity's filenames or references.
type AttachmentStorage struct {
	Files              int            `json:"files"`
	Bytes              int64          `json:"bytes"`
	PoolFiles          int            `json:"pool_files"`
	PoolBytes          int64          `json:"pool_bytes"`
	MaxPoolFiles       int            `json:"max_pool_files"`
	MaxPoolBytes       int64          `json:"max_pool_bytes"`
	MaxFileBytes       int64          `json:"max_file_bytes"`
	MaxFilesPerMessage int            `json:"max_files_per_message"`
	Busy               bool           `json:"busy"`
	Job                *AttachmentJob `json:"job,omitempty"`
	// Hosted is returned only to this computer's operator-facing root owner.
	// A phone's own projection never includes other identities or their storage.
	Hosted []HostedAttachmentStorage `json:"hosted,omitempty"`
}

type HostedAttachmentStorage struct {
	PublicKey      string `json:"public_key"`
	Files          int    `json:"files"`
	Bytes          int64  `json:"bytes"`
	ActiveSessions int    `json:"active_sessions"`
}

func (s *Service) AttachmentStorage(ctx context.Context) (AttachmentStorage, error) {
	a, ctx, release, err := s.acquireAttachmentScope(ctx)
	if err != nil {
		return AttachmentStorage{}, err
	}
	defer release()
	owner := s.options.Identity.NostrPublicKey().Hex()
	result := AttachmentStorage{MaxPoolFiles: maxAttachmentManifests, MaxPoolBytes: maxAttachmentStoreBytes, MaxFileBytes: MaxAttachmentBytes, MaxFilesPerMessage: MaxAttachments}
	err = a.db.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM attachment_manifests WHERE owner=?),
 (SELECT coalesce(sum(size),0) FROM attachment_chunks WHERE owner=?),
 (SELECT count(*) FROM attachment_manifests),
 (SELECT coalesce(sum(size),0) FROM attachment_chunks)`, owner, owner).Scan(&result.Files, &result.Bytes, &result.PoolFiles, &result.PoolBytes)
	if err != nil {
		return AttachmentStorage{}, err
	}
	if s.host == nil {
		result.Hosted, err = s.hostedAttachmentStorage(ctx, a)
		if err != nil {
			return AttachmentStorage{}, err
		}
	}
	a.attachmentJobMu.Lock()
	result.Busy = a.attachmentClearing || len(a.attachment) > 0
	if a.attachmentJob != nil && a.attachmentJob.snapshot().State == "running" {
		result.Busy = true
	}
	if job := a.attachmentJob; job != nil && job.owner == owner {
		view := job.snapshot()
		result.Job = &view
	}
	a.attachmentJobMu.Unlock()
	return result, nil
}

// StartAttachmentFetch admits one joined Events-owned job. The short caller
// context authorizes admission only. Shutdown, explicit cancellation or a
// fifteen-minute job deadline ends work while retaining verified chunks.
func (s *Service) StartAttachmentFetch(ctx context.Context, messageID, attachmentID string) (AttachmentJob, error) {
	a, ctx, release, err := s.acquireAttachmentScope(ctx)
	if err != nil {
		return AttachmentJob{}, err
	}
	message, err := s.attachmentMessage(ctx, a.db, messageID)
	owner := s.options.Identity.NostrPublicKey().Hex()
	if err != nil || message.From != owner && message.To != owner {
		release()
		return AttachmentJob{}, ErrAttachmentMissing
	}
	ref, err := attachmentReference(message, attachmentID)
	if err != nil {
		release()
		return AttachmentJob{}, err
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		release()
		return AttachmentJob{}, err
	}
	a.attachmentJobMu.Lock()
	if a.attachmentClearing || a.attachmentJob != nil && a.attachmentJob.snapshot().State == "running" {
		a.attachmentJobMu.Unlock()
		release()
		return AttachmentJob{}, ErrBusy
	}
	jobCtx, cancel := context.WithTimeout(a.ctx, 15*time.Minute)
	var stopSession func() bool
	if s.attachmentSession != nil {
		stopSession = context.AfterFunc(s.attachmentSession.ctx, cancel)
	}
	job := &attachmentJob{owner: owner, cancel: cancel, view: AttachmentJob{ID: hex.EncodeToString(nonce[:]), Message: messageID, Attachment: attachmentID, State: "running", Total: ref.Size}}
	a.attachmentJob = job
	view := job.snapshot()
	a.attachmentJobMu.Unlock()
	go func() {
		defer release() // This admitted lease also joins the worker at shutdown.
		defer cancel()
		if stopSession != nil {
			defer stopSession()
		}
		var failure error
		defer func() {
			panicked := recover() != nil
			job.mu.Lock()
			defer job.mu.Unlock()
			job.view.State = "failed"
			if jobCtx.Err() != nil || job.view.Cancelling || s.attachmentSession != nil && s.attachmentSession.ctx.Err() != nil {
				job.view.State = "cancelled"
			} else if failure == nil && !panicked {
				job.view.State = "complete"
				job.view.Bytes = job.view.Total
			}
		}()
		failure = s.fetchAttachment(jobCtx, messageID, attachmentID, func(received, total int64) {
			job.mu.Lock()
			job.view.Bytes, job.view.Total = received, total
			job.mu.Unlock()
		})
	}()
	return view, nil
}

func (s *Service) CancelAttachmentFetch(ctx context.Context, id string) (AttachmentJob, error) {
	a, _, release, err := s.acquireAttachmentScope(ctx)
	if err != nil {
		return AttachmentJob{}, err
	}
	defer release()
	a.attachmentJobMu.Lock()
	defer a.attachmentJobMu.Unlock()
	job := a.attachmentJob
	if job == nil || job.owner != s.options.Identity.NostrPublicKey().Hex() || job.snapshot().ID != id {
		return AttachmentJob{}, ErrAttachmentMissing
	}
	job.mu.Lock()
	defer job.mu.Unlock()
	if job.view.State == "running" {
		job.view.Cancelling = true
		job.cancel()
	}
	return job.view, nil
}

// ClearAttachments removes only this local identity's file bytes/manifests.
// Messages and their authenticated references remain. The explicit caller must
// warn that people can no longer fetch sent files whose local copy is removed.
func (s *Service) ClearAttachments(ctx context.Context) error {
	a, ctx, release, err := s.acquireAttachmentScope(ctx)
	if err != nil {
		return err
	}
	defer release()
	owner := s.options.Identity.NostrPublicKey().Hex()
	return clearOwnerAttachments(ctx, a, owner)
}

// ClearHostedAttachments is an explicit host-operator capability. A live phone
// session is not required, so expired/revoked guests cannot strand shared quota.
// Its identity, sessions, messages and sealed file references remain intact.
func (s *Service) ClearHostedAttachments(ctx context.Context, public string) error {
	if s.host != nil || !canonicalPublic(public) {
		return ErrPhoneSession
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	if public == s.options.Identity.NostrPublicKey().Hex() {
		return ErrPhoneSession
	}
	if _, err := s.heldPhone(ctx, a.db, public); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAttachmentMissing
		}
		return err
	}
	return clearOwnerAttachments(ctx, a, public)
}

func (s *Service) hostedAttachmentStorage(ctx context.Context, a *invocation) ([]HostedAttachmentStorage, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT g.public,
 (SELECT count(*) FROM attachment_manifests WHERE owner=g.public),
 (SELECT coalesce(sum(size),0) FROM attachment_chunks WHERE owner=g.public),
 (SELECT count(*) FROM phone_sessions WHERE guest=g.public AND expires>?)
 FROM phone_guests g ORDER BY g.public LIMIT ?`, time.Now().Unix(), MaxPhoneGuests+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := make([]HostedAttachmentStorage, 0)
	for rows.Next() {
		var item HostedAttachmentStorage
		if err := rows.Scan(&item.PublicKey, &item.Files, &item.Bytes, &item.ActiveSessions); err != nil {
			return nil, err
		}
		if len(result) >= MaxPhoneGuests || !canonicalPublic(item.PublicKey) || item.Files < 0 || item.Files > maxAttachmentManifests || item.Bytes < 0 || item.Bytes > maxAttachmentStoreBytes || item.ActiveSessions < 0 || item.ActiveSessions > MaxPhoneSessions {
			return nil, ErrStore
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func clearOwnerAttachments(ctx context.Context, a *invocation, owner string) error {
	a.attachmentJobMu.Lock()
	if a.attachmentClearing {
		a.attachmentJobMu.Unlock()
		return ErrBusy
	}
	if job := a.attachmentJob; job != nil && job.owner != owner && job.snapshot().State == "running" {
		a.attachmentJobMu.Unlock()
		return ErrBusy
	}
	a.attachmentClearing = true
	defer func() {
		a.attachmentJobMu.Lock()
		a.attachmentClearing = false
		a.attachmentJobMu.Unlock()
	}()
	if job := a.attachmentJob; job != nil && job.owner == owner {
		job.mu.Lock()
		if job.view.State == "running" {
			job.view.Cancelling = true
			job.cancel()
		}
		job.mu.Unlock()
	}
	a.attachmentJobMu.Unlock()
	wait, stopWait := context.WithTimeout(ctx, 2*time.Second)
	defer stopWait()
	select {
	case a.attachment <- struct{}{}:
		defer func() { <-a.attachment }()
	case <-wait.Done():
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrBusy
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, table := range []string{"attachment_manifests", "attachment_chunks"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE owner=?", owner); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	a.attachmentJobMu.Lock()
	if a.attachmentJob != nil && a.attachmentJob.owner == owner {
		a.attachmentJob = nil
	}
	a.attachmentJobMu.Unlock()
	return nil
}
