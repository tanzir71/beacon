package links

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/event"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// Reproduce construction order with a real SDK event bus: the subscriber exists
// before publication workers start, and several synchronous address events fire.
func TestRecordStartupAddressEventsDoNotBlockSmoke(t *testing.T) {
	s := loopbackService(t, "tcp", nil)
	startTestService(t, s)
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), s.opts.Identity)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	s.opts.Records = book
	if err := s.prepareRecordExchange(s.scope); err != nil {
		t.Fatal(err)
	}
	x := s.scope.exchange
	defer x.close()
	emitter, err := s.scope.h.EventBus().Emitter(new(event.EvtLocalAddressesUpdated))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = emitter.Close() }()
	done := make(chan error, 1)
	go func() {
		for range 4 {
			if err := emitter.Emit(event.EvtLocalAddressesUpdated{}); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		x.close()
		<-done
		t.Fatal("startup address notification blocked before publisher started")
	}
	select {
	case <-x.addressChanges:
	default:
		t.Fatal("latest address hint was lost")
	}
}
