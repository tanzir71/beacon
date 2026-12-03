package internet

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func nativeChainPEM(certificates ...*x509.Certificate) []byte {
	var wire []byte
	for _, cert := range certificates {
		wire = append(wire, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})...)
	}
	return wire
}

func TestOfflineNativeChainWorkspaceSmoke(t *testing.T) {
	certs := nativeCertificateFixture(t, "http://issuer.invalid", nil)
	workspace := &tlsWorkspace{directory: t.TempDir()}
	peers := []*x509.Certificate{certs.leaf, certs.intermediate}
	selected := nativeChainPEM(certs.leaf, certs.intermediate, certs.root)
	called := false
	runner := func(ctx context.Context, args []string) ([]byte, error) {
		called = true
		want := []string{"verify-cert", "-q", "-L", "-R", "offline", "-p", "ssl", "-n", "approved.example", "-P"}
		if ctx.Err() != nil || !slices.Equal(args[:len(want)], want) || len(args) != len(want)+2*len(peers) {
			t.Fatal("native trust command lost its offline/name/policy boundary", args)
		}
		for index, peer := range peers {
			path := args[len(want)+index*2+1]
			if args[len(want)+index*2] != "-c" || !strings.HasPrefix(path, filepath.Join(workspace.directory, tlsWorkspaceName)+string(os.PathSeparator)) {
				t.Fatal("certificate escaped managed state", path)
			}
			wire, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(wire, peer.Raw) {
				t.Fatal("staged certificate changed", err)
			}
		}
		return append([]byte("---\nCertificate chain\n 0: native label\n"), selected...), nil
	}
	if err := verifyOfflineNativeChain(t.Context(), workspace, "approved.example", peers, runner); err != nil || !called {
		t.Fatal("offline selected chain failed", err)
	}
	entries, err := os.ReadDir(filepath.Join(workspace.directory, tlsWorkspaceName))
	if err != nil || len(entries) != 0 || len(workspace.active) != 0 {
		t.Fatal("staging survived verification", err)
	}
	// Native tools may print the chain on failure: stdout alone is not trust.
	failure := errors.New("native trust denied")
	if err := verifyOfflineNativeChain(t.Context(), workspace, "approved.example", peers, func(context.Context, []string) ([]byte, error) { return selected, failure }); !errors.Is(err, failure) {
		t.Fatal("failed native decision was ignored", err)
	}
	if err := verifySelectedNativeChain("another.example", certs.leaf, selected); err == nil {
		t.Fatal("wrong hostname accepted")
	}
	if err := verifySelectedNativeChain("approved.example", certs.leaf, nativeChainPEM(certs.intermediate, certs.root)); err == nil {
		t.Fatal("selected chain not bound to TLS leaf")
	}
	canceled, cancel := context.WithCancel(t.Context())
	if err := verifyOfflineNativeChain(canceled, workspace, "approved.example", peers, func(ctx context.Context, _ []string) ([]byte, error) { cancel(); return selected, nil }); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled native decision accepted", err)
	}
	// Constructor/Supported must not create the supplied state path.
	missing := filepath.Join(t.TempDir(), "absent")
	transport := New(nil, nil, nil, nil, Options{StateDirectory: missing})
	_ = transport.Supported()
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("constructor performed filesystem work", err)
	}
	// A replaced namespace must not inherit verification authority or lose its
	// foreign canary, even when the replacement is another regular directory.
	managed := filepath.Join(workspace.directory, tlsWorkspaceName)
	if err := os.Rename(managed, managed+"-retired"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(managed, 0700); err != nil {
		t.Fatal(err)
	}
	canary := filepath.Join(managed, "foreign.txt")
	if err := os.WriteFile(canary, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	called = false
	if err := verifyOfflineNativeChain(t.Context(), workspace, "approved.example", peers, runner); err == nil || called {
		t.Fatal("replacement retained native verification authority", err)
	}
	if wire, err := os.ReadFile(canary); err != nil || string(wire) != "preserve" {
		t.Fatal("foreign staging replacement changed", err)
	}
}
