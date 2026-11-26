package internet

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func dialSocket(ctx context.Context, endpoint string, client *http.Client) (*websocket.Conn, error) {
	conn, response, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPClient: client, CompressionMode: websocket.CompressionDisabled})
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	return conn, err
}

func approvedRoute(t *testing.T, endpoint string) (*addressbook.Book, addressbook.InternetSeedRoute) {
	book, routes := approvedRoutes(t, endpoint)
	return book, routes[0]
}

func approvedRoutes(t *testing.T, endpoints ...string) (*addressbook.Book, []addressbook.InternetSeedRoute) {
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
	manifest := addressbook.SeedManifest{Version: 2, ID: "transport-test", Name: "Local fixture", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, InternetEndpoints: endpoints}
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
	routes, err := book.InternetSeedRoutes(t.Context(), now)
	if err != nil || len(routes) != len(endpoints) {
		t.Fatal("approved route unavailable", err)
	}
	return book, routes
}

func socketFixture(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	hits := &atomic.Int32{}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.TLS == nil || r.TLS.Version != tls.VersionTLS13 || r.ProtoMajor != 1 || r.URL.Path != "/inbox/" {
			t.Error("TLS, HTTP or exact signed path changed")
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		conn.SetReadLimit(4096)
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		for {
			kind, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if err := conn.Write(ctx, kind, data); err != nil {
				return
			}
		}
	}))
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, hits
}

func TestGuardedTLSOwnsSourceAndSharesActualConnectionCapacity(t *testing.T) {
	server, hits := socketFixture(t)
	book, route := approvedRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	connections := policy.NewConnectionBudget()
	allowed := &atomic.Bool{}
	allowed.Store(true)
	transport := New(book, connections, policy.NewTrafficBudget(), allowed.Load)
	transport.allowLocal = true // Test-only access to the owned loopback fixture.
	transport.roots = x509.NewCertPool()
	transport.roots.AddCert(server.Certificate())
	client, err := transport.Client(t.Context(), route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if err := client.HandshakeSucceeded(t.Context()); err == nil {
		t.Fatal("retry reset before a WebSocket upgrade")
	}
	handshake, cancelHandshake := context.WithTimeout(t.Context(), 2*time.Second)
	conn, err := dialSocket(handshake, route.URL, client.HTTP())
	cancelHandshake()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	if counts := connections.Snapshot(); counts.Total != 1 || counts.Internet != 1 {
		t.Fatal("socket not charged", counts)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, []byte("ciphertext fixture")); err != nil {
		t.Fatal("short handshake context owned the connection", err)
	}
	_, data, err := conn.Read(ctx)
	if err != nil || string(data) != "ciphertext fixture" {
		t.Fatal("actual WSS round trip failed", err)
	}
	if hits.Load() != 1 {
		t.Fatal("unexpected second connection")
	}
	if _, err := book.SetSeedEnabled(t.Context(), route.ListKey, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.Read(ctx); err == nil {
		t.Fatal("revoked source remained readable")
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if counts := connections.Snapshot(); counts.Total != 0 || counts.Internet != 0 {
		t.Fatal("owned socket leaked capacity", counts)
	}
}

func TestGuardedTransportRefusesPolicyPrivateAddressAndURLWidening(t *testing.T) {
	for _, mode := range []string{"blocked", "private", "url", "untrusted", "capacity"} {
		t.Run(mode, func(t *testing.T) {
			server, hits := socketFixture(t)
			book, route := approvedRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
			connections := policy.NewConnectionBudget()
			transport := New(book, connections, policy.NewTrafficBudget(), func() bool { return mode != "blocked" })
			transport.allowLocal = mode != "private"
			transport.roots = x509.NewCertPool()
			if mode != "untrusted" {
				transport.roots.AddCert(server.Certificate())
			}
			if mode == "capacity" {
				for range policy.Internet().InternetConnections {
					release, ok := connections.Acquire(policy.InternetConnection)
					if !ok {
						t.Fatal("test capacity admission")
					}
					defer release()
				}
			}
			client, err := transport.Client(t.Context(), route)
			if err != nil {
				if mode == "blocked" {
					return
				}
				t.Fatal(err)
			}
			defer func() { _ = client.Close() }()
			endpoint := route.URL
			if mode == "url" {
				endpoint += "other"
			}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			conn, err := dialSocket(ctx, endpoint, client.HTTP())
			if err == nil {
				_ = conn.CloseNow()
				t.Fatal("forbidden connection succeeded")
			}
			if hits.Load() != 0 {
				t.Fatal("HTTP escaped admission")
			}
			_ = client.Close()
			expected := 0
			if mode == "capacity" {
				expected = policy.Internet().InternetConnections
			}
			if counts := connections.Snapshot(); counts.Total != expected {
				t.Fatal("failed attempt leaked a slot", counts)
			}
		})
	}
}

func TestNativeSystemVerifierCannotOpenAnUnguardedCertificatePath(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		return
	}
	if pool, err := offlineSystemRoots(); err == nil || pool != nil {
		t.Fatal("network-capable native system verifier enabled")
	}
}

func TestFourActualInternetSocketsShareTheRuntimeCap(t *testing.T) {
	connections, traffic := policy.NewConnectionBudget(), policy.NewTrafficBudget()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	for index := range policy.Internet().InternetConnections + 1 {
		server, hits := socketFixture(t)
		book, route := approvedRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
		transport := New(book, connections, traffic, func() bool { return true })
		transport.allowLocal, transport.roots = true, x509.NewCertPool()
		transport.roots.AddCert(server.Certificate())
		client, err := transport.Client(t.Context(), route)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = client.Close() }()
		conn, err := dialSocket(ctx, route.URL, client.HTTP())
		if index == policy.Internet().InternetConnections {
			if err == nil {
				_ = conn.CloseNow()
				t.Fatal("fifth actual connection succeeded")
			}
			if hits.Load() != 0 {
				t.Fatal("fifth connection escaped cap")
			}
		} else {
			if err != nil {
				t.Fatal("actual admitted connection failed", index, err)
			}
			defer func() { _ = conn.CloseNow() }()
			if counts := connections.Snapshot(); counts.Total != index+1 || counts.Internet != index+1 {
				t.Fatal("actual socket accounting", counts)
			}
		}
	}
}

func TestRedirectCannotWidenTheSignedEndpoint(t *testing.T) {
	first, _ := socketFixture(t)
	other, otherHits := socketFixture(t)
	first.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/inbox/", http.StatusTemporaryRedirect)
	})
	book, route := approvedRoute(t, strings.Replace(first.URL, "https:", "wss:", 1)+"/inbox/")
	connections := policy.NewConnectionBudget()
	transport := New(book, connections, policy.NewTrafficBudget(), func() bool { return true })
	transport.allowLocal, transport.roots = true, x509.NewCertPool()
	transport.roots.AddCert(first.Certificate())
	transport.roots.AddCert(other.Certificate())
	client, err := transport.Client(t.Context(), route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if conn, err := dialSocket(ctx, route.URL, client.HTTP()); err == nil {
		_ = conn.CloseNow()
		t.Fatal("redirect followed")
	}
	_ = client.Close()
	if otherHits.Load() != 0 || connections.Snapshot().Total != 0 {
		t.Fatal("redirect escaped source or leaked socket")
	}
}
