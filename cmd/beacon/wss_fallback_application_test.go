package main

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip77"
	"fiatjaf.com/nostr/nip77/negentropy"
	"fiatjaf.com/nostr/nip77/negentropy/storage/vector"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/reach"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

type mainWSSSubscriber struct {
	conn    *websocket.Conn
	filters []nostr.Filter
}

func mainWSSMatches(filters []nostr.Filter, event nostr.Event) bool {
	for _, filter := range filters {
		if filter.Matches(event) {
			return true
		}
	}
	return false
}

// Bounded private-event relay fixture, not a delivery callback. Every event is
// SDK-verified and traverses the application's real WSS reader and stores.
type mainWSSRelay struct {
	mu          sync.Mutex
	closed      bool
	connections map[*websocket.Conn]*mainWSSSubscriber
	stored      map[nostr.ID]nostr.Event
	workers     sync.WaitGroup
}

func (h *mainWSSRelay) serve(t *testing.T, w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(64 << 10)
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = conn.CloseNow()
		return
	}
	subscriber := &mainWSSSubscriber{conn: conn}
	h.connections[conn] = subscriber
	h.workers.Add(1)
	h.mu.Unlock()
	defer h.workers.Done()
	defer func() { _ = conn.CloseNow(); h.mu.Lock(); delete(h.connections, conn); h.mu.Unlock() }()
	ctx := r.Context()
	write := func(envelope nostr.Envelope) error {
		wire, err := envelope.MarshalJSON()
		if err != nil {
			return err
		}
		return conn.Write(ctx, websocket.MessageText, wire)
	}
	var reconciliation *negentropy.Negentropy
	var reconciliationID string
	defer func() {
		if reconciliation != nil {
			reconciliation.Abort()
		}
	}()
	for {
		_, wire, err := conn.Read(ctx)
		if err != nil {
			return
		}
		envelope, err := nostr.ParseMessage(string(wire))
		if err != nil {
			envelope = nip77.ParseNegMessage(string(wire))
		}
		switch message := envelope.(type) {
		case *nip77.OpenEnvelope:
			data := vector.New()
			h.mu.Lock()
			for _, event := range h.stored {
				if message.Filter.Matches(event) {
					data.Insert(event.CreatedAt, event.ID)
				}
			}
			h.mu.Unlock()
			data.Seal()
			if reconciliation != nil {
				reconciliation.Abort()
			}
			reconciliation, reconciliationID = negentropy.New(data, 4096, false, false), message.SubscriptionID
			reply, err := reconciliation.Reconcile(message.Message)
			if err != nil || write(&nip77.MessageEnvelope{SubscriptionID: reconciliationID, Message: reply}) != nil {
				return
			}
		case *nip77.MessageEnvelope:
			if reconciliation == nil || message.SubscriptionID != reconciliationID {
				return
			}
			reply, err := reconciliation.Reconcile(message.Message)
			if err != nil {
				return
			}
			if reply != "" && write(&nip77.MessageEnvelope{SubscriptionID: reconciliationID, Message: reply}) != nil {
				return
			}
		case *nip77.CloseEnvelope:
			if reconciliation != nil {
				reconciliation.Abort()
				reconciliation = nil
			}
		case *nostr.ReqEnvelope:
			h.mu.Lock()
			var matches []nostr.Event
			for _, event := range h.stored {
				if mainWSSMatches(message.Filters, event) {
					matches = append(matches, event)
				}
			}
			if message.SubscriptionID == "beacon-private" {
				subscriber.filters = message.Filters
			}
			h.mu.Unlock()
			for _, event := range matches {
				id := message.SubscriptionID
				if write(&nostr.EventEnvelope{SubscriptionID: &id, Event: event}) != nil {
					return
				}
			}
			if write(&nostr.EOSEEnvelope{SubscriptionID: message.SubscriptionID}) != nil {
				return
			}
		case *nostr.EventEnvelope:
			if message.Kind != 1059 || message.ID != message.GetID() || !message.VerifySignature() {
				t.Error("relay received invalid private event")
				return
			}
			h.mu.Lock()
			if len(h.stored) >= 64 {
				h.mu.Unlock()
				t.Error("relay fixture quota")
				return
			}
			h.stored[message.ID] = message.Event
			var targets []*websocket.Conn
			for _, target := range h.connections {
				if mainWSSMatches(target.filters, message.Event) {
					targets = append(targets, target.conn)
				}
			}
			h.mu.Unlock()
			if write(&nostr.OKEnvelope{EventID: message.ID, OK: true}) != nil {
				return
			}
			for _, target := range targets {
				id := "beacon-private"
				data, _ := (&nostr.EventEnvelope{SubscriptionID: &id, Event: message.Event}).MarshalJSON()
				_ = target.Write(ctx, websocket.MessageText, data)
			}
		case *nostr.CloseEnvelope:
		}
	}
}

