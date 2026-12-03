package firstrun

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
)

func TestRecoveryBrowserFixture(t *testing.T) {
	directory := os.Getenv("BEACON_RECOVERY_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires owned browser coordination")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	options := []Options{testOptions(t), testOptions(t)}
	addresses := make([]string, 2)
	done := make([]chan error, 2)
	joined := make([]bool, 2)
	t.Cleanup(func() {
		cancel()
		for index, result := range done {
			if result == nil || joined[index] {
				continue
			}
			select {
			case <-result:
			case <-time.After(5 * time.Second):
				t.Error("recovery setup did not join")
			}
		}
	})
	for index := range options {
		opened := make(chan string, 1)
		options[index].OpenBrowser = func(address string) error { opened <- address; return nil }
		options[index].Theme = "dark"
		done[index] = make(chan error, 1)
		go func(index int) { _, err := Run(ctx, options[index]); done[index] <- err }(index)
		select {
		case address := <-opened:
			addresses[index] = address
		case <-ctx.Done():
			t.Fatal("recovery setup did not open")
		}
	}
	wire, err := json.Marshal(map[string]string{"first": addresses[0], "second": addresses[1]})
	if err != nil {
		t.Fatal(err)
	}
	if err := control.WriteFile("session.json", wire, 0600); err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := control.Stat("stop"); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("recovery browser did not return control")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	for index, result := range done {
		select {
		case err := <-result:
			joined[index] = true
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("recovery setup did not join")
		}
	}
	var restored []*identity.Identity
	if _, err := control.Stat("success"); errors.Is(err, os.ErrNotExist) {
		return
	} // The owning browser script reports its failure.
	for _, option := range options {
		if _, err := os.Lstat(option.StatePath); err != nil {
			t.Fatal("completed setup has no state", err)
		}
		id, err := identity.Load(filepath.Join(filepath.Dir(option.StatePath), "identity.key"))
		if err != nil {
			t.Fatal(err)
		}
		restored = append(restored, id)
	}
	if restored[0].NostrPublicKey() != restored[1].NostrPublicKey() || restored[0].PeerID() != restored[1].PeerID() {
		t.Fatal("browser recovery changed an identity")
	}
}
