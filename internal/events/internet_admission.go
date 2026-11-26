package events

import "context"

// A closed generation broadcasts committed capacity/source facts to every source.
// Channels are replaced, not queued; a busy consumer can observe a generation
// change after its query without losing an intervening release.
func (a *invocation) admissionReleased() {
	a.admissionMu.Lock()
	defer a.admissionMu.Unlock()
	if a.admissionChanged != nil {
		close(a.admissionChanged)
	}
	a.admissionChanged = make(chan struct{})
}

func (s *Service) recoveryChanges(ctx context.Context, scope *invocation) (<-chan struct{}, error) {
	a, _, release, err := s.acquireFor(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer release()
	a.admissionMu.Lock()
	defer a.admissionMu.Unlock()
	if a.admissionChanged == nil {
		a.admissionChanged = make(chan struct{})
	}
	return a.admissionChanged, nil
}
