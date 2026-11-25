//go:build tray

package main

import (
	"testing"

	"github.com/tanzir71/beacon/internal/platform/traymenu"
)

func TestTrayServerStateDoesNotKeepSharingAfterPause(t *testing.T) {
	server := &trayServer{}
	server.setPublicSharing(true) // No native tray is ready in this fixture.
	server.mu.Lock()
	if got := server.iconStateLocked(); got != traymenu.Paused {
		t.Errorf("stopped application advertises state %v", got)
	}
	server.active = &trayRun{}
	if got := server.iconStateLocked(); got != traymenu.Sharing {
		t.Errorf("active public sharing state = %v", got)
	}
	server.publicSharing = false
	if got := server.iconStateLocked(); got != traymenu.Running {
		t.Errorf("active private application state = %v", got)
	}
	server.mu.Unlock()
}