func (h *mainWSSRelay) cut(server *httptest.Server) {
	h.mu.Lock()
	h.closed = true
	var connections []*websocket.Conn
	for conn := range h.connections {
		connections = append(connections, conn)
	}
	h.mu.Unlock()
	for _, conn := range connections {
		_ = conn.CloseNow()
	}
	server.Close()
	h.workers.Wait()
}

func TestMainWSSLossKeepsAutomaticBeaconDeliverySmoke(t *testing.T) {
	if os.Getenv("BEACON_MAIN_WSS_SMOKE") != "1" {
		t.Skip("run scripts/smoke/wss-fallback.ps1 for the isolated TLS fixture overlay")
	}
	hub := &mainWSSRelay{connections: make(map[*websocket.Conn]*mainWSSSubscriber), stored: make(map[nostr.ID]nostr.Event)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	var cutOnce sync.Once
	cut := func() { cutOnce.Do(func() { hub.cut(server) }) }
	t.Cleanup(cut)
	rootPath := filepath.Join(t.TempDir(), "fixture-root.pem")
	if err := os.WriteFile(rootPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BEACON_WSS_SMOKE_ROOTS", rootPath)
	a, b := startPathApplication(t), startPathApplication(t)
	apis := make([]*localAPI, 2)
	keys := make([]string, 2)
	for index, app := range []pathApplication{a, b} {
		api, err := newLocalAPI(app.State)
		if err != nil {
			t.Fatal(err)
		}
		apis[index] = api
		t.Cleanup(api.client.CloseIdleConnections)
		key, err := identity.Load(filepath.Join(filepath.Dir(app.State), "identity.key"))
		if err != nil {
			t.Fatal(err)
		}
		keys[index] = key.NostrPublicKey().Hex()
		waitSeedApplication(t, api)
	}
	curator, err := identity.Open(filepath.Join(t.TempDir(), "curator.key"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	endpoint := strings.Replace(server.URL, "https:", "wss:", 1) + "/private"
	wire, err := addressbook.CreateSeedBundle(t.Context(), curator, addressbook.SeedManifest{Version: 2, ID: "main-wss", Name: "Isolated private relay", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, InternetEndpoints: []string{endpoint}}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, api := range apis {
		code, body := seedApplicationRequest(t, api, http.MethodPost, "/review", map[string]any{"bundle": json.RawMessage(wire)}, true)
		var review addressbook.SeedReview
		if code != 200 || json.Unmarshal(body, &review) != nil || !review.Valid {
			t.Fatal("review", code, string(body))
		}
		if code, body := seedApplicationRequest(t, api, http.MethodPost, "/import", map[string]any{"bundle": json.RawMessage(wire), "digest": review.Digest, "confirmed": true}, true); code != 200 {
			t.Fatal("approve", code, string(body))
		}
	}
	wait := func(label string, predicate func() bool) {
		t.Helper()
		deadline := time.Now().Add(12 * time.Second)
		for !predicate() {
			if time.Now().After(deadline) {
				t.Fatal(label)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	readReach := func(api *localAPI) reach.Snapshot {
		t.Helper()
		var value reach.Snapshot
		if err := api.get(t.Context(), "/_beacon/api/network/reach", &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	wait("main WSS protocol evidence did not reach Internet", func() bool {
		return readReach(apis[0]).State == reach.Internet && readReach(apis[1]).State == reach.Internet
	})
	var invitation invite.Invitation
	if err := apis[1].get(t.Context(), "/_beacon/api/contacts/invite", &invitation); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := areaCommand("people", []string{"accept", "--invite", invitation.Text, "--name", "Other computer", "--state", a.State}, &stdout, &stderr); code != 0 {
		t.Fatal(stderr.String())
	}
	wait("native Beacon connection not ready", func() bool {
		for _, evidence := range readReach(apis[0]).Evidence {
			if evidence.Source == reach.Contact && evidence.Target == keys[1] && evidence.Answered {
				return true
			}
		}
		return false
	})
	readMessages := func(api *localAPI, peer string) []dashboard.Message {
		t.Helper()
		var value struct {
			Messages []dashboard.Message `json:"messages"`
		}
		if err := api.get(t.Context(), "/_beacon/api/messages?peer="+peer, &value); err != nil {
			t.Fatal(err)
		}
		return value.Messages
	}
	send := func(body string) dashboard.Message {
		t.Helper()
		var message dashboard.Message
		if err := apis[0].postJSONStatus(t.Context(), "/_beacon/api/messages", map[string]string{"recipient": keys[1], "body": body}, &message, http.StatusAccepted, http.StatusOK); err != nil {
			t.Fatal(err)
		}
		return message
	}
	first := send("Opaque main WSS and Beacon smoke")
	wait("main message lacked authenticated Internet and Beacon receipts", func() bool {
		for _, message := range readMessages(apis[0], keys[1]) {
			if message.ID != first.ID || message.Status != "delivered" {
				continue
			}
			var internet, beacon bool
			for _, receipt := range message.Receipts {
				internet = internet || receipt.Kind == "internet"
				beacon = beacon || receipt.Kind == "beacon"
			}
			return internet && beacon
		}
		return false
	})
	if messages := readMessages(apis[1], keys[0]); len(messages) != 1 || messages[0].ID != first.ID {
		t.Fatal("concurrent arrivals duplicated chat", messages)
	}
	wait("relay did not carry the private message/receipt/terminal exchange", func() bool { hub.mu.Lock(); defer hub.mu.Unlock(); return len(hub.stored) >= 3 })
	hub.mu.Lock()
	for _, event := range hub.stored {
		encoded, _ := json.Marshal(event)
		if bytes.Contains(encoded, []byte(first.Body)) {
			t.Error("relay could read the private message body")
		}
	}
	hub.mu.Unlock()
	control := os.Getenv("BEACON_MAIN_WSS_BROWSER_DIRECTORY")
	writeControl := func(name string, value any) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(control, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	waitControl := func(name string) {
		t.Helper()
		deadline := time.Now().Add(30 * time.Second)
		for {
			if _, err := os.Stat(filepath.Join(control, name)); err == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("browser control timeout", name)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if control != "" {
		writeControl("session.json", map[string]string{"url": a.URL, "token": a.Token})
		waitControl("cut")
	}
	cut()
	wait("lost WSS source retained Internet reach", func() bool { return readReach(apis[0]).State == reach.LAN })
	second := send("Beacon carries on without a policy change")
	wait("message did not fall back to Beacon", func() bool {
		for _, message := range readMessages(apis[0], keys[1]) {
			if message.ID == second.ID {
				return message.Status == "delivered" && message.FirstPath == "beacon"
			}
		}
		return false
	})
	if messages := readMessages(apis[1], keys[0]); len(messages) != 2 {
		t.Fatal("fallback altered recipient chat count", messages)
	}
	var paths dashboard.DeliveryPaths
	if err := apis[0].get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil || paths.Policy.Mode != "automatic" || paths.Internet.Connections != 0 {
		t.Fatal("fallback changed policy or retained WSS sockets", paths, err)
	}
	t.Log("actual main WSS+Beacon authenticated receipts, deduplication, source loss, Internet-to-LAN reach, unchanged automatic policy and Beacon delivery")
	if control != "" {
		writeControl("delivered.json", map[string]string{"id": second.ID})
		waitControl("finish")
	}
}
