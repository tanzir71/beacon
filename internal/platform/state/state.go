// Package state persists Beacon's machine-managed runtime state as atomic JSON.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/tanzir71/beacon/internal/i18n"
)

// Warning is a machine-readable runtime warning with friendly copy.
type Warning struct {
	Code    string    `json:"code"`
	Message string    `json:"message"`
	Copy    i18n.Copy `json:"copy,omitzero"`
}

// Localize resolves owned copy while legacy messages remain raw data.
func (warning Warning) Localize(locale string) string {
	return warning.Copy.Text(locale, warning.Message)
}

// LocalizedWarnings returns independently owned output; it never rewrites state.
func LocalizedWarnings(warnings []Warning, locale string) []Warning {
	if warnings == nil {
		return nil
	}
	result := make([]Warning, len(warnings))
	for index, warning := range warnings {
		warning.Copy = warning.Copy.Clone()
		warning.Message = warning.Localize(locale)
		result[index] = warning
	}
	return result
}

// State is the small runtime snapshot persisted between starts.
type State struct {
	HTTPPort int       `json:"http_port"`
	Warnings []Warning `json:"warnings,omitempty"`
	// OperatorCredential is NIP-44 self-encrypted with the installation identity.
	// It is not an HTTP token and is never included in the public status response.
	OperatorCredential string `json:"operator_credential,omitempty"`
}

// DefaultPath returns the per-user runtime-state path.
func DefaultPath() (string, error) {
	if runtime.GOOS == "windows" {
		root, err := os.UserCacheDir()
		if err != nil {
			return "", i18n.Errorf("platform.errorFindLocalAppDataDirectory", err)
		}
		return filepath.Join(root, "Beacon", "state.json"), nil
	}
	if root := os.Getenv("XDG_DATA_HOME"); root != "" {
		return filepath.Join(root, "beacon", "state.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", i18n.Errorf("platform.errorFindHomeDirectory", err)
	}
	return filepath.Join(home, ".local", "share", "beacon", "state.json"), nil
}

// Load reads a runtime snapshot, returning an empty state when absent.
func Load(path string) (State, error) {
	// #nosec G304 -- path is Beacon's configured per-user state path, not request data.
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, i18n.Errorf("platform.errorReadState", path, err)
	}
	var snapshot State
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return State{}, i18n.Errorf("platform.errorParseState", path, err)
	}
	return snapshot, nil
}

// Save atomically replaces the runtime snapshot and keeps one backup.
func Save(path string, snapshot State) error {
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return i18n.Errorf("platform.errorEncodeState", err)
	}
	data = append(data, '\n')
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return i18n.Errorf("platform.errorCreateStateDirectory", err)
	}
	temporary, err := os.CreateTemp(directory, "state-*.tmp")
	if err != nil {
		return i18n.Errorf("platform.errorCreateTemporaryState", err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = os.Remove(temporaryPath)
	}()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("platform.errorProtectTemporaryState", err)
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("platform.errorWriteTemporaryState", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return i18n.Errorf("platform.errorSyncTemporaryState", err)
	}
	if err := temporary.Close(); err != nil {
		return i18n.Errorf("platform.errorCloseTemporaryState", err)
	}

	backup := path + ".bak"
	_ = os.Remove(backup)
	if err := os.Rename(path, backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("platform.errorBackUpPriorState", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		_ = os.Rename(backup, path)
		return i18n.Errorf("platform.errorReplaceState", err)
	}
	_ = os.Remove(backup)
	return nil
}
