package main

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/state"
)

func TestOperatorCredentialIsEncryptedAndBoundToInstallation(t *testing.T) {
	directory := t.TempDir()
	keyPath := filepath.Join(directory, "identity.key")
	key, err := identity.Open(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("ab", 32)
	encrypted, err := key.Signer().Encrypt(context.Background(), token, key.NostrPublicKey())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(encrypted, token) {
		t.Fatal("operator credential was saved as plaintext")
	}
	got, err := loadOperatorCredential(context.Background(), filepath.Join(directory, "state.json"), encrypted)
	if err != nil || got != token {
		t.Fatalf("credential reload = %q %v", got, err)
	}
	statePath := filepath.Join(directory, "state.json")
	if err := state.Save(statePath, state.State{OperatorCredential: encrypted}); err != nil {
		t.Fatal(err)
	}
	address := "http://127.0.0.1:8123/"
	if got := desktopOperatorAddress(address, statePath); got != operatorAddress(address, token) {
		t.Fatal("desktop launcher did not restore the installation capability")
	}
	otherDirectory := t.TempDir()
	if _, err := identity.Open(filepath.Join(otherDirectory, "identity.key")); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOperatorCredential(context.Background(), filepath.Join(otherDirectory, "state.json"), encrypted); err == nil {
		t.Fatal("another installation accepted the operator capability")
	}
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOperatorCredential(context.Background(), filepath.Join(directory, "state.json"), encrypted); err == nil {
		t.Fatal("credential loader recreated a missing identity")
	}
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatalf("missing key was replaced: %v", err)
	}
	if got := desktopOperatorAddress(address, statePath); got != address {
		t.Fatal("desktop launcher restored a capability without the installation key")
	}
}

func TestOperatorBootstrapStaysOutOfTheHTTPQuery(t *testing.T) {
	token := strings.Repeat("cd", 32)
	address := operatorAddress("http://127.0.0.1:8123/", token)
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.RawQuery != "" || parsed.Path != "/" || parsed.Fragment != "operator="+token {
		t.Fatalf("unsafe bootstrap URL = %s", address)
	}
}

func TestOperatorTransportNeverForwardsCapabilitiesToAnotherAuthority(t *testing.T) {
	const token = "private test capability"
	called := 0
	transport := operatorTransport{authority: "127.0.0.1:8123", token: token, base: operatorRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		called++
		if request.Header.Get("X-Beacon-Operator") != token {
			t.Error("authorized local request lost its capability")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}")), Header: make(http.Header)}, nil
	})}
	for _, address := range []string{"http://example.invalid/", "http://127.0.0.1:9999/", "https://127.0.0.1:8123/"} {
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, address, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := transport.RoundTrip(request)
		if response != nil {
			_ = response.Body.Close()
		}
		if err == nil {
			t.Fatalf("operator capability could leave its authority: %s", address)
		}
		if request.Header.Get("X-Beacon-Operator") != "" {
			t.Fatal("caller-owned request was mutated")
		}
	}
	if called != 0 {
		t.Fatal("an untrusted authority reached the network transport")
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8123/_beacon/api/messages", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if called != 1 || request.Header.Get("X-Beacon-Operator") != "" {
		t.Fatal("local capability injection did not retain request ownership")
	}
}

type operatorRoundTripFunc func(*http.Request) (*http.Response, error)

func (function operatorRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}
