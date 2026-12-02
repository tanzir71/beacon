package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/ui"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestTwoApplicationsDeliverEncryptedMessagesAndRecoverOffline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	start := func(name string) (*application.Runtime, *peerRuntime, *httptest.Server) {
		configuration := config.Default()
		configuration.People.DisplayName = name
		peers, cleanup, err := newPeerRuntime(t.TempDir(), true, func() config.Config { return configuration })
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cleanup)
		root := t.TempDir()
		app, err := application.NewRuntime(application.RuntimeOptions{
			Sites: func(context.Context) (application.SitesResources, error) {
				return application.SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}}}, nil
			},
			Links: application.ServiceFunc(peers.runLinks), Events: peers.events,
			UI: ui.ServiceOptions{Dashboard: func() dashboard.Options {
				return dashboard.Options{People: peers.people, Messages: peers.messages, SendMessage: peers.send}
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := app.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := app.Close(); err != nil {
				t.Error(err)
			}
		})
		server := httptest.NewServer(app.Handler())
		address, err := url.Parse(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		server.Client().Transport = operatorTransport{base: server.Client().Transport, authority: address.Host, token: app.OperatorToken()}
		t.Cleanup(server.Close)
		waitMessaging(ctx, t, func() bool { return app.StartupReady() && peers.links.Ready() })
		return app, peers, server
	}
	alice, alicePeers, aliceHTTP := start("Alice")
	bob, bobPeers, bobHTTP := start("Bob")
	hasPeer := func(runtime *peerRuntime, key string) bool {
		for _, peer := range runtime.links.Peers() {
			if peer.NostrPublicKey == key {
				return true
			}
		}
		return false
	}
	bobKey, aliceKey := bobPeers.identity.NostrPublicKey().Hex(), alicePeers.identity.NostrPublicKey().Hex()
	connect := func() {
		if err := alicePeers.links.ConnectLAN(ctx, bobPeers.identity.PeerID().String(), bobPeers.links.Addresses()); err != nil {
			t.Fatalf("introduce the two applications: %v", err)
		}
		waitMessaging(ctx, t, func() bool { return hasPeer(alicePeers, bobKey) && hasPeer(bobPeers, aliceKey) })
	}
	connect()
	for _, runtime := range []*peerRuntime{alicePeers, bobPeers} {
		if counts := runtime.connections.Snapshot(); counts.Total == 0 || counts.Total > 32 || counts.Internet != 0 {
			t.Fatal("actual LAN bypassed shared admission", counts)
		}
	}
	first := postAppMessage(ctx, t, aliceHTTP, bobKey, "A real private message between two app instances")
	waitMessaging(ctx, t, func() bool { return messageStatus(ctx, t, aliceHTTP, bobKey, first.ID) == "delivered" })
	// The direct Internet peer adapter is available independently of WSS.
	wantPaths := 2
	// First confirmed arrival is visible before all concurrent lanes finish.
	// Inspect the completed evidence after every offered lane has joined.
	waitMessaging(ctx, t, func() bool {
		values := getAppMessages(ctx, t, aliceHTTP, bobKey)
		if len(values) != 1 || len(values[0].Paths) != wantPaths {
			return false
		}
		for _, path := range values[0].Paths {
			if path.Status == "attempting" {
				return false
			}
		}
		return true
	})
	sent := getAppMessages(ctx, t, aliceHTTP, bobKey)
	if len(sent) != 1 || sent[0].FirstPath != "beacon" || len(sent[0].Paths) != wantPaths || sent[0].Paths[0].Kind != "beacon" || sent[0].Paths[0].Status != "delivered" || sent[0].Paths[0].Outcomes["delivered"] != 1 || len(sent[0].Paths[0].Recent) == 0 {
		t.Fatal("real application API lost path acknowledgement evidence", sent)
	}
	if wantPaths == 2 {
		path := sent[0].Paths[1]
		if path.Kind != "internet" || path.Status != "unavailable" || path.Outcomes["unavailable"] != 1 || path.Outcomes["accepted"] != 0 || path.Outcomes["delivered"] != 0 || len(path.Recent) != 1 || alicePeers.connections.Snapshot().Internet != 0 {
			t.Fatal("empty approved set invented Internet acceptance or a dial", path)
		}
	}
	stored := getAppMessages(ctx, t, bobHTTP, aliceKey)
	if len(stored) != 1 || stored[0].Body != first.Body || stored[0].ID != first.ID {
		t.Fatalf("recipient did not store the signed message exactly once: %#v", stored)
	}
	waitMessaging(ctx, t, func() bool {
		values := getAppMessages(ctx, t, aliceHTTP, bobKey)
		return len(values) == 1 && len(values[0].Receipts) == 1 && values[0].Receipts[0].Kind == "beacon"
	})
	beaconReceipt := getAppMessages(ctx, t, aliceHTTP, bobKey)[0].Receipts[0]
	// A controlled forwarded replay queues a receipt at Bob. Discard the returned
	// bytes: its durable worker must return the control through the actual secure
	// Links adapter, without replacing the earlier LAN confirmation or chat row.
	wrapped, err := alicePeers.events.WrappedEvents(ctx)
	if err != nil || len(wrapped) != 1 {
		t.Fatal("original envelope missing", len(wrapped), err)
	}
	if _, err := bobPeers.events.ReceiveVia(ctx, events.PathInternet, wrapped[0]); err != nil {
		t.Fatal(err)
	}
	waitMessaging(ctx, t, func() bool {
		values := getAppMessages(ctx, t, aliceHTTP, bobKey)
		return len(values) == 1 && len(values[0].Receipts) == 2
	})
	waitMessaging(ctx, t, func() bool {
		values, err := bobPeers.events.PendingReceipts(ctx)
		return err == nil && len(values) == 0
	})
	confirmed := getAppMessages(ctx, t, aliceHTTP, bobKey)
	if len(confirmed) != 1 || confirmed[0].FirstPath != "beacon" || confirmed[0].ConfirmedAt != sent[0].ConfirmedAt || len(confirmed[0].Receipts) != 2 || confirmed[0].Receipts[0] != beaconReceipt || confirmed[0].Receipts[1].Kind != "internet" {
		t.Fatal("private API lost receipt evidence or replaced first confirmation", confirmed)
	}
	if err := bob.Services().Stop("links"); err != nil {
		t.Fatal(err)
	}
	waitMessaging(ctx, t, func() bool {
		return bob.Services().Snapshot()["links"].State == "stopped" && !hasPeer(alicePeers, bobKey)
	})
	second := postAppMessage(ctx, t, aliceHTTP, bobKey, "Queued while the second application is offline")
	if second.Status != "queued" {
		t.Fatalf("offline message falsely claims delivery: %#v", second)
	}
	if err := bob.Services().Start("links"); err != nil {
		t.Fatal(err)
	}
	waitMessaging(ctx, t, bobPeers.links.Ready)
	connect()
	waitMessaging(ctx, t, func() bool { return messageStatus(ctx, t, aliceHTTP, bobKey, second.ID) == "delivered" })
	stored = getAppMessages(ctx, t, bobHTTP, aliceKey)
	ids := make(map[string]int)
	for _, message := range stored {
		ids[message.ID]++
	}
	if len(stored) != 2 || ids[first.ID] != 1 || ids[second.ID] != 1 {
		t.Fatalf("offline recovery lost or duplicated a message: %#v", stored)
	}
	if response := runtimeServices(ctx, t, aliceHTTP); len(response) != 4 {
		t.Fatalf("app has %d service areas, want four", len(response))
	}
	if err := alice.Close(); err != nil {
		t.Fatal(err)
	}
	if err := bob.Close(); err != nil {
		t.Fatal(err)
	}
}

