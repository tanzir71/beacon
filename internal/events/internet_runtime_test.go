package events

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type emptyInternetSources struct{ queries int }

func (s *emptyInternetSources) InternetSeedRoutes(context.Context, time.Time) ([]addressbook.InternetSeedRoute, error) {
	s.queries++
	return nil, nil
}
func (*emptyInternetSources) InternetRetryAt(context.Context, addressbook.InternetSeedRoute, time.Time) (time.Time, error) {
	return time.Time{}, nil
}

func TestInternetRuntimeConstructionDoesNotQueryStartOrOpenStore(t *testing.T) {
	id := newIdentity(t)
	sources := &emptyInternetSources{}
	database := filepath.Join(t.TempDir(), "missing", "messages.db")
	service := NewService(Options{Identity: id, DatabasePath: database, Internet: &InternetOptions{Sources: sources, Transport: internet.New(nil, policy.NewConnectionBudget(), policy.NewTrafficBudget(), func() bool { return true })}})
	if sources.queries != 0 || service.Ready() {
		t.Fatal("constructor started Internet work")
	}
	state := service.InternetStatus()
	if state.Active != 0 || state.Ready != 0 || state.Attempts != 0 {
		t.Fatal("constructor exposed running sources", state)
	}
	if _, err := os.Stat(database); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("constructor opened message state", err)
	}
}
