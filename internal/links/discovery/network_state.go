package discovery

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/tanzir71/beacon/internal/i18n"
)

type networkDiskState struct {
	LastLANIP string     `json:"last_lan_ip,omitempty"`
	Change    *LANChange `json:"change,omitempty"`
}

func (manager *Manager) initializeNetworkState() {
	if manager.noticePath == "" {
		return
	}
	state, err := loadNetworkState(manager.noticePath)
	if err != nil {
		manager.logf(i18n.Text("en", "discovery.logLoadLANAddressHistory"), err)
		return
	}
	current := ""
	if manager.snapshot.LANIP.IsValid() {
		current = manager.snapshot.LANIP.String()
	}
	manager.lastLANIP = state.LastLANIP
	manager.snapshot.LANChange = state.Change
	if current != "" {
		if manager.lastLANIP != "" && manager.lastLANIP != current {
			manager.snapshot.LANChange = &LANChange{OldLANIP: manager.lastLANIP, NewLANIP: current}
		}
		manager.lastLANIP = current
	}
	if err := manager.saveNetworkStateLocked(); err != nil {
		manager.logf(i18n.Text("en", "discovery.logPersistLANAddressHistory"), err)
	}
}

func (manager *Manager) saveNetworkStateLocked() error {
	if manager.noticePath == "" {
		return nil
	}
	return saveNetworkState(manager.noticePath, networkDiskState{
		LastLANIP: manager.lastLANIP,
		Change:    manager.snapshot.LANChange,
	})
}

func loadNetworkState(path string) (networkDiskState, error) {
	// #nosec G304 -- path is the configured Beacon machine-state path.
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return networkDiskState{}, nil
	}
	if err != nil {
		return networkDiskState{}, i18n.Errorf("discovery.errorReadLANAddressHistory", err)
	}
	var state networkDiskState
	if err := json.Unmarshal(data, &state); err != nil {
		return networkDiskState{}, i18n.Errorf("discovery.errorParseLANAddressHistory", err)
	}
	return state, nil
}

func saveNetworkState(path string, state networkDiskState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return i18n.Errorf("discovery.errorEncodeLANAddressHistory", err)
	}
	data = append(data, '\n')
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return i18n.Errorf("discovery.errorCreateLANAddressStateDirectory", err)
	}
	temporary, err := os.CreateTemp(directory, "network-*.tmp")
	if err != nil {
		return i18n.Errorf("discovery.errorCreateTemporaryLANAddressState", err)
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("discovery.errorProtectTemporaryLANAddressState", err)
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("discovery.errorWriteTemporaryLANAddressState", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("discovery.errorSyncTemporaryLANAddressState", err)
	}
	if err := temporary.Close(); err != nil {
		return i18n.Errorf("discovery.errorCloseTemporaryLANAddressState", err)
	}
	backup := path + ".bak"
	_ = os.Remove(backup)
	if err := os.Rename(path, backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("discovery.errorBackUpLANAddressState", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		_ = os.Rename(backup, path)
		return i18n.Errorf("discovery.errorReplaceLANAddressState", err)
	}
	_ = os.Remove(backup)
	return nil
}