func postAppMessage(ctx context.Context, t *testing.T, server *httptest.Server, recipient, body string) dashboard.Message {
	t.Helper()
	var status struct {
		CSRFToken string `json:"csrf_token"`
	}
	appJSON(ctx, t, server, http.MethodGet, "/_beacon/api/status", nil, "", &status)
	payload, err := json.Marshal(map[string]string{"recipient": recipient, "body": body})
	if err != nil {
		t.Fatal(err)
	}
	var message dashboard.Message
	appJSON(ctx, t, server, http.MethodPost, "/_beacon/api/messages", payload, status.CSRFToken, &message)
	return message
}

func getAppMessages(ctx context.Context, t *testing.T, server *httptest.Server, peer string) []dashboard.Message {
	t.Helper()
	var result struct {
		Messages []dashboard.Message `json:"messages"`
	}
	appJSON(ctx, t, server, http.MethodGet, "/_beacon/api/messages?peer="+peer, nil, "", &result)
	return result.Messages
}

func messageStatus(ctx context.Context, t *testing.T, server *httptest.Server, peer, id string) string {
	t.Helper()
	for _, message := range getAppMessages(ctx, t, server, peer) {
		if message.ID == id {
			return message.Status
		}
	}
	return ""
}

func runtimeServices(ctx context.Context, t *testing.T, server *httptest.Server) map[string]json.RawMessage {
	t.Helper()
	var result map[string]json.RawMessage
	appJSON(ctx, t, server, http.MethodGet, "/_beacon/api/services", nil, "", &result)
	return result
}

func appJSON(ctx context.Context, t *testing.T, server *httptest.Server, method, path string, body []byte, csrf string, target any) {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, method, server.URL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if csrf != "" {
		request.Header.Set("X-Beacon-CSRF", csrf)
		request.Header.Set("Origin", server.URL)
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(response.Body, 8192))
		t.Fatalf("%s %s = %d: %s", method, path, response.StatusCode, data)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatal(err)
	}
}

func waitMessaging(ctx context.Context, t *testing.T, ready func() bool) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for !ready() {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatal(fmt.Errorf("application messaging did not converge: %w", ctx.Err()))
		}
	}
}
