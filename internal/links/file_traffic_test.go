package links

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func startNativeFileStore(t *testing.T, options events.Options) (*events.Service, func()) {
	t.Helper()
	store := events.NewService(options)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- store.Run(ctx) }()
	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("native file store did not join")
		}
	})
	t.Cleanup(stop)
	deadline := time.Now().Add(3 * time.Second)
	for !store.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("native file store not ready")
		}
		time.Sleep(time.Millisecond)
	}
	return store, stop
}

func TestFileContextCannotAuthorizeUpgradeOrMutationSmoke(t *testing.T) {
	service := loopbackService(t, "tcp", nil)
	for _, method := range []string{http.MethodPost, http.MethodGet} {
		ctx := peerhttp.FileContext(peerhttp.SiteContext(t.Context()), 16)
		request, _ := http.NewRequestWithContext(ctx, method, "http://peer/object", nil)
		if method == http.MethodGet {
			request.Header.Set("Connection", "Upgrade")
			request.Header.Set("Upgrade", "websocket")
			request.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
			request.Header.Set("Sec-WebSocket-Version", "13")
		}
		if _, err := service.RoundTripSiteHTTP(ctx, "unavailable", request); err != ErrRejected {
			t.Fatal("file marker admitted mutation/upgrade", method, err)
		}
	}
}

func TestAttachmentWANUsesAuthenticatedFiniteObjectAllowanceSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client, server := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	sender, stopSender := startNativeFileStore(t, events.Options{Identity: server.opts.Identity, DatabasePath: filepath.Join(t.TempDir(), "sender.db")})
	receiver, _ := startNativeFileStore(t, events.Options{Identity: client.opts.Identity, DatabasePath: filepath.Join(t.TempDir(), "files.db"), AttachmentRoundTrip: client.RoundTripSiteHTTP})
	var oversizedServed atomic.Bool
	server.opts.ServePeerHTTP = func(ctx context.Context, public string, w http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/oversized-object" {
			oversizedServed.Store(true)
			if err := w.(*peerhttp.Response).EnableFile(ctx, 17); err != nil {
				t.Error(err)
				return
			}
			w.Header().Set("Content-Length", "17")
			_, _ = w.Write(make([]byte, 17))
			return
		}
		sender.ServeAttachment(ctx, public, w, request)
	}
	var books [2]*addressbook.Book
	var stops [2]context.CancelFunc
	var joined [2]<-chan error
	for i, service := range []*Service{client, server} {
		book, err := addressbook.Open(ctx, filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = book.Close() })
		books[i] = book
		service.opts.Records = &incomingBookFixture{Book: book, allowed: client.opts.Identity.NostrPublicKey().Hex()}
		service.opts.AllowWAN = func() bool { return true }
		service.opts.Traffic = policy.NewTrafficBudget()
		stops[i], joined[i] = startTestService(t, service)
	}
	ip, now := localOffLinkIPv4(t).String(), time.Now().Add(time.Second)
	clientWire := routeRecord(t, client, []string{listenWANTestAddress(t, client, "tcp", ip)}, now)
	serverWire := routeRecord(t, server, []string{listenWANTestAddress(t, server, "tcp", ip)}, now)
	if _, err := books[1].Import(ctx, clientWire, now); err != nil {
		t.Fatal(err)
	}
	if err := server.refreshIngress(ctx, server.scope, [][]byte{clientWire}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := books[0].Import(ctx, serverWire, now); err != nil {
		t.Fatal(err)
	}
	receipt, err := books[0].ReserveDial(ctx, serverWire, time.Now())
	if err != nil || !receipt.Granted() {
		t.Fatal("signed file source unavailable", err)
	}
	info, _, _, err := recordIntroduction(serverWire, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := client.introduceWithRecord(ctx, client.scope, info, false, serverWire, receipt); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 256<<10)
	for i := range data {
		data[i] = byte(i*17 + i/events.AttachmentChunkBytes)
	}
	ref, err := sender.StageAttachment(ctx, "offlink.bin", data)
	if err != nil {
		t.Fatal(err)
	}
	message, err := sender.SendAttachments(ctx, client.opts.Identity.NostrPublicKey().Hex(), "", []events.Attachment{ref})
	if err != nil {
		t.Fatal(err)
	}
	packets, err := sender.OfflineEvents(ctx)
	if err != nil || len(packets) != 1 {
		t.Fatal("SDK gift-wrapped reference missing", err)
	}
	if err := receiver.Receive(ctx, server.opts.Identity.NostrPublicKey().Hex(), packets[0]); err != nil {
		t.Fatal(err)
	}
	if err := receiver.FetchAttachment(ctx, message.ID, ref.ID); err != nil {
		t.Fatal("native authenticated file fetch", err)
	}
	got, err := receiver.ReadAttachment(ctx, message.ID, ref.ID)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("verified file differs", len(got), err)
	}
	for _, service := range []*Service{client, server} {
		state := service.opts.Traffic.Snapshot()
		if state.ActivePayloadBytes <= int64(state.LimitBytes) || state.SiteTransfers != 0 || state.RuntimeTransfers != 0 || state.PayloadBytes+state.PendingBytes > state.LimitBytes {
			t.Fatal("file used site/runtime/idle authority", state)
		}
	}
	manifestPath := events.AttachmentPrefix + message.From + "/" + message.ID + "/" + ref.ID + "/manifest"
	request, _ := http.NewRequestWithContext(peerhttp.FileContext(ctx, 40<<10), http.MethodGet, "http://"+message.From+manifestPath, nil)
	response, err := client.RoundTripSiteHTTP(ctx, message.From, request)
	if err != nil {
		t.Fatal("held file response", err)
	}
	stopSender() // Must join the captured store epoch even while reader holds Body.
	_ = response.Body.Close()
	request, _ = http.NewRequestWithContext(peerhttp.FileContext(ctx, 16), http.MethodGet, "http://"+message.From+"/oversized-object", nil)
	if response, err := client.RoundTripSiteHTTP(ctx, message.From, request); err == nil {
		_ = response.Body.Close()
		t.Fatal("object ceiling was lost through native request cloning")
	}
	if !oversizedServed.Load() {
		t.Fatal("oversized object did not reach the authenticated publisher")
	}
	for _, stop := range stops {
		stop()
	}
	for i, done := range joined {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("native file owner did not join", ctx.Err())
		}
		state := []*Service{client, server}[i].opts.Traffic.Snapshot()
		if state.ActiveTransfers != 0 || state.ActivePendingBytes != 0 || state.PendingBytes != 0 {
			t.Fatal("file owner leaked", state)
		}
	}
}
