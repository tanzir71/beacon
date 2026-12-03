package events

import (
	"context"
	"sync"
	"time"
)

// A file operation is bound to this authenticated session, not a caller-supplied
// phone projection. Revocation and registration share phoneEvidence's boundary.
type phoneFileSession struct {
	guest  string
	ctx    context.Context
	cancel context.CancelFunc
}

func (s *Service) acquireAttachmentScope(ctx context.Context) (*invocation, context.Context, func(), error) {
	owner, expected := s, (*invocation)(nil)
	if s.host != nil {
		owner, expected = s.host, s.hostScope
	}
	a, op, release, err := owner.acquireFor(ctx, expected)
	if err != nil {
		return nil, nil, nil, err
	}
	if s.attachmentSession == nil {
		return a, op, release, nil
	}
	if s.attachmentSession.ctx.Err() != nil {
		release()
		return nil, nil, nil, ErrPhoneSession
	}
	bound, cancel := context.WithCancel(op)
	stop := context.AfterFunc(s.attachmentSession.ctx, cancel)
	return a, bound, func() { stop(); cancel(); release() }, nil
}

func (s *Service) phoneAttachmentOwner(ctx context.Context, credential, csrf string, mutation bool) (*Service, context.Context, func(), error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	a.phoneEvidence.Lock()
	session, id, digest, err := s.phoneSession(ctx, a, credential)
	if err != nil || mutation && !phoneCSRF(session, csrf) {
		a.phoneEvidence.Unlock()
		release()
		if err == nil {
			err = ErrPhoneSession
		}
		return nil, nil, nil, err
	}
	a.phones.mu.Lock()
	if a.phones.files == nil {
		a.phones.files = make(map[string]*phoneFileSession)
	}
	for key, scope := range a.phones.files {
		if scope.ctx.Err() != nil {
			scope.cancel()
			delete(a.phones.files, key)
		}
	}
	scope := a.phones.files[digest]
	if scope == nil {
		lifetime, cancel := context.WithDeadline(a.ctx, time.Unix(session.ExpiresAt, 0))
		scope = &phoneFileSession{guest: session.Guest.PublicKey, ctx: lifetime, cancel: cancel}
		a.phones.files[digest] = scope
	}
	a.phones.mu.Unlock()
	a.phoneEvidence.Unlock()
	codec := s.phoneCodec(a, id)
	codec.attachmentSession = scope
	bound, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(scope.ctx, cancel)
	return codec, bound, func() { stop(); cancel(); release() }, nil
}

func (a *invocation) revokePhoneFiles(digest, guest string) {
	a.phones.mu.Lock()
	defer a.phones.mu.Unlock()
	for key, scope := range a.phones.files {
		if key == digest || guest != "" && scope.guest == guest {
			scope.cancel()
			delete(a.phones.files, key)
		}
	}
}

func (s *Service) PhoneStageAttachment(ctx context.Context, credential, csrf, name string, data []byte) (Attachment, error) {
	codec, ctx, release, err := s.phoneAttachmentOwner(ctx, credential, csrf, true)
	if err != nil {
		return Attachment{}, err
	}
	defer release()
	return codec.StageAttachment(ctx, name, data)
}

func (s *Service) PhoneAttachmentStorage(ctx context.Context, credential string) (AttachmentStorage, error) {
	codec, ctx, release, err := s.phoneAttachmentOwner(ctx, credential, "", false)
	if err != nil {
		return AttachmentStorage{}, err
	}
	defer release()
	return codec.AttachmentStorage(ctx)
}

func (s *Service) PhoneStartAttachmentFetch(ctx context.Context, credential, csrf, message, attachment string) (AttachmentJob, error) {
	codec, ctx, release, err := s.phoneAttachmentOwner(ctx, credential, csrf, true)
	if err != nil {
		return AttachmentJob{}, err
	}
	defer release()
	return codec.StartAttachmentFetch(ctx, message, attachment)
}

func (s *Service) PhoneCancelAttachmentFetch(ctx context.Context, credential, csrf, id string) (AttachmentJob, error) {
	codec, ctx, release, err := s.phoneAttachmentOwner(ctx, credential, csrf, true)
	if err != nil {
		return AttachmentJob{}, err
	}
	defer release()
	return codec.CancelAttachmentFetch(ctx, id)
}

func (s *Service) PhoneClearAttachments(ctx context.Context, credential, csrf string) error {
	codec, ctx, release, err := s.phoneAttachmentOwner(ctx, credential, csrf, true)
	if err != nil {
		return err
	}
	defer release()
	return codec.ClearAttachments(ctx)
}

// PhoneAttachmentLease binds bounded HTTP input/output to the actual session.
// Logout, expiry and shutdown cancel Context immediately.
type PhoneAttachmentLease struct {
	Context context.Context
	once    sync.Once
	release func()
}

func (r *PhoneAttachmentLease) Close() {
	if r != nil {
		r.once.Do(func() {
			if r.release != nil {
				r.release()
			}
		})
	}
}

func (s *Service) PhoneAttachmentIO(ctx context.Context, credential, csrf string) (*PhoneAttachmentLease, error) {
	_, ctx, release, err := s.phoneAttachmentOwner(ctx, credential, csrf, true)
	if err != nil {
		return nil, err
	}
	return &PhoneAttachmentLease{Context: ctx, release: release}, nil
}

// PhoneAttachmentRead retains the session/Events lease through the response.
type PhoneAttachmentRead struct {
	*PhoneAttachmentLease
	File Attachment
	Data []byte
}

func (s *Service) PhoneOpenAttachment(ctx context.Context, credential, csrf, message, attachment string) (*PhoneAttachmentRead, error) {
	codec, ctx, release, err := s.phoneAttachmentOwner(ctx, credential, csrf, true)
	if err != nil {
		return nil, err
	}
	ref, data, err := codec.ReadAttachmentFile(ctx, message, attachment)
	if err != nil {
		release()
		return nil, err
	}
	return &PhoneAttachmentRead{PhoneAttachmentLease: &PhoneAttachmentLease{Context: ctx, release: release}, File: ref, Data: data}, nil
}
