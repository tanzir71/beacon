package main

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/state"
)

const localOperatorTimeout = 5 * time.Second

func operatorAddress(address, token string) string {
	if token == "" {
		return address
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return address
	}
	parsed.Fragment = "operator=" + token
	return parsed.String()
}

func loadOperatorCredential(ctx context.Context, statePath, encrypted string) (string, error) {
	if encrypted == "" {
		return "", nil
	}
	keyPath := filepath.Join(filepath.Dir(statePath), "identity.key")
	if _, err := os.Lstat(keyPath); err != nil {
		return "", i18n.Errorf("cli.theInstallationIdentityIsMissingOperatorAccessWasNot")
	} // #nosec G703 -- explicit local state directory, never request data.
	key, err := identity.Open(keyPath)
	if err != nil {
		return "", err
	}
	token, err := key.Signer().Decrypt(ctx, encrypted, key.NostrPublicKey())
	if err != nil {
		return "", i18n.Errorf("cli.theLocalOperatorCredentialCouldNotBeVerified")
	}
	decoded, err := hex.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return "", i18n.Errorf("cli.theLocalOperatorCredentialIsInvalid")
	}
	return token, nil
}

func desktopOperatorAddress(address, statePath string) string {
	snapshot, err := state.Load(statePath)
	if err != nil {
		return address
	}
	ctx, cancel := context.WithTimeout(context.Background(), localOperatorTimeout)
	defer cancel()
	token, err := loadOperatorCredential(ctx, statePath, snapshot.OperatorCredential)
	if err != nil {
		return address
	}
	return operatorAddress(address, token)
}

type operatorTransport struct {
	base      http.RoundTripper
	authority string
	token     string
}

func (transport operatorTransport) CloseIdleConnections() {
	if closer, ok := transport.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

func (transport operatorTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != "http" || request.URL.Host != transport.authority {
		return nil, i18n.Errorf("cli.operatorCredentialsCannotLeaveTheLocalBeaconAuthority")
	}
	owned := request.Clone(request.Context())
	owned.Header.Set("X-Beacon-Operator", transport.token)
	return transport.base.RoundTrip(owned)
}
