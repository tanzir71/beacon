package main

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/reach"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

// The overlay changes only interface/listener topology and isolated TLS trust.
// All three command-owned apps retain actual source/store/policy/dial owners.
func TestMainInternetOnlyThenOffLinkBeaconRecoverySmoke(t *testing.T) {
	if os.Getenv("BEACON_MAIN_OFFLINK_SMOKE") != "1" {
		t.Skip("run scripts/smoke/wss-fallback.ps1 -OffLink for the isolated topology/TLS overlays")
	}
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	var ip netip.Addr
	for _, address := range interfaces {
		prefix, err := netip.ParsePrefix(address.String())
		if err == nil && prefix.Addr().Is4() && prefix.Addr().IsGlobalUnicast() {
			ip = prefix.Addr()
			break
		}
	}
	if !ip.IsValid() {
		t.Skip("an owned non-loopback IPv4 interface is required")
	}
	directories := []string{t.TempDir(), t.TempDir(), t.TempDir()}
	keys := make([]*identity.Identity, 3)
	listeners := make([]net.Listener, 3)
	addresses := make([]string, 3)
	mapping := make(map[string]string)
	for index, directory := range directories {
		keys[index], err = identity.Open(filepath.Join(directory, "identity.key"))
		if err != nil {
			t.Fatal(err)
		}
		listener, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), "0"))
		if err != nil {
			t.Fatal(err)
		}
		listeners[index] = listener
		t.Cleanup(func() { _ = listener.Close() })
		_, port, err := net.SplitHostPort(listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		addresses[index] = fmt.Sprintf("/ip4/%s/tcp/%s", ip, port)
		mapping[keys[index].NostrPublicKey().Hex()] = addresses[index]
	}
	fixturePath := filepath.Join(t.TempDir(), "native-listeners.json")
	encoded, err := json.Marshal(mapping)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fixturePath, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BEACON_NATIVE_SMOKE_LISTENS", fixturePath)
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
	apps := make([]pathApplication, 3)
	apis := make([]*localAPI, 3)
	start := func(index int) {
		t.Helper()
		_ = listeners[index].Close()
		apps[index] = startPathApplicationIn(t, directories[index])
		api, err := newLocalAPI(apps[index].State)
		if err != nil {
			t.Fatal(err)
		}
		apis[index] = api
		t.Cleanup(api.client.CloseIdleConnections)
		waitSeedApplication(t, api)
	}
	start(0)
	start(1)
	public := func(index int) string { return keys[index].NostrPublicKey().Hex() }
	curator, err := identity.Open(filepath.Join(t.TempDir(), "curator.key"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	relay := addresses[2] + "/p2p/" + keys[2].PeerID().String()
	manifest := addressbook.SeedManifest{Version: 3, ID: "offlink-recovery", Name: "Approved isolated recovery paths", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), ReachFrom: []string{netip.PrefixFrom(ip, 32).String()}, InternetEndpoints: []string{strings.Replace(server.URL, "https:", "wss:", 1) + "/private"}, Entries: []addressbook.SeedEntry{
		{PublicKey: public(2), PeerID: keys[2].PeerID().String(), Addresses: []string{relay}, Roles: []string{"observation", "relay", "rendezvous"}, ReachScope: "domestic"},
	}}
	for index := range 2 {
		manifest.Entries = append(manifest.Entries, addressbook.SeedEntry{PublicKey: public(index), PeerID: keys[index].PeerID().String(), Addresses: []string{addresses[index] + "/p2p/" + keys[index].PeerID().String(), relay + "/p2p-circuit/p2p/" + keys[index].PeerID().String()}, Roles: []string{"rendezvous"}, ReachScope: "domestic"})
	}
	wire, err := addressbook.CreateSeedBundle(t.Context(), curator, manifest, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, api := range apis[:2] {
		code, body := seedApplicationRequest(t, api, http.MethodPost, "/review", map[string]any{"bundle": json.RawMessage(wire)}, true)
		var review addressbook.SeedReview
		if code != http.StatusOK || json.Unmarshal(body, &review) != nil || !review.Valid {
			t.Fatal("review", code, string(body))
		}
		if code, body := seedApplicationRequest(t, api, http.MethodPost, "/import", map[string]any{"bundle": json.RawMessage(wire), "digest": review.Digest, "confirmed": true}, true); code != http.StatusOK {
			t.Fatal("approve", code, string(body))
		}
	}
	readReach := func(index int) reach.Snapshot {
		t.Helper()
		var value reach.Snapshot
		if err := apis[index].get(t.Context(), "/_beacon/api/network/reach", &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	readMessages := func(index, peer int) []dashboard.Message {
		t.Helper()
		var value struct {
			Messages []dashboard.Message `json:"messages"`
		}
		if err := apis[index].get(t.Context(), "/_beacon/api/messages?peer="+public(peer), &value); err != nil {
			t.Fatal(err)
		}
		return value.Messages
	}
	readPaths := func(index int) dashboard.DeliveryPaths {
		t.Helper()
		var value dashboard.DeliveryPaths
		if err := apis[index].get(t.Context(), "/_beacon/api/network/paths", &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	wait := func(label string, limit time.Duration, predicate func() bool) {
		t.Helper()
		deadline := time.Now().Add(limit)
		for !predicate() {
			if time.Now().After(deadline) {
				for index, api := range apis {
					if api == nil {
						continue
					}
					paths, _ := json.Marshal(readPaths(index))
					t.Log("node", index, readReach(index), string(paths))
					if index < 2 {
						for _, message := range readMessages(index, 1-index) {
							t.Log("message", message.ID, message.Status, message.FirstPath)
						}
					}
				}
				t.Fatal(label)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	send := func(index, peer int, body string) dashboard.Message {
		t.Helper()
		var value dashboard.Message
		if err := apis[index].postJSONStatus(t.Context(), "/_beacon/api/messages", map[string]string{"recipient": public(peer), "body": body}, &value, http.StatusAccepted, http.StatusOK); err != nil {
			t.Fatal(err)
		}
		return value
	}
	delivered := func(index, peer int, id, kind string) bool {
		for _, message := range readMessages(index, peer) {
			if message.ID == id && message.Status == "delivered" && message.FirstPath == kind {
				return true
			}
		}
		return false
	}
	wait("initial Internet evidence missing", 12*time.Second, func() bool { return readReach(0).State == reach.Internet && readReach(1).State == reach.Internet })
	first := send(0, 1, "First delivery uses Internet with no native path")
	wait("first message lacked authenticated Internet delivery", 12*time.Second, func() bool { return delivered(0, 1, first.ID, "internet") })
	reply := send(1, 0, "Internet reply before the outage")
	wait("initial reply lacked Internet delivery", 12*time.Second, func() bool { return delivered(1, 0, reply.ID, "internet") })
	for index := range 2 {
		paths := readPaths(index)
		if paths.Dialing == nil || paths.Dialing.ConnectedPeers != 0 || paths.Dialing.Counts.LANDiscovery != 0 || paths.Dialing.Counts.Explicit != 0 {
			t.Fatal("initial delivery had a native shortcut", index, paths)
		}
		for _, message := range readMessages(index, 1-index) {
			if slices.ContainsFunc(message.Receipts, func(receipt dashboard.MessageReceipt) bool { return receipt.Kind == "beacon" }) {
				t.Fatal("initial chat invented Beacon arrival", message)
			}
		}
	}
	hub.mu.Lock()
	for _, event := range hub.stored {
		data, _ := json.Marshal(event)
		if bytes.Contains(data, []byte(first.Body)) || bytes.Contains(data, []byte(reply.Body)) {
			t.Error("relay exposed initial private chat body")
		}
	}
	hub.mu.Unlock()
	configBefore := make([][]byte, 2)
	for index := range 2 {
		configBefore[index], err = os.ReadFile(apps[index].Config)
		if err != nil {
			t.Fatal(err)
		}
	}
	cut()
	wait("lost WSS source retained Internet evidence", 5*time.Second, func() bool { return readReach(0).State == reach.OffGrid && readReach(1).State == reach.OffGrid })
	queued := send(0, 1, "Queued while Internet and the Beacon path are unavailable")
	if queued.Status != "queued" {
		t.Fatal("an unavailable path invented delivery", queued)
	}
	start(2)
	wait("infrastructure transport unavailable", 5*time.Second, func() bool {
		paths := readPaths(2)
		return paths.Dialing != nil && paths.Dialing.Available
	})
	for _, role := range []string{"observation", "relay", "rendezvous"} {
		var out, diagnostic bytes.Buffer
		if code := areaCommand("network", []string{"lighthouse", "start", "--role", role, "--confirm", role, "--state", apps[2].State}, &out, &diagnostic); code != 0 {
			t.Fatal("explicit infrastructure role", role, code, diagnostic.String())
		}
		wait("infrastructure role not active", 5*time.Second, func() bool {
			var value lighthouseCommandFacts
			if err := apis[2].get(t.Context(), "/_beacon/api/network/lighthouse", &value); err != nil {
				t.Fatal(err)
			}
			return slices.Contains(value.ActiveRoles, role)
		})
	}
	// Observe the original first and second peer retry steps plus discovery;
	// never shorten/reset the persisted retry to make recovery pass sooner.
	limits := policy.LAN()
	retryWindow := time.Duration((limits.RetrySeconds[0]+limits.RetrySeconds[1])*(100+int64(limits.RetryJitterPercent))/100)*time.Second + 30*time.Second
	wait("approved off-link source did not recover queued delivery", retryWindow, func() bool {
		return readReach(0).State == reach.Country && readReach(1).State == reach.Country && delivered(0, 1, queued.ID, "beacon")
	})
	if messages := readMessages(1, 0); len(messages) != 3 || !slices.ContainsFunc(messages, func(message dashboard.Message) bool { return message.ID == queued.ID && message.Body == queued.Body }) {
		t.Fatal("recovery duplicated or lost the recipient chat", messages)
	}
	for index := range 2 {
		paths := readPaths(index)
		after, err := os.ReadFile(apps[index].Config)
		if err != nil || !bytes.Equal(after, configBefore[index]) || paths.Policy.Mode != "automatic" || paths.Policy.InternetPaused || paths.Internet.Connections != 0 || paths.Dialing == nil || paths.Dialing.InternetPeers != 0 || paths.Dialing.LANPeers == 0 || paths.Dialing.Counts.LANDiscovery != 0 || paths.Dialing.Counts.Explicit != 0 {
			t.Fatal("recovery changed client policy or used LAN/Internet sockets", index, paths, err)
		}
	}
	t.Log("actual command-owned Internet-only exchange, outage queue and approved off-link Beacon recovery with unchanged client policy and original retries")
}
