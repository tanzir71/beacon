package internet

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/platform/updatecheck"
	"github.com/tanzir71/beacon/internal/sites/runtimes"
)

func TestGuardedUpdateMetadataUsesReviewedPrefixAndIdleBudgetSmoke(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, `{"tag_name":"v1.1.0","html_url":"https://releases.example/project/tag/v1.1.0","assets":[{"browser_download_url":"https://ignored.example/file"}]}`)
	}))
	defer server.Close()
	_, route, transport, connections, traffic := resourceFixture(t, server, addressbook.SeedResource{Purpose: "updates", Name: "beacon", URL: server.URL + "/latest", ReleasePrefix: "https://releases.example/project/tag/", MaxBytes: 64 << 10})
	client, err := transport.ResourceClient(t.Context(), route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	value, err := updatecheck.Check(t.Context(), updatecheck.Options{CurrentVersion: "1.0.0", Client: client, Endpoint: route.Resource.URL, ReleasePrefix: route.Resource.ReleasePrefix})
	if err != nil || !value.Available || value.Version != "1.1.0" || hits.Load() != 1 {
		t.Fatal("guarded metadata source failed or fetched an asset", value, err, hits.Load())
	}
	if snapshot := traffic.Snapshot(); snapshot.PayloadBytes <= 0 || snapshot.PendingBytes != 0 || snapshot.ActivePayloadBytes != 0 || snapshot.ActiveTransfers != 0 || connections.Snapshot().Total != 0 {
		t.Fatal("metadata escaped idle accounting or retained ownership", snapshot)
	}
}

func TestGuardedResourceInstallsPinnedRuntimeThroughAtomicRegistrationSmoke(t *testing.T) {
	content := bytes.Repeat([]byte("runtime fixture bytes\n"), 4000)
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	entry, err := writer.CreateHeader(&zip.FileHeader{Name: "php-cgi.exe", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	payload := archive.Bytes()
	digest := sha256.Sum256(payload)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(payload) }))
	defer server.Close()
	book, route, transport, connections, traffic := resourceFixture(t, server, addressbook.SeedResource{Purpose: "runtime", Name: "php", Version: "test", OS: "windows", Arch: "amd64", URL: server.URL + "/archive", SHA256: hex.EncodeToString(digest[:]), MaxBytes: int64(len(payload))})
	var relayScopes []func()
	defer func() {
		for _, release := range relayScopes {
			release()
		}
		if connections.Snapshot().Total != 0 {
			t.Error("shared resource/relay capacity did not retire")
		}
	}()
	for range policy.Internet().InternetConnections {
		release, ok := connections.Acquire(policy.InternetConnection)
		if !ok {
			t.Fatal("relay capacity unavailable")
		}
		relayScopes = append(relayScopes, release)
	}
	pack := runtimes.Pack{Name: "php", Version: "test", OS: "windows", Arch: "amd64", SHA256: route.Resource.SHA256, Format: runtimes.FormatZIP, Executable: "php-cgi.exe"}
	closed := false
	installer := runtimes.Installer{Root: t.TempDir(), Source: func(ctx context.Context, requested runtimes.Pack) (runtimes.DownloadSource, error) {
		if requested != pack {
			t.Fatal("installer changed pinned identity before source selection")
		}
		lease, cancel, err := book.AuthorizeResourceSeedRoute(ctx, ctx, route, time.Now())
		if err != nil {
			return runtimes.DownloadSource{}, err
		}
		client, err := transport.ResourceClient(lease, route)
		if err != nil {
			cancel()
			return runtimes.DownloadSource{}, err
		}
		return runtimes.DownloadSource{URL: route.Resource.URL, Client: client, Context: lease, Check: func(operation context.Context) error {
			current, release, err := book.AuthorizeResourceSeedRoute(operation, lease, route, time.Now())
			if err != nil {
				return err
			}
			defer release()
			return current.Err()
		}, Close: func() { _ = client.Close(); cancel(); closed = true }}, nil
	}}
	installed, err := installer.Install(t.Context(), pack)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(filepath.Join(installed.Path, pack.Executable))
	if err != nil || !bytes.Equal(actual, content) || !closed {
		t.Fatal("guarded pinned runtime did not register/close its source", err, closed)
	}
	if snapshot := traffic.Snapshot(); snapshot.ActivePayloadBytes <= int64(len(payload)) || snapshot.ActivePendingBytes != 0 || snapshot.ActiveTransfers != 0 || connections.Snapshot().Total != len(relayScopes) || connections.Snapshot().Internet != len(relayScopes) {
		t.Fatal("registered runtime retained download ownership", snapshot, connections.Snapshot())
	}
}

func resourceFixture(t *testing.T, server *httptest.Server, resource addressbook.SeedResource) (*addressbook.Book, addressbook.ResourceSeedRoute, *Transport, *policy.ConnectionBudget, *policy.TrafficBudget) {
	t.Helper()
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	now := time.Now()
	manifest := addressbook.SeedManifest{Version: 4, ID: "resource-fixture", Name: "Explicit resource fixture", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, Resources: []addressbook.SeedResource{resource}}
	wire, err := addressbook.CreateSeedBundle(t.Context(), id, manifest, now)
	if err != nil {
		t.Fatal(err)
	}
	review, err := addressbook.ReviewSeedBundle(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, now); err != nil {
		t.Fatal(err)
	}
	routes, err := book.ResourceSeedRoutes(t.Context(), now)
	if err != nil || len(routes) != 1 {
		t.Fatal("resource source missing", err)
	}
	connections, traffic := policy.NewConnectionBudget(), policy.NewTrafficBudget()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	transport := NewFixtureTransport(book, connections, traffic, roots, func() bool { return true })
	return book, routes[0], transport, connections, traffic
}

