package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type recoveryResult struct {
	verified, reconciled, waitedForTraffic bool
}

// recoverStored starts with an empty encrypted database, not the publish packet
// or a previous observation. The real product client discovers unknown IDs using
// NIP-77, fetches them, authenticates/decrypts them and commits source inventory.
// No delivery backend is installed, including for automatically queued receipts.
func recoverStored(parent context.Context, directory string, transport *internet.Transport, route addressbook.InternetSeedRoute, recipient *identity.Identity, sender string, expected sample, traffic *policy.TrafficBudget) (result recoveryResult, runErr error) {
	// A maximum-size exact fetch must first reserve roughly 43 KiB from the
	// shared ordinary window. Earlier candidates can legitimately delay this
	// admission until the next window. Product I/O deadlines remain unchanged.
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	fresh, err := os.MkdirTemp(directory, "recovery-")
	if err != nil {
		return result, errors.New("could not create fresh recovery state")
	}
	service := events.NewService(events.Options{Identity: recipient, DatabasePath: filepath.Join(fresh, "messages.db")})
	storeContext, stopStore := context.WithCancel(ctx)
	storeDone := make(chan error, 1)
	storeFinished := false
	go func() { storeDone <- service.Run(storeContext) }()
	defer func() {
		stopStore()
		if !storeFinished {
			if err := <-storeDone; err != nil && runErr == nil {
				runErr = err
				result.verified = false
			}
		}
	}()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for !service.Ready() {
		select {
		case err := <-storeDone:
			storeFinished = true
			if err == nil {
				err = errors.New("fresh recovery store stopped before initialization")
			}
			return result, err
		case <-ctx.Done():
			return result, ctx.Err()
		case <-ticker.C:
		}
	}
	client := events.NewInternetClient(events.InternetClientOptions{Identity: recipient, Transport: transport, History: service, KeepaliveAllowed: func() bool { return false }})
	readerContext, stopReader := context.WithCancel(ctx)
	readerDone := make(chan error, 1)
	readerFinished := false
	go func() { readerDone <- client.Run(readerContext, route) }()
	defer func() {
		stopReader()
		if !readerFinished {
			if err := <-readerDone; err != nil && runErr == nil {
				runErr = err
				result.verified = false
			}
		}
	}()
	for {
		select {
		case err := <-readerDone:
			readerFinished = true
			if err == nil {
				err = errors.New("private reader stopped before retained-set recovery")
			}
			return result, err
		case <-ctx.Done():
			return result, ctx.Err()
		case <-ticker.C:
			if traffic.Snapshot().WaitingExchanges > 0 {
				result.waitedForTraffic = true
			}
			if client.RetainedSetUnavailable() {
				return result, errors.New("relay explicitly disabled complete retained-set recovery")
			}
			if !client.Reconciled() {
				continue
			}
			result.reconciled = true
			result.verified, err = verifyRecoveredStore(ctx, service, recipient, sender, expected)
			if err == nil && !result.verified {
				err = errors.New("retained-set exchange did not recover the expected encrypted-store message")
			}
			return result, err
		}
	}
}

func verifyRecoveredStore(ctx context.Context, service *events.Service, recipient *identity.Identity, sender string, expected sample) (bool, error) {
	inventory, err := service.InternetInventory(ctx, expected.Endpoint)
	if err != nil {
		return false, err
	}
	found := false
	for _, item := range inventory {
		if item.ID.Hex() == expected.EventID {
			found = true
			break
		}
	}
	if !found {
		return false, nil
	}
	messages, err := service.Messages(ctx, sender)
	if err != nil {
		return false, err
	}
	for _, message := range messages {
		if message.ID != expected.RumorID {
			continue
		}
		digest := sha256.Sum256([]byte(message.Body))
		if message.From != sender || message.To != recipient.NostrPublicKey().Hex() || hex.EncodeToString(digest[:]) != expected.BodySHA256 {
			return false, errors.New("recovered store message does not match expected authenticated content")
		}
		return true, nil
	}
	return false, nil
}
