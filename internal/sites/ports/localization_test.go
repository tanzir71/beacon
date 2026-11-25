package ports

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestCancelledProbeKeepsJoinedLanguageAndCause(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	listener, selection, err := Acquire(ctx, "127.0.0.1", 0)
	if listener != nil {
		_ = listener.Close()
		t.Fatal("cancelled probe acquired a listener")
	}
	if !errors.Is(err, context.Canceled) || len(selection.Attempted) != 0 || !strings.Contains(i18n.ErrorText("bn", err), "Kono HTTP port pawa jayni") {
		t.Fatalf("cancelled probe changed language/cause or attempted a bind: %#v %v", selection, err)
	}
}
