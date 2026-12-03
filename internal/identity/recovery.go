package identity

import (
	"crypto/subtle"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip19"
	"github.com/tanzir71/beacon/internal/i18n"
)

var ErrRecoveryCode = i18n.Errorf("recovery.errorCode")
var ErrRecoveryExists = i18n.Errorf("recovery.errorExists")

// RecoveryCode returns the SDK's canonical checksummed nsec representation.
// It is the full, unencrypted installation secret. Only an explicit local
// operator/first-run capability may expose it; never log or place it in a URL.
func (id *Identity) RecoveryCode() (string, error) {
	if id == nil || id.key == nil {
		return "", ErrRecoveryCode
	}
	raw, err := id.key.Raw()
	if err != nil {
		return "", ErrRecoveryCode
	}
	defer clear(raw)
	if len(raw) != 32 {
		return "", ErrRecoveryCode
	}
	var secret nostr.SecretKey
	copy(secret[:], raw)
	defer clear(secret[:])
	if err := validateScalar(secret); err != nil {
		return "", ErrRecoveryCode
	}
	return nip19.EncodeNsec(secret), nil
}

// RestoreCode exclusively publishes a valid SDK recovery code under the same
// owner-only policy as Open. Existing/competing identities are never replaced;
// restoring an equal scalar is idempotent. Path is trusted local state config.
func RestoreCode(path, code string) (*Identity, error) {
	if path == "" || len(code) > 128 {
		return nil, ErrRecoveryCode
	}
	code = strings.TrimSpace(code)
	if len(code) != 63 || !strings.HasPrefix(code, "nsec1") {
		return nil, ErrRecoveryCode
	}
	prefix, value, err := nip19.Decode(code)
	if err != nil || prefix != "nsec" {
		return nil, ErrRecoveryCode
	}
	secret, ok := value.(nostr.SecretKey)
	if !ok {
		return nil, ErrRecoveryCode
	}
	defer clear(secret[:])
	if nip19.EncodeNsec(secret) != code || validateScalar(secret) != nil {
		return nil, ErrRecoveryCode
	}
	compare := func(existing *Identity) (*Identity, error) {
		raw, err := existing.key.Raw()
		if err != nil {
			return nil, ErrRecoveryCode
		}
		defer clear(raw)
		if subtle.ConstantTimeCompare(raw, secret[:]) != 1 {
			return nil, ErrRecoveryExists
		}
		return existing, nil
	}
	if existing, err := Load(path); err == nil {
		return compare(existing)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, i18n.Errorf("platform.errorCreateIdentityDirectory", err)
	}
	file, err := createPrivateTemp(filepath.Dir(path))
	if err != nil {
		return nil, i18n.Errorf("platform.errorCreateTemporaryIdentity", err)
	}
	defer func() { _ = os.Remove(file.Name()) }()
	defer func() { _ = file.Close() }()
	if err := protectPrivateFile(file); err != nil {
		return nil, i18n.Errorf("platform.errorProtectIdentity", err)
	}
	if _, err := io.WriteString(file, secret.Hex()); err != nil {
		return nil, i18n.Errorf("platform.errorWriteIdentity", err)
	}
	if err := file.Sync(); err != nil {
		return nil, i18n.Errorf("platform.errorSyncIdentity", err)
	}
	if err := file.Close(); err != nil {
		return nil, i18n.Errorf("platform.errorCloseIdentity", err)
	}
	if err := os.Link(file.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, i18n.Errorf("platform.errorPublishIdentityWithoutReplacement", err)
	}
	restored, err := Load(path)
	if err != nil {
		return nil, err
	}
	return compare(restored)
}
