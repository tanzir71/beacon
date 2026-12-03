package phone_test

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/ui"
	"github.com/tanzir71/beacon/internal/ui/phone"
)

func TestPhoneSlowBodyScopeSmoke(t *testing.T) {
	root := t.TempDir()
	id, err := identity.Open(filepath.Join(root, "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	store := events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(root, "events.db")})
	server := httptest.NewUnstartedServer(nil)
	t.Cleanup(server.Close)
	address := server.Listener.Addr().(*net.TCPAddr)
	view := phone.New(phone.Options{Store: store, Scope: phone.LANScope{Port: address.Port, Bound: netip.MustParseAddr("127.0.0.1")}})
	runtime, err := app.NewRuntime(app.RuntimeOptions{Events: store, UI: ui.ServiceOptions{Phone: view}, Sites: func(context.Context) (app.SitesResources, error) {
		return app.SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}}}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	})
	deadline := time.Now().Add(3 * time.Second)
	for !runtime.StartupReady() {
		if time.Now().After(deadline) {
			t.Fatal("runtime not ready")
		}
		time.Sleep(time.Millisecond)
	}
	server.Config.Handler = runtime.Handler()
	server.Start()
	conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	_, err = fmt.Fprintf(conn, "POST /_beacon/phone/api/join HTTP/1.1\r\nHost: %s\r\nOrigin: %s\r\nContent-Type: application/json\r\nContent-Length: 1024\r\nExpect: 100-continue\r\n\r\n", server.Listener.Addr().String(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	// 100 Continue proves that the actual handler reached its body read. No
	// sleep, injected handler or guessed in-flight state establishes this.
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || !strings.Contains(line, "100 Continue") {
		t.Fatal("body read did not start", line, err)
	}
	if err := runtime.Services().Stop("ui"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for runtime.Services().Snapshot()["ui"].State != "stopped" {
		if time.Now().After(deadline) {
			t.Fatal("slow phone body held UI shutdown")
		}
		time.Sleep(time.Millisecond)
	}
	if !store.Ready() || runtime.Services().Snapshot()["sites"].State != "running" {
		t.Fatal("phone UI stop affected another service")
	}
}