func TestGuardedResourceDownloadAndReviewedRedirectSmoke(t *testing.T) {
	payload := bytes.Repeat([]byte("verified runtime bytes\n"), 6000)
	digest := sha256.Sum256(payload)
	var hits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/archive", http.StatusTemporaryRedirect)
			return
		}
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	book, route, transport, connections, traffic := resourceFixture(t, server, addressbook.SeedResource{Purpose: "runtime", Name: "php", Version: "test", OS: "windows", Arch: "amd64", URL: server.URL + "/start", Redirects: []string{server.URL + "/archive"}, SHA256: hex.EncodeToString(digest[:]), MaxBytes: int64(len(payload))})
	if client, err := transport.Client(t.Context(), addressbook.InternetSeedRoute{URL: route.Resource.URL}); err == nil {
		_ = client.Close()
		t.Fatal("HTTPS resource became a WSS source")
	}
	client, err := transport.ResourceClient(t.Context(), route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, route.Resource.URL, nil)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := io.ReadAll(response.Body)
	closeErr := response.Body.Close()
	if err != nil || closeErr != nil || !bytes.Equal(actual, payload) || hits.Load() != 2 {
		t.Fatal("reviewed runtime bytes/redirect failed", len(actual), err, closeErr, hits.Load())
	}
	if snapshot := traffic.Snapshot(); snapshot.ActivePayloadBytes <= int64(len(payload)) || snapshot.PayloadBytes != 0 || snapshot.ActivePendingBytes != 0 || snapshot.ActiveTransfers != 0 || snapshot.StartingConnections != 0 {
		t.Fatal("explicit bytes escaped shared accounting or cleanup", snapshot)
	}
	if connections.Snapshot().Total != 0 {
		t.Fatal("resource owner leaked connections")
	}
	if budget, err := book.WANBudget(t.Context(), time.Now()); err != nil || budget.AdmittedDay != 1 {
		t.Fatal("same-origin redirect bypassed/repeated destination admission", budget, err)
	}
}

func TestGuardedResourceRevocationInterruptsBodySmoke(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "partial")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	book, route, transport, connections, traffic := resourceFixture(t, server, addressbook.SeedResource{Purpose: "runtime", Name: "php", Version: "test", OS: "windows", Arch: "amd64", URL: server.URL + "/archive", SHA256: strings.Repeat("a", 64), MaxBytes: 128 << 10})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	client, err := transport.ResourceClient(ctx, route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, route.Resource.URL, nil)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := io.ReadAll(response.Body); done <- err }()
	if _, err := book.SetSeedEnabled(t.Context(), route.ListKey, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("revoked incomplete artifact appeared complete")
		}
	case <-ctx.Done():
		t.Fatal("revocation failed to interrupt response body")
	}
	_ = response.Body.Close()
	if snapshot := traffic.Snapshot(); snapshot.ActivePendingBytes != 0 || snapshot.ActiveTransfers != 0 || connections.Snapshot().Total != 0 {
		t.Fatal("revoked body retained raw ownership", snapshot, connections.Snapshot())
	}
}

func TestGuardedResourceRejectsUnreviewedRedirectAndSizeSmoke(t *testing.T) {
	for _, mode := range []string{"redirect", "length", "chunked", "header"} {
		t.Run(mode, func(t *testing.T) {
			var hits atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				switch mode {
				case "redirect":
					http.Redirect(w, r, "/not-reviewed", http.StatusFound)
				case "length":
					w.Header().Set("Content-Length", "9")
					_, _ = io.WriteString(w, "123456789")
				case "chunked":
					w.(http.Flusher).Flush()
					_, _ = io.WriteString(w, "123456789")
				}
			}))
			defer server.Close()
			limit := int64(8)
			if mode == "redirect" {
				limit = 1024
			}
			_, route, transport, connections, traffic := resourceFixture(t, server, addressbook.SeedResource{Purpose: "runtime", Name: "php", Version: "test", OS: "windows", Arch: "amd64", URL: server.URL + "/archive", SHA256: strings.Repeat("a", 64), MaxBytes: limit})
			client, err := transport.ResourceClient(t.Context(), route)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = client.Close() }()
			request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, route.Resource.URL, nil)
			if mode == "header" {
				request.Header["aUtHoRiZaTiOn"] = []string{"secret"}
			}
			response, err := client.Do(request)
			if mode == "chunked" {
				if err != nil {
					t.Fatal("bounded chunked headers refused", err)
				}
				payload, readErr := io.ReadAll(response.Body)
				_ = response.Body.Close()
				if readErr == nil || len(payload) != int(limit) {
					t.Fatal("unknown-length body bypassed signed size", len(payload), readErr)
				}
			} else if err == nil {
				_ = response.Body.Close()
				t.Fatal("unreviewed redirect/declared oversize accepted")
			}
			expectedHits := int32(1)
			if mode == "header" {
				expectedHits = 0
			}
			if snapshot := traffic.Snapshot(); hits.Load() != expectedHits || snapshot.ActivePendingBytes != 0 || snapshot.ActiveTransfers != 0 || connections.Snapshot().Total != 0 {
				t.Fatal("refused resource widened I/O or retained owners", hits.Load(), snapshot, connections.Snapshot())
			}
		})
	}
}
