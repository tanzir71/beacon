package links

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"fiatjaf.com/nostr"
)

// Run only in the owned two-container fixture. The shared directory supplies
// expected public identities/readiness, never addresses or peer introductions.
// Actual default interface-derived broadcast must establish the connection.
func TestDefaultSignedBroadcastAcrossLANNodes(t *testing.T) {
	directory, role := os.Getenv("BEACON_LAN_PAIR_DIRECTORY"), os.Getenv("BEACON_LAN_PAIR_ROLE")
	if directory == "" {
		t.Skip("requires the isolated two-node LAN fixture")
	}
	if role != "a" && role != "b" {
		t.Fatal("fixture role must be a or b")
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	other := "a"
	if role == "a" {
		other = "b"
	}
	type publicNode struct {
		Key, Peer string
		Ready     time.Time
	}
	id := testIdentity(t)
	received := make(chan struct {
		sender  string
		payload []byte
	}, 1)
	s := NewService(Options{Identity: id, DisplayName: "private name must not leave this node", Receive: func(_ context.Context, sender string, payload []byte) error {
		select {
		case received <- struct {
			sender  string
			payload []byte
		}{sender, append([]byte(nil), payload...)}:
			return nil
		default:
			return ErrBusy
		}
	}})
	s.disableMDNSForTest = true
	startTestService(t, s)
	own := publicNode{Key: id.NostrPublicKey().Hex(), Peer: id.PeerID().String(), Ready: time.Now().UTC()}
	data, err := json.Marshal(own)
	if err != nil {
		t.Fatal(err)
	}
	path := role + ".json"
	if err := root.WriteFile(path+".tmp", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := root.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
	var remote publicNode
	deadline := time.Now().Add(10 * time.Second)
	for {
		data, err := root.ReadFile(other + ".json")
		if err == nil {
			if err := json.Unmarshal(data, &remote); err != nil {
				t.Fatal(err)
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) || time.Now().After(deadline) {
			t.Fatal("other node did not become ready", err)
		}
		time.Sleep(time.Millisecond)
	}
	commonReady := own.Ready
	if remote.Ready.After(commonReady) {
		commonReady = remote.Ready
	}
	deadline = commonReady.Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		for _, p := range s.Peers() {
			if p.NostrPublicKey == remote.Key && p.PeerID == remote.Peer && p.Evidence == "authenticated-lan-stream" {
				found = true
				break
			}
		}
		if found {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !found {
		t.Fatal("default signed broadcast did not authenticate the other node within five seconds")
	}
	elapsed := time.Since(commonReady)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Send(ctx, remote.Key, signedTestPayload(t, id)); err != nil {
		t.Fatal(err)
	}
	select {
	case input := <-received:
		var event nostr.Event
		if err := json.Unmarshal(input.payload, &event); err != nil || input.sender != remote.Key || event.PubKey.Hex() != remote.Key || event.Content != "opaque signed test event" {
			t.Fatal("wrong peer or signed-event payload", err)
		}
	case <-ctx.Done():
		t.Fatal("no reciprocal payload arrived")
	}
	// Keep both connections alive until both Send calls have received their ACK.
	if err := root.WriteFile(role+".delivered", []byte("acknowledged"), 0600); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		if _, err := root.Stat(other + ".delivered"); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("other node did not confirm its delivery ACK")
		}
		time.Sleep(time.Millisecond)
	}
	t.Logf("default UDP broadcast discovered/authenticated the other LAN node in %s; reciprocal signed-event payload acknowledged; mDNS off, no explicit address introduction", elapsed)
}
